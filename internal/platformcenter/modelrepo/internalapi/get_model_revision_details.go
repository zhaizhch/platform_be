// Package internalapi provides internal APIs for modelrepo module
// These APIs are designed to be used by other modules within the platform
package internalapi

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"

	"gorm.io/gorm"
)

// GetModelRevisionDetailsRequest 获取模型及版本详情的请求
type GetModelRevisionDetailsRequest struct {
	ModelID    types.UUID `json:"model_id"`    // 模型ID
	RevisionID types.UUID `json:"revision_id"` // 版本ID
}

// GetModelRevisionDetailsResponse 获取模型及版本详情的响应
type GetModelRevisionDetailsResponse struct {
	Model    *api.Model         `json:"model"`    // 模型详情
	Revision *api.ModelRevision `json:"revision"` // 版本详情
}

// GetModelRevisionDetails 获取模型及版本详情
// 这是一个内部接口，用于其他模块获取模型和版本的详细信息
// 函数会验证模型和版本是否存在，并验证版本是否属于指定的模型，然后返回完整的模型和版本信息
//
// 参数:
//   - ctx: 上下文
//   - db: 数据库连接实例
//   - req: 查询请求，包含model_id和revision_id
//
// 返回:
//   - *GetModelRevisionDetailsResponse: 模型及版本详情响应，包含完整的模型和版本信息
//   - error: 查询失败时的错误信息
//
//nolint:gocyclo // 函数包含复杂的业务逻辑，复杂度较高但逻辑清晰
func GetModelRevisionDetails(
	ctx context.Context,
	db *gorm.DB,
	req *GetModelRevisionDetailsRequest,
) (*GetModelRevisionDetailsResponse, error) {
	logger := trace.GetLogger(ctx)

	// 参数验证
	if req == nil {
		return nil, fmt.Errorf("request cannot be nil")
	}

	if req.ModelID.IsEmpty() {
		return nil, fmt.Errorf("model_id cannot be empty")
	}

	if req.RevisionID.IsEmpty() {
		return nil, fmt.Errorf("revision_id cannot be empty")
	}

	logger.Infof("GetModelRevisionDetails: modelID=%s, revisionID=%s",
		req.ModelID.String(), req.RevisionID.String())

	// 创建 repo 实例
	modelRepo := repo.NewModelRepo(db)
	revisionRepo := repo.NewModelRevisionRepo(db)

	// 先获取版本信息（版本包含 model_id，可以用于后续验证和查询）
	// 这样可以提前发现版本不存在的情况，避免不必要的模型查询
	revisionEntity, err := revisionRepo.GetModelRevisionByID(ctx, db, &req.RevisionID)
	if err != nil {
		// 检查是否是"未找到"错误
		if errors.Is(err, domain.ErrEntityNotFound) {
			return nil, fmt.Errorf("revision not found: %s", req.RevisionID.String())
		}
		return nil, fmt.Errorf("failed to get revision: %w", err)
	}

	// 防御性检查：虽然 GetModelRevisionByID 在未找到时返回错误，但为了安全起见仍然检查
	if revisionEntity == nil {
		return nil, fmt.Errorf("revision not found: %s (entity is nil)", req.RevisionID.String())
	}

	// 验证版本是否属于指定的模型（在查询模型之前先验证，可以提前发现不匹配的情况）
	if revisionEntity.ModelID != req.ModelID {
		return nil, fmt.Errorf("revision %s does not belong to model %s (belongs to model %s)",
			req.RevisionID.String(), req.ModelID.String(), revisionEntity.ModelID.String())
	}

	// 获取模型信息（使用版本中的 model_id，确保一致性）
	// 注意：这里使用 revisionEntity.ModelID 而不是 req.ModelID，虽然它们应该相同，
	// 但使用 revisionEntity.ModelID 可以确保我们查询的是版本实际关联的模型
	modelEntity, err := modelRepo.GetModelByID(ctx, db, &revisionEntity.ModelID)
	if err != nil {
		// 检查是否是"未找到"错误
		if errors.Is(err, domain.ErrEntityNotFound) {
			return nil, fmt.Errorf("model not found: %s (associated with revision %s)",
				revisionEntity.ModelID.String(), req.RevisionID.String())
		}
		return nil, fmt.Errorf("failed to get model: %w", err)
	}

	// 防御性检查：虽然 GetModelByID 在未找到时返回错误，但为了安全起见仍然检查
	if modelEntity == nil {
		return nil, fmt.Errorf("model not found: %s (entity is nil, associated with revision %s)",
			revisionEntity.ModelID.String(), req.RevisionID.String())
	}

	// 双重验证：确保查询到的模型ID与请求的模型ID一致
	// 这是一个额外的安全检查，防止数据不一致的情况
	if modelEntity.ID != req.ModelID {
		return nil, fmt.Errorf("model ID mismatch: requested %s, but revision belongs to model %s",
			req.ModelID.String(), modelEntity.ID.String())
	}

	// 创建 mapper 实例，将 domain 实体转换为 API 模型
	modelMapper := mapper.NewModelMapper()
	revisionMapper := mapper.NewRevisionMapper()

	// 转换模型实体为 API 模型
	apiModel, err := modelMapper.ToAPI(ctx, modelEntity)
	if err != nil {
		logger.Errorf("Failed to convert model entity to API model: modelID=%s, error=%v",
			req.ModelID.String(), err)
		return nil, fmt.Errorf("failed to convert model to API model: %w", err)
	}

	// 防御性检查：确保转换后的 API 模型不为 nil
	if apiModel == nil {
		logger.Errorf("ModelMapper.ToAPI returned nil for modelID=%s", req.ModelID.String())
		return nil, fmt.Errorf("internal error: model conversion returned nil")
	}

	// 转换版本实体为 API 模型
	apiRevision, err := revisionMapper.ToAPI(ctx, revisionEntity)
	if err != nil {
		logger.Errorf("Failed to convert revision entity to API model: revisionID=%s, error=%v",
			req.RevisionID.String(), err)
		return nil, fmt.Errorf("failed to convert revision to API model: %w", err)
	}

	// 防御性检查：确保转换后的 API 模型不为 nil
	if apiRevision == nil {
		logger.Errorf("RevisionMapper.ToAPI returned nil for revisionID=%s", req.RevisionID.String())
		return nil, fmt.Errorf("internal error: revision conversion returned nil")
	}

	logger.Infof(
		"Successfully retrieved model and revision details: modelID=%s, modelName=%s, revisionID=%s, revisionName=%s, revisionState=%s",
		apiModel.ID,
		apiModel.Name,
		apiRevision.ID,
		apiRevision.Name,
		apiRevision.State,
	)

	return &GetModelRevisionDetailsResponse{
		Model:    apiModel,
		Revision: apiRevision,
	}, nil
}
