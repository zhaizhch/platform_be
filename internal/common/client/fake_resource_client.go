package client

import (
	qmpb "gitlab.bjuci.io/platform-be/proto/platform/v1/quotamanager"
)

// FakeResourceClient struct
type FakeResourceClient struct {
	StartInformer bool
}

// CanStartInformer start informer or not
func (frc *FakeResourceClient) CanStartInformer() bool {
	return frc.StartInformer
}

// GetQMClient func
func (frc *FakeResourceClient) GetQMClient() qmpb.QuotaManagerServiceClient {
	return FakeQMInstance
}
