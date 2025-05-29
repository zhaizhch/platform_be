package resources

import (
	"hash"
	"hash/fnv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	api "gitlab.bjuci.io/platform-be/internal/jobmanager/controller/types"

	kubeflowfactory "github.com/kubeflow/training-operator/pkg/client/informers/externalversions"
	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/informers"
	coreinformers "k8s.io/client-go/informers/core/v1"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"
)

func init() {
	err := framework.RegisterController(&resourceController{})
	if err != nil {
		panic(err)
	}
}

// resourceController maintain all job related resource
type resourceController struct {
	needStart      bool
	resourceClient client.ResourceClientOperation

	genericInformers []kubeflowfactory.GenericInformer
	podInformer      coreinformers.PodInformer
	allSyncedFunc    []cache.InformerSynced

	workerNum uint32
	// queue that need to sync up
	queueList []workqueue.TypedRateLimitingInterface[*api.Request]
}

// Name is controller name
func (rc *resourceController) Name() string {
	return "resource-controller"
}

func (rc *resourceController) initializeGenericInformer(selector *string) {
	factory := kubeflowfactory.NewSharedInformerFactoryWithOptions(rc.resourceClient.GetKubeflowClient(), 0,
		kubeflowfactory.WithNamespace(types.Namespace),
		kubeflowfactory.WithTweakListOptions(func(options *metav1.ListOptions) {
			options.LabelSelector = *selector
		}))
	for _, job := range types.SupportedJobGroupVersionResource {
		informer, err := factory.ForResource(job)
		if err != nil {
			zap.S().Panic(err)
		}

		_, err = informer.Informer().AddEventHandler(cache.ResourceEventHandlerFuncs{
			AddFunc:    nil,
			UpdateFunc: rc.updateJob,
			DeleteFunc: rc.deleteJob,
		})
		if err != nil {
			zap.S().Panic(err)
		}
		rc.genericInformers = append(rc.genericInformers, informer)
		rc.allSyncedFunc = append(rc.allSyncedFunc, informer.Informer().HasSynced)
	}
}

// Initialize use to setup controller
func (rc *resourceController) Initialize(opt *framework.ControllerOption) error {
	rc.needStart = opt.ResourceClient.CanStartInformer()
	if !rc.needStart {
		return nil
	}
	rc.resourceClient = opt.ResourceClient

	rc.workerNum = opt.WorkerNum
	rc.queueList = make([]workqueue.TypedRateLimitingInterface[*api.Request], rc.workerNum)
	var i uint32
	for i = 0; i < rc.workerNum; i++ {
		rc.queueList[i] = workqueue.NewTypedRateLimitingQueue[*api.Request](workqueue.DefaultTypedControllerRateLimiter[*api.Request]())
	}

	req, err := labels.NewRequirement(types.JobTypeLabel, selection.Exists, []string{})
	if err != nil {
		zap.S().Fatalf("error %s, bad requirement", err.Error())
	}

	selector := labels.NewSelector().Add(*req).String()

	rc.initializeGenericInformer(&selector)

	rc.podInformer = informers.NewSharedInformerFactoryWithOptions(rc.resourceClient.GetKubeClient(), 0,
		informers.WithNamespace(types.Namespace),
		informers.WithTweakListOptions(func(options *metav1.ListOptions) {
			options.LabelSelector = selector
		})).Core().V1().Pods()
	_, err = rc.podInformer.Informer().AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    nil,
		UpdateFunc: rc.updatePod,
		DeleteFunc: nil,
	})
	if err != nil {
		zap.S().Panic(err)
	}
	rc.allSyncedFunc = append(rc.allSyncedFunc, rc.podInformer.Informer().HasSynced)

	return nil
}

// Run start the controller
func (rc *resourceController) Run(stopCh <-chan struct{}) {
	if !rc.needStart {
		zap.S().Infof("No need to start resource controller")
		return
	}
	go rc.podInformer.Informer().Run(stopCh)
	for _, informer := range rc.genericInformers {
		go informer.Informer().Run(stopCh)
	}

	cache.WaitForCacheSync(stopCh, rc.allSyncedFunc...)

	var i uint32
	for i = 0; i < rc.workerNum; i++ {
		go func(num uint32) {
			wait.Until(
				func() {
					rc.worker(num)
				},
				time.Second,
				stopCh)
		}(i)
	}

	zap.S().Infof("ResourceController is running ...... ")
}

func (rc *resourceController) getWorkerQueue(key string) workqueue.TypedRateLimitingInterface[*api.Request] {
	var hashVal hash.Hash32
	var val uint32

	hashVal = fnv.New32()
	hashVal.Write([]byte(key))

	val = hashVal.Sum32()

	queue := rc.queueList[val%rc.workerNum]

	return queue
}

func (rc *resourceController) worker(i uint32) {
	zap.S().Infof("worker %d start ...... ", i)

	for rc.processNextReq(i) {
	}
}

func (rc *resourceController) processNextReq(count uint32) bool {
	queue := rc.queueList[count]
	obj, shutdown := queue.Get()
	if shutdown {
		zap.S().Errorf("Fail to pop item from queue")
		return false
	}

	if obj == nil {
		zap.S().Errorf("Fail to cast request, ignore it")
		return true
	}

	defer queue.Done(obj)

	zap.S().Infof("Try to handle request <%v>", obj)

	switch obj.Event {
	case api.UpdateJobInfoEvent:
		rc.updateJobInfo(obj)
	case api.UpdatePodInfoEvent:
		rc.updatePodInfo(obj)
	case api.DeleteJobEvent:
		rc.deleteJobInfo(obj)
	}

	// If no error, forget it.
	queue.Forget(obj)
	return true
}
