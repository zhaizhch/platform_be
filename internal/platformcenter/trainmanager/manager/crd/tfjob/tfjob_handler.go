package tfjob

import (
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	crdCommnon "gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// buildMetadata builds metadata for TFJob
func buildMetadata(req *pb.CreateTrainingsTaskRequest,
	metadata *metav1.ObjectMeta,
	namespace string,
	trainDetail *entity.TrainDetailEntity,
) *metav1.ObjectMeta {
	sourceName := ""
	if len(trainDetail.TrainResults.ModelRevisions) > 0 {
		sourceName = trainDetail.TrainResults.ModelRevisions[0].SourceName
	}

	return crdCommnon.BuildMetadata(req.GetHeader(), metadata, namespace, trainDetail.TrainID.String(),
		string(types.WorkloadTypeTraining), trainDetail.TrainFramework, sourceName)
}

// buildModelAndDatasets mounts model and dataset volumes
func buildModelAndDatasets(jobVolumes *[]corev1.Volume, jobVolumesMounts *[]corev1.VolumeMount,
	req *pb.CreateTrainingsTaskRequest, root, simntpath, pvcName string, trainDetail *entity.TrainDetailEntity,
) error {
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}
	if len(req.GetTrainDatasets().GetDatasets()) == 0 {
		zap.S().Error("[Kubeflow Template] req.DatasetPVC is empty")
		return fmt.Errorf("req.DatasetPVC is empty")
	}

	// Add model volumes - support multiple models or no models (optional)
	modelVolumes, modelVolumeMounts, err := crd.BuildModelVolumesAndMounts(trainDetail)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build model volumes", zap.Error(err))
		return fmt.Errorf("failed to build model volumes: %w", err)
	}
	*jobVolumes = append(*jobVolumes, modelVolumes...)
	*jobVolumesMounts = append(*jobVolumesMounts, modelVolumeMounts...)

	// Add model result volume
	modelResultVolume, modelResultVolumeMount, err := crd.BuildModelResultVolumeAndMount(
		trainDetail,
		root,
		pvcName,
	)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build model result volume", zap.Error(err))
		return fmt.Errorf("failed to build model result volume: %w", err)
	}
	if modelResultVolume != nil && modelResultVolumeMount != nil {
		*jobVolumes = append(*jobVolumes, *modelResultVolume)
		*jobVolumesMounts = append(*jobVolumesMounts, *modelResultVolumeMount)
	}

	// Add datasets volume
	_, _, err = crd.BuildDatasetsVolumeAndMount(jobVolumes, jobVolumesMounts, trainDetail)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build datasets volume", zap.Error(err))
		return fmt.Errorf("failed to build datasets volume: %w", err)
	}

	// Add metrics secret
	secretVolumes, secretVolumesMounts, err := crd.BuildMetricsVolumeAndMount(trainDetail, simntpath)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build metrics secret", zap.Error(err))
		return fmt.Errorf("failed to build metrics secret: %w", err)
	}
	if secretVolumes != nil && secretVolumesMounts != nil {
		*jobVolumes = append(*jobVolumes, *secretVolumes)
		*jobVolumesMounts = append(*jobVolumesMounts, *secretVolumesMounts)
	}

	return nil
}

// buildContainers modifies container image
func buildContainers(jobContainer *corev1.Container, trainDetail *entity.TrainDetailEntity) error {
	return crd.BuildContainers(jobContainer, trainDetail)
}

// buildJobParamsEnvVars 构建任务参数环境变量
func buildJobParamsEnvVars(
	trainDetail *entity.TrainDetailEntity,
	role string,
) ([]corev1.EnvVar, error) {
	return crd.BuildJobParamsEnvVars(trainDetail, role)
}

// buildConfigEnvVars 构建配置相关环境变量
func buildConfigEnvVars(trainConfig *config.TrainConfig) []corev1.EnvVar {
	return crd.BuildConfigEnvVars(trainConfig)
}

// buildEnv sets environment variables
func buildEnv(
	jobContainer *corev1.Container,
	req *pb.CreateTrainingsTaskRequest,
	role string,
	trainConfig *config.TrainConfig,
	trainDetail *entity.TrainDetailEntity,
) error {
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}

	// 添加任务参数环境变量
	jobParamsEnvVars, err := buildJobParamsEnvVars(trainDetail, role)
	if err != nil {
		return err
	}
	jobContainer.Env = append(jobContainer.Env, jobParamsEnvVars...)

	// 添加配置环境变量
	jobContainer.Env = append(jobContainer.Env, buildConfigEnvVars(trainConfig)...)

	// 添加DL_WORK_DIR环境变量
	crd.AddDLWorkDirEnvVar(jobContainer, req.GetHeader().GetUser().GetUsername(), trainDetail.TrainID.String())

	return nil
}

// buildResources 构建资源请求和限制
func buildResources(
	jobContainer *corev1.Container,
	req *pb.CreateTrainingsTaskRequest,
	trainConfig *config.TrainConfig,
	nodeTotal int32,
) error {
	// 检查 req 是否为空
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}
	workerResources := req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.TFJobReplicaTypeWorker)].GetComputingResourceSpec()

	// 设置资源请求和限制
	jobContainer.Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", workerResources.GetCpuCores()*1400)),
			corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", workerResources.GetHostMemMib()/1024)),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", workerResources.GetCpuCores()*1400)),
			corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", workerResources.GetHostMemMib()/1024)),
		},
	}

	// 如果有GPU资源，添加GPU请求和限制
	if workerResources.GetAcceleratorCount() > 0 {
		// 获取加速器类型，这里假设通过machine_model判断
		machineModel := workerResources.GetMachineModel()
		if strings.Contains(strings.ToLower(machineModel), types.AccelVendorNvidia) ||
			strings.Contains(strings.ToLower(machineModel), "gpu") {
			// 假设默认的GPU资源名称
			gpuResource := corev1.ResourceName(types.AccelResourceNameNvidia)
			jobContainer.Resources.Requests[gpuResource] = resource.MustParse(
				fmt.Sprintf("%d", workerResources.GetAcceleratorCount()),
			)
			jobContainer.Resources.Limits[gpuResource] = resource.MustParse(
				fmt.Sprintf("%d", workerResources.GetAcceleratorCount()),
			)
		} else if strings.Contains(strings.ToLower(machineModel), types.AccelVendorIluvatar) || strings.Contains(strings.ToLower(machineModel), "bi-v") {
			// iluvatar.ai/BI-V150.vCore: 100
			// iluvatar.ai/BI-V150.vMem: 128
			gpuCoreResource := corev1.ResourceName(types.AccelResourceNameIluvatarVCore)
			jobContainer.Resources.Requests[gpuCoreResource] = resource.MustParse(fmt.Sprintf("%d", workerResources.GetAcceleratorCount()*100))
			jobContainer.Resources.Limits[gpuCoreResource] = resource.MustParse(fmt.Sprintf("%d", workerResources.GetAcceleratorCount()*100))

			// 添加显存资源（假设默认值）
			gpuMemResource := corev1.ResourceName(types.AccelResourceNameIluvatarVMem)
			jobContainer.Resources.Requests[gpuMemResource] = resource.MustParse(fmt.Sprintf("%d", workerResources.GetAcceleratorCount()*128))
			jobContainer.Resources.Limits[gpuMemResource] = resource.MustParse(fmt.Sprintf("%d", workerResources.GetAcceleratorCount()*128))
		}

		if nodeTotal > 1 {
			// 如果是多节点训练，且启用RDMA，则添加RDMA资源请求和限制
			jobContainer.Resources.Requests[corev1.ResourceName(trainConfig.RDMA.Resource)] = resource.MustParse(
				fmt.Sprintf("%d", trainConfig.RDMA.Unit*workerResources.GetAcceleratorCount()),
			)
			jobContainer.Resources.Limits[corev1.ResourceName(trainConfig.RDMA.Resource)] = resource.MustParse(
				fmt.Sprintf("%d", trainConfig.RDMA.Unit*workerResources.GetAcceleratorCount()),
			)
		}
	}

	return nil
}

// buildAffinity 构建亲和性
func buildAffinity(affinity **corev1.Affinity, trainDetail *entity.TrainDetailEntity) error {
	return crd.BuildAffinity(affinity, trainDetail)
}

// buildSecurityContext 构建安全上下文
func buildSecurityContext(securityContext **corev1.SecurityContext) {
	crd.BuildSecurityContext(securityContext)
}
