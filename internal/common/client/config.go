// Package client provides Kubernetes client configuration utilities.
package client

import (
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"google.golang.org/grpc"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// ResourceClientOptions used to build kube rest config.
type ResourceClientOptions struct {
	Master             string
	KubeConfig         string
	CenterEndpoint     string
	QmClient           qmpb.QuotaManagerServiceClient
	FakeK8S            bool
	FakeCenter         bool
	FakeQMClient       bool
	QPS                float32
	Burst              int
	PlatformCenterConn *grpc.ClientConn
}

// BuildConfig builds kube rest config with the given options.
func BuildConfig(opt *ResourceClientOptions) (*rest.Config, error) {
	var cfg *rest.Config
	var err error

	if opt.Master == "" && opt.KubeConfig == "" {
		cfg, err = rest.InClusterConfig()
	} else {
		cfg, err = clientcmd.BuildConfigFromFlags(opt.Master, opt.KubeConfig)
	}
	if err != nil {
		return nil, err
	}
	cfg.QPS = opt.QPS
	cfg.Burst = opt.Burst

	return cfg, nil
}
