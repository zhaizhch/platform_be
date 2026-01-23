package client

import (
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	kfclientset "github.com/kubeflow/training-operator/pkg/client/clientset/versioned"
	aibrix "github.com/vllm-project/aibrix/pkg/client/clientset/versioned"
	"k8s.io/client-go/kubernetes"
	gateway "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"
	vcclientset "volcano.sh/apis/pkg/client/clientset/versioned"
)

type resourceClient struct {
	kubeClient         kubernetes.Interface
	volcanoClient      vcclientset.Interface
	kubeflowClient     kfclientset.Interface
	aiBrixClient       aibrix.Interface
	gatewayClient      gateway.Interface
	quotaManagerClient qmpb.QuotaManagerServiceClient
	CenterEndpoint     string
}

// CanStartInformer start informer or not
func (rc *resourceClient) CanStartInformer() bool {
	return true
}

// GetQMClient get quota manager client
func (rc *resourceClient) GetQMClient() qmpb.QuotaManagerServiceClient {
	return rc.quotaManagerClient
}

// GetKubeflowClient get kubeflow client
func (rc *resourceClient) GetKubeflowClient() kfclientset.Interface {
	return rc.kubeflowClient
}

// GetKubeClient get kubernetes client
func (rc *resourceClient) GetKubeClient() kubernetes.Interface {
	return rc.kubeClient
}

// GetVolcanoClient get volcano client
func (rc *resourceClient) GetVolcanoClient() vcclientset.Interface {
	return rc.volcanoClient
}

func (rc *resourceClient) GetAIBrixClient() aibrix.Interface {
	return rc.aiBrixClient
}

func (rc *resourceClient) GetGatewayClient() gateway.Interface {
	return rc.gatewayClient
}
