package client

import (
	"context"

	pbcommon "gitlab.bjuci.io/platform-be/proto/platform/v2/common"
	"gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/quotamanager"
	qmpb "gitlab.bjuci.io/platform-be/proto/platform/v2/quotamanager"

	"google.golang.org/grpc"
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

func (fqm *FakeQMClient) PreCheckJobQuota(ctx context.Context, in *qmpb.PreCheckQuotaRequest, opts ...grpc.CallOption) (*pbcommon.BooleanResponse, error) {
	return nil, nil
}

func (fqm *FakeQMClient) UpdateQuota(ctx context.Context, in *quotamanager.UpdateQuotaRequest, opts ...grpc.CallOption) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

func (fqm *FakeQMClient) PutJobQuota(ctx context.Context, in *qmpb.JobQuotaRequest, opts ...grpc.CallOption) (*pbcommon.BooleanResponse, error) {
	return nil, nil
}

func (fqm *FakeQMClient) SaveUserStorageQuota(ctx context.Context, in *quotamanager.UserStorageQuotaRequest, opts ...grpc.CallOption) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

// CreateQuota func
func (fqm *FakeQMClient) CreateQuota(ctx context.Context, in *quotamanager.CreateQuotaRequest, opts ...grpc.CallOption) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}
