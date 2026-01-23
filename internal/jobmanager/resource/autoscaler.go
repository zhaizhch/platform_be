//nolint:dupl // k8s resource repos
package resource

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	api "github.com/vllm-project/aibrix/api/autoscaling/v1alpha1"
	client "github.com/vllm-project/aibrix/pkg/client/clientset/versioned"
	clientv1 "github.com/vllm-project/aibrix/pkg/client/clientset/versioned/typed/autoscaling/v1alpha1"
	factory "github.com/vllm-project/aibrix/pkg/client/informers/externalversions"
	listersv1 "github.com/vllm-project/aibrix/pkg/client/listers/autoscaling/v1alpha1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type (
	autoscalerRepo struct {
		Resources clientv1.PodAutoscalerInterface
		Lister    listersv1.PodAutoscalerLister
	}
)

func newAutoscalerRepo(
	client client.Interface,
	factory factory.SharedInformerFactory,
) concreteResourceRepoInterface {
	return &autoscalerRepo{
		Resources: client.AutoscalingV1alpha1().PodAutoscalers(namespace),
		Lister:    factory.Autoscaling().V1alpha1().PodAutoscalers().Lister(),
	}
}

// Create implements JobResourceRepo.
func (a *autoscalerRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	scaler := resource.(*api.PodAutoscaler)
	scaler.Labels = addJobLabels(job, scaler.Labels)
	_, err = a.Resources.Create(ctx, scaler, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (a *autoscalerRepo) Delete(
	ctx context.Context,
	resource k8smeta.Object,
	options *k8smeta.DeleteOptions,
) (err error) {
	return a.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (a *autoscalerRepo) Get(name string) (resource k8smeta.Object, err error) {
	return a.Lister.PodAutoscalers(namespace).Get(name)
}

// List implements JobResourceRepo.
func (a *autoscalerRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(a.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (a *autoscalerRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	scaler := resource.(*api.PodAutoscaler)
	scaler.Labels = addJobLabels(job, scaler.Labels)
	_, err = a.Resources.Update(ctx, scaler, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(autoscalerRepo)
