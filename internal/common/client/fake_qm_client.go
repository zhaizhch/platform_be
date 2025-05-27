package client

import (
	"context"

	"gitlab.bjuci.io/platform-be/proto/platform/v1/platformcenter/quotamanager"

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

// CreateQuota func
func (fqm *FakeQMClient) CreateQuota(ctx context.Context, in *quotamanager.CreateQuotaRequest, opts ...grpc.CallOption) (*quotamanager.CreateQuotaResponse, error) {
	return nil, nil
}
