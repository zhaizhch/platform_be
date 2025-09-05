package adapter

import "gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

// MultiNodeBuilder implements ServingTaskBuilder for multi-node deployments.
type MultiNodeBuilder struct{}

// BuildObjects creates all k8s objects needed for a multi-node serving task.
func (a *MultiNodeBuilder) BuildObjects(ctx *ServingContext) ([]domain.WrappedK8sObject, error) {
	// TODO: implement Ray/MPI style CRDs
	_ = ctx
	return []domain.WrappedK8sObject{}, nil
}
