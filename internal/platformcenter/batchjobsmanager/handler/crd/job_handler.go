package crd

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	crdCommnon "gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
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
		storage, pvcName, batchJob.JobID.String(), strings.ToLower(string(types.WorkloadTypeBatchInfer)))
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build volume", zap.Error(err))
		return fmt.Errorf("failed to build volume: %w", err)
	}

	// 仅低代码模式下使用
	if !req.GetIsExpertMode() {
		// 添加模型挂载路径，去除modelId层级
		modelPath := filepath.Join(crdCommnon.Sep, hierarchy.WORKSPACE, hierarchy.JobModelPath)
		for i := range *volumesMounts {
			if strings.HasPrefix((*volumesMounts)[i].Name, "model-") {
				// 将/workspace/model/modelId/改为/workspace/model/
				(*volumesMounts)[i].MountPath = modelPath
			}
		}
	}

	*jobVolumes = append(*jobVolumes, *volumes...)
	*jobVolumesMounts = append(*jobVolumesMounts, *volumesMounts...)

	return nil
}

// buildContainers modifies container image for batch jobs
func buildContainers(jobContainer *corev1.Container,
	trainDetail *entity.BatchJobsEntity,
) error {
	if trainDetail == nil {
		zap.S().Error("[Batch Job] trainDetail is nil")
		return fmt.Errorf("trainDetail is nil")
	}
	if trainDetail.RunResult.RuntimeInfo.Image == "" {
		zap.S().Error("[Kubeflow Template] req.Image is empty")
		return fmt.Errorf("req.Image is empty")
	}

	jobContainer.Image = trainDetail.RunResult.RuntimeInfo.Image
	return nil
}

// buildEnv sets environment variables for batch jobs
func buildEnv(
	jobContainer *corev1.Container,
	req *pb.CreateBatchJobRequest,
	role, jobID string,
) error {
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}

	// 添加任务参数环境变量
	jobParamsEnvVars, err := buildJobParamsEnvVars(req, role, jobID)
	if err != nil {
		return err
	}
	jobContainer.Env = append(jobContainer.Env, jobParamsEnvVars...)

	// 音频模型增加环境变量
	if req.GetInputDataType() == data.InferOfflineTypeList[1] {
		jobContainer.Env = append(jobContainer.Env, corev1.EnvVar{
			Name:  types.EnvVLLMWorkerMultiProcMethod,
			Value: types.DefaultVLLMWorkerMultiProcMethod,
		})
	}

	// 专家模式增加如下公共环境变量
	if req.GetIsExpertMode() {
		crdCommnon.AddCommonEnv(jobContainer,
			req.GetDatasetsConfig(),
			req.GetModelConfig(),
			req.GetHeader().GetUser().GetUsername(), req.GetRuntimeConfig().GetEnvs(), jobID)
	} else {
		crdCommnon.AddEnvByExtraMap(jobContainer, req.GetRuntimeConfig().GetEnvs())
	}

	return nil
}

// buildJobParamsEnvVars builds job parameters environment variables for batch jobs
func buildJobParamsEnvVars(
	req *pb.CreateBatchJobRequest,
	role, jobID string,
) ([]corev1.EnvVar, error) {
	var envVars []corev1.EnvVar

	var trainCodeAddr string
	if req.GetTrainCodeConfig().GetCodeSource() != types.CodeSourceList[0] {
		trainCodeAddr = types.DefaultDLTrainCode
	} else {
		trainCodeAddr = req.GetTrainCodeConfig().GetCodeAddress()
	}

	envVars = append(envVars, []corev1.EnvVar{
		{
			Name:  types.EnvDLTrainCode,
			Value: trainCodeAddr,
		},
		{
			Name:  types.EnvDLJobRole,
			Value: role,
		},
	}...)

	// 低代码模式
	if !req.GetIsExpertMode() {
		base64Str, err := buildDLJobParamsWithBase64(req, jobID)
		if err != nil {
			zap.S().Error("[Kubeflow Template] Failed to build DL_JOB_PARAMS", zap.Error(err))
			return nil, fmt.Errorf("failed to build DL_JOB_PARAMS: %w", err)
		}
		cmd := fmt.Sprintf(config.GetConfig().Train.Runtime.InferCmd, req.GetInputDataType())

		envVars = append(envVars, []corev1.EnvVar{
			{
				Name:  types.EnvDLJobParams,
				Value: base64Str,
			},
			{
				Name:  types.EnvDLUserCmd,
				Value: cmd,
			},
		}...)
	} else {
		envVars = append(envVars, []corev1.EnvVar{
			{
				Name:  types.EnvDLUserCmd,
				Value: req.GetTrainCodeConfig().GetLaunchCmd(),
			},
		}...)
	}

	return envVars, nil
}

// buildDLJobParamsWithBase64 构建DL_JOB_PARAMS
func buildDLJobParamsWithBase64(
	req *pb.CreateBatchJobRequest, jobID string,
) (string, error) {
	// 构建JSON结构
	inputPath := filepath.Join(crdCommnon.Sep, hierarchy.WORKSPACE,
		hierarchy.JobDatasetsPath, req.GetDatasetsConfig()[0].GetId())
	outputPath := hierarchy.GenerateContainerPath(hierarchy.UserResult, req.GetHeader().GetUser().GetUsername(),
		jobID)
	params := map[string]any{
		types.ParamInputPath:  inputPath,
		types.ParamOutputPath: outputPath,
	}

	if req.GetSystemPrompt() != "" {
		params[types.ParamSystemPrompt] = req.GetSystemPrompt()
	}

	if req.GetInputDataType() != data.InferOfflineTypeList[0] &&
		req.GetUserPrompt() != "" {
		params[types.ParamUserPrompt] = req.GetUserPrompt()
	}

	// 添加params结构
	params[types.ParamParams] = map[string]interface{}{
		types.ParamGpuMemoryUtilization: types.DefaultGpuMemoryUtilization,
	}

	// 添加sampling_params结构
	params[types.ParamSamplingParams] = map[string]interface{}{
		types.ParamMaxTokens: types.DefaultMaxTokens,
	}

	extraParams := make(map[string]interface{})
	// 合并ExtraParams
	crdCommnon.MergeExtraParams(req.GetRuntimeConfig().GetExtraParams(), extraParams)
	params[types.ParamParams] = extraParams

	// 转换为JSON字符串
	jsonData, err := json.Marshal(params)
	if err != nil {
		return "", fmt.Errorf("failed to marshal JSON: %w", err)
	}

	// 转换为Base64
	base64Str := base64.StdEncoding.EncodeToString(jsonData)

	return base64Str, nil
}
