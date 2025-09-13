package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
)

// ModelBusiness 模型业务逻辑接口
type ModelBusiness interface {
	// CreateModel 创建模型
	CreateModel(ctx context.Context, req *api.CreateModelRequest) (*api.CreateModelResponse, error)

	// GetModel 根据ID获取模型
	GetModel(ctx context.Context, req *api.GetModelRequest) (*api.GetModelResponse, error)

	// UpdateModel 更新模型
	UpdateModel(ctx context.Context, req *api.UpdateModelRequest) error

	// UpdateModelReadme 更新模型README
	UpdateModelReadme(ctx context.Context, req *api.UpdateModelReadmeRequest) error

	// ListModels 列出模型
	ListModels(ctx context.Context, req *api.ListModelsRequest) (*api.ListModelsResponse, error)

	// BatchDeleteModels 批量删除模型
	BatchDeleteModels(ctx context.Context, req *api.BatchDeleteModelsRequest) (*api.BatchDeleteModelsResponse, error)

	// SetModelRecommend 设置模型推荐状态
	SetModelRecommend(ctx context.Context, req *api.SetModelRecommendRequest) error

	// GetModelStatistics 获取模型统计信息
	GetModelStatistics(ctx context.Context, req *api.GetModelStatisticsRequest) (*api.GetModelStatisticsResponse, error)

	// DeleteProjectModels 删除项目下的模型
	DeleteProjectModels(
		ctx context.Context,
		req *api.DeleteProjectModelsRequest,
	) (*api.DeleteProjectModelsResponse, error)

	// UpdateJobStatus 更新作业状态
	UpdateJobStatus(ctx context.Context, req *api.UpdateJobStatusRequest) error
}

// ModelRevisionBusiness 模型版本业务逻辑接口
type ModelRevisionBusiness interface {
	// CreateModelRevision 创建模型版本
	CreateModelRevision(
		ctx context.Context,
		req *api.CreateModelRevisionRequest,
	) (*api.CreateModelRevisionResponse, error)

	// GetModelRevision 获取模型版本详情
	GetModelRevision(ctx context.Context, req *api.GetModelRevisionRequest) (*api.GetModelRevisionResponse, error)

	// ListModelRevisions 列出模型版本
	ListModelRevisions(ctx context.Context, req *api.ListModelRevisionsRequest) (*api.ListModelRevisionsResponse, error)

	// BatchDeleteModelRevisions 批量删除模型版本
	BatchDeleteModelRevisions(
		ctx context.Context,
		req *api.BatchDeleteModelRevisionsRequest,
	) (*api.BatchDeleteModelRevisionsResponse, error)

	// ShareModelRevision 分享模型版本
	ShareModelRevision(ctx context.Context, req *api.ShareModelRevisionRequest) (*api.ShareModelRevisionResponse, error)

	// RedownloadRevision 重新下载版本
	RedownloadRevision(ctx context.Context, req *api.RedownloadRevisionRequest) error
}
