package client

import (
	qmpb "gitlab.bjuci.io/platform-be/proto/platform/v1/quotamanager"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// ResourceClientOptions used to build kube rest config.
type ResourceClientOptions struct {
	Master           string
	KubeConfig       string
	FakeK8S          bool
	CenterEndpoint   string
	FakeCenter       bool
	QmClient         qmpb.QuotaManagerServiceClient
	QPS              float32
	Burst            int
	ExpSyncSchedule  string
	ExpirationPeriod int
}

// BuildConfig builds kube rest config with the given options.
func BuildConfig(opt ResourceClientOptions) (*rest.Config, error) {
	var cfg *rest.Config
	var err error

	if len(opt.Master) == 0 && len(opt.KubeConfig) == 0 {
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
