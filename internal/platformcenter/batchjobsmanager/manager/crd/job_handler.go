package crd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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

// buildMetadata builds metadata for batch jobs
func buildMetadata(req *pb.CreateBatchJobRequest,
	metadata *metav1.ObjectMeta,
	namespace string,
	trainDetail *entity.BatchJobsEntity,
) *metav1.ObjectMeta {
	if req == nil {
		zap.S().Error("[Batch Job] req is nil")
		return nil
	}
	currentTime := time.Now().Format("20060102150405")

	metadata.Name = fmt.Sprintf("train-%s-%s", currentTime, trainDetail.JobID)
	metadata.Namespace = namespace
	metadata.Labels["aipilot.bjuci.io/id"] = trainDetail.JobID.String()
	metadata.Labels["aipilot.bjuci.io/project"] = req.GetHeader().GetContext().GetProjectId()
	metadata.Labels["aipilot.bjuci.io/user"] = strconv.FormatInt(req.GetHeader().GetUser().GetId(), 10)
	metadata.Labels["aipilot.bjuci.io/runtime-type"] = data.BatchJobRuntimeType
	metadata.Labels["aipilot.bjuci.io/runtime-name"] = ""

	return metadata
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
	modelVolumes := make([]corev1.Volume, 0, len(batchJob.RunResultConfig.ModelRevisions))
	modelVolumeMounts := make([]corev1.VolumeMount, 0, len(batchJob.RunResultConfig.ModelRevisions))

	// Handle multiple models - iterate through all models in TrainResultsConfig
	for i, modelRevision := range batchJob.RunResultConfig.ModelRevisions {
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
	if batchJob.RunResultConfig.Location == "" {
		zap.S().Error("[Batch Job] batchJob.RunResultConfig.Location is empty")
		return nil, nil, fmt.Errorf("batchJob.RunResultConfig.Location is empty")
	}
	if root == "" {
		zap.S().Error("[Batch Job] root is empty")
		return nil, nil, fmt.Errorf("root is empty")
	}

	protocolName, _, _, err := util.ParsePVCUri(batchJob.RunResultConfig.ModelRevision.StoragePath)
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
					Path: root + types.JobOutputPath + batchJob.RunResultConfig.Location,
					Type: new(corev1.HostPathType),
				},
			},
		}
		*modelStorageVolume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate

		modelStorageVolumeMount = corev1.VolumeMount{
			Name:      types.ModelResultVolumeName,
			MountPath: types.ModelResultWorkspacePath + batchJob.RunResultConfig.ModelRevision.SourceName,
		}
	} else {
		modelStorageVolume, modelStorageVolumeMount, err = buildStorageVolumeAndMount(
			types.ModelResultVolumeName,
			types.ModelResultWorkspacePath+batchJob.RunResultConfig.ModelRevision.SourceName,
			batchJob.RunResultConfig.ModelRevision.StoragePath+"/"+batchJob.RunResultConfig.Location,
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
	if len(batchJob.RunResultConfig.DatasetVersionInfo) == 0 {
		return jobVolumes, jobVolumesMounts, nil
	}

	protocolName, pvcName, _, err := util.ParsePVCUri(
		batchJob.RunResultConfig.DatasetVersionInfo[0].StoragePath,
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

		for _, dataset := range batchJob.RunResultConfig.DatasetVersionInfo {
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
		for i, datasetInfo := range batchJob.RunResultConfig.DatasetVersionInfo {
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

			for _, datasetInfo := range batchJob.RunResultConfig.DatasetVersionInfo {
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
	if trainDetail.RunResultConfig.RuntimeInfo.Image == "" {
		zap.S().Error("[Kubeflow Template] req.Image is empty")
		return fmt.Errorf("req.Image is empty")
	}

	jobContainer.Image = trainDetail.RunResultConfig.RuntimeInfo.Image
	jobContainer.Command = []string{trainDetail.RunResultConfig.RuntimeInfo.Launcher}

	return nil
}

// buildEnv sets environment variables for batch jobs
func buildEnv(
	jobContainer *corev1.Container,
	req *pb.CreateBatchJobRequest,
	role string,
	trainConfig *config.TrainConfig,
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
		Value: types.ModelResultWorkspacePath + trainDetail.RunResultConfig.ModelRevision.SourceName,
	})

	// 添加RDMA环境变量
	jobContainer.Env = append(jobContainer.Env, buildRDMAEnvVars(trainConfig, trainDetail)...)

	return nil
}

// buildResources builds resource requests and limits for batch jobs
func buildResources(
	jobContainer *corev1.Container,
	req *pb.CreateBatchJobRequest,
) error {
	// 检查 req 是否为空
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}
	workerResources := req.GetResourceConfig()["Worker"].GetComputingResourceSpec()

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
	}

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
			Value: trainDetail.RunResultConfig.RuntimeInfo.Launcher,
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

// buildRDMAEnvVars builds RDMA environment variables for batch jobs
func buildRDMAEnvVars(
	trainConfig *config.TrainConfig,
	trainDetail *entity.BatchJobsEntity,
) []corev1.EnvVar {
	return []corev1.EnvVar{
		{
			Name:  "NCCL_IB_DISABLE",
			Value: "0",
		},
		{
			Name:  "NCCL_IB_HCA",
			Value: trainConfig.RDMA.Devices[fmt.Sprintf("rdma_devices.%s", strings.ToLower(trainDetail.RunResultConfig.RuntimeInfo.GPUResource.Name))],
		},
	}
}
