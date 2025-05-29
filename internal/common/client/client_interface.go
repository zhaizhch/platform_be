package client

import (
	qmpb "gitlab.bjuci.io/platform-be/proto/platform/v1/quotamanager"

	kfclientset "github.com/kubeflow/training-operator/pkg/client/clientset/versioned"
	"go.uber.org/zap"
	"k8s.io/client-go/kubernetes"
	vcclientset "volcano.sh/apis/pkg/client/clientset/versioned"
)

// ResourceClientOperation common k8s operation implementation
type ResourceClientOperation interface {
	// CanStartInformer start informer or not
	CanStartInformer() bool
	// GetQMClient get quota manager client
	GetQMClient() qmpb.QuotaManagerServiceClient
	// GetKubeflowClient get kubeflow client
	GetKubeflowClient() kfclientset.Interface
	// GetKubeClient get kubernetes client
	GetKubeClient() kubernetes.Interface
}

// NewResourceClientOrDie creates client to operate k8s resource.
func NewResourceClientOrDie(clientOpt *ResourceClientOptions) ResourceClientOperation {
	if clientOpt == nil {
		return nil
	}

	var rc ResourceClientOperation

	if clientOpt.FakeK8S {
		rc = &FakeResourceClient{}
		zap.S().Infof("Initialize fake client")
	} else {
		cfg, err := BuildConfig(*clientOpt)
		if err != nil {
			zap.S().Panic(err)
		}

		var qmClient qmpb.QuotaManagerServiceClient
		if !clientOpt.FakeQMClient {
			qmClient = clientOpt.QmClient
		} else {
			qmClient = FakeQMInstance
		}

		rc = &resourceClient{
			kubeClient:         kubernetes.NewForConfigOrDie(cfg),
			volcanoClient:      vcclientset.NewForConfigOrDie(cfg),
			kubeflowClient:     kfclientset.NewForConfigOrDie(cfg),
			quotaManagerClient: qmClient,
			CenterEndpoint:     clientOpt.CenterEndpoint,
		}
	}
	return rc
}
