package business

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gorm.io/gorm"
)

// modelRevisionBusiness 模型版本业务逻辑实现
type modelRevisionBusiness struct {
	revisionRepo   repo.ModelRevisionRepo
	revisionMapper *mapper.RevisionMapper
	db             *gorm.DB
}

// NewModelRevisionBusiness 创建模型版本业务逻辑实例
func NewModelRevisionBusiness(revisionRepo repo.ModelRevisionRepo, db *gorm.DB) ModelRevisionBusiness {
	return &modelRevisionBusiness{
		revisionRepo:   revisionRepo,
		revisionMapper: mapper.NewRevisionMapper(),
		db:             db,
	}
}

// CreateModelRevision 创建模型版本
func (b *modelRevisionBusiness) CreateModelRevision(ctx context.Context, req *api.CreateModelRevisionRequest) (*api.CreateModelRevisionResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("create model revision request is nil")
	}
	if req.ModelID == "" {
		return nil, fmt.Errorf("model id is empty")
	}

	// 解析模型UUID
	modelUUID, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return nil, fmt.Errorf("invalid model id: %w", err)
	}

	// 将API请求转换为Domain实体
	entity, err := b.revisionMapper.CreateRequestToEntity(req, modelUUID)
	if err != nil {
		return nil, fmt.Errorf("failed to convert request to entity: %w", err)
	}
	if entity == nil {
		return nil, fmt.Errorf("failed to create entity: entity is nil")
	}

	// 生成UUID
	entity.ID = types.NewUUID()
	// 生成源ID（TODO: 这里需要根据实际业务逻辑调整）
	sourceUUID := types.NewUUID()
	entity.SourceID = &sourceUUID

	// 调用Repository层创建模型版本
	createdEntity, err := b.revisionRepo.CreateModelRevision(ctx, b.db, entity)
	if err != nil {
		return nil, fmt.Errorf("failed to create model revision: %w", err)
	}

	return &api.CreateModelRevisionResponse{
		RevisionID: createdEntity.ID.String(),
	}, nil
}

// GetModelRevision 根据ID获取模型版本
func (b *modelRevisionBusiness) GetModelRevision(ctx context.Context, req *api.GetModelRevisionRequest) (*api.GetModelRevisionResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("get model revision request is nil")
	}
	if req.RevisionID == "" {
		return nil, fmt.Errorf("revision id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.RevisionID)
	if err != nil {
		return nil, fmt.Errorf("invalid revision id: %w", err)
	}

	// 调用Repository层获取模型版本
	entity, err := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &uuid)
	if err != nil {
		return nil, fmt.Errorf("failed to get model revision: %w", err)
	}

	if entity == nil {
		return nil, fmt.Errorf("model revision not found")
	}

	// 将Domain实体转换为API响应
	apiRevision, err := b.revisionMapper.ToAPI(entity)
	if err != nil {
		return nil, fmt.Errorf("failed to convert entity to api: %w", err)
	}

	return &api.GetModelRevisionResponse{
		Revision: apiRevision,
	}, nil
}

// ListModelRevisions 列出模型版本
func (b *modelRevisionBusiness) ListModelRevisions(ctx context.Context, req *api.ListModelRevisionsRequest) (*api.ListModelRevisionsResponse, error) {
	if req == nil {
		req = &api.ListModelRevisionsRequest{}
	}

	// 调用Repository层列出模型版本
	entities, _, err := b.revisionRepo.ListModelRevisions(ctx, b.db, req)
	if err != nil {
		return nil, fmt.Errorf("failed to list model revisions: %w", err)
	}

	// 将Domain实体列表转换为API响应
	apiRevisions, err := b.revisionMapper.ToAPIList(entities)
	if err != nil {
		return nil, fmt.Errorf("failed to convert entities to api: %w", err)
	}

	return &api.ListModelRevisionsResponse{
		Revisions: apiRevisions,
	}, nil
}

// DeleteModelRevision 删除模型版本
func (b *modelRevisionBusiness) DeleteModelRevision(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("revision id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(id)
	if err != nil {
		return fmt.Errorf("invalid revision id: %w", err)
	}

	// 调用Repository层删除模型版本
	if err := b.revisionRepo.DeleteModelRevision(ctx, b.db, &uuid); err != nil {
		return fmt.Errorf("failed to delete model revision: %w", err)
	}

	return nil
}

// BatchDeleteModelRevisions 批量删除模型版本
func (b *modelRevisionBusiness) BatchDeleteModelRevisions(ctx context.Context, req *api.BatchDeleteModelRevisionsRequest) (*api.BatchDeleteModelRevisionsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("batch delete model revisions request is nil")
	}

	if len(req.RevisionIDs) == 0 {
		return nil, fmt.Errorf("revision ids list is empty")
	}

	var failures []*api.DeleteFailureItem
	allSuccess := true

	for _, revisionID := range req.RevisionIDs {
		if err := b.DeleteModelRevision(ctx, revisionID); err != nil {
			allSuccess = false
			failures = append(failures, &api.DeleteFailureItem{
				ID:           revisionID,
				ErrorMessage: err.Error(),
			})
		}
	}

	return &api.BatchDeleteModelRevisionsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: allSuccess,
			Failures:   failures,
		},
	}, nil
}

// ShareModelRevision 分享模型版本
func (b *modelRevisionBusiness) ShareModelRevision(ctx context.Context, req *api.ShareModelRevisionRequest) (*api.ShareModelRevisionResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("share model revision request is nil")
	}

	if req.ModelID == "" {
		return nil, fmt.Errorf("model id is empty")
	}
	if req.RevisionID == "" {
		return nil, fmt.Errorf("revision id is empty")
	}
	if req.TargetProjectID == "" {
		return nil, fmt.Errorf("target project id is empty")
	}

	// TODO: 实现分享模型版本的逻辑
	// 这里需要根据实际的Repository接口来实现
	return &api.ShareModelRevisionResponse{
		NewModelID:    types.NewUUID().String(),
		NewRevisionID: types.NewUUID().String(),
	}, nil
}

// RedownloadRevision 重新下载版本
func (b *modelRevisionBusiness) RedownloadRevision(ctx context.Context, req *api.RedownloadRevisionRequest) error {
	if req == nil {
		return fmt.Errorf("redownload revision request is nil")
	}

	if req.ModelID == "" {
		return fmt.Errorf("model id is empty")
	}
	if req.RevisionID == "" {
		return fmt.Errorf("revision id is empty")
	}

	// TODO: 实现重新下载版本的逻辑
	// 这里需要根据实际的Repository接口来实现
	return nil
}
