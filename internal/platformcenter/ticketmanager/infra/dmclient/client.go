// Package dmclient provides client functions for interacting with the dataset manager service.
// It includes functions for calling internal gRPC methods.
package dmclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// DefaultDatasetManagerPort is the default port for the dataset manager service
const DefaultDatasetManagerPort = 21111

// datasetManagerPort holds the port for the dataset manager service
// This can be set at application startup
var datasetManagerPort = DefaultDatasetManagerPort

// SetDatasetManagerPort sets the port for the dataset manager service
func SetDatasetManagerPort(port int) {
	datasetManagerPort = port
}

// // DMClient is the client for interacting with dataset manager service
// type DMClient struct {
// 	conn *grpc.ClientConn
// }

// // NewDMClient creates a new DMClient instance
// func NewDMClient(conn *grpc.ClientConn) *DMClient {
// 	return &DMClient{
// 		conn: conn,
// 	}
// }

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

// // CreateDMConnection creates a new gRPC connection to the dataset manager service
// func CreateDMConnection() (*grpc.ClientConn, error) {
// 	conn, err := grpc.NewClient(
// 		"localhost:"+strconv.Itoa(datasetManagerPort),
// 		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
// 	if err != nil {
// 		return nil, err
// 	}
// 	return conn, nil
// }
