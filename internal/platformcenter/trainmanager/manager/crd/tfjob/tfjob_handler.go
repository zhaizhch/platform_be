package tfjob

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	crdCommnon "gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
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
	req *pb.CreateTrainingsTaskRequest, simntpath string, trainDetail *entity.TrainDetailEntity,
) error {
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}
	if len(req.GetTrainDatasets().GetDatasets()) == 0 {
		zap.S().Error("[Kubeflow Template] req.DatasetPVC is empty")
		return fmt.Errorf("req.DatasetPVC is empty")
	}

	// Add model/dataset/share
	trainConfig := trainutils.GetTrainConfig()
	commonConfig := config.GetConfig().Common
	volumes, volumesMounts, err := crdCommnon.BuildVolumeAndVolumeMount(req.GetHeader(),
		trainDetail.TrainResults.ModelRevisions, trainDetail.TrainResults.DatasetVersionInfo,
		commonConfig.SharefsMethod, trainConfig.Pod.PVCName, trainDetail.TrainID.String())
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build volume", zap.Error(err))
		return fmt.Errorf("failed to build volume: %w", err)
	}
	*jobVolumes = append(*jobVolumes, *volumes...)
	*jobVolumesMounts = append(*jobVolumesMounts, *volumesMounts...)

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
	crd.AddDLWorkDirEnvVar(jobContainer, req.GetHeader().GetUser().GetUsername())

	// 添加内置镜像环境变量
	crdCommnon.AddStockImageEnv(jobContainer, &trainDetail.TrainResults.RuntimeInfo)

	// 添加tfjob 参数环境变量
	tfJobParamsEnvVars := buildTFJobParamsEnvVars()
	jobContainer.Env = append(jobContainer.Env, tfJobParamsEnvVars...)

	// 添加自定义环境变量
	if len(req.GetRuntimeConfig().GetEnvs()) > 0 {
		crdCommnon.AddEnvByExtraMap(jobContainer, req.GetRuntimeConfig().GetEnvs())
	}

	// 增加公共环境变量
	crdCommnon.AddCommonEnv(jobContainer,
		req.GetTrainDatasets().GetDatasets(),
		req.GetModel(),
		req.GetHeader().GetUser().GetUsername(), req.GetRuntimeConfig().GetEnvs())

	return nil
}

// buildTFJobParamsEnvVars 构建tfjob参数环境变量
func buildTFJobParamsEnvVars() []corev1.EnvVar {
	return []corev1.EnvVar{
		{
			Name:  types.EnvTFUseLegacyKeras,
			Value: types.DefaultTFUseLegacyKeras,
		},
	}
}

// buildAffinity 构建亲和性
func buildAffinity(affinity **corev1.Affinity, trainDetail *entity.TrainDetailEntity) error {
	return crdCommnon.BuildAffinity(affinity, trainDetail.TrainID.String())
}

// buildSecurityContext 构建安全上下文
func buildSecurityContext(securityContext **corev1.SecurityContext) {
	crdCommnon.BuildSecurityContext(securityContext)
}
