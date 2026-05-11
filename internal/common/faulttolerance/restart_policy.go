package faulttolerance

import kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"

// ApplyRestartPolicyForFaultTolerance sets ReplicaSpec.RestartPolicy when
// automated fault tolerance is enabled: OnFailure for training workloads, Always for
// non-training (e.g. offline batch infer). When disabled, leaves RestartPolicy unchanged
// (template default, typically Never).
func ApplyRestartPolicyForFaultTolerance(
	replica *kubeflowv1.ReplicaSpec,
	enableAutoFaultTolerance bool,
	isTrainingWorkload bool,
) {
	if replica == nil || !enableAutoFaultTolerance {
		return
	}
	if isTrainingWorkload {
		replica.RestartPolicy = kubeflowv1.RestartPolicyOnFailure
		return
	}
	replica.RestartPolicy = kubeflowv1.RestartPolicyAlways
}
