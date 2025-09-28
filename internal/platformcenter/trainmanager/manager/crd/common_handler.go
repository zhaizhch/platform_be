// Package crd 提供Kubeflow CRD 相关公共功能
package crd

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// BuildMetadata builds metadata for jobs
func BuildMetadata(req *pb.CreateTrainingsTaskRequest,
	metadata *metav1.ObjectMeta,
	namespace string,
	trainDetail *entity.TrainDetailEntity,
) *metav1.ObjectMeta {
	currentTime := time.Now().Format("20060102150405")

	metadata.Name = fmt.Sprintf("train-%s-%s", currentTime, trainDetail.TrainID)
	metadata.Namespace = namespace
	metadata.Labels["aipilot.bjuci.io/id"] = trainDetail.TrainID.String()
	metadata.Labels["aipilot.bjuci.io/project"] = req.GetHeader().GetContext().GetProjectId()
	metadata.Labels["aipilot.bjuci.io/user"] = strconv.FormatInt(req.GetHeader().GetUser().GetId(), 10)
	metadata.Labels["aipilot.bjuci.io/runtime-type"] = common.JobRuntimeType
	metadata.Labels["aipilot.bjuci.io/runtime-name"] = ""

	return metadata
}

// BuildModelVolumesAndMounts builds model volumes and mounts for multiple models
func BuildModelVolumesAndMounts(trainDetail *entity.TrainDetailEntity) ([]corev1.Volume, []corev1.VolumeMount, error) {
	// Pre-allocate slices with known capacity
	modelVolumes := make([]corev1.Volume, 0, len(trainDetail.TrainResultsConfig.ModelRevisions))
	modelVolumeMounts := make([]corev1.VolumeMount, 0, len(trainDetail.TrainResultsConfig.ModelRevisions))

	// Handle multiple models - iterate through all models in TrainResultsConfig
	for i, modelRevision := range trainDetail.TrainResultsConfig.ModelRevisions {
		protocolName, pvcName, subPath, err := trainutils.ParsePVCUri(modelRevision.StoragePath)
		if err != nil {
			zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
			return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
		}

		var modelVolume corev1.Volume
		var modelVolumeMount corev1.VolumeMount
		volumeName := fmt.Sprintf("%s-%d", common.ModelVolumeName, i)

		if protocolName == common.StorageProtocolPVC {
			modelVolume = corev1.Volume{
				Name: volumeName,
				VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
						ClaimName: pvcName,
					},
				},
			}

			modelVolumeMount = corev1.VolumeMount{
				Name:      volumeName,
				MountPath: common.ModelWorkspacePath + modelRevision.SourceName,
				SubPath:   subPath,
				ReadOnly:  true,
			}
		} else if protocolName == common.StorageProtocolHostPath {
			modelVolume = corev1.Volume{
				Name: volumeName,
				VolumeSource: corev1.VolumeSource{
					HostPath: &corev1.HostPathVolumeSource{
						Path: modelRevision.StoragePath,
						Type: new(corev1.HostPathType),
					},
				},
			}
			*modelVolume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate

			modelVolumeMount = corev1.VolumeMount{
				Name:      volumeName,
				MountPath: common.ModelWorkspacePath + modelRevision.SourceName,
				ReadOnly:  true,
			}
		}

		modelVolumes = append(modelVolumes, modelVolume)
		modelVolumeMounts = append(modelVolumeMounts, modelVolumeMount)
	}

	return modelVolumes, modelVolumeMounts, nil
}

// BuildModelResultVolumeAndMount builds model result volume and mount
func BuildModelResultVolumeAndMount(
	trainDetail *entity.TrainDetailEntity,
	root, pvcName string,
) (*corev1.Volume, *corev1.VolumeMount, error) {
	if trainDetail == nil {
		zap.S().Error("[Kubeflow Template] trainDetail is nil")
		return nil, nil, fmt.Errorf("req is nil")
	}
	if trainDetail.TrainResultsConfig.Location == "" {
		zap.S().Error("[Kubeflow Template] req.TrainResults.Location is empty")
		return nil, nil, fmt.Errorf("req.TrainResults.Location is empty")
	}
	if root == "" {
		zap.S().Error("[Kubeflow Template] root is empty")
		return nil, nil, fmt.Errorf("root is empty")
	}

	var modelStorageVolume corev1.Volume
	var modelStorageVolumeMount corev1.VolumeMount

	protocolName, _, _, err := trainutils.ParsePVCUri(trainDetail.TrainResultsConfig.ModelRevision.StoragePath)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
		return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
	}

	if protocolName == common.StorageProtocolHostPath {
		modelStorageVolume = corev1.Volume{
			Name: common.ModelResultVolumeName,
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: root + common.JobOutputPath + trainDetail.TrainResultsConfig.Location,
					Type: new(corev1.HostPathType),
				},
			},
		}
		*modelStorageVolume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate

		modelStorageVolumeMount = corev1.VolumeMount{
			Name:      common.ModelResultVolumeName,
			MountPath: common.ModelResultWorkspacePath + trainDetail.TrainResultsConfig.ModelRevision.SourceName,
		}
	} else {
		modelStorageVolume = corev1.Volume{
			Name: common.ModelResultVolumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName,
				},
			},
		}

		modelStorageVolumeMount = corev1.VolumeMount{
			Name:      common.ModelResultVolumeName,
			MountPath: common.ModelResultWorkspacePath + trainDetail.TrainResultsConfig.ModelRevision.SourceName,
			SubPath:   trainDetail.TrainResultsConfig.Location,
			ReadOnly:  false,
		}
	}

	return &modelStorageVolume, &modelStorageVolumeMount, nil
}

// BuildDatasetsVolumeAndMount builds datasets volume and mount
func BuildDatasetsVolumeAndMount(jobVolumes *[]corev1.Volume, jobVolumesMounts *[]corev1.VolumeMount,
	trainDetail *entity.TrainDetailEntity,
) (*[]corev1.Volume, *[]corev1.VolumeMount, error) {
	if trainDetail == nil {
		zap.S().Error("[Kubeflow Template] train is nil")
		return nil, nil, fmt.Errorf("req is nil")
	}

	// Datasets are optional and support multiple datasets
	// If no datasets provided, return early
	if len(trainDetail.TrainResultsConfig.DatasetVersionInfo) == 0 {
		return jobVolumes, jobVolumesMounts, nil
	}

	protocolName, pvcName, _, err := trainutils.ParsePVCUri(
		trainDetail.TrainResultsConfig.DatasetVersionInfo[0].StoragePath,
	)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
		return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
	}

	if protocolName == common.StorageProtocolPVC {
		datasetVolume := corev1.Volume{
			Name: common.DatasetsVolumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName,
				},
			},
		}
		*jobVolumes = append(*jobVolumes, datasetVolume)

		for _, dataset := range trainDetail.TrainResultsConfig.DatasetVersionInfo {
			_, _, subPath, err := trainutils.ParsePVCUri(dataset.StoragePath)
			if err != nil {
				zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
				return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
			}
			datasetVolumeMount := corev1.VolumeMount{
				Name:      common.DatasetsVolumeName,
				MountPath: common.DatasetsWorkspacePath + trainutils.TransToBase62(subPath, 8),
				SubPath:   subPath,
				ReadOnly:  true,
			}
			*jobVolumesMounts = append(*jobVolumesMounts, datasetVolumeMount)
		}
	} else if protocolName == common.StorageProtocolHostPath {
		// Handle multiple datasets with HostPath
		for i, dataset := range trainDetail.TrainResultsConfig.DatasetVersionInfo {
			volumeName := fmt.Sprintf("%s-%d", common.DatasetsVolumeName, i)

			datasetVolume := corev1.Volume{
				Name: volumeName,
				VolumeSource: corev1.VolumeSource{
					HostPath: &corev1.HostPathVolumeSource{
						Path: dataset.StoragePath,
						Type: new(corev1.HostPathType),
					},
				},
			}
			*datasetVolume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate
			*jobVolumes = append(*jobVolumes, datasetVolume)

			for _, dataset := range trainDetail.TrainResultsConfig.DatasetVersionInfo {
				_, _, subPath, err := trainutils.ParsePVCUri(dataset.StoragePath)
				if err != nil {
					zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
					return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
				}
				datasetVolumeMount := corev1.VolumeMount{
					Name:      volumeName,
					MountPath: common.DatasetsWorkspacePath + trainutils.TransToBase62(subPath, 8),
					ReadOnly:  true,
				}
				*jobVolumesMounts = append(*jobVolumesMounts, datasetVolumeMount)
			}
		}
	}

	return jobVolumes, jobVolumesMounts, nil
}

// BuildMetricsVolumeAndMount builds metrics secret volume and mount
func BuildMetricsVolumeAndMount(
	trainDetail *entity.TrainDetailEntity,
	simntpath string,
) (*corev1.Volume, *corev1.VolumeMount, error) {
	if trainDetail == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return nil, nil, fmt.Errorf("req is nil")
	}

	secretVolumes := corev1.Volume{
		Name: common.SecretVolumeName,
		VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{
				SecretName: fmt.Sprintf("train-%s-secret", trainDetail.TrainID),
			},
		},
	}

	secretVolumesMounts := corev1.VolumeMount{
		Name:      common.SecretVolumeName,
		MountPath: simntpath,
		ReadOnly:  true,
	}

	return &secretVolumes, &secretVolumesMounts, nil
}

// BuildContainers modifies container image
func BuildContainers(jobContainer *corev1.Container, trainDetail *entity.TrainDetailEntity) error {
	if trainDetail == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}
	if trainDetail.TrainResultsConfig.RuntimeInfo.Image == "" {
		zap.S().Error("[Kubeflow Template] req.Image is empty")
		return fmt.Errorf("req.Image is empty")
	}

	jobContainer.Image = trainDetail.TrainResultsConfig.RuntimeInfo.Image
	jobContainer.Command = []string{trainDetail.TrainResultsConfig.RuntimeInfo.Launcher}

	return nil
}

// BuildJobParamsEnvVars 构建任务参数环境变量
func BuildJobParamsEnvVars(
	trainDetail *entity.TrainDetailEntity,
	role string,
) ([]corev1.EnvVar, error) {
	var envVars []corev1.EnvVar

	envVars = append(envVars, []corev1.EnvVar{
		{
			Name:  "DL_USER_CMD",
			Value: trainDetail.TrainResultsConfig.RuntimeInfo.Launcher,
		},
		{
			Name:  "DL_TRAIN_CODE",
			Value: "BUILTIN-TRAINING",
		},
	}...)

	base64Str, err := BuildDLJobParamsWithBase64(trainDetail)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build DL_JOB_PARAMS", zap.Error(err))
		return nil, fmt.Errorf("failed to build DL_JOB_PARAMS: %w", err)
	}

	envVars = append(envVars, []corev1.EnvVar{
		{
			Name:  "DL_JOB_PARAMS",
			Value: base64Str,
		},
		{
			Name:  "DL_JOB_ROLE",
			Value: role,
		},
	}...)

	return envVars, nil
}

// BuildConfigEnvVars 构建配置相关环境变量
func BuildConfigEnvVars(trainConfig *config.TrainConfig) []corev1.EnvVar {
	return []corev1.EnvVar{
		{
			Name:  "DL_METRICS_SVC_URL",
			Value: trainConfig.Basic.MetricsURL,
		},
		{
			Name:  "DL_SI_MNTPATH",
			Value: trainConfig.Basic.SimNtPath,
		},
	}
}

// BuildRDMAEnvVars 构建RDMA环境变量
func BuildRDMAEnvVars(
	trainConfig *config.TrainConfig,
	trainDetail *entity.TrainDetailEntity,
) []corev1.EnvVar {
	return []corev1.EnvVar{
		{
			Name:  "NCCL_IB_DISABLE",
			Value: "0",
		},
		{
			Name:  "NCCL_IB_HCA",
			Value: trainConfig.RDMA.Devices[fmt.Sprintf("rdma_devices.%s", strings.ToLower(trainDetail.TrainResultsConfig.RuntimeInfo.GPUResource.Name))],
		},
	}
}

// BuildAffinity 构建亲和性
func BuildAffinity(affinity **corev1.Affinity, trainDetail *entity.TrainDetailEntity) error {
	// 检查 req 是否为空
	if trainDetail == nil {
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
									Values:   []string{trainDetail.TrainID.String()},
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

// BuildDLJobParamsWithBase64 构建DL_JOB_PARAMS
func BuildDLJobParamsWithBase64(
	trainDetail *entity.TrainDetailEntity,
) (string, error) {
	// 构建JSON结构
	params := map[string]any{
		"pretrain_model": map[string]string{
			"id":   trainDetail.TrainResultsConfig.ModelRevision.SourceName,
			"path": common.ModelWorkspacePath + trainDetail.TrainResultsConfig.ModelRevision.SourceName,
		},
		"datasets": func() map[string]string {
			datasets := make(map[string]string)
			for _, dataset := range trainDetail.TrainResultsConfig.DatasetVersionInfo {
				_, _, datasetSubPath, _ := trainutils.ParsePVCUri(dataset.StoragePath)

				datasets[trainutils.TransToBase62(datasetSubPath, 8)] = common.DatasetsWorkspacePath + trainutils.TransToBase62(
					datasetSubPath,
					8,
				)
			}
			return datasets
		}(),
	}

	// 转换为JSON字符串
	jsonData, err := json.Marshal(params)
	if err != nil {
		return "", fmt.Errorf("failed to marshal JSON: %w", err)
	}
	// 转换为Base64
	base64Str := base64.StdEncoding.EncodeToString(jsonData)

	return base64Str, nil
}
