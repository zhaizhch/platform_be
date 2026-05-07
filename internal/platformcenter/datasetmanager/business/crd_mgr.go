package business

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/faulttolerance"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/utils"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

var (
	factoryOnce sync.Once
	factory     *runtime.FactoryWithAdapter
	factoryErr  error
)

// getFactory 获取单例工厂实例
func getFactory() (*runtime.FactoryWithAdapter, error) {
	factoryOnce.Do(func() {
		factory, factoryErr = runtime.NewFactoryWithAdapter("./template")
	})
	return factory, factoryErr
}

// BuildPreprocessK8sJob 构建预处理任务的K8s Job对象
func BuildPreprocessK8sJob(
	ctx context.Context,
	jobCtx *PreprocessK8sJobCreationContext,
) (*batchv1.Job, error) {
	log := trace.GetLogger(ctx)
	// 构建参数
	params := buildPreprocessJobParams(jobCtx)

	// 获取运行时工厂实例
	factory, err := getFactory()
	if err != nil {
		return nil, fmt.Errorf("failed to get runtime factory: %w", err)
	}

	// 渲染模版
	jobBytes, err := factory.GetTemplateBytes("preprocess-job/preprocess_job_default", params)
	if err != nil {
		return nil, fmt.Errorf("failed to generate job template: %w", err)
	}

	// 调试：打印生成的YAML内容
	log.Debugf("Generated basic job YAML content:\n%s", string(jobBytes))

	// 将YAML转换为JSON
	jsonBytes, err := yaml.YAMLToJSON(jobBytes)
	if err != nil {
		// 更详细的错误信息
		return nil, fmt.Errorf("failed to convert YAML to JSON: %w\nYAML content: %s", err, string(jobBytes))
	}

	// 解析Job对象
	var job batchv1.Job
	if err := json.Unmarshal(jsonBytes, &job); err != nil {
		return nil, fmt.Errorf("failed to unmarshal job: %w", err)
	}

	// 设置Namespace
	job.Namespace = env.GetNamespace()

	// 设置Volcano Queue Annotation
	if job.Spec.Template.Annotations == nil {
		job.Spec.Template.Annotations = make(map[string]string)
	}
	if jobCtx.QueueID.String() != "" {
		job.Spec.Template.Annotations[types.QueueNameAnnotation] = jobCtx.QueueID.String()
	}

	// 设置PriorityClassName
	var priority string
	var machineModel string
	if jobCtx.ComputingQuota != nil {
		priority = jobCtx.ComputingQuota.Priority
		if jobCtx.ComputingQuota.ComputingResourceSpec != nil {
			machineModel = jobCtx.ComputingQuota.ComputingResourceSpec.MachineModel
		}
	}
	job.Spec.Template.Spec.PriorityClassName = types.GetPriorityClassName(priority)
	if job.Spec.Template.Spec.Priority == nil {
		if p, ok := types.PriorityClassRepo[job.Spec.Template.Spec.PriorityClassName]; ok {
			job.Spec.Template.Spec.Priority = &p
		}
	}

	// 设置Affinity（预处理任务不支持自动容错，固定为 false）
	addNodeAffinity(&job, machineModel, false)

	// 配置Volumes和Mounts
	if err := configureJobVolumes(ctx, &job, jobCtx); err != nil {
		return nil, fmt.Errorf("failed to configure job volumes: %w", err)
	}

	// 调试：打印最终构建的Job对象
	if finalJobBytes, err := yaml.Marshal(job); err == nil {
		log.Debugf("Final constructed Job object:\n%s", string(finalJobBytes))
	}

	return &job, nil
}

// configureJobVolumes 配置Job的Volumes和Mounts
func configureJobVolumes(ctx context.Context, job *batchv1.Job, jobCtx *PreprocessK8sJobCreationContext) error {
	log := trace.GetLogger(ctx)
	// 设置Volumes和Mounts
	if job.Spec.Template.Spec.Volumes == nil {
		job.Spec.Template.Spec.Volumes = make([]corev1.Volume, 0)
	}
	if len(job.Spec.Template.Spec.Containers) > 0 {
		if job.Spec.Template.Spec.Containers[0].VolumeMounts == nil {
			job.Spec.Template.Spec.Containers[0].VolumeMounts = make([]corev1.VolumeMount, 0)
		}
	}

	// 定义需要挂载的路径
	type pathInfo struct {
		path            string
		fullStoragePath string
		name            string
		mountPath       string
		readOnly        bool
		hostPathType    corev1.HostPathType
	}

	cfg := config.GetConfig()
	sep := string(filepath.Separator)
	var paths []pathInfo

	if jobCtx.InputPath != "" {
		paths = append(paths, pathInfo{
			path:            jobCtx.InputPath,
			fullStoragePath: utils.ConstructFullStoragePath(jobCtx.InputPath, &cfg.Common),
			name:            "dataset-" + jobCtx.OriginalVersionID.String(),
			mountPath: filepath.Join(
				sep,
				hierarchy.WORKSPACE,
				hierarchy.JobDatasetsPath,
				jobCtx.OriginalVersionID.String(),
			),
			readOnly:     true,
			hostPathType: corev1.HostPathDirectory,
		})
	}

	if jobCtx.OutputPath != "" {
		paths = append(paths, pathInfo{
			path:            jobCtx.OutputPath,
			fullStoragePath: utils.ConstructFullStoragePath(jobCtx.OutputPath, &cfg.Common),
			name:            "output-" + jobCtx.PreprocessJobID.String(),
			mountPath:       filepath.Join(sep, hierarchy.WORKSPACE, "output", jobCtx.PreprocessJobID.String()),
			readOnly:        false,
			hostPathType:    corev1.HostPathDirectoryOrCreate,
		})
	}

	if jobCtx.SoftLinkPath != "" {
		paths = append(paths, pathInfo{
			path:            jobCtx.SoftLinkPath,
			fullStoragePath: utils.ConstructFullStoragePath(jobCtx.SoftLinkPath, &cfg.Common),
			name:            "softlink-" + jobCtx.PreprocessJobID.String(),
			mountPath:       filepath.Join(sep, hierarchy.WORKSPACE, "softlink", jobCtx.PreprocessJobID.String()),
			readOnly:        false,
			hostPathType:    corev1.HostPathDirectoryOrCreate,
		})
	}

	for _, p := range paths {
		protocolName, claimName, subPath, err := util.ParseStorageURI(p.fullStoragePath)
		if err != nil {
			log.Errorf("Failed to parse storage URI %s: %v", p.fullStoragePath, err)
			return fmt.Errorf("failed to parse storage URI: %w", err)
		}

		hpt := p.hostPathType
		volume, mount, err := addVolumeAndMount(&volumeMountConfig{
			name:         p.name,
			mountPath:    p.mountPath,
			subPath:      subPath,
			protocol:     protocolName,
			claimName:    claimName,
			hostPath:     subPath,
			readOnly:     p.readOnly,
			hostPathType: &hpt,
		})
		if err != nil {
			return fmt.Errorf("failed to add volume and mount: %w", err)
		}

		job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, *volume)
		if len(job.Spec.Template.Spec.Containers) > 0 {
			job.Spec.Template.Spec.Containers[0].VolumeMounts = append(
				job.Spec.Template.Spec.Containers[0].VolumeMounts,
				*mount,
			)
		}
	}
	return nil
}

// addNodeAffinity 添加节点硬亲和性到Job规格
// 当 Common.NodeAffinity 启用且存在机型或配置中的静态标签时，设置 requiredDuringSchedulingIgnoredDuringExecution。
//
// 函数结束前始终合并 node/gpu 不可用标签硬亲和（faulttolerance.MergeUnavailableLabelHardAffinity；GPU 由 types.PodSpecRequestsAccelerator 根据 Pod 资源判定），
// 并根据 enableAutoFaultTolerance 设置或清除自动容错 label。
func addNodeAffinity(job *batchv1.Job, machineModel string, enableAutoFaultTolerance bool) {
	cfg := config.GetConfig()
	if cfg != nil && cfg.Common.NodeAffinity.Enabled {
		labels := cloneStringMap(cfg.Common.NodeAffinity.Labels)
		if machineModel != "" {
			labels[types.MachineModelLabel] = machineModel
		}
		setBatchJobRequiredNodeAffinity(job, labels)
	}

	tpl := &job.Spec.Template
	if tpl.Spec.Affinity == nil {
		tpl.Spec.Affinity = &corev1.Affinity{}
	}
	// 业务保证数据预处理任务都是非GPU任务，所以GPU为false
	faulttolerance.MergeUnavailableLabelHardAffinity(tpl.Spec.Affinity,
		false)
	faulttolerance.ApplyEnableAutoFaultToleranceLabel(&job.Spec.Template, enableAutoFaultTolerance)
}

func cloneStringMap(src map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range src {
		out[k] = v
	}
	return out
}

func setBatchJobRequiredNodeAffinity(job *batchv1.Job, labels map[string]string) {
	if len(labels) == 0 {
		return
	}
	tpl := &job.Spec.Template
	if tpl.Spec.Affinity == nil {
		tpl.Spec.Affinity = &corev1.Affinity{}
	}
	if tpl.Spec.Affinity.NodeAffinity == nil {
		tpl.Spec.Affinity.NodeAffinity = &corev1.NodeAffinity{}
	}
	matchExpressions := make([]corev1.NodeSelectorRequirement, 0, len(labels))
	for key, value := range labels {
		matchExpressions = append(matchExpressions, corev1.NodeSelectorRequirement{
			Key:      key,
			Operator: corev1.NodeSelectorOpIn,
			Values:   []string{value},
		})
	}
	tpl.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution = &corev1.NodeSelector{
		NodeSelectorTerms: []corev1.NodeSelectorTerm{
			{MatchExpressions: matchExpressions},
		},
	}
}

// getCPUAndMemoryFromRequest 从请求中获取CPU核数和内存大小
func getCPUAndMemoryFromRequest(computingQuota *pbcommon.ComputingQuotaItem) (int, int) {
	// 默认值
	cpuCores := constants.DefaultCPUCores
	memoryGB := constants.DefaultMemoryGB

	if computingQuota == nil || computingQuota.ComputingResourceSpec == nil {
		return cpuCores, memoryGB
	}

	// 获取CPU核心数
	if cores := int(computingQuota.ComputingResourceSpec.CpuCores); cores > 0 {
		cpuCores = cores
	}
	// 获取内存大小 (MiB -> GB)
	if memMiB := int(computingQuota.ComputingResourceSpec.HostMemMib); memMiB > 0 {
		memoryGB = memMiB / 1024
		if memoryGB < constants.DefaultMemoryGB {
			memoryGB = constants.DefaultMemoryGB
		}
	} else {
		// 如果没有指定内存，默认每核1GB
		memoryGB = cpuCores
	}

	return cpuCores, memoryGB
}

// buildPreprocessJobParams 构建预处理任务的参数
func buildPreprocessJobParams(
	cTxc *PreprocessK8sJobCreationContext,
) map[string]any {
	// 从请求中获取CPU核数和内存
	CpuCores, memoryGB := getCPUAndMemoryFromRequest(cTxc.ComputingQuota) //nolint:revive // protobuf field name

	sep := string(filepath.Separator)
	inputMountPath := ""
	if cTxc.InputPath != "" {
		inputMountPath = filepath.Join(
			sep,
			hierarchy.WORKSPACE,
			hierarchy.JobDatasetsPath,
			cTxc.OriginalVersionID.String(),
		)
	}

	outputMountPath := ""
	if cTxc.OutputPath != "" {
		outputMountPath = filepath.Join(sep, hierarchy.WORKSPACE, "output", cTxc.PreprocessJobID.String())
	}

	softLinkMountPath := ""
	if cTxc.SoftLinkPath != "" {
		softLinkMountPath = filepath.Join(sep, hierarchy.WORKSPACE, "softlink", cTxc.PreprocessJobID.String())
	}

	// 构建参数映射
	params := map[string]any{
		"preprocess_id":   cTxc.PreprocessJobID.String(),
		"organization_id": cTxc.OrgID.String(),
		"project_id":      cTxc.ProjID.String(),
		"user_id":         fmt.Sprintf("%d", cTxc.UserID),
		"dataset_id":      cTxc.OriginalDatasetID.String(),
		"version_id":      cTxc.OriginalVersionID.String(),
		"input_path":      inputMountPath,
		"output_path":     outputMountPath,
		"soft_link_path":  softLinkMountPath,
		"format":          string(cTxc.OriginalDataset.Dataset.Format),
		"category":        string(cTxc.OriginalDataset.Dataset.Category),
		"purpose":         cTxc.OriginalDataset.Dataset.Purpose,
		"cpu_cores":       fmt.Sprintf("%d", CpuCores),
		"memory_gb":       fmt.Sprintf("%d", memoryGB),
	}

	return params
}

// volumeMountConfig 包含创建卷和挂载点所需的信息
type volumeMountConfig struct {
	name         string
	mountPath    string
	subPath      string
	protocol     string
	claimName    string
	hostPath     string
	readOnly     bool
	hostPathType *corev1.HostPathType
}

// addVolumeAndMount 根据配置添加卷和挂载点
func addVolumeAndMount(config *volumeMountConfig) (*corev1.Volume, *corev1.VolumeMount, error) {
	volume := corev1.Volume{
		Name: config.name,
	}

	switch config.protocol {
	case types.StorageProtocolPVC:
		volume.VolumeSource = corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
				ClaimName: config.claimName,
			},
		}
	case types.StorageProtocolHostPath:
		volume.VolumeSource = corev1.VolumeSource{
			HostPath: &corev1.HostPathVolumeSource{
				Path: config.hostPath,
				Type: config.hostPathType,
			},
		}
	default:
		return nil, nil, fmt.Errorf("unsupported storage protocol: %s", config.protocol)
	}

	mount := corev1.VolumeMount{
		Name:      config.name,
		MountPath: config.mountPath,
		ReadOnly:  config.readOnly,
	}

	return &volume, &mount, nil
}
