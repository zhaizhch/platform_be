package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"go.uber.org/zap"
)

// SyncDataFromJobManager 从JobManager同步数据并初始化状态机
// 这是主节点启动时的关键操作，用于同步JM中的任务数据并初始化对应的状态机
// 支持两种场景：
// 1. 初始启动时成为主节点
// 2. 从节点变为主节点时的数据同步
func (s *Service) SyncDataFromJobManager(ctx context.Context) error {
	if !s.isLeader {
		zap.S().Info("Not leader, skip JM data sync")
		return nil
	}

	// 1. 从JM获取所有Serving相关的任务
	jmJobs, err := s.syncJobsFromJM(ctx)
	if err != nil {
		return fmt.Errorf("failed to sync jobs from JM: %w", err)
	}

	// 2. 从数据库获取有JobID的任务
	arg := &api.ServingTaskRecoverQuery{OnlyWithJobID: true}
	dbTasks, err := s.taskMgr.GetTasksForRecover(ctx, arg)
	if err != nil {
		return fmt.Errorf("failed to get tasks from DB: %w", err)
	}

	// 3. 进行对账并在过程中完成FSM初始化
	if len(jmJobs) == 0 || len(dbTasks) == 0 {
		return nil
	}
	return s.reconcileTasks(ctx, jmJobs, dbTasks)
}

// syncJobsFromJM 从JobManager同步任务数据
func (s *Service) syncJobsFromJM(ctx context.Context) ([]*pbjm.Job, error) {
	zap.S().Info("[recover] Syncing serving jobs from JobManager")

	// 创建用于JM调用的Header
	header := util.CreateServiceHeader()

	page := int32(0)         // 0表示第一页
	pageSize := int32(10000) // 默认10000
	cfg := config.GetConfig()
	if cfg != nil && cfg.InferCenter.DataRecovery.PageSize > 0 {
		pageSize = cfg.InferCenter.DataRecovery.PageSize
	}

	var allJobs []*pbjm.Job
	var totalJobs int64
	// 分页获取所有推理任务
	for {
		// 调用JQM客户端的ListJobs方法
		jobs, total, err := s.client.ListJobs(ctx, header, pageSize, page)
		if err != nil {
			return nil, fmt.Errorf("failed to list jobs from JM: %w", err)
		}

		// 第一次查询时记录总数
		if page == 0 && total > 0 {
			totalJobs = total
		}

		// 直接添加JM的Job对象
		allJobs = append(allJobs, jobs...)

		// 检查是否还有更多数据
		if len(jobs) < int(pageSize) {
			// 返回的数据少于页面大小，说明没有更多数据
			break
		}

		// 如果有总数，基于总数判断是否还有更多页
		if totalJobs > 0 {
			totalPages := (totalJobs + int64(pageSize) - 1) / int64(pageSize)
			if int64(page+1) >= totalPages {
				break
			}
		}

		page++
	}

	zap.S().Infow("[recover] Jobs synced from JobManager successfully",
		"totalJobs", len(allJobs),
	)

	return allJobs, nil
}

// reconcileTasks 对账任务：以JM信息为主，更新数据库并初始化FSM
func (s *Service) reconcileTasks(
	ctx context.Context,
	jmJobs []*pbjm.Job,
	dbTasks []*api.ServingTaskPO,
) error {
	zap.S().Infow("[recover] Starting task reconciliation with JobManager",
		"jmJobsCount", len(jmJobs),
		"dbTasksWithJobCount", len(dbTasks),
	)

	// 构建数据库任务的映射表，以ID为key
	dbTaskMap := make(map[string]*api.ServingTaskPO)
	for _, task := range dbTasks {
		dbTaskMap[task.ID.String()] = task
	}

	var errCount int
	// 处理JM中的每个Job，以JM信息为主进行同步
	missingTaskMap := make(map[string]string) // inferID -> jobID 映射，待批量查询的任务
	for _, jmJob := range jmJobs {
		if jmJob.Metadata == nil || jmJob.Metadata.Id == "" {
			zap.S().Debugw("[recover] Skipping JobManager job with invalid metadata",
				"job", jmJob,
			)
			continue
		}

		inferID := jmJob.Metadata.WorkloadId
		jobID := jmJob.Metadata.Id
		jobUUID := types.MustParseUUID(jobID)

		// 检查数据库中是否存在对应的任务
		dbTask, exists := dbTaskMap[inferID]
		if exists {
			// 情况1：数据库中存在任务，需要同步状态和JobID
			err := s.syncTaskWithJobInfo(ctx, dbTask, jmJob.Status, jobUUID)
			if err != nil {
				zap.S().Errorw("[recover] Failed to sync task with job info",
					"jobID", jobID,
					"taskID", inferID,
					"error", err,
				)
				// 先继续处理其他任务，避免一个任务失败导致整个流程中断
				// 这样可以尝试先同步一些任务，recover失败重启后可以减少一些数据同步
				errCount++
				if errCount > 10 {
					break
				}
			}
			// 从待清理集合中移除
			delete(dbTaskMap, inferID)
		} else {
			// 情况2：数据库中不存在任务有这个jobID，记录到待查询列表
			missingTaskMap[inferID] = jobID
		}
	}

	// 批量处理缺失的任务
	if len(missingTaskMap) > 0 {
		err := s.handleMissingTasksBatch(ctx, missingTaskMap, jmJobs)
		if err != nil {
			zap.S().Errorw("[recover] Failed to handle missing tasks batch", "error", err)
			return err
		}
	}

	// 情况3：数据库中存在但JM中不存在的任务，清理JobID
	return s.taskMgr.ClearJobForTasks(ctx, dbTaskMap)
}

// syncTaskWithJobInfo 同步任务与Job信息，更新数据库并初始化FSM
func (s *Service) syncTaskWithJobInfo(
	ctx context.Context,
	dbTask *api.ServingTaskPO,
	jobStatus *pbjm.JobStatus,
	jobUUID types.UUID,
) error {
	jobIDChanged := dbTask.JobID != jobUUID

	if jobIDChanged {
		// 按设计，基本不可能出现这种情况，除非DB被手动改过
		return s.handleJobIDChanged(ctx, dbTask, jobStatus, jobUUID)
	}

	return s.handleJobIDUnchanged(ctx, dbTask, jobStatus, jobUUID)
}

// handleJobIDChanged 处理JobID变化的情况
func (s *Service) handleJobIDChanged(
	ctx context.Context,
	dbTask *api.ServingTaskPO,
	jobStatus *pbjm.JobStatus,
	jobUUID types.UUID,
) error {
	zap.S().Infow("[recover] JobID changed, using JobStatus directly",
		"taskID", dbTask.ID,
		"oldJobID", dbTask.JobID,
		"newJobID", jobUUID,
	)

	dbTask.JobID = jobUUID

	newStateStr, err := fsm.InferNewStateFromJobStatus("", jobStatus.State, jobStatus)
	if err != nil {
		return fmt.Errorf("failed to infer new state: %w", err)
	}

	// 解析状态字符串为State和Ongoing
	state, ongoing, err := fsm.DecodeFromStateString(newStateStr)
	if err != nil {
		return fmt.Errorf("failed to decode state string: %w", err)
	}

	// 更新数据库
	params := &api.PostProcessTaskStateChangeParams{
		TaskID:    dbTask.ID,
		JobID:     jobUUID.String(),
		State:     state,
		Ongoing:   ongoing,
		JobStatus: jobStatus,
	}

	if err := s.taskMgr.PostProcessTaskStateChange(ctx, params); err != nil {
		return fmt.Errorf("failed to post process task state change: %w", err)
	}

	// 初始化状态机
	s.initializeStateMachineWithTask(
		jobUUID,
		dbTask.ID,
		state,
		ongoing,
	)

	return nil
}

// handleJobIDUnchanged 处理JobID不变的情况
func (s *Service) handleJobIDUnchanged(
	ctx context.Context,
	dbTask *api.ServingTaskPO,
	jobStatus *pbjm.JobStatus,
	jobUUID types.UUID,
) error {
	// 检查状态和副本数是否有变化
	currentStateStr := fsm.MapTaskStateToFSMState(
		api.ServingTaskState(dbTask.State),
		api.ServingOngoingStatus(dbTask.OngoingStatus),
	)

	newStateStr, err := fsm.InferNewStateFromJobStatus(currentStateStr, jobStatus.State, jobStatus)
	if err != nil {
		return fmt.Errorf("failed to infer new state: %w", err)
	}

	// 检查是否需要更新数据库
	if !s.shouldUpdateDatabase(dbTask, currentStateStr, newStateStr, jobStatus) {
		zap.S().Debugw("[recover] No changes detected, skipping database update",
			"taskID", dbTask.ID,
			"jobID", jobUUID,
		)

		// 只初始化状态机，不更新数据库
		s.initializeStateMachineWithTask(
			jobUUID,
			dbTask.ID,
			api.ServingTaskState(dbTask.State),
			api.ServingOngoingStatus(dbTask.OngoingStatus),
		)
		return nil
	}

	// 解析状态字符串为State和Ongoing
	state, ongoing, err := fsm.DecodeFromStateString(newStateStr)
	if err != nil {
		return fmt.Errorf("failed to decode state string: %w", err)
	}

	// 需要更新数据库
	params := &api.PostProcessTaskStateChangeParams{
		TaskID:    dbTask.ID,
		JobID:     jobUUID.String(),
		State:     state,
		Ongoing:   ongoing,
		JobStatus: jobStatus,
	}

	if err := s.taskMgr.PostProcessTaskStateChange(ctx, params); err != nil {
		return fmt.Errorf("failed to post process task state change: %w", err)
	}

	// 初始化状态机
	s.initializeStateMachineWithTask(
		jobUUID,
		dbTask.ID,
		state,
		ongoing,
	)

	return nil
}

// shouldUpdateDatabase 检查是否需要更新数据库
func (s *Service) shouldUpdateDatabase(
	dbTask *api.ServingTaskPO,
	currentStateStr, newStateStr string,
	jobStatus *pbjm.JobStatus,
) bool {
	// 检查状态是否变化
	if currentStateStr != newStateStr {
		zap.S().Debugw("[recover] State changed",
			"taskID", dbTask.ID,
			"oldState", currentStateStr,
			"newState", newStateStr,
		)
		return true
	}

	if dbTask.RuntimeInstance == nil || jobStatus == nil {
		return false
	}

	// TODO: 检查P和D副本数是否变化
	if dbTask.RuntimeInstance.ActualReplicas != jobStatus.ReadyReplicas {
		zap.S().Debugw("[recover] ReadyReplicas changed",
			"taskID", dbTask.ID,
			"oldReadyReplicas", dbTask.RuntimeInstance.ActualReplicas,
			"newReadyReplicas", jobStatus.ReadyReplicas,
		)
		return true
	}

	return false
}

// handleMissingTasksBatch 批量处理数据库中缺失的任务
func (s *Service) handleMissingTasksBatch(
	ctx context.Context,
	missingTaskMap map[string]string, // inferID -> jobID
	jmJobs []*pbjm.Job,
) error {
	// 从 map 中提取 UUID 列表用于批量查询
	pendingIDs := make([]types.UUID, 0, len(missingTaskMap))
	for inferID := range missingTaskMap {
		uid := types.MustParseUUID(inferID)
		pendingIDs = append(pendingIDs, uid)
	}

	zap.S().Infow("[recover] Fetching missing tasks by IDs for FSM initialization", "count", len(pendingIDs))
	arg := &api.ServingTaskRecoverQuery{IDs: pendingIDs}
	tasks, err := s.taskMgr.GetTasksForRecover(ctx, arg)
	if err != nil {
		return fmt.Errorf("failed to get tasks from DB: %w", err)
	}

	// 构建JM Jobs的映射，便于查找对应的JobStatus
	jmJobMap := make(map[string]*pbjm.Job)
	for _, jmJob := range jmJobs {
		if jmJob.Metadata != nil && jmJob.Metadata.WorkloadId != "" {
			jmJobMap[jmJob.Metadata.WorkloadId] = jmJob
		}
	}

	// 处理每个查询到的任务
	for _, taskPO := range tasks {
		inferID := taskPO.ID.String()
		jobID := missingTaskMap[inferID]
		jobUUID := types.MustParseUUID(jobID)

		// 获取对应的JM Job信息
		jmJob, exists := jmJobMap[inferID]
		if !exists {
			zap.S().Warnw("[recover] JM Job not found for task",
				"taskID", inferID,
				"jobID", jobID,
			)
			continue
		}

		// 直接调用handleJobIDChanged处理，减少代码冗余
		if err := s.handleJobIDChanged(ctx, taskPO, jmJob.Status, jobUUID); err != nil {
			zap.S().Errorw("[recover] Failed to handle missing task",
				"taskID", inferID,
				"jobID", jobID,
				"error", err,
			)
			continue
		}
	}

	return nil
}
