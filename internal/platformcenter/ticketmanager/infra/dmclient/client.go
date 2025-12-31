// Package dmclient provides client functions for interacting with the dataset manager service.
// It includes functions for calling internal gRPC methods.
package dmclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// VersionComplete calls the VersionComplete RPC method on the dataset manager service
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - datasetID: the ID of the dataset
//   - versionID: the ID of the version
//
// Returns:
//   - error: any error that occurred during the call
func VersionComplete(
	ctx context.Context,
	h *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	datasetClient pb.DatasetManagerServiceClient,
) error {
	// Prepare the request
	request := &pb.VersionCompleteRequest{
		Header:    h,
		DatasetId: datasetID.String(),
		VersionId: versionID.String(),
	}

	// Call the VersionComplete RPC method
	_, err := datasetClient.VersionComplete(ctx, request)
	if err != nil {
		return err
	}

	return nil
}

// VersionUpdateStatus calls the VersionUpdateStatus RPC method on the dataset manager service
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - datasetID: the ID of the dataset
//   - versionID: the ID of the version
//
// Returns:
//   - error: any error that occurred during the call
func VersionUpdateStatus(
	ctx context.Context,
	h *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	datasetClient pb.DatasetManagerServiceClient,
) error {
	// Prepare the request
	request := &pb.VersionCompleteRequest{
		Header:    h,
		DatasetId: datasetID.String(),
		VersionId: versionID.String(),
	}

	// Call the VersionUpdateStatus RPC method
	_, err := datasetClient.VersionUpdateStatus(ctx, request)
	if err != nil {
		return err
	}

	return nil
}

// GetVersion calls the GetVersion RPC method on the dataset manager service
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - datasetID: the ID of the dataset
//   - versionID: the ID of the version
//
// Returns:
//   - *pb.DatasetVersion: the dataset version information
//   - error: any error that occurred during the call
func GetVersion(
	ctx context.Context,
	h *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	datasetClient pb.DatasetManagerServiceClient,
) (*pb.DatasetVersion, error) {
	// Prepare the request
	request := &pb.GetVersionRequest{
		Header:    h,
		DatasetId: datasetID.String(),
		VersionId: versionID.String(),
	}

	// Call the GetVersion RPC method
	response, err := datasetClient.GetVersion(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// GetVersionsByStatus calls the GetVersionsByStatus RPC method on the dataset manager service
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - statuses: list of dataset version statuses to filter by
//   - datasetClient: the dataset manager service client
//
// Returns:
//   - *pb.GetVersionsByStatusResponse: the response containing lists of versions
//   - error: any error that occurred during the call
func GetVersionsByStatus(
	ctx context.Context,
	h *pbcommon.Header,
	statuses []pb.DatasetVersionStatus,
	datasetClient pb.DatasetManagerServiceClient,
) (*pb.GetVersionsByStatusResponse, error) {
	// Prepare the request
	request := &pb.GetVersionsByStatusRequest{
		Header:   h,
		Statuses: statuses,
	}

	// Call the GetVersionsByStatus RPC method
	response, err := datasetClient.GetVersionsByStatus(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// BatchGetDatasetVersionInfo calls the BatchGetDatasetVersionInfo RPC method on the dataset manager service
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - items: list of dataset and version ID pairs
//   - datasetClient: the dataset manager service client
//
// Returns:
//   - *pb.BatchGetDatasetVersionInfoResponse: the response containing version information
//   - error: any error that occurred during the call
func BatchGetDatasetVersionInfo(
	ctx context.Context,
	h *pbcommon.Header,
	items []*pb.DatasetVersionPair,
	datasetClient pb.DatasetManagerServiceClient,
) (*pb.BatchGetDatasetVersionInfoResponse, error) {
	// Prepare the request
	request := &pb.BatchGetDatasetVersionInfoRequest{
		Header: h,
		Items:  items,
	}

	// Call the BatchGetDatasetVersionInfo RPC method
	response, err := datasetClient.BatchGetDatasetVersionInfo(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}
