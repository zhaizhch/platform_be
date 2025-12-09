package resource

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	batch "k8s.io/api/batch/v1"
	core "k8s.io/api/core/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	typedv1 "k8s.io/client-go/kubernetes/typed/batch/v1"
	listersv1 "k8s.io/client-go/listers/batch/v1"
)

type (
	jobRepo struct {
		Resources typedv1.JobInterface
		Lister    listersv1.JobLister
	}

	jobResolver struct{}
)

// Resolve implements concreteResourceResolver.
func (j *jobResolver) Resolve(resource k8smeta.Object) domain.JobStatus {
	obj := resource.(*batch.Job)
	if obj.Status.Ready != nil {
		if *(obj.Status.Ready) >= 1 {
			return domain.JobStatus{
				State: domain.JobStateRunning,
			}
		}
	}
	for i := range obj.Status.Conditions {
		cond := obj.Status.Conditions[i]
		// 根据k8s官方文档，当任务失败时，存在一个cond的类型为JobFailed，status为True
		// 其他判断逻辑类似
		if cond.Type == batch.JobFailed && cond.Status == core.ConditionTrue {
			return domain.JobStatus{
				State:        domain.JobStateFailed,
				StateReason:  cond.Reason,
				StateMessage: cond.Message,
			}
		}
		if cond.Type == batch.JobComplete && cond.Status == core.ConditionTrue {
			return domain.JobStatus{
				State:        domain.JobStateSucceeded,
				StateReason:  cond.Reason,
				StateMessage: cond.Message,
			}
		}
	}
	return domain.JobStatus{
		State: domain.JobStateUnknown,
	}
}

func newJobRepo(client kubernetes.Interface, factory informers.SharedInformerFactory) concreteResourceRepoInterface {
	return &jobRepo{
		Resources: client.BatchV1().Jobs(namespace),
		Lister:    factory.Batch().V1().Jobs().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *jobRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	batchJob := resource.(*batch.Job)
	batchJob.Labels = addJobLabels(job, batchJob.Labels)
	batchJob.Spec.Template.Labels = addJobLabels(job, batchJob.Spec.Template.Labels)
	_, err = p.Resources.Create(ctx, batchJob, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *jobRepo) Delete(ctx context.Context, resource k8smeta.Object, options *k8smeta.DeleteOptions) (err error) {
	// batch.job的删除策略默认好像是orphan，改成background
	propagation := k8smeta.DeletePropagationBackground
	options.PropagationPolicy = &propagation
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *jobRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.Jobs(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *jobRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *jobRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	batchJob := resource.(*batch.Job)
	batchJob.Labels = addJobLabels(job, batchJob.Labels)
	batchJob.Spec.Template.Labels = addJobLabels(job, batchJob.Spec.Template.Labels)
	_, err = p.Resources.Update(ctx, batchJob, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(jobRepo)

var _ crucialResourceResolver = new(jobResolver)
