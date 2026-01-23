// Package client the client related of k8s interface and implementation
package client

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	kfclientset "github.com/kubeflow/training-operator/pkg/client/clientset/versioned"
	aibrix "github.com/vllm-project/aibrix/pkg/client/clientset/versioned"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	v1 "k8s.io/api/scheduling/v1"
	"k8s.io/client-go/kubernetes"
	gateway "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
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
	// GetVolcanoClient get volcano client
	GetVolcanoClient() vcclientset.Interface
	GetAIBrixClient() aibrix.Interface
	GetGatewayClient() gateway.Interface
	// CreateQueue create volcano queue
	CreateQueue(ctx context.Context, queueSpec *VolcanoQueueSpec) error
	UpdateQueueResources(
		ctx context.Context,
		queueName string,
		updatedDeserved *ResourceSpec,
		updatedCapability *ResourceSpec,
	) error
	UpdateQueue(ctx context.Context, queue *v1beta1.Queue) error
	DeleteQueue(ctx context.Context, queueName string, failOnNotExist bool) error
	GetQueue(ctx context.Context, queueName string, failOnNotExist bool) (*v1beta1.Queue, error)
	// ListQueue list volcano queues
	ListQueue(ctx context.Context) ([]v1beta1.Queue, error)

	// PriorityClass related
	CreatePriority(name string, value int32) (*v1.PriorityClass, error)
	ListPriority() (map[string]*v1.PriorityClass, error)
}

// NewResourceClientOrDie creates client to operate k8s resource.
func NewResourceClientOrDie(clientOpt *ResourceClientOptions) ResourceClientOperation {
	if clientOpt == nil {
		return nil
	}

	var rc ResourceClientOperation

	if clientOpt.FakeK8S {
		zap.S().Infof("Initialize fake client")
		rc = &FakeResourceClient{}
	} else {
		cfg, err := BuildConfig(clientOpt)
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
			aiBrixClient:       aibrix.NewForConfigOrDie(cfg),
			gatewayClient:      gateway.NewForConfigOrDie(cfg),
			CenterEndpoint:     clientOpt.CenterEndpoint,
		}
	}

	return rc
}

// CreateConnectionOrDie 创建连接到PlatformCenter的gRPC连接 (failover时对账需要JM的连接)
func CreateConnectionOrDie(copts *ResourceClientOptions) *grpc.ClientConn {
	var platformConn *grpc.ClientConn
	var err error
	if copts.FakeCenter {
		platformConn = nil
	} else {
		// platform-center是多实例的, 设置负载均衡策略为轮询
		// 需要单独为gRPC端口建立无头服务: "dns:///my-grpc-svc.my-ns.svc.cluster.local:50051"
		const svcConfig = `{"loadBalancingPolicy":"round_robin"}`
		platformConn, err = grpc.NewClient(
			copts.CenterEndpoint,
			append(
				grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout)),
				grpc.WithDefaultServiceConfig(svcConfig),
			)...,
		)
		if err != nil {
			zap.S().Panic("failed to connect to platform-center(%s): %v", copts.CenterEndpoint, err)
		}
	}

	return platformConn
}
