// Package crd 提供Kubeflow CRD 相关公共功能
package crd

import (
	"encoding/base64"
	"encoding/json"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// BuildModelVolumesAndMounts builds model volumes and mounts for multiple models
func BuildModelVolumesAndMounts(trainDetail *entity.TrainDetailEntity) ([]corev1.Volume, []corev1.VolumeMount, error) {
	// Pre-allocate slices with known capacity
	modelVolumes := make([]corev1.Volume, 0, len(trainDetail.TrainResults.ModelRevisions))
	modelVolumeMounts := make([]corev1.VolumeMount, 0, len(trainDetail.TrainResults.ModelRevisions))

	// Handle multiple models - iterate through all models in TrainResults
	for i, modelRevision := range trainDetail.TrainResults.ModelRevisions {
		protocolName, pvcName, subPath, err := util.ParsePVCUri(modelRevision.StoragePath)
		if err != nil {
			zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
			return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
		}

		var modelVolume corev1.Volume
		var modelVolumeMount corev1.VolumeMount
		volumeName := fmt.Sprintf("%s-%d", api.ModelVolumeName, i)

		if protocolName == api.StorageProtocolPVC {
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
				MountPath: api.ModelWorkspacePath + modelRevision.SourceName,
				SubPath:   subPath,
				ReadOnly:  true,
			}
		} else if protocolName == api.StorageProtocolHostPath {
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
				MountPath: api.ModelWorkspacePath + modelRevision.SourceName,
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
	if trainDetail.TrainResults.Location == "" {
		zap.S().Error("[Kubeflow Template] req.TrainResults.Location is empty")
		return nil, nil, fmt.Errorf("req.TrainResults.Location is empty")
	}
	if root == "" {
		zap.S().Error("[Kubeflow Template] root is empty")
		return nil, nil, fmt.Errorf("root is empty")
	}

	if len(trainDetail.TrainResults.ModelRevisions) == 0 {
		zap.S().Infof("[Kubeflow Template] req.TrainResults.ModelRevisions is empty")
		return nil, nil, nil
	}

	var modelStorageVolume corev1.Volume
	var modelStorageVolumeMount corev1.VolumeMount

	protocolName, _, _, err := util.ParsePVCUri(trainDetail.TrainResults.ModelRevisions[0].StoragePath)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
		return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
	}

	if protocolName == api.StorageProtocolHostPath {
		modelStorageVolume = corev1.Volume{
			Name: api.ModelResultVolumeName,
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: root + api.JobOutputPath + trainDetail.TrainResults.Location,
					Type: new(corev1.HostPathType),
				},
			},
		}
		*modelStorageVolume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate

		modelStorageVolumeMount = corev1.VolumeMount{
			Name:      api.ModelResultVolumeName,
			MountPath: api.ModelResultWorkspacePath + trainDetail.TrainResults.ModelRevisions[0].SourceName,
		}
	} else {
		modelStorageVolume = corev1.Volume{
			Name: api.ModelResultVolumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName,
				},
			},
		}

		modelStorageVolumeMount = corev1.VolumeMount{
			Name:      api.ModelResultVolumeName,
			MountPath: api.ModelResultWorkspacePath + trainDetail.TrainResults.ModelRevisions[0].SourceName,
			SubPath:   trainDetail.TrainResults.Location,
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
	if len(trainDetail.TrainResults.DatasetVersionInfo) == 0 {
		return jobVolumes, jobVolumesMounts, nil
	}

	protocolName, pvcName, _, err := util.ParsePVCUri(
		trainDetail.TrainResults.DatasetVersionInfo[0].StoragePath,
	)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
		return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
	}

	if protocolName == api.StorageProtocolPVC {
		datasetVolume := corev1.Volume{
			Name: api.DatasetsVolumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName,
				},
			},
		}
		*jobVolumes = append(*jobVolumes, datasetVolume)

		for _, dataset := range trainDetail.TrainResults.DatasetVersionInfo {
			_, _, subPath, err := util.ParsePVCUri(dataset.StoragePath)
			if err != nil {
				zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
				return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
			}
			datasetVolumeMount := corev1.VolumeMount{
				Name:      api.DatasetsVolumeName,
				MountPath: api.DatasetsWorkspacePath + util.TransToBase62(subPath, 8),
				SubPath:   subPath,
				ReadOnly:  true,
			}
			*jobVolumesMounts = append(*jobVolumesMounts, datasetVolumeMount)
		}
	} else if protocolName == api.StorageProtocolHostPath {
		// Handle multiple datasets with HostPath
		for i, dataset := range trainDetail.TrainResults.DatasetVersionInfo {
			volumeName := fmt.Sprintf("%s-%d", api.DatasetsVolumeName, i)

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

			for _, dataset := range trainDetail.TrainResults.DatasetVersionInfo {
				_, _, subPath, err := util.ParsePVCUri(dataset.StoragePath)
				if err != nil {
					zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
					return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
				}
				datasetVolumeMount := corev1.VolumeMount{
					Name:      volumeName,
					MountPath: api.DatasetsWorkspacePath + util.TransToBase62(subPath, 8),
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

	if len(trainDetail.TrainResults.ModelRevisions) == 0 {
		return nil, nil, nil
	}
	secretVolumes := corev1.Volume{
		Name: api.SecretVolumeName,
		VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{
				SecretName: fmt.Sprintf("train-%s-secret", trainDetail.TrainID),
			},
		},
	}

	secretVolumesMounts := corev1.VolumeMount{
		Name:      api.SecretVolumeName,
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
	if trainDetail.TrainResults.RuntimeInfo.Image == "" {
		zap.S().Error("[Kubeflow Template] req.Image is empty")
		return fmt.Errorf("req.Image is empty")
	}

	jobContainer.Image = trainDetail.TrainResults.RuntimeInfo.Image
	jobContainer.Command = []string{trainDetail.TrainResults.RuntimeInfo.Launcher}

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
			Value: trainDetail.TrainResults.RuntimeInfo.Launcher,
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
		"pretrain_model": func() map[string]string {
			// 检查ModelRevisions切片是否为空
			if len(trainDetail.TrainResults.ModelRevisions) == 0 {
				return map[string]string{}
			}
			return map[string]string{
				"id":   trainDetail.TrainResults.ModelRevisions[0].SourceName,
				"path": api.ModelWorkspacePath + trainDetail.TrainResults.ModelRevisions[0].SourceName,
			}
		}(),
		"datasets": func() map[string]string {
			// 检查DatasetVersionInfo切片是否为空
			if len(trainDetail.TrainResults.DatasetVersionInfo) == 0 {
				return map[string]string{}
			}
			datasets := make(map[string]string)
			for _, dataset := range trainDetail.TrainResults.DatasetVersionInfo {
				_, _, datasetSubPath, _ := util.ParsePVCUri(dataset.StoragePath)

				datasets[util.TransToBase62(datasetSubPath, 8)] = api.DatasetsWorkspacePath + util.TransToBase62(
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

// AddDLWorkDirEnvVar adds DL_WORK_DIR environment variable to the container
func AddDLWorkDirEnvVar(container *corev1.Container, userName, trainID string) {
	if container == nil {
		return
	}
	// DL_WORK_DIR -- the path which contains the user code
	container.Env = append(container.Env, corev1.EnvVar{
		Name:  "DL_WORK_DIR",
		Value: api.JobWorkSpacePath + userName + "/" + trainID + "/",
	})
}
