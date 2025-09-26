package resource

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	api "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
	client "github.com/vllm-project/aibrix/pkg/client/clientset/versioned"
	clientv1 "github.com/vllm-project/aibrix/pkg/client/clientset/versioned/typed/orchestration/v1alpha1"
	factory "github.com/vllm-project/aibrix/pkg/client/informers/externalversions"
	listersv1 "github.com/vllm-project/aibrix/pkg/client/listers/orchestration/v1alpha1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type (
	rayClusterFleetRepo struct {
		Resources clientv1.RayClusterFleetInterface

		Lister listersv1.RayClusterFleetLister
	}

	rayClusterFleetResolver struct{}
)

// Resolve implements concreteResourceResolver.
func (r *rayClusterFleetResolver) Resolve(resource k8smeta.Object) domain.JobStatus {
	obj := resource.(*api.RayClusterFleet)
	if obj.Status.ReadyReplicas >= 1 {
		return domain.JobStatus{
			State:         domain.JobStateRunning,
			ReadyReplicas: obj.Status.ReadyReplicas,
		}
	}
	return domain.JobStatus{
		State:         domain.JobStateRunning,
		ReadyReplicas: obj.Status.ReadyReplicas,
	}
}

func newRayClusterFleetRepo(
	client client.Interface,
	factory factory.SharedInformerFactory,
) concreteResourceRepoInterface {
	return &rayClusterFleetRepo{
		Resources: client.OrchestrationV1alpha1().RayClusterFleets(namespace),
		Lister:    factory.Orchestration().V1alpha1().RayClusterFleets().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *rayClusterFleetRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	fleet := resource.(*api.RayClusterFleet)
	fleet = p.addJobLabels(job, fleet)
	_, err = p.Resources.Create(ctx, fleet, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *rayClusterFleetRepo) Delete(
	ctx context.Context,
	resource k8smeta.Object,
	options *k8smeta.DeleteOptions,
) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *rayClusterFleetRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.RayClusterFleets(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *rayClusterFleetRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *rayClusterFleetRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	fleet := resource.(*api.RayClusterFleet)
	fleet = p.addJobLabels(job, fleet)
	_, err = p.Resources.Update(ctx, fleet, k8smeta.UpdateOptions{})
	return err
}

func (p *rayClusterFleetRepo) addJobLabels(job *domain.Job, fleet *api.RayClusterFleet) *api.RayClusterFleet {
	fleet.Labels = addJobLabels(job, fleet.Labels)
	fleet.Spec.Template.Labels = addJobLabels(job, fleet.Spec.Template.Labels)
	rayClusterSpec := fleet.Spec.Template.Spec
	rayClusterSpec.HeadGroupSpec.Template.Labels = addJobLabels(job, rayClusterSpec.HeadGroupSpec.Template.Labels)
	for i := range rayClusterSpec.WorkerGroupSpecs {
		workerSpec := rayClusterSpec.WorkerGroupSpecs[i]
		workerSpec.Template.Labels = addJobLabels(job, workerSpec.Template.Labels)
	}
	return fleet
}

var _ concreteResourceRepoInterface = new(rayClusterFleetRepo)

var _ crucialResourceResolver = new(rayClusterFleetResolver)
