//nolint:dupl // k8s resource repos
package resource

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	api "sigs.k8s.io/gateway-api/apis/v1"
	client "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"
	clientv1 "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned/typed/apis/v1"
	factory "sigs.k8s.io/gateway-api/pkg/client/informers/externalversions"
	listersv1 "sigs.k8s.io/gateway-api/pkg/client/listers/apis/v1"
)

type (
	httpRouteRepo struct {
		Resources clientv1.HTTPRouteInterface
		Lister    listersv1.HTTPRouteLister
	}
)

func newHTTPRouteRepo(
	client client.Interface,
	factory factory.SharedInformerFactory,
) concreteResourceRepoInterface {
	return &httpRouteRepo{
		Resources: client.GatewayV1().HTTPRoutes(namespace),
		Lister:    factory.Gateway().V1().HTTPRoutes().Lister(),
	}
}

// Create implements JobResourceRepo.
func (a *httpRouteRepo) Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	route := resource.(*api.HTTPRoute)
	route.Labels = addJobLabels(job, route.Labels)
	_, err = a.Resources.Create(ctx, route, k8smeta.CreateOptions{})
	return err
}

// Delete implements JobResourceRepo.
func (a *httpRouteRepo) Delete(
	ctx context.Context,
	resource k8smeta.Object,
	options *k8smeta.DeleteOptions,
) (err error) {
	return a.Resources.Delete(ctx, resource.GetName(), *options)
}

// Get implements JobResourceRepo.
func (a *httpRouteRepo) Get(name string) (resource k8smeta.Object, err error) {
	return a.Lister.HTTPRoutes(namespace).Get(name)
}

// List implements JobResourceRepo.
func (a *httpRouteRepo) List(jobID types.UUID) ([]k8smeta.Object, error) {
	return castResourceList(a.Lister.List(getJobIDSelection(jobID)))
}

// Update implements JobResourceRepo.
func (a *httpRouteRepo) Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error) {
	route := resource.(*api.HTTPRoute)
	route.Labels = addJobLabels(job, route.Labels)
	_, err = a.Resources.Update(ctx, route, k8smeta.UpdateOptions{})
	return err
}

var _ concreteResourceRepoInterface = new(httpRouteRepo)
