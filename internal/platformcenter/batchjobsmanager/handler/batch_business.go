// Package handler contains the handlers for the batch job service.
package handler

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
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	traininternal "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	project "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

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
	jobType string,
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
) (*api.HeaderAndPermissionCheckResult, error) {
	// 1. 校验并解析请求对象，获得项目ID
	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Debugf("request to process: %v", traceID)

	// 查看详情 单独删除/取消 创建 都走该逻辑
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
	jobType string,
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

// convertToPBBatchJobDetail 转换BatchJobsEntity为BatchJobDetailResponse
func (h *BatchHandler) convertToPBBatchJobDetail(ctx context.Context,
	job *entity.BatchJobsEntity,
	db *gorm.DB,
) (*pb.BatchJobDetailResponse, error) {
	startTime := ""
	if job.StartTime != nil {
		startTime = job.StartTime.String()
	}

	endTime := ""
	if job.EndTime != nil {
		endTime = job.EndTime.String()
	}

	// 初始化变量
	var names map[int64]string
	var otherNamesMap map[string]*project.OrgUnitInTree
	var err error

	names, err = traininternal.GetNamesByUserIDs(ctx, db, []int64{job.UserID})
	if err != nil {
		zap.S().Errorf("[TrainDetail] failed to get user name: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.BatchJobExternalServiceError,
			"%s",
			"auth service occurs error:"+err.Error(),
		)
	}

	// 合并三个append操作为一个
	queryArray := []*project.OrgUnit{
		{
			ID:   job.ProjectID,
			Type: types.ProjectLevel,
		},
		{
			ID:   job.OrganizationID,
			Type: types.OrganizationLevel,
		},
		{
			ID:   job.RuntimeConfig.QueueID,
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

	datasetsConfig := make([]*pbcommon.ResourceIdentifier, 0)
	handleDatasetsConfigField(job, &datasetsConfig)

	modelConfigs := make([]*pbcommon.ResourceIdentifier, 0)
	handleModelConfigField(job, &modelConfigs)

	imageConfig := &pbcommon.ResourceIdentifier{}
	handleImageConfigField(job, imageConfig)

	runtimeConfig := &pb.RuntimeConfig{}
	handleRuntimeConfigField(job, runtimeConfig)

	resourceConfig := make(map[string]*pbcommon.ComputingQuotaItem)
	handleResourceConfigField(job, resourceConfig)

	codeConfig := &pbcommon.TrainCodeConfig{}
	handleTrainCodeConfigField(job, codeConfig)

	return &pb.BatchJobDetailResponse{
		CreatedAt:        job.CreatedAt.String(),
		UpdatedAt:        job.UpdatedAt.String(),
		StartTime:        startTime,
		EndTime:          endTime,
		UserId:           job.UserID,
		UserName:         names[job.UserID],
		JobId:            job.JobID.String(),
		ProjectId:        job.ProjectID.String(),
		ProjectName:      otherNamesMap[job.ProjectID.String()].Name,
		OrganizationId:   job.OrganizationID.String(),
		OrganizationName: otherNamesMap[job.OrganizationID.String()].Name,
		JobName:          job.JobName,
		Description:      job.Description,
		JobType:          job.JobType,
		DatasetsConfig:   datasetsConfig,
		ModelConfig:      modelConfigs,
		ImageConfig:      imageConfig,
		RuntimeConfig:    runtimeConfig,
		ResourceConfig:   resourceConfig,
		Status:           types.StatusToString(types.State(job.Status)),
		Msg:              job.Msg,
		QueueId:          job.RuntimeConfig.QueueID.String(),
		QueueName:        otherNamesMap[job.RuntimeConfig.QueueID.String()].Name,
		Priority:         job.RuntimeConfig.Priority,
		TrainCodeConfig:  codeConfig,
		SystemPrompt:     job.RuntimeConfig.SystemPrompt,
		UserPrompt:       job.RuntimeConfig.UserPrompt,
		InputDataType:    job.RuntimeConfig.InputDataType,
	}, nil
}

// handleDatasetsConfigField 处理数据集配置字段
func handleDatasetsConfigField(entity *entity.BatchJobsEntity, detail *[]*pbcommon.ResourceIdentifier) {
	if len(entity.DatasetsConfig) > 0 {
		*detail = make([]*pbcommon.ResourceIdentifier, 0, len(entity.DatasetsConfig))
		for _, ds := range entity.DatasetsConfig {
			*detail = append(*detail, &pbcommon.ResourceIdentifier{
				Id:   ds.ID,
				Name: ds.Name,
				Rev:  ds.Rev,
			})
		}
	}
}

// handleModelConfigField 处理模型配置字段
func handleModelConfigField(entity *entity.BatchJobsEntity, detail *[]*pbcommon.ResourceIdentifier) {
	if len(entity.ModelConfig) > 0 {
		*detail = make([]*pbcommon.ResourceIdentifier, 0, len(entity.ModelConfig))
		for _, model := range entity.ModelConfig {
			*detail = append(*detail, &pbcommon.ResourceIdentifier{
				Id:   model.ID,
				Name: model.Name,
				Rev:  model.Rev,
			})
		}
	}
}

// handleImageConfigField 处理镜像配置字段
func handleImageConfigField(entity *entity.BatchJobsEntity, detail *pbcommon.ResourceIdentifier) {
	if entity.ImageConfig.ID != "" || entity.ImageConfig.Name != "" || entity.ImageConfig.Rev != "" {
		detail.Id = entity.ImageConfig.ID
		detail.Name = entity.ImageConfig.Name
		detail.Rev = entity.ImageConfig.Rev
	}
}

// handleRuntimeConfigField 处理运行时配置字段
func handleRuntimeConfigField(entity *entity.BatchJobsEntity, detail *pb.RuntimeConfig) {
	detail.QueueId = entity.RuntimeConfig.QueueID.String()
	detail.Priority = entity.RuntimeConfig.Priority
	detail.Envs = entity.RuntimeConfig.Envs
	detail.IsExpertMode = entity.RuntimeConfig.ExpertMode
	detail.EnableAutoFaultTolerance = entity.RuntimeConfig.EnableAutoFaultTolerance
	// 处理extraParams
	handleHyperExtraParams(entity, detail)
}

// handleHyperExtraParams 处理超参数额外参数
func handleHyperExtraParams(entity *entity.BatchJobsEntity, detail *pb.RuntimeConfig) {
	if len(entity.RuntimeConfig.ExtraParams) > 0 {
		extraParamsStruct, err := structpb.NewStruct(entity.RuntimeConfig.ExtraParams)
		if err == nil {
			detail.ExtraParams = extraParamsStruct
		}
	}
}

// handleResourceConfigField 处理资源配置字段
func handleResourceConfigField(entity *entity.BatchJobsEntity, detail map[string]*pbcommon.ComputingQuotaItem) {
	if len(entity.ResourceConfig) > 0 {
		for k, v := range entity.ResourceConfig {
			detail[k] = v
		}
	}
}

// handleTrainCodeConfigField 处理代码字段
func handleTrainCodeConfigField(entity *entity.BatchJobsEntity, detail *pbcommon.TrainCodeConfig) {
	if entity.JobCode.CodeSource != "" || entity.JobCode.CodeAddress != "" || entity.JobCode.LaunchCmd != "" {
		detail.CodeSource = entity.JobCode.CodeSource
		detail.CodeAddress = entity.JobCode.CodeAddress
		detail.LaunchCmd = entity.JobCode.LaunchCmd
		detail.Branch = entity.JobCode.Branch
	}
}

// convertToPBBatchJobList 转换BatchJobsEntity为BatchJobListResponse
func (h *BatchHandler) convertToPBBatchJobList(
	job *entity.BatchJobsEntity,
) (*pb.BatchJobListResponse, int64, []*project.OrgUnit) {
	startTime := ""
	if job.StartTime != nil {
		startTime = job.StartTime.String()
	}

	endTime := ""
	if job.EndTime != nil {
		endTime = job.EndTime.String()
	}

	// 合并三个append操作为一个
	queryArray := []*project.OrgUnit{
		{
			ID:   job.ProjectID,
			Type: types.ProjectLevel,
		},
		{
			ID:   job.OrganizationID,
			Type: types.OrganizationLevel,
		},
		{
			ID:   job.RuntimeConfig.QueueID,
			Type: types.QueueLevel,
		},
	}

	return &pb.BatchJobListResponse{
		CreatedAt:                job.CreatedAt.String(),
		UpdatedAt:                job.UpdatedAt.String(),
		StartTime:                startTime,
		EndTime:                  endTime,
		UserId:                   job.UserID,
		JobId:                    job.JobID.String(),
		ProjectId:                job.ProjectID.String(),
		OrganizationId:           job.OrganizationID.String(),
		JobName:                  job.JobName,
		JobType:                  job.JobType,
		Status:                   types.StatusToString(types.State(job.Status)),
		QueueId:                  job.RuntimeConfig.QueueID.String(),
		Priority:                 job.RuntimeConfig.Priority,
		Location:                 job.RunResult.Location,
		EnableAutoFaultTolerance: job.RuntimeConfig.EnableAutoFaultTolerance,
		DatasetsConfig: func() []*pbcommon.ResourceIdentifier {
			if len(job.DatasetsConfig) > 0 {
				datasets := make([]*pbcommon.ResourceIdentifier, 0, len(job.DatasetsConfig))
				for _, ds := range job.DatasetsConfig {
					datasets = append(datasets, &pbcommon.ResourceIdentifier{
						Id:   ds.ID,
						Name: ds.Name,
						Rev:  ds.Rev,
					})
				}
				return datasets
			}
			return nil
		}(),
	}, job.UserID, queryArray
}

// FillAllNames 给列表填充各种名称
func FillAllNames(ctx context.Context,
	db *gorm.DB,
	list []*pb.BatchJobListResponse,
	userIDList []int64,
	orgList []*project.OrgUnit,
) ([]*pb.BatchJobListResponse, error) {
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

// buildListBatchJobsParams 构建查询参数
func (h *BatchHandler) buildListBatchJobsParams(
	req *pb.ListBatchJobsRequest,
	userID int64,
	projectList []types.UUID,
) api.BaseQueryParams {
	params := api.BaseQueryParams{
		Paging: types.Paging{
			Page:     req.Paging.GetPage(),
			PageSize: req.Paging.GetPageSize(),
			Sort:     req.Paging.GetSort(),
			Order:    req.Paging.GetOrder(),
		},
		UserID:      userID,
		Name:        req.GetJobName(),
		JobType:     req.GetJobType(),
		IsAdmin:     req.GetHeader().GetContext().GetInManagementMode(),
		ProjectList: projectList,
		Priority:    req.GetPriority(),
	}

	// 处理组织ID
	if req.Header.Context.OrganizationId != "" {
		params.OrganizationID = types.MustParseUUID(req.Header.Context.OrganizationId)
	}

	// 处理队列ID
	if req.GetQueueId() != "" {
		params.QueueID = types.MustParseUUID(req.GetQueueId())
	}
	// 处理状态列表
	if len(req.GetStatus()) > 0 {
		states := make([]int, 0, len(req.GetStatus()))
		for _, status := range req.GetStatus() {
			if state, err := strconv.Atoi(status); err == nil {
				states = append(states, state)
			}
		}
		params.States = states
	}

	return params
}

// validateBatchJobsForDeletion 检查用户ID是否匹配及权限，并收集验证失败的任务ID
func (h *BatchHandler) validateBatchJobsForDeletion(tasks []*entity.BatchJobsEntity,
	projectList types.UUIDList,
) ([]string, []*entity.BatchJobsEntity) {
	failedJobIDs := make([]string, 0)
	validTasks := make([]*entity.BatchJobsEntity, 0, len(tasks))

	for _, task := range tasks {
		if !slices.Contains(projectList, task.ProjectID) {
			failedJobIDs = append(failedJobIDs, task.JobID.String())
			continue
		}

		// 检查任务状态，仅允许删除处于终态的任务
		// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
		if !check.IsFinalState(task.Status) {
			zap.S().Errorf("task is not in final state, cannot delete. current status: %v", task.Status)
			failedJobIDs = append(failedJobIDs, task.JobID.String())
			continue
		}

		// 如果没有失败，则添加到有效任务列表中
		validTasks = append(validTasks, task)
	}

	return failedJobIDs, validTasks
}

// validateBatchJobsForCancellation 检查任务状态及权限
func (h *BatchHandler) validateBatchJobsForCancellation(
	tasks []*entity.BatchJobsEntity,
	projectList types.UUIDList,
) ([]string, []*entity.BatchJobsEntity) {
	failedJobIDs := make([]string, 0)
	validTasks := make([]*entity.BatchJobsEntity, 0, len(tasks))

	for _, task := range tasks {
		// 检查是否为管理员模式并验证权限
		if !slices.Contains(projectList, task.ProjectID) {
			zap.S().Debugf(
				"user does not have permission to get batch job: %v, %s",
				projectList,
				task.ProjectID.String(),
			)
			failedJobIDs = append(failedJobIDs, task.JobID.String())
			continue
		}

		// 检查用户ID是否匹配以及权限 如果用户ID匹配，则一定有权限修改 如果用户ID不匹配，需要检查是否具有特殊权限
		// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
		if check.IsFinalState(task.Status) || task.Status == int32(types.Canceling) {
			zap.S().Debugf("task is in final state, cannot cancel. current status: %v", task.Status)
			failedJobIDs = append(failedJobIDs, task.JobID.String())
			continue
		}

		// 如果没有失败，则添加到有效任务列表中
		validTasks = append(validTasks, task)
	}

	return failedJobIDs, validTasks
}

// buildEntityFromRequest 构建BatchJobsEntity
func buildEntityFromRequest(req *pb.CreateBatchJobRequest, jobID types.UUID) *entity.BatchJobsEntity {
	result := entity.BatchJobsEntity{
		JobID:          jobID,
		UserID:         req.GetHeader().GetUser().GetId(),
		ProjectID:      types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetProjectId()),
		OrganizationID: types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetOrganizationId()),
		JobName:        req.GetJobName(),
		Description:    req.GetDescription(),
		JobType:        req.JobType,
		Status:         int32(types.Pending),
		Version:        1,
	}

	// 处理ModelConfig字段
	modelConfigs := make(api.ResourceIdentifiers, len(req.GetModelConfig()))
	for i, modelConfig := range req.GetModelConfig() {
		modelConfigs[i] = api.ResourceIdentifier{
			ID:   modelConfig.GetId(),
			Name: modelConfig.GetName(),
			Rev:  modelConfig.GetRev(),
		}
	}
	result.ModelConfig = modelConfigs

	// 处理DatasetsConfig字段
	if len(req.GetDatasetsConfig()) > 0 {
		datasetConfigs := make(api.ResourceIdentifiers, len(req.GetDatasetsConfig()))
		for i, datasetConfig := range req.GetDatasetsConfig() {
			datasetConfigs[i] = api.ResourceIdentifier{
				ID:   datasetConfig.GetId(),
				Name: datasetConfig.GetName(),
				Rev:  datasetConfig.GetRev(),
			}
		}
		result.DatasetsConfig = datasetConfigs
	}

	// 处理ImageConfig字段
	if req.GetImageConfig() != nil {
		result.ImageConfig = api.ResourceIdentifier{
			ID:   req.GetImageConfig().GetId(),
			Name: req.GetImageConfig().GetName(),
			Rev:  req.GetImageConfig().GetRev(),
		}
	}

	// 处理RuntimeConfig字段
	if req.GetRuntimeConfig() != nil {
		result.RuntimeConfig = entity.BatchRuntimeConfig{
			Envs:                     req.GetRuntimeConfig().GetEnvs(),
			QueueID:                  types.MustParseUUIDContainEmptyStr(req.GetRuntimeConfig().GetQueueId()),
			Priority:                 req.GetRuntimeConfig().GetPriority(),
			ExpertMode:               req.GetIsExpertMode(),
			InputDataType:            req.GetInputDataType(),
			SystemPrompt:             req.GetSystemPrompt(),
			UserPrompt:               req.GetUserPrompt(),
			ExtraParams:              req.GetRuntimeConfig().GetExtraParams().AsMap(),
			EnableAutoFaultTolerance: req.GetRuntimeConfig().GetEnableAutoFaultTolerance(),
		}
	}

	// 处理TrainCode字段
	if req.GetTrainCodeConfig() != nil {
		result.JobCode = api.TrainCodeConfig{
			CodeAddress: req.GetTrainCodeConfig().GetCodeAddress(),
			CodeSource:  req.GetTrainCodeConfig().GetCodeSource(),
			LaunchCmd:   req.GetTrainCodeConfig().GetLaunchCmd(),
			Branch:      req.GetTrainCodeConfig().GetBranch(),
			ExtraParams: req.GetTrainCodeConfig().GetExtraParams().AsMap(),
		}
	}

	// 处理ResourceConfig字段
	if req.GetResourceConfig() != nil {
		result.ResourceConfig = req.GetResourceConfig()
	}

	return &result
}
