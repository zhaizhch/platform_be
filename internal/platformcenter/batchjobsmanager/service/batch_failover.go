// Package service provides the implementation of the batch failover service.
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/manager/handler"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// BatchJob 适配器，实现offlinejob.Job接口
type BatchJob struct {
	*entity.BatchJobsEntity
}

// GetID 获取任务ID
func (b *BatchJob) GetID() types.UUID {
	return b.JobID
}

// GetStatus 获取任务状态
func (b *BatchJob) GetStatus() int32 {
	return b.Status
}

// SetStatus 设置任务状态
func (b *BatchJob) SetStatus(status int32) {
	b.Status = status
}

// batchJobLister 适配器，实现offlinejob.JobLister接口
type batchJobLister struct {
	batchJobsManager manager.BatchJobsManagerInterface
}

// NewQueryParams 创建查询参数
func (b *batchJobLister) NewQueryParams() interface{} {
	return &data.BatchJobListQueryParams{
		BaseQueryParams: data.BaseQueryParams{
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
func (b *batchJobLister) ListJobs(ctx context.Context, params interface{}) ([]offlinejob.Job, int64, error) {
	list, total, err := b.batchJobsManager.ListBatchJobs(ctx, params.(*data.BatchJobListQueryParams))
	if err != nil {
		return nil, 0, err
	}

	jobs := make([]offlinejob.Job, len(list))
	for i, task := range list {
		jobs[i] = &BatchJob{task}
	}
	return jobs, total, nil
}

// batchJobUpdater 适配器，实现offlinejob.JobUpdater接口
type batchJobUpdater struct {
	batchJobsManager manager.BatchJobsManagerInterface
}

// BatchGetJobsLite 批量获取任务简要信息
func (b *batchJobUpdater) BatchGetJobsLite(ctx context.Context,
	jobIDs []types.UUID,
) (map[string]offlinejob.Job, error) {
	tasks, err := b.batchJobsManager.BatchGetJobsLite(ctx, jobIDs)
	if err != nil {
		return nil, err
	}

	taskMap := make(map[string]offlinejob.Job, len(tasks))
	for _, task := range tasks {
		taskMap[task.JobID.String()] = &BatchJob{task}
	}
	return taskMap, nil
}

// BatchUpdateStatus 批量更新任务状态
func (b *batchJobUpdater) BatchUpdateStatus(ctx context.Context, jobs map[string]offlinejob.Job) ([]string, error) {
	// 将map转换为切片
	tasks := make([]*entity.BatchJobsEntity, 0, len(jobs))
	for _, job := range jobs {
		tasks = append(tasks, job.(*BatchJob).BatchJobsEntity)
	}

	updatedTasks, err := b.batchJobsManager.BatchUpdateBatchJobs(ctx, tasks, 0)
	if err != nil {
		return nil, err
	}
	return updatedTasks, nil
}

// batchJobManagerClient 适配器，实现offlinejob.JobManagerClientGetter接口
type batchJobManagerClient struct {
	batchHandler *handler.BatchHandler
}

// GetJobManagerClient 获取JobManager客户端
func (b *batchJobManagerClient) GetJobManagerClient() pbjob.JobManagerServiceClient {
	return b.batchHandler.GetJobManagerClient()
}

// FailoverManager 处理批处理服务的故障转移逻辑
type FailoverManager struct {
	*offlinejob.GenericFailoverService
	batchJobsManager manager.BatchJobsManagerInterface
	batchHandler     *handler.BatchHandler
	jobLister        *batchJobLister
	jobUpdater       *batchJobUpdater
	jobManagerClient *batchJobManagerClient
}

// NewFailoverManager 创建一个新的故障转移管理器
func NewFailoverManager(
	batchJobsManager manager.BatchJobsManagerInterface,
	batchHandler *handler.BatchHandler,
	comp components.PlatformComponents,
) *FailoverManager {
	failoverManager := &api.FailoverManager{
		RedisClient: comp.GetRedis(),
		Components:  comp,
	}

	genericService := offlinejob.NewGenericFailoverService(failoverManager)

	jobLister := &batchJobLister{batchJobsManager: batchJobsManager}
	jobUpdater := &batchJobUpdater{batchJobsManager: batchJobsManager}
	jobManagerClient := &batchJobManagerClient{batchHandler: batchHandler}

	return &FailoverManager{
		GenericFailoverService: genericService,
		batchJobsManager:       batchJobsManager,
		batchHandler:           batchHandler,
		jobLister:              jobLister,
		jobUpdater:             jobUpdater,
		jobManagerClient:       jobManagerClient,
	}
}

// SyncNonTerminalJobs 同步非终态任务状态
func (fm *FailoverManager) SyncNonTerminalJobs(ctx context.Context) error {
	return fm.GenericFailoverService.SyncNonTerminalJobs(ctx, fm.jobLister, fm.jobUpdater, fm.jobManagerClient)
}
