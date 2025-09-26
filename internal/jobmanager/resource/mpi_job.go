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
	core "k8s.io/api/core/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type (
	mpiJobRepo struct {
		Resources kubeflowv1.MPIJobInterface
		Lister    listersv1.MPIJobLister
	}
	mpiJobResolver struct{}
)

// Resolve implements concreteResourceResolver.
func (m *mpiJobResolver) Resolve(resource k8smeta.Object) domain.JobStatus {
	obj := resource.(*kubeflow.MPIJob)
	return resolveKubeflowJobStatus(obj.Status)
}

func resolveKubeflowJobStatus(status kubeflow.JobStatus) domain.JobStatus {
	for i := range status.Conditions {
		cond := status.Conditions[i]
		if cond.Type == kubeflow.JobFailed && cond.Status == core.ConditionTrue {
			return domain.JobStatus{
				State:        domain.JobStateFailed,
				StateReason:  cond.Reason,
				StateMessage: cond.Message,
			}
		}
		if cond.Type == kubeflow.JobSucceeded && cond.Status == core.ConditionTrue {
			return domain.JobStatus{
				State:        domain.JobStateSucceeded,
				StateReason:  cond.Reason,
				StateMessage: cond.Message,
			}
		}
		if cond.Type == kubeflow.JobRunning && cond.Status == core.ConditionTrue {
			return domain.JobStatus{
				State:        domain.JobStateRunning,
				StateReason:  cond.Reason,
				StateMessage: cond.Message,
			}
		}

	}
	return domain.JobStatus{
		State: domain.JobStateUnknown,
	}
}

func newMPIJobRepo(client client.Interface, factory factory.SharedInformerFactory) concreteResourceRepoInterface {
	return &mpiJobRepo{
		Resources: client.KubeflowV1().MPIJobs(namespace),
		Lister:    factory.Kubeflow().V1().MPIJobs().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *mpiJobRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	mpiJob := resource.(*kubeflow.MPIJob)
	mpiJob.Labels = addJobLabels(job, mpiJob.Labels)
	for _, replicaSpec := range mpiJob.Spec.MPIReplicaSpecs {
		if replicaSpec == nil {
			continue
		}
		replicaSpec.Template.Labels = addJobLabels(job, replicaSpec.Template.Labels)
	}
	_, err = p.Resources.Create(ctx, mpiJob, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *mpiJobRepo) Delete(ctx context.Context, resource k8smeta.Object, options *k8smeta.DeleteOptions) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *mpiJobRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.MPIJobs(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *mpiJobRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *mpiJobRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	mpiJob := resource.(*kubeflow.MPIJob)
	mpiJob.Labels = addJobLabels(job, mpiJob.Labels)
	for _, replicaSpec := range mpiJob.Spec.MPIReplicaSpecs {
		if replicaSpec == nil {
			continue
		}
		replicaSpec.Template.Labels = addJobLabels(job, replicaSpec.Template.Labels)
	}
	_, err = p.Resources.Update(ctx, mpiJob, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(mpiJobRepo)

var _ crucialResourceResolver = new(mpiJobResolver)
