// Package service provides the dataset manager service implementation.
// It handles dataset operations such as creation, retrieval, updating and deletion.
package service

import (
	"context"
	"errors"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	datasetapi "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/auth"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// CreateDataset creates a new dataset with the provided information
func (s *DatasetManagerService) CreateDataset(
	ctx context.Context,
	request *pb.CreateDatasetRequest,
) (*pb.CreateDatasetResponse, error) {
	// Validate and extract header information
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}
	if err := auth.CheckProjectViewPermission(ctx, s.db, userID, projectID, mgmtMode, true); err != nil {
		return nil, err
	}

	// Convert creation method from request
	importMethod := convertImportMethod(request.Version.GetImportMethod())

	logger.Infof("CreateDataset request received for user %d: dataset=%s, method=%s",
		userID, request.Dataset.GetName(), importMethod)

	// Validate import method
	switch importMethod {
	case types.DatasetImportMethodSaveAs, types.DatasetImportMethodUpload, types.DatasetImportMethodManualUpload:
		// Valid methods
	default:
		logger.Errorf("Invalid import method: %s", importMethod)
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "Invalid import method")
	}

	var result *business.DatasetCreationResult
	var err error

	// Convert request to business models
	dataset, version, err := convertCreateRequest(request)
	if err != nil {
		logger.Errorf("Failed to convert request to business models: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "Invalid request data: %v", err)
	}

	result, err = s.datasetManager.CreateDataset(ctx, request.Header, dataset, version, request.Version.Comment)
	if err != nil {
		logger.Errorf("Failed to create dataset: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	logger.Infof("Dataset created successfully: dataset_id=%s, version_id=%s",
		result.DatasetID, result.VersionID)

	pbResp := &pb.CreateDatasetResponse{
		Id:        result.DatasetID.String(),
		VersionId: result.VersionID.String(),
	}
	// 如果包含工单ID，设置工单ID字段
	if result.TicketID != nil {
		ticketIDStr := result.TicketID.String()
		pbResp.TicketId = &ticketIDStr
	}

	return pbResp, nil
}

// ListDatasets lists datasets with optional filtering and paging
func (s *DatasetManagerService) ListDatasets(
	ctx context.Context,
	request *pb.ListDatasetsRequest,
) (*pb.ListDatasetsResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Build filter parameters
	filter, err := s.buildDatasetListFilter(request)
	if err != nil {
		return nil, err
	}

	// Handle paging - use default values if paging is nil
	paging := types.NewPagingFromRequest(request.Paging)
	logger.Infof("request to list datasets: filter=%+v, paging=%+v", filter, paging)

	// 4. Call business layer to list datasets
	datasets, total, err := s.datasetManager.ListDatasets(ctx, request.Header, paging, filter)
	if err != nil {
		logger.Error(err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// 5. Convert result to response
	response := &pb.ListDatasetsResponse{
		Paging: &pbcommon.PagingInfo{
			Page:     paging.Page,
			PageSize: paging.PageSize,
			Total:    total,
		},
		DatasetItems: make([]*pb.DatasetListItem, len(*datasets)),
	}

	// Convert each dataset item
	for i := range *datasets {
		item := &(*datasets)[i] // Get a pointer to avoid copying
		response.DatasetItems[i] = &pb.DatasetListItem{
			Id:               item.ID.String(),
			Name:             item.Name,
			CreatorId:        item.CreatorID,
			CreatorName:      item.CreatorName,
			OrganizationId:   item.OrganizationID.String(),
			OrganizationName: item.OrganizationName,
			ProjectId:        item.ProjectID.String(),
			ProjectName:      item.ProjectName,
			Ownership:        pbcommon.Ownership(item.Ownership),
			Category:         convertDatasetCategoryToProto(types.DatasetCategory(item.Category)),
			Format:           convertDatasetFormatToProto(types.DatasetFormat(item.Format)),
			Purpose:          convertPurposeToProto(types.DatasetPurpose(item.Purpose)),
			CreatedAt:        item.CreatedAt,
			UpdatedAt:        item.UpdatedAt,
			AvailableAt:      item.AvailableAt,
			Available:        item.Available,
			SourceName:       item.SourceName,
			Description:      item.Description,
			Tags:             item.Tags,
			IsForAnnotation:  item.IsForAnnotation, // 添加是否用于标注字段
		}
	}

	return response, nil
}

// buildDatasetListFilter builds the filter parameters for dataset listing based on request
func (s *DatasetManagerService) buildDatasetListFilter(
	request *pb.ListDatasetsRequest,
) (*datasetapi.DatasetFilter, error) {
	filter := &datasetapi.DatasetFilter{}

	// Apply scope and type filters for non-management mode
	if err := s.applyScopeAndTypeFilters(filter, request); err != nil {
		return nil, err
	}

	// Apply basic filters
	s.applyBasicFilters(filter, request)

	// Apply status filter
	s.applyStatusFilter(filter, request)

	// Apply ownership filter
	s.applyOwnershipFilter(filter, request)

	return filter, nil
}

// applyScopeAndTypeFilters applies scope and type filters for non-management mode
func (s *DatasetManagerService) applyScopeAndTypeFilters(
	filter *datasetapi.DatasetFilter,
	request *pb.ListDatasetsRequest,
) error {
	// 管理员模式不需要区分
	if !request.Header.Context.InManagementMode {
		// 设置当前操作的组织结构上下文: 组织/项目ID (平台则都为空)
		if err := setDatasetListScopeInfo(filter, request.Header); err != nil {
			return err
		}
		// Set ListTypeFilter and TabTypeFilter only if provided
		if request.ListType != nil {
			filter.ListTypeFilter = datasetapi.ListTypeFilter(*request.ListType) // 区分工作台还是资产中心
		}
		if request.TabType != nil {
			filter.TabTypeFilter = datasetapi.TabTypeFilter(*request.TabType)
		}
	}
	return nil
}

// applyBasicFilters applies name, category, format and purpose filters
func (s *DatasetManagerService) applyBasicFilters(
	filter *datasetapi.DatasetFilter,
	request *pb.ListDatasetsRequest,
) {
	// Basic filters
	if request.Name != "" {
		filter.Name = &request.Name
	}

	// Convert category enums to strings
	if len(request.Category) > 0 {
		categories := make([]string, len(request.Category))
		for i, cat := range request.Category {
			categories[i] = string(convertDatasetCategory(cat))
		}
		filter.Category = categories
	}

	// Convert format enums to strings
	if len(request.Format) > 0 {
		formats := make([]string, len(request.Format))
		for i, format := range request.Format {
			formats[i] = string(convertDatasetFormat(format))
		}
		filter.Format = formats
	}

	// Convert purpose enums to strings
	if len(request.Purpose) > 0 {
		purposes := make([]string, len(request.Purpose))
		for i, purpose := range request.Purpose {
			purposes[i] = string(convertPurposeFromPB(purpose))
		}
		filter.Purpose = purposes
	}
}

// applyStatusFilter applies status filter with default values
func (s *DatasetManagerService) applyStatusFilter(
	filter *datasetapi.DatasetFilter,
	request *pb.ListDatasetsRequest,
) {
	// Handle status filter
	if len(request.Status) > 0 {
		statuses := make([]types.DatasetState, 0, len(request.Status))
		for _, s := range request.Status {
			switch s {
			case pb.DatasetState_AVAILABLE:
				statuses = append(statuses, types.DatasetStateAvailable)
			case pb.DatasetState_UNAVAILABLE:
				statuses = append(statuses, types.DatasetStateUnavailable)
			case pb.DatasetState_DELETING:
				statuses = append(statuses, types.DatasetStateDeleting)
			}
		}
		filter.Statuses = statuses
	} else {
		// Default to AVAILABLE and UNAVAILABLE when status is empty
		filter.Statuses = []types.DatasetState{types.DatasetStateAvailable, types.DatasetStateUnavailable}
	}
}

// applyOwnershipFilter applies ownership filter
func (s *DatasetManagerService) applyOwnershipFilter(
	filter *datasetapi.DatasetFilter,
	request *pb.ListDatasetsRequest,
) {
	// Handle ownership filter
	if len(request.Ownership) > 0 {
		var ownerships []types.OwnerType
		for _, o := range request.Ownership {
			ownerships = append(ownerships, types.OwnerType(o))
		}
		filter.Ownerships = ownerships
	}
}

// setDatasetListScopeInfo sets the scope type and related IDs based on the request header for listing.
func setDatasetListScopeInfo(params *datasetapi.DatasetFilter, header *pbcommon.Header) error {
	// For listing, we don't need to set scope info in the filter directly
	// The ownership filtering is handled by the ListType and TabType logic
	orgID, projID, scopeType, err := setOrgAndProjectIDs(header)
	if err != nil {
		return err
	}

	params.ScopeType = scopeType
	params.OrganizationID = orgID
	params.ProjectID = projID

	if params.TabTypeFilter != datasetapi.TabTypeFilterShare {
		// 非管理模式，且非共享tab页，仅展示普通用户个人数据
		if header.User != nil && header.User.Id > 0 {
			params.OwnerID = header.User.Id
		}
	}

	return nil
}

// ListBriefDatasetsWithVersions lists brief datasets with available versions for training UI selection
func (s *DatasetManagerService) ListBriefDatasetsWithVersions(
	ctx context.Context,
	request *pb.ListBriefDatasetsRequest,
) (*pb.ListBriefDatasetsResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Debugf(
		"request to list brief datasets with versions: tab_type=%v, category=%v, exclude_preprocess=%v",
		request.GetTabType(),
		request.GetCategory(),
		request.GetExcludePreprocess(),
	)

	// Call business layer to list brief datasets with versions
	datasets, total, err := s.datasetManager.ListBriefDatasetsWithVersions(
		ctx,
		request.Header,
		request.GetTabType(),
		request.GetCategory(),
		request.GetExcludePreprocess(),
	)
	if err != nil {
		logger.Error(err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// Convert result to response
	response := &pb.ListBriefDatasetsResponse{
		DatasetItems: make([]*pb.BriefDatasetListItem, len(*datasets)),
	}

	// Convert each dataset item
	for i := range *datasets {
		item := &(*datasets)[i] // Get a pointer to avoid copying
		versionItems := make([]*pb.BriefDatasetVersionListItem, len(item.VersionItems))
		for j, version := range item.VersionItems {
			versionItems[j] = &pb.BriefDatasetVersionListItem{
				Id:             version.ID,
				Name:           version.Name,
				Status:         convertDatasetVersionStatusToProto(version.Status),
				InputSizeBytes: version.InputSizeBytes,
				TotalSizeBytes: *version.TotalSizeBytes,
			}
		}

		response.DatasetItems[i] = &pb.BriefDatasetListItem{
			Id:             item.ID,
			Name:           item.Name,
			ProjectId:      item.ProjectID,
			OrganizationId: item.OrganizationID,
			Category:       pb.DatasetCategory(pb.DatasetCategory_value[item.Category]),
			Format:         pb.DatasetFormat(pb.DatasetFormat_value[item.Format]),
			Purpose:        convertPurposeToProto(types.DatasetPurpose(item.Purpose)),
			ScopeType:      pbcommon.Ownership(item.ScopeType),
			VersionItems:   versionItems,
		}
	}

	// Add total count to response (for compatibility with paging info if needed in future)
	_ = total

	return response, nil
}

// GetDataset retrieves a specific dataset by ID
func (s *DatasetManagerService) GetDataset(ctx context.Context, request *pb.GetDatasetRequest) (*pb.Dataset, error) {
	// 校验并解析请求对象
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Log the incoming request for debugging and auditing
	logger.Infof("GetDataset request received: %+v", request.GetDatasetId())

	datasetID := types.MustParseUUID(request.DatasetId)
	// Handle include_versions field - if not provided, default to true
	includeVersions := true
	if request.IncludeVersions != nil {
		includeVersions = *request.IncludeVersions
	}
	// TODO: wy 优化权限鉴定逻辑

	// Call business layer to get dataset
	result, err := s.datasetManager.GetDataset(ctx, request.Header, datasetID, includeVersions)
	if err != nil {
		return nil, s.handleGetDatasetError(err)
	}

	// Convert business layer result to protobuf response
	response, err := convertDatasetResultToProto(result, includeVersions)
	if err != nil {
		logger.Errorf("Failed to convert dataset result to proto: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.UnknownInternalError, "failed to convert dataset result: %v", err)
	}
	return response, nil
}

// UpdateDataset updates information for a specific dataset
func (s *DatasetManagerService) UpdateDataset(
	ctx context.Context,
	request *pb.UpdateDatasetRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := types.ValidateHeader(request.Header, true, true, false, false); err != nil {
		return nil, err
	}

	userID, organizationID, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Log the incoming request for debugging and auditing
	logger.Infof(
		"UpdateDataset request received: dataset_id=%s, description:%s",
		request.GetDatasetId(),
		request.GetDescription(),
	)

	// Check permission based on header information
	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}
	if err := auth.CheckDatasetOperationPermission(
		ctx, s.db, userID, organizationID, projectID, mgmtMode, true,
	); err != nil {
		return nil, err
	}

	// Prepare update info
	updateInfo := &business.DatasetUpdateInfo{
		Name:        request.GetName(),
		Tags:        request.GetTags(),
		Description: request.Description,
	}

	// Call business layer to update dataset
	if err := s.datasetManager.UpdateDataset(
		ctx, request.Header, types.MustParseUUID(request.GetDatasetId()), updateInfo,
	); err != nil {
		logger.Errorf("Failed to update dataset: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	return &pbcommon.SuccessResponse{Id: request.DatasetId}, nil
}

// DeleteDataset deletes a specific dataset by ID
func (s *DatasetManagerService) DeleteDataset(
	ctx context.Context,
	request *pb.DeleteDatasetRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := types.ValidateHeader(request.Header, true, true, false, false); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Log the incoming request for debugging and auditing
	logger.Infof("DeleteDataset request received: dataset_id=%s", request.GetDatasetId())

	datasetID := request.GetDatasetId()

	// Call business layer to delete dataset
	if err := s.datasetManager.DeleteDataset(
		ctx, request.Header, types.MustParseUUID(datasetID), request.GetForce(),
	); err != nil {
		logger.Errorf("Failed to delete dataset: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// Return success response indicating the request has been accepted
	return &pbcommon.SuccessResponse{
		Id: request.DatasetId,
	}, nil
}

// DeleteDatasetCallback is called by worker after files are deleted
// worker删除完文件后，回调apiserver
func (s *DatasetManagerService) DeleteDatasetCallback(
	ctx context.Context,
	request *pb.DeleteDatasetCallbackRequest,
) (*pb.DeleteDatasetCallbackResponse, error) {
	logger := trace.GetLogger(ctx)
	datasetID := types.MustParseUUID(request.DatasetId)
	versionID := types.MustParseUUID(request.VersionId)
	logger.Infof("Handling delete dataset callback for dataset: %s, version: %s", datasetID, versionID)

	// Call business layer to handle the delete dataset callback
	if err := s.datasetManager.DeleteDatasetCallback(ctx, datasetID, versionID); err != nil {
		logger.Errorf("Failed to handle delete dataset callback: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	logger.Infof("Delete dataset callback processed successfully for dataset: %s", datasetID)
	return &pb.DeleteDatasetCallbackResponse{
		DatasetId: request.DatasetId,
		VersionId: request.VersionId,
	}, nil
}

// buildDatasetCountParams builds the parameters for dataset counting operation.
func buildDatasetCountParams(
	req *pb.CountByScopeRequest,
) (*datasetapi.DatasetCountParams, error) {
	param := &datasetapi.DatasetCountParams{
		// Initialize Statuses with default values: Available and Unavailable
		// TODO: wy to be optimized
		Statuses: []types.DatasetState{types.DatasetStateAvailable, types.DatasetStateUnavailable},
	}

	// 设置当前操作的组织结构上下文: 组织/项目ID (平台则都为空)
	if err := setDatasetCountScopeInfo(param, req.Header); err != nil {
		return nil, err
	}

	// 设置用户过滤
	param.OwnerID = req.Header.User.Id // 普通用户仅查询自己

	return param, nil
}

// setDatasetCountScopeInfo sets the scope type and related IDs based on the request header.
func setDatasetCountScopeInfo(params *datasetapi.DatasetCountParams, header *pbcommon.Header) error {
	orgID, projID, scopeType, err := setOrgAndProjectIDs(header)
	if err != nil {
		return err
	}

	params.ScopeType = scopeType
	params.OrganizationID = orgID
	params.ProjectID = projID

	switch scopeType {
	case types.OwnerTypeOrganization:
		// 组织范围，添加组织id
		params.VisibleOrgs = []types.UUID{orgID}
	case types.OwnerTypeProject:
		// 项目范围，添加项目id
		params.VisibleProjects = []types.UUID{projID}
	}

	return nil
}

// setOrgAndProjectIDs sets organization and project IDs from header and determines scope type.
func setOrgAndProjectIDs(header *pbcommon.Header) (orgID, projID types.UUID, scopeType types.OwnerType, err error) {
	orgID, projID, err = types.ExtractOrgAndProjectIDs(header)
	if err != nil {
		return types.UUID{}, types.UUID{}, types.OwnerTypePlatform, err
	}

	scopeType = types.OwnerTypePlatform
	if !orgID.IsEmpty() {
		scopeType = types.OwnerTypeOrganization
	}
	if !projID.IsEmpty() {
		scopeType = types.OwnerTypeProject
	}

	return orgID, projID, scopeType, nil
}

// CountDatasets counts datasets by scope
func (s *DatasetManagerService) CountDatasets(
	ctx context.Context,
	request *pb.CountByScopeRequest,
) (*pb.CountDatasetsResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// 解析请求对象
	param, err := buildDatasetCountParams(request)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	logger.Debugf("request to count datasets: %+v", param)

	// 4. Call business layer to count datasets
	countResult, err := s.datasetManager.CountDatasets(ctx, request.Header, param)
	if err != nil {
		logger.Error(err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// 5. Convert result to response
	resp := &pb.CountDatasetsResponse{
		Stats: make(map[string]int64, len(countResult.Stats)),
		Total: countResult.Total,
	}

	for k, v := range countResult.Stats {
		resp.Stats[k] = v
	}

	return resp, nil
}

// DeleteScopedDataset deletes all datasets within a specified scope
func (s *DatasetManagerService) DeleteScopedDataset(
	ctx context.Context,
	req *pbcommon.DeleteWithScopeRequest,
) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Infof(
		"request to delete scoped datasets: scopeType=%d, scopeID=%s, isRemoveMember=%v, userID=%d",
		req.ScopeType, req.ScopeId, req.IsRemoveMember, req.UserId,
	)

	// 1. 解析参数
	scopeType := types.ParseOwnerType(types.ScopeType(req.ScopeType).String())
	logger.Debugf("scopeType conversion: %d(%s)->%d", req.ScopeType, types.ScopeType(req.ScopeType).String(), scopeType)
	scopeID := types.MustParseUUIDContainEmptyStr(req.ScopeId)
	if scopeType != types.OwnerTypePlatform && scopeType != types.OwnerTypeOrganization &&
		scopeType != types.OwnerTypeProject {
		return nil, commonerrors.NewRPCError(codes.InvalidArguments, "invalid scope type")
	}
	if scopeID.IsEmpty() && scopeType != types.OwnerTypePlatform {
		return nil, commonerrors.NewRPCError(codes.InvalidArguments, "invalid scope ID format")
	}
	if req.UserId <= 0 && req.IsRemoveMember {
		return nil, commonerrors.NewRPCError(codes.InvalidArguments, "invalid user ID")
	}

	// 2. Permission check: only service token and global admin can delete scoped datasets
	if !internalapi.IsServiceUser(userID, "") && !internalapi.IsGlobalAdmin(s.db, userID) {
		return nil, commonerrors.NewRPCError(
			codes.PermissionDenied,
			"only service token and global admin can delete scoped datasets",
		)
	}

	// 3. 调用业务层将范围内的数据集标记为删除状态
	err := s.datasetManager.DeleteScopedDataset(
		ctx,
		scopeType,
		scopeID,
		req.IsRemoveMember,
		req.UserId,
	)
	if err != nil {
		logger.Errorf("failed to mark scoped datasets as deleting: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// 返回成功
	logger.Infof("successfully marked scoped datasets as deleting")
	return &pbcommon.SuccessResponse{}, nil
}

// handleBusinessError converts business layer errors to appropriate RPC errors
func (s *DatasetManagerService) handleBusinessError(ctx context.Context, err error) error {
	return handleDatasetError(ctx, err)
}

// handleGetDatasetError 处理获取数据集时的错误
func (s *DatasetManagerService) handleGetDatasetError(err error) error {
	_errorcode := codes.GetDatasetFailed
	switch {
	case errors.Is(err, api.ErrNotFound):
		_errorcode = codes.DatasetNotFound
	case errors.Is(err, api.ErrPermissionDenied):
		_errorcode = codes.PermissionDenied
	}

	return commonerrors.NewRPCErrorf(_errorcode, "failed to get dataset: %v", err)
}
