package service

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	internalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/auth"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/utils"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// UploadVersionFile handles uploading version file from Nginx
func (s *DatasetManagerService) UploadVersionFile(
	ctx context.Context,
	request *pb.UploadVersionFileRequest,
) (*pb.UploadVersionFileResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("Starting UploadVersionFile process for dataset_id=%s, version_id=%s",
		request.DatasetId, request.VersionId)

	logger.Debugf("Step 1: Validating header requirements")

	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		logger.Errorf("Header validation failed: %v", err)
		return nil, err
	}

	logger.Debugf("Step 2: Validating upload header and extracting file information")
	headerInfo, err := types.ValidateAndGetUploadHeader(request.Header, &types.ValidateHeaderOption{
		RequireOriginalFileName: true,
		RequireFileName:         true,
		RequireFileSize:         true,
	})
	if err != nil {
		logger.Errorf("Failed to validate upload header: %v", err)
		return nil, err
	}
	logger.Debugf("Upload header validation successful: original_file=%s, file=%s, size=%d",
		headerInfo.OriginalFileName, headerInfo.FileName, headerInfo.FileSize)

	logger.Debugf("Step 3: Extracting request context information")
	userID, _, projectID, _ := types.GetHeaderInfo(request.Header)

	logger.Debugf("Step 4: Checking management mode and permissions")
	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
		logger.Debugf("Management mode detected: %v", mgmtMode)
	}
	if err := auth.CheckProjectViewPermission(ctx, s.db, userID, projectID, mgmtMode, true); err != nil {
		logger.Errorf("Permission check failed for user %d in project %s: %v", userID, projectID, err)
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %s", err.Error())
	}
	logger.Infof(
		"Permission check passed for user %d in project %s, managementMode: %v",
		userID,
		projectID,
		mgmtMode,
	)

	logger.Debugf("Step 5: Preparing upload request")
	// Create upload request with all necessary information
	uploadReq := &business.UploadRequest{
		DatasetID:        types.MustParseUUID(request.DatasetId),
		VersionID:        types.MustParseUUID(request.VersionId),
		UserID:           userID,
		OriginalFileName: headerInfo.OriginalFileName,
		FileName:         headerInfo.FileName,
		FileSizeBytes:    headerInfo.FileSize,
	}

	logger.Infof(
		"Upload request prepared: dataset_id=%s, version_id=%s, original_file_name=%s, file_name=%s, file_size=%d",
		request.DatasetId,
		request.VersionId,
		headerInfo.OriginalFileName,
		headerInfo.FileName,
		headerInfo.FileSize,
	)

	// Call business layer to handle the upload
	logger.Debugf("Step 6: Initiating file upload through version manager")
	logger.Debugf("Upload parameters: dataset_id=%s, version_id=%s, user_id=%d, file_name=%s",
		uploadReq.DatasetID, uploadReq.VersionID, uploadReq.UserID, uploadReq.FileName)

	result, err := s.versionManager.UploadVersionFile(ctx, request.Header, uploadReq)
	if err != nil {
		logger.Errorf("Failed to upload version file: %v", err)
		logger.Debugf("Upload failure details: dataset_id=%s, version_id=%s, error_type=%T",
			request.DatasetId, request.VersionId, err)
		return nil, s.handleUploadVersionFileError(err)
	}

	logger.Infof(
		"Upload completed successfully: dataset_id=%s, version_id=%s, original_file_name=%s, file_size=%d bytes",
		request.DatasetId,
		request.VersionId,
		headerInfo.OriginalFileName,
		headerInfo.FileSize,
	)
	// Convert worker result to proto response
	return convertUploadResultToProto(result), nil
}

// AddVersion adds a new version to a dataset
func (s *DatasetManagerService) AddVersion(
	ctx context.Context,
	request *pb.AddVersionRequest,
) (*pb.AddVersionResponse, error) {
	// Validate and extract header information
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("AddVersion request received for user %d: dataset_id=%s, version=%s",
		userID, request.DatasetId, request.Version.GetName())

	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}
	if err := auth.CheckProjectViewPermission(ctx, s.db, userID, projectID, mgmtMode, true); err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %s", err.Error())
	}

	// Convert and validate business model
	version := convertAddVersionRequest(request)
	if version == nil {
		logger.Errorf("Failed to convert AddVersion request")
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "Request validation failed")
	}

	// Add version through business layer
	versionID, ticketID, err := s.versionManager.AddVersion(
		ctx,
		request.Header,
		types.MustParseUUID(request.DatasetId),
		version,
		request.Version.Comment,
	)
	if err != nil {
		logger.Errorf("Business layer failed to add version: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	logger.Infof("Version added successfully: version_id=%s", versionID)

	// Return response
	response := &pb.AddVersionResponse{
		Id: versionID.String(),
	}

	// If ticket ID exists, set it in the response
	if ticketID != nil {
		ticketIDStr := ticketID.String()
		response.TicketId = &ticketIDStr
	}

	return response, nil
}

// GetVersion retrieves detailed information about a specific dataset version
func (s *DatasetManagerService) GetVersion(
	ctx context.Context,
	request *pb.GetVersionRequest,
) (*pb.DatasetVersion, error) {
	// 校验并解析请求对象
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Log the incoming request for debugging and auditing
	logger.Infof(
		"GetVersion request received: dataset_id=%s, version_id=%s",
		request.GetDatasetId(),
		request.GetVersionId(),
	)

	datasetID := types.MustParseUUID(request.DatasetId)
	versionID := types.MustParseUUID(request.VersionId)

	// Call business layer to get version
	// Note: GetVersion in the business layer has additional parameters
	result, err := s.versionManager.GetVersion(ctx, request.Header, datasetID, versionID)
	if err != nil {
		return nil, s.handleGetVersionError(err)
	}

	// Convert business layer result to protobuf response
	response := convertDatasetVersionToProto(result)
	return response, nil
}

// UpdateVersion updates information for a specific dataset version
func (s *DatasetManagerService) UpdateVersion(
	ctx context.Context,
	request *pb.UpdateVersionRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := types.ValidateHeader(request.Header, true, true, false, false); err != nil {
		return nil, err
	}

	userID, organizationID, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Log the incoming request for debugging and auditing
	// For optional fields in proto3, we check if the field is not empty
	if request.Description != nil {
		logger.Infof(
			"UpdateVersion request received: dataset_id=%s, version_id=%s, description=%s",
			request.GetDatasetId(),
			request.GetVersionId(),
			request.GetDescription(),
		)
	} else {
		logger.Infof(
			"UpdateVersion request received: dataset_id=%s, version_id=%s, description=<empty>",
			request.GetDatasetId(), request.GetVersionId(),
		)
	}

	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}
	if err := auth.CheckDatasetOperationPermission(
		ctx, s.db, userID, organizationID, projectID, mgmtMode, true,
	); err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %s", err.Error())
	}

	// Parse UUIDs
	datasetUUID := types.MustParseUUID(request.DatasetId)
	versionUUID := types.MustParseUUID(request.VersionId)
	// Call business layer to update version

	if err := s.versionManager.UpdateVersion(
		ctx, request.Header, datasetUUID, versionUUID, request.Description,
	); err != nil {
		logger.Errorf("Failed to update version: %v", err)
		return nil, err
	}

	return &pbcommon.SuccessResponse{Id: request.VersionId}, nil
}

// BatchDeleteVersions deletes multiple versions in batch
func (s *DatasetManagerService) BatchDeleteVersions(
	ctx context.Context,
	request *pb.BatchDeleteVersionsRequest,
) (*pb.BatchDeleteVersionsResponse, error) {
	if err := types.ValidateHeader(request.Header, true, true, false, false); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Log the incoming request for debugging and auditing
	logger.Infof("BatchDeleteVersions request received: dataset_id=%s, version_count=%d, force=%v",
		request.GetDatasetId(), len(request.VersionId), request.GetForce())

	datasetID := types.MustParseUUID(request.GetDatasetId())
	versionIDs := request.GetVersionId()

	// Convert version IDs to UUIDs
	uuidVersionIDs := make([]types.UUID, len(versionIDs))
	for i, versionID := range versionIDs {
		uuidVersionIDs[i] = types.MustParseUUID(versionID)
	}

	// Call business layer to batch delete versions
	result, err := s.versionManager.BatchDeleteVersions(
		ctx,
		request.Header,
		datasetID,
		uuidVersionIDs,
		request.GetForce(),
	)
	if err != nil {
		logger.Errorf("Failed to batch delete versions: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// Convert to protobuf response format
	pbFailures := make([]*pb.DeleteFailureItem, len(result.Failures))
	for i, failure := range result.Failures {
		pbFailures[i] = &pb.DeleteFailureItem{
			Id:      failure.ID,
			Message: failure.Message,
		}
	}

	return &pb.BatchDeleteVersionsResponse{
		AllSuccess: result.AllSuccess,
		Failures:   pbFailures,
	}, nil
}

// ListVersions lists all versions of a dataset
func (s *DatasetManagerService) ListVersions(
	ctx context.Context,
	request *pb.ListVersionsRequest,
) (*pb.ListVersionsResponse, error) {
	// Validate and extract header information
	if err := types.ValidateHeader(request.Header, true, false, false, false); err != nil {
		return nil, err
	}

	// 使用GetHeaderInfo一步解析用户信息、组织ID和项目ID
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"ListVersions request received for user %d, dataset_id=%s, paging=%+v",
		userID,
		request.DatasetId,
		request.Paging,
	)

	// 调用业务逻辑层进行版本列表查询
	pagingRequest := types.NewPagingFromRequest(request.Paging)
	versions, total, err := s.versionManager.ListVersions(
		ctx,
		request.Header,
		types.MustParseUUID(request.DatasetId),
		pagingRequest,
	)
	if err != nil {
		logger.Errorf("Failed to list versions: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// 将业务层响应转换为 gRPC protobuf 响应格式
	pbVersions := make([]*pb.DatasetVersionListItem, len(*versions))
	for i := range *versions {
		pbVersions[i] = convertDatasetVersionListItemToPB(&(*versions)[i])
	}

	return &pb.ListVersionsResponse{
		Paging: &pbcommon.PagingInfo{
			Page:     pagingRequest.Page,
			PageSize: pagingRequest.PageSize,
			Total:    int64(total),
		},
		VersionItems: pbVersions,
	}, nil
}

// BatchGetVersions retrieves multiple versions in batch
func (s *DatasetManagerService) BatchGetVersions(
	ctx context.Context,
	request *pb.BatchGetVersionsRequest,
) (*pb.BatchGetVersionsResponse, error) {
	// Validate and extract header information
	if err := types.ValidateHeader(request.Header, true, false, false, false); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Infof("BatchGetVersions request received for user %d with %d version IDs", userID, len(request.VersionId))

	// Convert version IDs to string pointers
	versionIDs := make([]types.UUID, len(request.VersionId))
	for i, id := range request.VersionId {
		versionIDs[i] = types.MustParseUUID(id)
	}

	// Call business layer to batch get versions
	versions, err := s.versionManager.BatchGetVersions(ctx, request.Header, versionIDs)
	if err != nil {
		logger.Errorf("Failed to batch get versions: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// Convert to protobuf response format
	pbVersions := make([]*pb.DatasetVersionBasic, len(versions))
	cfg := config.GetConfig()
	for i := range versions {
		// 构造完整的storage path
		fullStoragePath := utils.ConstructFullStoragePath(versions[i].StoragePath, &cfg.Common)

		pbVersions[i] = &pb.DatasetVersionBasic{
			Id:          versions[i].ID,
			DatasetId:   versions[i].DatasetID,
			Status:      versions[i].Status,
			StoragePath: fullStoragePath,
			DatasetName: versions[i].DatasetName,
			VersionName: versions[i].VersionName,
		}
	}

	return &pb.BatchGetVersionsResponse{
		VersionsBasic: pbVersions,
	}, nil
}

// VersionComplete marks a version as complete
func (s *DatasetManagerService) VersionComplete(
	ctx context.Context,
	request *pb.VersionCompleteRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := types.ValidateHeader(request.Header, true, false, false, false); err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid request header: %v", err)
	}

	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}
	if err := auth.CheckProjectViewPermission(ctx, s.db, userID, projectID, mgmtMode, true); err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %s", err.Error())
	}

	// Parse UUIDs
	datasetUUID := types.MustParseUUID(request.DatasetId)
	versionUUID := types.MustParseUUID(request.VersionId)

	logger.Infof("VersionComplete request received: dataset_id=%s, version_id=%s",
		request.DatasetId, request.VersionId)

	// Call business layer to handle the version completion
	if err := s.versionManager.VersionComplete(ctx, request.Header, datasetUUID, versionUUID); err != nil {
		logger.Errorf("Failed to complete version: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	return &pbcommon.SuccessResponse{Id: request.VersionId}, nil
}

// VersionUpdateStatus updates the version status to calculating
func (s *DatasetManagerService) VersionUpdateStatus(
	ctx context.Context,
	request *pb.VersionCompleteRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := types.ValidateHeader(request.Header, true, false, false, false); err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid request header: %v", err)
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	// Parse UUIDs
	datasetUUID := types.MustParseUUID(request.DatasetId)
	versionUUID := types.MustParseUUID(request.VersionId)

	logger.Infof("VersionUpdateStatus request received: dataset_id=%s, version_id=%s",
		request.DatasetId, request.VersionId)

	// Check if user is admin by calling GetNamesByUserIDs
	userNames, err := auth.GetNamesByUserIDs(ctx, s.db, []int64{userID})
	if err != nil {
		logger.Errorf("Failed to get user name for user %d: %v", userID, err)
		return nil, commonerrors.NewRPCErrorf(codes.UnknownInternalError, "failed to get user information")
	}

	userName, exists := userNames[userID]
	if !exists || userName != api.AdminUsername {
		logger.Warnf("User %d (name: %s) is not allowed to update version status", userID, userName)
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// Call business layer to handle the version status update
	if err := s.versionManager.VersionUpdateStatus(ctx, request.Header, datasetUUID, versionUUID); err != nil {
		logger.Errorf("Failed to update version status: %v", err)
		return nil, err
	}

	return &pbcommon.SuccessResponse{Id: request.VersionId}, nil
}

// DeleteTempFiles deletes temporary files
func (s *DatasetManagerService) DeleteTempFiles(
	ctx context.Context,
	request *pb.DeleteTempFilesRequest,
) (*pb.DeleteTempFilesResponse, error) {
	// Validate and extract header information
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Infof("DeleteTempFiles request received for user %d, dataset_id=%s, version_id=%s, delete_all_files=%v",
		userID, request.DatasetId, request.VersionId, request.DeleteAllFiles)

	// Call business layer to delete temporary files
	result, err := s.versionManager.DeleteTempFiles(
		ctx,
		request.Header,
		types.MustParseUUID(request.DatasetId),
		types.MustParseUUID(request.VersionId),
		request.FileNames,
		request.DeleteAllFiles,
	)
	if err != nil {
		logger.Errorf("Failed to delete temporary files: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// Convert to protobuf response format
	pbFailures := make([]*pb.DeleteFailedFile, len(result.Failures))
	for i, failure := range result.Failures {
		pbFailures[i] = &pb.DeleteFailedFile{
			FileName: failure.FileName,
			Message:  failure.Message,
		}
	}

	return &pb.DeleteTempFilesResponse{
		AllSuccess: result.AllSuccess,
		Failures:   pbFailures,
	}, nil
}

// ShareVersion shares a version with other scopes
func (s *DatasetManagerService) ShareVersion(
	ctx context.Context,
	request *pb.ShareVersionRequest,
) (*pb.ShareVersionResponse, error) {
	// Validate and extract header information
	if err := types.ValidateHeader(request.Header, true, true, false, false); err != nil {
		return nil, err
	}

	userID, organizationID, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Infof("ShareVersion request received: dataset_id=%s, version_id=%s, scope_type=%s, scope_id=%s",
		request.DatasetId, request.VersionId, request.ScopeType, request.ScopeId)

	// 平台数据集不能被分享
	if organizationID.IsEmpty() && projectID.IsEmpty() {
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "platform datasets cannot be shared")
	}
	// Check permission based on header information
	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}
	if err := auth.CheckDatasetOperationPermission(
		ctx, s.db, userID, organizationID, projectID, mgmtMode, true,
	); err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %s", err.Error())
	}

	// 检查用户是否有在目标域的分享权限，其中平台域的scopeId为空字符串，表示分享给平台，但平台级别不需要鉴权，任何人都可以分享
	if request.ScopeId != "" {
		if err := auth.CheckShareDatasetPermission(
			ctx, s.db, userID, types.OwnerType(request.ScopeType),
			types.MustParseUUID(request.ScopeId), mgmtMode, true,
		); err != nil {
			return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %s", err.Error())
		}
	}

	// Prepare share options from request
	options := &business.ShareVersionOptions{
		ScopeType:          convertOwnership(request.ScopeType),
		ScopeID:            request.ScopeId,
		Name:               request.Name,
		Description:        request.Description,
		VersionName:        request.VersionName,
		VersionDescription: request.VersionDescription,
	}
	datasetID := types.MustParseUUID(request.DatasetId)
	versionID := types.MustParseUUID(request.VersionId)

	// Call business layer to share version with header context
	result, err := s.versionManager.ShareVersion(ctx, request.Header, datasetID, versionID, options)
	if err != nil {
		logger.Errorf("Failed to share version: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	return &pb.ShareVersionResponse{
		DatasetId: result.NewDatasetID.String(),
		VersionId: result.NewVersionID.String(),
	}, nil
}

// ListVersionFiles lists files in a dataset version
func (s *DatasetManagerService) ListVersionFiles(
	ctx context.Context,
	request *pb.ListVersionFilesRequest,
) (*pb.ListVersionFilesResponse, error) {
	// Get user information from header
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Infof("ListVersionFiles request received for user %d, dataset_id=%s, version_id=%s, path=%s",
		userID, request.DatasetId, request.VersionId, request.Path)

	// TODO: Add permission check

	// Call business layer to list version files
	pagingRequest := types.NewPagingFromRequest(request.Paging)
	files, total, err := s.versionManager.ListVersionFiles(
		ctx,
		request.Header,
		types.MustParseUUID(request.DatasetId),
		types.MustParseUUID(request.VersionId),
		pagingRequest,
		request.Path,
	)
	if err != nil {
		logger.Errorf("Failed to list version files: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// Log the files returned from the business layer for debugging
	logger.Debugf("Received %d files from business layer, total count: %d", len(*files), total)
	for i, file := range *files {
		logger.Debugf("File[%d]: Name=%s, Size=%d, IsDir=%t, CreatedAt=%s, ModifiedAt=%s",
			i, file.Name, file.Size, file.IsDir, file.CreatedAt, file.ModifiedAt)
	}

	// Convert to protobuf response format
	pbFiles := make([]*pb.FileInfo, len(*files))
	for i := range *files {
		file := &(*files)[i]
		pbFiles[i] = &pb.FileInfo{
			Name:       file.Name,
			Size:       file.Size,
			CreatedAt:  file.CreatedAt.Format(time.RFC3339),
			ModifiedAt: file.ModifiedAt.Format(time.RFC3339),
			IsDir:      file.IsDir,
		}
	}

	return &pb.ListVersionFilesResponse{
		Paging: &pbcommon.PagingInfo{
			Page:     pagingRequest.Page,
			PageSize: pagingRequest.PageSize,
			Total:    int64(total),
		},
		Files: pbFiles,
		Path:  request.Path,
	}, nil
}

// CheckUploadPrerequisites check upload auth and storage quota
func (s *DatasetManagerService) CheckUploadPrerequisites(
	ctx context.Context,
	request *pb.CheckUploadRequest,
) (*pbcommon.BooleanResponse, error) {
	// Validate and extract header information
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	// Parse datasetId and versionId from XOriginalUri header
	datasetID, versionID, err := parseDatasetAndVersionFromURI(request.Header.Upload.XOriginalUri)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"failed to parse datasetId and versionId from XOriginalUri: %v",
			err,
		)
	}

	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Infof("CheckUploadPrerequisites request received for user %d, dataset_id=%s, version_id=%s",
		userID, datasetID.String(), versionID.String())

	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}
	if err := auth.CheckProjectViewPermission(ctx, s.db, userID, projectID, mgmtMode, true); err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %s", err.Error())
	}

	// 解析header，拿到上传文件size，其中文件名不是必需的
	headerInfo, err := types.ValidateAndGetUploadHeader(request.Header, &types.ValidateHeaderOption{
		RequireOriginalFileName: true,
		RequireFileName:         false, // XFileName 不是必需的
		RequireFileSize:         true,
	})
	if err != nil {
		logger.Errorf("Failed to validate upload header: %v", err)
		return nil, err
	}
	fileSize := headerInfo.FileSize

	// Call business layer to authorize upload and check quota
	passed, err := s.versionManager.CheckUploadPrerequisites(
		ctx,
		request.Header,
		*datasetID,
		*versionID,
		int64(fileSize),
	)
	if err != nil {
		logger.Errorf("Failed to authorize upload version file: %v", err)
		return nil, s.handleCheckUploadError(ctx, err)
	}

	logger.Infof(
		"Upload prerequisites check passed: dataset_id=%s, version_id=%s",
		datasetID.String(),
		versionID.String(),
	)
	return &pbcommon.BooleanResponse{
		Pass: passed,
	}, nil
}

// parseDatasetAndVersionFromURI parses the XOriginalUri to extract and validate datasetId and versionId
func parseDatasetAndVersionFromURI(xOriginalURI string) (datasetID *types.UUID, versionID *types.UUID, err error) {
	// Expected format: /api/v2/datasets/{datasetId}/versions/{versionId}/upload
	// Example: /api/v2/datasets/019980bf-a55b-7aba-8c13-c88a87d6164f/versions/019980bf-a55e-7e30-b2d1-919834c3e3e0/upload

	// Split the URI by "/"
	parts := strings.Split(xOriginalURI, "/")

	// We expect at least 8 parts for a valid URI:
	// [0]"" [1]"api" [2]"v2" [3]"datasets" [4]{datasetId} [5]"versions" [6]{versionId} [7]"upload"
	if len(parts) < 8 {
		return nil, nil, fmt.Errorf("invalid URI format: %s", xOriginalURI)
	}

	// Check that we have the expected path structure
	if parts[1] != "api" || parts[2] != "v2" || parts[3] != "datasets" || parts[5] != "versions" ||
		parts[7] != "upload" {
		return nil, nil, fmt.Errorf("invalid URI structure: %s", xOriginalURI)
	}

	// Extract datasetId and versionId
	datasetIDStr := parts[4]
	versionIDStr := parts[6]

	// Validate that both IDs are valid UUIDs
	datasetUUID, err := types.ParseUUID(datasetIDStr)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid datasetId format: %s, error: %w", datasetIDStr, err)
	}

	versionUUID, err := types.ParseUUID(versionIDStr)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid versionId format: %s, error: %w", versionIDStr, err)
	}

	return &datasetUUID, &versionUUID, nil
}

// FileSizeCallback is called by worker after file size statistics are completed
// worker完成目录大小统计后，回调apiserver
func (s *DatasetManagerService) FileSizeCallback(
	ctx context.Context,
	request *pb.FileSizeCallbackRequest,
) (*pbcommon.SuccessResponse, error) {
	logger := trace.GetLogger(ctx)

	// Convert protobuf request to api request
	fileSizeRequest := &business.FileSizeCallbackRequest{
		DatasetID:      types.MustParseUUID(request.DatasetId),
		VersionID:      types.MustParseUUID(request.VersionId),
		StoragePath:    request.StoragePath,
		Type:           convertImportMethod(request.Type),
		TotalSize:      request.TotalSize,
		ExpectedFormat: request.ExpectedFormat,
		DeletedFiles:   request.DeletedFiles,
		Timestamp:      request.Timestamp,
	}

	logger.Infof("Handling file size callback for dataset: %s, version: %s, type: %s",
		request.DatasetId, request.VersionId, request.Type.String())

	// TODO: wy add service token

	// Call business layer to handle the file size callback
	if err := s.versionManager.FileSizeCallback(ctx, fileSizeRequest); err != nil {
		logger.Errorf("Failed to handle file size callback: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	logger.Infof("File size callback processed successfully for dataset: %s", request.DatasetId)
	return &pbcommon.SuccessResponse{
		Id: request.VersionId,
	}, nil
}

// handleCheckUploadError converts upload authorization errors to appropriate RPC errors
// This function is specifically designed to handle errors from CheckUploadPrerequisites
func (s *DatasetManagerService) handleCheckUploadError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}

	// Get logger from context
	logger := trace.GetLogger(ctx)

	// Handle specific upload authorization errors
	switch {
	case stderrors.Is(err, api.ErrNotFound):
		logger.Infof("Upload authorization - resource not found error: %v", err)
		return commonerrors.NewRPCErrorf(codes.DatasetNotFound, "%s", err.Error())
	case stderrors.Is(err, api.ErrValidation):
		logger.Infof("Upload authorization - validation error: %v", err)
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "%s", err.Error())
	case stderrors.Is(err, api.ErrPermissionDenied):
		logger.Infof("Upload authorization - permission denied error: %v", err)
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "%s", err.Error())
	case stderrors.Is(err, api.ErrUnauthenticated):
		logger.Infof("Upload authorization - unauthenticated error: %v", err)
		return commonerrors.NewRPCErrorf(codes.Unauthenticated, "%s", err.Error())
	case stderrors.Is(err, api.ErrQuotaNotEnough):
		logger.Infof("Upload authorization - quota not enough error: %v", err)
		return commonerrors.NewRPCErrorf(codes.QuotaNotEnough, "%s", err.Error())
	case stderrors.Is(err, api.ErrInternal):
		logger.Errorf("Upload authorization - internal error: %v", err)
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "internal server error")
	default:
		// For quota-related and unknown errors, return as internal error without exposing details
		logger.Errorf("Upload authorization - error: %v, returning internal error", err)
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "internal server error: %v", err)
	}
}

// handleGetDatasetError 处理获取数据集时的错误
func (s *DatasetManagerService) handleGetVersionError(err error) error {
	_errorcode := codes.GetVersionFailed
	switch {
	case stderrors.Is(err, api.ErrNotFound):
		_errorcode = codes.VersionNotFound
	case stderrors.Is(err, api.ErrPermissionDenied):
		_errorcode = codes.PermissionDenied
	}

	return commonerrors.NewRPCErrorf(_errorcode, "failed to get version: %v", err)
}

// handleUploadVersionFileError handles errors when uploading version files
func (s *DatasetManagerService) handleUploadVersionFileError(err error) error {
	_errorcode := codes.UploadVersionFileFailed
	switch {
	case stderrors.Is(err, api.ErrNotFound):
		_errorcode = codes.VersionNotFound
	case stderrors.Is(err, api.ErrPermissionDenied):
		_errorcode = codes.PermissionDenied
	case stderrors.Is(err, api.ErrValidation):
		_errorcode = codes.InvalidArguments
	}

	return commonerrors.NewRPCErrorf(_errorcode, "failed to upload version file: %v", err)
}

// GetVersionsByStatus gets versions by status and groups them by import method (internal interface for worker)
func (s *DatasetManagerService) GetVersionsByStatus(
	ctx context.Context,
	request *pb.GetVersionsByStatusRequest,
) (*pb.GetVersionsByStatusResponse, error) {
	// Extract trace info from header
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Infof("GetVersionsByStatus request received: statuses=%v", request.Statuses)

	// Convert protobuf statuses to internal types
	statuses := make([]types.DatasetVersionState, len(request.Statuses))
	for i, status := range request.Statuses {
		statuses[i] = ConvertProtoToDatasetVersionState(status)
	}

	// Query versions from business layer
	versions, err := s.versionManager.GetVersionsByStatus(ctx, statuses)
	if err != nil {
		logger.Errorf("Failed to get versions by status: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	logger.Infof("Found %d versions matching the criteria", len(versions))

	// Group versions by import method
	preprocessVersions := make([]*pb.VersionItem, 0)
	manualVersions := make([]*pb.VersionItem, 0)

	for _, v := range versions {
		// Convert types.DatasetFormat to pb.DatasetFormat
		var pbFormat pb.DatasetFormat
		switch v.Format {
		case types.DatasetFormatAlpacaFT:
			pbFormat = pb.DatasetFormat_ALPACA_FT
		case types.DatasetFormatShareGPTFT:
			pbFormat = pb.DatasetFormat_SHAREGPT_FT
		case types.DatasetFormatOpenAIFT:
			pbFormat = pb.DatasetFormat_OPENAI_FT
		case types.DatasetFormatOthers:
			pbFormat = pb.DatasetFormat_FMT_OTHERS
		case types.DatasetFormatPreTraining:
			pbFormat = pb.DatasetFormat_FMT_PRE_TRAINING
		default:
			pbFormat = pb.DatasetFormat_DATASET_FORMAT_UNSPECIFIED
		}

		versionItem := &pb.VersionItem{
			DatasetId:   v.DatasetID.String(),
			VersionId:   v.VersionID.String(),
			StoragePath: v.StoragePath,
			Format:      pbFormat,
		}

		switch v.ImportMethod {
		case types.DatasetImportMethodPreprocess:
			preprocessVersions = append(preprocessVersions, versionItem)
		case types.DatasetImportMethodManualUpload:
			manualVersions = append(manualVersions, versionItem)
		// Other import methods can be added here if needed
		default:
			logger.Warnf("Version %s has unsupported import method: %s", v.VersionID.String(), v.ImportMethod)
		}
	}

	logger.Infof("Grouped versions: preprocess=%d, manual=%d", len(preprocessVersions), len(manualVersions))

	return &pb.GetVersionsByStatusResponse{
		PreprocessVersions: preprocessVersions,
		ManualVersions:     manualVersions,
	}, nil
}

// BatchGetDatasetVersionInfo gets dataset and version information by ID pairs (internal interface)
func (s *DatasetManagerService) BatchGetDatasetVersionInfo(
	ctx context.Context,
	request *pb.BatchGetDatasetVersionInfoRequest,
) (*pb.BatchGetDatasetVersionInfoResponse, error) {
	// Extract trace info from header
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Infof("BatchGetDatasetVersionInfo request received: item_count=%d", len(request.Items))

	// Check management mode
	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}

	// Check management mode permission if enabled
	if mgmtMode {
		if err := s.checkMgmtModePermission(ctx, userID); err != nil {
			return nil, err
		}
	}

	// Convert proto items to business layer format
	datasetIDs := make([]types.UUID, len(request.Items))
	versionIDs := make([]types.UUID, len(request.Items))
	for i, item := range request.Items {
		datasetIDs[i] = types.MustParseUUID(item.DatasetId)
		versionIDs[i] = types.MustParseUUID(item.VersionId)
	}

	// Call business layer
	items, err := s.versionManager.BatchGetDatasetVersionInfo(
		ctx,
		request.Header,
		datasetIDs,
		versionIDs,
		userID,
		mgmtMode,
	)
	if err != nil {
		logger.Errorf("Failed to batch get dataset version info: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	// Convert to proto response
	protoItems := make([]*pb.DatasetVersionInfo, len(items))
	for i, item := range items {
		protoItems[i] = &pb.DatasetVersionInfo{
			DatasetId:   item.DatasetID.String(),
			DatasetName: item.DatasetName,
			VersionId:   item.VersionID.String(),
			VersionName: item.VersionName,
			Status:      convertDatasetVersionStatusToProto(item.Status),
		}
	}

	logger.Infof("Successfully retrieved %d dataset version info items", len(protoItems))

	return &pb.BatchGetDatasetVersionInfoResponse{
		Items: protoItems,
	}, nil
}

// checkMgmtModePermission checks whether the user is allowed to operate in management mode.
// It allows:
// - Service token-bound users (internal service accounts)
// - Platform-level administrators
func (s *DatasetManagerService) checkMgmtModePermission(ctx context.Context, userID int64) error {
	userNames, err := auth.GetNamesByUserIDs(ctx, s.db, []int64{userID})
	if err != nil {
		trace.GetLogger(ctx).Errorf("Failed to get user name for user %d: %v", userID, err)
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "failed to get user information")
	}

	userName, exists := userNames[userID]
	if !exists {
		trace.GetLogger(ctx).Errorf("User name not found for user ID %d", userID)
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "user not found")
	}

	// Service users are always allowed
	if internalapi.IsServiceUser(userID, userName) {
		return nil
	}

	// Check platform admin role
	roles, err := internalapi.GetUserRolesInOrgUnit(
		s.db,
		userID,
		apipm.OrgUnit{Type: types.PlatformLevel, ID: types.UUID{}},
	)
	if err != nil {
		trace.GetLogger(ctx).Errorf("Failed to get roles for user %d: %v", userID, err)
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "failed to get user roles")
	}

	for _, rid := range roles {
		if rid == api.RoleIDMap[api.PlatformRoleAdmin] {
			return nil
		}
	}

	// Neither service user nor admin → deny
	trace.GetLogger(ctx).Warnf("User %d (name: %s) is not allowed to batch get version info in mgmt mode",
		userID, userName)
	return commonerrors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
}
