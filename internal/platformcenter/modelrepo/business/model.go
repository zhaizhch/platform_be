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

// modelBusiness 模型业务逻辑实现
type modelBusiness struct {
	modelRepo   repo.ModelRepo
	modelMapper *mapper.ModelMapper
	db          *gorm.DB
}

// NewModelBusiness 创建模型业务逻辑实例
func NewModelBusiness(modelRepo repo.ModelRepo, db *gorm.DB) ModelBusiness {
	return &modelBusiness{
		modelRepo:   modelRepo,
		modelMapper: mapper.NewModelMapper(),
		db:          db,
	}
}

// CreateModel 创建模型
func (b *modelBusiness) CreateModel(ctx context.Context, req *api.CreateModelRequest) (*api.CreateModelResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("create model request is nil")
	}

	// 从context中获取header信息
	header, _ := types.HeaderFromContext(ctx)

	// 将API请求转换为Domain实体，传递header信息
	entity, err := b.modelMapper.CreateRequestToEntity(req, header)
	if err != nil {
		return nil, fmt.Errorf("failed to convert request to entity: %w", err)
	}

	// 生成UUID
	entity.ID = types.NewUUID()

	// 调用Repository层创建模型
	createdEntity, err := b.modelRepo.CreateModel(ctx, b.db, entity)
	if err != nil {
		return nil, fmt.Errorf("failed to create model: %w", err)
	}

	return &api.CreateModelResponse{
		ModelID:    createdEntity.ID.String(),
		RevisionID: "", // TODO: 需要从创建的版本中获取
	}, nil
}

// GetModel 根据ID获取模型
func (b *modelBusiness) GetModel(ctx context.Context, req *api.GetModelRequest) (*api.GetModelResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("get model request is nil")
	}

	if req.ModelID == "" {
		return nil, fmt.Errorf("model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return nil, fmt.Errorf("invalid model id: %w", err)
	}

	// 调用Repository层获取模型
	entity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return nil, fmt.Errorf("failed to get model: %w", err)
	}

	if entity == nil {
		return nil, fmt.Errorf("model not found")
	}

	// 将Domain实体转换为API响应
	apiModel, err := b.modelMapper.ToAPI(entity)
	if err != nil {
		return nil, fmt.Errorf("failed to convert entity to api: %w", err)
	}

	return &api.GetModelResponse{
		Model: apiModel,
	}, nil
}

// UpdateModel 更新模型
func (b *modelBusiness) UpdateModel(ctx context.Context, req *api.UpdateModelRequest) error {
	if req == nil {
		return fmt.Errorf("update model request is nil")
	}
	if req.ModelID == "" {
		return fmt.Errorf("model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return fmt.Errorf("invalid model id: %w", err)
	}

	// 获取现有模型
	existingEntity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return fmt.Errorf("failed to get existing model: %w", err)
	}

	if existingEntity == nil {
		return fmt.Errorf("model not found")
	}

	// 应用更新请求到现有实体
	if mapErr := b.modelMapper.UpdateRequestToEntity(req, existingEntity); mapErr != nil {
		return fmt.Errorf("failed to apply update to entity: %w", mapErr)
	}

	// 调用Repository层更新模型
	_, err = b.modelRepo.UpdateModel(ctx, b.db, existingEntity)
	if err != nil {
		return fmt.Errorf("failed to update model: %w", err)
	}

	return nil
}

// UpdateModelReadme 更新模型README
func (b *modelBusiness) UpdateModelReadme(ctx context.Context, req *api.UpdateModelReadmeRequest) error {
	if req == nil {
		return fmt.Errorf("update model readme request is nil")
	}
	if req.ModelID == "" {
		return fmt.Errorf("model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return fmt.Errorf("invalid model id: %w", err)
	}

	// 获取现有模型
	existingEntity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return fmt.Errorf("failed to get existing model: %w", err)
	}

	if existingEntity == nil {
		return fmt.Errorf("model not found")
	}

	// 应用README更新请求到现有实体
	if mapErr := b.modelMapper.UpdateReadmeRequestToEntity(req, existingEntity); mapErr != nil {
		return fmt.Errorf("failed to apply readme update to entity: %w", mapErr)
	}

	// 调用Repository层更新模型
	_, err = b.modelRepo.UpdateModel(ctx, b.db, existingEntity)
	if err != nil {
		return fmt.Errorf("failed to update model readme: %w", err)
	}

	return nil
}

// DeleteModel 删除模型
func (b *modelBusiness) DeleteModel(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(id)
	if err != nil {
		return fmt.Errorf("invalid model id: %w", err)
	}

	// 调用Repository层删除模型
	if err := b.modelRepo.DeleteModel(ctx, b.db, &uuid); err != nil {
		return fmt.Errorf("failed to delete model: %w", err)
	}

	return nil
}

// ListModels 列出模型
func (b *modelBusiness) ListModels(ctx context.Context, req *api.ListModelsRequest) (*api.ListModelsResponse, error) {
	if req == nil {
		req = &api.ListModelsRequest{}
	}

	// 调用Repository层列出模型
	entities, _, err := b.modelRepo.ListModels(ctx, b.db, req)
	if err != nil {
		return nil, fmt.Errorf("failed to list models: %w", err)
	}

	// 将Domain实体列表转换为API响应
	apiModels, err := b.modelMapper.ToAPIList(entities)
	if err != nil {
		return nil, fmt.Errorf("failed to convert entities to api: %w", err)
	}

	return &api.ListModelsResponse{
		Models: apiModels,
	}, nil
}

// BatchDeleteModels 批量删除模型
func (b *modelBusiness) BatchDeleteModels(ctx context.Context, req *api.BatchDeleteModelsRequest) (*api.BatchDeleteModelsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("batch delete models request is nil")
	}

	if len(req.ModelIDs) == 0 {
		return nil, fmt.Errorf("model ids list is empty")
	}

	var failures []*api.DeleteFailureItem
	allSuccess := true

	for _, modelID := range req.ModelIDs {
		if err := b.DeleteModel(ctx, modelID); err != nil {
			allSuccess = false
			failures = append(failures, &api.DeleteFailureItem{
				ID:           modelID,
				ErrorMessage: err.Error(),
			})
		}
	}

	return &api.BatchDeleteModelsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: allSuccess,
			Failures:   failures,
		},
	}, nil
}

// SetModelRecommend 设置模型推荐状态
func (b *modelBusiness) SetModelRecommend(ctx context.Context, req *api.SetModelRecommendRequest) error {
	if req == nil {
		return fmt.Errorf("set model recommend request is nil")
	}

	if req.ModelID == "" {
		return fmt.Errorf("model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return fmt.Errorf("invalid model id: %w", err)
	}

	// 获取现有模型
	existingEntity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return fmt.Errorf("failed to get existing model: %w", err)
	}

	if existingEntity == nil {
		return fmt.Errorf("model not found")
	}

	// 更新推荐状态
	existingEntity.Recommended = req.Recommend

	// 调用Repository层更新模型
	_, err = b.modelRepo.UpdateModel(ctx, b.db, existingEntity)
	if err != nil {
		return fmt.Errorf("failed to update model recommend status: %w", err)
	}

	return nil
}

// GetModelStatistics 获取模型统计信息
func (b *modelBusiness) GetModelStatistics(ctx context.Context, req *api.GetModelStatisticsRequest) (*api.GetModelStatisticsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("get model statistics request is nil")
	}

	// TODO: 实现统计逻辑，这里需要根据实际的Repository接口来实现
	// 暂时返回空统计
	return &api.GetModelStatisticsResponse{
		Counts: make(map[string]int32),
		Total:  0,
	}, nil
}

// DeleteProjectModels 删除项目下的模型
func (b *modelBusiness) DeleteProjectModels(ctx context.Context, req *api.DeleteProjectModelsRequest) (*api.DeleteProjectModelsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("delete project models request is nil")
	}

	if req.ProjectID == "" {
		return nil, fmt.Errorf("project id is empty")
	}

	// TODO: 实现删除项目下所有模型的逻辑
	// 这里需要根据实际的Repository接口来实现
	return &api.DeleteProjectModelsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: true,
			Failures:   []*api.DeleteFailureItem{},
		},
	}, nil
}

// UpdateJobStatus 更新作业状态
func (b *modelBusiness) UpdateJobStatus(ctx context.Context, req *api.UpdateJobStatusRequest) error {
	if req == nil {
		return fmt.Errorf("update job status request is nil")
	}

	if len(req.Jobs) == 0 {
		return fmt.Errorf("jobs list is empty")
	}

	// TODO: 实现作业状态更新逻辑
	// 这里需要根据实际的Repository接口来实现
	return nil
}
