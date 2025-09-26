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

func resolvePodStatus(pod *core.Pod) domain.PodStatus {
	// 终止中
	if pod.DeletionTimestamp != nil {
		return domain.PodStatus{
			State: domain.PodStateTerminating,
		}
	}

	// 已成功和已失败
	switch pod.Status.Phase {
	case core.PodSucceeded:
		return domain.PodStatus{
			State:       domain.PodStateSuccess,
			StateReason: pod.Status.Reason,
		}
	case core.PodFailed:
		return domain.PodStatus{
			State:       domain.PodStateFailed,
			StateReason: pod.Status.Reason,
		}
	}

	// ContainerCreating 和 ImagePullBackOff
	statuses := pod.Status.ContainerStatuses
	for i := range statuses {
		if statuses[i].State.Waiting != nil {
			if statuses[i].State.Waiting.Reason == "ContainerCreating" {
				return domain.PodStatus{
					State: domain.PodStateContainerCreating,
				}
			}
			if statuses[i].State.Waiting.Reason == "ImagePullBackOff" {
				return domain.PodStatus{
					State: domain.PodStateImagePullBackOff,
				}
			}
		}
	}

	// Pending, Starting and Available
	switch pod.Status.Phase {
	case core.PodPending:
		return domain.PodStatus{
			State: domain.PodStatePending,
		}
	case core.PodRunning:
		for _, cond := range pod.Status.Conditions {
			if cond.Type == core.ContainersReady || cond.Type == core.PodReady {
				if cond.Status == core.ConditionTrue {
					return domain.PodStatus{
						State: domain.PodStateAvailable,
					}
				}
			}
		}
		return domain.PodStatus{
			State: domain.PodStateStarting,
		}
	default:
		return domain.PodStatus{
			State: domain.PodStateUnknown,
		}
	}
}
