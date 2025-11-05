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
