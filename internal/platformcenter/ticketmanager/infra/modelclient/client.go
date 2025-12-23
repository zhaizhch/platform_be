// Package modelclient provides client functions for interacting with the model repo service.
// It includes functions for calling internal gRPC methods.
package modelclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
)

// GetModelRevision calls the GetModelRevision method on the model repo service
// This function retrieves detailed information about a specific model revision
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - modelID: the ID of the model
//   - revisionID: the ID of the revision
//   - modelClient: the model service client
//
// Returns:
//   - *api.ModelInfo: the model information including revision details
//   - error: any error that occurred during the call
func GetModelRevision(
	ctx context.Context,
	h *pbcommon.Header,
	modelID types.UUID,
	revisionID types.UUID,
	modelClient pb.ModelServiceClient,
) (*pb.GetModelRevisionResponse, error) {
	// Prepare the request
	request := &pb.GetModelRevisionRequest{
		Header:     h,
		ModelId:    modelID.String(),
		RevisionId: revisionID.String(),
	}

	// Call the GetModelRevision RPC method
	response, err := modelClient.GetModelRevision(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// CompleteUpload calls the CompleteUpload method on the model repo service
// This function completes the manual upload process for a model revision
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - modelID: the ID of the model
//   - revisionID: the ID of the revision
//   - modelClient: the model service client
//
// Returns:
//   - *pb.CompleteUploadResponse: the response from the service
//   - error: any error that occurred during the call
func CompleteUpload(
	ctx context.Context,
	h *pbcommon.Header,
	modelID types.UUID,
	revisionID types.UUID,
	modelClient pb.ModelServiceClient,
) (*pb.CompleteUploadResponse, error) {
	// Prepare the request
	request := &pb.CompleteUploadRequest{
		Header:     h,
		ModelId:    modelID.String(),
		RevisionId: revisionID.String(),
	}

	// Call the CompleteUpload RPC method
	response, err := modelClient.CompleteUpload(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// RemanualUpload calls the RemanualUpload method on the model repo service
// This function initiates the re-manual upload process for a model revision
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - modelID: the ID of the model
//   - revisionID: the ID of the revision
//   - modelClient: the model service client
//
// Returns:
//   - *pb.RemanualUploadResponse: the response from the service
//   - error: any error that occurred during the call
func RemanualUpload(
	ctx context.Context,
	h *pbcommon.Header,
	modelID types.UUID,
	revisionID types.UUID,
	modelClient pb.ModelServiceClient,
) (*pb.RemanualUploadResponse, error) {
	// Prepare the request
	request := &pb.RemanualUploadRequest{
		Header:     h,
		ModelId:    modelID.String(),
		RevisionId: revisionID.String(),
	}

	// Call the RemanualUpload RPC method
	response, err := modelClient.RemanualUpload(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// AcceptRevision calls the AcceptRevision method on the model repo service (imported -> available)
// This function accepts a model revision and deducts quota
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - revisionID: the ID of the revision
//   - modelClient: the model service client
//
// Returns:
//   - *pb.AcceptRevisionResponse: the response from the service
//   - error: any error that occurred during the call
func AcceptRevision(
	ctx context.Context,
	h *pbcommon.Header,
	revisionID types.UUID,
	modelClient pb.ModelServiceClient,
) (*pb.AcceptRevisionResponse, error) {
	// Prepare the request
	request := &pb.AcceptRevisionRequest{
		Header:     h,
		RevisionId: revisionID.String(),
	}

	// Call the AcceptRevision RPC method
	response, err := modelClient.AcceptRevision(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}
