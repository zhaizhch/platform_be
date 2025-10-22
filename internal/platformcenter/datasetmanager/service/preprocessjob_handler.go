package service

import (
	"context"
	stderrors "errors"

<<<<<<< HEAD
=======
	api2 "gitlab.bjuci.io/platform-be/internal/api"
>>>>>>> 3a51b2e9 (feat: add client for job)
	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/auth"
<<<<<<< HEAD
=======
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/qmclient"
>>>>>>> 3a51b2e9 (feat: add client for job)
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

<<<<<<< HEAD
// checkCreatePreprocessPermissions checks permissions for creating a preprocess job
func (s *DatasetManagerService) checkCreatePreprocessPermissions(
=======
// validateAndParseCreateRequest validates the request and parses header information
func (s *DatasetManagerService) validateAndParseCreateRequest(
>>>>>>> 3a51b2e9 (feat: add client for job)
	ctx context.Context,
	logger *zap.SugaredLogger,
	userID int64,
	projID types.UUID,
	queueID types.UUID,
	request *pb.CreatePreprocessJobRequest,
<<<<<<< HEAD
) error {
	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
=======
) (int64, types.UUID, types.UUID, types.UUID, types.UUID, types.UUID, error) {
	// 1. 校验并解析请求对象
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return 0, types.UUID{}, types.UUID{}, types.UUID{}, types.UUID{}, types.UUID{}, err
>>>>>>> 3a51b2e9 (feat: add client for job)
	}
	permissionCode := platformapi.PermissionViewProjectMeta

	// 对project/queue 进行鉴权 判断是否可以使用该队列
	queueName, err := auth.CheckQueueWithParentID(ctx, s.db,
		projID,
		queueID)
	if err != nil {
<<<<<<< HEAD
		logger.Errorf("check auth failed: %v", err)
		return errors.NewRPCErrorf(codes.PreprocessFailedWithQueue, "auth service occurs error")
=======
		return 0, types.UUID{}, types.UUID{}, types.UUID{}, types.UUID{}, types.UUID{}, errors.NewRPCError(codes.InvalidArguments, "invalid version_id format")
>>>>>>> 3a51b2e9 (feat: add client for job)
	}
	_ = queueName // Suppress unused variable warning

	// 对project/user 进行鉴权
	allowManage, err := auth.CheckPreprocessPermission(ctx, s.db, userID, projID, mgmtMode, permissionCode, true)
	if err != nil {
<<<<<<< HEAD
		logger.Errorf("check auth failed: %v", err)
		return errors.NewRPCErrorf(codes.PreprocessJobExternalServiceError, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("check auth failed: %v", err)
		return errors.NewRPCErrorf(codes.PermissionDenied, "permission denied or project is frozen")
	}

	return nil
}

=======
		return 0, types.UUID{}, types.UUID{}, types.UUID{}, types.UUID{}, types.UUID{}, errors.NewRPCError(codes.InvalidArguments, "invalid dataset_id format")
	}

	// 解析队列ID
	queueID, err := types.ParseUUID(request.QueueId)
	if err != nil {
		return 0, types.UUID{}, types.UUID{}, types.UUID{}, types.UUID{}, types.UUID{}, errors.NewRPCError(codes.InvalidArguments, "invalid queue_id format")
	}

	return userID, orgID, projID, originalDatasetID, originalVersionID, queueID, nil
}

// checkCreatePreprocessPermissions checks permissions for creating a preprocess job
func (s *DatasetManagerService) checkCreatePreprocessPermissions(
	ctx context.Context,
	logger *zap.SugaredLogger,
	userID int64,
	projID types.UUID,
	queueID types.UUID,
	request *pb.CreatePreprocessJobRequest,
) error {
	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}
	permissionCode := platformapi.PermissionViewProjectMeta

	// 对project/queue 进行鉴权 判断是否可以使用该队列
	queueName, err := auth.CheckQueueWithParentID(ctx, s.db,
		projID,
		queueID)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return errors.NewRPCErrorf(codes.PreprocessFailedWithQueue, "auth service occurs error")
	}
	_ = queueName // Suppress unused variable warning

	// 对project/user 进行鉴权
	allowManage, err := auth.CheckPreprocessPermission(ctx, s.db, userID, projID, mgmtMode, permissionCode, true)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return errors.NewRPCErrorf(codes.PreprocessJobExternalServiceError, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("check auth failed: %v", err)
		return errors.NewRPCErrorf(codes.PermissionDenied, "permission denied or project is frozen")
	}

	return nil
}

// checkJobQuota verifies that sufficient quota is available for the job
func (s *DatasetManagerService) checkJobQuota(
	ctx context.Context,
	logger *zap.SugaredLogger,
	request *pb.CreatePreprocessJobRequest,
) error {
	// Convert ComputingQuota to ComputingQuotaItem array
	quotaItems := []*pbcommon.ComputingQuotaItem{request.ComputingQuota}

	// Call PreCheckJobQuota to verify quota availability
	quotaResp, err := offlinejob.PreCheckQuota(
		ctx,
		request.Header,
		request.QueueId,
		request.ComputingQuota.Priority,
		quotaItems,
		s.quotaClient,
	)
	if err != nil {
		logger.Errorf("Failed to check job quota: %v", err)
		return errors.NewRPCErrorf(codes.PreprocessJobExternalServiceError, "failed to check job quota: %v", err)
	}

	if !quotaResp.Pass {
		logger.Errorf("Job quota check failed: %s", quotaResp.Message)
		return errors.NewRPCErrorf(codes.QuotaNotEnough, "job quota not enough: %s", quotaResp.Message)
	}

	return nil
}

// checkJobQuota verifies that sufficient quota is available for the job
func (s *DatasetManagerService) checkJobQuota(
	ctx context.Context,
	logger *zap.SugaredLogger,
	request *pb.CreatePreprocessJobRequest,
) error {
	// Convert ComputingQuota to ComputingQuotaItem array
	quotaItems := []*pbcommon.ComputingQuotaItem{request.ComputingQuota}

	// Call PreCheckJobQuota to verify quota availability
	quotaResp, err := qmclient.PreCheckJobQuota(ctx, request.Header, request.QueueId, quotaItems)
	if err != nil {
		logger.Errorf("Failed to check job quota: %v", err)
		return errors.NewRPCErrorf(codes.PreprocessJobExternalServiceError, "failed to check job quota: %v", err)
	}

	if !quotaResp.Pass {
		logger.Errorf("Job quota check failed: %s", quotaResp.Message)
		return errors.NewRPCErrorf(codes.QuotaNotEnough, "job quota not enough: %s", quotaResp.Message)
	}

	return nil
}

>>>>>>> 3a51b2e9 (feat: add client for job)
// buildPreprocessJobRequest constructs the business layer request
func (s *DatasetManagerService) buildPreprocessJobRequest(
	userID int64,
	orgID types.UUID,
	projID types.UUID,
	originalDatasetID types.UUID,
	originalVersionID types.UUID,
	request *pb.CreatePreprocessJobRequest,
) *business.PreprocessJobCreationRequest {
	return &business.PreprocessJobCreationRequest{
		UserID:            userID,
		OrgID:             orgID,
		ProjID:            projID,
		OriginalDatasetID: originalDatasetID,
		OriginalVersionID: originalVersionID,
		// Extracted fields from Request
		VersionName:    request.VersionName,
		ComputingQuota: request.ComputingQuota,
		QueueID:        types.MustParseUUID(request.QueueId),
		JobName:        request.JobName,
		Description:    request.Description,
		SizeBytes:      request.SizeBytes,
	}
}

// CreatePreprocessJob 创建预处理任务
func (s *DatasetManagerService) CreatePreprocessJob(
	ctx context.Context,
	request *pb.CreatePreprocessJobRequest,
) (*pb.CreatePreprocessJobResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("CreatePreprocessJob called with dataset_id: %s, version_id: %s",
		request.DatasetId, request.VersionId)

<<<<<<< HEAD
	// 1. 校验并解析请求对象
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, "invalid request header")
	}

	userID, orgID, projID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 2. 获取原始版本信息
	originalVersionID := types.MustParseUUID(request.VersionId)

	originalDatasetID := types.MustParseUUID(request.DatasetId)

	// 解析队列ID
	queueID := types.MustParseUUID(request.QueueId)

=======
	// Validate request and parse information
	userID, orgID, projID, originalDatasetID, originalVersionID, queueID, err := s.validateAndParseCreateRequest(ctx, request)
	if err != nil {
		return nil, err
	}

>>>>>>> 3a51b2e9 (feat: add client for job)
	// Check permissions
	if err := s.checkCreatePreprocessPermissions(ctx, logger, userID, projID, queueID, request); err != nil {
		return nil, err
	}

<<<<<<< HEAD
	// Check quota
=======
	// Check quota
	if err := s.checkJobQuota(ctx, logger, request); err != nil {
		return nil, err
	}
>>>>>>> 3a51b2e9 (feat: add client for job)
	if err := s.checkJobQuota(ctx, logger, request); err != nil {
		return nil, err
	}

	// Build preprocess job request
	preprocessReq := s.buildPreprocessJobRequest(userID, orgID, projID, originalDatasetID, originalVersionID, request)

	// Call business layer to create preprocess job
	result, err := s.preprocessJobManager.CreatePreprocessJobWithVersion(ctx, request.Header, preprocessReq)
	if err != nil {
		logger.Errorf("Failed to create preprocess job: %v", err)
		return nil, s.handleJobBusinessError(ctx, err)
	}

	// Return response
	response := &pb.CreatePreprocessJobResponse{
		Id:        result.ID.String(),
		VersionId: result.VersionID.String(),
	}

	logger.Infof("Successfully created preprocess job %s for new version %s",
		result.ID, result.VersionID)
	return response, nil
}

// GetPreprocessJob 获取预处理任务详情
func (s *DatasetManagerService) GetPreprocessJob(
	ctx context.Context,
	request *pb.GetPreprocessJobRequest,
) (*pb.PreprocessJob, error) {
	// 1. 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("GetPreprocessJob request received: %+v", request)

	mgmtMode := false
	permissionCode := platformapi.PermissionViewProjectMeta
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}

	if mgmtMode {
		permissionCode = platformapi.PermissionViewUserTask
	}
	allowManage, err := auth.CheckPreprocessPermission(ctx, s.db, userID, projectID, mgmtMode, permissionCode, false)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PreprocessJobExternalServiceError, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	id := types.MustParseUUID(request.GetPreprocessId())
	logger.Infof("starting to get preprocess job: %v", id)

	// 3. 获取指定对象，并检查属主
	preprocessJobWithNames, err := s.preprocessJobManager.GetPreprocessJob(ctx, request.Header, id)
	if err != nil {
		logger.Error(err)
		errorCode := codes.GetPreprocessJobFailed
		switch {
		case stderrors.Is(err, gorm.ErrRecordNotFound):
			errorCode = codes.PreprocessJobNotFound
		case stderrors.Is(err, platformapi.ErrPermissionDenied):
			errorCode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(errorCode, "failed to get preprocess job: %v", err)
	}

	// 4. 转换为proto并返回
	result, err := convertPreprocessJobToProto(preprocessJobWithNames)
	if err != nil {
		logger.Error(err)
		return nil, err
	}
	return result, nil
}

// checkUserProjectPermissions checks user permissions for preprocess job operations
// Returns the list of project IDs the user has access to and any error encountered
func (s *DatasetManagerService) checkUserProjectPermissions(
	ctx context.Context,
	header *pbcommon.Header,
	userID int64,
	projectID types.UUID,
	logger *zap.SugaredLogger,
) ([]types.UUID, error) {
	// 1. Determine management mode and permission code
	mgmtMode := false
	permissionCode := platformapi.PermissionViewProjectMeta
	if header.Context != nil {
		mgmtMode = header.Context.InManagementMode
	}

	if mgmtMode {
		permissionCode = platformapi.PermissionViewUserTask
	}

	// 2. Get user's accessible projects
<<<<<<< HEAD
	projectIDs, err := auth.GetUserVisibleProjects(ctx, s.db, userID, permissionCode, mgmtMode)
	if err != nil {
		logger.Errorf("Failed to get user projects: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "failed to retrieve user projects")
=======
	projectIDs, err := auth.GetUserProjectsByPermission(ctx, s.db, userID, permissionCode, mgmtMode)
	if err != nil {
		logger.Errorf("Failed to get user projects: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "failed to retrieve user projects")
>>>>>>> 3a51b2e9 (feat: add client for job)
	}
	logger.Infof("User has access to %d projects", len(projectIDs))

	// 3. If not in management mode and a specific projectID is provided,
	// check if user has access to this project
	if !mgmtMode && !projectID.IsEmpty() {
		hasAccess := false
		for _, id := range projectIDs {
			if id == projectID {
				hasAccess = true
				break
			}
		}
		if !hasAccess {
			logger.Errorf("User does not have access to project %s", projectID.String())
<<<<<<< HEAD
			return nil, errors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to view project")
=======
			return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to view project")
>>>>>>> 3a51b2e9 (feat: add client for job)
		}
	}

	return projectIDs, nil
}

// ListPreprocessJobs 获取预处理任务列表
func (s *DatasetManagerService) ListPreprocessJobs(
	ctx context.Context,
	request *pb.ListPreprocessJobsRequest,
) (*pb.ListPreprocessJobsResponse, error) {
	// 1. 校验并解析请求对象
	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("ListPreprocessJobs request received: %+v", request)

	// 2. 对project进行鉴权
	projectIDs, err := s.checkUserProjectPermissions(ctx, request.Header, userID, projectID, logger)
	if err != nil {
		return nil, err
	}

	// 3. 构建查询参数
	params, err := s.buildListPreprocessJobsParams(request, projectIDs)
	if err != nil {
		logger.Errorf("Failed to build list preprocess jobs params: %v", err)
		return nil, err
	}

	logger.Debugf("ListPreprocessJobs params: %+v", params)

	// 4. 调用业务层获取列表
	preprocessJobs, total, err := s.preprocessJobManager.ListPreprocessJobs(ctx, params)
	if err != nil {
		logger.Errorf("Failed to list preprocess jobs: %v", err)
		return nil, s.handleJobBusinessError(ctx, err)
	}

	// 5. 转换为proto并返回
	return s.buildListPreprocessJobsResponse(params, preprocessJobs, total)
}

// buildListPreprocessJobsParams 构建预处理任务列表查询参数
func (s *DatasetManagerService) buildListPreprocessJobsParams(
	request *pb.ListPreprocessJobsRequest,
	projectIDs []types.UUID,
) (*api.PreprocessJobQueryParams, error) {
	// Convert string statuses to types.State values
	// TODO: wy 修改成constant中定义的状态
	statusValues := make([]types.State, 0, len(request.Status))
	for _, statusStr := range request.Status {
		// Convert string to State enum
		switch statusStr {
		case "Init":
			statusValues = append(statusValues, types.Init)
		case "Pending":
			statusValues = append(statusValues, types.Pending)
		case "Starting":
			statusValues = append(statusValues, types.Starting)
		case "Scheduling":
			statusValues = append(statusValues, types.Scheduling)
		case "Running":
			statusValues = append(statusValues, types.Running)
		case "Canceling":
			statusValues = append(statusValues, types.Canceling)
		case "Cancelled":
			statusValues = append(statusValues, types.Cancelled)
		case "Succeed":
			statusValues = append(statusValues, types.Succeed)
		case "Failed":
			statusValues = append(statusValues, types.Failed)
		default:
			// Skip unknown statuses
		}
	}

	params := &api.PreprocessJobQueryParams{
		Paging:   types.NewPagingFromRequest(request.Paging),
		Name:     request.Name,
		Statuses: statusValues,
	}

	// 根据header中的组织和项目ID进行过滤
	// 如果header没有组织、项目id，说明是平台范围，
	// 如果header有组织、没有项目，说明是组织范围，
	// 如果header有项目，说明是项目范围
	orgID, projectID, err := types.ExtractOrgAndProjectIDs(request.Header)
	if err != nil {
		return nil, err
	}

	mgmMode := request.Header.GetContext().InManagementMode
	if !mgmMode {
		params.CreatorID = request.Header.User.Id
	}

	if !projectID.IsEmpty() {
		// 如果header有项目，只过滤项目和creator
		params.ProjectIDs = append(params.ProjectIDs, projectID)
	} else if !orgID.IsEmpty() {
		// 如果header没有项目但有组织，只过滤组织和creator
		params.OrganizationID = orgID
	} else {
		// header 没有提供组织和项目，默认展示用户可以访问的所有项目(CreatorID已设置)
		params.ProjectIDs = projectIDs
	}

	return params, nil
}

// buildListPreprocessJobsResponse 构建预处理任务列表响应
func (s *DatasetManagerService) buildListPreprocessJobsResponse(
	params *api.PreprocessJobQueryParams,
	preprocessJobs []*business.PreprocessJobListItem,
	total int64,
) (*pb.ListPreprocessJobsResponse, error) {
	response := &pb.ListPreprocessJobsResponse{
		Paging: &pbcommon.PagingInfo{
			Page:     params.Page,
			PageSize: params.PageSize,
			Total:    total,
		},
		Jobs: make([]*pb.PreprocessJobListItem, len(preprocessJobs)),
	}

	// Convert each preprocess job item
	for i, item := range preprocessJobs {
		response.Jobs[i] = s.convertPreprocessJobListItemToProto(item)
	}

	return response, nil
}

// batchPreprocessJobOpType defines the type of batch operation
type batchPreprocessJobOpType int

const (
	batchPreprocessJobOpCancel batchPreprocessJobOpType = iota
	batchPreprocessJobOpDelete
)

// batchPreprocessJobOperation performs a batch operation on preprocess jobs
func (s *DatasetManagerService) batchPreprocessJobOperation(
	ctx context.Context,
	request *pb.BatchPreprocessJobsRequest,
	opType batchPreprocessJobOpType,
) (*pb.BatchPreprocessOpResponse, error) {
	// 1. 校验并解析请求对象
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("BatchPreprocessJobOperation request received, operation type %v: %+v", opType, request)

	// 2. 对project进行鉴权
	mgmtMode := false
	permissionCode := platformapi.PermissionViewProjectMeta
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}

	if mgmtMode {
		permissionCode = platformapi.PermissionViewUserTask
	}

	var projectIDs []types.UUID
	var err error
<<<<<<< HEAD
	projectIDs, err = auth.GetUserVisibleProjects(ctx, s.db, userID, permissionCode, mgmtMode)
	if err != nil {
		logger.Errorf("Failed to get user projects: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "failed to retrieve user projects")
=======
	projectIDs, err = auth.GetUserProjectsByPermission(ctx, s.db, userID, permissionCode, mgmtMode)
	if err != nil {
		logger.Errorf("Failed to get user projects: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "failed to retrieve user projects")
>>>>>>> 3a51b2e9 (feat: add client for job)
	}
	logger.Infof("User has access to %d projects", len(projectIDs))

	// 3. 解析任务ID列表
	if len(request.PreprocessId) == 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "no preprocess job IDs provided")
	}

	ids := make([]types.UUID, 0, len(request.PreprocessId))
	for _, idStr := range request.PreprocessId {
		id := types.MustParseUUID(idStr)
		ids = append(ids, id)
	}

	logger.Infof("starting to batch operation on preprocess jobs: %v", ids)

	// 4. 调用 manager 批量操作任务
	var result *api.BatchOperationResult

	switch opType {
	case batchPreprocessJobOpCancel:
		result, err = s.preprocessJobManager.BatchCancelPreprocess(ctx, request.Header, ids, projectIDs)
	case batchPreprocessJobOpDelete:
		result, err = s.preprocessJobManager.BatchDeletePreprocess(ctx, request.Header, ids, projectIDs)
	default:
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "unknown operation type")
	}

	if err != nil {
		logger.Errorf("batch operation on preprocess jobs failed: %v", err)
		return nil, s.handleJobBusinessError(ctx, err)
	}

	logger.Infof(
		"batch operation on preprocess jobs completed. Success: %v, Failures: %v",
		result.AllSuccess,
		len(result.Failures),
	)

	// 5. 转换为proto并返回
	response := &pb.BatchPreprocessOpResponse{
		AllSuccess: result.AllSuccess,
		Failures:   make([]*pb.FailureItem, 0),
	}

	// Convert map to slice of FailureItem
	for id, errorMsg := range result.Failures {
		response.Failures = append(response.Failures, &pb.FailureItem{
			Id:      id,
			Message: errorMsg,
		})
	}

	return response, nil
}

// BatchCancelPreprocess 批量取消预处理任务
func (s *DatasetManagerService) BatchCancelPreprocess(
	ctx context.Context,
	request *pb.BatchPreprocessJobsRequest,
) (*pb.BatchPreprocessOpResponse, error) {
	return s.batchPreprocessJobOperation(ctx, request, batchPreprocessJobOpCancel)
}

// BatchDeletePreprocess 批量删除预处理任务
func (s *DatasetManagerService) BatchDeletePreprocess(
	ctx context.Context,
	request *pb.BatchPreprocessJobsRequest,
) (*pb.BatchPreprocessOpResponse, error) {
	return s.batchPreprocessJobOperation(ctx, request, batchPreprocessJobOpDelete)
}

// CountPreprocessJobs 按数量统计scope内的预处理任务
func (s *DatasetManagerService) CountPreprocessJobs(
	ctx context.Context,
	request *pb.CountByScopeRequest,
) (*pb.ScopedCountPreprocessResponse, error) {
	// 1. 校验并解析请求对象
	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("CountPreprocessJobs request received: %+v", request)

	// 2. 对project进行鉴权
	projectIDs, err := s.checkUserProjectPermissions(ctx, request.Header, userID, projectID, logger)
	if err != nil {
		return nil, err
	}

	// 3. 构建查询参数
	params := &api.PreprocessCountParams{}
	// 根据header中的组织和项目ID进行过滤
	// 如果header没有组织、项目id，说明是平台范围，
	// 如果header有组织、没有项目，说明是组织范围，
	// 如果header有项目，说明是项目范围
	orgID, projectID, err := types.ExtractOrgAndProjectIDs(request.Header)
	if err != nil {
		return nil, err
	}

	mgmMode := request.Header.GetContext().InManagementMode
	if !mgmMode {
		params.OwnerID = request.Header.User.Id
	}

	if !projectID.IsEmpty() {
		// 如果header有项目，只过滤项目和creator
		params.ProjectIDs = append(params.ProjectIDs, projectID)
		params.ScopeType = types.OwnerTypeProject
	} else if !orgID.IsEmpty() {
		// 如果header没有项目但有组织，只过滤组织和creator
		params.OrganizationID = orgID
		params.ScopeType = types.OwnerTypeOrganization
	} else {
		// header 没有提供组织和项目，默认展示用户可以访问的所有项目(CreatorID已设置)
		params.ProjectIDs = projectIDs
		params.ScopeType = types.OwnerTypePlatform
	}

	// 4. 调用业务层获取统计结果
	counts, err := s.preprocessJobManager.CountPreprocessJobs(ctx, params)
	if err != nil {
		logger.Errorf("Failed to count preprocess jobs: %v", err)
		return nil, s.handleJobBusinessError(ctx, err)
	}

	// 5. 转换为proto并返回
	response := &pb.ScopedCountPreprocessResponse{
		Stats: make(map[string]int64),
	}

	// 设置total统计值
	if total, exists := counts["total"]; exists {
		response.Stats["total"] = total
	} else {
		// 如果没有返回total，则设置为0
		response.Stats["total"] = 0
	}

	return response, nil
}

// handleJobBusinessError converts business layer errors to appropriate RPC errors
func (s *DatasetManagerService) handleJobBusinessError(ctx context.Context, err error) error {
	return handlePreprocessJobError(ctx, err)
}
