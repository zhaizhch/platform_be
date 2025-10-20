package qmclient

import (
	"context"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// DefaultQuotaManagerPort is the default port for the quota manager service
const DefaultQuotaManagerPort = 31111

// quotaManagerPort holds the port for the quota manager service
// This can be set at application startup
var quotaManagerPort = DefaultQuotaManagerPort

// SetQuotaManagerPort sets the port for the quota manager service
func SetQuotaManagerPort(port int) {
	quotaManagerPort = port
}

// Fake is a constant that determines whether to use fake responses
// When set to true, the functions will return fake responses instead of making actual gRPC calls
var Fake = true

// PutStorageQuotaUsage updates storage quota usage by calling the quota manager service
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - storageQuotaUsageList: list of storage quota usage information
//
// Returns:
//   - *qmpb.StorageQuotaResponse: response from the quota manager service
//   - error: any error that occurred during the operation
func PutStorageQuotaUsage(
	ctx context.Context,
	h *commonpb.Header,
	storageQuotaUsageList []*commonpb.StorageQuotaUsage,
) (*qmpb.StorageQuotaResponse, error) {
	// If Fake is true, return a fake response
	if Fake {
		// Create fake response items based on the input storageQuotaUsageList
		items := make([]*qmpb.StorageQuotaResponseDetail, len(storageQuotaUsageList))
		for i, usage := range storageQuotaUsageList {
			items[i] = &qmpb.StorageQuotaResponseDetail{
				AssetId: usage.AssetId,
				Pass:    true,
				Message: "Fake quota check passed",
			}
		}

		return &qmpb.StorageQuotaResponse{
			Items: items,
		}, nil
	}

	// Create gRPC connection to quota manager service
	conn, err := grpc.NewClient(
		"localhost:"+strconv.Itoa(quotaManagerPort),
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		zap.S().Panic("failed to connect to internal quota manager controller with port %s: %v",
			quotaManagerPort, err)
	}
	defer conn.Close()

	qmClient := qmpb.NewQuotaManagerServiceClient(conn)

	// Prepare the request
	request := &qmpb.StorageQuotaUsageRequest{
		Header:                h,
		StorageQuotaUsageList: storageQuotaUsageList,
	}

	// Call the PutStorageQuotaUsage RPC method
	response, err := qmClient.PutStorageQuotaUsage(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}
