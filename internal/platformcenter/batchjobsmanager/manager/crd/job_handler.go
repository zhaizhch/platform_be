package crd

import (
	"fmt"

	crdCommnon "gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
)

// buildModelAndDatasets builds model volumes and mounts for batch jobs
func buildModelAndDatasets(jobVolumes *[]corev1.Volume, jobVolumesMounts *[]corev1.VolumeMount,
	req *pb.CreateBatchJobRequest,
	storage, pvcName string, batchJob *entity.BatchJobsEntity,
) error {
	if req == nil {
		zap.S().Error("[Batch Job] req is nil")
		return fmt.Errorf("req is nil")
	}

	// Add model/dataset/share
	volumes, volumesMounts, err := crdCommnon.BuildVolumeAndVolumeMount(req.GetHeader(),
		batchJob.RunResult.ModelRevisions, batchJob.RunResult.DatasetVersionInfo,
		storage, pvcName, batchJob.JobID.String())
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build volume", zap.Error(err))
		return fmt.Errorf("failed to build volume: %w", err)
	}
	*jobVolumes = append(*jobVolumes, *volumes...)
	*jobVolumesMounts = append(*jobVolumesMounts, *volumesMounts...)

	return nil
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
