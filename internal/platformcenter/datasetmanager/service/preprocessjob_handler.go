package service

import (
	"context"
	stderrors "errors"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"gorm.io/gorm"
)

// CreatePreprocessJob 创建预处理任务
func (s *DatasetManagerService) CreatePreprocessJob(
	ctx context.Context,
	request *pb.CreatePreprocessJobRequest,
) (*pb.CreatePreprocessJobResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("CreatePreprocessJob called with dataset_id: %s, version_id: %s",
		request.DatasetId, request.VersionId)

	// 1. 校验并解析请求对象
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, orgID, projID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 2. 获取原始版本信息
	originalVersionID, err := types.ParseUUID(request.VersionId)
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, "invalid version_id format")
	}

	originalDatasetID, err := types.ParseUUID(request.DatasetId)
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, "invalid dataset_id format")
	}

	// TODO: wy 权限检查，project状态检查, cpu/memory的quota检查是否满足条件

	// 3. 构建预处理任务创建请求
	preprocessReq := &business.PreprocessJobCreationRequest{
		UserID:            userID,
		OrgID:             orgID,
		ProjID:            projID,
		OriginalDatasetID: originalDatasetID,
		OriginalVersionID: originalVersionID,
		// Extracted fields from Request
		VersionName:    request.VersionName,
		ComputingQuota: request.ComputingQuota,
		QueueID:        request.QueueId,
		JobName:        request.JobName,
		Description:    request.Description,
		SizeBytes:      request.SizeBytes,
	}

	// 4. 调用业务层创建预处理任务
	result, err := s.preprocessJobManager.CreatePreprocessJobWithVersion(ctx, preprocessReq)
	if err != nil {
		logger.Errorf("Failed to create preprocess job: %v", err)
		return nil, s.handleJobBusinessError(ctx, err)
	}

	// 5. 返回响应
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

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("GetPreprocessJob request received: %+v", request)

	// TODO: wy 对project进行鉴权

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
		case stderrors.Is(err, api2.ErrPermissionDenied):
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

// ListPreprocessJobs 获取预处理任务列表
func (s *DatasetManagerService) ListPreprocessJobs(
	ctx context.Context,
	request *pb.ListPreprocessJobsRequest,
) (*pb.ListPreprocessJobsResponse, error) {
	// 1. 校验并解析请求对象
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("ListPreprocessJobs request received: %+v", request)

	// 2. 对project进行鉴权
	// TODO: wy 实现权限检查

	// 3. 构建查询参数
	params, err := s.buildListPreprocessJobsParams(request)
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
		params.ProjectID = projectID
	} else if !orgID.IsEmpty() {
		// 如果header没有项目但有组织，只过滤组织和creator
		params.OrganizationID = orgID
	}
	// 如果header没有组织和项目，只过滤creator（CreatorID已设置）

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
	// TODO: wy 实现权限检查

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
	var err error

	switch opType {
	case batchPreprocessJobOpCancel:
		result, err = s.preprocessJobManager.BatchCancelPreprocess(ctx, request.Header, ids)
	case batchPreprocessJobOpDelete:
		result, err = s.preprocessJobManager.BatchDeletePreprocess(ctx, request.Header, ids)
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
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("CountPreprocessJobs request received: %+v", request)

	// 2. 对project进行鉴权
	// TODO: 实现权限检查

	// 3. 构建查询参数
	params := &api.PreprocessCountParams{}

	// 设置当前操作的组织结构上下文: 组织/项目ID (平台则都为空)
	if err := setPreprocessCountScopeInfo(params, request.Header); err != nil {
		return nil, err
	}

	// 设置用户权限相关的过滤条件
	setUserPermissionFilters(params, request.Header)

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

// setPreprocessCountScopeInfo sets the scope type and related IDs based on the request header.
func setPreprocessCountScopeInfo(params *api.PreprocessCountParams, header *pbcommon.Header) error {
	orgID, projID, scopeType, err := setOrgAndProjectIDs(header)
	if err != nil {
		return err
	}

	params.ScopeType = scopeType
	params.OrganizationID = orgID
	params.ProjectID = projID

	return nil
}

// setUserPermissionFilters 设置用户权限相关的过滤条件
func setUserPermissionFilters(params *api.PreprocessCountParams, header *pbcommon.Header) {
	if !header.Context.InManagementMode {
		// 普通用户仅查询自己的任务
		if header.User != nil && header.User.Id > 0 {
			params.OwnerID = header.User.Id
		}
	}
}

// handleJobBusinessError converts business layer errors to appropriate RPC errors
func (s *DatasetManagerService) handleJobBusinessError(ctx context.Context, err error) error {
	return handlePreprocessJobError(ctx, err)
}
