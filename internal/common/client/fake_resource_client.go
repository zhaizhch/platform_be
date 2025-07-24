package client

import (
	"gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/jobmanager"
	qmpb "gitlab.bjuci.io/platform-be/proto/platform/v2/quotamanager"

	kfclientset "github.com/kubeflow/training-operator/pkg/client/clientset/versioned"
	"k8s.io/client-go/kubernetes"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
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

// CreateQueue create volcano queue
func (frc *FakeResourceClient) CreateQueue(req *jobmanager.CreateQueueRequest) (*v1beta1.Queue, error) {
	return &v1beta1.Queue{}, nil
}
