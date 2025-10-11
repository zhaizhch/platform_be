package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"

	"gorm.io/gorm"
)

// ModelBusiness 模型业务逻辑接口
type ModelBusiness interface {
	// CreateModel 创建模型
	CreateModel(ctx context.Context, req *api.CreateModelRequest) (*api.CreateModelResponse, error)

	// GetModel 根据ID获取模型
	GetModel(ctx context.Context, req *api.GetModelRequest) (*api.GetModelResponse, error)

	// UpdateModel 更新模型
	UpdateModel(ctx context.Context, req *api.UpdateModelRequest) error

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

	// DeleteUserModelsInProjects 删除用户在项目列表中的所有模型
	DeleteUserModelsInProjects(
		ctx context.Context,
		req *api.DeleteUserModelsInProjectsRequest,
	) (*api.DeleteUserModelsInProjectsResponse, error)

	// UpdateJobStatus 更新作业状态
	UpdateJobStatus(ctx context.Context, req *api.UpdateJobStatusRequest) error

	// BatchGetModelUnitWithIDs 根据ID列表获取模型和版本信息
	BatchGetModelUnitWithIDs(
		ctx context.Context,
		req *api.BatchGetModelUnitWithIDsRequest,
	) (*api.BatchGetModelUnitWithIDsResponse, error)

	// GetDB 获取数据库连接
	GetDB() *gorm.DB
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

	// UpdateModelRevisionReadme 更新模型版本README
	UpdateModelRevisionReadme(ctx context.Context, req *api.UpdateModelRevisionReadmeRequest) error

	// RedownloadRevision 重新下载版本
	RedownloadRevision(ctx context.Context, req *api.RedownloadRevisionRequest) error

	// GetFileStoragePathByModelAndRevision 根据模型ID和版本ID获取文件存储路径
	GetFileStoragePathByModelAndRevision(ctx context.Context, modelID, revisionID string) (string, error)

	// BatchGetModelRevisionQuotaUsages 获取全量模型版本配额占用情况
	BatchGetModelRevisionQuotaUsages(ctx context.Context) (*api.BatchGetModelRevisionQuotaUsagesResponse, error)

	// BatchGetModelRevisionPaths 批量查询模型版本路径信息
	BatchGetModelRevisionPaths(
		ctx context.Context,
		req *api.BatchGetModelRevisionPathsRequest,
	) (*api.BatchGetModelRevisionPathsResponse, error)

	// GetDB 获取数据库连接
	GetDB() *gorm.DB
}
