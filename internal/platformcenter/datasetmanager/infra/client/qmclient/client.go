package qmclient

// import (
// 	"context"
// 	"strconv"

// 	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
// 	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
// 	"gitlab.bjuci.io/platform-be/internal/common/types"
// 	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
// 	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

// 	"go.uber.org/zap"
// 	"google.golang.org/grpc"
// )

// // DefaultQuotaManagerPort is the default port for the quota manager service
// const DefaultQuotaManagerPort = 31111

// // quotaManagerPort holds the port for the quota manager service
// // This can be set at application startup
// var quotaManagerPort = DefaultQuotaManagerPort

// // SetQuotaManagerPort sets the port for the quota manager service
// func SetQuotaManagerPort(port int) {
// 	quotaManagerPort = port
// }

// // UpdateStorageQuota updates storage quota for a given entity.
// // Parameters:
// //   - ctx: context for the operation
// //   - h: header containing user and request context information
// //   - entityType: the type of entity (platform, organization, project, queue)
// //   - entityID: the ID of the entity
// //   - storageQuota: the storage quota information to update
// //
// // Returns:
// //   - error: any error that occurred during the quota update
// func UpdateStorageQuota(
// 	ctx context.Context,
// 	h *commonpb.Header,
// 	entityType string,
// 	entityID types.UUID,
// 	size int64,
// 	force bool,
// 	precheck bool,
// ) error {
// 	// Create gRPC connection to quota manager service
// 	conn, err := grpc.NewClient(
// 		"localhost:"+strconv.Itoa(quotaManagerPort),
// 		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
// 	if err != nil {
// 		zap.S().Panic("failed to connect to internal quota manager controller with port %s: %v",
// 			quotaManagerPort, err)
// 	}
// 	defer conn.Close()

// 	qmcClient := qmpb.NewQuotaManagerServiceClient(conn)

// 	// Convert size from bytes to GiB for storage quota
// 	sizeInGiB := size / (1024 * 1024 * 1024)
// 	if size%(1024*1024*1024) > 0 {
// 		sizeInGiB++ // Round up
// 	}

// 	// Prepare the request
// 	request := &qmpb.UpdateStorageQuotaRequest{
// 		Header:     h,
// 		EntityType: entityType,
// 		EntityId:   entityID.String(),
// 		StorageQuota: &commonpb.StorageQuota{
// 			DevelopmentQuota: &commonpb.StorageQuotaMeta{
// 				TotalQuota: sizeInGiB,
// 			},
// 		},
// 	}

// 	// Call the UpdateStorageQuota RPC method
// 	_, err = qmcClient.UpdateStorageQuota(ctx, request)
// 	return err
// }
