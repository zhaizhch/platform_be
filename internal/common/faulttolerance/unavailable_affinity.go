// Package faulttolerance applies Kubernetes node affinity and Pod labels for
// platform fault-tolerance scheduling (unavailable-node signals, auto-fault-tolerance markers).
package faulttolerance

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"

	corev1 "k8s.io/api/core/v1"
)

// MergeUnavailableLabelHardAffinity merges required node affinity MatchExpressions on NodeFaultLabel.
// Callers must pass a non-nil *corev1.Affinity (typically the Pod's spec.Affinity after ensuring it is allocated).
// gpuWorkload is decided by the workload module (e.g. ServingContext.RequestsAccelerator, or types.PodSpecRequestsAccelerator).
//
// Rules:
//   - Non-GPU: exclude NodeFaultLabel value NodeFaultValueNode (full node fault).
//   - GPU: exclude both NodeFaultValueNode and NodeFaultValueGPU.
//
// Idempotent for expressions it manages: existing MatchExpressions with Key==NodeFaultLabel are removed first,
// then the appropriate NotIn rule is appended. Other MatchExpressions are preserved.
func MergeUnavailableLabelHardAffinity(affinity *corev1.Affinity, gpuWorkload bool) {
	if affinity == nil {
		return
	}
	if affinity.NodeAffinity == nil {
		affinity.NodeAffinity = &corev1.NodeAffinity{}
	}
	na := affinity.NodeAffinity
	if na.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		na.RequiredDuringSchedulingIgnoredDuringExecution = &corev1.NodeSelector{}
	}
	ns := na.RequiredDuringSchedulingIgnoredDuringExecution
	if len(ns.NodeSelectorTerms) == 0 {
		ns.NodeSelectorTerms = append(ns.NodeSelectorTerms, corev1.NodeSelectorTerm{})
	}
	values := []string{types.NodeFaultValueNode}
	if gpuWorkload {
		values = append(values, types.NodeFaultValueGPU)
	}
	for i := range ns.NodeSelectorTerms {
		term := &ns.NodeSelectorTerms[i]
		term.MatchExpressions = stripUnavailableLabelRequirements(term.MatchExpressions)
		term.MatchExpressions = append(term.MatchExpressions,
			corev1.NodeSelectorRequirement{
				Key:      types.NodeFaultLabel,
				Operator: corev1.NodeSelectorOpNotIn,
				Values:   values,
			},
		)
	}
}

// stripUnavailableLabelRequirements removes MatchExpressions targeting NodeFaultLabel for idempotent rewrites.
func stripUnavailableLabelRequirements(exprs []corev1.NodeSelectorRequirement) []corev1.NodeSelectorRequirement {
	if len(exprs) == 0 {
		return exprs
	}
	out := exprs[:0]
	for _, e := range exprs {
		if e.Key == types.NodeFaultLabel {
			continue
		}
		out = append(out, e)
	}
	return out
}
