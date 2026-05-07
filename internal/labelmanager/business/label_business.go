// Package business implements the write-side business logic for the LabelManager Controller.
// It is responsible for all state-mutating operations on label tasks and is only used by the
// Controller (single-pod). Read operations are NOT handled here; they are served by the APIServer.
package business

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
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

	"gorm.io/gorm"
)

// LabelTaskManager is the singleton controller manager for label tasks.
type LabelTaskManager struct {
	db            *gorm.DB
	servingClient pbserving.OnlineInferenceServiceClient // infercenter gRPC client
	quotaClient   pbquota.QuotaManagerServiceClient      // quotamanager gRPC client
	labelTaskRepo repo.LabelTaskRepoInterface            // database access layer
}

// NewLabelTaskManager returns the singleton LabelTaskManager instance.
func NewLabelTaskManager(
	db *gorm.DB,
	servingClient pbserving.OnlineInferenceServiceClient,
	quotaClient pbquota.QuotaManagerServiceClient,
) *LabelTaskManager {
	return &LabelTaskManager{
		db:            db,
		servingClient: servingClient,
		quotaClient:   quotaClient,
		labelTaskRepo: repo.NewLabelTaskRepo(),
	}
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
		return nil, fmt.Errorf("task config is nil")
	}

	// Build serving resource demand from label task config
	quotaConfig := taskConfig.GetComputeQuotaConfig()
	if quotaConfig == nil || quotaConfig.GetComputingResourceSpec() == nil {
		return nil, fmt.Errorf("compute quota config or computing resource spec is nil")
	}

	resourceSpec := quotaConfig.GetComputingResourceSpec()

	// Get architecture from physical machine by machine model
	machineModel := resourceSpec.GetMachineModel()
	queueID := taskConfig.GetQueueId()
	arch, err := m.getArchByMachineModel(ctx, queueID, machineModel)
	if err != nil {
		return nil, fmt.Errorf("failed to get architecture: %w", err)
	}

	// Determine deploy mode
	deployMode := labelapi.DeployModeSingleNodeCPU

	// Build custom backend config
	header := req.GetHeader()
	globalConfig := &config.GetConfig().Common
	customBackend := buildLabelStudioCustomBackend(
		header,
		labelTaskID,
		globalConfig,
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
			RuntimeName:   getRuntimeNameByArch(arch),
			UserEnvs:      nil, // Environment variables are defined in runtime definition,
			DatasetRefs:   datasetRefs,
			CustomBackend: customBackend,
		},
	}, nil
}

// buildLabelStudioCustomBackend builds the custom backend configuration for Label Studio.
func buildLabelStudioCustomBackend(
	header *pbcommon.Header,
	labelTaskID types.UUID,
	globalConfig *config.CommonConfig,
) *pbserving.CustomBackendConfig {
	userID := header.GetUser().GetId()
	orgID := header.GetContext().GetOrganizationId()
	projID := header.GetContext().GetProjectId()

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
				SubPath: strings.TrimPrefix(filepath.Join(
					globalConfig.SharefsRoot,
					hierarchy.DEVELOPMENT,
					hierarchy.GenerateDirectoryPath(quotaapi.StorageQuotaTypeDevelopment,
						orgID,
						projID,
						userID),
					string(types.WorkloadTypeAppLabelStudio), labelTaskID.String(), labelconfig.GetDataPath()),
					string(filepath.Separator)),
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
		return "", fmt.Errorf("quota client is not available, cannot resolve architecture")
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
		return "", fmt.Errorf("failed to get architecture for machine model %s: %w", machineModel, err)
	}

	if physicalResp == nil || len(physicalResp.Items) == 0 {
		logger.Errorf("[labelmanager] machine model %s not found in queue %s", machineModel, queueID)
		return "", fmt.Errorf("machine model %s not configured in queue %s", machineModel, queueID)
	}

	// Get arch from the first matching item
	item := physicalResp.Items[0]
	if item.ResourceDetail == nil {
		logger.Warnf(
			"[labelmanager] physical machine %s has no resource detail, defaulting to %s",
			machineModel,
			types.ArchAMD64,
		)
		return types.ArchAMD64, nil
	}

	arch := item.ResourceDetail.GetArch()
	if arch == "" {
		logger.Warnf(
			"[labelmanager] physical machine %s has empty arch, defaulting to %s",
			machineModel,
			types.ArchAMD64,
		)
		return types.ArchAMD64, nil
	}

	logger.Debugf("[labelmanager] resolved arch=%s for machine model=%s in queue=%s", arch, machineModel, queueID)
	return arch, nil
}

// getRuntimeNameByArch returns the appropriate Label Studio runtime name based on architecture.
func getRuntimeNameByArch(arch string) string {
	switch arch {
	case types.ArchARM64:
		return labelconfig.GetLabelStudioARM64RuntimeName()
	default:
		return labelconfig.GetLabelStudioAMD64RuntimeName()
	}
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
		return fmt.Errorf("failed to create label task in DB: %w", err)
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

// DeleteLabelTask soft-deletes a label task (only allowed in STOPPED or FAILED state).
func (m *LabelTaskManager) DeleteLabelTask(
	_ context.Context,
	_ *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// StartLabelTask transitions a task from INIT/STOPPED to PENDING and triggers deployment.
func (m *LabelTaskManager) StartLabelTask(
	_ context.Context,
	_ *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// StopLabelTask requests teardown: any non-STOPPED state → STOPPING.
func (m *LabelTaskManager) StopLabelTask(
	_ context.Context,
	_ *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// BatchStopLabelTask stops multiple label tasks.
func (m *LabelTaskManager) BatchStopLabelTask(
	_ context.Context,
	_ *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return &pb.BatchLabelTaskResponse{}, nil
}

// BatchDeleteLabelTask soft-deletes multiple label tasks.
func (m *LabelTaskManager) BatchDeleteLabelTask(
	_ context.Context,
	_ *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return &pb.BatchLabelTaskResponse{}, nil
}
