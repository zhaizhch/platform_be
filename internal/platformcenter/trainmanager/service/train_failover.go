// Package service 包含训练服务的核心业务逻辑
package service

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/infra/external"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"go.uber.org/zap"
)

// FailoverManager 处理训练服务的故障转移逻辑
type FailoverManager struct {
	*api.FailoverManager
	service *TrainService
}

// NewFailoverManager 创建一个新的故障转移管理器
func NewFailoverManager(service *TrainService, comp components.PlatformComponents) *FailoverManager {
	return &FailoverManager{
		FailoverManager: &api.FailoverManager{
			RedisClient: comp.GetRedis(),
			Service:     service,
			Components:  comp,
		},
		service: service,
	}
}

// AcquireLock 获取分布式锁
func (fm *FailoverManager) AcquireLock(ctx context.Context,
	lockKey string,
	expiry time.Duration,
) (bool, error) {
	return fm.FailoverManager.AcquireLock(ctx, lockKey, expiry)
}

// SyncNonTerminalJobs 同步非终态任务状态
func (fm *FailoverManager) SyncNonTerminalJobs(ctx context.Context) error {
	// 1. 获取所有非终态任务
	nonTerminalJobs, err := fm.listNonTerminalJobs(ctx)
	if err != nil {
		zap.S().Errorf("Failed to list non-terminal jobs: %v", err)
		return err
	}

	// 2. 通过jobManager获取这些任务的当前状态
	if len(nonTerminalJobs) > 0 {
		err = fm.updateJobStatuses(ctx, nonTerminalJobs)
		if err != nil {
			zap.S().Errorf("Failed to update job statuses: %v", err)
			return err
		}
	}

	zap.S().Infof("Successfully synced %d non-terminal jobs", len(nonTerminalJobs))
	return nil
}

// listNonTerminalJobs 列出所有非终态任务
func (fm *FailoverManager) listNonTerminalJobs(ctx context.Context) ([]types.UUID, error) {
	// 调用manager接口获取所有非终态任务
	// 终态任务包括: Succeed(7), Failed(8), Cancelled(6) 需要排除这些状态的任务
	// 使用BaseQueryParams中的States字段进行状态过滤
	params := &common.TrainServiceQueryParams{
		BaseQueryParams: common.BaseQueryParams{
			Paging: types.Paging{
				Page:     1,
				PageSize: api.NonTerminalJobsPageSize, // 一次性获取所有任务，后续可以考虑分页处理
			},
			States: []int{ // 指定需要查询的状态列表（排除终态）
				int(types.Init),       // 0
				int(types.Pending),    // 1
				int(types.Starting),   // 2
				int(types.Scheduling), // 4
				int(types.Running),    // 5
				int(types.Canceling),  // 6
			},
		},
	}

	// 通过manager接口查询非终态任务
	list, _, err := fm.service.taskMgr.ListTasks(ctx, params)
	if err != nil {
		return nil, err
	}

	// 提取任务ID列表
	jobIDs := make([]types.UUID, len(list))
	for i, task := range list {
		jobIDs[i] = task.TrainID
	}

	return jobIDs, nil
}

// updateJobStatuses 更新任务状态
func (fm *FailoverManager) updateJobStatuses(ctx context.Context, jobIDs []types.UUID) error {
	// 分页处理大量任务
	pageSize := api.JobSyncPageSize
	for i := 0; i < len(jobIDs); i += pageSize {
		end := i + pageSize
		if end > len(jobIDs) {
			end = len(jobIDs)
		}

		page := jobIDs[i:end]
		err := fm.syncJobPage(ctx, page)
		if err != nil {
			return err
		}
	}
	return nil
}

// syncJobPage 同步一页任务
func (fm *FailoverManager) syncJobPage(ctx context.Context, jobIDs []types.UUID) error {
	// 调用jobManager的ListJobs接口获取任务状态
	resp, err := fm.ListJobsFromJobManager(ctx, jobIDs)
	if err != nil {
		zap.S().Errorf("Failed to list jobs from jobmanager: %v", err)
		return err
	}

	// 批量获取任务lite详情
	tasks, err := fm.service.taskMgr.BatchGetTrainDetailLite(ctx, jobIDs)
	if err != nil {
		zap.S().Errorf("Failed to get train detail for jobs: %v", err)
		return err
	}
	if len(tasks) != len(jobIDs) {
		zap.S().Warnf("Number of tasks returned by ListJobsFromJobManager does not match number of jobIDs")
		return fmt.Errorf("number of tasks returned by ListJobsFromJobManager does not match number of jobIDs")
	}
	// 将tasks 转换成 map[string]*entity.TrainDetailEntity
	// key为任务ID字符串，value为任务实体
	taskMap := make(map[string]*entity.TrainDetailEntity, len(jobIDs))
	for _, task := range tasks {
		taskMap[task.TrainID.String()] = task
	}

	// 更新本地任务状态
	for _, job := range resp.GetJobs() {
		trainID, err := types.ParseUUID(job.GetMetadata().GetId())
		if err != nil {
			zap.S().Errorf("Failed to parse train ID %s: %v", job.GetMetadata().GetId(), err)
			continue
		}

		task, ok := taskMap[trainID.String()]
		if !ok {
			zap.S().Warnf("Task with ID %s not found in taskMap, ignoring", trainID.String())
			continue
		}

		// 如果状态不同，则更新
		if task.TrainStatus < int32(job.GetStatus().GetState()) {
			zap.S().Infof("Updating train task %s status from %d to %d",
				trainID.String(), task.TrainStatus, job.GetStatus().GetState())
			task.TrainStatus = int32(job.GetStatus().GetState())
		}
	}

	// 批量更新任务
	_, err = fm.service.taskMgr.BatchUpdateStatus(ctx, tasks)
	if err != nil {
		zap.S().Errorf("Failed to update train tasks: %v", err)
		return err
	}

	return nil
}

// ListJobsFromJobManager 调用jobManager获取任务列表
func (fm *FailoverManager) ListJobsFromJobManager(ctx context.Context,
	jobIDs []types.UUID,
) (*pbjob.ListJobsResponse, error) {
	// 构造请求头
	// todo 附带token
	header := &pbcommon.Header{
		Token: env.GetServiceTokenWithPrefix(),
		Context: &pbcommon.Context{
			InManagementMode: true,
		},
	}
	paging := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: util.SafeIntToInt32(len(jobIDs)),
	}

	// 通过 TrainService 的 trainHandler 获取 jmClient
	jmClient := fm.service.trainHandler.GetJobManagerClient()
	if jmClient == nil {
		zap.S().Errorf("JobManager client is not available in trainHandler")
		return nil, fmt.Errorf("JobManager client is not available in trainHandler")
	}

	// 调用jobManager的ListJobs接口
	resp, err := external.ListJobs(ctx, header, paging, jobIDs, jmClient)
	if err != nil {
		zap.S().Errorf("Failed to list jobs from jobmanager: %v", err)
		return nil, err
	}

	return resp, nil
}
