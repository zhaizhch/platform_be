package resource

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	core "k8s.io/api/core/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	typedv1 "k8s.io/client-go/kubernetes/typed/core/v1"
	listersv1 "k8s.io/client-go/listers/core/v1"
)

type (
	podRepo struct {
		Resources typedv1.PodInterface
		Lister    listersv1.PodLister
	}
)

func newPodRepo(client kubernetes.Interface, factory informers.SharedInformerFactory) concreteResourceRepoInterface {
	return &podRepo{
		Resources: client.CoreV1().Pods(namespace),
		Lister:    factory.Core().V1().Pods().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *podRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	pod := resource.(*core.Pod)
	pod.Labels = addJobLabels(job, pod.Labels)
	_, err = p.Resources.Create(ctx, pod, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *podRepo) Delete(ctx context.Context, resource k8smeta.Object, options *k8smeta.DeleteOptions) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *podRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.Pods(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *podRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *podRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	pod := resource.(*core.Pod)
	pod.Labels = addJobLabels(job, pod.Labels)
	_, err = p.Resources.Update(ctx, pod, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(podRepo)

func resolveContainerStatuses(pod *core.Pod) (output []domain.ContainerStatus) {
	for i := range pod.Status.ContainerStatuses {
		output = append(output, domain.ContainerStatus{
			Name: pod.Status.ContainerStatuses[i].Name,
			ID:   pod.Status.ContainerStatuses[i].ContainerID,
		})
	}
	return output
}

func resolvePodStatus(pod *core.Pod) (podStatus domain.PodStatus) {
	podStatus.Containers = resolveContainerStatuses(pod)
	podStatus.StateReason = pod.Status.Reason

	// 终止中
	if pod.DeletionTimestamp != nil {
		podStatus.State = domain.PodStateTerminating
		return podStatus
	}

	// 已成功和已失败
	switch pod.Status.Phase {
	case core.PodSucceeded:
		podStatus.State = domain.PodStateSuccess
		return podStatus
	case core.PodFailed:
		podStatus.State = domain.PodStateFailed
		return podStatus
	}

	// ContainerCreating 和 ImagePullBackOff
	statuses := pod.Status.ContainerStatuses
	for i := range statuses {
		if statuses[i].State.Waiting != nil {
			if statuses[i].State.Waiting.Reason == "ContainerCreating" {
				podStatus.State = domain.PodStateContainerCreating
				return podStatus
			}
			if statuses[i].State.Waiting.Reason == "ImagePullBackOff" {
				podStatus.State = domain.PodStateImagePullBackOff
				return podStatus
			}
		}
	}

	// Pending, Starting and Available
	switch pod.Status.Phase {
	case core.PodPending:
		podStatus.State = domain.PodStatePending
		return podStatus
	case core.PodRunning:
		for _, cond := range pod.Status.Conditions {
			if cond.Type == core.ContainersReady || cond.Type == core.PodReady {
				if cond.Status == core.ConditionTrue {
					podStatus.State = domain.PodStateAvailable
					return podStatus
				}
			}
		}
		podStatus.State = domain.PodStateStarting
		return podStatus
	default:
		podStatus.State = domain.PodStateUnknown
		return podStatus
	}
}
