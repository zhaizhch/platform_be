//nolint:dupl // k8s resource repos
package resource

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	kubeflow "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	client "github.com/kubeflow/training-operator/pkg/client/clientset/versioned"
	kubeflowv1 "github.com/kubeflow/training-operator/pkg/client/clientset/versioned/typed/kubeflow.org/v1"
	factory "github.com/kubeflow/training-operator/pkg/client/informers/externalversions"
	listersv1 "github.com/kubeflow/training-operator/pkg/client/listers/kubeflow.org/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type (
	pyTorchJobRepo struct {
		Resources kubeflowv1.PyTorchJobInterface
		Lister    listersv1.PyTorchJobLister
	}

	pyTorchJobResolver struct{}
)

// Resolve implements concreteResourceResolver.
func (p *pyTorchJobResolver) Resolve(resource k8smeta.Object) domain.JobStatus {
	obj := resource.(*kubeflow.PyTorchJob)
	return resolveKubeflowJobStatus(obj.Status)
}

func newPyTorchJobRepo(client client.Interface, factory factory.SharedInformerFactory) concreteResourceRepoInterface {
	return &pyTorchJobRepo{
		Resources: client.KubeflowV1().PyTorchJobs(namespace),
		Lister:    factory.Kubeflow().V1().PyTorchJobs().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *pyTorchJobRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	pyTorchJob := resource.(*kubeflow.PyTorchJob)
	pyTorchJob.Labels = addJobLabels(job, pyTorchJob.Labels)
	for _, replicaSpec := range pyTorchJob.Spec.PyTorchReplicaSpecs {
		if replicaSpec == nil {
			continue
		}
		replicaSpec.Template.Labels = addJobLabels(job, replicaSpec.Template.Labels)
	}
	_, err = p.Resources.Create(ctx, pyTorchJob, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *pyTorchJobRepo) Delete(
	ctx context.Context,
	resource k8smeta.Object,
	options *k8smeta.DeleteOptions,
) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *pyTorchJobRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.PyTorchJobs(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *pyTorchJobRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *pyTorchJobRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	pyTorchJob := resource.(*kubeflow.PyTorchJob)
	pyTorchJob.Labels = addJobLabels(job, pyTorchJob.Labels)
	for _, replicaSpec := range pyTorchJob.Spec.PyTorchReplicaSpecs {
		if replicaSpec == nil {
			continue
		}
		replicaSpec.Template.Labels = addJobLabels(job, replicaSpec.Template.Labels)
	}
	_, err = p.Resources.Update(ctx, pyTorchJob, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(pyTorchJobRepo)

var _ crucialResourceResolver = new(pyTorchJobResolver)
