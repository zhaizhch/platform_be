// Package internalapi 提供离线任务相关的通用功能
package internalapi

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"go.uber.org/zap"
)

// Job 任务接口，表示一个通用的任务实体
type Job interface {
	GetID() types.UUID
	GetStatus() int32
	SetStatus(status int32)
}

// JobLister 任务列表查询接口
type JobLister interface {
	NewQueryParams() interface{}
	ListJobs(ctx context.Context, params interface{}) ([]Job, int64, error)
}

// JobUpdater 任务更新接口
type JobUpdater interface {
	BatchGetJobsLite(ctx context.Context, jobIDs []types.UUID) (map[string]Job, error)
	BatchUpdateStatus(ctx context.Context, jobs map[string]Job) ([]string, error)
}

// JobManagerClientGetter JobManager客户端获取接口
type JobManagerClientGetter interface {
	GetJobManagerClient() pbjob.JobManagerServiceClient
}

// GenericFailoverService 通用故障转移服务
type GenericFailoverService struct {
	*api.FailoverManager
}

// NewGenericFailoverService 创建一个新的通用故障转移服务
func NewGenericFailoverService(
	failoverManager *api.FailoverManager,
) *GenericFailoverService {
	return &GenericFailoverService{
		FailoverManager: failoverManager,
	}
}

// SyncNonTerminalJobs 同步非终态任务状态的通用实现
func (gfs *GenericFailoverService) SyncNonTerminalJobs(
	ctx context.Context,
	jobLister JobLister,
	jobUpdater JobUpdater,
	jobManagerClient JobManagerClientGetter,
) error {
	// 1. 获取所有非终态任务
	nonTerminalJobs, err := gfs.listNonTerminalJobs(ctx, jobLister)
	if err != nil {
		zap.S().Errorf("Failed to list non-terminal jobs: %v", err)
		return err
	}

	// 2. 通过jobManager获取这些任务的当前状态
	if len(nonTerminalJobs) > 0 {
		err = gfs.updateJobStatuses(ctx, nonTerminalJobs, jobUpdater, jobManagerClient)
		if err != nil {
			zap.S().Errorf("Failed to update job statuses: %v", err)
			return err
		}
	}

	zap.S().Infof("Successfully synced %d non-terminal jobs", len(nonTerminalJobs))
	return nil
}

// listNonTerminalJobs 列出所有非终态任务的通用实现
func (gfs *GenericFailoverService) listNonTerminalJobs(
	ctx context.Context,
	jobLister JobLister,
) ([]types.UUID, error) {
	// 调用manager接口获取所有非终态任务
	// 终态任务包括: Succeed(7), Failed(8), Cancelled(6) 需要排除这些状态的任务
	// 使用BaseQueryParams中的States字段进行状态过滤
	params := jobLister.NewQueryParams()

	// 通过manager接口查询非终态任务
	list, _, err := jobLister.ListJobs(ctx, params)
	if err != nil {
		return nil, err
	}

	// 提取任务ID列表
	jobIDs := make([]types.UUID, len(list))
	for i, task := range list {
		jobIDs[i] = task.GetID()
	}

	return jobIDs, nil
}

// updateJobStatuses 更新任务状态的通用实现
func (gfs *GenericFailoverService) updateJobStatuses(
	ctx context.Context,
	jobIDs []types.UUID,
	jobUpdater JobUpdater,
	jobManagerClient JobManagerClientGetter,
) error {
	// 分页处理大量任务
	pageSize := api.JobSyncPageSize
	for i := 0; i < len(jobIDs); i += pageSize {
		end := i + pageSize
		if end > len(jobIDs) {
			end = len(jobIDs)
		}

		page := jobIDs[i:end]
		err := gfs.syncJobPage(ctx, page, jobUpdater, jobManagerClient)
		if err != nil {
			return err
		}
	}
	return nil
}

// syncJobPage 同步一页任务的通用实现
func (gfs *GenericFailoverService) syncJobPage(
	ctx context.Context,
	jobIDs []types.UUID,
	jobUpdater JobUpdater,
	jobManagerClient JobManagerClientGetter,
) error {
	// 调用jobManager的ListJobs接口获取任务状态
	resp, err := ListJobsFromJobManager(ctx, jobIDs, jobManagerClient.GetJobManagerClient())
	if err != nil {
		zap.S().Errorf("Failed to list jobs from jobmanager: %v", err)
		return err
	}

	// 批量获取任务lite详情
	tasks, err := jobUpdater.BatchGetJobsLite(ctx, jobIDs)
	if err != nil {
		zap.S().Errorf("Failed to get job detail for jobs: %v", err)
		return err
	}

	if len(tasks) != len(jobIDs) {
		zap.S().Warnf("Number of tasks returned by ListJobsFromJobManager does not match number of jobIDs")
		return fmt.Errorf("number of tasks returned by ListJobsFromJobManager does not match number of jobIDs")
	}

	// 更新本地任务状态
	for _, job := range resp.GetJobs() {
		jobID, err := types.ParseUUID(job.GetMetadata().GetId())
		if err != nil {
			zap.S().Errorf("Failed to parse job ID %s: %v", job.GetMetadata().GetId(), err)
			continue
		}

		task, ok := tasks[jobID.String()]
		if !ok {
			zap.S().Warnf("Task with ID %s not found in taskMap, ignoring", jobID.String())
			continue
		}

		// 如果状态不同，则更新
		if task.GetStatus() < int32(job.GetStatus().GetState()) {
			zap.S().Infof("Updating job %s status from %d to %d",
				jobID.String(), task.GetStatus(), job.GetStatus().GetState())
			task.SetStatus(int32(job.GetStatus().GetState()))
		}
	}

	// 批量更新任务
	_, err = jobUpdater.BatchUpdateStatus(ctx, tasks)
	if err != nil {
		zap.S().Errorf("Failed to update jobs: %v", err)
		return err
	}

	return nil
}
