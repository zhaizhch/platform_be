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
	stormServiceRepo struct {
		Resources clientv1.StormServiceInterface

		Lister listersv1.StormServiceLister
	}

	stormServiceResolver struct{}
)

// Resolve implements concreteResourceResolver.
func (r *stormServiceResolver) Resolve(resource k8smeta.Object) domain.JobStatus {
	obj := resource.(*api.StormService)
	replicaStatus := r.resolveReplicaStatus(&obj.Status)
	if obj.Status.ReadyReplicas >= 1 {
		return domain.JobStatus{
			State:         domain.JobStateRunning,
			ReadyReplicas: obj.Status.ReadyReplicas,
			ReplicaStatus: replicaStatus,
		}
	}
	return domain.JobStatus{
		State:         domain.JobStateUnknown,
		ReadyReplicas: obj.Status.ReadyReplicas,
		ReplicaStatus: replicaStatus,
	}
}

func (r *stormServiceResolver) resolveReplicaStatus(status *api.StormServiceStatus) types.ReplicaStatus {
	output := types.ReplicaStatus{}
	if len(status.RoleStatuses) == 0 {
		return output
	}
	output.RoleStatuses = make([]types.RoleStatus, len(status.RoleStatuses))
	for i := range status.RoleStatuses {
		output.RoleStatuses[i] = types.RoleStatus{
			Name:          status.RoleStatuses[i].Name,
			ReadyReplicas: status.RoleStatuses[i].ReadyReplicas,
		}
	}
	return output
}

func newStormServiceRepo(
	client client.Interface,
	factory factory.SharedInformerFactory,
) concreteResourceRepoInterface {
	return &stormServiceRepo{
		Resources: client.OrchestrationV1alpha1().StormServices(namespace),
		Lister:    factory.Orchestration().V1alpha1().StormServices().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *stormServiceRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	fleet := resource.(*api.StormService)
	fleet = p.addJobLabels(job, fleet)
	_, err = p.Resources.Create(ctx, fleet, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *stormServiceRepo) Delete(
	ctx context.Context,
	resource k8smeta.Object,
	options *k8smeta.DeleteOptions,
) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *stormServiceRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.StormServices(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *stormServiceRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *stormServiceRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	svc := resource.(*api.StormService)
	svc = p.addJobLabels(job, svc)
	_, err = p.Resources.Update(ctx, svc, k8smeta.UpdateOptions{})
	return err
}

func (p *stormServiceRepo) addJobLabels(job *domain.Job, svc *api.StormService) *api.StormService {
	svc.Labels = addJobLabels(job, svc.Labels)
	svc.Spec.Template.Labels = addJobLabels(job, svc.Spec.Template.Labels)
	roleSetTemplate := svc.Spec.Template
	roleSetTemplate.Labels = addJobLabels(job, roleSetTemplate.Labels)

	for i := range roleSetTemplate.Spec.Roles {
		roleSpec := roleSetTemplate.Spec.Roles[i]
		roleSpec.Template.Labels = addJobLabels(job, roleSpec.Template.Labels)
	}
	return svc
}

var _ concreteResourceRepoInterface = new(stormServiceRepo)

var _ crucialResourceResolver = new(stormServiceResolver)
