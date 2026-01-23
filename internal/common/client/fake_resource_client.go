package client

import (
	"context"

	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	kfclientset "github.com/kubeflow/training-operator/pkg/client/clientset/versioned"
	aibrix "github.com/vllm-project/aibrix/pkg/client/clientset/versioned"
	v1 "k8s.io/api/scheduling/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
	vcclientset "volcano.sh/apis/pkg/client/clientset/versioned"
)

// FakeResourceClient struct
type FakeResourceClient struct {
	StartInformer bool
	QueueList     []v1beta1.Queue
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
func (frc *FakeResourceClient) GetKubeflowClient() kfclientset.Interface {
	return nil
}

// GetKubeClient get kubernetes client
func (frc *FakeResourceClient) GetKubeClient() kubernetes.Interface {
	return nil
}

// GetVolcanoClient get volcano client
func (frc *FakeResourceClient) GetVolcanoClient() vcclientset.Interface {
	return nil
}

// CreateQueue create volcano queue
func (frc *FakeResourceClient) CreateQueue(ctx context.Context, queueSpec *VolcanoQueueSpec) error {
	_, _ = ctx, queueSpec
	return nil
}

// GetAIBrixClient get AIBrix client
func (frc *FakeResourceClient) GetAIBrixClient() aibrix.Interface {
	return nil
}

// GetGatewayClient implements ResourceClientOperation.
func (frc *FakeResourceClient) GetGatewayClient() versioned.Interface {
	return nil
}

// UpdateQueueResources update volcano queue's reserved and capability resource
func (frc *FakeResourceClient) UpdateQueueResources(
	ctx context.Context,
	queueName string,
	updatedDeserved *ResourceSpec,
	updatedCapability *ResourceSpec,
) error {
	_, _, _, _ = ctx, queueName, updatedDeserved, updatedCapability
	return nil
}

// UpdateQueue update a volcano queue
func (frc *FakeResourceClient) UpdateQueue(ctx context.Context, queue *v1beta1.Queue) error {
	_, _ = ctx, queue
	return nil
}

// DeleteQueue delete a volcano queue
func (frc *FakeResourceClient) DeleteQueue(ctx context.Context, queueName string, failOnNotExist bool) error {
	_, _, _ = ctx, queueName, failOnNotExist
	return nil
}

// GetQueue query a volcano queue
func (frc *FakeResourceClient) GetQueue(
	ctx context.Context,
	queueName string,
	failOnNotExist bool,
) (*v1beta1.Queue, error) {
	_, _, _ = ctx, queueName, failOnNotExist
	return &v1beta1.Queue{}, nil
}

// ListQueue list volcano queues
func (frc *FakeResourceClient) ListQueue(ctx context.Context) ([]v1beta1.Queue, error) {
	_ = ctx
	return frc.QueueList, nil
}

// CreatePriority create priority
func (frc *FakeResourceClient) CreatePriority(
	name string,
	value int32,
) (*v1.PriorityClass, error) {
	_ = name
	_ = value
	return nil, nil
}

// ListPriority list priority
func (frc *FakeResourceClient) ListPriority() (map[string]*v1.PriorityClass, error) {
	return nil, nil
}
