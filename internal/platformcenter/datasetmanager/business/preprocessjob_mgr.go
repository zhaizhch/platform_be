package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	pathutils "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/pathutils"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// preprocessJobManager 预处理任务管理业务实现
type preprocessJobManager struct {
	db                *gorm.DB
	preprocessRepo    repo.PreprocessJobRepoInterface
	versionRepo       repo.DatasetVersionRepoInterface
	versionSourceRepo repo.DatasetVersionSourceRepoInterface
	datasetRepo       repo.DatasetRepoInterface
}

// NewPreprocessJobManager 创建预处理任务管理业务实例
func NewPreprocessJobManager(db *gorm.DB) PreprocessJobManager {
	return &preprocessJobManager{
		db:                db,
		preprocessRepo:    repo.NewPreprocessJobRepository(),
		versionRepo:       repo.NewDatasetVersionRepository(),
		versionSourceRepo: repo.NewDatasetVersionSourceRepository(),
		datasetRepo:       repo.NewDatasetRepository(),
	}
}

// CreatePreprocessJobWithVersion creates a preprocess job along with a new version in a transaction
func (pm *preprocessJobManager) CreatePreprocessJobWithVersion(
	ctx context.Context,
	req *PreprocessJobCreationRequest,
) (*JobCreationResult, error) {
	logger := trace.GetLogger(ctx)

	// 1. 获取原始数据集和版本信息
	originalDataset, originalVersion, err := pm.getOriginalDatasetAndVersion(ctx, req)
	if err != nil {
		return nil, err
	}

	// 2. 检查用户权限和输入大小
	if err := pm.validateRequest(req, originalDataset); err != nil {
		return nil, err
	}

	inputSizeBytes := pm.calculateInputSizeBytes(req, originalVersion)

	// Build the K8s job object
	sourceID := types.NewUUID()
	preprocessJobID := types.NewUUID()
	// 获取输入路径（预处理前版本的存储路径）
	inputPath := originalVersion.StoragePath

	// 生成目标存储路径
	outputPath := pathutils.GenerateTargetStoragePath(sourceID)

	// 生成软链接路径
	softLinkPath := pathutils.GenerateSoftLinkPath(
		req.OrgID,
		req.ProjID,
		req.UserID,
		req.OriginalDatasetID,
		req.OriginalVersionID,
	)

	// Build the K8s job context and create the job
	jobCtx := &PreprocessK8sJobCreationContext{
		Ctx:               ctx,
		OrgID:             req.OrgID,
		ProjID:            req.ProjID,
		UserID:            req.UserID,
		OriginalDatasetID: req.OriginalDatasetID,
		OriginalVersionID: req.OriginalVersionID,
		ComputingQuota:    req.ComputingQuota,
		OriginalDataset:   originalDataset,
		OriginalVersion:   originalVersion,
		PreprocessJobID:   preprocessJobID,
		SourceID:          sourceID,
		InputPath:         inputPath,
		OutputPath:        outputPath,
		SoftLinkPath:      softLinkPath,
	}
	job, buildErr := BuildPreprocessK8sJob(ctx, jobCtx)
	if buildErr != nil {
		logger := trace.GetLogger(ctx)
		logger.Errorf("Failed to build K8s job for preprocess job %s: %v", preprocessJobID, buildErr)
		return nil, NewErrInternal(fmt.Errorf("failed to build K8s job: %w", buildErr))
	}
	_ = job

	// 3. 在同一个事务中创建新版本和预处理任务
	ctxc := &PreprocessJobCreationContext{
		Ctx:             ctx,
		Req:             req,
		OriginalDataset: originalDataset,
		OriginalVersion: originalVersion,
		InputSizeBytes:  inputSizeBytes,
		PreprocessJobID: preprocessJobID,
		SourceID:        sourceID,
		InputPath:       inputPath,
		OutputPath:      outputPath,
		SoftLinkPath:    softLinkPath,
	}
	newVersionID, err := pm.createVersionAndJobInTransaction(ctxc)
	if err != nil {
		logger.Errorf("Failed to create preprocess job in transaction: %v", err)
		return nil, err
	}

	// TODO: wy 实际实现中应该调用JM服务
	logger.Infof("Fake calling JM for preprocess job %s", preprocessJobID)

	// 4. 更新预处理任务状态为Pending
	if err := pm.updateJobStatusToPending(ctx, preprocessJobID); err != nil {
		logger.Errorf("Failed to update preprocess job status to pending: %v", err)
		return nil, err
	}

	// 5. 返回响应
	result := &JobCreationResult{
		ID:        preprocessJobID,
		VersionID: newVersionID,
	}

	logger.Infof("Successfully created preprocess job %s for new version %s",
		preprocessJobID, newVersionID)
	return result, nil
}

// getOriginalDatasetAndVersion 获取原始数据集和版本信息
func (pm *preprocessJobManager) getOriginalDatasetAndVersion(
	ctx context.Context,
	req *PreprocessJobCreationRequest,
) (*DatasetDetailResult, *api.DatasetVersion, error) {
	// 直接从数据集仓库获取数据集
	dataset, err := pm.datasetRepo.GetByID(ctx, pm.db, req.OriginalDatasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewErrNotFound("dataset", req.OriginalDatasetID.String())
		}
		return nil, nil, NewErrInternal(err)
	}

	// 构建DatasetDetailResult结构
	originalDataset := &DatasetDetailResult{
		Dataset: dataset,
	}

	// 直接从版本仓库获取版本
	originalVersion, err := pm.versionRepo.GetByID(ctx, pm.db, req.OriginalVersionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewErrNotFound("version", req.OriginalVersionID.String())
		}
		return nil, nil, NewErrInternal(err)
	}

	return originalDataset, originalVersion, nil
}

// validateRequest 检查用户权限
func (pm *preprocessJobManager) validateRequest(
	req *PreprocessJobCreationRequest,
	originalDataset *DatasetDetailResult,
) error {
	if originalDataset.Dataset.OwnerID != req.UserID {
		return NewErrPermissionDenied("dataset", req.OriginalDatasetID.String())
	}
	return nil
}

// calculateInputSizeBytes 计算输入大小
func (pm *preprocessJobManager) calculateInputSizeBytes(
	req *PreprocessJobCreationRequest,
	originalVersion *api.DatasetVersion,
) (inputSizeBytes int64) {
	inputSizeBytes = *originalVersion.TotalSizeBytes
	if req.SizeBytes != 0 {
		inputSizeBytes = req.SizeBytes
	}
	return inputSizeBytes
}

// createVersionAndJobInTransaction 在事务中创建新版本和预处理任务
func (pm *preprocessJobManager) createVersionAndJobInTransaction(
	ctxc *PreprocessJobCreationContext,
) (newVersionID types.UUID, err error) {
	err = pm.db.Transaction(func(tx *gorm.DB) error {
		// 创建version source
		vsctx := &VersionSourceCreationContext{
			Ctx:        ctxc.Ctx,
			Tx:         tx,
			SourceID:   ctxc.SourceID,
			OutputPath: ctxc.OutputPath,
		}
		versionSource, err := pm.createVersionSource(vsctx)
		if err != nil {
			return err
		}

		// 创建新版本
		vctx := &VersionCreationContext{
			Ctx:             ctxc.Ctx,
			Tx:              tx,
			Req:             ctxc.Req,
			OriginalDataset: ctxc.OriginalDataset,
			OriginalVersion: ctxc.OriginalVersion,
			VersionSource:   versionSource,
			SoftLink:        ctxc.SoftLinkPath,
			InputSizeBytes:  ctxc.InputSizeBytes,
		}
		newVersionID, err = pm.createVersion(vctx)
		if err != nil {
			return err
		}

		// 创建预处理任务
		ptx := &PreprocessJobCreationTxContext{
			Ctx:             ctxc.Ctx,
			Tx:              tx,
			Req:             ctxc.Req,
			OriginalDataset: ctxc.OriginalDataset,
			NewVersionID:    newVersionID,
			PreprocessJobID: ctxc.PreprocessJobID,
			InputSizeBytes:  ctxc.InputSizeBytes,
		}
		_, _, err = pm.createPreprocessJobInTransaction(ptx)
		if err != nil {
			return err
		}

		return nil
	})

	return newVersionID, err
}

// createVersionSource 创建版本源
func (pm *preprocessJobManager) createVersionSource(
	vsctx *VersionSourceCreationContext,
) (*api.DatasetVersionSource, error) {
	logger := trace.GetLogger(vsctx.Ctx)
	versionSource := &api.DatasetVersionSource{
		BaseModel: types.BaseModel{
			ID:        vsctx.SourceID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		FileStoragePath: vsctx.OutputPath,
	}
	if err := pm.versionSourceRepo.Create(vsctx.Ctx, vsctx.Tx, versionSource); err != nil {
		logger.Errorf("Failed to create version source: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
	}
	return versionSource, nil
}

// createVersion 创建新版本
func (pm *preprocessJobManager) createVersion(
	vctx *VersionCreationContext,
) (types.UUID, error) {
	logger := trace.GetLogger(vctx.Ctx)
	_ = vctx.OriginalDataset
	newVersion := &api.DatasetVersion{
		DatasetID:      vctx.Req.OriginalDatasetID,
		Name:           vctx.Req.VersionName,
		Description:    vctx.OriginalVersion.Description,
		InputSizeBytes: vctx.InputSizeBytes,
		Status:         types.DatasetVersionStateEmpty, // 新版本初始状态为EMPTY
		ImportMethod:   types.DatasetImportMethodPreprocess,
		SourceID:       vctx.VersionSource.ID,
		StoragePath:    vctx.SoftLink,
		ExtraInfo:      vctx.OriginalVersion.ExtraInfo,
	}

	// Create version record
	if err := pm.versionRepo.Create(vctx.Ctx, vctx.Tx, newVersion); err != nil {
		// Check for unique constraint violation
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			logger.Errorf("Unique constraint violation when creating dataset version: %v", err)
			return types.UUID{}, NewErrAlreadyExists("dataset version")
		}
		logger.Errorf("Failed to create version: %v", err)
		return types.UUID{}, NewErrInternal(fmt.Errorf("failed to create version: %w", err))
	}

	return newVersion.ID, nil
}

// createPreprocessJobInTransaction 在事务中创建预处理任务
func (pm *preprocessJobManager) createPreprocessJobInTransaction(
	ptx *PreprocessJobCreationTxContext,
) (*api.PreprocessJob, *types.UUID, error) {
	_ = ptx.Tx
	// 准备计算配额
	computingQuotaBytes, err := json.Marshal(ptx.Req.ComputingQuota)
	if err != nil {
		return nil, nil, NewErrValidation("computing_quota", "failed to marshal computing quota")
	}

	// 解析队列ID
	queueID, err := types.ParseUUID(ptx.Req.QueueID)
	if err != nil {
		return nil, nil, NewErrValidation("queue_id", "invalid queue_id format")
	}

	// 创建预处理任务
	preprocessJob := &api.PreprocessJob{
		BaseModel: types.BaseModel{
			ID:        ptx.PreprocessJobID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:               ptx.Req.JobName,
		CreatorID:          ptx.Req.UserID,
		OrganizationID:     ptx.Req.OrgID,
		ProjectID:          ptx.Req.ProjID,
		ClusterID:          ptx.OriginalDataset.Dataset.ClusterID,
		DatasetID:          ptx.Req.OriginalDatasetID,
		VersionID:          ptx.Req.OriginalVersionID,
		TargetVersionID:    ptx.NewVersionID,
		Category:           api.DatasetCategory(ptx.OriginalDataset.Dataset.Category),
		Format:             api.DatasetFormat(ptx.OriginalDataset.Dataset.Format),
		Purpose:            string(ptx.OriginalDataset.Dataset.Purpose),
		Status:             types.Init, // 初始状态为Init
		ComputingQuotaItem: computingQuotaBytes,
		QueueID:            queueID,
		InputSizeBytes:     ptx.InputSizeBytes, // Use the correct inputSizeBytes value
		Description:        &ptx.Req.Description,
	}

	createdResult, err := pm.CreatePreprocessJob(ptx.Ctx, preprocessJob)
	if err != nil {
		return nil, nil, NewErrInternal(fmt.Errorf("failed to create preprocess job: %w", err))
	}

	// Set the ID from the created result
	preprocessJob.ID = createdResult.ID

	return preprocessJob, &createdResult.ID, nil
}

// updateJobStatusToPending 更新预处理任务状态为Pending
func (pm *preprocessJobManager) updateJobStatusToPending(
	ctx context.Context,
	preprocessJobID types.UUID,
) error {
	logger := trace.GetLogger(ctx)

	return pm.db.Transaction(func(tx *gorm.DB) error {
		// 更新预处理任务状态为Pending
		_, updateErr := pm.preprocessRepo.BatchUpdateStatus(ctx, tx, []types.UUID{preprocessJobID}, types.Pending)
		if updateErr != nil {
			logger.Errorf("Failed to update preprocess job status to pending: %v", updateErr)
			return NewErrInternal(updateErr)
		}
		logger.Infof("Successfully updated preprocess job %s status to Pending", preprocessJobID)
		return nil
	})
}

// CreatePreprocessJob 创建预处理任务
func (pm *preprocessJobManager) CreatePreprocessJob(
	ctx context.Context,
	req *api.PreprocessJob,
) (*JobCreationResult, error) {
	// Create the preprocess job in database
	if err := pm.preprocessRepo.Create(ctx, pm.db, req); err != nil {
		return nil, NewErrInternal(fmt.Errorf("failed to create preprocess job: %w", err))
	}

	// Return the creation result
	result := &JobCreationResult{
		ID:        req.ID,
		VersionID: req.TargetVersionID,
	}

	return result, nil
}

// GetPreprocessJobLite 获取预处理任务信息
func (pm *preprocessJobManager) GetPreprocessJobLite(
	ctx context.Context,
	preprocessID types.UUID,
) (*api.PreprocessJob, error) {
	// 从数据库中获取预处理任务信息
	preprocessJob, err := pm.preprocessRepo.GetByID(ctx, pm.db, preprocessID)
	if err != nil {
		return nil, err
	}

	return preprocessJob, nil
}

// UpdatePreprocessJob 更新预处理任务
func (pm *preprocessJobManager) UpdatePreprocessJob(
	ctx context.Context,
	job *api.PreprocessJob,
) error {
	// 更新预处理任务
	if err := pm.preprocessRepo.Update(ctx, pm.db, job); err != nil {
		return NewErrInternal(err)
	}

	return nil
}

// GetPreprocessJob 获取预处理任务详情
func (pm *preprocessJobManager) GetPreprocessJob(
	ctx context.Context,
	header *pbcommon.Header,
	preprocessID types.UUID,
) (*PreprocessJobWithNames, error) {
	logger := trace.GetLogger(ctx)
	// 从数据库中获取预处理任务详情
	preprocessJob, err := pm.preprocessRepo.GetByID(ctx, pm.db, preprocessID)
	if err != nil {
		return nil, err
	}

	// If not in management mode, check ownership
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode && preprocessJob.CreatorID != header.GetUser().Id {
		// Return permission denied
		logger.Errorf("you are not allowed to get preprocess job owned by others, management mode: %v", mgmtMode)
		return nil, api2.ErrPermissionDenied
	}

	// TODO: wy 获取对应的名称，并替换
	result := &PreprocessJobWithNames{
		PreprocessJob:     preprocessJob,
		CreatorName:       "real_creator_name",
		OrganizationName:  "real_organization_name",
		ProjectName:       "real_project_name",
		DatasetName:       "real_dataset_name",
		VersionName:       "real_version_name",
		TargetVersionName: "real_target_version_name",
	}

	return result, nil
}

// ListPreprocessJobs 获取预处理任务列表
func (pm *preprocessJobManager) ListPreprocessJobs(
	ctx context.Context,
	req *api.PreprocessJobQueryParams,
) ([]*PreprocessJobListItem, int64, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("ListPreprocessJobs called with params: %+v", req)

	// Get preprocess jobs from repository
	preprocessJobs, total, err := pm.preprocessRepo.List(ctx, pm.db, req)
	if err != nil {
		logger.Errorf("Failed to list preprocess jobs: %v", err)
		return nil, 0, NewErrInternal(err)
	}

	// Convert to list items
	items := make([]*PreprocessJobListItem, len(preprocessJobs))
	for i, job := range preprocessJobs {
		items[i] = &PreprocessJobListItem{
			PreprocessJob: *job,
			// TODO: wy 获取对应的名称信息
			OrganizationName:  "real_organization_name",
			ProjectName:       "real_project_name",
			CreatorName:       "real_creator_name",
			DatasetName:       "real_dataset_name",
			VersionName:       "real_version_name",
			TargetVersionName: "real_target_version_name",
		}
	}

	return items, total, nil
}

// BatchCancelPreprocess 批量取消预处理任务
func (pm *preprocessJobManager) BatchCancelPreprocess(
	ctx context.Context,
	header *pbcommon.Header,
	ids []types.UUID,
) (*api.BatchOperationResult, error) {
	logger := trace.GetLogger(ctx)

	// Validate input
	if len(ids) == 0 {
		return &api.BatchOperationResult{
			AllSuccess: true,
			Failures:   make(map[string]string),
		}, nil
	}

	// 1. Get all tasks to check ownership and status (using batch get for optimization)
	tasks, err := pm.preprocessRepo.BatchGetByID(ctx, pm.db, ids)
	if err != nil {
		logger.Errorf("Failed to batch get preprocess jobs: %v", err)
		return nil, NewErrInternal(err)
	}

	// Create a map for easy lookup
	taskMap := make(map[types.UUID]*api.PreprocessJob)
	for _, task := range tasks {
		taskMap[task.ID] = task
	}

	// Handle missing tasks (tasks that don't exist are treated as already canceled)
	missingTasks := pm.getMissingTasks(ids, taskMap)

	// Log missing tasks but continue processing (idempotent behavior)
	for _, missingID := range missingTasks {
		logger.Debugf("Preprocess job with ID %s not found, treating as already canceled", missingID.String())
	}

	// 2. Check ownership and permissions for each task
	// If not in management mode, check if user owns each task
	mgmtMode := header.GetContext().InManagementMode
	userID := header.GetUser().Id

	failedTasks := make(map[string]string)
	var validTasks []types.UUID

	// Validate tasks and collect valid ones
	validTasks, failedTasks = pm.validateTasksForCancellation(tasks, mgmtMode, userID, failedTasks)

	// If no valid tasks to cancel, return early
	if len(validTasks) == 0 && len(failedTasks) > 0 {
		return &api.BatchOperationResult{
			AllSuccess: false,
			Failures:   failedTasks,
		}, nil
	}

	var result *api.BatchOperationResult
	// 3. Call fake JM to cancel tasks (this is a placeholder for the actual JM call)
	// In a real implementation, this would call the job manager service to cancel the jobs
	if len(validTasks) > 0 {
		logger.Infof("Calling fake JM to batch cancel preprocess jobs, count: %d", len(validTasks))
		// TODO: wy 实际调用JM的批量取消接口

		// 4. Update status to canceling for valid tasks using repository method within a transaction
		var err error
		err = pm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			result, err = pm.preprocessRepo.BatchUpdateStatus(ctx, tx, validTasks, types.Canceling)
			return err
		})
		if err != nil {
			logger.Errorf("Failed to batch update preprocess job status to canceling: %v", err)
			return nil, NewErrInternal(err)
		}
	}

	// 5. Merge failures from permission checks with repository failures
	pm.mergeFailureResults(result, failedTasks, missingTasks)

	// 6. Update AllSuccess flag based on whether all tasks succeeded
	result.AllSuccess = len(result.Failures) == 0

	return result, nil
}

// getMissingTasks identifies tasks that are missing from the task map
func (pm *preprocessJobManager) getMissingTasks(
	ids []types.UUID,
	taskMap map[types.UUID]*api.PreprocessJob,
) []types.UUID {
	missingTasks := make([]types.UUID, 0)
	for _, id := range ids {
		if _, exists := taskMap[id]; !exists {
			missingTasks = append(missingTasks, id)
		}
	}
	return missingTasks
}

// validateTasksForCancellation validates tasks for cancellation and returns valid tasks and failures
func (pm *preprocessJobManager) validateTasksForCancellation(
	tasks []*api.PreprocessJob,
	mgmtMode bool,
	userID int64,
	failedTasks map[string]string,
) (validTasks []types.UUID, resultFailedTasks map[string]string) {
	validTasks = make([]types.UUID, 0, len(tasks))
	resultFailedTasks = failedTasks

	for _, task := range tasks {
		// Check ownership
		if !mgmtMode && task.CreatorID != userID {
			resultFailedTasks[task.ID.String()] = "permission denied: you are not the owner of this task"
			continue
		}

		// Check if task is in final state (similar to deleteTask logic)
		// For preprocessing tasks, final states would typically be: Succeeded, Failed, Canceled
		// If in final state, we cannot cancel
		if pm.isPreprocessJobInFinalState(task.Status) {
			resultFailedTasks[task.ID.String()] = fmt.Sprintf(
				"task is in final state, cannot cancel. current status: %s",
				types.StatusToString(task.Status),
			)
			continue
		}

		validTasks = append(validTasks, task.ID)
	}

	return validTasks, resultFailedTasks
}

// mergeFailureResults merges different types of failures into the result
func (pm *preprocessJobManager) mergeFailureResults(
	result *api.BatchOperationResult,
	failedTasks map[string]string,
	missingTasks []types.UUID,
) {
	// Merge failures from permission checks with repository failures
	for id, errorMsg := range failedTasks {
		result.Failures[id] = errorMsg
	}

	// Also add missing tasks to failures with appropriate message
	for _, missingID := range missingTasks {
		result.Failures[missingID.String()] = "task not found"
	}
}

// isPreprocessJobInFinalState checks if a preprocessing job is in a final state
// Final states are: Succeed, Failed, Cancelled
func (pm *preprocessJobManager) isPreprocessJobInFinalState(status types.State) bool {
	return status == types.Succeed || status == types.Failed || status == types.Cancelled
}

// BatchDeletePreprocess 批量删除预处理任务
func (pm *preprocessJobManager) BatchDeletePreprocess(
	ctx context.Context,
	header *pbcommon.Header,
	ids []types.UUID,
) (*api.BatchOperationResult, error) {
	logger := trace.GetLogger(ctx)

	// Validate input
	if len(ids) == 0 {
		return &api.BatchOperationResult{
			AllSuccess: true,
			Failures:   make(map[string]string),
		}, nil
	}

	// 1. Get all tasks to check ownership and status
	tasks := make([]*api.PreprocessJob, 0, len(ids))
	taskMap := make(map[types.UUID]*api.PreprocessJob)

	for _, id := range ids {
		task, err := pm.preprocessRepo.GetByID(ctx, pm.db, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// If task doesn't exist, we treat it as already deleted (idempotent behavior)
				continue
			}
			logger.Errorf("Failed to get preprocess job with ID %s: %v", id.String(), err)
			return nil, NewErrInternal(err)
		}
		tasks = append(tasks, task)
		taskMap[task.ID] = task
	}

	// 2. Check ownership and permissions for each task
	// If not in management mode, check if user owns each task
	mgmtMode := header.GetContext().InManagementMode
	userID := header.GetUser().Id

	failedTasks := make(map[string]string)
	validTasks := make([]types.UUID, 0, len(tasks))

	for _, task := range tasks {
		// Check ownership
		if !mgmtMode && task.CreatorID != userID {
			failedTasks[task.ID.String()] = "permission denied: you are not the owner of this task"
			continue
		}

		// Check if task is in final state (similar to deleteTask logic)
		// For preprocessing tasks, final states would typically be: Succeeded, Failed, Canceled
		if !pm.isPreprocessJobInFinalState(task.Status) {
			failedTasks[task.ID.String()] = fmt.Sprintf(
				"task is not in final state, cannot delete. current status: %s",
				types.StatusToString(task.Status),
			)
			continue
		}

		validTasks = append(validTasks, task.ID)
	}

	// If no valid tasks to delete, return early
	if len(validTasks) == 0 && len(failedTasks) > 0 {
		return &api.BatchOperationResult{
			AllSuccess: false,
			Failures:   failedTasks,
		}, nil
	}

	// 3. Use transaction to ensure atomicity for valid tasks
	var result *api.BatchOperationResult
	err := pm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = pm.preprocessRepo.BatchDelete(ctx, tx, validTasks)
		return err
	})
	if err != nil {
		logger.Errorf("Failed to batch delete preprocess jobs: %v", err)
		return nil, NewErrInternal(err)
	}

	// 4. Merge failures from permission checks with repository failures
	for id, errorMsg := range failedTasks {
		result.Failures[id] = errorMsg
	}

	// 5. Update AllSuccess flag based on whether all tasks succeeded
	result.AllSuccess = len(result.Failures) == 0

	return result, nil
}

// CountPreprocessJobs 按数量统计scope内的预处理任务
func (pm *preprocessJobManager) CountPreprocessJobs(
	ctx context.Context,
	req *api.PreprocessCountParams,
) (result map[string]int64, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("CountPreprocessJobs called with params: %+v", req)

	// 调用repository层进行计数
	count, err := pm.preprocessRepo.Count(ctx, pm.db, req)
	if err != nil {
		logger.Errorf("Failed to count preprocess jobs: %v", err)
		return nil, NewErrInternal(err)
	}

	// 构造返回结果
	result = make(map[string]int64)
	result["total"] = count

	logger.Debugf("CountPreprocessJobs result: total=%d", count)
	return result, nil
}
