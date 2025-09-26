//nolint:dupl // k8s resource repos
package resource

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	core "k8s.io/api/core/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	typedv1 "k8s.io/client-go/kubernetes/typed/core/v1"
	listersv1 "k8s.io/client-go/listers/core/v1"
)

type (
	serviceRepo struct {
		Resources typedv1.ServiceInterface
		Lister    listersv1.ServiceLister
	}
)

func newServiceRepo(
	client kubernetes.Interface,
	factory informers.SharedInformerFactory,
) concreteResourceRepoInterface {
	return &serviceRepo{
		Resources: client.CoreV1().Services(namespace),
		Lister:    factory.Core().V1().Services().Lister(),
	}
}

// Create implements JobResourceRepo.
func (p *serviceRepo) Create(ctx context.Context, resource k8smeta.Object) (err error) {
	_, err = p.Resources.Create(ctx, resource.(*core.Service), k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (p *serviceRepo) Delete(ctx context.Context, resource k8smeta.Object, options *k8smeta.DeleteOptions) (err error) {
	return p.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (p *serviceRepo) Get(name string) (resource k8smeta.Object, err error) {
	return p.Lister.Services(namespace).Get(name)
}

// List implements JobResourceRepo.
func (p *serviceRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(p.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (p *serviceRepo) Update(ctx context.Context, resource k8smeta.Object) (err error) {
	_, err = p.Resources.Update(ctx, resource.(*core.Service), k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(serviceRepo)
