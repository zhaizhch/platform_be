// Package manager 负责处理训练任务的业务逻辑
package manager

import (
	"context"
	"slices"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	trainapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	traininternal "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	project "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	"gorm.io/gorm"
)

// CheckHeaderAndCreatePermissions 验证请求头部并检查管理权限
func CheckHeaderAndCreatePermissions(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
	queueID types.UUID,
	jobType trainapi.JobType,
	priority string,
) (*api.HeaderAndPermissionCheckResult, error) {
	// 1. 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Debugf("request to process %s: %v", jobType, traceID)

	// 查看详情 单独删除/取消 创建 都走该逻辑
	permissionCode := api.PermissionViewProjectMeta

	// 2. 对project/queue 进行鉴权 判断是否可以使用该队列
	queueName, err := traininternal.CheckQueueWithParentID(db,
		types.MustParseUUID(header.GetContext().GetProjectId()),
		queueID)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.TrainFailedWithQueue, "auth service occurs error")
	}

	// 3. 对project/user 进行鉴权
	permission := traininternal.CheckQueuePermission(queueID, priority)
	allowManage, err := traininternal.CheckManagementPermissions(db, header, permissionCode,
		&permission, true)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied or project is frozen")
	}

	return &api.HeaderAndPermissionCheckResult{
		Context:     ctx,
		Logger:      logger,
		UserID:      userID,
		TraceID:     traceID,
		QueueName:   queueName,
		AllowManage: allowManage,
	}, nil
}

// CheckHeaderAndManagementPermissions 验证请求头部并检查管理权限
func CheckHeaderAndManagementPermissions(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
	jobType trainapi.JobType,
) (*api.HeaderAndPermissionCheckResult, error) {
	// 1. 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(header, true, true, false, true); err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidParams, "invalid header params")
	}

	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Debugf("request to process %s: %v", jobType, traceID)

	// 查看详情 单独删除/取消 都走该逻辑
	permissionCode := api.PermissionViewProjectMeta
	if header.GetContext().GetInManagementMode() {
		permissionCode = api.PermissionViewUserTask
	}

	// 2. 对project进行通用鉴权
	allowManage, err := traininternal.CheckManagementPermissions(db, header, permissionCode,
		nil, false)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied or project is frozen")
	}

	return &api.HeaderAndPermissionCheckResult{
		Context:     ctx,
		Logger:      logger,
		UserID:      userID,
		TraceID:     traceID,
		AllowManage: allowManage,
	}, nil
}

// CheckHeaderAndListPermissions 验证请求头部并检查普通权限
func CheckHeaderAndListPermissions(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
	jobType trainapi.JobType,
) (*api.HeaderAndPermissionCheckResult, error) {
	// 1. 校验并解析请求对象，获得项目ID
	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Debugf("%d request to process %s: %v", userID, jobType, traceID)

	// 列表 批量删除/取消 使用该逻辑
	permissionCode := api.PermissionViewProjectMeta
	if header.GetContext().GetInManagementMode() {
		permissionCode = api.PermissionViewUserTask
	}

	// 2. 对用户进行所拥有的权限进行的获取
	projectList, err := traininternal.CheckListPermissionsAndGetOrg(db, header, permissionCode)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}
	if len(projectList) == 0 {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	return &api.HeaderAndPermissionCheckResult{
		Context:       ctx,
		Logger:        logger,
		UserID:        userID,
		ProjectIDList: projectList,
		TraceID:       traceID,
	}, nil
}

// BuildListTasksParams 构建任务列表查询参数
func BuildListTasksParams(
	req *pb.ListTasksRequest,
	userID int64,
	jobType trainapi.JobType,
	projectList []types.UUID,
) api.TrainServiceQueryParams {
	params := api.TrainServiceQueryParams{
		BaseQueryParams: api.BaseQueryParams{
			Paging: types.Paging{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
				Sort:     req.Paging.GetSort(),
				Order:    req.Paging.GetOrder(),
			},
			Name:        req.GetName(),
			UserID:      userID,
			JobType:     string(jobType),
			IsAdmin:     req.GetHeader().GetContext().GetInManagementMode(),
			ProjectList: projectList,
			Priority:    req.GetPriority(),
		},
		FineTuneType:              req.GetFineTuneType(),
		FineTuneParameterStrategy: req.GetFineTuneParameterStrategy(),
		TrainFramework:            req.GetTrainFramework(),
	}

	// 处理组织ID
	if req.Header.Context.OrganizationId != "" {
		params.BaseQueryParams.OrganizationID = types.MustParseUUID(req.Header.Context.OrganizationId)
	}

	// 处理队列ID
	if req.GetQueueId() != "" {
		params.BaseQueryParams.QueueID = types.MustParseUUID(req.GetQueueId())
	}
	// 处理状态列表
	if len(req.JobStatus) > 0 {
		states := make([]int, 0, len(req.JobStatus))
		for _, status := range req.JobStatus {
			if state, err := strconv.Atoi(status); err == nil {
				states = append(states, state)
			}
		}
		params.BaseQueryParams.States = states
	}

	return params
}

// FilterTasksForDelete 筛选可删除的任务
// 当前 批量模式仅限在管理员模式下进行
func (m *TrainTaskManager) FilterTasksForDelete(
	ctx context.Context,
	trainIDs []types.UUID,
	allowProjectIDs types.UUIDList,
) (allowedJobIDs []types.UUID, failedJobIDs []string, failedReasons []string, err error) {
	// 获取指定对象，并检查主属性
	allowJobIDs := make([]types.UUID, 0, len(trainIDs))

	failedJobIDs = make([]string, 0)
	failedReasons = make([]string, 0)

	for _, trainID := range trainIDs {
		task, err := m.GetTrainDetailLite(ctx, trainID)
		if err != nil {
			zap.S().Errorf("get train detail failed: %v", err)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "job not found")
			continue
		}

		if !slices.Contains(allowProjectIDs, task.ProjectID) {
			zap.S().
				Warnf("task is not in project, cannot delete. task project ID: %v, allow project IDs: %v", task.ProjectID, allowProjectIDs)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "task is not in project")
			continue
		}

		// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
		if !check.IsFinalState(task.TrainStatus) {
			zap.S().Errorf("task is not in final state, cannot delete. current status: %v", task.TrainStatus)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "task is not in final state")
			continue
		}

		// 添加到待处理任务列表
		allowJobIDs = append(allowJobIDs, task.TrainID)
	}

	return allowJobIDs, failedJobIDs, failedReasons, nil
}

// FilterTasksForCancel 筛选可取消的任务
// 当前 批量模式仅限在管理员模式下进行
func (m *TrainTaskManager) FilterTasksForCancel(
	ctx context.Context,
	trainIDs []types.UUID,
	allowProjectIDs types.UUIDList,
) (allowedTasks []*entity.TrainDetailEntity, failedJobIDs []string, failedReasons []string, err error) {
	// 获取指定对象，并检查
	tasks := make([]*entity.TrainDetailEntity, 0, len(trainIDs))
	failedJobIDs = make([]string, 0)
	failedReasons = make([]string, 0)

	for _, trainID := range trainIDs {
		task, err := m.GetTrainDetailLite(ctx, trainID)
		if err != nil {
			zap.S().Errorf("get train detail failed: %v", err)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "job not found")
			continue
		}

		// 检查项目ID是否匹配
		if !slices.Contains(allowProjectIDs, task.ProjectID) {
			zap.S().
				Warnf("task is not in project, cannot cancel. task project ID: %v, allow project IDs: %v", task.ProjectID, allowProjectIDs)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "task is not in project")
			continue
		}

		// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
		if check.IsFinalState(task.TrainStatus) || task.TrainStatus == int32(types.Canceling) {
			zap.S().Warnf("task is in final state, cannot cancel. current status: %v", task.TrainStatus)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "task is in final state or cancelling")
			continue
		}

		// 添加到待处理任务列表
		tasks = append(tasks, task)
	}

	return tasks, failedJobIDs, failedReasons, nil
}

// PrepareTasksForCancel 准备要取消的任务实体
func PrepareTasksForCancel(tasks []*entity.TrainDetailEntity) []*entity.TrainDetailEntity {
	taskEntities := make([]*entity.TrainDetailEntity, 0, len(tasks))
	for _, task := range tasks {
		task.TrainStatus = int32(types.Canceling)
		taskEntities = append(taskEntities, task)
	}
	return taskEntities
}

// BuildEntityFromFineTuneRequest 从CreateFinetunesTaskRequest构建TrainDetailEntity
func BuildEntityFromFineTuneRequest(
	req *pb.CreateFinetunesTaskRequest,
) *entity.TrainDetailEntity {
	result := entity.TrainDetailEntity{
		Name:                      req.GetName(),
		Description:               req.GetDescription(),
		UserID:                    req.GetHeader().GetUser().GetId(),
		ProjectID:                 types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetProjectId()),
		OrganizationID:            types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetOrganizationId()),
		JobType:                   string(trainapi.JobTypeFinetunes),
		TrainFramework:            v1.PyTorchJobKind, // 默认使用PyTorch框架
		FineTuneType:              req.FineTuneType,
		FineTuneParameterStrategy: req.FineTuneParameterStrategy,
		TrainStatus:               int32(types.Pending),
		Version:                   1,
		RetryCount:                0,
	}

	// 处理模型信息
	buildModelFromRequest(req, &result)

	// 处理训练数据集
	buildTrainDatasetsFromRequest(req, &result)

	// 处理超参数
	buildHyperParametersFromRequest(req, &result)

	// 处理运行时配置
	buildRuntimeConfigFromRequest(req, &result)

	return &result
}

// buildModelFromRequest 从请求构建模型信息
func buildModelFromRequest(req *pb.CreateFinetunesTaskRequest, result *entity.TrainDetailEntity) {
	if req.GetModel() != nil {
		models := make([]*api.ResourceIdentifier, 0)
		models = append(models, &api.ResourceIdentifier{
			ID:   req.GetModel().GetId(),
			Name: req.GetModel().GetName(),
			Rev:  req.GetModel().GetRev(),
		})
		result.Model = models
	}
}

// buildTrainDatasetsFromRequest 从请求构建训练数据集信息
func buildTrainDatasetsFromRequest(req *pb.CreateFinetunesTaskRequest, result *entity.TrainDetailEntity) {
	if req.GetTrainDatasets() != nil {
		datasets := make([]*api.ResourceIdentifier, 0)
		for _, ds := range req.GetTrainDatasets().GetDatasets() {
			datasets = append(datasets, &api.ResourceIdentifier{
				ID:   ds.GetId(),
				Name: ds.GetName(),
				Rev:  ds.GetRev(),
			})
		}
		result.TrainDatasets = entity.TrainDataset{
			Datasets: datasets,
			ValSize:  req.GetTrainDatasets().GetValSize(),
		}
	}
}

// buildHyperParametersFromRequest 从请求构建超参数信息
func buildHyperParametersFromRequest(req *pb.CreateFinetunesTaskRequest, result *entity.TrainDetailEntity) {
	if req.GetHyperParameters() == nil {
		return
	}

	result.HyperParameters = entity.HyperParameters{
		Epochs:                    req.GetHyperParameters().GetEpochs(),
		LearningRate:              req.GetHyperParameters().GetLearningRate(),
		MaxSamples:                req.GetHyperParameters().GetMaxSamples(),
		WarmupSteps:               req.GetHyperParameters().GetWarmupSteps(),
		MaxSeqLength:              req.GetHyperParameters().GetMaxSeqLength(),
		GradientAccumulationSteps: req.GetHyperParameters().GetGradientAccumulationSteps(),
		OptimizationMethod:        req.GetHyperParameters().GetOptimizationMethod(),
		LoggingSteps:              req.GetHyperParameters().GetLoggingSteps(),
		SaveSteps:                 req.GetHyperParameters().GetSaveSteps(),
		ExtraParams:               req.GetHyperParameters().GetExtraParams().AsMap(),
		AccelerateMode:            req.GetHyperParameters().GetAccelerateMode(),
		DistributionMode:          req.GetDistributionMode(),
		Template:                  req.GetHyperParameters().GetTemplate(),
		QuantizationBit:           req.GetHyperParameters().GetQuantizationBit(),
	}

	// 处理sft/pt专属字段
	buildSpecializedParameters(req, result)

	// 处理LoraParameters
	buildLoraParameters(req, result)

	// 处理FSDPParameters
	buildFSDPParameters(req, result)

	// 处理DeepspeedParameters
	buildDeepspeedParameters(req, result)
}

// buildSpecializedParameters 处理sft/pt专属字段
func buildSpecializedParameters(req *pb.CreateFinetunesTaskRequest, result *entity.TrainDetailEntity) {
	if req.GetFineTuneType() == trainapi.FineTuneTypeList[0] {
		result.HyperParameters.PTParams = &entity.PTParameters{
			PerDeviceTrainBatchSize: req.GetHyperParameters().GetPtParams().GetPerDeviceTrainBatchSize(),
			LrSchedulerType:         req.GetHyperParameters().GetPtParams().GetLrSchedulerType(),
			DoTrain:                 req.GetHyperParameters().GetPtParams().GetDoTrain(),
			OverwriteCache:          req.GetHyperParameters().GetPtParams().GetOverwriteCache(),
			PreprocessingNumWorkers: req.GetHyperParameters().GetPtParams().GetPreprocessingNumWorkers(),
			PlotLoss:                req.GetHyperParameters().GetPtParams().GetPlotLoss(),
			OverwriteOutputDir:      req.GetHyperParameters().GetPtParams().GetOverwriteOutputDir(),
			BF16:                    req.GetHyperParameters().GetPtParams().GetBf16(),
			DdpTimeout:              req.GetHyperParameters().GetPtParams().GetDdpTimeout(),
		}
	} else if req.GetFineTuneType() == trainapi.FineTuneTypeList[1] {
		result.HyperParameters.SFTParams = &entity.SFTParameters{
			BatchSize:   req.GetHyperParameters().GetSftParams().GetBatchSize(),
			MaxGradNorm: req.GetHyperParameters().GetSftParams().GetMaxGradNorm(),
			ValSize:     req.GetHyperParameters().GetSftParams().GetValSize(),
		}
	}
}

// buildLoraParameters 处理LoraParameters
func buildLoraParameters(req *pb.CreateFinetunesTaskRequest, result *entity.TrainDetailEntity) {
	if req.GetHyperParameters().GetLoraParams() == nil {
		return
	}

	result.HyperParameters.LoraParams = &entity.LoraParameters{
		LoraRank:         req.GetHyperParameters().GetLoraParams().GetLoraRank(),
		LoraAlpha:        req.GetHyperParameters().GetLoraParams().GetLoraAlpha(),
		LoraDropout:      req.GetHyperParameters().GetLoraParams().GetLoraDropout(),
		LoraTarget:       req.GetHyperParameters().GetLoraParams().GetLoraTarget(),
		AdditionalTarget: req.GetHyperParameters().GetLoraParams().GetAdditionalTarget(),
	}
}

// buildFSDPParameters 处理FSDPParameters
func buildFSDPParameters(req *pb.CreateFinetunesTaskRequest, result *entity.TrainDetailEntity) {
	if req.GetDistributionMode() != trainapi.FineTuneDistributeList[2] {
		return
	}

	result.HyperParameters.FSDPParams = &entity.FSDPParams{
		FSDPAutoWrapPolicy:         req.GetHyperParameters().GetFsdpParams().GetFsdpAutoWrapPolicy(),
		FSDPBackwardPrefetch:       req.GetHyperParameters().GetFsdpParams().GetFsdpBackwardPrefetch(),
		FSDPForwardPrefetch:        req.GetHyperParameters().GetFsdpParams().GetFsdpForwardPrefetch(),
		FSDPCPURAMEfficientLoading: req.GetHyperParameters().GetFsdpParams().GetFsdpCpuRamEfficientLoading(),
		FSDPOffloadParams:          req.GetHyperParameters().GetFsdpParams().GetFsdpOffloadParams(),
		FSDPShardingStrategy:       req.GetHyperParameters().GetFsdpParams().GetFsdpShardingStrategy(),
		FSDPStateDictType:          req.GetHyperParameters().GetFsdpParams().GetFsdpStateDictType(),
		FSDPSyncModuleStates:       req.GetHyperParameters().GetFsdpParams().GetFsdpSyncModuleStates(),
		FSDPUseOrigParams:          req.GetHyperParameters().GetFsdpParams().GetFsdpUseOrigParams(),
	}
}

// buildDeepspeedParameters 处理DeepspeedParameters
func buildDeepspeedParameters(req *pb.CreateFinetunesTaskRequest, result *entity.TrainDetailEntity) {
	if req.GetDistributionMode() != trainapi.FineTuneDistributeList[1] {
		return
	}

	result.HyperParameters.Deepspeed = &entity.Deepspeed{
		TrainMicroBatchSizePerGpu: types.DefaultTrainMicroBatchSizePerGpu,
	}
	result.HyperParameters.Deepspeed.ZeroOptimization = &entity.ZeroOptimization{
		Stage: types.DefaultDeepspeedStage,
	}
	result.HyperParameters.Deepspeed.ZeroOptimization.OffloadOptimizer = &entity.OffloadOptimizerConfig{
		Device:    req.GetHyperParameters().GetDeepspeedParams().GetOffloadOptimizer().GetDevice(),
		PinMemory: req.GetHyperParameters().GetDeepspeedParams().GetOffloadOptimizer().GetPinMemory(),
	}
	result.HyperParameters.Deepspeed.ZeroOptimization.OffloadParam = &entity.OffloadOptimizerConfig{
		Device:    req.GetHyperParameters().GetDeepspeedParams().GetOffloadParam().GetDevice(),
		PinMemory: req.GetHyperParameters().GetDeepspeedParams().GetOffloadParam().GetPinMemory(),
	}
}

// buildRuntimeConfigFromRequest 从请求构建运行时配置信息
func buildRuntimeConfigFromRequest(req *pb.CreateFinetunesTaskRequest, result *entity.TrainDetailEntity) {
	if req.GetRuntimeConfig() != nil {
		result.RuntimeConfig = entity.TrainingRuntimeConfig{
			QueueID:  types.MustParseUUIDContainEmptyStr(req.GetRuntimeConfig().GetQueueId()),
			Priority: req.GetRuntimeConfig().GetPriority(),
			Strategy: req.GetRuntimeConfig().GetStrategy(),
			Envs:     req.GetRuntimeConfig().GetEnvs(),
		}

		// 处理ResourceGroups
		if req.GetRuntimeConfig().GetResourceGroups() != nil {
			result.RuntimeConfig.ResourceGroups = req.GetRuntimeConfig().GetResourceGroups()
		}
		result.RuntimeConfig.EnableAutoFaultTolerance = req.GetRuntimeConfig().GetEnableAutoFaultTolerance()
		result.RuntimeConfig.FtMaxRetries = req.GetRuntimeConfig().GetFtMaxRetries()
	}
}

// BuildEntityFromTrainRequest 从CreateTrainingsTaskRequest构建TrainDetailEntity
func BuildEntityFromTrainRequest(req *pb.CreateTrainingsTaskRequest) *entity.TrainDetailEntity {
	result := entity.TrainDetailEntity{
		Name:           req.GetName(),
		Description:    req.GetDescription(),
		UserID:         req.GetHeader().GetUser().GetId(),
		ProjectID:      types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetProjectId()),
		OrganizationID: types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetOrganizationId()),
		JobType:        string(trainapi.JobTypeTrainings),
		TrainFramework: req.GetTrainFramework(),
		TrainStatus:    int32(types.Pending),
		Version:        1,
		RetryCount:     0,
	}

	// 直接赋值结构体，无需JSON转换
	if len(req.GetModel()) != 0 {
		models := make([]*api.ResourceIdentifier, 0)
		for _, model := range req.GetModel() {
			models = append(models, &api.ResourceIdentifier{
				ID:   model.GetId(),
				Name: model.GetName(),
				Rev:  model.GetRev(),
			})
		}
		result.Model = models
	}

	if req.GetTrainDatasets() != nil {
		datasets := make([]*api.ResourceIdentifier, 0)
		for _, ds := range req.GetTrainDatasets().GetDatasets() {
			datasets = append(datasets, &api.ResourceIdentifier{
				ID:   ds.GetId(),
				Name: ds.GetName(),
				Rev:  ds.GetRev(),
			})
		}
		result.TrainDatasets = entity.TrainDataset{
			Datasets: datasets,
			ValSize:  req.GetTrainDatasets().GetValSize(),
		}
	}

	if req.GetRuntimeConfig() != nil {
		result.RuntimeConfig = entity.TrainingRuntimeConfig{
			QueueID:  types.MustParseUUIDContainEmptyStr(req.GetRuntimeConfig().GetQueueId()),
			Priority: req.GetRuntimeConfig().GetPriority(),
			Strategy: req.GetRuntimeConfig().GetStrategy(),
			Envs:     req.GetRuntimeConfig().GetEnvs(),
		}

		// 处理ResourceGroups
		if req.GetRuntimeConfig().GetResourceGroups() != nil {
			result.RuntimeConfig.ResourceGroups = req.GetRuntimeConfig().GetResourceGroups()
		}

		// 处理镜像
		if req.GetImage() != nil {
			result.RuntimeConfig.Image = &api.ResourceIdentifier{
				ID:  req.GetImage().GetId(),
				Rev: req.GetImage().GetRev(),
			}
		}
		result.RuntimeConfig.EnableAutoFaultTolerance = req.GetRuntimeConfig().GetEnableAutoFaultTolerance()
		result.RuntimeConfig.FtMaxRetries = req.GetRuntimeConfig().GetFtMaxRetries()
	}

	// 代码
	if req.GetTrainCode() != nil {
		result.TrainCode = api.TrainCodeConfig{
			CodeAddress: req.GetTrainCode().GetCodeAddress(),
			CodeSource:  req.GetTrainCode().GetCodeSource(),
			ExtraParams: req.GetTrainCode().GetExtraParams().AsMap(),
			LaunchCmd:   req.GetTrainCode().GetLaunchCmd(),
			Branch:      req.GetTrainCode().GetBranch(),
		}
	}

	// 环境变量
	if req.GetRuntimeConfig().GetEnvs() != nil {
		result.RuntimeConfig.Envs = req.GetRuntimeConfig().GetEnvs()
	}

	return &result
}

// ConvertToPBByTrainDetail 将TrainDetailEntity转换为PB格式的TrainDetailResponse
func ConvertToPBByTrainDetail(ctx context.Context,
	detailEntity *entity.TrainDetailEntity,
	db *gorm.DB,
) (*pb.TrainDetailResponse, error) {
	if detailEntity == nil {
		return nil, errors.NewRPCErrorf(codes.GetTrainDetailFailed, "train detail not found")
	}

	// 初始化变量
	var names map[int64]string
	var otherNamesMap map[string]*project.OrgUnitInTree
	var err error

	names, err = traininternal.GetNamesByUserIDs(ctx, db, []int64{detailEntity.UserID})
	if err != nil {
		zap.S().Errorf("[TrainDetail] failed to get user name: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.TrainExternalServiceError,
			"%s",
			"auth service occurs error:"+err.Error(),
		)
	}

	// 合并三个append操作为一个
	queryArray := []*project.OrgUnit{
		{
			ID:   detailEntity.ProjectID,
			Type: types.ProjectLevel,
		},
		{
			ID:   detailEntity.OrganizationID,
			Type: types.OrganizationLevel,
		},
		{
			ID:   detailEntity.RuntimeConfig.QueueID,
			Type: types.QueueLevel,
		},
	}

	otherNamesMap, err = traininternal.GetNamesByTypeIDs(ctx, db, queryArray)
	if err != nil {
		zap.S().Errorf("[TrainDetail] failed to get other names: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.TrainExternalServiceError,
			"%s",
			"auth service occurs error:"+err.Error(),
		)
	}

	// 字段映射
	detail := &pb.TrainDetailResponse{
		Id:                detailEntity.ID,
		CreatedAt:         detailEntity.CreatedAt.String(),
		UpdatedAt:         detailEntity.UpdatedAt.String(),
		UserId:            detailEntity.UserID,
		UserName:          names[detailEntity.UserID],
		ProjectId:         detailEntity.ProjectID.String(),
		ProjectName:       otherNamesMap[detailEntity.ProjectID.String()].Name,
		OrganizationId:    detailEntity.OrganizationID.String(),
		OrganizationName:  otherNamesMap[detailEntity.OrganizationID.String()].Name,
		JobType:           detailEntity.JobType,
		TrainFramework:    detailEntity.TrainFramework,
		Name:              detailEntity.Name,
		TrainId:           detailEntity.TrainID.String(),
		ParameterStrategy: detailEntity.FineTuneParameterStrategy,
		Description:       detailEntity.Description,
		TrainStatus:       types.StatusToString(types.State(detailEntity.TrainStatus)),
		TrainMsg:          detailEntity.TrainMsg,
		QueueId:           detailEntity.RuntimeConfig.QueueID.String(),
		QueueName:         otherNamesMap[detailEntity.RuntimeConfig.QueueID.String()].Name,
		Priority:          detailEntity.RuntimeConfig.Priority,
		DistributionMode:  detailEntity.HyperParameters.DistributionMode,
	}

	// 微调任务特有字段处理
	if detailEntity.JobType == string(trainapi.JobTypeFinetunes) {
		detail.ParameterStrategy = detailEntity.FineTuneParameterStrategy
		detail.TrainType = detailEntity.FineTuneType
	} else {
		detail.Image = &pbcommon.ResourceIdentifier{
			Id:  detailEntity.RuntimeConfig.Image.ID,
			Rev: detailEntity.RuntimeConfig.Image.Rev,
		}
	}

	// 处理时间字段
	handleTimeFields(detailEntity, detail)

	// 处理复杂字段
	handleStructFields(detailEntity, detail)

	return detail, nil
}

// ConvertToPBTrainList 将TrainDetailEntity转换为PB格式的TrainListResponse
func ConvertToPBTrainList(detailEntity *entity.TrainDetailEntity) (*pb.TrainListResponse, int64, []*project.OrgUnit) {
	if detailEntity == nil {
		return nil, -1, nil
	}

	// 简单字段映射
	list := &pb.TrainListResponse{
		Id:                       detailEntity.ID,
		CreatedAt:                detailEntity.CreatedAt.String(),
		UserId:                   detailEntity.UserID,
		ProjectId:                detailEntity.ProjectID.String(),
		OrganizationId:           detailEntity.OrganizationID.String(),
		JobType:                  detailEntity.JobType,
		Name:                     detailEntity.Name,
		TrainId:                  detailEntity.TrainID.String(),
		TrainType:                detailEntity.FineTuneType,
		ParameterStrategy:        detailEntity.FineTuneParameterStrategy,
		TrainStatus:              types.StatusToString(types.State(detailEntity.TrainStatus)),
		QueueId:                  detailEntity.RuntimeConfig.QueueID.String(),
		Priority:                 detailEntity.RuntimeConfig.Priority,
		Location:                 detailEntity.TrainResults.Location,
		TrainFramework:           detailEntity.TrainFramework,
		EnableAutoFaultTolerance: detailEntity.RuntimeConfig.EnableAutoFaultTolerance,
		FtMaxRetries:             detailEntity.RuntimeConfig.FtMaxRetries,
	}

	// 处理时间字段
	if detailEntity.BeginTime != nil {
		list.BeginTime = detailEntity.BeginTime.String()
	}
	if detailEntity.EndTime != nil {
		list.EndTime = detailEntity.EndTime.String()
	}

	if len(detailEntity.Model) > 0 {
		// 处理模型字段: Model现在是一个数组
		models := make([]*pbcommon.ResourceIdentifier, 0, len(detailEntity.Model))
		for _, model := range detailEntity.TrainResults.ModelRevisions {
			models = append(models, &pbcommon.ResourceIdentifier{
				Id:   model.ModelID,
				Name: model.SourceName,
			})
		}
		list.Model = models
	}

	// 处理复杂字段: TrainDatasets
	if len(detailEntity.TrainDatasets.Datasets) > 0 || detailEntity.TrainDatasets.ValSize != 0 {
		datasets := make([]*pbcommon.ResourceIdentifier, 0)
		for _, ds := range detailEntity.TrainDatasets.Datasets {
			datasets = append(datasets, &pbcommon.ResourceIdentifier{
				Id:   ds.ID,
				Name: ds.Name,
				Rev:  ds.Rev,
			})
		}
		list.TrainDatasets = &pb.TrainDataset{
			Datasets: datasets,
			ValSize:  detailEntity.TrainDatasets.ValSize,
		}
	}

	// 合并三个append操作为一个
	queryArray := []*project.OrgUnit{
		{
			ID:   detailEntity.ProjectID,
			Type: types.ProjectLevel,
		},
		{
			ID:   detailEntity.OrganizationID,
			Type: types.OrganizationLevel,
		},
		{
			ID:   detailEntity.RuntimeConfig.QueueID,
			Type: types.QueueLevel,
		},
	}

	return list, detailEntity.UserID, queryArray
}

// handleTimeFields 处理时间字段
func handleTimeFields(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if entity.BeginTime != nil {
		detail.BeginTime = entity.BeginTime.String()
	}
	if entity.EndTime != nil {
		detail.EndTime = entity.EndTime.String()
	}
}

// handleStructFields 处理结构体格式的复杂字段
func handleStructFields(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	// 处理复杂字段: Model
	handleModelField(entity, detail)

	// 处理复杂字段: TrainDatasets
	handleTrainDatasetsField(entity, detail)

	// 处理复杂字段: HyperParameters
	handleHyperParametersField(entity, detail)

	// 处理复杂字段: RuntimeConfig
	handleRuntimeConfigField(entity, detail)

	// 处理trainCode
	handleTrainCodeField(entity, detail)
}

// handleModelField 处理模型字段
func handleModelField(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if len(entity.Model) > 0 {
		models := make([]*pbcommon.ResourceIdentifier, 0, len(entity.Model))
		for _, model := range entity.Model {
			// 只有当模型至少有一个非空字段时才添加
			if model.ID != "" || model.Name != "" || model.Rev != "" {
				models = append(models, &pbcommon.ResourceIdentifier{
					Id:   model.ID,
					Name: model.Name,
					Rev:  model.Rev,
				})
			}
		}
		detail.Model = models
	}
}

// handleTrainDatasetsField 处理训练数据集字段
func handleTrainDatasetsField(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if len(entity.TrainDatasets.Datasets) > 0 || entity.TrainDatasets.ValSize != 0 {
		datasets := make([]*pbcommon.ResourceIdentifier, 0)
		for _, ds := range entity.TrainDatasets.Datasets {
			datasets = append(datasets, &pbcommon.ResourceIdentifier{
				Id:   ds.ID,
				Name: ds.Name,
				Rev:  ds.Rev,
			})
		}
		detail.TrainDatasets = &pb.TrainDataset{
			Datasets: datasets,
			ValSize:  entity.TrainDatasets.ValSize,
		}
	}
}

// handleHyperParametersField 处理超参数字段
func handleHyperParametersField(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if !hasHyperParameters(entity) {
		return
	}

	detail.HyperParameters = buildHyperParameters(entity)

	// 处理LoraParameters
	handleLoraParameters(entity, detail)

	// 处理ExtraParams
	handleHyperExtraParams(entity, detail)
}

// hasHyperParameters 检查是否存在超参数
func hasHyperParameters(entity *entity.TrainDetailEntity) bool {
	hp := entity.HyperParameters
	return hp.Epochs != 0 || hp.LearningRate != 0 || hp.BatchSize != 0 ||
		hp.MaxSamples != 0 || hp.WarmupSteps != 0 || hp.MaxSeqLength != 0 ||
		hp.MaxGradNorm != 0 || hp.GradientAccumulationSteps != 0 ||
		hp.OptimizationMethod != "" || hp.LoggingSteps != 0 || hp.SaveSteps != 0 ||
		hp.LoraParams != nil || len(hp.ExtraParams) > 0 || hp.AccelerateMode != ""
}

// buildHyperParameters 构建超参数对象
func buildHyperParameters(entity *entity.TrainDetailEntity) *pb.HyperParameters {
	result := &pb.HyperParameters{
		Epochs:                    entity.HyperParameters.Epochs,
		LearningRate:              entity.HyperParameters.LearningRate,
		MaxSamples:                entity.HyperParameters.MaxSamples,
		WarmupSteps:               entity.HyperParameters.WarmupSteps,
		MaxSeqLength:              entity.HyperParameters.MaxSeqLength,
		GradientAccumulationSteps: entity.HyperParameters.GradientAccumulationSteps,
		OptimizationMethod:        entity.HyperParameters.OptimizationMethod,
		LoggingSteps:              entity.HyperParameters.LoggingSteps,
		SaveSteps:                 entity.HyperParameters.SaveSteps,
		AccelerateMode:            entity.HyperParameters.AccelerateMode,
		QuantizationBit:           entity.HyperParameters.QuantizationBit,
	}

	// 检查 PTParams 是否为 nil 指针，避免在反射时发生 panic
	if entity.HyperParameters.PTParams != nil && entity.FineTuneType == trainapi.FineTuneTypeList[0] {
		pt := &pb.PTParameters{
			PerDeviceTrainBatchSize: entity.HyperParameters.PTParams.PerDeviceTrainBatchSize,
			LrSchedulerType:         entity.HyperParameters.PTParams.LrSchedulerType,
			DoTrain:                 entity.HyperParameters.PTParams.DoTrain,
			OverwriteCache:          entity.HyperParameters.PTParams.OverwriteCache,
			PreprocessingNumWorkers: entity.HyperParameters.PTParams.PreprocessingNumWorkers,
			PlotLoss:                entity.HyperParameters.PTParams.PlotLoss,
			OverwriteOutputDir:      entity.HyperParameters.PTParams.OverwriteOutputDir,
			Bf16:                    entity.HyperParameters.PTParams.BF16,
			DdpTimeout:              entity.HyperParameters.PTParams.DdpTimeout,
		}
		result.PtParams = pt
	} else if entity.HyperParameters.SFTParams != nil && entity.FineTuneType == trainapi.FineTuneTypeList[1] {
		sft := &pb.SFTParameters{
			BatchSize:   entity.HyperParameters.SFTParams.BatchSize,
			MaxGradNorm: entity.HyperParameters.SFTParams.MaxGradNorm,
			ValSize:     entity.HyperParameters.SFTParams.ValSize,
		}
		result.SftParams = sft
	}

	// 处理deepspeed/fsdp参数
	if entity.HyperParameters.DistributionMode == trainapi.FineTuneDistributeList[2] {
		fsdp := &pb.FSDPParameters{
			FsdpAutoWrapPolicy:         entity.HyperParameters.FSDPParams.FSDPAutoWrapPolicy,
			FsdpBackwardPrefetch:       entity.HyperParameters.FSDPParams.FSDPBackwardPrefetch,
			FsdpForwardPrefetch:        entity.HyperParameters.FSDPParams.FSDPForwardPrefetch,
			FsdpCpuRamEfficientLoading: entity.HyperParameters.FSDPParams.FSDPCPURAMEfficientLoading,
			FsdpOffloadParams:          entity.HyperParameters.FSDPParams.FSDPOffloadParams,
			FsdpShardingStrategy:       entity.HyperParameters.FSDPParams.FSDPShardingStrategy,
			FsdpStateDictType:          entity.HyperParameters.FSDPParams.FSDPStateDictType,
			FsdpSyncModuleStates:       entity.HyperParameters.FSDPParams.FSDPSyncModuleStates,
			FsdpUseOrigParams:          entity.HyperParameters.FSDPParams.FSDPUseOrigParams,
		}
		result.FsdpParams = fsdp
	} else if entity.HyperParameters.DistributionMode == trainapi.FineTuneDistributeList[1] {
		offloadOptimizer := &pb.OffloadConfig{
			Device:    entity.HyperParameters.Deepspeed.ZeroOptimization.OffloadOptimizer.Device,
			PinMemory: entity.HyperParameters.Deepspeed.ZeroOptimization.OffloadOptimizer.PinMemory,
		}
		offloadParam := &pb.OffloadConfig{
			Device:    entity.HyperParameters.Deepspeed.ZeroOptimization.OffloadParam.Device,
			PinMemory: entity.HyperParameters.Deepspeed.ZeroOptimization.OffloadParam.PinMemory,
		}
		deepspeed := &pb.DeepspeedParams{
			OffloadOptimizer: offloadOptimizer,
			OffloadParam:     offloadParam,
		}
		result.DeepspeedParams = deepspeed
	}

	return result
}

// handleLoraParameters 处理Lora参数
func handleLoraParameters(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if entity.HyperParameters.LoraParams != nil {
		detail.HyperParameters.LoraParams = &pb.LoraParameters{
			LoraRank:         entity.HyperParameters.LoraParams.LoraRank,
			LoraAlpha:        entity.HyperParameters.LoraParams.LoraAlpha,
			LoraDropout:      entity.HyperParameters.LoraParams.LoraDropout,
			LoraTarget:       entity.HyperParameters.LoraParams.LoraTarget,
			AdditionalTarget: entity.HyperParameters.LoraParams.AdditionalTarget,
		}
	}
}

// handleHyperExtraParams 处理超参数额外参数
func handleHyperExtraParams(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if len(entity.HyperParameters.ExtraParams) > 0 {
		extraParamsStruct, err := structpb.NewStruct(entity.HyperParameters.ExtraParams)
		if err == nil {
			detail.HyperParameters.ExtraParams = extraParamsStruct
		}
	}
}

// handleRuntimeConfigField 处理运行时配置字段
func handleRuntimeConfigField(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if entity.RuntimeConfig.QueueID.String() != "" || entity.RuntimeConfig.Priority != "" ||
		entity.RuntimeConfig.Strategy != "" || len(entity.RuntimeConfig.Envs) > 0 ||
		len(entity.RuntimeConfig.ResourceGroups) > 0 || entity.RuntimeConfig.Image != nil ||
		entity.RuntimeConfig.EnableAutoFaultTolerance ||
		entity.RuntimeConfig.FtMaxRetries > 0 {
		detail.RuntimeConfig = &pb.TrainingRuntimeConfig{
			QueueId:                  entity.RuntimeConfig.QueueID.String(),
			Priority:                 entity.RuntimeConfig.Priority,
			Strategy:                 entity.RuntimeConfig.Strategy,
			Envs:                     entity.RuntimeConfig.Envs,
			EnableAutoFaultTolerance: entity.RuntimeConfig.EnableAutoFaultTolerance,
			FtMaxRetries:             entity.RuntimeConfig.FtMaxRetries,
		}

		// 处理ResourceGroups
		if entity.RuntimeConfig.ResourceGroups != nil {
			detail.RuntimeConfig.ResourceGroups = entity.RuntimeConfig.ResourceGroups
		}
	}
}

// handleTrainCodeField 处理训练代码字段
func handleTrainCodeField(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if entity.TrainCode.CodeAddress != "" || len(entity.TrainCode.ExtraParams) > 0 ||
		entity.TrainCode.LaunchCmd != "" {
		detail.TrainCode = &pbcommon.TrainCodeConfig{
			CodeAddress: entity.TrainCode.CodeAddress,
			LaunchCmd:   entity.TrainCode.LaunchCmd,
			CodeSource:  entity.TrainCode.CodeSource,
		}

		// 处理ExtraParams
		if len(entity.TrainCode.ExtraParams) > 0 {
			extraParamsStruct, err := structpb.NewStruct(entity.TrainCode.ExtraParams)
			if err == nil {
				detail.TrainCode.ExtraParams = extraParamsStruct
			}
		}
	}
}

// FillAllNames 给列表填充各种名称
func FillAllNames(ctx context.Context,
	db *gorm.DB,
	list []*pb.TrainListResponse,
	userIDList []int64,
	orgList []*project.OrgUnit,
) ([]*pb.TrainListResponse, error) {
	names, err := traininternal.GetNamesByUserIDs(ctx, db, userIDList)
	if err != nil {
		zap.S().Errorf("[TrainDetail] failed to get user name: %v", err)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "%s", "auth service occurs error:"+err.Error())
	}

	otherNamesMap, err := traininternal.GetNamesByTypeIDs(ctx, db, orgList)
	if err != nil {
		zap.S().Errorf("[TrainDetail] failed to get other names: %v", err)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "%s", "auth service occurs error:"+err.Error())
	}

	for i, item := range list {
		if item.UserId != 0 {
			list[i].UserName = names[item.UserId]
		}
		if item.ProjectId != "" {
			list[i].ProjectName = otherNamesMap[item.ProjectId].Name
		}
		if item.OrganizationId != "" {
			list[i].OrganizationName = otherNamesMap[item.OrganizationId].Name
		}
		if item.QueueId != "" {
			list[i].QueueName = otherNamesMap[item.QueueId].Name
		}
	}

	return list, nil
}
