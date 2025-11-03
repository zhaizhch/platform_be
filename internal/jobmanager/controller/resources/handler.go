package resources

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	"github.com/pkg/errors"
	"go.uber.org/zap"
	k8score "k8s.io/api/core/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8scache "k8s.io/client-go/tools/cache"
)

type (
	resourceHandler struct {
		controller *ResourceController

		// informers
		sharedInformers []k8scache.SharedIndexInformer
	}
)

func newResourceHandler(controller *ResourceController) *resourceHandler {
	return &resourceHandler{
		controller: controller,
	}
}

func (rc *resourceHandler) initResourceInformer(informer k8scache.SharedIndexInformer) {
	_, err := informer.AddEventHandler(k8scache.ResourceEventHandlerFuncs{
		AddFunc:    nil,
		UpdateFunc: rc.onResourceUpdated,
		DeleteFunc: rc.onResourceDeleted,
	})
	if err != nil {
		zap.S().Panic(err)
	}
	rc.sharedInformers = append(rc.sharedInformers, informer)
	controller.AddCacheSyncFunc(informer.HasSynced)
}

func (rc *resourceHandler) initPodInformer(informer k8scache.SharedIndexInformer) {
	_, err := informer.AddEventHandler(k8scache.ResourceEventHandlerFuncs{
		AddFunc:    rc.onPodAdded,
		UpdateFunc: rc.onPodUpdated,
		DeleteFunc: rc.onPodDeleted,
	})
	if err != nil {
		zap.S().Panic(err)
	}
	rc.sharedInformers = append(rc.sharedInformers, informer)
	controller.AddCacheSyncFunc(informer.HasSynced)
}

func (rc *resourceHandler) initInformers() {
	// kubeflow informers
	for _, job := range types.SupportedJobGroupVersionResource {
		informer, err := controller.GetInformerFactories().Kubeflow().ForResource(job)
		if err != nil {
			zap.S().Panic(err)
		}
		rc.initResourceInformer(informer.Informer())
	}

	// aibrix
	rc.initResourceInformer(
		controller.GetInformerFactories().AIBrix().Orchestration().V1alpha1().RayClusterFleets().Informer(),
	)

	// todo: jxw: StormService 0.4.1版没有它的informer!
	// rc.initResourceInformer(controller.GetInformerFactories().Aibrix().)

	// kubeflow
	rc.initResourceInformer(controller.GetInformerFactories().Kubeflow().Kubeflow().V1().TFJobs().Informer())
	rc.initResourceInformer(controller.GetInformerFactories().Kubeflow().Kubeflow().V1().MPIJobs().Informer())
	rc.initResourceInformer(controller.GetInformerFactories().Kubeflow().Kubeflow().V1().PyTorchJobs().Informer())

	// kubernetes
	rc.initResourceInformer(controller.GetInformerFactories().Kubernetes().Apps().V1().Deployments().Informer())
	rc.initResourceInformer(controller.GetInformerFactories().Kubernetes().Core().V1().Secrets().Informer())
	rc.initResourceInformer(controller.GetInformerFactories().Kubernetes().Core().V1().Services().Informer())
	rc.initResourceInformer(controller.GetInformerFactories().Kubernetes().Batch().V1().Jobs().Informer())

	// pod
	rc.initPodInformer(controller.GetInformerFactories().Kubernetes().Core().V1().Pods().Informer())
}

func (rc *resourceHandler) runInformers(stopCh <-chan struct{}) {
	for _, informer := range rc.sharedInformers {
		go informer.Run(stopCh)
	}

	controller.WaitForCacheSync(stopCh)
}

// 1. checkt starting job started
// 2. update job replica status
func (rc *resourceHandler) onResourceUpdated(oldObj, newObj interface{}) {
	newMetaObj, ok := newObj.(k8smeta.Object)
	if !ok {
		zap.S().Errorf("onResourceUpdated: newObj is not k8smeta.Object")
		return
	}

	oldMetaObj, ok := oldObj.(k8smeta.Object)
	if !ok {
		zap.S().Errorf("onResourceUpdated: oldObj is not k8smeta.Object")
		return
	}

	// No need to update if ResourceVersion is not changed
	if newMetaObj.GetResourceVersion() == oldMetaObj.GetResourceVersion() {
		zap.S().Debugf("onResourceUpdated: No need to update because job resource is not modified.")
		return
	}

	jobID, err := resource.Resolver.ResolveJobID(newMetaObj)
	if err != nil {
		zap.S().Errorf("onResourceUpdated failed: ResolveJobID failed: %v", err)
		return
	}

	job := cache.GetJob(jobID)

	if job == nil {
		zap.S().Errorf("onResourceUpdated: job %v not found in cache", jobID)
		return
	}

	rc.controller.HandleResourceEvent(&JobResourceUpdatedEvent{
		JobResourceEventBase: JobResourceEventBase{
			Job:      job,
			Resource: newMetaObj,
			MQ:       rc.controller.components.GetMQ(),
		},
	})
}

func (rc *resourceHandler) onResourceDeleted(obj interface{}) {
	var job *domain.Job
	var err error
	if job, err = rc.getJob(obj); err != nil {
		zap.S().Errorf("onResourceDeleted failed: %v", err)
		return
	}

	rc.controller.HandleResourceEvent(&JobResourceDeletedEvent{
		JobResourceEventBase: JobResourceEventBase{
			Job:      job,
			Resource: obj.(k8smeta.Object),
			MQ:       rc.controller.components.GetMQ(),
		},
	})
}

func (rc *resourceHandler) onPodAdded(obj interface{}) {
	var job *domain.Job
	var err error
	if job, err = rc.getJob(obj); err != nil {
		zap.S().Errorf("onPodAdded failed: %v", err)
		return
	}

	rc.controller.HandleResourceEvent(&podAddedEvent{
		JobResourceEventBase: JobResourceEventBase{
			Job:      job,
			Resource: obj.(k8smeta.Object),
			MQ:       rc.controller.components.GetMQ(),
		},
	})
}

func (rc *resourceHandler) onPodUpdated(oldObj, newObj interface{}) {
	newMetaObj, ok := newObj.(k8smeta.Object)
	if !ok {
		zap.S().Errorf("onPodUpdated: newObj is not k8smeta.Object")
		return
	}

	oldMetaObj, ok := oldObj.(k8smeta.Object)
	if !ok {
		zap.S().Errorf("onPodUpdated: oldObj is not k8smeta.Object")
		return
	}

	// No need to update if ResourceVersion is not changed
	if newMetaObj.GetResourceVersion() == oldMetaObj.GetResourceVersion() {
		zap.S().Debugf("onPodUpdated: No need to update because job resource is not modified.")
		return
	}

	var job *domain.Job
	var err error
	if job, err = rc.getJob(newObj); err != nil {
		zap.S().Errorf("onPodUpdated failed: %v", err)
		return
	}

	rc.controller.HandleResourceEvent(&podUpdatedEvent{
		JobResourceEventBase: JobResourceEventBase{
			Job:      job,
			Resource: newObj.(k8smeta.Object),
			MQ:       rc.controller.components.GetMQ(),
		},
		oldPod: oldObj.(*k8score.Pod),
	})
}

func (rc *resourceHandler) onPodDeleted(obj interface{}) {
	var job *domain.Job
	var err error
	if job, err = rc.getJob(obj); err != nil {
		zap.S().Errorf("onPodDeleted failed: %v", err)
		return
	}

	rc.controller.HandleResourceEvent(&podDeletedEvent{
		JobResourceEventBase: JobResourceEventBase{
			Job:      job,
			Resource: obj.(k8smeta.Object),
			MQ:       rc.controller.components.GetMQ(),
		},
	})
}

func (rc *resourceHandler) getJob(obj interface{}) (*domain.Job, error) {
	metaObj, ok := obj.(k8smeta.Object)
	if !ok {
		return nil, errors.New("obj is not k8smeta.Object")
	}

	jobID, err := resource.Resolver.ResolveJobID(metaObj)
	if err != nil {
		return nil, errors.Errorf("ResolveJobID failed: %v", err)
	}

	job := cache.GetJob(jobID)

	if job == nil {
		return nil, errors.Errorf("job %v not found in cache", jobID)
	}

	return job, nil
}
