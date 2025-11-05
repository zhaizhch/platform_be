package finetune

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// buildMetadata builds metadata for PyTorchJob
func buildMetadata(req *pb.CreateFinetunesTaskRequest,
	metadata *metav1.ObjectMeta,
	namespace string,
	trainDetail *entity.TrainDetailEntity,
) *metav1.ObjectMeta {
	currentTime := time.Now().Format("20060102150405")

	metadata.Name = fmt.Sprintf("ft-%s-%s", currentTime, trainDetail.TrainID)
	metadata.Namespace = namespace
	metadata.Labels["aipilot.bjuci.io/id"] = trainDetail.TrainID.String()
	metadata.Labels["aipilot.bjuci.io/project"] = req.GetHeader().GetContext().GetProjectId()
	metadata.Labels["aipilot.bjuci.io/user"] = strconv.FormatInt(req.GetHeader().GetUser().GetId(), 10)
	metadata.Labels["aipilot.bjuci.io/train-mode"] = req.RuntimeConfig.Strategy
	metadata.Labels["aipilot.bjuci.io/train-framework"] = v1.PyTorchJobKind
	metadata.Labels["aipilot.bjuci.io/model"] = trainDetail.TrainResults.ModelRevisions[0].SourceName

	return metadata
}

// buildModelAndDatasets mounts model and dataset volumes
func buildModelAndDatasets(jobVolumes *[]corev1.Volume, jobVolumesMounts *[]corev1.VolumeMount,
	req *pb.CreateFinetunesTaskRequest, root, simntpath, pvcName string, trainDetail *entity.TrainDetailEntity,
) error {
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}
	if len(req.GetTrainDatasets().GetDatasets()) == 0 {
		zap.S().Error("[Kubeflow Template] req.DatasetPVC is empty")
		return fmt.Errorf("req.DatasetPVC is empty")
	}

	size := math.Ceil(
		float64(
			req.GetRuntimeConfig().GetResourceGroups()[string(v1.PyTorchJobReplicaTypeWorker)].GetComputingResourceSpec().
				GetHostMemMib() /
				1024.0 / 2.0,
		),
	)
	// 检查并更新或添加dshm volume
	for i := range *jobVolumes {
		vol := &(*jobVolumes)[i] // 通过索引访问避免值拷贝
		if vol.Name == "dshm" {
			if vol.EmptyDir != nil {
				// 如果已存在dshm volume，则添加SizeLimit配置
				vol.EmptyDir.SizeLimit = resource.NewQuantity(
					int64(size)*trainutils.SizeLimit,
					resource.BinarySI,
				)
			}
			break
		}
	}

	// Add model volume
	modelVolume, modelVolumeMount, err := buildModelVolumeAndMount(trainDetail)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build model volume", zap.Error(err))
		return fmt.Errorf("failed to build model volume: %w", err)
	}
	*jobVolumes = append(*jobVolumes, *modelVolume)
	*jobVolumesMounts = append(*jobVolumesMounts, *modelVolumeMount)

	// Add model result volume
	modelResultVolume, modelResultVolumeMount, err := buildModelResultVolumeAndMount(trainDetail, root, pvcName)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build model result volume", zap.Error(err))
		return fmt.Errorf("failed to build model result volume: %w", err)
	}
	*jobVolumes = append(*jobVolumes, *modelResultVolume)
	*jobVolumesMounts = append(*jobVolumesMounts, *modelResultVolumeMount)

	// Add datasets volume
	jobVolumes, jobVolumesMounts, err = buildDatasetsVolumeAndMount(jobVolumes, jobVolumesMounts, trainDetail)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build datasets volume", zap.Error(err))
		return fmt.Errorf("failed to build datasets volume: %w", err)
	}

	// Add metrics secret
	secretVolumes, secretVolumesMounts, err := buildMetricsVolumeAndMount(trainDetail, simntpath)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build metrics secret", zap.Error(err))
		return fmt.Errorf("failed to build metrics secret: %w", err)
	}
	*jobVolumes = append(*jobVolumes, *secretVolumes)
	*jobVolumesMounts = append(*jobVolumesMounts, *secretVolumesMounts)

	return nil
}

// buildModelVolumeAndMount builds model volume and mount
func buildModelVolumeAndMount(trainDetail *entity.TrainDetailEntity) (*corev1.Volume, *corev1.VolumeMount, error) {
	protocolName, pvcName, subPath, err := util.ParsePVCUri(
		trainDetail.TrainResults.ModelRevisions[0].StoragePath,
	)
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to parse pvcUri", zap.Error(err))
		return nil, nil, fmt.Errorf("failed to parse pvcUri: %w", err)
	}

	var modelVolume corev1.Volume
	var modelVolumeMount corev1.VolumeMount

	if protocolName == api.StorageProtocolPVC {
		modelVolume = corev1.Volume{
			Name: api.ModelVolumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvcName,
				},
			},
		}

		modelVolumeMount = corev1.VolumeMount{
			Name:      api.ModelVolumeName,
			MountPath: api.ModelWorkspacePath + trainDetail.TrainResults.ModelRevisions[0].SourceName,
			SubPath:   subPath,
			ReadOnly:  true,
		}
	} else if protocolName == api.StorageProtocolHostPath {
		modelVolume = corev1.Volume{
			Name: api.ModelVolumeName,
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: trainDetail.TrainResults.ModelRevisions[0].StoragePath,
					Type: new(corev1.HostPathType),
				},
			},
		}
		*modelVolume.VolumeSource.HostPath.Type = corev1.HostPathDirectoryOrCreate

		modelVolumeMount = corev1.VolumeMount{
			Name:      api.ModelVolumeName,
			MountPath: api.ModelWorkspacePath + trainDetail.TrainResults.ModelRevisions[0].SourceName,
			ReadOnly:  true,
		}
	}

	return &modelVolume, &modelVolumeMount, nil
}

// buildModelResultVolumeAndMount builds model result volume and mount
func buildModelResultVolumeAndMount(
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

// buildDatasetsVolumeAndMount builds datasets volume and mount
func buildDatasetsVolumeAndMount(jobVolumes *[]corev1.Volume, jobVolumesMounts *[]corev1.VolumeMount,
	trainDetail *entity.TrainDetailEntity,
) (*[]corev1.Volume, *[]corev1.VolumeMount, error) {
	if trainDetail == nil {
		zap.S().Error("[Kubeflow Template] train is nil")
		return nil, nil, fmt.Errorf("req is nil")
	}
	if len(trainDetail.TrainResults.DatasetVersionInfo) == 0 {
		zap.S().Error("[Kubeflow Template] req.DatasetPVC is empty")
		return nil, nil, fmt.Errorf("req.DatasetPVC is empty")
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
		for _, dataset := range trainDetail.TrainResults.DatasetVersionInfo {
			datasetVolume := corev1.Volume{
				Name: api.DatasetsVolumeName,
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
					Name:      api.DatasetsVolumeName,
					MountPath: api.DatasetsWorkspacePath + util.TransToBase62(subPath, 8),
					ReadOnly:  true,
				}
				*jobVolumesMounts = append(*jobVolumesMounts, datasetVolumeMount)
			}
		}
	}

	return jobVolumes, jobVolumesMounts, nil
}

// buildMetricsVolumeAndMount builds metrics secret volume and mount
func buildMetricsVolumeAndMount(
	trainDetail *entity.TrainDetailEntity,
	simntpath string,
) (*corev1.Volume, *corev1.VolumeMount, error) {
	if trainDetail == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return nil, nil, fmt.Errorf("req is nil")
	}

	secretVolumes := corev1.Volume{
		Name: api.SecretVolumeName,
		VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{
				SecretName: fmt.Sprintf("ft-%s-secret", trainDetail.TrainID),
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

// buildContainers modifies container image
func buildContainers(jobContainer *corev1.Container, trainDetail *entity.TrainDetailEntity) error {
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

// buildBasicEnvVars 构建基本环境变量
func buildBasicEnvVars(req *pb.CreateFinetunesTaskRequest) []corev1.EnvVar {
	var envVars []corev1.EnvVar

	envVars = append(envVars, corev1.EnvVar{
		Name:  "DL_JOB_FRAMEWORK",
		Value: v1.PyTorchJobKind,
	})

	if req.GetRuntimeConfig().GetResourceGroups()[string(v1.PyTorchJobReplicaTypeWorker)].Replica == 0 {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "DL_JOB_NPROCS",
			Value: "0",
		})
	}

	envVars = append(envVars, []corev1.EnvVar{
		{
			Name: "DL_JOB_NPROCS",
			Value: fmt.Sprintf(
				"%d",
				req.GetRuntimeConfig().GetResourceGroups()[string(v1.PyTorchJobReplicaTypeWorker)].GetComputingResourceSpec().
					GetAcceleratorCount(),
			),
		},
		{
			Name: "DL_JOB_NNODES",
			Value: fmt.Sprintf(
				"%d",
				req.GetRuntimeConfig().GetResourceGroups()[string(v1.PyTorchJobReplicaTypeWorker)].GetReplica(),
			),
		},
		{
			Name: "DL_JOB_ACCEL",
			Value: req.GetRuntimeConfig().GetResourceGroups()[string(v1.PyTorchJobReplicaTypeWorker)].GetComputingResourceSpec().
				GetMachineModel(),
		},
	}...)

	return envVars
}

// buildJobParamsEnvVars 构建任务参数环境变量
func buildJobParamsEnvVars(
	req *pb.CreateFinetunesTaskRequest,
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
			Value: "BUILTIN-FINETUNE",
		},
	}...)

	base64Str, err := buildDLJobParamsWithBase64(req, trainDetail)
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

// buildElasticEnvVars 构建弹性训练环境变量
func buildElasticEnvVars(req *pb.CreateFinetunesTaskRequest) []corev1.EnvVar {
	var envVars []corev1.EnvVar

	if req.RuntimeConfig.Strategy == api.DeployStrategyList[3] {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "DL_JOB_ELASTIC",
			Value: "true",
		})
	}

	envVars = append(envVars, []corev1.EnvVar{
		{
			Name:  "DL_JOB_ELASTIC",
			Value: "false",
		},
	}...)

	return envVars
}

// buildConfigEnvVars 构建配置相关环境变量
func buildConfigEnvVars(trainConfig *config.TrainConfig) []corev1.EnvVar {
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

// buildRuntimeEnvVars 构建运行时环境变量
func buildRuntimeEnvVars(req *pb.CreateFinetunesTaskRequest, trainDetail *entity.TrainDetailEntity) []corev1.EnvVar {
	var envVars []corev1.EnvVar

	// 填充从Runtime拿到的补充环境变量
	if (req.GetRuntimeConfig().Envs) != nil &&
		len(req.GetRuntimeConfig().Envs) > 0 {
		for key, value := range req.GetRuntimeConfig().Envs {
			envVars = append(envVars, corev1.EnvVar{
				Name:  key,
				Value: value,
			})
		}
	}

	// Runtime 新增两个环境变量
	// 20250430
	if trainDetail.TrainResults.RuntimeInfo.CondaEnvname != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "DL_CONDA_ENV_NAME",
			Value: trainDetail.TrainResults.RuntimeInfo.CondaEnvname,
		})
	}

	if trainDetail.TrainResults.RuntimeInfo.CondaHome != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "DL_CONDA_HOME",
			Value: trainDetail.TrainResults.RuntimeInfo.CondaHome,
		})
	}

	return envVars
}

// buildEnv sets environment variables
func buildEnv(
	jobContainer *corev1.Container,
	req *pb.CreateFinetunesTaskRequest,
	role string,
	trainConfig *config.TrainConfig,
	trainDetail *entity.TrainDetailEntity,
) error {
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}

	// 添加基本环境变量
	jobContainer.Env = append(jobContainer.Env, buildBasicEnvVars(req)...)

	// 添加任务参数环境变量
	jobParamsEnvVars, err := buildJobParamsEnvVars(req, trainDetail, role)
	if err != nil {
		return err
	}
	jobContainer.Env = append(jobContainer.Env, jobParamsEnvVars...)

	// 添加弹性训练环境变量
	jobContainer.Env = append(jobContainer.Env, buildElasticEnvVars(req)...)

	// 添加配置环境变量
	jobContainer.Env = append(jobContainer.Env, buildConfigEnvVars(trainConfig)...)

	// DL_WORK_DIR -- the path which contains the user code
	jobContainer.Env = append(jobContainer.Env, corev1.EnvVar{
		Name:  "DL_WORK_DIR",
		Value: api.ModelResultWorkspacePath + trainDetail.TrainResults.ModelRevisions[0].SourceName,
	})

	// 添加运行时环境变量
	jobContainer.Env = append(jobContainer.Env, buildRuntimeEnvVars(req, trainDetail)...)

	return nil
}

// processLoraParams 处理LoraParameters结构体
func processLoraParams(fieldValue reflect.Value, hyperParams map[string]interface{}) {
	loraValue := fieldValue.Interface().(*pb.LoraParameters)
	if loraValue.LoraRank != 0 {
		hyperParams["lora_rank"] = loraValue.LoraRank
	}
	if loraValue.LoraAlpha != 0 {
		hyperParams["lora_alpha"] = loraValue.LoraAlpha
	}
	if loraValue.LoraDropout != 0 {
		hyperParams["lora_dropout"] = loraValue.LoraDropout
	}
	if loraValue.LoraTarget != "" {
		hyperParams["lora_target"] = loraValue.LoraTarget
	}
	if loraValue.AdditionalTarget != "" {
		hyperParams["additional_target"] = loraValue.AdditionalTarget
	}
}

// processInlineStruct 处理内联结构体字段
func processInlineStruct(field *reflect.StructField, fieldValue reflect.Value, hyperParams map[string]interface{}) {
	if fieldValue.Kind() == reflect.Struct {
		// 处理 LoraParameters 结构体
		if field.Name == "LoraParams" {
			processLoraParams(fieldValue, hyperParams)
		}
	}
}

// buildDLJobParamsWithBase64 构建DL_JOB_PARAMS
func buildDLJobParamsWithBase64(
	req *pb.CreateFinetunesTaskRequest,
	trainDetail *entity.TrainDetailEntity,
) (string, error) {
	// 	使用反射自动提取HyperParameters结构中的所有字段，无需手动维护
	// 自动处理json tag，使用tag指定的名称作为key
	// 自动跳过零值字段
	// 保留对ExtraParams的特殊处理
	// 保持了原有的模型、结果和数据集信息的处理逻辑
	// 使用反射自动提取所有超参数
	hyperParams := make(map[string]interface{})

	// 检查req和req.HyperParameters是否为nil
	if req == nil || req.HyperParameters == nil {
		zap.S().Warn("[Kubeflow Template] req or req.HyperParameters is nil")

		return "", errors.New("req or req.HyperParameters is nil")
	}
	extractHyperParamsFromRequest(req.HyperParameters, hyperParams)
	// 合并ExtraParams
	mergeExtraParams(req, hyperParams)

	// 2025-04-15 增加radio
	if req.TrainDatasets != nil {
		hyperParams["val_size"] = req.TrainDatasets.ValSize
	}
	// 2025-04-15 处理 warmup_steps 参数
	if steps, ok := hyperParams["warmup_steps"].(float64); ok {
		if steps > 1 {
			hyperParams["warmup_steps"] = math.Floor(steps)
		} else if steps < 0 {
			delete(hyperParams, "warmup_steps") // 移除无效值
		}
		// 0-1之间的值保持不变
	}

	// 构建JSON结构
	params := map[string]any{
		"stage":           trainDetail.FineTuneType,
		"finetuning_type": trainDetail.FineTuneParameterStrategy,
		"params":          hyperParams,
		"pretrain_model": map[string]string{
			"id":   trainDetail.TrainResults.ModelRevisions[0].SourceName,
			"path": api.ModelWorkspacePath + trainDetail.TrainResults.ModelRevisions[0].SourceName,
		},
		"datasets": buildDatasetsMap(trainDetail),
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

// extractHyperParamsFromRequest 从请求中提取超参数
func extractHyperParamsFromRequest(hyperParams *pb.HyperParameters, target map[string]interface{}) {
	hpValue := reflect.ValueOf(hyperParams)
	// 如果是指针，获取指向的元素
	if hpValue.Kind() == reflect.Ptr {
		hpValue = hpValue.Elem()
	}
	hpType := hpValue.Type()

	for i := range hpValue.NumField() {
		field := hpType.Field(i)
		fieldValue := hpValue.Field(i)

		// 跳过非导出字段
		if field.PkgPath != "" {
			continue
		}

		// 处理内联结构体
		if field.Anonymous || strings.Contains(field.Tag.Get("json"), ",inline") {
			processInlineStruct(&field, fieldValue, target)
			continue
		}

		// 处理普通字段
		if !fieldValue.IsZero() {
			jsonTag := field.Tag.Get("json")
			if jsonTag == "" {
				continue
			}
			jsonKey := strings.Split(jsonTag, ",")[0]
			target[jsonKey] = fieldValue.Interface()
		}
	}
}

// mergeExtraParams 合并额外参数
func mergeExtraParams(req *pb.CreateFinetunesTaskRequest, hyperParams map[string]interface{}) {
	if req.HyperParameters != nil && req.HyperParameters.ExtraParams != nil {
		// 将struct pb.Struct转换为map[string]interface{}
		extraParams := make(map[string]interface{})
		for k, v := range req.HyperParameters.ExtraParams.Fields {
			extraParams[k] = v.AsInterface()
		}
		maps.Copy(hyperParams, extraParams)
	}
}

// buildDatasetsMap 构建数据集映射
func buildDatasetsMap(trainDetail *entity.TrainDetailEntity) map[string]string {
	datasets := make(map[string]string)
	for _, dataset := range trainDetail.TrainResults.DatasetVersionInfo {
		_, _, datasetSubPath, _ := util.ParsePVCUri(dataset.StoragePath)

		datasets[util.TransToBase62(datasetSubPath, 8)] = api.DatasetsWorkspacePath + util.TransToBase62(
			datasetSubPath,
			8,
		)
	}
	return datasets
}

// buildResources 构建资源请求和限制
func buildResources(
	jobContainer *corev1.Container,
	req *pb.CreateFinetunesTaskRequest,
	trainConfig *config.TrainConfig,
) error {
	// 检查 req 是否为空
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}
	workerResources := req.GetRuntimeConfig().ResourceGroups[string(v1.PyTorchJobReplicaTypeWorker)].GetComputingResourceSpec()

	// 设置资源请求和限制
	jobContainer.Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", workerResources.GetCpuCores()*1000)),
			corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", workerResources.GetHostMemMib()/1024)),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", workerResources.GetCpuCores()*1000)),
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

		if req.RuntimeConfig.Strategy == api.DeployStrategyList[1] {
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
									Key:      "aipilot.bjuci.io/train",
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

// buildSecurityContext 构建安全上下文
func buildSecurityContext(securityContext **corev1.SecurityContext) {
	// 设置安全上下文
	*securityContext = &corev1.SecurityContext{
		Capabilities: &corev1.Capabilities{
			Add: []corev1.Capability{
				"IPC_LOCK",
			},
		},
	}
}
