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
type FakeQMClient struct {
}

func (fqm *FakeQMClient) ListComputingQuota(ctx context.Context, in *qmpb.ListComputingQuotaRequest, opts ...grpc.CallOption) (*qmpb.ListComputingQuotaResponse, error) { //nolint // fake func
	return nil, nil
}

func (fqm *FakeQMClient) ListQuotaTree(ctx context.Context, in *quotamanager.GetQuotaRequest, opts ...grpc.CallOption) (*quotamanager.ListQuotaResponse, error) { //nolint // fake func
	return nil, nil
}

func (fqm *FakeQMClient) ListUserStorageQuota(ctx context.Context, in *qmpb.ListStorageQuotaRequest, opts ...grpc.CallOption) (*qmpb.ListStorageQuotaResponse, error) { //nolint // fake func
	return nil, nil
}

func (fqm *FakeQMClient) SaveUserStorageQuota(ctx context.Context, in *quotamanager.UserStorageQuotaRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) { //nolint //fake func
	return nil, nil
}

func (fqm *FakeQMClient) PutStorageQuotaUsage(ctx context.Context, in *qmpb.StorageQuotaUsageRequest, opts ...grpc.CallOption) (*qmpb.StorageQuotaResponse, error) { //nolint //fake func
	return nil, nil
}

func (fqm *FakeQMClient) GetAvailableQuota(ctx context.Context, in *quotamanager.GetQuotaRequest, opts ...grpc.CallOption) (*quotamanager.QuotaResponse, error) { //nolint // fake func
	return nil, nil
}

func (fqm *FakeQMClient) DeleteQuota(ctx context.Context, in *qmpb.DeleteQuotaRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) { //nolint // fake func
	return nil, nil
}

func (fqm *FakeQMClient) UpdatePhysicalMachineModel(ctx context.Context, in *quotamanager.UpdatePhysicalMachineModelRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	return nil, nil
}

func (fqm *FakeQMClient) UpdateComputingQuota(ctx context.Context, in *quotamanager.UpdateComputingQuotaRequest, opts ...grpc.CallOption) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

func (fqm *FakeQMClient) UpdateStorageQuota(ctx context.Context, in *quotamanager.UpdateStorageQuotaRequest, opts ...grpc.CallOption) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

func (fqm *FakeQMClient) PreCheckJobQuota(ctx context.Context, in *qmpb.PreCheckQuotaRequest, opts ...grpc.CallOption) (*qmpb.PrecheckResponse, error) { //nolint // fake func
	return nil, nil
}

func (fqm *FakeQMClient) UpdateQuota(ctx context.Context, in *quotamanager.UpdateQuotaRequest, opts ...grpc.CallOption) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

func (fqm *FakeQMClient) PutJobQuota(ctx context.Context, in *qmpb.JobQuotaRequest, opts ...grpc.CallOption) (*qmpb.JobQuotaResponse, error) {
	return nil, nil
}

// CreateQuota func
func (fqm *FakeQMClient) CreateQuota(ctx context.Context, in *quotamanager.CreateQuotaRequest, opts ...grpc.CallOption) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}
