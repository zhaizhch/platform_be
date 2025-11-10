package crd

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
)

// buildStorageVolumeAndMount builds a storage volume and mount based on the storage path
func buildStorageVolumeAndMount(volumeName,
	mountPath,
	storagePath string,
	readOnly bool,
) (corev1.Volume, corev1.VolumeMount, error) {
	protocolName, pvcName, subPath, err := util.ParsePVCUri(storagePath)
	if err != nil {
		zap.S().Error("[Batch Job] Failed to parse pvcUri", zap.Error(err))
		return corev1.Volume{}, corev1.VolumeMount{}, fmt.Errorf("failed to parse pvcUri: %w", err)
	}

	var volume corev1.Volume
	var volumeMount corev1.VolumeMount

	if protocolName == types.StorageProtocolPVC {
		volume = corev1.Volume{
			Name: volumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName,
				},
			},
		}

		volumeMount = corev1.VolumeMount{
			Name:      volumeName,
			MountPath: mountPath,
			SubPath:   subPath,
			ReadOnly:  readOnly,
		}
	} else if protocolName == types.StorageProtocolHostPath {
		volume = corev1.Volume{
			Name: volumeName,
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: storagePath,
					Type: new(corev1.HostPathType),
				},
			},
		}
		*volume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate

		volumeMount = corev1.VolumeMount{
			Name:      volumeName,
			MountPath: mountPath,
			ReadOnly:  readOnly,
		}
	}

	return volume, volumeMount, nil
}

// buildModelAndDatasets builds model volumes and mounts for batch jobs
func buildModelAndDatasets(jobVolumes *[]corev1.Volume, jobVolumesMounts *[]corev1.VolumeMount,
	req *pb.CreateBatchJobRequest, root, pvcName string, batchJob *entity.BatchJobsEntity,
) error {
	if req == nil {
		zap.S().Error("[Batch Job] req is nil")
		return fmt.Errorf("req is nil")
	}

	// Add model volumes - support multiple models or no models (optional)
	modelVolumes, modelVolumeMounts, err := buildModelVolumesAndMounts(batchJob)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build model volumes", zap.Error(err))
		return fmt.Errorf("failed to build model volumes: %w", err)
	}
	*jobVolumes = append(*jobVolumes, modelVolumes...)
	*jobVolumesMounts = append(*jobVolumesMounts, modelVolumeMounts...)

	// Add model result volume
	modelResultVolume, modelResultVolumeMount, err := buildModelResultVolumeAndMount(
		batchJob,
		root,
		pvcName,
	)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build model result volume", zap.Error(err))
		return fmt.Errorf("failed to build model result volume: %w", err)
	}
	*jobVolumes = append(*jobVolumes, *modelResultVolume)
	*jobVolumesMounts = append(*jobVolumesMounts, *modelResultVolumeMount)

	// Add datasets volume
	_, _, err = buildDatasetsVolumeAndMount(jobVolumes, jobVolumesMounts, batchJob)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build datasets volume", zap.Error(err))
		return fmt.Errorf("failed to build datasets volume: %w", err)
	}

	return nil
}

// buildModelVolumesAndMounts builds model volumes and mounts for multiple models in batch jobs
func buildModelVolumesAndMounts(batchJob *entity.BatchJobsEntity) ([]corev1.Volume, []corev1.VolumeMount, error) {
	// Pre-allocate slices with known capacity
	modelVolumes := make([]corev1.Volume, 0, len(batchJob.RunResult.ModelRevisions))
	modelVolumeMounts := make([]corev1.VolumeMount, 0, len(batchJob.RunResult.ModelRevisions))

	// Handle multiple models - iterate through all models in TrainResultsConfig
	for i, modelRevision := range batchJob.RunResult.ModelRevisions {
		volumeName := fmt.Sprintf("%s-%d", types.ModelVolumeName, i)
		mountPath := types.ModelWorkspacePath + modelRevision.SourceName

		modelVolume, modelVolumeMount, err := buildStorageVolumeAndMount(
			volumeName,
			mountPath,
			modelRevision.StoragePath,
			true, // models are mounted as read-only
		)
		if err != nil {
			zap.S().Error("[Batch Job] Failed to build model volume", zap.Error(err))
			return nil, nil, fmt.Errorf("failed to build model volume: %w", err)
		}

		modelVolumes = append(modelVolumes, modelVolume)
		modelVolumeMounts = append(modelVolumeMounts, modelVolumeMount)
	}

	return modelVolumes, modelVolumeMounts, nil
}

// buildModelResultVolumeAndMount builds model result volume and mount for batch jobs
// todo pvcName is not used
func buildModelResultVolumeAndMount(
	batchJob *entity.BatchJobsEntity,
	root, _ string,
) (*corev1.Volume, *corev1.VolumeMount, error) {
	if batchJob == nil {
		zap.S().Error("[Batch Job] batchJob is nil")
		return nil, nil, fmt.Errorf("batchJob is nil")
	}
	if batchJob.RunResult.Location == "" {
		zap.S().Error("[Batch Job] batchJob.RunResult.Location is empty")
		return nil, nil, fmt.Errorf("batchJob.RunResult.Location is empty")
	}
	if root == "" {
		zap.S().Error("[Batch Job] root is empty")
		return nil, nil, fmt.Errorf("root is empty")
	}

	protocolName, _, _, err := util.ParsePVCUri(batchJob.RunResult.ModelRevisions[0].StoragePath)
	if err != nil {
		zap.S().Error("[Batch Job] Failed to parse pvcUri", zap.Error(err))
		return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
	}

	var modelStorageVolume corev1.Volume
	var modelStorageVolumeMount corev1.VolumeMount

	if protocolName == types.StorageProtocolHostPath {
		modelStorageVolume = corev1.Volume{
			Name: types.ModelResultVolumeName,
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: root + types.JobOutputPath + batchJob.RunResult.Location,
					Type: new(corev1.HostPathType),
				},
			},
		}
		*modelStorageVolume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate

		modelStorageVolumeMount = corev1.VolumeMount{
			Name:      types.ModelResultVolumeName,
			MountPath: types.ModelResultWorkspacePath + batchJob.RunResult.ModelRevisions[0].SourceName,
		}
	} else {
		modelStorageVolume, modelStorageVolumeMount, err = buildStorageVolumeAndMount(
			types.ModelResultVolumeName,
			types.ModelResultWorkspacePath+batchJob.RunResult.ModelRevisions[0].SourceName,
			batchJob.RunResult.ModelRevisions[0].StoragePath+"/"+batchJob.RunResult.Location,
			false, // model results are writable
		)
		if err != nil {
			zap.S().Error("[Batch Job] Failed to build model result volume", zap.Error(err))
			return nil, nil, fmt.Errorf("failed to build model result volume: %w", err)
		}
	}

	return &modelStorageVolume, &modelStorageVolumeMount, nil
}

// buildDatasetsVolumeAndMount builds datasets volume and mount for batch jobs
func buildDatasetsVolumeAndMount(jobVolumes *[]corev1.Volume, jobVolumesMounts *[]corev1.VolumeMount,
	batchJob *entity.BatchJobsEntity,
) (*[]corev1.Volume, *[]corev1.VolumeMount, error) {
	if batchJob == nil {
		zap.S().Error("[Kubeflow Template] train is nil")
		return nil, nil, fmt.Errorf("req is nil")
	}

	// Datasets are optional and support multiple datasets
	// If no datasets provided, return early
	if len(batchJob.RunResult.DatasetVersionInfo) == 0 {
		return jobVolumes, jobVolumesMounts, nil
	}

	protocolName, pvcName, _, err := util.ParsePVCUri(
		batchJob.RunResult.DatasetVersionInfo[0].StoragePath,
	)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
		return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
	}

	if protocolName == types.StorageProtocolPVC {
		datasetVolume := corev1.Volume{
			Name: types.DatasetsVolumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName,
				},
			},
		}
		*jobVolumes = append(*jobVolumes, datasetVolume)

		for _, dataset := range batchJob.RunResult.DatasetVersionInfo {
			_, _, subPath, err := util.ParsePVCUri(dataset.StoragePath)
			if err != nil {
				zap.S().Error("[Batch Job] Failed to parse pvcUri", zap.Error(err))
				return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
			}
			datasetVolumeMount := corev1.VolumeMount{
				Name:      types.DatasetsVolumeName,
				MountPath: types.DatasetsWorkspacePath + util.TransToBase62(subPath, 8),
				SubPath:   subPath,
				ReadOnly:  true,
			}
			*jobVolumesMounts = append(*jobVolumesMounts, datasetVolumeMount)
		}
	} else if protocolName == types.StorageProtocolHostPath {
		// Handle multiple datasets with HostPath
		for i, datasetInfo := range batchJob.RunResult.DatasetVersionInfo {
			volumeName := fmt.Sprintf("%s-%d", types.DatasetsVolumeName, i)

			datasetVolume := corev1.Volume{
				Name: volumeName,
				VolumeSource: corev1.VolumeSource{
					HostPath: &corev1.HostPathVolumeSource{
						Path: datasetInfo.StoragePath,
						Type: new(corev1.HostPathType),
					},
				},
			}
			*datasetVolume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate
			*jobVolumes = append(*jobVolumes, datasetVolume)

			for _, datasetInfo := range batchJob.RunResult.DatasetVersionInfo {
				_, _, subPath, err := util.ParsePVCUri(datasetInfo.StoragePath)
				if err != nil {
					zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
					return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
				}
				datasetVolumeMount := corev1.VolumeMount{
					Name:      volumeName,
					MountPath: types.DatasetsWorkspacePath + util.TransToBase62(subPath, 8),
					ReadOnly:  true,
				}
				*jobVolumesMounts = append(*jobVolumesMounts, datasetVolumeMount)
			}
		}
	}

	return jobVolumes, jobVolumesMounts, nil
}

// buildContainers modifies container image for batch jobs
func buildContainers(jobContainer *corev1.Container, trainDetail *entity.BatchJobsEntity) error {
	if trainDetail == nil {
		zap.S().Error("[Batch Job] trainDetail is nil")
		return fmt.Errorf("trainDetail is nil")
	}
	if trainDetail.RunResult.RuntimeInfo.Image == "" {
		zap.S().Error("[Kubeflow Template] req.Image is empty")
		return fmt.Errorf("req.Image is empty")
	}

	jobContainer.Image = trainDetail.RunResult.RuntimeInfo.Image
	jobContainer.Command = []string{trainDetail.RunResult.RuntimeInfo.Launcher}

	return nil
}

// buildEnv sets environment variables for batch jobs
func buildEnv(
	jobContainer *corev1.Container,
	req *pb.CreateBatchJobRequest,
	role string,
	trainDetail *entity.BatchJobsEntity,
) error {
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}

	// 添加任务参数环境变量
	jobParamsEnvVars := buildJobParamsEnvVars(trainDetail, role)
	jobContainer.Env = append(jobContainer.Env, jobParamsEnvVars...)

	// 添加配置环境变量å
	// DL_WORK_DIR -- the path which contains the user code
	jobContainer.Env = append(jobContainer.Env, corev1.EnvVar{
		Name:  "DL_WORK_DIR",
		Value: types.ModelResultWorkspacePath + trainDetail.RunResult.ModelRevisions[0].SourceName,
	})

	return nil
}

// buildJobParamsEnvVars builds job parameters environment variables for batch jobs
func buildJobParamsEnvVars(
	trainDetail *entity.BatchJobsEntity,
	role string,
) []corev1.EnvVar {
	var envVars []corev1.EnvVar

	envVars = append(envVars, []corev1.EnvVar{
		{
			Name:  "DL_USER_CMD",
			Value: trainDetail.RunResult.RuntimeInfo.Launcher,
		},
		{
			Name:  "DL_TRAIN_CODE",
			Value: "BUILTIN-TRAINING",
		},
	}...)

	envVars = append(envVars, []corev1.EnvVar{
		{
			Name:  "DL_JOB_ROLE",
			Value: role,
		},
	}...)

	return envVars
}
