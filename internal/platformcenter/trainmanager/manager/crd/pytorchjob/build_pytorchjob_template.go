// Package pytorchjob contains the logic for PyTorchJob
package pytorchjob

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
	"sigs.k8s.io/yaml"
)

// calculateNodeTotal 计算job节点总数
func calculateNodeTotal(req *pb.CreateTrainingsTaskRequest) int32 {
	nodeTotal := int32(0)
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)] != nil &&
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].GetReplica() > 0 {
		nodeTotal += req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].GetReplica()
	}
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)] != nil &&
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica() > 0 {
		nodeTotal += req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica()
	}
	return nodeTotal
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

	if err := buildEnv(&templateSpec.Template.Spec.Containers[0], req, role, trainConfig, trainDetail); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s environment variables: %v", role, err)
		return fmt.Errorf("failed to set %s environment variables: %w", role, err)
	}

	if err := crd.BuildResources(&templateSpec.Template.Spec.Containers[0],
		req.GetRuntimeConfig().GetResourceGroups()[role].GetComputingResourceSpec(), machineModel); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s resources: %v", role, err)
		return fmt.Errorf("failed to set %s resources: %w", role, err)
	}

	if nodeTotal > 1 {
		if err := buildAffinity(&templateSpec.Template.Spec.Affinity, trainDetail); err != nil {
			zap.S().Errorf("[Kubeflow Template] Failed to set %s affinity: %v", role, err)
			return fmt.Errorf("failed to set %s affinity: %w", role, err)
		}
		buildSecurityContext(&templateSpec.Template.Spec.Containers[0].SecurityContext)
	}

	// 添加PriorityClassName
	crd.BuildPriorityClassName(req.GetRuntimeConfig().GetPriority(), &templateSpec.Template.Spec)

	return nil
}

// buildMasterReplicaSpec 构建Master副本规范
func buildMasterReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity, trainConfig *config.TrainConfig, nodeTotal int32,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	return buildReplicaSpec(
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster],
		job.ObjectMeta.Labels,
		string(kubeflowv1.PyTorchJobReplicaTypeMaster),
		req,
		trainDetail,
		trainConfig,
		nodeTotal,
		false, // Master副本不需要设置副本数
		machineModel,
	)
}

// buildWorkerReplicaSpec 构建Worker副本规范
func buildWorkerReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity, trainConfig *config.TrainConfig, nodeTotal int32,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	return buildReplicaSpec(
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker],
		job.ObjectMeta.Labels,
		string(kubeflowv1.PyTorchJobReplicaTypeWorker),
		req,
		trainDetail,
		trainConfig,
		nodeTotal,
		true, // Worker副本需要设置副本数
		machineModel,
	)
}

// processReplicaSpec 处理副本规范构建
func processReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity, trainConfig *config.TrainConfig, nodeTotal int32,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	// 4 Fill spec.pytorchReplicaSpecs.Master
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)] != nil &&
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].GetReplica() > 0 {
		if err := buildMasterReplicaSpec(job, req, trainDetail, trainConfig, nodeTotal, machineModel); err != nil {
			return err
		}
	} else {
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster] = nil
	}

	// 5 Fill spec.pytorchReplicaSpecs.Worker
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)] != nil &&
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica() > 0 {
		if err := buildWorkerReplicaSpec(job, req, trainDetail, trainConfig, nodeTotal, machineModel); err != nil {
			return err
		}
	} else {
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker] = nil
	}

	return nil
}

// BuildTrainPyTorchJobTemplate builds PyTorchJob template
func BuildTrainPyTorchJobTemplate(req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity,
	originJob any,
	machineModel *pbquota.PhysicalMachineModel,
) (*kubeflowv1.PyTorchJob, error) {
	// 0 Parameter validation
	if req == nil {
		zap.S().Error("[Kubeflow Template] req is nil")
		return nil, errors.New("req is nil")
	}

	// 1 Get Template and config
	var job kubeflowv1.PyTorchJob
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
	nodeTotal := calculateNodeTotal(req)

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
