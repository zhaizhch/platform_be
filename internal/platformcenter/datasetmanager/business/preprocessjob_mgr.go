package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/auth"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/job"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	projectAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"gorm.io/gorm"
)

// preprocessJobManager 预处理任务管理业务实现
type preprocessJobManager struct {
	db                *gorm.DB
	preprocessRepo    repo.PreprocessJobRepoInterface
	versionRepo       repo.DatasetVersionRepoInterface
	versionSourceRepo repo.DatasetVersionSourceRepoInterface
	datasetRepo       repo.DatasetRepoInterface
	jobClient         pbjm.JobManagerServiceClient
	versionManager    DatasetVersionManager
}

// NewPreprocessJobManager 创建预处理任务管理业务实例
func NewPreprocessJobManager(
	db *gorm.DB,
	jobClient pbjm.JobManagerServiceClient,
	versionManager DatasetVersionManager,
) PreprocessJobManager {
	return &preprocessJobManager{
		db:                db,
		preprocessRepo:    repo.NewPreprocessJobRepository(),
		versionRepo:       repo.NewDatasetVersionRepository(),
		versionSourceRepo: repo.NewDatasetVersionSourceRepository(),
		datasetRepo:       repo.NewDatasetRepository(),
		jobClient:         jobClient,
		versionManager:    versionManager,
	}
}

// CreatePreprocessJobWithVersion creates a preprocess job along with a new version in a transaction
func (pm *preprocessJobManager) CreatePreprocessJobWithVersion(
	ctx context.Context,
	header *pbcommon.Header,
	req *PreprocessJobCreationRequest,
) (*JobCreationResult, error) {
	logger := trace.GetLogger(ctx)

	// 1. 获取原始数据集和版本信息
	originalDataset, originalVersion, err := pm.getOriginalDatasetAndVersion(ctx, req)
	if err != nil {
		return nil, err
	}

	// 根据原始数据集信息，判断是否是"其他"类型/"其他"格式的数据集
	if originalDataset.Dataset.Category == types.DatasetCategoryOthers ||
		originalDataset.Dataset.Format == types.DatasetFormatOthers {
		return nil, NewErrValidation("original_dataset",
			"dataset category or format is 'others', cannot create preprocess job")
	}

	// 2. 检查用户权限和输入大小
	if err := pm.validateRequest(req, originalDataset); err != nil {
		return nil, err
	}

	inputSizeBytes := pm.calculateInputSizeBytes(req, originalVersion)

	// 3. 准备K8s作业参数
	jobParams, err := pm.prepareK8sJobParams(ctx, header, req, originalDataset, originalVersion, inputSizeBytes)
	if err != nil {
		return nil, err
	}

	// 4. 构建K8s作业对象
	jobItem, buildErr := BuildPreprocessK8sJob(ctx, jobParams.K8sJobCtx)
	if buildErr != nil {
		logger.Errorf("Failed to build K8s job for preprocess job %s: %v", jobParams.PreprocessJobID, buildErr)
		return nil, NewErrInternal(fmt.Errorf("failed to build K8s job: %w", buildErr))
	}

	// 5. 在同一个事务中创建新版本和预处理任务，状态Init
	err = pm.createVersionAndJobInTransaction(jobParams.CreationContext, jobParams.NewVersionID)
	if err != nil {
		logger.Errorf("Failed to create preprocess job in transaction: %v", err)
		return nil, err
	}

	// 6. 调用JobManager创建预处理作业
	resp, err := job.CreatePreprocessJob(ctx, header, &jobParams.JobCtxForClient, jobItem, pm.jobClient)
	if err != nil {
		logger.Errorf("Failed to create preprocess job via JobManager: %v", err)
		// Update status to failed instead of deleting
		if updateErr := pm.handleFailedCreation(ctx, jobParams.PreprocessJobID, jobParams.NewVersionID); updateErr != nil {
			logger.Errorf("Failed to update status for failed creation: %v", updateErr)
		}
		return nil, err
	}

	// 7. 更新预处理任务状态为Pending
	if err := pm.updateJobStatusToPending(ctx, jobParams.PreprocessJobID); err != nil {
		logger.Errorf("Failed to update preprocess job status to pending: %v", err)
		return nil, err
	}

	// 8. 返回响应
	result := &JobCreationResult{
		ID:        jobParams.PreprocessJobID,
		VersionID: jobParams.NewVersionID,
	}

	logger.Infof("Successfully created preprocess job %s for new version %s, JobManager job ID: %s",
		jobParams.PreprocessJobID, jobParams.NewVersionID, resp.GetId())
	return result, nil
}

// K8sJobParams contains all parameters needed for K8s job creation
type K8sJobParams struct {
	K8sJobCtx       *PreprocessK8sJobCreationContext
	JobCtxForClient job.PreprocessJobContext
	CreationContext *PreprocessJobCreationContext
	PreprocessJobID types.UUID
	NewVersionID    types.UUID
}

// prepareK8sJobParams prepares all parameters needed for K8s job creation
func (pm *preprocessJobManager) prepareK8sJobParams(
	ctx context.Context,
	header *pbcommon.Header,
	req *PreprocessJobCreationRequest,
	originalDataset *DatasetDetailResult,
	originalVersion *api.DatasetVersion,
	inputSizeBytes int64,
) (*K8sJobParams, error) {
	sourceID := types.NewUUID()
	preprocessJobID := types.NewUUID()
	newVersionID := types.NewUUID()

	// 获取输入路径（预处理前版本的存储路径）
	inputPath := originalVersion.StoragePath

	// 调用VersionManager创建数据目录
	createDirResp, err := pm.versionManager.CreateDataDirectories(
		ctx,
		header,
		req.OriginalDatasetID,
		newVersionID,
		sourceID,
		originalDataset.Dataset.OwnerType,
	)
	if err != nil {
		return nil, err
	}

	outputPath := createDirResp.StoragePath
	softLinkPath := createDirResp.SoftLinkPath

	// Build the K8s job context
	k8sJobCtx := &PreprocessK8sJobCreationContext{
		Ctx:               ctx,
		OrgID:             req.OrgID,
		ProjID:            req.ProjID,
		UserID:            req.UserID,
		OriginalDatasetID: req.OriginalDatasetID,
		OriginalVersionID: req.OriginalVersionID,
		ComputingQuota:    req.ComputingQuota,
		QueueID:           req.QueueID,
		OriginalDataset:   originalDataset,
		OriginalVersion:   originalVersion,
		PreprocessJobID:   preprocessJobID,
		SourceID:          sourceID,
		InputPath:         inputPath,
		OutputPath:        outputPath,
		SoftLinkPath:      softLinkPath,
	}

	// Build the job context for client
	jobCtxForClient := job.PreprocessJobContext{
		OrgID:             req.OrgID,
		ProjID:            req.ProjID,
		UserID:            req.UserID,
		OriginalDatasetID: req.OriginalDatasetID,
		OriginalVersionID: req.OriginalVersionID,
		ComputingQuota:    req.ComputingQuota,
		QueueID:           req.QueueID,
		PreprocessJobID:   preprocessJobID,
		SizeBytes:         req.SizeBytes,
		NewVersionID:      newVersionID,
		JobName:           req.JobName,
		JobDescription:    req.JobDescription,
	}

	// Build the creation context
	creationContext := &PreprocessJobCreationContext{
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

	return &K8sJobParams{
		K8sJobCtx:       k8sJobCtx,
		JobCtxForClient: jobCtxForClient,
		CreationContext: creationContext,
		PreprocessJobID: preprocessJobID,
		NewVersionID:    newVersionID,
	}, nil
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
	ctxt *PreprocessJobCreationContext,
	newVersionID types.UUID,
) error {
	return pm.db.Transaction(func(tx *gorm.DB) error {
		// 创建version source
		vsCtx := &VersionSourceCreationContext{
			Ctx:        ctxt.Ctx,
			Tx:         tx,
			SourceID:   ctxt.SourceID,
			OutputPath: ctxt.OutputPath,
		}
		versionSource, err := pm.createVersionSource(vsCtx)
		if err != nil {
			return err
		}

		// 创建新版本
		verCtx := &VersionCreationContext{
			Ctx:             ctxt.Ctx,
			Tx:              tx,
			Req:             ctxt.Req,
			OriginalDataset: ctxt.OriginalDataset,
			OriginalVersion: ctxt.OriginalVersion,
			VersionSource:   versionSource,
			SoftLink:        ctxt.SoftLinkPath,
			InputSizeBytes:  ctxt.InputSizeBytes,
		}
		// 使用传入的newVersionID创建版本
		err = pm.createVersionWithID(verCtx, newVersionID)
		if err != nil {
			return err
		}

		// 创建预处理任务
		ptx := &PreprocessJobCreationTxContext{
			Ctx:             ctxt.Ctx,
			Tx:              tx,
			Req:             ctxt.Req,
			OriginalDataset: ctxt.OriginalDataset,
			NewVersionID:    newVersionID,
			PreprocessJobID: ctxt.PreprocessJobID,
			InputSizeBytes:  ctxt.InputSizeBytes,
		}
		_, _, err = pm.createPreprocessJobInTransaction(ptx)
		if err != nil {
			return err
		}

		return nil
	})
}

// createVersionSource 创建版本源
func (pm *preprocessJobManager) createVersionSource(
	vsCtx *VersionSourceCreationContext,
) (*api.DatasetVersionSource, error) {
	logger := trace.GetLogger(vsCtx.Ctx)
	versionSource := &api.DatasetVersionSource{
		BaseModel: types.BaseModel{
			ID:        vsCtx.SourceID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		FileStoragePath: vsCtx.OutputPath,
	}
	if err := pm.versionSourceRepo.Create(vsCtx.Ctx, vsCtx.Tx, versionSource); err != nil {
		logger.Errorf("Failed to create version source: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
	}
	return versionSource, nil
}

// createVersionWithID 使用指定ID创建新版本
func (pm *preprocessJobManager) createVersionWithID(
	verCtx *VersionCreationContext,
	versionID types.UUID,
) error {
	logger := trace.GetLogger(verCtx.Ctx)
	_ = verCtx.OriginalDataset
	newVersion := &api.DatasetVersion{
		BaseModel: types.BaseModel{
			ID:        versionID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		DatasetID:      verCtx.Req.OriginalDatasetID,
		Name:           verCtx.Req.VersionName,
		Description:    &verCtx.Req.Description,
		InputSizeBytes: verCtx.InputSizeBytes,
		Status:         types.DatasetVersionStateEmpty, // 新版本初始状态为EMPTY
		ImportMethod:   types.DatasetImportMethodPreprocess,
		SourceID:       verCtx.VersionSource.ID,
		StoragePath:    verCtx.SoftLink,
		ExtraInfo:      verCtx.OriginalVersion.ExtraInfo,
	}

	// Create version record
	if err := pm.versionRepo.Create(verCtx.Ctx, verCtx.Tx, newVersion); err != nil {
		// Check for unique constraint violation
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			logger.Errorf("Unique constraint violation when creating dataset version: %v", err)
			return NewErrAlreadyExists("dataset version")
		}
		logger.Errorf("Failed to create version: %v", err)
		return NewErrInternal(fmt.Errorf("failed to create version: %w", err))
	}

	return nil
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
	queueID := ptx.Req.QueueID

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
		JobStatus:          types.Init, // 初始状态为Init
		ComputingQuotaItem: computingQuotaBytes,
		QueueID:            queueID,
		InputSizeBytes:     ptx.InputSizeBytes, // Use the correct inputSizeBytes value
		Description:        &ptx.Req.Description,
		JobDescription:     &ptx.Req.JobDescription,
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

	// 获取对应的名称信息
	creatorName := ""
	organizationName := ""
	projectName := ""
	datasetName := ""
	versionName := ""
	targetVersionName := ""
	queueName := ""

	// 通过datasetRepo获取数据集名称
	dataset, err := pm.datasetRepo.GetByID(ctx, pm.db, preprocessJob.DatasetID)
	if err != nil {
		logger.Warnf("Failed to get dataset %s: %v", preprocessJob.DatasetID.String(), err)
	} else {
		datasetName = dataset.Name
	}

	// 通过versionRepo获取版本名称
	version, err := pm.versionRepo.GetByID(ctx, pm.db, preprocessJob.VersionID)
	if err != nil {
		logger.Warnf("Failed to get version %s: %v", preprocessJob.VersionID.String(), err)
	} else {
		versionName = version.Name
	}

	// 通过versionRepo获取目标版本名称
	targetVersion, err := pm.versionRepo.GetByID(ctx, pm.db, preprocessJob.TargetVersionID)
	if err != nil {
		logger.Warnf("Failed to get target version %s: %v", preprocessJob.TargetVersionID.String(), err)
	} else {
		targetVersionName = targetVersion.Name
	}

	// Get creator name
	userNames, err := auth.GetNamesByUserIDs(ctx, pm.db, []int64{preprocessJob.CreatorID})
	if err != nil {
		logger.Warnf("Failed to get creator name for user ID %d: %v", preprocessJob.CreatorID, err)
	} else if name, exists := userNames[preprocessJob.CreatorID]; exists {
		creatorName = name
	}

	// Get organization and project names
	orgUnits := []*projectAPI.OrgUnit{
		{Type: types.OrganizationLevel, ID: preprocessJob.OrganizationID},
		{Type: types.ProjectLevel, ID: preprocessJob.ProjectID},
		{Type: types.QueueLevel, ID: preprocessJob.QueueID},
	}
	orgUnitMap, err := auth.GetNamesByTypeIDs(ctx, pm.db, orgUnits)
	if err != nil {
		logger.Warnf("Failed to get organization and project names: %v", err)
	} else {
		// Extract organization name
		if orgUnit, exists := orgUnitMap[preprocessJob.OrganizationID.String()]; exists {
			organizationName = orgUnit.Name
		}

		// Extract project name
		if orgUnit, exists := orgUnitMap[preprocessJob.ProjectID.String()]; exists {
			projectName = orgUnit.Name
		}

		// Extract queue name
		if orgUnit, exists := orgUnitMap[preprocessJob.QueueID.String()]; exists {
			queueName = orgUnit.Name
		}
	}

	result := &PreprocessJobWithNames{
		PreprocessJob:     preprocessJob,
		CreatorName:       creatorName,
		OrganizationName:  organizationName,
		ProjectName:       projectName,
		DatasetName:       datasetName,
		VersionName:       versionName,
		TargetVersionName: targetVersionName,
		QueueName:         queueName,
	}

	return result, nil
}

// collectUniqueIDs collects unique IDs from preprocess jobs for batch lookups
func (pm *preprocessJobManager) collectUniqueIDs(
	jobs []*api.PreprocessJob,
) (
	creatorIDs []int64,
	orgIDs []types.UUID,
	projectIDs []types.UUID,
	datasetIDs []types.UUID,
	versionIDs []types.UUID,
) {
	// Track which IDs we've already added to avoid duplicates
	creatorIDSet := make(map[int64]bool)
	orgIDSet := make(map[types.UUID]bool)
	projectIDSet := make(map[types.UUID]bool)
	datasetIDSet := make(map[types.UUID]bool)
	versionIDSet := make(map[types.UUID]bool)

	for _, jobItem := range jobs {
		// Add creator ID if not already added
		if !creatorIDSet[jobItem.CreatorID] {
			creatorIDs = append(creatorIDs, jobItem.CreatorID)
			creatorIDSet[jobItem.CreatorID] = true
		}

		// Add organization ID if not already added
		if !orgIDSet[jobItem.OrganizationID] {
			orgIDs = append(orgIDs, jobItem.OrganizationID)
			orgIDSet[jobItem.OrganizationID] = true
		}

		// Add project ID if not already added
		if !projectIDSet[jobItem.ProjectID] {
			projectIDs = append(projectIDs, jobItem.ProjectID)
			projectIDSet[jobItem.ProjectID] = true
		}

		// Add dataset ID if not already added
		if !datasetIDSet[jobItem.DatasetID] {
			datasetIDs = append(datasetIDs, jobItem.DatasetID)
			datasetIDSet[jobItem.DatasetID] = true
		}

		// Add version ID if not already added
		if !versionIDSet[jobItem.VersionID] {
			versionIDs = append(versionIDs, jobItem.VersionID)
			versionIDSet[jobItem.VersionID] = true
		}

		// Add target version ID if not already added
		if !versionIDSet[jobItem.TargetVersionID] {
			versionIDs = append(versionIDs, jobItem.TargetVersionID)
			versionIDSet[jobItem.TargetVersionID] = true
		}
	}

	return creatorIDs, orgIDs, projectIDs, datasetIDs, versionIDs
}

// getCreatorNames retrieves creator names for the given creator IDs
func (pm *preprocessJobManager) getCreatorNames(
	ctx context.Context,
	creatorIDs []int64,
) map[int64]string {
	userNames, err := auth.GetNamesByUserIDs(ctx, pm.db, creatorIDs)
	if err != nil {
		// We'll log the error in the calling function since we don't have access to the logger here
		return make(map[int64]string)
	}
	return userNames
}

// getOrgUnitNames retrieves organization and project names for the given IDs
func (pm *preprocessJobManager) getOrgUnitNames(
	ctx context.Context,
	orgIDs []types.UUID,
	projectIDs []types.UUID,
) map[string]*projectAPI.OrgUnitInTree {
	// Batch get organization and project names
	orgUnitList := make([]*projectAPI.OrgUnit, 0, len(orgIDs)+len(projectIDs))
	for _, id := range orgIDs {
		orgUnitList = append(orgUnitList, &projectAPI.OrgUnit{Type: "organization", ID: id})
	}
	for _, id := range projectIDs {
		orgUnitList = append(orgUnitList, &projectAPI.OrgUnit{Type: "project", ID: id})
	}
	orgUnitMap, err := auth.GetNamesByTypeIDs(ctx, pm.db, orgUnitList)
	if err != nil {
		// We'll log the error in the calling function since we don't have access to the logger here
		return make(map[string]*projectAPI.OrgUnitInTree)
	}
	return orgUnitMap
}

// getDatasetMap retrieves datasets for the given dataset IDs
func (pm *preprocessJobManager) getDatasetMap(
	ctx context.Context,
	datasetIDs []types.UUID,
) (map[types.UUID]*api.Dataset, error) {
	datasetMap := make(map[types.UUID]*api.Dataset)
	var lastError error
	// Batch get datasets using individual calls since there's no batch method in the repo
	for _, datasetID := range datasetIDs {
		dataset, err := pm.datasetRepo.GetByID(ctx, pm.db, datasetID)
		if err != nil {
			lastError = err
		} else {
			datasetMap[datasetID] = dataset
		}
	}
	return datasetMap, lastError
}

// getVersionMap retrieves versions for the given version IDs
func (pm *preprocessJobManager) getVersionMap(
	ctx context.Context,
	versionIDs []types.UUID,
) (map[types.UUID]*api.DatasetVersion, error) {
	versionMap := make(map[types.UUID]*api.DatasetVersion)
	var lastError error
	// Using individual calls to get versions since we need full DatasetVersion objects
	for _, versionID := range versionIDs {
		version, err := pm.versionRepo.GetByID(ctx, pm.db, versionID)
		if err != nil {
			lastError = err
		} else {
			versionMap[versionID] = version
		}
	}
	return versionMap, lastError
}

// buildPreprocessJobListItems converts preprocess jobs to list items with names
func (pm *preprocessJobManager) buildPreprocessJobListItems(
	jobs []*api.PreprocessJob,
	userNames map[int64]string,
	orgUnitMap map[string]*projectAPI.OrgUnitInTree,
	datasetMap map[types.UUID]*api.Dataset,
	versionMap map[types.UUID]*api.DatasetVersion,
) []*PreprocessJobListItem {
	items := make([]*PreprocessJobListItem, len(jobs))
	for i, jobItem := range jobs {
		// 获取对应的名称信息
		creatorName := ""
		organizationName := ""
		projectName := ""
		datasetName := ""
		versionName := ""
		targetVersionName := ""

		// Get creator name
		if name, exists := userNames[jobItem.CreatorID]; exists {
			creatorName = name
		}

		// Get organization name
		if orgUnit, exists := orgUnitMap[jobItem.OrganizationID.String()]; exists {
			organizationName = orgUnit.Name
		}

		// Get project name
		if orgUnit, exists := orgUnitMap[jobItem.ProjectID.String()]; exists {
			projectName = orgUnit.Name
		}

		// Get dataset name
		if dataset, exists := datasetMap[jobItem.DatasetID]; exists {
			datasetName = dataset.Name
		}

		// Get version name
		if version, exists := versionMap[jobItem.VersionID]; exists {
			versionName = version.Name
		}

		// Get target version name
		if version, exists := versionMap[jobItem.TargetVersionID]; exists {
			targetVersionName = version.Name
		}

		items[i] = &PreprocessJobListItem{
			PreprocessJob:     *jobItem,
			OrganizationName:  organizationName,
			ProjectName:       projectName,
			CreatorName:       creatorName,
			DatasetName:       datasetName,
			VersionName:       versionName,
			TargetVersionName: targetVersionName,
		}
	}
	return items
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

	// Collect all unique IDs for batch lookups
	creatorIDs, orgIDs, projectIDs, datasetIDs, versionIDs := pm.collectUniqueIDs(preprocessJobs)

	// Get creator names
	userNames := pm.getCreatorNames(ctx, creatorIDs)

	// Get organization and project names
	orgUnitMap := pm.getOrgUnitNames(ctx, orgIDs, projectIDs)

	// Get dataset names
	datasetMap, err := pm.getDatasetMap(ctx, datasetIDs)
	if err != nil {
		logger.Warnf("Failed to get some datasets: %v", err)
	}

	// Get version names
	versionMap, err := pm.getVersionMap(ctx, versionIDs)
	if err != nil {
		logger.Warnf("Failed to get some versions: %v", err)
	}

	// Convert to list items
	items := pm.buildPreprocessJobListItems(preprocessJobs, userNames, orgUnitMap, datasetMap, versionMap)

	return items, total, nil
}

// BatchCancelPreprocess 批量取消预处理任务
func (pm *preprocessJobManager) BatchCancelPreprocess(
	ctx context.Context,
	header *pbcommon.Header,
	ids []types.UUID,
	projectIDs []types.UUID,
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
	validTasks, failedTasks = pm.validateTasksForCancellation(tasks, mgmtMode, userID, projectIDs, failedTasks)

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
		resp, err := internalapi.StopJobs(ctx, header, validTasks, pm.jobClient)
		if err != nil {
			logger.Errorf("Failed to cancel batch job: %v", err)
			return nil, err
		}
		if resp.GetError() != nil {
			logger.Errorf("cancel batch job failed: %v", resp.GetError().GetMessage())
			return nil, NewErrInternal(err)
		}

		// 4. Update status to canceling for valid tasks using repository method within a transaction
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
	projectIDs []types.UUID,
	failedTasks map[string]string,
) (validTasks []types.UUID, resultFailedTasks map[string]string) {
	validTasks = make([]types.UUID, 0, len(tasks))
	resultFailedTasks = failedTasks

	for _, task := range tasks {
		// Check ownership
		if !mgmtMode && task.CreatorID != userID {
			failedTasks[task.ID.String()] = "permission denied: you are not the owner of this task"
			continue
		}

		// Check if task's ProjectID is in the allowed projectIDs list
		if !mgmtMode && !pm.isProjectIDInList(task.ProjectID, projectIDs) {
			failedTasks[task.ID.String()] = "permission denied: task's project is not in allowed projects"
			continue
		}

		// Check if task is in final state (similar to deleteTask logic)
		// For preprocessing tasks, final states would typically be: Succeeded, Failed, Canceled
		// If in final state, we cannot cancel
		if check.IsFinalState(int32(task.Status)) {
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

// isProjectIDInList checks if a project ID exists in a list of project IDs
func (pm *preprocessJobManager) isProjectIDInList(projectID types.UUID, projectIDs []types.UUID) bool {
	for _, id := range projectIDs {
		if id == projectID {
			return true
		}
	}
	return false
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
		if !check.IsFinalState(int32(task.Status)) {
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

// handleFailedCreation updates job and version status when creation fails
func (pm *preprocessJobManager) handleFailedCreation(
	ctx context.Context,
	jobID types.UUID,
	versionID types.UUID,
) error {
	return pm.db.Transaction(func(tx *gorm.DB) error {
		// 1. Update preprocess job status to Failed
		if _, err := pm.preprocessRepo.BatchUpdateStatus(ctx, tx, []types.UUID{jobID}, types.Failed); err != nil {
			return fmt.Errorf("failed to update job status: %w", err)
		}

		// 2. Update version status to PreprocessFailed with lock
		version, err := pm.versionRepo.GetByIDWithLock(ctx, tx, versionID)
		if err != nil {
			return fmt.Errorf("failed to get version with lock: %w", err)
		}

		if version.Status == types.DatasetVersionStateEmpty {
			version.Status = types.DatasetVersionStatePreprocessFailed
			if err := pm.versionRepo.Update(ctx, tx, version); err != nil {
				return fmt.Errorf("failed to update version status: %w", err)
			}
		}

		return nil
	})
}

// BatchGetPreprocessJobLite 批量获取预处理任务详情（无权限检查，仅必要字段）
func (pm *preprocessJobManager) BatchGetPreprocessJobLite(
	ctx context.Context,
	ids []types.UUID,
) ([]*api.PreprocessJob, error) {
	// 从数据库中批量获取预处理任务信息
	preprocessJobs, err := pm.preprocessRepo.BatchGetLite(ctx, pm.db, ids)
	if err != nil {
		return nil, err
	}

	return preprocessJobs, nil
}
