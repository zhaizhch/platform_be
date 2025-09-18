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
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// CreateDataset creates a new dataset with the provided information
// 创建数据集 - 根据提供的信息创建新的数据集
func (s *DatasetManagerService) CreateDataset(
	ctx context.Context,
	request *pb.CreateDatasetRequest,
) (*pb.CreateDatasetResponse, error) {
	// Validate and extract header information
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("CreateDataset request received for user %d: dataset=%s, version=%s",
		userID, request.Dataset.GetName(), request.Version.GetName())

	// TODO: 添加权限检查和project状态检查

	//  Convert and validate business models
	dataset, version, err := convertCreateRequest(request)
	if err != nil {
		logger.Errorf("Failed to convert proto request: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "Request validation failed: %v", err)
	}

	// Create dataset through business layer
	result, err := s.datasetManager.CreateDataset(ctx, request.Header, dataset, version)
	if err != nil {
		logger.Errorf("Business layer failed to create dataset: %v", err)
		return nil, s.handleBusinessError(ctx, err)
	}

	logger.Infof("Dataset created successfully: dataset_id=%s, version_id=%s",
		result.DatasetID, result.VersionID)

	// 6. Return response
	return &pb.CreateDatasetResponse{
		Id:        result.DatasetID,
		VersionId: result.VersionID,
	}, nil
}

// ListDatasets lists datasets with optional filtering and paging
func (s *DatasetManagerService) ListDatasets(
	ctx context.Context,
	request *pb.ListDatasetsRequest,
) (*pb.ListDatasetsResponse, error) {
	_, _ = ctx, request
	return nil, commonerrors.NewRPCError(codes.Unimplemented, "method ListDatasets not implemented")
}

// GetDataset retrieves a specific dataset by ID
func (s *DatasetManagerService) GetDataset(ctx context.Context, request *pb.GetDatasetRequest) (*pb.Dataset, error) {
	if err := types.ValidateHeader(request.Header, true, false, false, false); err != nil {
		return nil, err
	}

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

	// TODO: wy 检查用户viewproject的权限

	// Call business layer to get dataset
	result, err := s.datasetManager.GetDataset(ctx, datasetID, includeVersions)
	if err != nil {
		return nil, s.handleGetDatasetError(err)
	}

	// Convert business layer result to protobuf response
	response := convertDatasetResultToProto(result, includeVersions)
	return response, nil
}

// UpdateDataset updates a specific dataset by ID
func (s *DatasetManagerService) UpdateDataset(
	ctx context.Context,
	request *pb.UpdateDatasetRequest,
) (*pbcommon.SuccessResponse, error) {
	_, _ = ctx, request
	return nil, commonerrors.NewRPCError(codes.Unimplemented, "method UpdateDataset not implemented")
}

// DeleteDataset deletes a specific dataset by ID
func (s *DatasetManagerService) DeleteDataset(
	ctx context.Context,
	request *pb.DeleteDatasetRequest,
) (*pbcommon.SuccessResponse, error) {
	_, _ = ctx, request
	return nil, commonerrors.NewRPCError(codes.Unimplemented, "method DeleteDataset not implemented")
}

// CountDatasets counts datasets by scope
func (s *DatasetManagerService) CountDatasets(
	ctx context.Context,
	request *pb.CountByScopeRequest,
) (*pb.CountDatasetsResponse, error) {
	_, _ = ctx, request
	return nil, commonerrors.NewRPCError(codes.Unimplemented, "method CountDatasets not implemented")
}

// DeleteScopedDataset deletes all datasets within a specified scope
func (s *DatasetManagerService) DeleteScopedDataset(
	ctx context.Context,
	request *pb.DeleteScopedDatasetRequest,
) (*pb.DeleteScopedDatasetResponse, error) {
	_, _ = ctx, request
	return nil, commonerrors.NewRPCError(codes.Unimplemented, "method DeleteScopedDataset not implemented")
}

// handleBusinessError converts business layer errors to appropriate RPC errors
func (s *DatasetManagerService) handleBusinessError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}

	// Get logger from context
	logger := trace.GetLogger(ctx)

	// Handle specific business errors
	switch {
	case errors.Is(err, api.ErrNotFound):
		logger.Infof("Dataset not found error: %v", err)
		return commonerrors.NewRPCErrorf(codes.DatasetNotFound, "%s", err.Error())
	case errors.Is(err, api.ErrValidation):
		logger.Infof("Validation error: %v", err)
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "%s", err.Error())
	case errors.Is(err, api.ErrPermissionDenied):
		logger.Infof("Permission denied error: %v", err)
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "%s", err.Error())
	case errors.Is(err, api.ErrUnauthenticated):
		logger.Infof("Unauthenticated error: %v", err)
		return commonerrors.NewRPCErrorf(codes.Unauthenticated, "%s", err.Error())
	case errors.Is(err, api.ErrAlreadyExists):
		logger.Infof("Dataset already exists error: %v", err)
		return commonerrors.NewRPCErrorf(codes.DatasetAlreadyExists, "%s", err.Error())
	case errors.Is(err, api.ErrInternal):
		logger.Errorf("Internal error: %v", err)
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "internal server error")
	default:
		// For unknown errors, return as internal error without exposing details
		logger.Errorf("Unknown error type: %v, returning internal error", err)
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "internal server error")
	}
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
