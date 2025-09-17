package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commoncodes "gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// UploadVersionFile handles uploading version file from gateways like Nginx
func (s *DatasetManagerService) UploadVersionFile(
	ctx context.Context,
	request *pb.UploadVersionFileRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := types.ValidateHeader(request.Header, true, false, false, false); err != nil {
		return nil, commonerrors.NewRPCErrorf(commoncodes.InvalidArguments, "invalid request header: %v", err)
	}
	if err := types.ValidateUploadHeader(request.Header); err != nil {
		return nil, commonerrors.NewRPCErrorf(commoncodes.InvalidArguments, "invalid upload request header: %v", err)
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// TODO: wy 添加对project的权限检查和project状态检查

	originalFileName, fileName, fileSize := types.GetUploadHeaderInfo(request.Header)

	// Create upload context with all necessary information
	uploadCtx := &business.UploadRequest{
		DatasetID:        types.MustParseUUID(request.DatasetId),
		VersionID:        types.MustParseUUID(request.VersionId),
		UserID:           userID,
		OriginalFileName: originalFileName,
		FileName:         fileName,
		FileSizeBytes:    fileSize,
	}

	logger.Infof("UploadVersionFile request received: dataset_id=%s, version_id=%s, original_file_name=%s, file_name=%s, file_size=%d",
		request.DatasetId, request.VersionId, originalFileName, fileName, fileSize)

	// Call business layer to handle the upload
	if err := s.versionManager.UploadVersionFile(ctx, request.Header, uploadCtx); err != nil {
		logger.Errorf("Failed to upload version file: %v", err)
		return nil, err
	}

	return &pbcommon.SuccessResponse{Id: request.VersionId}, nil
}

// AddVersion adds a new version to a dataset
func (s *DatasetManagerService) AddVersion(
	ctx context.Context,
	request *pb.AddVersionRequest,
) (*pbcommon.SuccessResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method AddVersion not implemented")
}

// GetVersion retrieves detailed information about a specific dataset version
func (s *DatasetManagerService) GetVersion(
	ctx context.Context,
	request *pb.GetVersionRequest,
) (*pb.DatasetVersion, error) {
	if err := types.ValidateHeader(request.Header, true, false, false, false); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Log the incoming request for debugging and auditing
	logger.Infof("GetVersion request received: dataset_id=%s, version_id=%s", request.GetDatasetId(), request.GetVersionId())

	datasetID := types.MustParseUUID(request.DatasetId)
	versionID := types.MustParseUUID(request.VersionId)

	// TODO: wy 检查用户viewproject的权限

	// Call business layer to get version
	// Note: GetVersion in the business layer has additional parameters (paging, path) that we'll set to defaults
	result, err := s.versionManager.GetVersion(ctx, datasetID, versionID, types.Paging{}, "")
	if err != nil {
		return nil, err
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
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method UpdateVersion not implemented")
}

// BatchDeleteVersions deletes multiple versions in batch
func (s *DatasetManagerService) BatchDeleteVersions(
	ctx context.Context,
	request *pb.BatchDeleteVersionsRequest,
) (*pb.BatchDeleteVersionsResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method BatchDeleteVersions not implemented")
}

// ListVersions lists all versions of a dataset
func (s *DatasetManagerService) ListVersions(
	ctx context.Context,
	request *pb.ListVersionsRequest,
) (*pb.ListVersionsResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method ListVersions not implemented")
}

// BatchGetVersions retrieves multiple versions in batch
func (s *DatasetManagerService) BatchGetVersions(
	ctx context.Context,
	request *pb.BatchGetVersionsRequest,
) (*pb.BatchGetVersionsResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method BatchGetVersions not implemented")
}

// VersionComplete marks a version as complete
func (s *DatasetManagerService) VersionComplete(
	ctx context.Context,
	request *pb.VersionCompleteRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := types.ValidateHeader(request.Header, true, false, false, false); err != nil {
		return nil, commonerrors.NewRPCErrorf(commoncodes.InvalidArguments, "invalid request header: %v", err)
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	// Parse UUIDs
	datasetUUID := types.MustParseUUID(request.DatasetId)
	versionUUID := types.MustParseUUID(request.VersionId)

	logger.Infof("VersionComplete request received: dataset_id=%s, version_id=%s",
		request.DatasetId, request.VersionId)

	// Call business layer to handle the version completion
	if err := s.versionManager.VersionComplete(ctx, request.Header, datasetUUID, versionUUID); err != nil {
		logger.Errorf("Failed to complete version: %v", err)
		return nil, err
	}

	return &pbcommon.SuccessResponse{Id: request.VersionId}, nil
}

// DeleteTempFiles deletes temporary files
func (s *DatasetManagerService) DeleteTempFiles(
	ctx context.Context,
	request *pb.DeleteTempFilesRequest,
) (*pb.DeleteTempFilesResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method DeleteTempFiles not implemented")
}

// ShareVersion shares a version with other scopes
func (s *DatasetManagerService) ShareVersion(
	ctx context.Context,
	request *pb.ShareVersionRequest,
) (*pbcommon.SuccessResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method ShareVersion not implemented")
}

// ListVersionFiles lists files in a dataset version
func (s *DatasetManagerService) ListVersionFiles(
	ctx context.Context,
	request *pb.ListVersionFilesRequest,
) (*pb.ListVersionFilesResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method ListVersionFiles not implemented")
}
