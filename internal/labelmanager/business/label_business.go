// Package business implements the write-side business logic for the LabelManager Controller.
// It is responsible for all state-mutating operations on label tasks and is only used by the
// Controller (single-pod). Read operations are NOT handled here; they are served by the APIServer.
package business

import (
	"context"
	stderrors "errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	labelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"
	labelconfig "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/config"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/repo"
	quotaapi "gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/labelmanager"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbserving "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pbstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/storagemanager"

	"gorm.io/gorm"
)

// LabelTaskStater holds per-task mutex for concurrency control.
// Note: State is read from DB on each operation, not cached in memory.
type LabelTaskStater struct {
	taskID types.UUID
	mutex  sync.Mutex // per-task lock
}

// LabelTaskManager is the singleton controller manager for label tasks.
type LabelTaskManager struct {
	db            *gorm.DB
	labelTaskRepo repo.LabelTaskRepoInterface
	staters       map[types.UUID]*LabelTaskStater // per-task staters
	staterMutex   sync.RWMutex                    // protects staters map
	servingClient pbserving.OnlineInferenceServiceClient
	quotaClient   pbquota.QuotaManagerServiceClient     // quotamanager gRPC client
	storageClient pbstorage.StorageManagerServiceClient // storagemanager gRPC client
	globalConfig  *config.CommonConfig                  // global configuration
}

// NewLabelTaskManager returns the singleton LabelTaskManager instance.
func NewLabelTaskManager(
	db *gorm.DB,
	servingClient pbserving.OnlineInferenceServiceClient,
	quotaClient pbquota.QuotaManagerServiceClient,
	storageClient pbstorage.StorageManagerServiceClient,
	globalConfig *config.CommonConfig,
) *LabelTaskManager {
	return &LabelTaskManager{
		db:            db,
		staters:       make(map[types.UUID]*LabelTaskStater),
		servingClient: servingClient,
		quotaClient:   quotaClient,
		storageClient: storageClient,
		globalConfig:  globalConfig,
		labelTaskRepo: repo.NewLabelTaskRepo(),
	}
}

// buildLabelTaskDataPath builds the storage path for a label task's data directory.
// This path is used for both creation and deletion of label task storage.
func (m *LabelTaskManager) buildLabelTaskDataPath(
	orgID string,
	projID string,
	userID int64,
	taskID types.UUID,
) string {
	return filepath.Join(
		m.globalConfig.SharefsRoot,
		hierarchy.DEVELOPMENT,
		hierarchy.GenerateDirectoryPath(quotaapi.StorageQuotaTypeDevelopment,
			orgID,
			projID,
			userID),
		string(types.WorkloadTypeAppLabelStudio),
		taskID.String(),
		labelconfig.GetDataPath(),
	)
}

// --- LabelTaskManagerInterface implementation ---

// CreateLabelTask creates a new label task by:
// 1. Creating a ServingTask in infercenter (for Label Studio deployment)
// 2. Saving the label task record to database with INIT state
func (m *LabelTaskManager) CreateLabelTask(
	ctx context.Context,
	req *pb.CreateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("[labelmanager-controller] begin to CreateLabelTask: %s", req.GetName())

	// 1. Generate label task ID
	labelTaskID := types.NewUUID()

	// 2. Build ServingTask request for Label Studio deployment
	servingTaskReq, err := m.buildServingTaskRequest(ctx, req, labelTaskID)
	if err != nil {
		logger.Errorf("[labelmanager-controller] build serving task request failed: %v", err)
		return nil, errors.NewRPCError(
			codes.BuildServingTaskRequestFailed,
			fmt.Sprintf("build serving task request failed: %v", err),
		)
	}
	// TODO: wy Remove this debug log after integration testing is complete
	logger.Debugf("[labelmanager-controller] built serving task request: %+v", servingTaskReq)

	// 3. Call infercenter to create ServingTask
	servingTaskResp, err := m.servingClient.CreateServingTask(ctx, servingTaskReq)
	if err != nil {
		logger.Errorf("[labelmanager-controller] create serving task failed: %v", err)
		return nil, errors.NewRPCError(
			codes.CreateServingTaskForLabelFailed,
			fmt.Sprintf("create serving task failed: %v", err),
		)
	}

	servingTaskID := types.MustParseUUID(servingTaskResp.GetId())
	logger.Infof("[labelmanager-controller] serving task created: %s", servingTaskID.String())

	// 4. Save label task to database
	if err := m.saveLabelTaskToDB(ctx, req, labelTaskID, servingTaskID); err != nil {
		logger.Errorf("[labelmanager-controller] save label task to DB failed: %v", err)
		return nil, errors.NewRPCError(codes.SaveLabelTaskToDBFailed, fmt.Sprintf("save label task failed: %v", err))
	}

	logger.Infof("[labelmanager-controller] label task created successfully: %s", labelTaskID.String())

	return &pbcommon.SuccessResponse{
		Id: labelTaskID.String(),
	}, nil
}

// buildServingTaskRequest builds a ServingTask request for Label Studio deployment.
func (m *LabelTaskManager) buildServingTaskRequest(
	ctx context.Context,
	req *pb.CreateLabelTaskRequest,
	labelTaskID types.UUID,
) (*pbserving.CreateServingTaskRequest, error) {
	taskConfig := req.GetConfig()
	if taskConfig == nil {
		return nil, errors.NewRPCError(codes.InvalidParams, "task config is required")
	}

	// Build serving resource demand from label task config
	quotaConfig := taskConfig.GetComputeQuotaConfig()
	if quotaConfig == nil || quotaConfig.GetComputingResourceSpec() == nil {
		return nil, errors.NewRPCError(
			codes.InvalidParams,
			"compute quota config or computing resource spec is required",
		)
	}

	resourceSpec := quotaConfig.GetComputingResourceSpec()

	// Get architecture from physical machine by machine model
	machineModel := resourceSpec.GetMachineModel()
	queueID := taskConfig.GetQueueId()
	arch, err := m.getArchByMachineModel(ctx, queueID, machineModel)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.LabelTaskExternalServiceError, "failed to get architecture: %v", err)
	}

	// Determine deploy mode
	deployMode := labelapi.DeployModeSingleNodeCPU

	// Build custom backend config
	header := req.GetHeader()
	customBackend := m.buildLabelStudioCustomBackend(
		header,
		labelTaskID,
	)

	// Build dataset references from label task request
	var datasetRefs []*pbserving.DatasetVersionRef
	if req.GetDatasetId() != "" && req.GetDatasetVersionId() != "" {
		datasetRefs = append(datasetRefs, &pbserving.DatasetVersionRef{
			Id:       req.GetDatasetId(),
			Revision: req.GetDatasetVersionId(),
		})
	}

	return &pbserving.CreateServingTaskRequest{
		Header:          req.GetHeader(),
		Name:            labelTaskID.String(), // Use UUID to avoid name conflicts in ServingManager
		Description:     req.GetDescription(),
		TaskType:        labelapi.TaskTypeLabelApp,
		DesiredReplicas: labelapi.DefaultDesiredReplicas,
		DeployMode:      deployMode,
		ModelId:         "",
		ModelRev:        "",
		Demand: &pbserving.ServingResourceDemand{
			QueueId:  taskConfig.GetQueueId(),
			Priority: quotaConfig.GetPriority(),
			Mode: &pbserving.ServingResourceDemand_Resource{
				Resource: &pbserving.InstanceResourceDemand{
					Nodes:           labelapi.DefaultDesiredReplicas,
					ResourcePerNode: resourceSpec,
				},
			},
		},
		ServingConfig: &pbserving.ServingConfig{
			RuntimeName:   labelconfig.GetLabelStudioRuntimeName(arch),
			UserEnvs:      nil, // Environment variables are defined in runtime definition,
			DatasetRefs:   datasetRefs,
			CustomBackend: customBackend,
		},
	}, nil
}

// buildLabelStudioCustomBackend builds the custom backend configuration for Label Studio.
func (m *LabelTaskManager) buildLabelStudioCustomBackend(
	header *pbcommon.Header,
	labelTaskID types.UUID,
) *pbserving.CustomBackendConfig {
	userID := header.GetUser().GetId()
	orgID := header.GetContext().GetOrganizationId()
	projID := header.GetContext().GetProjectId()

	// Build data path using common helper
	dataPath := m.buildLabelTaskDataPath(orgID, projID, userID, labelTaskID)

	return &pbserving.CustomBackendConfig{
		InferPath: labelconfig.GetInferPath(),
		StartupTimeoutSec: int32( // #nosec G115 -- timeout value won't exceed int32
			labelconfig.GetStartupTimeoutSeconds(),
		),
		HasUi: labelapi.CustomBackendHasUI,
		CommandMode: &pbserving.CustomBackendConfig_Entrypoint{
			Entrypoint: &pbserving.Entrypoint{
				Command: []string{labelapi.EntrypointCommand},
				Args:    labelapi.EntrypointArgs,
			},
		},
		// Configure extra ports for multiple services in the same pod
		ExtraServicePorts: []*pbserving.ExtraPort{
			{
				Name:     labelapi.CustomBackendAgentPortName,
				Port:     int32(labelconfig.GetAgentPort()), // #nosec G115 -- port value won't exceed int32
				Protocol: labelapi.CustomBackendAgentPortProtocol,
			},
		},
		ShareDevMounts: []*pbserving.ShareDevMount{
			{
				Scope: labelapi.ShareDevMountScope,
				// SubPath 为相对 scope 逻辑根的路径，不得以前导 / 开头（Serving CreateServingTaskRequest PGV）
				SubPath:   strings.TrimPrefix(dataPath, string(filepath.Separator)),
				MountPath: labelconfig.GetMountPath(),
			},
		},
	}
}

// getArchByMachineModel queries the QuotaManager API to get the architecture by machine model.
// It first gets the queue's quota to validate the machine model belongs to the queue,
// then queries the physical machine model to get the arch.
func (m *LabelTaskManager) getArchByMachineModel(
	ctx context.Context,
	queueID string,
	machineModel string,
) (string, error) {
	logger := trace.GetLogger(ctx)

	if m.quotaClient == nil {
		logger.Errorf(
			"[labelmanager] quota client is nil, cannot resolve architecture for machine model %s",
			machineModel,
		)
		return "", errors.NewRPCError(
			codes.LabelTaskExternalServiceError,
			"quota client is not available, cannot resolve architecture",
		)
	}

	// Query physical machine model by machineModel
	header := util.CreateServiceHeader()
	logger.Infof("[labelmanager] querying physical machine model, header token length: %d, token prefix: %s",
		len(header.Token), header.Token[:min(20, len(header.Token))])
	physicalReq := &pbquota.ListPhysicalMachineModelRequest{
		Header:       header,
		MachineModel: machineModel,
		Paging: &pbcommon.PagingRequest{
			Page:     0,
			PageSize: 10, // Get all matching models (usually just one)
		},
	}

	physicalResp, err := m.quotaClient.ListPhysicalMachineModel(ctx, physicalReq)
	if err != nil {
		logger.Errorf("[labelmanager] failed to list physical machine model %s: %v", machineModel, err)
		return "", errors.NewRPCErrorf(
			codes.LabelTaskExternalServiceError,
			"failed to get architecture for machine model %s: %v",
			machineModel,
			err,
		)
	}

	if physicalResp == nil || len(physicalResp.Items) == 0 {
		logger.Errorf("[labelmanager] machine model %s not found in queue %s", machineModel, queueID)
		return "", errors.NewRPCErrorf(
			codes.LabelTaskFailedWithQueue,
			"machine model %s not configured in queue %s",
			machineModel,
			queueID,
		)
	}

	// Get arch from the first matching item
	item := physicalResp.Items[0]
	if item.ResourceDetail == nil {
		logger.Errorf(
			"[labelmanager] physical machine %s has no resource detail, cannot be used for any workload",
			machineModel,
		)
		return "", fmt.Errorf(
			"machine model %s has no resource detail and cannot be used for any workload",
			machineModel,
		)
	}

	arch := item.ResourceDetail.GetArch()
	if arch == "" {
		// Fallback to InferCenter default arch configuration
		cfg := config.GetConfig()
		defaultArch := util.FirstNonEmpty("", cfg.InferCenter.Runtime.DefaultArch, types.ArchAMD64)
		logger.Warnf(
			"[labelmanager] physical machine %s has empty arch, using default arch from config: %s",
			machineModel,
			defaultArch,
		)
		return defaultArch, nil
	}

	logger.Debugf("[labelmanager] resolved arch=%s for machine model=%s in queue=%s", arch, machineModel, queueID)
	return arch, nil
}

// saveLabelTaskToDB saves the label task record to database.
func (m *LabelTaskManager) saveLabelTaskToDB(
	ctx context.Context,
	req *pb.CreateLabelTaskRequest,
	labelTaskID types.UUID,
	servingTaskID types.UUID,
) error {
	logger := trace.GetLogger(ctx)

	// 1. Build LabelTaskPO entity
	userID, orgID, projID, _ := types.GetHeaderInfo(req.GetHeader())
	taskConfig := req.GetConfig()

	task := &labelapi.LabelTaskPO{
		BaseModel: types.BaseModel{
			ID: labelTaskID,
		},
		DatasetID:        types.MustParseUUID(req.GetDatasetId()),
		DatasetVersionID: types.MustParseUUID(req.GetDatasetVersionId()),
		ServingTaskID:    servingTaskID,
		Name:             req.GetName(),
		Description:      req.GetDescription(),
		LabelMode:        taskConfig.GetLabelMode(),
		Status:           int32(types.Init),
		LabelServiceConfig: labelapi.LabelServiceConfig{
			LSInternalID: 0,
			EndpointURL:  "",
			LSPassword:   "",
			LSApiKey:     "",
			PreImportingInference: &labelapi.InferenceConfig{
				URL:    taskConfig.GetPreImportingInference().GetUrl(),
				APIKey: taskConfig.GetPreImportingInference().GetApiKey(),
			},
			OnlineInference: &labelapi.InferenceConfig{
				URL:    taskConfig.GetOnlineInference().GetUrl(),
				APIKey: taskConfig.GetOnlineInference().GetApiKey(),
			},
		},
		ComputeQuota: labelapi.ComputeQuotaConfig{
			MachineModel:     taskConfig.GetComputeQuotaConfig().GetComputingResourceSpec().GetMachineModel(),
			AcceleratorCount: taskConfig.GetComputeQuotaConfig().GetComputingResourceSpec().GetAcceleratorCount(),
			CPUCores:         taskConfig.GetComputeQuotaConfig().GetComputingResourceSpec().GetCpuCores(),
			HostMemMiB:       taskConfig.GetComputeQuotaConfig().GetComputingResourceSpec().GetHostMemMib(),
			Replica:          taskConfig.GetComputeQuotaConfig().GetReplica(),
			Priority:         taskConfig.GetComputeQuotaConfig().GetPriority(),
		},
		TotalDataCount:   0,
		LabeledDataCount: 0,
		UserID:           userID,
		ProjectID:        projID,
		OrganizationID:   orgID,
		QueueID:          types.MustParseUUID(taskConfig.GetQueueId()),
		Revision:         1,
	}

	// 2. Insert into database via repo
	logger.Infof("[labelmanager-controller] saving label task to DB: %s", labelTaskID.String())
	if err := m.labelTaskRepo.Create(ctx, m.db, task); err != nil {
		logger.Errorf("[labelmanager-controller] repo.Create failed: %v", err)
		return errors.NewRPCErrorf(codes.LabelTaskDBInternalError, "failed to create label task in DB: %v", err)
	}

	logger.Infof("[labelmanager-controller] label task saved to DB successfully: %s", labelTaskID.String())
	return nil
}

// UpdateLabelTask updates an existing label task (only allowed in INIT or STOPPED state).
func (m *LabelTaskManager) UpdateLabelTask(
	_ context.Context,
	_ *pb.UpdateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// DeleteLabelTask soft-deletes a label task (only allowed in Init, Stopped, or Failed state).
// Execution order: Update DB to DELETING first, then delete external service, then set DeletedAt.
func (m *LabelTaskManager) DeleteLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	logger := trace.GetLogger(ctx)
	taskID := types.MustParseUUID(req.GetLabelTaskId())

	// 1. Get or create Stater (taskID-granularity lock) - acquire lock before DB read
	stater := m.getOrCreateStater(taskID)

	// 2. Acquire per-task memory lock
	stater.mutex.Lock()
	defer stater.mutex.Unlock()

	// 3. DB read via repo layer (under lock protection) - only fetch basic info
	task, err := m.labelTaskRepo.GetTaskBasicInfo(ctx, m.db, taskID)
	if err != nil {
		return nil, err // GetTaskBasicInfo already returns formatted error
	}

	// 4. State validation: only allow delete in Init, Stopped, or Failed state
	if task.Status != int32(labelapi.LabelTaskStatusInit) &&
		task.Status != int32(labelapi.LabelTaskStatusStopped) &&
		task.Status != int32(labelapi.LabelTaskStatusFailed) {
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskStateConflict,
			"task is in state %d, not allowed to delete",
			task.Status,
		)
	}

	// 5. Update database status to DELETING (without setting DeletedAt yet)
	// Note: Update DB first, then call external service
	task.Status = int32(labelapi.LabelTaskStatusDeleting)
	task.UpdatedAt = time.Now()
	task.Revision++ // Increment revision for optimistic locking
	if err := m.labelTaskRepo.Update(ctx, m.db, task); err != nil {
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskDBInternalError,
			"failed to update task status to DELETING: %v",
			err,
		)
	}

	// 6. Delete external resources and soft-delete in DB (all in retryhandler)
	m.deleteLabelTaskWithRetry(ctx, task, req)

	// 7. Return immediately - deletion will be handled asynchronously by retryhandler
	logger.Infow("Label task deletion submitted to retryhandler",
		"taskID", taskID)

	return &pbcommon.SuccessResponse{Id: taskID.String()}, nil
}

// StartLabelTask transitions a task from INIT/STOPPED to PENDING and triggers deployment.
func (m *LabelTaskManager) StartLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	logger := trace.GetLogger(ctx)
	taskID := types.MustParseUUID(req.GetLabelTaskId())

	// 1. Get or create Stater (taskID-granularity lock) - acquire lock before DB read
	stater := m.getOrCreateStater(taskID)

	// 2. Acquire per-task memory lock
	stater.mutex.Lock()
	defer stater.mutex.Unlock()

	// 3. DB read via repo layer (under lock protection) - only fetch basic info
	task, err := m.labelTaskRepo.GetTaskBasicInfo(ctx, m.db, taskID)
	if err != nil {
		return nil, err // GetTaskBasicInfo already returns formatted error
	}

	// 4. State validation: only allow Init or Stopped
	if task.Status != int32(labelapi.LabelTaskStatusInit) && task.Status != int32(labelapi.LabelTaskStatusStopped) {
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskStateConflict,
			"task is in state %d, not allowed to start",
			task.Status,
		)
	}

	// 6. Call InferCenter to start ServingTask
	logger.Infow("Starting serving task",
		"taskID", taskID,
		"servingTaskID", task.ServingTaskID,
		"currentState", task.Status)

	startReq := &pbserving.InferenceResourceOpRequest{
		Header: req.GetHeader(),
		Id:     task.ServingTaskID.String(),
	}
	resp, err := m.servingClient.StartServingTask(ctx, startReq)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.StartLabelTaskFailed, "failed to start serving task: %v", err)
	}

	logger.Infow("Serving task started successfully",
		"taskID", taskID,
		"jobID", resp.GetId())

	// 7. Update database status via repo layer (with optimistic locking)
	task.Status = int32(labelapi.LabelTaskStatusPending)
	now := time.Now()
	task.StartedAt = &now
	task.UpdatedAt = now
	task.Revision++ // Increment revision for optimistic locking
	if err := m.labelTaskRepo.Update(ctx, m.db, task); err != nil {
		// Rollback: stop the serving task asynchronously via retryhandler
		logger.Errorw("Failed to update task status, scheduling serving task rollback",
			"taskID", taskID,
			"servingTaskID", task.ServingTaskID,
			"error", err)

		m.rollbackServingTaskWithRetry(ctx, task, req)

		return nil, errors.NewRPCErrorf(codes.LabelTaskDBInternalError, "failed to update task status: %v", err)
	}

	// 8. Memory state is not cached - next operation will read from DB
	logger.Infow("Label task status updated to PENDING",
		"taskID", taskID)

	return &pbcommon.SuccessResponse{Id: taskID.String()}, nil
}

// getOrCreateStater gets or creates a Stater for the given task (double-checked locking).
func (m *LabelTaskManager) getOrCreateStater(taskID types.UUID) *LabelTaskStater {
	// Fast path: read lock check
	m.staterMutex.RLock()
	if stater, exists := m.staters[taskID]; exists {
		m.staterMutex.RUnlock()
		return stater
	}
	m.staterMutex.RUnlock()

	// Slow path: write lock creation
	m.staterMutex.Lock()
	defer m.staterMutex.Unlock()

	// Double check
	if stater, exists := m.staters[taskID]; exists {
		return stater
	}

	// Create new Stater with taskID-granularity lock
	stater := &LabelTaskStater{
		taskID: taskID,
		mutex:  sync.Mutex{},
	}
	m.staters[taskID] = stater

	return stater
}

// cleanupStater removes a Stater from the map to prevent memory leak.
// Should be called when a task is deleted or no longer needed.
func (m *LabelTaskManager) cleanupStater(taskID types.UUID) {
	m.staterMutex.Lock()
	defer m.staterMutex.Unlock()

	delete(m.staters, taskID)
}

// StopLabelTask requests teardown: transitions task to STOPPING and stops ServingTask.
func (m *LabelTaskManager) StopLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	logger := trace.GetLogger(ctx)
	taskID := types.MustParseUUID(req.GetLabelTaskId())

	// 1. Get or create Stater (taskID-granularity lock) - acquire lock before DB read
	stater := m.getOrCreateStater(taskID)

	// 2. Acquire per-task memory lock
	stater.mutex.Lock()
	defer stater.mutex.Unlock()

	// 3. DB read via repo layer (under lock protection) - only fetch basic info
	task, err := m.labelTaskRepo.GetTaskBasicInfo(ctx, m.db, taskID)
	if err != nil {
		return nil, err // GetTaskBasicInfo already returns formatted error
	}

	// 4. State validation: cannot stop if task is in Init, Stopping, or Failed state
	// Note: Failover and scheduled tasks handle Stopping state, no need for idempotency
	if task.Status == int32(labelapi.LabelTaskStatusInit) ||
		task.Status == int32(labelapi.LabelTaskStatusStopping) ||
		task.Status == int32(labelapi.LabelTaskStatusFailed) {
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskStateConflict,
			"task is in state %d, not allowed to stop",
			task.Status,
		)
	}

	// 5. Update database status to STOPPING via repo layer (with optimistic locking)
	// Note: Update DB first, then call external service (opposite of Start)
	task.Status = int32(labelapi.LabelTaskStatusStopping)
	now := time.Now()
	task.UpdatedAt = now
	task.StoppedAt = &now
	task.Revision++ // Increment revision for optimistic locking
	if err := m.labelTaskRepo.Update(ctx, m.db, task); err != nil {
		return nil, errors.NewRPCErrorf(codes.LabelTaskDBInternalError, "failed to update task status: %v", err)
	}

	// 6. Call InferCenter to stop ServingTask (with retry on failure)
	logger.Infow("Stopping serving task",
		"taskID", taskID,
		"servingTaskID", task.ServingTaskID,
		"currentState", task.Status)

	stopReq := &pbserving.InferenceResourceOpRequest{
		Header: req.GetHeader(),
		Id:     task.ServingTaskID.String(),
	}
	if _, err := m.servingClient.StopServingTask(ctx, stopReq); err != nil {
		// DB is already updated to Stopping, schedule async retry via retryhandler
		logger.Errorw("Failed to stop serving task, scheduling retry",
			"taskID", taskID,
			"servingTaskID", task.ServingTaskID,
			"error", err)

		m.retryStopServingTask(ctx, task, req)
	}

	// 7. Memory state is not cached - next operation will read from DB
	logger.Infow("Label task status updated to STOPPING",
		"taskID", taskID)

	return &pbcommon.SuccessResponse{Id: taskID.String()}, nil
}

// BatchStopLabelTask stops multiple label tasks.
func (m *LabelTaskManager) BatchStopLabelTask(
	_ context.Context,
	_ *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return &pb.BatchLabelTaskResponse{}, nil
}

// retryStopServingTask retries stopping ServingTask with memory lock protection.
// Only stops if task is in Stopping state to ensure safe rollback.
// This function returns immediately - actual stop is handled asynchronously by retryhandler.
func (m *LabelTaskManager) retryStopServingTask(
	ctx context.Context,
	task *labelapi.LabelTaskPO,
	req *pb.QueryLabelTaskRequest,
) {
	logger := trace.GetLogger(ctx)
	taskID := task.ID

	// Build retry key
	retryKey := fmt.Sprintf("label-task-retry-stop-%s", taskID.String())

	// Generate trace ID for retry context
	traceID := types.NewUUID().String()

	// Submit retry stop task to retryhandler
	retryhandler.AddReq(retryhandler.Apply(func() error {
		retryCtx := trace.SetTraceInfo(context.Background(), traceID, task.UserID)
		retryLogger := trace.GetLogger(retryCtx)

		// Step 1: Acquire memory lock to prevent concurrent state changes
		stater := m.getOrCreateStater(taskID)
		stater.mutex.Lock()
		defer stater.mutex.Unlock()

		// Step 2: Re-fetch task to get latest state
		latestTask, err := m.labelTaskRepo.GetTaskBasicInfo(retryCtx, m.db, taskID)
		if err != nil {
			// If task not found, it may have been deleted
			if stderrors.Is(err, gorm.ErrRecordNotFound) {
				retryLogger.Infow("Task not found during retry stop, skipping",
					"taskID", taskID)
				return nil
			}
			retryLogger.Errorw("Failed to get task for retry stop, will retry",
				"taskID", taskID,
				"error", err)
			return fmt.Errorf("failed to get task for retry stop: %w", err)
		}

		// Step 3: Only stop if task is in Stopping state
		// If task is in other states (e.g., Stopped), no need to retry
		if latestTask.Status != int32(labelapi.LabelTaskStatusStopping) {
			retryLogger.Infow("Task is no longer in Stopping state, skipping retry stop",
				"taskID", taskID,
				"currentState", latestTask.Status)
			return nil
		}

		// Step 4: Stop ServingTask
		retryLogger.Infow("Retrying: stopping serving task",
			"taskID", taskID,
			"servingTaskID", latestTask.ServingTaskID,
			"currentState", latestTask.Status)

		stopReq := &pbserving.InferenceResourceOpRequest{
			Header: req.GetHeader(),
			Id:     latestTask.ServingTaskID.String(),
		}
		if _, err := m.servingClient.StopServingTask(retryCtx, stopReq); err != nil {
			// Ignore errors for already stopping/stopped
			if errors.IsError(err, codes.ServingTaskOperateStatusConflict) {
				retryLogger.Infow("Serving task already stopping, skipping",
					"taskID", taskID,
					"servingTaskID", latestTask.ServingTaskID,
					"error", err)
				return nil
			}
			retryLogger.Errorw("Failed to stop serving task, will retry",
				"taskID", taskID,
				"servingTaskID", latestTask.ServingTaskID,
				"error", err)
			return fmt.Errorf("failed to stop serving task: %w", err)
		}

		retryLogger.Infow("Successfully stopped serving task on retry",
			"taskID", taskID,
			"servingTaskID", latestTask.ServingTaskID)

		return nil
	},
		retryhandler.Attempts(0), // Infinite retries
		retryhandler.Type(retryhandler.LabelTaskStopRetryType),
		retryhandler.Key(retryKey),
		retryhandler.OnRetry(func(attempt int, err error) {
			logger.Warnw("Retry stopping serving task",
				"taskID", taskID,
				"attempt", attempt,
				"error", err)
		}),
		retryhandler.AfterSucceed(func() {
			logger.Infow("Serving task stop retry completed successfully",
				"taskID", taskID)
		}),
		retryhandler.AfterFail(func() error {
			// This should never be called with Attempts(0), but handle it anyway
			logger.Errorw("Serving task stop retry failed after exhausting retries (should not happen)",
				"taskID", taskID)
			return nil
		}),
	))
}

// deleteServingTaskForLabelTask deletes the serving task from InferCenter.
// Returns nil if deletion succeeds or task already deleted (404).
func (m *LabelTaskManager) deleteServingTaskForLabelTask(
	ctx context.Context,
	task *labelapi.LabelTaskPO,
	req *pb.QueryLabelTaskRequest,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infow("Deleting serving task",
		"taskID", task.ID,
		"servingTaskID", task.ServingTaskID,
		"currentState", task.Status)

	deleteReq := &pbserving.InferenceResourceOpRequest{
		Header: req.GetHeader(),
		Id:     task.ServingTaskID.String(),
	}
	if _, err := m.servingClient.DeleteServingTask(ctx, deleteReq); err != nil {
		// 404 means serving task already deleted, continue to storage deletion
		if errors.IsError(err, codes.ServingTaskNotFound) {
			logger.Infow("Serving task already deleted (404), proceeding to storage deletion",
				"taskID", task.ID,
				"servingTaskID", task.ServingTaskID)
			return nil
		}
		// Other errors: return error to trigger retry
		logger.Errorw("Failed to delete serving task, will retry",
			"taskID", task.ID,
			"servingTaskID", task.ServingTaskID,
			"error", err)
		return fmt.Errorf("failed to delete serving task: %w", err)
	}
	return nil
}

// deleteStorageForLabelTask deletes temporary files from StorageManager.
func (m *LabelTaskManager) deleteStorageForLabelTask(
	ctx context.Context,
	task *labelapi.LabelTaskPO,
	req *pb.QueryLabelTaskRequest,
) error {
	logger := trace.GetLogger(ctx)
	dataPath := m.buildLabelTaskDataPath(
		task.OrganizationID.String(),
		task.ProjectID.String(),
		task.UserID,
		task.ID,
	)

	logger.Infow("Requesting async deletion of label task data",
		"taskID", task.ID,
		"path", dataPath)

	removeDirReq := &pbstorage.RemoveDirectoryAsyncRequest{
		Header: req.GetHeader(),
		Path:   dataPath,
	}
	if _, err := m.storageClient.RemoveDirectoryAsync(ctx, removeDirReq); err != nil {
		logger.Errorw("Failed to request storage deletion, will retry",
			"taskID", task.ID,
			"path", dataPath,
			"error", err)
		return fmt.Errorf("failed to delete storage: %w", err)
	}
	return nil
}

// softDeleteLabelTaskInDB performs soft-delete on label task in database.
// Re-fetches task to get latest revision and handles concurrent deletion.
func (m *LabelTaskManager) softDeleteLabelTaskInDB(
	ctx context.Context,
	taskID types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	// Re-fetch the task to get latest revision and avoid optimistic locking conflicts
	latestTask, err := m.labelTaskRepo.Get(ctx, m.db, taskID)
	if err != nil {
		// If task not found, it may have been deleted by another process
		if stderrors.Is(err, gorm.ErrRecordNotFound) {
			logger.Infow("Task not found, may have been deleted by another process",
				"taskID", taskID)
			return nil
		}
		logger.Errorw("Failed to get latest task for soft-delete, will retry",
			"taskID", taskID,
			"error", err)
		return fmt.Errorf("failed to get task for soft-delete: %w", err)
	}

	// Check if already soft-deleted (idempotent)
	if latestTask.DeletedAt.Valid {
		logger.Infow("Task already soft-deleted, skipping",
			"taskID", taskID)
		return nil
	}

	now := time.Now()
	latestTask.DeletedAt = gorm.DeletedAt{Time: now, Valid: true}
	latestTask.UpdatedAt = now
	latestTask.Revision++

	if err := m.labelTaskRepo.Update(ctx, m.db, latestTask); err != nil {
		// If task not found during update, it may have been deleted by another process
		if stderrors.Is(err, gorm.ErrRecordNotFound) {
			logger.Infow("Task not found during soft-delete update, may have been deleted by another process",
				"taskID", taskID)
			return nil
		}
		logger.Errorw("Failed to soft-delete task in DB, will retry",
			"taskID", taskID,
			"error", err)
		return fmt.Errorf("failed to soft-delete task: %w", err)
	}
	return nil
}

// deleteLabelTaskWithRetry deletes external resources and performs soft-delete in DB with retryhandler.
// All deletion steps (ServingTask, Storage, DB soft-delete) are retried together on any failure.
// This function returns immediately - actual deletion is handled asynchronously by retryhandler.
func (m *LabelTaskManager) deleteLabelTaskWithRetry(
	ctx context.Context,
	task *labelapi.LabelTaskPO,
	req *pb.QueryLabelTaskRequest,
) {
	logger := trace.GetLogger(ctx)
	taskID := task.ID

	// Build retry key
	retryKey := fmt.Sprintf("label-task-delete-%s", taskID.String())

	// Generate trace ID for retry context
	traceID := types.NewUUID().String()

	// Submit complete deletion task to retryhandler
	retryhandler.AddReq(retryhandler.Apply(func() error {
		retryCtx := trace.SetTraceInfo(context.Background(), traceID, task.UserID)
		retryLogger := trace.GetLogger(retryCtx)

		// Step 1: Delete ServingTask from InferCenter
		if err := m.deleteServingTaskForLabelTask(retryCtx, task, req); err != nil {
			return err
		}

		// Step 2: Delete temporary files from StorageManager
		if err := m.deleteStorageForLabelTask(retryCtx, task, req); err != nil {
			return err
		}

		// Step 3: Soft-delete in database (set DeletedAt)
		if err := m.softDeleteLabelTaskInDB(retryCtx, taskID); err != nil {
			return err
		}

		// Step 4: Clean up stater from map to prevent memory leak
		m.cleanupStater(taskID)

		retryLogger.Infow("Successfully completed label task deletion",
			"taskID", taskID,
			"servingTaskID", task.ServingTaskID)

		return nil
	},
		retryhandler.Attempts(0), // Infinite retries
		retryhandler.Type(retryhandler.LabelTaskDeleteRetryType),
		retryhandler.Key(retryKey),
		retryhandler.OnRetry(func(attempt int, err error) {
			logger.Warnw("Retry deleting label task",
				"taskID", taskID,
				"attempt", attempt,
				"error", err)
		}),
		retryhandler.AfterSucceed(func() {
			logger.Infow("Label task deletion completed successfully",
				"taskID", taskID)
		}),
		retryhandler.AfterFail(func() error {
			// This should never be called with Attempts(0), but handle it anyway
			logger.Errorw("Label task deletion failed after exhausting retries (should not happen)",
				"taskID", taskID)
			return nil
		}),
	))
}

// rollbackServingTaskWithRetry stops ServingTask when DB update fails during start.
// Uses memory lock to check task state before stopping (only stop if in Init or Stopped state).
// This function returns immediately - actual rollback is handled asynchronously by retryhandler.
func (m *LabelTaskManager) rollbackServingTaskWithRetry(
	ctx context.Context,
	task *labelapi.LabelTaskPO,
	req *pb.QueryLabelTaskRequest,
) {
	logger := trace.GetLogger(ctx)
	taskID := task.ID

	// Build retry key
	retryKey := fmt.Sprintf("label-task-rollback-%s", taskID.String())

	// Generate trace ID for retry context
	traceID := types.NewUUID().String()

	// Submit rollback task to retryhandler
	retryhandler.AddReq(retryhandler.Apply(func() error {
		retryCtx := trace.SetTraceInfo(context.Background(), traceID, task.UserID)
		retryLogger := trace.GetLogger(retryCtx)

		// Step 1: Acquire memory lock to prevent concurrent state changes
		stater := m.getOrCreateStater(taskID)
		stater.mutex.Lock()
		defer stater.mutex.Unlock()

		// Step 2: Re-fetch task to get latest state
		latestTask, err := m.labelTaskRepo.GetTaskBasicInfo(retryCtx, m.db, taskID)
		if err != nil {
			// If task not found, it may have been deleted - no need to rollback
			if stderrors.Is(err, gorm.ErrRecordNotFound) {
				retryLogger.Infow("Task not found during rollback, skipping stop",
					"taskID", taskID)
				return nil
			}
			retryLogger.Errorw("Failed to get task for rollback, will retry",
				"taskID", taskID,
				"error", err)
			return fmt.Errorf("failed to get task for rollback: %w", err)
		}

		// Step 3: Only stop if task is in Init or Stopped state (not yet started successfully)
		// If task is in Pending or other states, it means DB update succeeded elsewhere
		if latestTask.Status != int32(labelapi.LabelTaskStatusInit) &&
			latestTask.Status != int32(labelapi.LabelTaskStatusStopped) {
			retryLogger.Infow("Task is no longer in Init/Stopped state, skipping rollback",
				"taskID", taskID,
				"currentState", latestTask.Status)
			return nil
		}

		// Step 4: Stop ServingTask
		retryLogger.Infow("Rolling back: stopping serving task",
			"taskID", taskID,
			"servingTaskID", latestTask.ServingTaskID,
			"currentState", latestTask.Status)

		stopReq := &pbserving.InferenceResourceOpRequest{
			Header: req.GetHeader(),
			Id:     latestTask.ServingTaskID.String(),
		}
		if _, err := m.servingClient.StopServingTask(retryCtx, stopReq); err != nil {
			// Ignore errors for already stopping/stopped
			if errors.IsError(err, codes.ServingTaskOperateStatusConflict) {
				retryLogger.Infow("Serving task already stopping during rollback, skipping",
					"taskID", taskID,
					"servingTaskID", latestTask.ServingTaskID,
					"error", err)
				return nil
			}
			retryLogger.Errorw("Failed to stop serving task during rollback, will retry",
				"taskID", taskID,
				"servingTaskID", latestTask.ServingTaskID,
				"error", err)
			return fmt.Errorf("failed to stop serving task during rollback: %w", err)
		}

		retryLogger.Infow("Successfully rolled back serving task",
			"taskID", taskID,
			"servingTaskID", latestTask.ServingTaskID)

		return nil
	},
		retryhandler.Attempts(0), // Infinite retries
		retryhandler.Type(retryhandler.LabelTaskRollbackRetryType),
		retryhandler.Key(retryKey),
		retryhandler.OnRetry(func(attempt int, err error) {
			logger.Warnw("Retry rolling back serving task",
				"taskID", taskID,
				"attempt", attempt,
				"error", err)
		}),
		retryhandler.AfterSucceed(func() {
			logger.Infow("Serving task rollback completed successfully",
				"taskID", taskID)
		}),
		retryhandler.AfterFail(func() error {
			// This should never be called with Attempts(0), but handle it anyway
			logger.Errorw("Serving task rollback failed after exhausting retries (should not happen)",
				"taskID", taskID)
			return nil
		}),
	))
}

// BatchDeleteLabelTask soft-deletes multiple label tasks.
func (m *LabelTaskManager) BatchDeleteLabelTask(
	_ context.Context,
	_ *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return &pb.BatchLabelTaskResponse{}, nil
}
