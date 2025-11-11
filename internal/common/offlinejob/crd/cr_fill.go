// Package crd provides CRD related functions
package crd

import (
	"fmt"
	"strconv"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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

// BuildMetadata builds metadata for batch jobs
func BuildMetadata(header *pbcommon.Header,
	metadata *metav1.ObjectMeta,
	namespace string,
	jobID string,
	runtimeType string,
	framework string,
	modelSourceName string,
) *metav1.ObjectMeta {
	if header == nil {
		zap.S().Error("[Batch Job] req is nil")
		return nil
	}
	metadata.Name = fmt.Sprintf("train-%s", jobID)
	metadata.Namespace = namespace
	metadata.Labels["aipilot.bjuci.io/id"] = jobID
	metadata.Labels["aipilot.bjuci.io/project"] = header.GetContext().GetProjectId()
	metadata.Labels["aipilot.bjuci.io/user"] = strconv.FormatInt(header.GetUser().GetId(), 10)
	metadata.Labels["aipilot.bjuci.io/runtime-type"] = runtimeType
	metadata.Labels["aipilot.bjuci.io/runtime-name"] = ""
	metadata.Labels["aipilot.bjuci.io/train-framework"] = framework
	if modelSourceName != "" {
		metadata.Labels["aipilot.bjuci.io/model-source"] = modelSourceName
	}

	return metadata
}

// BuildResources 构建资源请求和限制
func BuildResources(
	jobContainer *corev1.Container,
	resources *pbcommon.ComputingResourceSpec,
	model *pbquota.PhysicalMachineModel,
) error {
	// 检查 req 是否为空
	if resources == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}

	// 设置资源请求和限制
	jobContainer.Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse(fmt.Sprintf("%dm",
				resources.GetCpuCores()*1000)),
			corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi",
				resources.GetHostMemMib()/1024)),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse(fmt.Sprintf("%dm",
				resources.GetCpuCores()*1000)),
			corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi",
				resources.GetHostMemMib()/1024)),
		},
	}

	// 如果有GPU资源，添加GPU请求和限制
	if resources.GetAcceleratorCount() > 0 {
		// 获取加速器类型，这里假设通过machine_model判断
		vendor := model.GetResourceDetail().GetVendor()
		if strings.Contains(strings.ToLower(vendor), types.AccelVendorNvidia) {
			// 假设默认的GPU资源名称
			gpuResource := corev1.ResourceName(model.GetResourceDetail().GetAcceleratorResourceName())
			jobContainer.Resources.Requests[gpuResource] = resource.MustParse(
				fmt.Sprintf("%d", resources.GetAcceleratorCount()),
			)
			jobContainer.Resources.Limits[gpuResource] = resource.MustParse(
				fmt.Sprintf("%d", resources.GetAcceleratorCount()),
			)
		} else if strings.Contains(strings.ToLower(vendor), types.AccelVendorIluvatar) {
			// iluvatar.ai/BI-V150.vCore: 100
			// iluvatar.ai/BI-V150.vMem: 128
			gpuCoreResource := corev1.ResourceName(model.GetResourceDetail().GetAcceleratorResourceName())
			jobContainer.Resources.Requests[gpuCoreResource] = resource.MustParse(fmt.Sprintf("%d",
				resources.GetAcceleratorCount()*100))
			jobContainer.Resources.Limits[gpuCoreResource] = resource.MustParse(fmt.Sprintf("%d",
				resources.GetAcceleratorCount()*100))

			// 添加显存资源（假设默认值）
			gpuMemResource := corev1.ResourceName(model.GetResourceDetail().GetDeviceMemResourceName())
			jobContainer.Resources.Requests[gpuMemResource] = resource.MustParse(fmt.Sprintf("%d",
				int64(resources.GetAcceleratorCount())*model.GetResourceDetail().GetDeviceMemUnitMib()))
			jobContainer.Resources.Limits[gpuMemResource] = resource.MustParse(fmt.Sprintf("%d",
				int64(resources.GetAcceleratorCount())*model.GetResourceDetail().GetDeviceMemUnitMib()))
		}
	}

	return nil
}

// BuildAffinity 构建亲和性
// TODO 需要按机型标签进行约束
func BuildAffinity(affinity **corev1.Affinity, taskID string) error {
	// 检查 taskID 是否为空
	if taskID == "" {
		zap.S().Error("[Kubeflow Template] train is nil")
		return fmt.Errorf("trainDetail is nil")
	}

	// 亲和性设置
	*affinity = &corev1.Affinity{
		PodAffinity: &corev1.PodAffinity{
			PreferredDuringSchedulingIgnoredDuringExecution: []corev1.WeightedPodAffinityTerm{
				{
					Weight: 100,
					PodAffinityTerm: corev1.PodAffinityTerm{
						LabelSelector: &metav1.LabelSelector{
							MatchExpressions: []metav1.LabelSelectorRequirement{
								{
									Key:      "aipilot.bjuci.io/id",
									Operator: metav1.LabelSelectorOpIn,
									Values:   []string{taskID},
								},
							},
						},
						TopologyKey: "kubernetes.io/hostname",
					},
				},
			},
		},
	}

	return nil
}

// BuildSecurityContext 构建安全上下文
func BuildSecurityContext(securityContext **corev1.SecurityContext) {
	// 设置安全上下文
	*securityContext = &corev1.SecurityContext{
		Capabilities: &corev1.Capabilities{
			Add: []corev1.Capability{
				"IPC_LOCK",
			},
		},
	}
}
