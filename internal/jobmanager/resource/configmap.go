//nolint:dupl // k8s resource repos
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
	configMapRepo struct {
		Resources typedv1.ConfigMapInterface
		Lister    listersv1.ConfigMapLister
	}
)

func newConfigMapRepo(
	client kubernetes.Interface,
	factory informers.SharedInformerFactory,
) concreteResourceRepoInterface {
	return &configMapRepo{
		Resources: client.CoreV1().ConfigMaps(namespace),
		Lister:    factory.Core().V1().ConfigMaps().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *configMapRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	configMap := resource.(*core.ConfigMap)
	configMap.Labels = addJobLabels(job, configMap.Labels)
	_, err = p.Resources.Create(ctx, configMap, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *configMapRepo) Delete(
	ctx context.Context,
	resource k8smeta.Object,
	options *k8smeta.DeleteOptions,
) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *configMapRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.ConfigMaps(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *configMapRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *configMapRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	configMap := resource.(*core.ConfigMap)
	configMap.Labels = addJobLabels(job, configMap.Labels)
	_, err = p.Resources.Update(ctx, configMap, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(configMapRepo)
