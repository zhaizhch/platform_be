// Package mpijob contains the logic for MPIJob
package mpijob

import (
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

// calculateNodeTotal 计算job节点总数
func calculateNodeTotal(req *pb.CreateTrainingsTaskRequest, job *kubeflowv1.MPIJob) (int32, error) {
	nodeTotal := int32(0)
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeLauncher)] != nil &&
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeLauncher)].GetReplica() > 0 {
		if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeLauncher)].GetReplica() > 1 {
			return 0, errors.New("launcher replica count must be equal to 1")
		}
		nodeTotal += req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeLauncher)].GetReplica()
	} else {
		return 0, errors.New("launcher replica count must be greater than 0")
	}
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeWorker)] != nil &&
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeWorker)].GetReplica() > 0 {
		nodeTotal += req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeWorker)].GetReplica()
	} else {
		job.Spec.MPIReplicaSpecs[kubeflowv1.MPIJobReplicaTypeWorker] = nil
	}
	return nodeTotal, nil
}

// buildReplicaSpec 构建通用副本规范
func buildReplicaSpec(
	templateSpec *kubeflowv1.ReplicaSpec,
	jobLabels map[string]string,
	role string,
	req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity,
	trainConfig *config.TrainConfig,
	nodeTotal int32,
	setReplicaCount bool,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	templateSpec.Template.ObjectMeta.Labels = jobLabels

	if err := buildModelAndDatasets(&templateSpec.Template.Spec.Volumes,
		&templateSpec.Template.Spec.Containers[0].VolumeMounts, req, trainConfig.Basic.SimNtPath, trainDetail); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s model mounts: %v", role, err)
		return fmt.Errorf("failed to set %s model mounts: %w", role, err)
	}

	if err := buildContainers(&templateSpec.Template.Spec.Containers[0], trainDetail); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s container: %v", role, err)
		return fmt.Errorf("failed to set %s container: %w", role, err)
	}

	if setReplicaCount {
		*templateSpec.Replicas = req.GetRuntimeConfig().GetResourceGroups()[role].GetReplica()
	}

	// 仅launcher进行环境变量设置
	if role == string(kubeflowv1.MPIJobReplicaTypeLauncher) {
		if err := buildEnv(&templateSpec.Template.Spec.Containers[0], req, role, trainConfig, trainDetail); err != nil {
			zap.S().Errorf("[Kubeflow Template] Failed to set %s environment variables: %v", role, err)
			return fmt.Errorf("failed to set %s environment variables: %w", role, err)
		}
	}

	if err := crd.BuildResources(&templateSpec.Template.Spec.Containers[0],
		req.GetRuntimeConfig().GetResourceGroups()[role].GetComputingResourceSpec(), machineModel, nodeTotal); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s resources: %v", role, err)
		return fmt.Errorf("failed to set %s resources: %w", role, err)
	}

	if nodeTotal > 1 {
		// 判断是否为GPU工作负载
		isGPUWorkload := req.GetRuntimeConfig().GetResourceGroups()[role].GetComputingResourceSpec().
			GetAcceleratorCount() >
			0
		machineModelStr := ""
		if machineModel != nil && machineModel.GetResourceDetail() != nil &&
			machineModel.GetResourceDetail().GetResourceSpec() != nil {
			machineModelStr = machineModel.GetResourceDetail().GetResourceSpec().GetMachineModel()
		}
		if err := buildAffinity(&templateSpec.Template, trainDetail, machineModelStr, isGPUWorkload); err != nil {
			zap.S().Errorf("[Kubeflow Template] Failed to set %s affinity: %v", role, err)
			return fmt.Errorf("failed to set %s affinity: %w", role, err)
		}
		buildSecurityContext(&templateSpec.Template.Spec.Containers[0].SecurityContext)
	}

	// TODO: 需要根据机器模型判断是否需要添加GPU不可用反亲和性
	// tpl := &templateSpec.Template
	// if tpl.Spec.Affinity == nil {
	// 	tpl.Spec.Affinity = &corev1.Affinity{}
	// }
	// faulttolerance.MergeUnavailableLabelHardAffinity(tpl.Spec.Affinity,
	// 	types.PodSpecRequestsAccelerator(&tpl.Spec))

	// 添加PriorityClassName
	crd.BuildPriorityClassName(req.GetRuntimeConfig().GetPriority(), &templateSpec.Template.Spec)

	// 构建initContainer环境变量
	if err := crd.BuildInitContainerEnvVars(&templateSpec.Template.Spec.InitContainers[0],
		req.GetTrainCode()); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s init container environment variables: %v", role, err)
		return fmt.Errorf("failed to set %s init container environment variables: %w", role, err)
	}

	// 如果代码来源为网盘 则挂载网盘
	crd.AddCloudStorageCR(&templateSpec.Template,
		req.GetTrainCode().GetCodeSource(), trainDetail.TrainID.String())

	// 清理worker角色的环境变量 使用Launcher
	if role == string(kubeflowv1.MPIJobReplicaTypeWorker) {
		templateSpec.Template.Spec.Containers[0].Env = []corev1.EnvVar{}
	}

	return nil
}

// buildLauncherReplicaSpec 构建Launcher副本规范
func buildLauncherReplicaSpec(job *kubeflowv1.MPIJob, req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity, trainConfig *config.TrainConfig, nodeTotal int32,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	return buildReplicaSpec(
		job.Spec.MPIReplicaSpecs[kubeflowv1.MPIJobReplicaTypeLauncher],
		job.ObjectMeta.Labels,
		string(kubeflowv1.MPIJobReplicaTypeLauncher),
		req,
		trainDetail,
		trainConfig,
		nodeTotal,
		false, // Launcher副本不需要设置副本数
		machineModel,
	)
}

// buildWorkerReplicaSpec 构建Worker副本规范
func buildWorkerReplicaSpec(job *kubeflowv1.MPIJob, req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity, trainConfig *config.TrainConfig, nodeTotal int32,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	return buildReplicaSpec(
		job.Spec.MPIReplicaSpecs[kubeflowv1.MPIJobReplicaTypeWorker],
		job.ObjectMeta.Labels,
		string(kubeflowv1.MPIJobReplicaTypeWorker),
		req,
		trainDetail,
		trainConfig,
		nodeTotal,
		true, // Worker副本需要设置副本数
		machineModel,
	)
}

// processReplicaSpec 处理副本规范构建
func processReplicaSpec(job *kubeflowv1.MPIJob, req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity, trainConfig *config.TrainConfig, nodeTotal int32,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	// 4 Fill spec.mpiReplicaSpecs.Launcher
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeLauncher)] != nil &&
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeLauncher)].GetReplica() > 0 {
		if err := buildLauncherReplicaSpec(job, req, trainDetail, trainConfig, nodeTotal, machineModel); err != nil {
			return err
		}
	}

	// 5 Fill spec.mpiReplicaSpecs.Worker
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeWorker)] != nil &&
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.MPIJobReplicaTypeWorker)].GetReplica() > 0 {
		if err := buildWorkerReplicaSpec(job, req, trainDetail, trainConfig, nodeTotal, machineModel); err != nil {
			return err
		}
	}

	return nil
}

// BuildTrainMPIJobTemplate builds MPIJob template
func BuildTrainMPIJobTemplate(req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity,
	originJob any,
	machineModel *pbquota.PhysicalMachineModel,
) (*kubeflowv1.MPIJob, error) {
	// 0 Parameter validation
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return nil, errors.New("req is nil")
	}

	// 1 Get Template and config
	var job kubeflowv1.MPIJob
	// Convert originJob (any) to []byte for json.Unmarshal
	jobBytes, ok := originJob.([]byte)
	if !ok {
		zap.S().Error("[Kubeflow Template] Failed to convert originJob to []byte")
		return nil, fmt.Errorf("failed to convert originJob to []byte")
	}
	if err := yaml.Unmarshal(jobBytes, &job); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to parse template file: %v", err)
		return nil, fmt.Errorf("failed to parse template file: %w", err)
	}

	// 2 获取配置
	trainConfig := trainutils.GetTrainConfig()
	// Set basic metadata

	// 3 Fill ObjectMeta basic info
	job.Name = fmt.Sprintf("train-%s", trainDetail.TrainID)
	job.Namespace = trainConfig.Pod.Namespace

	jobObjectMeat := buildMetadata(req, &job.ObjectMeta, job.Namespace, trainDetail)
	job.ObjectMeta = *jobObjectMeat

	// Calculate nodeTotal first
	nodeTotal, err := calculateNodeTotal(req, &job)
	if err != nil {
		return nil, err
	}

	// Fill Spec info
	if err := processReplicaSpec(&job, req, trainDetail, trainConfig, nodeTotal, machineModel); err != nil {
		return nil, err
	}

	// RunPolicy
	if err := crd.BuildRunPolicy(&job.Spec.RunPolicy,
		req.GetRuntimeConfig().GetQueueId(), req.GetRuntimeConfig().GetPriority()); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set RunPolicy: %v", err)
		return nil, fmt.Errorf("failed to set RunPolicy: %w", err)
	}

	return &job, nil
}
