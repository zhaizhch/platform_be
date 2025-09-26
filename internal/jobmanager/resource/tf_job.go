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
	tfJobRepo struct {
		Resources kubeflowv1.TFJobInterface
		Lister    listersv1.TFJobLister
	}

	tfJobResolver struct{}
)

// Resolve implements concreteResourceResolver.
func (t *tfJobResolver) Resolve(resource k8smeta.Object) domain.JobStatus {
	obj := resource.(*kubeflow.TFJob)
	return resolveKubeflowJobStatus(obj.Status)
}

func newTFJobRepo(client client.Interface, factory factory.SharedInformerFactory) concreteResourceRepoInterface {
	return &tfJobRepo{
		Resources: client.KubeflowV1().TFJobs(namespace),
		Lister:    factory.Kubeflow().V1().TFJobs().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *tfJobRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	tfJob := resource.(*kubeflow.TFJob)
	tfJob.Labels = addJobLabels(job, tfJob.Labels)
	for _, replicaSpec := range tfJob.Spec.TFReplicaSpecs {
		if replicaSpec == nil {
			continue
		}
		replicaSpec.Template.Labels = addJobLabels(job, replicaSpec.Template.Labels)
	}
	_, err = p.Resources.Create(ctx, tfJob, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *tfJobRepo) Delete(ctx context.Context, resource k8smeta.Object, options *k8smeta.DeleteOptions) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *tfJobRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.TFJobs(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *tfJobRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *tfJobRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	tfJob := resource.(*kubeflow.TFJob)
	tfJob.Labels = addJobLabels(job, tfJob.Labels)
	for _, replicaSpec := range tfJob.Spec.TFReplicaSpecs {
		if replicaSpec == nil {
			continue
		}
		replicaSpec.Template.Labels = addJobLabels(job, replicaSpec.Template.Labels)
	}
	_, err = p.Resources.Update(ctx, tfJob, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(tfJobRepo)

var _ crucialResourceResolver = new(tfJobResolver)
