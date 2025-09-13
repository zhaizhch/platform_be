package business

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"

	"go.uber.org/zap"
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
func (b *modelRevisionBusiness) CreateModelRevision(
	ctx context.Context,
	req *api.CreateModelRevisionRequest,
) (*api.CreateModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "create model revision request is nil")
	}
	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析模型UUID
	modelUUID, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", err)
	}

	// 将API请求转换为Domain实体
	entity, err := b.revisionMapper.CreateRequestToEntity(req, modelUUID)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to convert request to entity: %v",
			err,
		)
	}
	if entity == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to create entity: entity is nil")
	}

	// 生成UUID
	entity.ID = types.NewUUID()

	// 在事务中创建source和revision
	err = b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 创建ModelRevisionSourceEntity
		sourceEntity := b.createRevisionSource(req)
		zap.S().Debugf("Creating source entity with ID: %s", sourceEntity.ID.String())
		if err := tx.Create(sourceEntity).Error; err != nil {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionCreateFailed, "failed to create revision source: %v", err)
		}
		zap.S().Debugf("Source entity created successfully with ID: %s", sourceEntity.ID.String())

		// 设置source_id
		entity.SourceID = sourceEntity.ID
		zap.S().Debugf("Set entity.SourceID to: %s", entity.SourceID.String())

		// 创建模型版本
		zap.S().Debugf("Creating revision entity with SourceID: %v", entity.SourceID)
		if err := tx.Create(entity).Error; err != nil {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionCreateFailed, "failed to create model revision: %v", err)
		}
		zap.S().Debug("Revision entity created successfully")

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &api.CreateModelRevisionResponse{
		RevisionID: entity.ID.String(),
	}, nil
}

// GetModelRevision 根据ID获取模型版本
func (b *modelRevisionBusiness) GetModelRevision(
	ctx context.Context,
	req *api.GetModelRevisionRequest,
) (*api.GetModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "get model revision request is nil")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.RevisionID)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", err)
	}

	// 调用Repository层获取模型版本
	entity, err := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &uuid)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model revision: %v", err)
	}

	if entity == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
	}

	// 将Domain实体转换为API响应
	apiRevision, err := b.revisionMapper.ToAPI(entity)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToAPIFailed, "failed to convert entity to api: %v", err)
	}

	return &api.GetModelRevisionResponse{
		Revision: apiRevision,
	}, nil
}

// ListModelRevisions 列出模型版本
func (b *modelRevisionBusiness) ListModelRevisions(
	ctx context.Context,
	req *api.ListModelRevisionsRequest,
) (*api.ListModelRevisionsResponse, error) {
	if req == nil {
		req = &api.ListModelRevisionsRequest{}
	}

	// 调用Repository层列出模型版本
	entities, _, err := b.revisionRepo.ListModelRevisions(ctx, b.db, req)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to list model revisions: %v", err)
	}

	// 将Domain实体列表转换为API响应
	apiRevisions, err := b.revisionMapper.ToAPIList(entities)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToAPIFailed, "failed to convert entities to api: %v", err)
	}

	return &api.ListModelRevisionsResponse{
		Revisions: apiRevisions,
	}, nil
}

// DeleteModelRevision 删除模型版本
func (b *modelRevisionBusiness) DeleteModelRevision(ctx context.Context, id string) error {
	if id == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(id)
	if err != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", err)
	}

	// 调用Repository层删除模型版本
	if err := b.revisionRepo.DeleteModelRevision(ctx, b.db, &uuid); err != nil {
		return errors.NewRPCErrorf(codes.ModelRepoRevisionDeleteFailed, "failed to delete model revision: %v", err)
	}

	return nil
}

// BatchDeleteModelRevisions 批量删除模型版本
func (b *modelRevisionBusiness) BatchDeleteModelRevisions(
	ctx context.Context,
	req *api.BatchDeleteModelRevisionsRequest,
) (*api.BatchDeleteModelRevisionsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "batch delete model revisions request is nil")
	}

	if len(req.RevisionIDs) == 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision ids list is empty")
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
func (b *modelRevisionBusiness) ShareModelRevision(
	_ context.Context,
	req *api.ShareModelRevisionRequest,
) (*api.ShareModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "share model revision request is nil")
	}

	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}
	if req.TargetProjectID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "target project id is empty")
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
	_ = ctx // TODO - 后续完善具体逻辑
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "redownload revision request is nil")
	}

	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// TODO: 实现重新下载版本的逻辑
	// 这里需要根据实际的Repository接口来实现
	return nil
}

// createRevisionSource 创建模型版本源实体
func (b *modelRevisionBusiness) createRevisionSource(
	req *api.CreateModelRevisionRequest,
) *domain.ModelRevisionSourceEntity {
	now := time.Now()
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: now,
			UpdatedAt: now,
		},
		FileStoragePath: "", // 根据实际需求设置存储路径
	}

	// 根据请求中的版本信息设置源版本
	if req.Revision != nil {
		if req.Revision.SourceVersion != "" {
			sourceEntity.SourceVersion = &req.Revision.SourceVersion
		}
		// 根据导入方法设置状态
		if req.Revision.ImportMethod == types.ImportMethodDownload {
			sourceEntity.Status = string(types.RevisionSourceStatusDownloading)
		} else if req.Revision.ImportMethod == types.ImportMethodManualCopy {
			// 手动复制：发起工单，初始状态为待接受
			sourceEntity.Status = "SomeStatusFromTicketManagerFromCommon" // TODO update to ticket status
		} else if req.Revision.ImportMethod == types.ImportMethodSaveAs {
			// 另存为：直接设置为导入中
			sourceEntity.Status = string(types.RevisionStateImporting)
		}
	}

	return sourceEntity
}
