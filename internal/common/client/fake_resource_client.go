package client

import (
	kfclientset "github.com/kubeflow/training-operator/pkg/client/clientset/versioned"
	qmpb "gitlab.bjuci.io/platform-be/proto/platform/v1/quotamanager"
	"k8s.io/client-go/kubernetes"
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

// GetKubeflowClient get kubeflow client
func (rc *FakeResourceClient) GetKubeflowClient() kfclientset.Interface {
	return nil
}

// GetKubeClient get kubernetes client
func (rc *FakeResourceClient) GetKubeClient() kubernetes.Interface {
	return nil
}
