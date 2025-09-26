package resource

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	apps "k8s.io/api/apps/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	typedv1 "k8s.io/client-go/kubernetes/typed/apps/v1"
	listersv1 "k8s.io/client-go/listers/apps/v1"
)

type (
	deploymentRepo struct {
		Resources typedv1.DeploymentInterface
		Lister    listersv1.DeploymentLister
	}
	deploymentResolver struct{}
)

// Resolve implements concreteResourceResolver.
func (d *deploymentResolver) Resolve(resource k8smeta.Object) domain.JobStatus {
	obj := resource.(*apps.Deployment)
	if obj.Status.ReadyReplicas >= 1 {
		return domain.JobStatus{
			State:         domain.JobStateRunning,
			ReadyReplicas: obj.Status.ReadyReplicas,
		}
	}
	return domain.JobStatus{
		State:         domain.JobStateUnknown,
		ReadyReplicas: obj.Status.ReadyReplicas,
	}
}

func newDeploymentRepo(
	client kubernetes.Interface,
	factory informers.SharedInformerFactory,
) concreteResourceRepoInterface {
	return &deploymentRepo{
		Resources: client.AppsV1().Deployments(namespace),
		Lister:    factory.Apps().V1().Deployments().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *deploymentRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	deployment := resource.(*apps.Deployment)
	deployment.Labels = addJobLabels(job, deployment.Labels)
	deployment.Spec.Template.Labels = addJobLabels(job, deployment.Spec.Template.Labels)
	_, err = p.Resources.Create(ctx, deployment, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *deploymentRepo) Delete(
	ctx context.Context,
	resource k8smeta.Object,
	options *k8smeta.DeleteOptions,
) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *deploymentRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.Deployments(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *deploymentRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *deploymentRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	deployment := resource.(*apps.Deployment)
	deployment.Labels = addJobLabels(job, deployment.Labels)
	deployment.Spec.Template.Labels = addJobLabels(job, deployment.Spec.Template.Labels)
	_, err = p.Resources.Update(ctx, deployment, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(deploymentRepo)

var _ crucialResourceResolver = new(deploymentResolver)
