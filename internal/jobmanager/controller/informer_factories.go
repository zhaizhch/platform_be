// Package controller 控制器相关实现
package controller

import (
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	kubeflowfactory "github.com/kubeflow/training-operator/pkg/client/informers/externalversions"
	aibrix "github.com/vllm-project/aibrix/pkg/client/informers/externalversions"
	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/tools/cache"
	gateway "sigs.k8s.io/gateway-api/pkg/client/informers/externalversions"
)

type (
	// InformerFactories 共享的informer工厂
	InformerFactories struct {
		kubernetes informers.SharedInformerFactory
		kubeflow   kubeflowfactory.SharedInformerFactory
		aiBrix     aibrix.SharedInformerFactory
		gateway    gateway.SharedInformerFactory

		allSyncedFunc []cache.InformerSynced
	}
)

var informerFactories0 *InformerFactories

var once sync.Once

// InitInformerFactories init factories
func InitInformerFactories(opt *framework.ControllerOption) {
	once.Do(func() {
		doInit(opt)
	})
}

func doInit(opt *framework.ControllerOption) {
	req, err := labels.NewRequirement(types.JobTypeLabel, selection.Exists, []string{})
	if err != nil {
		zap.S().Fatalf("error %s, bad requirement", err.Error())
	}

	selector := labels.NewSelector().Add(*req).String()

	kubeflowFactory := kubeflowfactory.NewSharedInformerFactoryWithOptions(opt.ResourceClient.GetKubeflowClient(), 0,
		kubeflowfactory.WithNamespace(env.GetNamespace()),
		kubeflowfactory.WithTweakListOptions(func(options *metav1.ListOptions) {
			options.LabelSelector = selector
		}))

	k8sFactory := informers.NewSharedInformerFactoryWithOptions(opt.ResourceClient.GetKubeClient(), 0,
		informers.WithNamespace(env.GetNamespace()),
		informers.WithTweakListOptions(func(options *metav1.ListOptions) {
			options.LabelSelector = selector
		}))

	aiBrixFactory := aibrix.NewSharedInformerFactoryWithOptions(opt.ResourceClient.GetAIBrixClient(), 0,
		aibrix.WithNamespace(env.GetNamespace()),
		aibrix.WithTweakListOptions(func(options *metav1.ListOptions) {
			options.LabelSelector = selector
		}))

	gatewayFactory := gateway.NewSharedInformerFactoryWithOptions(opt.ResourceClient.GetGatewayClient(), 0,
		gateway.WithNamespace(env.GetNamespace()),
		gateway.WithTweakListOptions(func(options *metav1.ListOptions) {
			options.LabelSelector = selector
		}))

	informerFactories0 = &InformerFactories{
		kubernetes: k8sFactory,
		kubeflow:   kubeflowFactory,
		aiBrix:     aiBrixFactory,
		gateway:    gatewayFactory,
	}
}

// GetInformerFactories get factories
func GetInformerFactories() *InformerFactories {
	return informerFactories0
}

// Kubeflow 返回Kubeflow informer工厂
func (i *InformerFactories) Kubeflow() kubeflowfactory.SharedInformerFactory {
	return i.kubeflow
}

// Kubernetes 返回Kubernetes informer工厂
func (i *InformerFactories) Kubernetes() informers.SharedInformerFactory {
	return i.kubernetes
}

// AIBrix 返回AIBrix informer工厂
func (i *InformerFactories) AIBrix() aibrix.SharedInformerFactory {
	return i.aiBrix
}

// Gateway 返回gateway-api informer工厂
func (i *InformerFactories) Gateway() gateway.SharedInformerFactory {
	return i.gateway
}

// AddCacheSyncFunc add syncFuncs
func AddCacheSyncFunc(f func() bool) {
	informerFactories0.allSyncedFunc = append(informerFactories0.allSyncedFunc, f)
}

// WaitForCacheSync wait for synced
func WaitForCacheSync(stopCh <-chan struct{}) {
	cache.WaitForCacheSync(stopCh, informerFactories0.allSyncedFunc...)
}
