// Package service 包含训练服务的核心业务逻辑
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	api2 "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/handler"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// TrainJob 适配器，实现offlinejob.Job接口
type TrainJob struct {
	*entity.TrainDetailEntity
}

// GetID 获取任务ID
func (t *TrainJob) GetID() types.UUID {
	return t.TrainID
}

// GetStatus 获取任务状态
func (t *TrainJob) GetStatus() int32 {
	return t.TrainStatus
}

// SetStatus 设置任务状态
func (t *TrainJob) SetStatus(status int32) {
	t.TrainStatus = status
}

// trainJobLister 适配器，实现offlinejob.JobLister接口
type trainJobLister struct {
	taskManager manager.TrainTaskManagerInterface
}

// NewQueryParams 创建查询参数
func (t *trainJobLister) NewQueryParams() interface{} {
	return &api2.TrainServiceQueryParams{
		BaseQueryParams: api2.BaseQueryParams{
			Paging: types.Paging{
				Page:     1,
				PageSize: api.NonTerminalJobsPageSize,
			},
			States: []int{
				int(types.Init),       // 0
				int(types.Pending),    // 1
				int(types.Starting),   // 2
				int(types.Scheduling), // 4
				int(types.Running),    // 5
				int(types.Canceling),  // 6
			},
		},
	}
}

// ListJobs 查询任务列表
func (t *trainJobLister) ListJobs(ctx context.Context, params interface{}) ([]offlinejob.Job, int64, error) {
	list, total, err := t.taskManager.ListTasks(ctx, params.(*api2.TrainServiceQueryParams))
	if err != nil {
		return nil, 0, err
	}

	jobs := make([]offlinejob.Job, len(list))
	for i, task := range list {
		jobs[i] = &TrainJob{task}
	}
	return jobs, total, nil
}

// trainJobUpdater 适配器，实现offlinejob.JobUpdater接口
type trainJobUpdater struct {
	taskManager manager.TrainTaskManagerInterface
}

// BatchGetJobsLite 批量获取任务简要信息
func (t *trainJobUpdater) BatchGetJobsLite(ctx context.Context,
	jobIDs []types.UUID,
) (map[string]offlinejob.Job, error) {
	tasks, err := t.taskManager.BatchGetTrainDetailLite(ctx, jobIDs)
	if err != nil {
		return nil, err
	}

	taskMap := make(map[string]offlinejob.Job, len(tasks))
	for _, task := range tasks {
		taskMap[task.TrainID.String()] = &TrainJob{task}
	}
	return taskMap, nil
}

// BatchUpdateStatus 批量更新任务状态
func (t *trainJobUpdater) BatchUpdateStatus(ctx context.Context, jobs map[string]offlinejob.Job) ([]string, error) {
	// 将map转换为切片
	tasks := make([]*entity.TrainDetailEntity, 0, len(jobs))
	for _, job := range jobs {
		tasks = append(tasks, job.(*TrainJob).TrainDetailEntity)
	}

	updatedTasks, err := t.taskManager.BatchUpdateStatus(ctx, tasks)
	if err != nil {
		return nil, err
	}

	// 提取更新后的任务ID
	ids := make([]string, len(updatedTasks))
	for i, task := range updatedTasks {
		ids[i] = task.TrainID.String()
	}
	return ids, nil
}

// trainJobManagerClient 适配器，实现offlinejob.JobManagerClientGetter接口
type trainJobManagerClient struct {
	trainHandler *handler.TrainHandler
}

// GetJobManagerClient 获取JobManager客户端
func (t *trainJobManagerClient) GetJobManagerClient() pbjob.JobManagerServiceClient {
	return t.trainHandler.GetJobManagerClient()
}

// FailoverManager 处理训练服务的故障转移逻辑
type FailoverManager struct {
	*offlinejob.GenericFailoverService
	taskManager      manager.TrainTaskManagerInterface
	trainHandler     *handler.TrainHandler
	jobLister        *trainJobLister
	jobUpdater       *trainJobUpdater
	jobManagerClient *trainJobManagerClient
}

// NewFailoverManager 创建一个新的故障转移管理器
func NewFailoverManager(
	taskMgr manager.TrainTaskManagerInterface,
	trainHandler *handler.TrainHandler,
	comp components.PlatformComponents,
) *FailoverManager {
	failoverManager := &api.FailoverManager{
		RedisClient: comp.GetRedis(),
		Components:  comp,
	}
	genericService := offlinejob.NewGenericFailoverService(failoverManager)

	jobLister := &trainJobLister{taskManager: taskMgr}
	jobUpdater := &trainJobUpdater{taskManager: taskMgr}
	jobManagerClient := &trainJobManagerClient{trainHandler: trainHandler}

	return &FailoverManager{
		GenericFailoverService: genericService,
		taskManager:            taskMgr,
		trainHandler:           trainHandler,
		jobLister:              jobLister,
		jobUpdater:             jobUpdater,
		jobManagerClient:       jobManagerClient,
	}
}

// SyncNonTerminalJobs 同步非终态任务状态
func (fm *FailoverManager) SyncNonTerminalJobs(ctx context.Context) error {
	return fm.GenericFailoverService.SyncNonTerminalJobs(ctx, fm.jobLister, fm.jobUpdater, fm.jobManagerClient)
}
