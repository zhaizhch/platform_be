package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// ModelBusiness 模型业务逻辑接口
type ModelBusiness interface {
	// CreateModel 创建模型
	CreateModel(ctx context.Context, req *api.CreateModelRequest) (*api.CreateModelResponse, error)

	// GetModel 根据ID获取模型
	GetModel(ctx context.Context, req *api.GetModelRequest) (*api.GetModelResponse, error)

	// CheckModelAccessPermission 检查模型访问权限
	// 只检查模型归属和权限,不检查用户 membership 和组织项目是否 active
	CheckModelAccessPermission(
		ctx context.Context,
		req *api.CheckModelAccessPermissionRequest,
	) (*api.CheckModelAccessPermissionResponse, error)

	// UpdateModel 更新模型
	UpdateModel(ctx context.Context, req *api.UpdateModelRequest) error

	// ListModels 列出模型
	ListModels(ctx context.Context, req *api.ListModelsRequest) (*api.ListModelsResponse, error)

	// BatchDeleteModels 批量删除模型
	BatchDeleteModels(ctx context.Context, req *api.BatchDeleteModelsRequest) (*api.BatchDeleteModelsResponse, error)

	// SetModelRecommend 设置模型推荐状态
	SetModelRecommend(ctx context.Context, req *api.SetModelRecommendRequest) error

	// GetModelStatistics 获取模型统计信息（纯统计，不分页）
	// 统计范围从header中的用户信息和权限相关字段确定，与ListModelsInStatistics使用相同的方法
	GetModelStatistics(ctx context.Context) (*api.GetModelStatisticsResponse, error)

	// ListModelsInStatistics 获取统计模式下的模型列表（分页）
	// 复用 ListModelsRequest，通过用户信息和权限相关字段确定统计范围
	// 与 ListModels 的区别：统计只关心当前组织或项目下的模型，不包含上级共享模型
	ListModelsInStatistics(
		ctx context.Context,
		req *api.ListModelsRequest,
	) (*api.ListModelsInStatisticsResponse, error)

	// BatchGetModelUnitWithIDs 根据ID列表获取模型和版本信息
	BatchGetModelUnitWithIDs(
		ctx context.Context,
		req *api.BatchGetModelUnitWithIDsRequest,
	) (*api.BatchGetModelUnitWithIDsResponse, error)

	// DeleteWithScope 根据作用域删除模型
	DeleteWithScope(
		ctx context.Context,
		ownerType types.OwnerType,
		organizationID *types.UUID,
		projectID *types.UUID,
		isRemoveMember bool,
		userID *int64,
	) (bool, error)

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

	// buildRevisionEntityFromRequest 根据请求构建版本实体
	// 包括实体转换、验证、UUID生成等
	// 这是一个可复用的方法，供CreateModel和CreateModelRevision共同使用
	buildRevisionEntityFromRequest(
		req *api.CreateModelRevisionRequest,
		modelUUID types.UUID,
	) (*domain.ModelRevisionEntity, error)

	// createModelRevision 创建模型版本的核心逻辑
	// 包含版本创建和导入方法处理，供CreateModel和CreateModelRevision共同使用
	// 返回值是 *api.CreateModelRevisionResponse，如果是ManualUpload方式，响应中包含TicketID
	createModelRevision(
		ctx context.Context,
		tx *gorm.DB,
		req *api.CreateModelRevisionRequest,
		modelUUID types.UUID,
		modelEntity *domain.ModelEntity,
		revisionEntity *domain.ModelRevisionEntity,
		header *common.Header,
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

	// GetModelRevisionDownloadProgress 获取模型版本下载进度
	GetModelRevisionDownloadProgress(
		ctx context.Context,
		req *api.GetModelRevisionDownloadProgressRequest,
	) (*api.GetModelRevisionDownloadProgressResponse, error)

	// RemanualUpload 重新手动上传
	// 将 revision 的状态改为 IMPORTING，用于重新触发手动上传流程
	RemanualUpload(ctx context.Context, req *api.RemanualUploadRequest) (*api.RemanualUploadResponse, error)

	// AcceptRevision 验收 imported -> available，并扣减配额
	AcceptRevision(ctx context.Context, req *api.AcceptRevisionRequest) (*api.AcceptRevisionResponse, error)

	// CompleteUpload 完成手动上传
	// 转发请求到 worker 的 complete 接口，完成手动上传流程
	CompleteUpload(ctx context.Context, req *api.CompleteUploadRequest) (*api.CompleteUploadResponse, error)

	// GetFileStoragePathByModelAndRevision 根据模型ID和版本ID获取文件存储路径
	GetFileStoragePathByModelAndRevision(ctx context.Context, modelID, revisionID string) (string, error)

	// BatchGetModelRevisionQuotaUsages 获取全量模型版本配额占用情况
	BatchGetModelRevisionQuotaUsages(ctx context.Context) (*api.BatchGetModelRevisionQuotaUsagesResponse, error)

	// BatchPreCheckRevisionInfo 批量查询模型版本信息
	BatchPreCheckRevisionInfo(
		ctx context.Context,
		req *api.BatchPreCheckRevisionInfoRequest,
	) (*api.BatchPreCheckRevisionInfoResponse, error)

	// UpdateModelStateBasedOnRevisions 根据版本状态聚合更新模型状态
	// 这是一个公开方法，供internalapi等模块调用
	UpdateModelStateBasedOnRevisions(ctx context.Context, tx *gorm.DB, modelID types.UUID) error

	// GetDB 获取数据库连接
	GetDB() *gorm.DB
}
