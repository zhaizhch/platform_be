// Package crd provides CRD related functions
package crd

import (
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/faulttolerance"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	quotaapi "gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/spf13/cast"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Sep 分隔符
const (
	Sep = string(filepath.Separator)
)

// BuildRunPolicy 构建运行策略
func BuildRunPolicy(runPolicy *v1.RunPolicy, queueID, priority string) error {
	if queueID == "" {
		return fmt.Errorf("queueID is empty")
	}

	runPolicy.SchedulingPolicy = &v1.SchedulingPolicy{
		Queue:         queueID,
		PriorityClass: types.GetPriorityClassName(priority),
	}
	runPolicy.CleanPodPolicy = v1.CleanPodPolicyPointer(v1.CleanPodPolicyRunning)

	return nil
}

// BuildPyTorchElasticPolicy 构建 PyTorchJob.spec.elasticPolicy 默认值（Torch elastic / 容错）。
// rendezvousID 使用训练任务唯一 ID（train_id），对应 rdzvId。
// hasMaster：存在 Master 副本时 rdzvHost 为 {jobName}-master-0；否则为 {jobName}-worker-0。
func BuildPyTorchElasticPolicy(jobName, rendezvousID string, totalReplicas int32, hasMaster bool) *v1.ElasticPolicy {
	if totalReplicas <= 0 || jobName == "" || rendezvousID == "" {
		return nil
	}
	minR := totalReplicas
	maxR := totalReplicas
	maxRestart := int32(math.MaxInt32)
	// 与 Kubeflow training-operator 中 PyTorchJob 默认通信端口一致（v1.PyTorchJobDefaultPort）。
	rdzvPort := int32(v1.PyTorchJobDefaultPort)
	be := v1.BackendC10D
	rdzvSuffix := "worker-0"
	if hasMaster {
		rdzvSuffix = "master-0"
	}
	host := fmt.Sprintf("%s-%s", jobName, rdzvSuffix)
	id := rendezvousID
	return &v1.ElasticPolicy{
		MinReplicas: &minR,
		MaxReplicas: &maxR,
		MaxRestarts: &maxRestart,
		RDZVBackend: &be,
		RDZVPort:    &rdzvPort,
		RDZVHost:    &host,
		RDZVID:      &id,
	}
}

// BuildMetadata builds metadata for batch jobs
func BuildMetadata(header *pbcommon.Header,
	metadata *metav1.ObjectMeta,
	namespace string,
	jobID string,
	runtimeType string,
	framework string,
	modelSourceName string,
) *metav1.ObjectMeta {
	if header == nil {
		zap.S().Error("[Batch Job] req is nil")
		return nil
	}
	metadata.Name = fmt.Sprintf("%s-%s", strings.ReplaceAll(strings.ToLower(runtimeType),
		"_", "-"), jobID)
	metadata.Namespace = namespace
	metadata.Labels["aipilot.bjuci.io/id"] = jobID
	metadata.Labels["aipilot.bjuci.io/project"] = header.GetContext().GetProjectId()
	metadata.Labels["aipilot.bjuci.io/user"] = strconv.FormatInt(header.GetUser().GetId(), 10)
	metadata.Labels["aipilot.bjuci.io/runtime-type"] = runtimeType
	metadata.Labels["aipilot.bjuci.io/train-framework"] = framework
	if modelSourceName != "" {
		metadata.Labels["aipilot.bjuci.io/model-source"] = modelSourceName
	}

	return metadata
}

// BuildResources 构建资源请求和限制
func BuildResources(
	jobContainer *corev1.Container,
	resources *pbcommon.ComputingResourceSpec,
	model *pbquota.PhysicalMachineModel,
	nodeTotal int32,
) error {
	// 检查 req 是否为空
	if resources == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return fmt.Errorf("req is nil")
	}

	// 设置资源请求和限制
	jobContainer.Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse(fmt.Sprintf("%dm",
				resources.GetCpuCores()*1000)),
			corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi",
				resources.GetHostMemMib()/1024)),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse(fmt.Sprintf("%dm",
				resources.GetCpuCores()*1000)),
			corev1.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi",
				resources.GetHostMemMib()/1024)),
		},
	}

	// 如果有GPU资源，添加GPU请求和限制
	if resources.GetAcceleratorCount() > 0 {
		return buildGPUResources(jobContainer, resources, model, nodeTotal)
	}

	return nil
}

// buildGPUResources 构建GPU资源请求和限制
func buildGPUResources(
	jobContainer *corev1.Container,
	resources *pbcommon.ComputingResourceSpec,
	model *pbquota.PhysicalMachineModel,
	nodeTotal int32,
) error {
	// 获取加速器类型，这里假设通过machine_model判断
	vendor := model.GetResourceDetail().GetVendor()
	if strings.Contains(strings.ToLower(vendor), types.AccelVendorNvidia) {
		// 假设默认的GPU资源名称
		gpuResource := corev1.ResourceName(model.GetResourceDetail().GetAcceleratorResourceName())
		jobContainer.Resources.Requests[gpuResource] = resource.MustParse(
			fmt.Sprintf("%d", resources.GetAcceleratorCount()),
		)
		jobContainer.Resources.Limits[gpuResource] = resource.MustParse(
			fmt.Sprintf("%d", resources.GetAcceleratorCount()),
		)
	} else if strings.Contains(strings.ToLower(vendor), types.AccelVendorIluvatar) {
		// 添加显存资源（假设默认值）
		if model.GetResourceDetail().GetDeviceMemUnitMib() > 0 &&
			model.GetResourceDetail().GetDeviceMemResourceName() != "" {
			// iluvatar.ai/BI-V150.Core: 100
			gpuCoreResource := corev1.ResourceName(model.GetResourceDetail().GetAcceleratorResourceName())
			jobContainer.Resources.Requests[gpuCoreResource] = resource.MustParse(fmt.Sprintf("%d",
				resources.GetAcceleratorCount()*100))
			jobContainer.Resources.Limits[gpuCoreResource] = resource.MustParse(fmt.Sprintf("%d",
				resources.GetAcceleratorCount()*100))
			// iluvatar.ai/BI-V150.Mem: 128
			gpuMemResource := corev1.ResourceName(model.GetResourceDetail().GetDeviceMemResourceName())
			jobContainer.Resources.Requests[gpuMemResource] = resource.MustParse(fmt.Sprintf("%d",
				int64(resources.GetAcceleratorCount())*model.GetResourceDetail().GetDeviceMemUnitMib()))
			jobContainer.Resources.Limits[gpuMemResource] = resource.MustParse(fmt.Sprintf("%d",
				int64(resources.GetAcceleratorCount())*model.GetResourceDetail().GetDeviceMemUnitMib()))
		} else {
			gpuCoreResource := corev1.ResourceName(model.GetResourceDetail().GetAcceleratorResourceName())
			jobContainer.Resources.Requests[gpuCoreResource] = resource.MustParse(fmt.Sprintf("%d",
				resources.GetAcceleratorCount()))
			jobContainer.Resources.Limits[gpuCoreResource] = resource.MustParse(fmt.Sprintf("%d",
				resources.GetAcceleratorCount()))

		}
	}

	if nodeTotal > 1 {
		// 如果是多节点训练，则添加显存资源请求和限制
		conf := config.GetConfig().Common
		// 如果是多节点训练，则添加RDMA资源请求和限制
		jobContainer.Resources.Requests[corev1.ResourceName(conf.RDMA.Resource)] = resource.MustParse(fmt.Sprintf("%d",
			conf.RDMA.Unit))
		jobContainer.Resources.Limits[corev1.ResourceName(conf.RDMA.Resource)] = resource.MustParse(fmt.Sprintf("%d",
			conf.RDMA.Unit))
	}

	return nil
}

// BuildAffinity 构建亲和性
// 包含Pod亲和性（多节点训练时将同一任务的Pod调度到同一主机）和节点亲和性（基于机型标签和故障节点排除）
func BuildAffinity(podTemplateSpec *corev1.PodTemplateSpec,
	taskID, machineModel string,
	isGPUWorkload, enableAutoFaultTolerance bool,
) error {
	// 检查 taskID 是否为空
	if taskID == "" {
		zap.S().Error("[Kubeflow Template] taskID is empty")
		return fmt.Errorf("taskID is empty")
	}

	// 初始化 Affinity
	if podTemplateSpec.Spec.Affinity == nil {
		podTemplateSpec.Spec.Affinity = &corev1.Affinity{}
	}

	// 1. 设置节点亲和性：基于配置和机型标签
	addNodeAffinity(podTemplateSpec.Spec.Affinity, machineModel)

	// 2. 合并故障节点排除规则
	faulttolerance.MergeUnavailableLabelHardAffinity(podTemplateSpec.Spec.Affinity, isGPUWorkload)

	// 3. 设置自动容错标签
	faulttolerance.ApplyEnableAutoFaultToleranceLabel(podTemplateSpec, enableAutoFaultTolerance)

	return nil
}

// addNodeAffinity 添加节点硬亲和性
// 当 Common.NodeAffinity 启用且存在机型或配置中的静态标签时，设置 requiredDuringSchedulingIgnoredDuringExecution
func addNodeAffinity(affinity *corev1.Affinity, machineModel string) {
	cfg := config.GetConfig()
	if cfg == nil || !cfg.Common.NodeAffinity.Enabled {
		return
	}

	labels := cloneStringMap(cfg.Common.NodeAffinity.Labels)
	if machineModel != "" {
		labels[types.MachineModelLabel] = machineModel
	}

	if len(labels) == 0 {
		return
	}

	if affinity.NodeAffinity == nil {
		affinity.NodeAffinity = &corev1.NodeAffinity{}
	}

	matchExpressions := make([]corev1.NodeSelectorRequirement, 0, len(labels))
	for key, value := range labels {
		matchExpressions = append(matchExpressions, corev1.NodeSelectorRequirement{
			Key:      key,
			Operator: corev1.NodeSelectorOpIn,
			Values:   []string{value},
		})
	}

	affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution = &corev1.NodeSelector{
		NodeSelectorTerms: []corev1.NodeSelectorTerm{
			{MatchExpressions: matchExpressions},
		},
	}
}

// cloneStringMap 克隆字符串映射
func cloneStringMap(src map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range src {
		out[k] = v
	}
	return out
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

// BuildVolumeAndVolumeMount 构建卷
func BuildVolumeAndVolumeMount(header *pbcommon.Header,
	models []api.ModelRevision,
	datasets []api.DatasetVersion,
	storageProtocol, pvcName, trainID, workloadType string,
) (*[]corev1.Volume, *[]corev1.VolumeMount, error) {
	// 主要包含如下卷
	// 1 根据模型和数据集的信息
	// 2 平台/组织/项目共享数据
	// 3 个人工作目录/输出目录
	// 4 个人网盘（tbd）
	// 根据模型和数据集的storage_path来判断协议:pvc/hostPath
	volumes := make([]corev1.Volume, 0)
	volumesMount := make([]corev1.VolumeMount, 0)
	// 模型卷
	for _, model := range models {
		protocolName, claimName, mountPath, err := util.ParseStorageURI(model.StoragePath)
		if err != nil {
			zap.S().Error("[Kubeflow Template] parse model storage uri error: ", err)
			return nil, nil, err
		}
		// 添加模型卷和挂载点
		volume, mount := addVolumeAndMount(&volumeMountConfig{
			name: "model-" + model.ModelID,
			mountPath: filepath.Join(Sep, hierarchy.WORKSPACE,
				hierarchy.JobModelPath, model.ModelID),
			subPath:      mountPath,
			protocol:     protocolName,
			claimName:    claimName,
			hostPath:     mountPath,
			readOnly:     true,
			hostPathType: &[]corev1.HostPathType{corev1.HostPathDirectory}[0],
		})
		volumes = append(volumes, *volume)
		volumesMount = append(volumesMount, *mount)
	}

	// 数据集卷
	for _, dataset := range datasets {
		protocolName, claimName, mountPath, err := util.ParseStorageURI(dataset.StoragePath)
		if err != nil {
			zap.S().Error("[Kubeflow Template] parse dataset storage uri error: ", err)
			return nil, nil, err
		}
		// 添加数据集卷和挂载点
		volume, mount := addVolumeAndMount(&volumeMountConfig{
			name: "dataset-" + dataset.DatasetID,
			mountPath: filepath.Join(Sep, hierarchy.WORKSPACE,
				hierarchy.JobDatasetsPath, dataset.DatasetID),
			subPath:      mountPath,
			protocol:     protocolName,
			claimName:    claimName,
			hostPath:     mountPath,
			readOnly:     true,
			hostPathType: &[]corev1.HostPathType{corev1.HostPathDirectory}[0],
		})
		volumes = append(volumes, *volume)
		volumesMount = append(volumesMount, *mount)
	}

	// 平台/组织/项目共享数据
	addSharedVolumesAndMounts(&volumes, &volumesMount, header, storageProtocol,
		pvcName, trainID, workloadType)

	return &volumes, &volumesMount, nil
}

// addVolumeAndMount 根据配置添加卷和挂载点
func addVolumeAndMount(config *volumeMountConfig,
) (*corev1.Volume, *corev1.VolumeMount) {
	volume, mount := corev1.Volume{}, corev1.VolumeMount{}
	if config.protocol == types.StorageProtocolPVC {
		volume = corev1.Volume{
			Name: config.name,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: config.claimName,
				},
			},
		}
		mount = corev1.VolumeMount{
			Name:      config.name,
			MountPath: config.mountPath,
			ReadOnly:  config.readOnly,
		}
	} else if config.protocol == types.StorageProtocolHostPath {
		volume = corev1.Volume{
			Name: config.name,
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: config.hostPath,
					Type: config.hostPathType,
				},
			},
		}
		mount = corev1.VolumeMount{
			Name:      config.name,
			MountPath: config.mountPath,
			ReadOnly:  config.readOnly,
		}
	}

	return &volume, &mount
}

// sharedVolumeConfig 包含创建共享卷和挂载点所需的信息
type sharedVolumeConfig struct {
	directoryType hierarchy.DirectoryType
	quotaType     quotaapi.StorageQuotaType
	readOnly      bool
	hostPathType  *corev1.HostPathType
}

// addSharedVolumesAndMounts 添加共享卷和挂载点（平台/组织/项目/用户）
func addSharedVolumesAndMounts(volumes *[]corev1.Volume,
	mounts *[]corev1.VolumeMount,
	header *pbcommon.Header,
	storageProtocol,
	pvcName, trainID, workloadType string,
) {
	sharedConfigs := []sharedVolumeConfig{
		{
			hierarchy.PlatformShare, quotaapi.StorageQuotaTypeDevelopmentShare,
			true, &[]corev1.HostPathType{corev1.HostPathDirectory}[0],
		},
		{
			hierarchy.OrganizationShare, quotaapi.StorageQuotaTypeDevelopmentShare,
			true, &[]corev1.HostPathType{corev1.HostPathDirectory}[0],
		},
		{
			hierarchy.ProjectShare, quotaapi.StorageQuotaTypeDevelopmentShare,
			true, &[]corev1.HostPathType{corev1.HostPathDirectory}[0],
		},
		{
			hierarchy.User, quotaapi.StorageQuotaTypeDevelopment,
			false, &[]corev1.HostPathType{corev1.HostPathDirectoryOrCreate}[0],
		},
		{
			hierarchy.UserResult, quotaapi.StorageQuotaTypeDevelopment,
			false, &[]corev1.HostPathType{corev1.HostPathDirectoryOrCreate}[0],
		},
		{
			hierarchy.UserShare, quotaapi.StorageQuotaTypeDevelopment,
			false, &[]corev1.HostPathType{corev1.HostPathDirectoryOrCreate}[0],
		},
	}

	username := header.GetUser().GetUsername()
	commonConfig := config.GetConfig().Common

	for _, conf := range sharedConfigs {
		mountPath := hierarchy.GenerateContainerPath(conf.directoryType, username, trainID)
		subPath := generateSubPath(&commonConfig, conf, header, trainID, workloadType)

		volume, mount := addVolumeAndMount(&volumeMountConfig{
			name:         strings.ReplaceAll(string(conf.directoryType), "_", "-"),
			mountPath:    mountPath,
			subPath:      subPath,
			protocol:     storageProtocol,
			claimName:    pvcName,
			hostPath:     subPath,
			readOnly:     conf.readOnly,
			hostPathType: conf.hostPathType,
		})

		*volumes = append(*volumes, *volume)
		*mounts = append(*mounts, *mount)
	}
}

// generateSubPath 生成子路径
func generateSubPath(
	commonConfig *config.CommonConfig,
	conf sharedVolumeConfig,
	header *pbcommon.Header,
	trainID, workloadType string,
) string {
	orgID := ""
	projectID := ""
	userID := int64(0)

	switch conf.directoryType {
	case hierarchy.OrganizationShare:
		orgID = header.GetContext().GetOrganizationId()
	case hierarchy.ProjectShare:
		orgID = header.GetContext().GetOrganizationId()
		projectID = header.GetContext().GetProjectId()
	case hierarchy.User, hierarchy.UserResult, hierarchy.UserShare:
		orgID = header.GetContext().GetOrganizationId()
		projectID = header.GetContext().GetProjectId()
		userID = header.GetUser().GetId()
	}

	// 处理用户输出路径
	if conf.directoryType == hierarchy.UserResult {
		return buildUserResultPath(commonConfig, orgID, projectID, userID, workloadType, trainID)
	} else if conf.directoryType == hierarchy.User {
		return filepath.Join(Sep, commonConfig.SharefsRoot, hierarchy.DEVELOPMENT,
			hierarchy.GenerateDirectoryPath(conf.quotaType, orgID, projectID, userID), workloadType, trainID)
	} else if conf.directoryType == hierarchy.UserShare {
		return filepath.Join(Sep, commonConfig.SharefsRoot, hierarchy.DEVELOPMENT,
			hierarchy.GenerateDirectoryPath(conf.quotaType, orgID, projectID, userID))
	}
	return filepath.Join(Sep, commonConfig.SharefsRoot, hierarchy.DEVELOPMENT,
		hierarchy.GenerateDirectoryPath(conf.quotaType, orgID, projectID, userID))
}

// buildUserResultPath 构建用户结果路径
func buildUserResultPath(
	commonConfig *config.CommonConfig,
	orgID, projectID string,
	userID int64,
	workloadType, workloadID string,
) string {
	return filepath.Join(Sep, commonConfig.SharefsRoot, hierarchy.DEVELOPMENT,
		hierarchy.GenerateDirectoryPath(quotaapi.StorageQuotaTypeDevelopment, orgID, projectID, userID),
		workloadType, workloadID, hierarchy.JobResultPath)
}

// BuildOutputLocation 构建volume输出路径
func BuildOutputLocation(header *pbcommon.Header,
	workloadType, workloadID string,
) string {
	commonConfig := config.GetConfig().Common
	path := fmt.Sprintf("%s://", commonConfig.SharefsMethod) +
		buildUserResultPath(&commonConfig,
			header.GetContext().GetOrganizationId(),
			header.GetContext().GetProjectId(),
			header.GetUser().GetId(),
			workloadType,
			workloadID)

	return path
}

// BuildDatasetsMap 构建数据集映射
func BuildDatasetsMap(datasetsInfo []api.DatasetVersion) map[string]string {
	datasets := make(map[string]string)
	for _, dataset := range datasetsInfo {
		datasets[dataset.DatasetID] = filepath.Join(Sep, hierarchy.WORKSPACE, hierarchy.JobDatasetsPath,
			dataset.DatasetID)
	}
	return datasets
}

// BuildModelsMap 构建模型映射
func BuildModelsMap(modelsInfo []api.ModelRevision) map[string]string {
	models := make(map[string]string)
	for _, model := range modelsInfo {
		models[model.ModelID] = filepath.Join(Sep, hierarchy.WORKSPACE, hierarchy.JobModelPath,
			model.ModelID)
	}
	return models
}

// BuildPriorityClassName 构建优先级类名称
func BuildPriorityClassName(priority string, podSpec *corev1.PodSpec) {
	className := types.GetPriorityClassName(priority)
	if className != "" {
		podSpec.PriorityClassName = className
	}
}

// AddDLCodeEnvVar 添加环境变量用户代码和分支
func AddDLCodeEnvVar(container *corev1.Container, code, branch string) error {
	if container == nil {
		return fmt.Errorf("container is nil")
	}
	if code == "" || branch == "" {
		return fmt.Errorf("code or branch is nil")
	}
	// DL_TRAIN_CODE -- the path which contains the user code
	container.Env = append(container.Env,
		corev1.EnvVar{
			Name:  types.EnvDLTrainCode,
			Value: code,
		},
		corev1.EnvVar{
			Name:  types.EnvDLCodeBranch,
			Value: branch,
		},
		corev1.EnvVar{
			Name:  types.EnvCodeSSLIgnore,
			Value: types.DefaultTrue,
		},
	)

	return nil
}

// BuildInitContainerEnvVars 构建initContainer环境变量
func BuildInitContainerEnvVars(initContainer *corev1.Container, trainCode *pbcommon.TrainCodeConfig) error {
	if initContainer == nil {
		return fmt.Errorf("initContainer is nil")
	}

	if trainCode == nil {
		return fmt.Errorf("trainCode is nil")
	}

	// 添加代码地址和分支环境变量
	if trainCode.GetCodeSource() == types.CodeSourceList[0] {
		err := AddDLCodeEnvVar(initContainer, trainCode.GetCodeAddress(), trainCode.GetBranch())
		if err != nil {
			return fmt.Errorf("failed to add DLCodeEnvVar: %w", err)
		}
	}

	return nil
}

// AddStockImageEnv 添加内置镜像环境变量
func AddStockImageEnv(container *corev1.Container, rt *api.RuntimeImage) {
	if container == nil {
		return
	}

	// 内置镜像标记
	if rt.Envs != nil && rt.Envs[types.ImageType] == types.ImageTypeStock {
		container.Env = append(container.Env,
			corev1.EnvVar{
				Name:  "DL_CONDA_ENV_NAME",
				Value: "dlpy3",
			},
		)
	}
}

// AddCommonEnv 构建通用环境变量
func AddCommonEnv(container *corev1.Container,
	datasets, models []*pbcommon.ResourceIdentifier,
	userName string,
	extraMap map[string]string,
	jobID string,
) {
	if container == nil {
		return
	}

	AddUserOutputEnv(container, datasets, models, userName, jobID)
	AddEnvByExtraMap(container, extraMap)
}

// AddUserOutputEnv 添加用户通用环境变量
func AddUserOutputEnv(container *corev1.Container, datasets, models []*pbcommon.ResourceIdentifier,
	userName string, jobID string,
) {
	if container == nil {
		return
	}

	if len(datasets) > 0 {
		container.Env = append(container.Env,
			corev1.EnvVar{
				Name: "DL_DATASET_PATH",
				Value: filepath.Join(Sep, hierarchy.WORKSPACE,
					hierarchy.JobDatasetsPath, datasets[0].GetId()),
			},
		)
	}
	if len(models) > 0 {
		container.Env = append(container.Env,
			corev1.EnvVar{
				Name: "DL_MODEL_PATH",
				Value: filepath.Join(Sep, hierarchy.WORKSPACE,
					hierarchy.JobModelPath, models[0].GetId()),
			},
		)
	}
	container.Env = append(container.Env,
		corev1.EnvVar{
			Name:  "DL_WORK_RESULT_DIR",
			Value: filepath.Join(Sep, hierarchy.WORKSPACE, jobID, hierarchy.JobResultPath),
		},
		corev1.EnvVar{
			Name:  "DL_WORK_DIR",
			Value: filepath.Join(Sep, hierarchy.WORKSPACE, jobID),
		},
		corev1.EnvVar{
			Name:  "DL_USER_DIR",
			Value: filepath.Join(Sep, hierarchy.WORKSPACE, userName),
		},
	)
}

// AddEnvByExtraMap 根据额外的键值对添加环境变量
func AddEnvByExtraMap(container *corev1.Container, extraMap map[string]string) {
	if container == nil {
		return
	}

	if len(extraMap) > 0 {
		for key, value := range extraMap {
			container.Env = append(container.Env, corev1.EnvVar{
				Name:  key,
				Value: value,
			})
		}
	}
}

// AddCloudStorageCR 添加云存储CR环境变量
func AddCloudStorageCR(templateSpec *corev1.PodTemplateSpec,
	codeSource string,
	trainID string,
) {
	if templateSpec == nil {
		return
	}

	if codeSource == types.CodeSourceList[1] {
		addStorageTokenEnv(templateSpec, trainID)
		addStorageTokenMount(templateSpec)
	}
}

// AddStorageTokenEnv 添加存储token环境变量
func addStorageTokenEnv(templateSpec *corev1.PodTemplateSpec, trainID string) {
	if templateSpec == nil {
		return
	}

	trainConfig := config.GetConfig().Train
	secretName := fmt.Sprintf("train-secret-%s", trainID)
	for i := range templateSpec.Spec.Containers {
		container := &templateSpec.Spec.Containers[i]
		container.Env = append(container.Env,
			corev1.EnvVar{
				Name:  types.EnvDLPersonalDriveEndpoint,
				Value: trainConfig.Basic.StorageURL,
			},
			corev1.EnvVar{
				Name: types.EnvAwsAccessKeyID,
				ValueFrom: &corev1.EnvVarSource{
					SecretKeyRef: &corev1.SecretKeySelector{
						LocalObjectReference: corev1.LocalObjectReference{
							Name: secretName,
						},
						Key: types.ParamAccessKeyID,
					},
				},
			},
			corev1.EnvVar{
				Name: types.EnvAwsSecretAccessKey,
				ValueFrom: &corev1.EnvVarSource{
					SecretKeyRef: &corev1.SecretKeySelector{
						LocalObjectReference: corev1.LocalObjectReference{
							Name: secretName,
						},
						Key: types.ParamSecretAccessKey,
					},
				},
			},
		)
	}
}

// AddStorageTokenMount 添加存储token挂载
func addStorageTokenMount(templateSpec *corev1.PodTemplateSpec) {
	if templateSpec == nil {
		return
	}

	// 添加卷定义
	templateSpec.Spec.Volumes = append(templateSpec.Spec.Volumes, corev1.Volume{
		Name: types.ParamMinioMountName,
		VolumeSource: corev1.VolumeSource{
			EmptyDir: &corev1.EmptyDirVolumeSource{},
		},
	})

	// 为所有容器添加挂载点
	for i := range templateSpec.Spec.Containers {
		container := &templateSpec.Spec.Containers[i]
		container.VolumeMounts = append(container.VolumeMounts, corev1.VolumeMount{
			Name:      types.ParamMinioMountName,
			MountPath: types.DefaultDLPersonalDriveMount,
		})
	}
}

// AddAllResource 计算资源
func AddAllResource(resourceMap map[string]*pbcommon.ComputingQuotaItem) ([]*pbcommon.ComputingQuotaItem, error) {
	if len(resourceMap) == 0 {
		return nil, fmt.Errorf("resourceMap is nil")
	}
	resourceGroups := make([]*pbcommon.ComputingQuotaItem, 0, len(resourceMap))
	for _, item := range resourceMap {
		resourceGroups = append(resourceGroups, item)
	}

	return resourceGroups, nil
}

// MergeExtraParams 微调/批量推理低代码模式使用 合并额外参数
func MergeExtraParams(extraParams *structpb.Struct, hyperParams map[string]interface{}) {
	if extraParams == nil {
		return
	}
	// 使用AsMap()方法直接转换为map
	extraParamsMap := extraParams.AsMap()

	// 遍历转换后的map，处理特殊类型的值
	for k, v := range extraParamsMap {
		// 检查是否为数值类型，需要区分整数和浮点数
		switch val := v.(type) {
		case float64:
			// 如果是整数值（如 5.0），转换为int64
			if val == float64(int64(val)) && val-float64(int64(val)) == 0 {
				extraParamsMap[k] = int64(val)
			}
		case string:
			// 尝试转换为布尔值
			if boolVal, err := cast.ToBoolE(val); err == nil {
				extraParamsMap[k] = boolVal
				continue
			}

			// 尝试转换为整数
			if intVal, err := cast.ToInt64E(val); err == nil {
				extraParamsMap[k] = intVal
				continue
			}

			// 尝试转换为浮点数
			if floatVal, err := cast.ToFloat64E(val); err == nil {
				extraParamsMap[k] = floatVal
				continue
			}
		}
	}

	maps.Copy(hyperParams, extraParamsMap)

	// 删除 extra_params 结构本身，避免保留嵌套结构
	delete(hyperParams, "extra_params")
}
