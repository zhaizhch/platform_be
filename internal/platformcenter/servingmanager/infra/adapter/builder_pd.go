package adapter

import "gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

// PDSeparationBuilder implements ServingTaskBuilder for prefill/decoder separated deployments.
type PDSeparationBuilder struct{}

// BuildObjects creates all k8s objects needed for a P/D separated serving task.
func (a *PDSeparationBuilder) BuildObjects(ctx *ServingContext) ([]domain.WrappedK8sObject, error) {
	// TODO: implement P/D separated workloads
	_ = ctx
	return []domain.WrappedK8sObject{}, nil
}
