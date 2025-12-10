// Package crd 提供Kubeflow CRD 相关公共功能
package crd

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
)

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
				SecretName: fmt.Sprintf("train-secret-%s", trainDetail.TrainID),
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
	return nil
}

// BuildJobParamsEnvVars 构建任务参数环境变量
func BuildJobParamsEnvVars(
	trainDetail *entity.TrainDetailEntity,
	role string,
) ([]corev1.EnvVar, error) {
	var envVars []corev1.EnvVar

	var trainCodeAddr string
	if trainDetail.TrainCode.CodeSource == types.CodeSourceList[2] {
		trainCodeAddr = "BUILTIN-TRAINING"
	} else {
		trainCodeAddr = trainDetail.TrainCode.CodeAddress
	}

	envVars = append(envVars, []corev1.EnvVar{
		{
			Name:  "DL_USER_CMD",
			Value: trainDetail.TrainCode.LaunchCmd,
		},
		{
			Name:  "DL_TRAIN_CODE",
			Value: trainCodeAddr,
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

// BuildDLJobParamsWithBase64 构建DL_JOB_PARAMS
func BuildDLJobParamsWithBase64(
	trainDetail *entity.TrainDetailEntity,
) (string, error) {
	// 构建JSON结构
	params := map[string]any{
		"params":         trainDetail.RuntimeConfig.Envs,
		"pretrain_model": crd.BuildModelsMap(trainDetail.TrainResults.ModelRevisions),
		"datasets":       crd.BuildDatasetsMap(trainDetail.TrainResults.DatasetVersionInfo),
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
func AddDLWorkDirEnvVar(container *corev1.Container, userName string) {
	if container == nil {
		return
	}
	// DL_WORK_DIR -- the path which contains the user code
	container.Env = append(container.Env, corev1.EnvVar{
		Name: "DL_WORK_DIR",
		Value: filepath.Join(crd.Sep, hierarchy.WORKSPACE, userName,
			hierarchy.JobResultPath),
	})
}

// CalculateNodeTotal 计算job节点总数
func CalculateNodeTotal(req *pb.TrainingRuntimeConfig) (int32, error) {
	nodeTotal := int32(0)
	if req.GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)] != nil &&
		req.GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].GetReplica() > 0 {
		if req.GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].Replica > 1 {
			return 0, fmt.Errorf("pytorch job master replica must be 1")
		}
		nodeTotal += req.GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].GetReplica()
	}
	if req.GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)] != nil &&
		req.GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica() > 0 {
		nodeTotal += req.GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].Replica
	}

	if nodeTotal == 0 {
		return 0, fmt.Errorf("pytorch job node total must be greater than 0")
	}

	return nodeTotal, nil
}
