package resources

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	"github.com/pkg/errors"
	"go.uber.org/zap"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8scache "k8s.io/client-go/tools/cache"
)

type (
	eventHandlerInitializer struct {
		controller *ResourceController

		// informers
		sharedInformers []k8scache.SharedIndexInformer
	}
)

func newEventHandlerInitializer(controller *ResourceController) *eventHandlerInitializer {
	initializer := &eventHandlerInitializer{
		controller: controller,
	}
	initializer.init()

	return initializer
}

func (initializer *eventHandlerInitializer) forJobResource(informer k8scache.SharedIndexInformer) {
	_, err := informer.AddEventHandler(k8scache.ResourceEventHandlerFuncs{
		AddFunc:    initializer.onResourceAdded,
		UpdateFunc: initializer.onResourceUpdated,
		DeleteFunc: initializer.onResourceDeleted,
	})
	if err != nil {
		zap.S().Panic(err)
	}
	initializer.sharedInformers = append(initializer.sharedInformers, informer)
	controller.AddCacheSyncFunc(informer.HasSynced)
}

func (initializer *eventHandlerInitializer) forPod(informer k8scache.SharedIndexInformer) {
	_, err := informer.AddEventHandler(k8scache.ResourceEventHandlerFuncs{
		AddFunc:    initializer.onPodAdded,
		UpdateFunc: initializer.onPodUpdated,
		DeleteFunc: initializer.onPodDeleted,
	})
	if err != nil {
		zap.S().Panic(err)
	}
	initializer.sharedInformers = append(initializer.sharedInformers, informer)
	controller.AddCacheSyncFunc(informer.HasSynced)
}

func (initializer *eventHandlerInitializer) init() {
	// aibrix
	initializer.forJobResource(
		controller.GetInformerFactories().AIBrix().Orchestration().V1alpha1().RayClusterFleets().Informer(),
	)
	initializer.forJobResource(
		controller.GetInformerFactories().AIBrix().Orchestration().V1alpha1().StormServices().Informer(),
	)

	// kubeflow
	initializer.forJobResource(controller.GetInformerFactories().Kubeflow().Kubeflow().V1().TFJobs().Informer())
	initializer.forJobResource(controller.GetInformerFactories().Kubeflow().Kubeflow().V1().MPIJobs().Informer())
	initializer.forJobResource(controller.GetInformerFactories().Kubeflow().Kubeflow().V1().PyTorchJobs().Informer())

	// kubernetes
	initializer.forJobResource(controller.GetInformerFactories().Kubernetes().Apps().V1().Deployments().Informer())
	initializer.forJobResource(controller.GetInformerFactories().Kubernetes().Core().V1().Secrets().Informer())
	initializer.forJobResource(controller.GetInformerFactories().Kubernetes().Core().V1().ConfigMaps().Informer())
	initializer.forJobResource(controller.GetInformerFactories().Kubernetes().Core().V1().Services().Informer())
	initializer.forJobResource(controller.GetInformerFactories().Kubernetes().Batch().V1().Jobs().Informer())

	// gateway
	initializer.forJobResource(controller.GetInformerFactories().Gateway().Gateway().V1().HTTPRoutes().Informer())

	// pod
	initializer.forPod(controller.GetInformerFactories().Kubernetes().Core().V1().Pods().Informer())
}

func (initializer *eventHandlerInitializer) runInformers(stopCh <-chan struct{}) {
	for _, informer := range initializer.sharedInformers {
		go informer.Run(stopCh)
	}
}

func (initializer *eventHandlerInitializer) onResourceAdded(obj interface{}) {
	metaObj, ok := obj.(k8smeta.Object)
	if !ok {
		zap.S().Errorf("onResourceAdded: obj is not k8smeta.Object")
		return
	}

	zap.S().Infof("onResourceAdded: %s added", metaObj.GetName())

	jobID, err := resource.Resolver.ResolveJobID(metaObj)
	if err != nil {
		zap.S().Errorf("onResourceAdded failed: ResolveJobID failed: %v", err)
		return
	}

	job := cache.GetJob(jobID)

	if job == nil {
		zap.S().Errorf("onResourceAdded: job %v not found in cache", jobID)
		return
	}

	initializer.controller.PostHandleResourceEvent(&ResourceEvent{
		Type:        ResourceEventAdded,
		Job:         job,
		Resource:    metaObj,
		OldResource: nil,
	})
}

// 1. checkt starting job started
// 2. update job replica status
func (initializer *eventHandlerInitializer) onResourceUpdated(oldObj, newObj interface{}) {
	newMetaObj, ok := newObj.(k8smeta.Object)
	if !ok {
		zap.S().Errorf("onResourceUpdated: newObj is not k8smeta.Object")
		return
	}

	zap.S().Infof("onResourceUpdated: %s updated", newMetaObj.GetName())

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

	initializer.controller.PostHandleResourceEvent(&ResourceEvent{
		Type:        ResourceEventUpdated,
		Job:         job,
		Resource:    newMetaObj,
		OldResource: oldMetaObj,
	})
}

func (initializer *eventHandlerInitializer) onResourceDeleted(obj interface{}) {
	var job *domain.Job
	var err error
	if job, err = initializer.getJob(obj); err != nil {
		zap.S().Errorf("onResourceDeleted failed: %v", err)
		return
	}

	initializer.controller.PostHandleResourceEvent(&ResourceEvent{
		Type:     ResourceEventDeleted,
		Job:      job,
		Resource: obj.(k8smeta.Object),
	})
}

func (initializer *eventHandlerInitializer) onPodAdded(obj interface{}) {
	var job *domain.Job
	var err error
	if job, err = initializer.getPseudoJob(obj); err != nil {
		zap.S().Errorf("onPodAdded failed: %v", err)
		return
	}

	initializer.controller.PostHandleResourceEvent(&ResourceEvent{
		Type:     ResourceEventPodAdded,
		Job:      job,
		Resource: obj.(k8smeta.Object),
	})
}

func (initializer *eventHandlerInitializer) onPodUpdated(oldObj, newObj interface{}) {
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
	if job, err = initializer.getPseudoJob(newObj); err != nil {
		zap.S().Errorf("onPodUpdated failed: %v", err)
		return
	}

	initializer.controller.PostHandleResourceEvent(&ResourceEvent{
		Type:        ResourceEventPodUpdated,
		Job:         job,
		Resource:    newMetaObj,
		OldResource: oldMetaObj,
	})
}

func (initializer *eventHandlerInitializer) onPodDeleted(obj interface{}) {
	var job *domain.Job
	var err error
	if job, err = initializer.getPseudoJob(obj); err != nil {
		zap.S().Errorf("onPodDeleted failed: %v", err)
		return
	}

	initializer.controller.PostHandleResourceEvent(&ResourceEvent{
		Type:     ResourceEventPodDeleted,
		Job:      job,
		Resource: obj.(k8smeta.Object),
	})
}

// getPseudoJob 获取伪造的任务
// 用于PodDeleted等事件，此类事件发生时任务可能已经被删除
func (initializer *eventHandlerInitializer) getPseudoJob(obj interface{}) (*domain.Job, error) {
	metaObj, ok := obj.(k8smeta.Object)
	if !ok {
		return nil, errors.New("obj is not k8smeta.Object")
	}

	jobID, err := resource.Resolver.ResolveJobID(metaObj)
	if err != nil {
		return nil, errors.Errorf("ResolveJobID failed: %v", err)
	}

	job := &domain.Job{
		BaseModel: types.BaseModel{
			ID: jobID,
		},
	}

	return job, nil
}

func (initializer *eventHandlerInitializer) getJob(obj interface{}) (*domain.Job, error) {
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
