// Package crd provides CRD related functions
package crd

import (
	"fmt"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
)

// BuildRunPolicy 构建运行策略
func BuildRunPolicy(runPolicy *v1.RunPolicy, queueID string) error {
	if queueID == "" {
		return fmt.Errorf("queueID is empty")
	}

	runPolicy.SchedulingPolicy = &v1.SchedulingPolicy{
		Queue: queueID,
	}

	return nil
}
