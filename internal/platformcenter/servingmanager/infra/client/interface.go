// Package client provides external module capability to the serving manager.
package client

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// ExternalClient 统一的外部服务客户端接口
//
// 该接口封装了对所有外部模块的调用，包括 IAM、JobManager、QuotaManager、ModelRepo 等。
// 通过统一的接口抽象，便于在测试时使用 Fake 实现，也便于后续扩展和维护。
type ExternalClient interface {
	// Auth 相关接口
	AuthClient

	// Job & Quota Manager 相关接口
	JobManagerClient

	// ModelRepo 相关接口
	ModelRepoClient

	// DatasetManager 相关接口
	DatasetManagerClient

	// ImageManager 相关接口
	ImageManagerClient
}

// DatasetManagerClient 数据集服务客户端接口（与训练 CheckDatasetStatus 对齐）
type DatasetManagerClient interface {
	// PrecheckDatasetVersions 批量校验版本可见性；Header 透传用于 DatasetManager 鉴权。
	PrecheckDatasetVersions(ctx context.Context, h *common.Header, refs []api.DatasetVersionRef) error
}

// AuthClient Auth 服务客户端接口
//
// 提供身份认证和权限管理相关的功能，包括权限检查和组织结构获取。
type AuthClient interface {
	// CheckAuth 检查用户在当前组织单元中对指定操作的权限
	//
	// 该接口用于验证用户是否有权限在指定项目中执行特定操作。
	// 通过调用 IAM 服务的接口来验证用户权限，支持细粒度的权限控制。
	//
	// 对于 inferservice 操作，支持组织和项目权限：
	// - 如果 action 以 ".Organization" 结尾（如 "ViewService.Organization"），
	//   则检查组织级别的权限（从 header 中提取组织ID）
	// - 不带后缀的 action（如 "ViewService"）默认为项目级别权限（从 header 中提取项目ID）
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - action string：要检查的操作名称（如 "CreateTask", "ViewTask", "DeleteTask" 或 "ViewService.Organization"）
	// - queueID *types.UUID：队列ID，不为空时检查队列级别权限（用于任务的创建/修改/启动）
	//
	// 返回值：
	// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
	CheckAuth(ctx context.Context, h *common.Header, action string, queueID *types.UUID) error

	// CheckPublishAuth 检查用户在当前组织单元和发布目的组织单元中对发布操作的权限
	//
	// 该函数用于验证用户是否有权限进行发布操作，并填充缺失字段
	// 仅支持用户模式权限校验模式， 管理模式无法发布推理服务。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - action string：要检查的操作名称
	// - param *api.ServingTaskPublishParams：发布参数包含目的组织单元信息
	//
	// 返回值：
	// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
	CheckPublishAuth(ctx context.Context, h *common.Header, action string, params *api.ServingTaskPublishParams) error

	// CheckPlatformAuth 检查用户在平台级别对指定推理服务操作的权限
	//
	// 该函数用于验证用户是否有权限在平台级别执行特定操作。
	// 仅支持管理模式的操作。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - action string：要检查的操作名称
	//
	// 返回值：
	// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
	CheckPlatformAuth(ctx context.Context, h *common.Header, action string) error

	// GetOrgUnitUserTree 获取用户或管理员模式下的组织单元树结构
	//
	// 该接口用于获取当前用户在用户或管理员模式下可见的组织和项目信息。
	// 返回的数据仅包含用户有权限访问的组织和项目，遵循最小权限原则。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - scopeType types.OwnerType：指定获取组织信息范围
	//
	// 返回值：
	// - orgs map[types.UUID]string：组织ID到组织名称的映射
	// - projs map[types.UUID]string：项目ID到项目名称的映射
	// - err error：获取失败时的错误信息
	GetOrgUnitUserTree(
		ctx context.Context,
		h *common.Header,
		scopeType types.OwnerType,
	) (orgs, projs map[types.UUID]string, err error)

	// CheckQueueWithParentID 检查队列是否属于指定项目, 并返回队列名称
	//
	// 该接口用于获取当前用户在指定项目下的队列信息，包括队列名称。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - project_id types.UUID：项目ID
	// - queue_id types.UUID：队列ID
	//
	// 返回值：
	// - queue_name string：队列名称
	// - err error：获取失败时的错误信息
	CheckQueueWithParentID(
		ctx context.Context,
		h *common.Header,
		projectID types.UUID,
		queueID types.UUID,
	) (string, error)

	// GetNamesByUserIDs 获取取用户ID列表对应的用户名称列表
	//
	// 该接口用于获取用户名称列表。（这是一个内部调用，不需要鉴权, 普通用户应该也可以查看共享资产的创建者名字）
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - userIDs []int64：用户ID列表
	//
	// 返回值：
	// - names map[int64]string：所有用户ID和对应名称的映射
	// - err error：获取失败时的错误信息
	GetNamesByUserIDs(ctx context.Context, userIDs []int64) (names map[int64]string, err error)
}

// JobManagerClient Job & Quota Manager 服务客户端接口
//
// 提供任务调度和配额检验相关的功能，包括配额预检查和任务提交。
type JobManagerClient interface {
	// PreCheckQuota 预检查计算资源配置的有效性
	//
	// 通过调用 QuotaManager 服务的预校验在线推理服务的计算资源要求是否合理。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - demand *api.ServingResourceDemand：资源需求配置
	//
	// 返回值：
	// - error：如果资源申请合理则返回 nil；如果无权限或检查失败则返回相应错误
	PreCheckQuota(
		ctx context.Context,
		h *common.Header,
		demand *api.ServingResourceDemand,
		instanceCount int32,
	) (bool, error)

	// GetAcceleratorResourceMeta 获取加速卡资源元信息
	//
	// 通过调用 QuotaManager 服务的获取加速卡资源元信息。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - machineModel string：加速卡机器型号
	//
	// 返回值：
	// - map[string]*types.AcceleratorResourceMeta：加速卡资源元信息列表
	// - error：如果获取失败则返回相应错误
	GetAcceleratorResourceMeta(
		ctx context.Context,
		h *common.Header,
		machineModel string,
	) (map[string]*types.AcceleratorResourceMeta, error)

	// SubmitJob 转换任务对象并提交给调度器
	//
	// 通过调用 JobManager 服务提交在线推理服务的任务，并返回任务ID。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - jobReq *SubmitJobRequest：任务详细配置
	//
	// 返回值：
	// - *types.UUID：任务ID
	// - error：如果任务创建成功则返回 nil；如果无权限或创建失败则返回相应错误
	SubmitJob(ctx context.Context, h *common.Header, jobReq *SubmitJobRequest) (*types.UUID, error)

	// GetJob 获取任务详情
	GetJob(ctx context.Context, h *common.Header, jobID *types.UUID) (*pb.Job, error)

	// ScaleJob 扩缩容任务
	ScaleJob(ctx context.Context, h *common.Header, jobReq *SubmitJobRequest) error

	// StopJob 停止任务并且删除
	StopJob(ctx context.Context, h *common.Header, jobID *types.UUID, taskID *types.UUID) error

	// DeleteJobs 删除任务
	//
	// 通过调用 JobManager 服务删除任务。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - workloadIDs []types.UUID：负载ID列表
	// - forced bool：是否强制删除
	//
	// 返回值：
	// - *common.BatchResponse：批量操作结果
	// - error：如果操作失败则返回相应错误
	DeleteJobs(
		ctx context.Context,
		h *common.Header,
		workloadIDs []types.UUID,
		forced bool,
	) (*common.BatchResponse, error)

	// ListJobs 查询任务列表
	//
	// 通过调用 JobManager 服务查询任务列表，支持分页和过滤条件。
	// 主要用于主节点启动时同步JM中的推理任务数据。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - pageSize int32：每页大小，默认1000
	// - page int32：页码，从1开始，0表示第一页
	//
	// 返回值：
	// - []*pb.Job：任务列表
	// - int64：总记录数，仅在第一次查询时返回
	// - error：查询失败时的错误信息
	ListJobs(ctx context.Context, h *common.Header, pageSize int32, page int32) ([]*pb.Job, int64, error)
}

// ModelRepoClient ModelRepo 服务客户端接口
//
// 提供模型仓库相关的功能，包括模型信息和版本信息的获取。
type ModelRepoClient interface {
	// GetModelAndRevision 获取模型和版本信息
	//
	// 通过调用 ModelRepo 服务的接口来获取模型和版本信息，并转换为内部数据结构。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - h *common.Header：请求头信息，包含用户身份和组织上下文
	// - model *types.UUID：模型ID
	// - revision *types.UUID：模型版本ID
	//
	// 返回值：
	// - *api.ModelInfo：模型基本信息
	// - error：如果用户有权限则返回 nil；如果无权限或获取失败则返回相应错误
	GetModelAndRevision(ctx context.Context, h *common.Header, model, revision *types.UUID) (*api.ModelInfo, error)

	// BatchGetModelUnitWithIDs 批量获取模型单元信息
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - units []*commonapi.ModelUnit：模型单元列表，1-100个
	//
	// 返回值：
	// - map[string]*commonapi.ModelUnitInfo: 成功查询到的模型单元信息映射，key为ID字符串
	// - error: 查询成功返回nil；如果无权限或获取失败则返回相应错误
	BatchGetModelUnitWithIDs(
		ctx context.Context,
		units []*commonapi.ModelUnit,
	) (map[string]*commonapi.ModelUnitInfo, error)
}

// ImageManagerClient ImageManager 服务客户端接口
//
// 提供平台镜像相关能力，例如将镜像ID解析为可拉取的内部 FQIN。
type ImageManagerClient interface {
	// GetImageFQIN 将平台镜像 UUID 解析为内部可拉取的 FQIN。
	//
	// 参数：
	// - ctx context.Context：上下文
	// - h *common.Header：请求头（用于可见性/租户隔离校验）
	// - imageID types.UUID：镜像ID
	//
	// 返回值：
	// - string：镜像 FQIN
	// - error：无权限/不可用/不存在等错误
	GetImageFQIN(ctx context.Context, h *common.Header, imageID types.UUID) (string, error)
}
