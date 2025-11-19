package client

import (
	"context"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

// FakeQMInstance FakeQM Instance
var FakeQMInstance *FakeQMClient

func init() {
	FakeQMInstance = build()
}

func build() *FakeQMClient {
	return &FakeQMClient{}
}

// FakeQMClient fake qm client
type FakeQMClient struct{}

// GetUserStorageUsage gets user storage usage
func (fqm *FakeQMClient) GetUserStorageUsage(ctx context.Context,
	in *quotamanager.GetUserStorageQuotaRequest,
	opts ...grpc.CallOption,
) (*quotamanager.GetUserStorageQuotaResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// ListQueueComputingQuota lists queue computing quota
func (fqm *FakeQMClient) ListQueueComputingQuota(ctx context.Context,
	in *quotamanager.ListQueueComputingQuotaRequest,
	opts ...grpc.CallOption,
) (*quotamanager.ListQueueComputingQuotaResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// ListComputingQuota lists computing quota
func (fqm *FakeQMClient) ListComputingQuota(
	ctx context.Context,
	in *qmpb.ListComputingQuotaRequest,
	opts ...grpc.CallOption,
) (*qmpb.ListComputingQuotaResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// ListQuotaTree lists quota tree
func (fqm *FakeQMClient) ListQuotaTree(
	ctx context.Context,
	in *quotamanager.GetQuotaRequest,
	opts ...grpc.CallOption,
) (*quotamanager.ListQuotaResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// ListUserStorageQuota lists user storage quota
func (fqm *FakeQMClient) ListUserStorageQuota(
	ctx context.Context,
	in *qmpb.ListStorageQuotaRequest,
	opts ...grpc.CallOption,
) (*qmpb.ListStorageQuotaResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// SaveUserStorageQuota saves user storage quota
func (fqm *FakeQMClient) SaveUserStorageQuota(
	ctx context.Context,
	in *quotamanager.UserStorageQuotaRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// PutStorageQuotaUsage puts storage quota usage
func (fqm *FakeQMClient) PutStorageQuotaUsage(
	ctx context.Context,
	in *qmpb.StorageQuotaUsageRequest,
	opts ...grpc.CallOption,
) (*qmpb.StorageQuotaResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// GetAvailableQuota gets available quota
func (fqm *FakeQMClient) GetAvailableQuota(
	ctx context.Context,
	in *quotamanager.GetQuotaRequest,
	opts ...grpc.CallOption,
) (*quotamanager.QuotaResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// DeleteQuota deletes quota
func (fqm *FakeQMClient) DeleteQuota(
	ctx context.Context,
	in *qmpb.DeleteQuotaRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// UpdatePhysicalMachineModel updates physical machine model
func (fqm *FakeQMClient) UpdatePhysicalMachineModel(
	ctx context.Context,
	in *quotamanager.UpdatePhysicalMachineModelRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// UpdateComputingQuota updates computing quota
func (fqm *FakeQMClient) UpdateComputingQuota(
	ctx context.Context,
	in *quotamanager.UpdateComputingQuotaRequest,
	opts ...grpc.CallOption,
) (*pbcommon.SuccessResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// UpdateStorageQuota updates storage quota
func (fqm *FakeQMClient) UpdateStorageQuota(
	ctx context.Context,
	in *quotamanager.UpdateStorageQuotaRequest,
	opts ...grpc.CallOption,
) (*pbcommon.SuccessResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// PreCheckJobQuota pre-checks job quota
func (fqm *FakeQMClient) PreCheckJobQuota(
	ctx context.Context,
	in *qmpb.PreCheckQuotaRequest,
	opts ...grpc.CallOption,
) (*qmpb.PrecheckResponse, error) {
	_ = ctx
	_ = in
	_ = opts

	// Return a successful precheck response for fake client
	return &qmpb.PrecheckResponse{
		Pass: true,
	}, nil
}

// UpdateQuota updates quota
func (fqm *FakeQMClient) UpdateQuota(
	ctx context.Context,
	in *quotamanager.UpdateQuotaRequest,
	opts ...grpc.CallOption,
) (*pbcommon.SuccessResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// PutJobQuota puts job quota
func (fqm *FakeQMClient) PutJobQuota(
	ctx context.Context,
	in *qmpb.JobQuotaRequest,
	opts ...grpc.CallOption,
) (*qmpb.JobQuotaResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}

// CreateQuota func
func (fqm *FakeQMClient) CreateQuota(
	ctx context.Context,
	in *quotamanager.CreateQuotaRequest,
	opts ...grpc.CallOption,
) (*pbcommon.SuccessResponse, error) {
	_ = ctx
	_ = in
	_ = opts
	return nil, nil
}
