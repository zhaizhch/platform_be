package finetune

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"reflect"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

const (
	// DeepspeedField 参数结构体字段名常量
	DeepspeedField = "Deepspeed"
)

// buildModelAndDatasets mounts model and dataset volumes
func buildModelAndDatasets(jobVolumes *[]corev1.Volume, jobVolumesMounts *[]corev1.VolumeMount,
	req *pb.CreateFinetunesTaskRequest, simntpath string, trainDetail *entity.TrainDetailEntity,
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

	// Add model/dataset/share
	trainConfig := trainutils.GetTrainConfig()
	commonConfig := config.GetConfig().Common
	volumes, volumesMounts, err := crd.BuildVolumeAndVolumeMount(req.GetHeader(),
		trainDetail.TrainResults.ModelRevisions, trainDetail.TrainResults.DatasetVersionInfo,
		commonConfig.SharefsMethod, trainConfig.Pod.PVCName, trainDetail.TrainID.String())
	if err != nil {
		zap.S().Error("[Kubeflow Template] Failed to build volume", zap.Error(err))
		return fmt.Errorf("failed to build volume: %w", err)
	}
	*jobVolumes = append(*jobVolumes, *volumes...)
	*jobVolumesMounts = append(*jobVolumesMounts, *volumesMounts...)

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

// buildEnv sets environment variables
func buildEnv(
	jobContainer *corev1.Container,
	req *pb.CreateFinetunesTaskRequest,
	role string,
	trainConfig *config.TrainConfig,
	trainDetail *entity.TrainDetailEntity,
	total int32,
) error {
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}

	// 添加基本环境变量
	jobContainer.Env = append(jobContainer.Env, buildBasicEnvVars(req, total)...)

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
		Name: "DL_WORK_DIR",
		Value: filepath.Join(crd.Sep, hierarchy.WORKSPACE, req.GetHeader().GetUser().Username,
			hierarchy.JobResultPath),
	})

	// 添加运行时环境变量
	jobContainer.Env = append(jobContainer.Env, buildRuntimeEnvVars(req, trainDetail)...)

	return nil
}

// buildBasicEnvVars 构建基本环境变量
func buildBasicEnvVars(req *pb.CreateFinetunesTaskRequest, total int32) []corev1.EnvVar {
	var envVars []corev1.EnvVar

	envVars = append(envVars, corev1.EnvVar{
		Name:  "DL_JOB_FRAMEWORK",
		Value: v1.PyTorchJobDefaultContainerName,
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
				"%d", total),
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
	if trainDetail.TrainResults.RuntimeInfo.CondaEnv != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "DL_CONDA_ENV_NAME",
			Value: trainDetail.TrainResults.RuntimeInfo.CondaEnv,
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
	extractHyperParamsFromRequest(&trainDetail.HyperParameters, hyperParams, req.GetDistributionMode())
	// 合并ExtraParams
	mergeExtraParams(req.GetHyperParameters().GetExtraParams(), hyperParams)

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
	// 2025-12-08 处理optimization_method
	if req.GetHyperParameters().GetOptimizationMethod() == types.OptimizationMethodFA {
		hyperParams[types.OptimizationMethodFA] = "fa2"
	} else if req.GetHyperParameters().GetOptimizationMethod() == types.OptimizationMethodUnSloth {
		hyperParams[types.OptimizationMethodUnSlothKey] = true
	} else if req.GetHyperParameters().GetOptimizationMethod() == types.OptimizationMethodLigerKernel {
		hyperParams[types.OptimizationMethodLigerKernelKey] = true
	}

	// 2025-12-08 处理fsdp
	if req.GetDistributionMode() == api.FineTuneDistributeList[2] {
		hyperParams[api.FineTuneDistributeList[2]] = true
	}

	// 构建JSON结构
	params := map[string]any{
		"stage":           trainDetail.FineTuneType,
		"finetuning_type": trainDetail.FineTuneParameterStrategy,
		"params":          hyperParams,
		"pretrain_model": map[string]string{
			"id": trainDetail.TrainResults.ModelRevisions[0].ModelID,
			"path": filepath.Join(crd.Sep, hierarchy.WORKSPACE, hierarchy.JobModelPath,
				trainDetail.TrainResults.ModelRevisions[0].ModelID),
		},
		"datasets": crd.BuildDatasetsMap(trainDetail.TrainResults.DatasetVersionInfo),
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
func extractHyperParamsFromRequest(hyperParams *entity.HyperParameters,
	target map[string]interface{},
	distributeMode string,
) {
	// 检查输入参数
	if hyperParams == nil {
		return
	}

	// 使用反射处理所有字段
	hpValue := reflect.ValueOf(hyperParams).Elem()
	hpType := hpValue.Type()

	for i := 0; i < hpValue.NumField(); i++ {
		field := hpType.Field(i)
		fieldValue := hpValue.Field(i)

		// 跳过非导出字段
		if field.PkgPath != "" {
			continue
		}

		// 获取json标签
		jsonTag := field.Tag.Get("json")
		if jsonTag == "" {
			continue
		}
		jsonKey := strings.Split(jsonTag, ",")[0]

		// 特殊处理 Deepspeed 字段，保持嵌套结构
		if distributeMode == api.FineTuneDistributeList[1] &&
			field.Name == DeepspeedField &&
			fieldValue.Kind() == reflect.Ptr &&
			!fieldValue.IsNil() {
			target[jsonKey] = fieldValue.Interface()
			continue
		}

		// 处理其他结构体指针字段，将其字段提升到上一级
		if fieldValue.Kind() == reflect.Ptr && !fieldValue.IsNil() && fieldValue.Elem().Kind() == reflect.Struct {
			expandStructFields(fieldValue.Elem(), target)
			continue
		}

		// 处理普通的非结构体字段
		processRegularField(jsonKey, distributeMode, fieldValue, target)
	}
}

// expandStructFields 展开结构体字段到目标map中
func expandStructFields(elemValue reflect.Value, target map[string]interface{}) {
	elemType := elemValue.Type()

	for j := 0; j < elemValue.NumField(); j++ {
		elemField := elemType.Field(j)
		elemFieldValue := elemValue.Field(j)

		// 获取字段的json标签
		elemJSONTag := elemField.Tag.Get("json")
		if elemJSONTag == "" {
			continue
		}
		elemJSONKey := strings.Split(elemJSONTag, ",")[0]

		// 对于布尔类型字段，始终添加到结果中
		if elemField.Type.Kind() == reflect.Bool {
			target[elemJSONKey] = elemFieldValue.Interface()
		} else if !elemFieldValue.IsZero() { // 其他类型只处理非零值字段
			target[elemJSONKey] = elemFieldValue.Interface()
		}
	}
}

// processRegularField 处理普通字段
func processRegularField(jsonKey, distributeMode string,
	fieldValue reflect.Value,
	target map[string]interface{},
) {
	// 对Template字段做特殊处理，如果值为"None"则不加入字段
	if jsonKey == "template" {
		if templateValue, ok := fieldValue.Interface().(string); ok &&
			strings.EqualFold(strings.ToLower(templateValue), "none") {
			return
		}
	}
	// 对distribution_mode字段做特殊处理，不加入字段
	if jsonKey == "distribution_mode" {
		return
	}

	// 仅deepspeed模式下处理quantization_bit字段 未来可能都用
	if distributeMode != api.FineTuneDistributeList[1] {
		if jsonKey == "quantization_bit" {
			return
		}
	}

	// 只处理非零值字段
	if !fieldValue.IsZero() {
		target[jsonKey] = fieldValue.Interface()
	}
}

// mergeExtraParams 合并额外参数
func mergeExtraParams(extraParams *structpb.Struct, hyperParams map[string]interface{}) {
	if extraParams == nil {
		return
	}
	// 将struct pb.Struct转换为map[string]interface{}
	extraParamsMap := make(map[string]interface{})
	for k, v := range extraParams.Fields {
		// 特别处理布尔类型，确保它们保持布尔类型而不是转换为字符串
		// 检查是否为布尔类型（包括true和false）
		if _, ok := v.GetKind().(*structpb.Value_BoolValue); ok {
			extraParamsMap[k] = v.GetBoolValue()
			continue
		}

		// 其他类型使用默认的AsInterface()方法
		value := v.AsInterface()
		// 特殊处理字符串形式的布尔值
		str, ok := value.(string)
		if !ok {
			extraParamsMap[k] = value
			continue
		}

		if str == "true" {
			extraParamsMap[k] = true
		} else if str == "false" {
			extraParamsMap[k] = false
		} else {
			extraParamsMap[k] = value
		}
	}
	maps.Copy(hyperParams, extraParamsMap)

	// 删除 extra_params 结构本身，避免保留嵌套结构
	delete(hyperParams, "extra_params")
}
