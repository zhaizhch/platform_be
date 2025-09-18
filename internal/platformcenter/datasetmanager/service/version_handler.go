package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// UploadVersionFile handles uploading version file from gateways like Nginx
func (s *DatasetManagerService) UploadVersionFile(
	ctx context.Context,
	request *pb.UploadVersionFileRequest,
) (*pbcommon.SuccessResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method UploadVersionFile not implemented")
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
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method GetVersion not implemented")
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
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method VersionComplete not implemented")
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
