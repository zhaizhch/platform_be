// Package usecase implements business logic of serving manager
package usecase

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// ServingTaskUsecase define the interface of Serving Task manager
type ServingTaskUsecase interface {
	// InitResourceMap 初始化加速卡资源元信息缓存
	InitResourceMap(ctx context.Context) error
	// CreateServingTask 创建推理任务，返回任务ID
	CreateServingTask(ctx context.Context, task *api.ServingTaskPO) (id *types.UUID, err error)
	// ListServingTask 查询推理任务列表，支持分页和多条件过滤，返回任务列表和总数
	ListServingTask(
		ctx context.Context,
		params *api.ServingTaskQueryParams,
	) ([]*ServingTaskListItem, int64, error)
	// GetTasksForRecover 恢复流程查询（OnlyWithJobID 或 指定IDs）
	GetTasksForRecover(ctx context.Context, arg *api.ServingTaskRecoverQuery) ([]*api.ServingTaskPO, error)
	// FindTasksStuckInSending 查询 deploying+sending 或 scaling+sending 且 updated_at 早于阈值的行（供 leader housekeeping）
	FindTasksStuckInSending(ctx context.Context, minAge time.Duration, limit int) ([]*api.ServingTaskPO, error)
	// RetryDeploySubmitForStuckSending 对 deploying+sending 任务重新构建负载并 SubmitJob（须 ctx 含 header）
	RetryDeploySubmitForStuckSending(ctx context.Context, task *api.ServingTaskPO) error
	// GetServingTaskPO 获取指定ID的推理任务数据库对象
	GetServingTaskPO(ctx context.Context, id types.UUID) (*api.ServingTaskPO, error)
	// GetBatchServingTaskPO 批量获取指定ID的推理任务数据库对象，支持组织和项目过滤
	GetBatchServingTaskPO(
		ctx context.Context,
		ids []types.UUID,
	) ([]*api.ServingTaskPO, error)
	// GetServingTask 获取指定ID的推理任务详情
	GetServingTask(ctx context.Context, id types.UUID) (*ServingTask, error)
	// DeleteServingTask 删除指定ID的推理任务
	DeleteServingTask(ctx context.Context, id types.UUID) error
	// DeleteScopedServingTask 批量删除指定范围(scopeType, scopeID)内的推理任务
	DeleteScopedServingTask(ctx context.Context, scopeType int32, scopeID string) error
	// UpdateServingTask 更新指定ID的推理任务
	UpdateServingTask(ctx context.Context, id types.UUID, update *api.ServingTaskPO) error
	// UpdateTaskStateToScaling 更新任务状态为扩缩容中（仅更新状态，不发送JM）
	// 用于在handler层先更新状态到ongoing_status，然后再判断leader
	UpdateTaskStateToScaling(ctx context.Context, task *api.ServingTaskPO, cancel bool) error
	// ScaleServingTask 对指定ID的推理任务进行扩缩容（仅发送JM，状态已在handler层更新）
	ScaleServingTask(ctx context.Context, task *api.ServingTaskPO) error
	// CancelScaleServingTask 取消指定ID推理任务的扩缩容操作（仅发送JM，状态已在handler层更新）
	CancelScaleServingTask(ctx context.Context, task *api.ServingTaskPO) error
	// StartServingTask 启动指定的推理任务，成功时返回已写入任务的 Job ID（与 JobManager 一致）
	StartServingTask(ctx context.Context, task *api.ServingTaskPO) (jobID types.UUID, err error)
	// StopServingTask 停止指定ID的推理任务
	StopServingTask(ctx context.Context, task *api.ServingTaskPO) error
	// ReportScopedServingTasks 统计指定范围内的推理任务数量
	ReportScopedServingTasks(ctx context.Context, param *api.ServingTaskReportParams) (map[string]int64, error)
	// PublishServingTask 发布指定ID的推理任务为服务
	PublishServingTask(
		ctx context.Context,
		id types.UUID,
		publishParam *api.ServingTaskPublishParams,
	) (*types.UUID, error)

	// ExecuteTaskStateChange 执行任务状态变更逻辑
	ExecuteTaskStateChange(
		ctx context.Context,
		event *common.JobEvent,
		currentState string,
	) (string, *pbjm.JobStatus, error)
	// PostProcessTaskStateChange 执行任务状态变更后置处理
	PostProcessTaskStateChange(ctx context.Context, params *api.PostProcessTaskStateChangeParams) error
	// HandleJobReplicasChanged 处理任务副本数变更事件
	HandleJobReplicasChanged(ctx context.Context, event *common.JobEvent) error
	// ClearJobForTasks 清理指定任务的JobID，更新状态为未部署，并清理实例记录
	ClearJobForTasks(ctx context.Context, tasks map[string]*api.ServingTaskPO) error
	// UpdateInstanceHealthStatus 更新推理任务实例的健康状态
	// 根据健康和不健康实例的数量，计算并更新整体健康状态
	UpdateInstanceHealthStatus(
		ctx context.Context,
		servingID types.UUID,
		healthInfo *api.WorkloadHealthInfo,
	) error
	// UpdateHealthByK8sReadiness 根据 JM 上报的 K8s readyReplicas 更新实例健康态（传已解析的 task，避免仅按 job_id 再查时与 MQ 字符串不一致而静默跳过）
	UpdateHealthByK8sReadiness(ctx context.Context, task *api.ServingTaskPO, readyReplicas int32) error
}

// InferServiceUsecase define the interface of Inference Service manager
type InferServiceUsecase interface {
	// ListInferService 查询推理服务发布列表，支持分页和多条件过滤，返回服务列表和总数
	ListInferService(
		ctx context.Context,
		params *api.InferServiceQueryParams,
	) ([]*InferService, int64, error)
	// AuthorizeInferenceService 发布推理服务是否存在，支持多条件过滤，ModelID精确匹配，返回授权结果和部署模式
	AuthorizeInferenceService(
		ctx context.Context,
		header *common.Header,
		params *api.InferServiceQueryParams,
	) (bool, int32, error)
	// ListInferService2 查询在线推理服务发布列表，返回服务列表和总数（新接口，简化版）
	ListInferService2(
		ctx context.Context,
		header *common.Header,
		params *api.InferServiceQueryParams,
	) ([]*InferService, error)
	// GetInferService 获取指定ID的推理服务发布详情
	GetInferService(ctx context.Context, id types.UUID) (*InferServiceDetail, error)
	// UpdateInferService 更新指定ID的推理服务发布属性
	UpdateInferService(ctx context.Context, id types.UUID, update *api.InferServiceUpdateParams) error
	// DeleteInferService 删除指定ID的推理服务发布
	DeleteInferService(ctx context.Context, id types.UUID) error
	// BatchDeleteInferService 批量删除推理服务发布
	BatchDeleteInferService(
		ctx context.Context,
		ids []types.UUID,
	) (*common.BatchResponse, error)
	// DeleteScopedInferService 批量删除指定范围内的推理服务发布
	// 用于处理三种清理场景：
	// 1. 彻底删除用户 - 删除指定用户的所有推理服务
	// 2. 从组织单元删除用户成员 - 删除用户在指定组织/项目中的推理服务
	// 3. 彻底删除组织单元 - 删除指定组织/项目中的所有推理服务
	DeleteScopedInferService(
		ctx context.Context,
		scopeType types.OwnerType,
		scopeID types.UUID,
		isRemoveMember bool,
		userID int64,
	) error
	// ReportScopedInferServices 按状态统计指定范围(scopeType, scopeID)内的推理服务发布数量
	ReportScopedInferServices(ctx context.Context, param *api.InferServiceReportParams) (map[string]int64, error)
}
