// Package finetune contains functions to build PyTorchJob templates for training tasks.
package finetune

import (
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/faulttolerance"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	crdinternal "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"sigs.k8s.io/yaml"
)

// buildMasterReplicaSpec 构建Master副本规范
func buildMasterReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateFinetunesTaskRequest,
	trainDetail *entity.TrainDetailEntity, trainConfig *config.TrainConfig,
	machineModel *pbquota.PhysicalMachineModel, totalReplicas int32,
) error {
	job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].Template.ObjectMeta.Labels = job.ObjectMeta.Labels

	if err := buildModelAndDatasets(&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].Template.Spec.Volumes,
		&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].Template.Spec.Containers[0].VolumeMounts,
		req, trainConfig.Basic.SimNtPath, trainDetail); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set Master model mounts: %v", err)
		return fmt.Errorf("failed to set Master model mounts: %w", err)
	}

	if err := buildContainers(&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].Template.Spec.Containers[0],
		trainDetail); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set Master container: %v", err)
		return fmt.Errorf("failed to set Master container: %w", err)
	}

	if err := buildEnv(&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].Template.Spec.Containers[0],
		req, "driver", trainConfig, trainDetail, totalReplicas); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set Master environment variables: %v", err)
		return fmt.Errorf("failed to set Master environment variables: %w", err)
	}

	if err := crd.BuildResources(&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].Template.Spec.
		Containers[0], req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].
		GetComputingResourceSpec(), machineModel, totalReplicas); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set Master resources: %v", err)
		return fmt.Errorf("failed to set Master resources: %w", err)
	}

	if totalReplicas > 1 {
		// 判断是否为GPU工作负载
		isGPUWorkload := req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].
			GetComputingResourceSpec().GetAcceleratorCount() > 0
		machineModelStr := ""
		if machineModel != nil && machineModel.GetResourceDetail() != nil &&
			machineModel.GetResourceDetail().GetResourceSpec() != nil {
			machineModelStr = machineModel.GetResourceDetail().GetResourceSpec().GetMachineModel()
		}
		masterTpl := &job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].Template
		if err := crd.BuildAffinity(masterTpl, trainDetail.TrainID.String(), machineModelStr, isGPUWorkload,
			trainDetail.RuntimeConfig.EnableAutoFaultTolerance); err != nil {
			zap.S().Errorf("[Kubeflow Template] Failed to set Master affinity: %v", err)
			return fmt.Errorf("failed to set Master affinity: %w", err)
		}

		crd.BuildSecurityContext(
			&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].
				Template.Spec.Containers[0].SecurityContext)
	}

	faulttolerance.ApplyRestartPolicyForFaultTolerance(
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster],
		trainDetail.RuntimeConfig.EnableAutoFaultTolerance,
		true,
	)
	// 添加PriorityClassName
	crd.BuildPriorityClassName(req.GetRuntimeConfig().GetPriority(),
		&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster].Template.Spec)

	return nil
}

// buildWorkerReplicaSpec 构建Worker副本规范
func buildWorkerReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateFinetunesTaskRequest,
	trainDetail *entity.TrainDetailEntity, trainConfig *config.TrainConfig,
	machineModel *pbquota.PhysicalMachineModel, totalReplicas int32,
) error {
	job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template.ObjectMeta.Labels = job.ObjectMeta.Labels

	if err := buildModelAndDatasets(&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template.Spec.Volumes,
		&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template.Spec.Containers[0].
			VolumeMounts, req, trainConfig.Basic.SimNtPath, trainDetail); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set Worker model mounts: %v", err)
		return fmt.Errorf("failed to set Worker model mounts: %w", err)
	}

	if err := buildContainers(&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template.Spec.Containers[0],
		trainDetail); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set Worker container: %v", err)
		return fmt.Errorf("failed to set Worker container: %w", err)
	}

	*job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Replicas = req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica()

	if err := buildEnv(&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template.Spec.Containers[0],
		req, string(kubeflowv1.PyTorchJobReplicaTypeWorker), trainConfig, trainDetail, totalReplicas); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set Worker environment variables: %v", err)
		return fmt.Errorf("failed to set Worker environment variables: %w", err)
	}

	if err := crd.BuildResources(&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template.Spec.
		Containers[0], req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].
		GetComputingResourceSpec(), machineModel, totalReplicas); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set Worker resources: %v", err)
		return fmt.Errorf("failed to set Worker resources: %w", err)
	}

	if totalReplicas > 1 {
		// 判断是否为GPU工作负载
		isGPUWorkload := req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].
			GetComputingResourceSpec().GetAcceleratorCount() > 0
		machineModelStr := ""
		if machineModel != nil && machineModel.GetResourceDetail() != nil &&
			machineModel.GetResourceDetail().GetResourceSpec() != nil {
			machineModelStr = machineModel.GetResourceDetail().GetResourceSpec().GetMachineModel()
		}
		workerTpl := &job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template
		if err := crd.BuildAffinity(workerTpl, trainDetail.TrainID.String(), machineModelStr, isGPUWorkload,
			trainDetail.RuntimeConfig.EnableAutoFaultTolerance); err != nil {
			zap.S().Errorf("[Kubeflow Template] Failed to set Worker affinity: %v", err)
			return fmt.Errorf("failed to set Worker affinity: %w", err)
		}
		crd.BuildSecurityContext(
			&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].
				Template.Spec.Containers[0].SecurityContext)
	}

	faulttolerance.ApplyRestartPolicyForFaultTolerance(
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker],
		trainDetail.RuntimeConfig.EnableAutoFaultTolerance,
		true,
	)
	// 添加PriorityClassName
	crd.BuildPriorityClassName(req.GetRuntimeConfig().GetPriority(),
		&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template.Spec)

	faulttolerance.ApplyEnableAutoFaultToleranceLabel(
		&job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template,
		trainDetail.RuntimeConfig.EnableAutoFaultTolerance)

	return nil
}

// BuildPyTorchJobTemplate builds PyTorchJob template
func BuildPyTorchJobTemplate(req *pb.CreateFinetunesTaskRequest,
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
	// Convert originJob (any) to []byte for yaml.Unmarshal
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
	// 3 Fill ObjectMeta basic info
	job.Name = fmt.Sprintf("ft-%s", trainDetail.TrainID)
	job.Namespace = trainConfig.Pod.Namespace

	jobObjectMeta := crd.BuildMetadata(
		req.GetHeader(),
		&job.ObjectMeta,
		job.Namespace,
		trainDetail.TrainID.String(),
		string(types.WorkloadTypeTrainingFT),
		kubeflowv1.PyTorchJobKind,
		trainDetail.TrainResults.ModelRevisions[0].SourceName,
	)
	job.ObjectMeta = *jobObjectMeta

	// 4-0 calculate total replicas
	totalReplicas, err := crdinternal.CalculateNodeTotal(req.GetRuntimeConfig())
	if err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to calculate total replicas: %v", err)
		return nil, fmt.Errorf("failed to calculate total replicas: %w", err)
	}

	// 4-1 Fill spec.pytorchReplicaSpecs.Worker
	if err := buildWorkerReplicaSpec(&job, req, trainDetail, trainConfig, machineModel, totalReplicas); err != nil {
		return nil, err
	}

	// 4-2 Overall strategy - if workerNum =1, only worker exists
	if req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)] == nil {
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster] = nil
	} else {
		// 4 Fill spec.pytorchReplicaSpecs.Master
		if err := buildMasterReplicaSpec(&job, req, trainDetail, trainConfig, machineModel, totalReplicas); err != nil {
			return nil, err
		}
	}

	// RunPolicy
	if err := crd.BuildRunPolicy(&job.Spec.RunPolicy,
		req.GetRuntimeConfig().GetQueueId(), req.GetRuntimeConfig().GetPriority()); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set RunPolicy: %v", err)
		return nil, fmt.Errorf("failed to set RunPolicy: %w", err)
	}

	// 开启自动容错时由平台写入默认 elasticPolicy（前端无需传参）
	if trainDetail.RuntimeConfig.EnableAutoFaultTolerance {
		hasMaster := req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)] != nil
		job.Spec.ElasticPolicy = crd.BuildPyTorchElasticPolicy(
			job.Name,
			trainDetail.TrainID.String(),
			totalReplicas,
			hasMaster,
		)
	}

	return &job, nil
}
