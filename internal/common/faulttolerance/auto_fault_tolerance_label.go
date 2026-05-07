// Package faulttolerance applies Kubernetes node affinity and Pod labels for
// platform fault-tolerance scheduling (unavailable-node signals, auto-fault-tolerance markers).
package faulttolerance

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"

	corev1 "k8s.io/api/core/v1"
)

// ApplyEnableAutoFaultToleranceLabel 在 Pod 模板 Labels 上设置或清除 EnableAutoFaultToleranceLabel。
// 开启时取值为 NodeFaultLabelValueTrue，供容错模块按 Pod 筛选；默认关闭时不写入该 label。
func ApplyEnableAutoFaultToleranceLabel(template *corev1.PodTemplateSpec, enabled bool) {
	if template == nil {
		return
	}
	if template.Labels == nil {
		template.Labels = make(map[string]string)
	}
	if enabled {
		template.Labels[types.EnableAutoFaultToleranceLabel] = types.NodeFaultLabelValueTrue
	} else {
		delete(template.Labels, types.EnableAutoFaultToleranceLabel)
	}
}
