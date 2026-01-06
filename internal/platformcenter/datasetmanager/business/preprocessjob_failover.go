package business

import (
	"context"
	"fmt"
	"time"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/bytedance/gopkg/util/logger"
)

const (
	// DefaultInitJobTimeout 默认Init状态任务超时时间
	DefaultInitJobTimeout = 2 * time.Minute
)

// PreprocessJob 适配器，实现internalapi.Job接口
type PreprocessJob struct {
	*api.PreprocessJob
}

// GetID 获取任务ID
func (p *PreprocessJob) GetID() types.UUID {
	return p.ID
}

// GetStatus 获取任务状态
func (p *PreprocessJob) GetStatus() int32 {
	return int32(p.Status)
}

// SetStatus 设置任务状态
func (p *PreprocessJob) SetStatus(status int32) {
	p.Status = types.State(status)
}

// preprocessJobLister 适配器，实现internalapi.JobLister接口
type preprocessJobLister struct {
	preprocessJobManager PreprocessJobManager
}

// NewQueryParams 创建查询参数
func (p *preprocessJobLister) NewQueryParams() interface{} {
	return &api.PreprocessJobQueryParams{
		Paging: types.Paging{
			Page:     1,
			PageSize: 10000, // NonTerminalJobsPageSize
		},
		Statuses: []types.State{
			types.Pending,
			types.Starting,
			types.Scheduling,
			types.Running,
			types.Canceling,
		},
	}
}

// ListJobs 查询任务列表
func (p *preprocessJobLister) ListJobs(ctx context.Context, params interface{}) ([]internalapi.Job, int64, error) {
	list, total, err := p.preprocessJobManager.ListPreprocessJobs(ctx, params.(*api.PreprocessJobQueryParams))
	if err != nil {
		return nil, 0, err
	}

	jobs := make([]internalapi.Job, len(list))
	for i, item := range list {
		jobs[i] = &PreprocessJob{&item.PreprocessJob}
	}
	return jobs, total, nil
}

// preprocessJobUpdater 适配器，实现internalapi.JobUpdater接口
type preprocessJobUpdater struct {
	preprocessJobManager PreprocessJobManager
}

// BatchGetJobsLite 批量获取任务简要信息
func (p *preprocessJobUpdater) BatchGetJobsLite(
	ctx context.Context,
	jobIDs []types.UUID,
) (map[string]internalapi.Job, error) {
	jobs := make(map[string]internalapi.Job)

	preprocessJobs, err := p.preprocessJobManager.BatchGetPreprocessJobLite(ctx, jobIDs)
	if err != nil {
		return nil, err
	}

	for _, job := range preprocessJobs {
		jobs[job.ID.String()] = &PreprocessJob{job}
	}
	return jobs, nil
}

// preprocessJobManagerClient 适配器，实现internalapi.JobManagerClientGetter接口
type preprocessJobManagerClient struct {
	jobClient pbjob.JobManagerServiceClient
}

// GetJobManagerClient 获取JobManager客户端
func (p *preprocessJobManagerClient) GetJobManagerClient() pbjob.JobManagerServiceClient {
	return p.jobClient
}

// PreprocessFailoverManager 处理预处理服务的故障转移逻辑
type PreprocessFailoverManager struct {
	*internalapi.GenericFailoverService
	preprocessJobManager PreprocessJobManager
	versionManager       DatasetVersionManager
	versionRepo          repo.DatasetVersionRepoInterface
	jobLister            *preprocessJobLister
	jobUpdater           *preprocessJobUpdater
	jobManagerClient     *preprocessJobManagerClient
	initJobTimeout       time.Duration
	completeJobTimeout   time.Duration
}

// NewPreprocessFailoverManager 创建一个新的故障转移管理器
func NewPreprocessFailoverManager(
	preprocessJobManager PreprocessJobManager,
	versionManager DatasetVersionManager,
	jobClient pbjob.JobManagerServiceClient,
	comp components.PlatformComponents,
) *PreprocessFailoverManager {
	logger.Info("NewPreprocessFailoverManager called")
	failoverManager := &api2.FailoverManager{
		RedisClient: comp.GetRedis(),
		Components:  comp,
	}

	genericService := internalapi.NewGenericFailoverService(failoverManager)

	jobLister := &preprocessJobLister{preprocessJobManager: preprocessJobManager}
	jobUpdater := &preprocessJobUpdater{preprocessJobManager: preprocessJobManager}
	jobManagerClient := &preprocessJobManagerClient{jobClient: jobClient}

	cfg := comp.GetConfig()
	initJobTimeout := cfg.Dataset.Failover.InitJobTimeout
	if initJobTimeout == 0 {
		initJobTimeout = DefaultInitJobTimeout
	}

	completeJobTimeout := cfg.Dataset.Failover.CompleteJobTimeout
	if completeJobTimeout == 0 {
		completeJobTimeout = DefaultInitJobTimeout
	}

	return &PreprocessFailoverManager{
		GenericFailoverService: genericService,
		preprocessJobManager:   preprocessJobManager,
		versionManager:         versionManager,
		versionRepo:            repo.NewDatasetVersionRepository(),
		jobLister:              jobLister,
		jobUpdater:             jobUpdater,
		jobManagerClient:       jobManagerClient,
		initJobTimeout:         initJobTimeout,
		completeJobTimeout:     completeJobTimeout,
	}
}

// SyncStartupJobs 同步所有非终态任务状态（启动时调用一次）
func (fm *PreprocessFailoverManager) SyncStartupJobs(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Info("SyncStartupJobs called")

	// 获取所有非终态任务
	jobIDs, err := fm.listNonTerminalJobs(ctx)
	if err != nil {
		panic(fmt.Sprintf("Failed to list jobs: %v", err))
	}

	// 同步任务状态
	if err := fm.processFoundJobs(ctx, jobIDs); err != nil {
		return err
	}

	return nil
}

// SyncNonTerminalJobs 同步非终态任务状态（仅处理Init、PreprocessComplete状态）
func (fm *PreprocessFailoverManager) SyncNonTerminalJobs(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Info("SyncNonTerminalJobs called")

	// 处理超时的Init任务
	if err := fm.resumeTimeoutInitJobs(ctx); err != nil {
		logger.Errorf("Failed to resume timeout init jobs: %v", err)
	}

	// 处理超时的PreprocessComplete版本
	if err := fm.resumeTimeoutPreprocessCompleteVersions(ctx); err != nil {
		logger.Errorf("Failed to resume timeout preprocess complete versions: %v", err)
		return err
	}

	return nil
}

// resumeTimeoutPreprocessCompleteVersions 恢复超时的PreprocessComplete版本
func (fm *PreprocessFailoverManager) resumeTimeoutPreprocessCompleteVersions(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Info("resumeTimeoutPreprocessCompleteVersions called")
	// 使用 dedicated completeJobTimeout
	timeout := fm.completeJobTimeout
	beforeTime := time.Now().Add(-timeout)

	versions, err := fm.versionRepo.GetVersionsWithDatasetInfoByStatusesAndTime(
		ctx,
		fm.Components.GetDB(),
		[]types.DatasetVersionState{types.DatasetVersionStatePreprocessComplete},
		beforeTime,
	)
	if err != nil {
		logger.Errorf("Failed to list timeout preprocess complete versions: %v", err)
		return err
	}

	logger.Infof("Found %d timeout preprocess complete versions", len(versions))

	for _, version := range versions {
		versionID, err := types.ParseUUID(version.VersionID)
		if err != nil {
			logger.Errorf("Failed to parse version ID %s: %v", version.VersionID, err)
			continue
		}

		logger.Infof("Resuming preprocess job for version %s", versionID)

		header := &pbcommon.Header{
			User: &pbcommon.User{
				Id: version.OwnerID,
			},
			Context: &pbcommon.Context{
				ProjectId: version.ProjectID,
			},
		}

		// Create a new context with trace info for the async task
		traceInfo, _ := trace.GetTraceInfo(ctx)
		asyncCtx := trace.SetTraceInfo(context.Background(), traceInfo.ID, traceInfo.User)

		// Fetch full version
		fullVersion, err := fm.versionRepo.GetByID(asyncCtx, fm.Components.GetDB(), versionID)
		if err != nil {
			logger.Errorf("Failed to get version %s: %v", versionID, err)
			continue
		}

		if err := fm.versionManager.ContinuePreprocessJobSuccess(asyncCtx, header, fullVersion); err != nil {
			logger.Errorf("Failed to continue preprocess job success handling: %v", err)
		}
	}

	return nil
}

func (fm *PreprocessFailoverManager) processFoundJobs(ctx context.Context, jobIDs []types.UUID) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Found %d jobs to sync", len(jobIDs))
	if len(jobIDs) > 0 {
		logger.Debugf("Jobs to sync: %v", jobIDs)
	}

	// 2. 通过jobManager获取这些任务的当前状态
	if len(jobIDs) > 0 {
		err := fm.updateJobStatuses(ctx, jobIDs)
		if err != nil {
			logger.Errorf("Failed to update job statuses: %v", err)
			return err
		}
	}

	logger.Infof("Successfully synced %d jobs", len(jobIDs))
	return nil
}

// listNonTerminalJobs 列出所有非终态任务
func (fm *PreprocessFailoverManager) listNonTerminalJobs(ctx context.Context) ([]types.UUID, error) {
	logger := trace.GetLogger(ctx)
	logger.Info("listNonTerminalJobs called")
	params := fm.jobLister.NewQueryParams()
	list, _, err := fm.jobLister.ListJobs(ctx, params)
	if err != nil {
		return nil, err
	}

	jobIDs := make([]types.UUID, len(list))
	for i, task := range list {
		jobIDs[i] = task.GetID()
	}

	return jobIDs, nil
}

// updateJobStatuses 更新任务状态
func (fm *PreprocessFailoverManager) updateJobStatuses(ctx context.Context, jobIDs []types.UUID) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("updateJobStatuses called with %d jobs", len(jobIDs))
	pageSize := api2.JobSyncPageSize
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
func (fm *PreprocessFailoverManager) syncJobPage(ctx context.Context, jobIDs []types.UUID) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("syncJobPage called with %d jobs", len(jobIDs))
	// 调用jobManager的ListJobs接口获取任务状态
	resp, err := internalapi.ListJobsFromJobManager(ctx, jobIDs, fm.jobManagerClient.GetJobManagerClient())
	if err != nil {
		panic(fmt.Sprintf("Failed to list jobs from jobmanager: %v", err))
	}

	// 批量获取任务lite详情
	tasks, err := fm.jobUpdater.BatchGetJobsLite(ctx, jobIDs)
	if err != nil {
		panic(fmt.Sprintf("Failed to get job detail for jobs: %v", err))
	}

	// 更新本地任务状态
	for _, job := range resp.GetJobs() {
		jobID, err := types.ParseUUID(job.GetMetadata().GetId())
		if err != nil {
			logger.Errorf("Failed to parse job ID %s: %v", job.GetMetadata().GetId(), err)
			continue
		}

		task, ok := tasks[jobID.String()]
		if !ok {
			logger.Warnf("Task with ID %s not found in taskMap, ignoring", jobID.String())
			continue
		}

		// 如果状态不同，则更新
		newStatus := types.State(job.GetStatus().GetState())
		if task.GetStatus() < int32(newStatus) {
			logger.Infof("Updating job %s status from %d to %d",
				jobID.String(), task.GetStatus(), newStatus)

			if err := fm.preprocessJobManager.UpdateJobStatus(ctx, jobID, newStatus); err != nil {
				if IsConnectionError(err) {
					panic(fmt.Sprintf("Failed to update preprocess job due to DB connection error: %v", err))
				}
				logger.Errorf("Failed to update preprocess job %s: %v", jobID.String(), err)
			}
		}
	}

	return nil
}

// resumeTimeoutInitJobs 恢复超时的Init任务
func (fm *PreprocessFailoverManager) resumeTimeoutInitJobs(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Info("resumeTimeoutInitJobs called")

	// 查询所有Init状态的任务
	params := &api.PreprocessJobQueryParams{
		Paging: types.Paging{
			Page:     1,
			PageSize: 10000,
		},
		Statuses: []types.State{types.Init},
	}

	list, _, err := fm.jobLister.ListJobs(ctx, params)
	if err != nil {
		logger.Errorf("Failed to list init jobs: %v", err)
		return err
	}

	logger.Infof("Found %d init jobs", len(list))

	now := time.Now()
	resumedCount := 0

	// 检查每个Init任务是否超时
	for _, job := range list {
		preprocessJob := job.(*PreprocessJob).PreprocessJob

		// 计算任务创建时间
		createdAt := preprocessJob.CreatedAt
		if createdAt.IsZero() {
			createdAt = preprocessJob.UpdatedAt
		}

		// 检查是否超时
		if now.Sub(createdAt) > fm.initJobTimeout {
			logger.Infof("Found timeout init job %s (created at %v), resuming...",
				preprocessJob.ID, createdAt)

			// 调用ResumeInitJob恢复任务
			if err := fm.preprocessJobManager.ResumeInitJob(ctx, preprocessJob.ID); err != nil {
				if IsConnectionError(err) {
					panic(fmt.Sprintf("Failed to resume init job due to DB connection error: %v", err))
				}
				logger.Errorf("Failed to resume init job %s: %v", preprocessJob.ID, err)
				continue
			}

			logger.Infof("Successfully resumed init job %s", preprocessJob.ID)
			resumedCount++
		}
	}

	logger.Infof("Resumed %d timeout init jobs", resumedCount)
	return nil
}
