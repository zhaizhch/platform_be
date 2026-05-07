// Package crd defines functions to build Kubernetes CRD templates for different training jobs.
package crd

import (
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/faulttolerance"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"sigs.k8s.io/yaml"
)

// BuildOfflineInferPyTorchJobTemplate builds PyTorchJob template
func BuildOfflineInferPyTorchJobTemplate(req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity,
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
	job.Name = fmt.Sprintf("train-%s", batchJob.JobID)
	job.Namespace = trainConfig.Pod.Namespace

	jobObjectMeat := crd.BuildMetadata(req.GetHeader(), &job.ObjectMeta, job.Namespace,
		batchJob.JobID.String(), string(types.WorkloadTypeBatchInfer), kubeflowv1.PyTorchJobKind, "")
	job.ObjectMeta = *jobObjectMeat

	// 4 Calculate nodeTotal first, there is only one pod current version
	// 5 Fill Spec info
	if err := processReplicaSpec(&job, req, batchJob, trainConfig, machineModel); err != nil {
		return nil, err
	}

	// 6 Overall strategy
	// 6.1 if workerNum =1, only worker exists
	job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeMaster] = nil

	// 6.2 RunPolicy
	if err := crd.BuildRunPolicy(&job.Spec.RunPolicy,
		req.GetRuntimeConfig().GetQueueId(), req.GetRuntimeConfig().GetPriority()); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set RunPolicy: %v", err)
		return nil, fmt.Errorf("failed to set RunPolicy: %w", err)
	}

	// 6.3 挂载网盘
	workerTpl := &job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker].Template
	crd.AddCloudStorageCR(workerTpl, req.GetTrainCodeConfig().GetCodeSource(), batchJob.JobID.String())
	faulttolerance.ApplyEnableAutoFaultToleranceLabel(workerTpl, batchJob.RuntimeConfig.EnableAutoFaultTolerance)

	return &job, nil
}

// processReplicaSpec 处理副本规范构建
func processReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity, trainConfig *config.TrainConfig,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	// 5 Fill spec.pytorchReplicaSpecs.Worker
	if req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)] != nil &&
		req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica() > 0 {
		if err := buildWorkerReplicaSpec(job, req, batchJob, trainConfig, machineModel); err != nil {
			return err
		}
	}

	return nil
}

// buildWorkerReplicaSpec 构建Worker副本规范
func buildWorkerReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity, trainConfig *config.TrainConfig,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	return buildReplicaSpec(
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker],
		job.ObjectMeta.Labels,
		string(kubeflowv1.PyTorchJobReplicaTypeWorker),
		req,
		batchJob,
		trainConfig,
		true, // Worker副本需要设置副本数
		machineModel,
	)
}

// buildReplicaSpec 构建通用副本规范
func buildReplicaSpec(
	templateSpec *kubeflowv1.ReplicaSpec,
	jobLabels map[string]string,
	role string,
	req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity,
	trainConfig *config.TrainConfig,
	setReplicaCount bool,
	machineModel *pbquota.PhysicalMachineModel,
) error {
	templateSpec.Template.ObjectMeta.Labels = jobLabels
	commonConfig := config.GetConfig().Common

	if err := buildModelAndDatasets(&templateSpec.Template.Spec.Volumes,
		&templateSpec.Template.Spec.Containers[0].VolumeMounts, req, commonConfig.SharefsMethod, trainConfig.Pod.PVCName,
		batchJob); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s model mounts: %v", role, err)
		return fmt.Errorf("failed to set %s model mounts: %w", role, err)
	}

	if err := buildContainers(&templateSpec.Template.Spec.Containers[0], batchJob); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s container: %v", role, err)
		return fmt.Errorf("failed to set %s container: %w", role, err)
	}

	if setReplicaCount {
		*templateSpec.Replicas = req.GetResourceConfig()[role].GetReplica()
	}

	if err := buildEnv(&templateSpec.Template.Spec.Containers[0], req, role, batchJob.JobID.String()); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s environment variables: %v", role, err)
		return fmt.Errorf("failed to set %s environment variables: %w", role, err)
	}

	if err := crd.BuildResources(&templateSpec.Template.Spec.Containers[0],
		req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetComputingResourceSpec(),
		machineModel, 1,
	); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s resources: %v", role, err)
		return fmt.Errorf("failed to set %s resources: %w", role, err)
	}

	// 设置节点亲和性：基于机型标签和故障节点排除
	machineModelStr := ""
	if machineModel != nil && machineModel.GetResourceDetail() != nil &&
		machineModel.GetResourceDetail().GetResourceSpec() != nil {
		machineModelStr = machineModel.GetResourceDetail().GetResourceSpec().GetMachineModel()
	}
	isGPUWorkload := req.GetResourceConfig()[role].GetComputingResourceSpec().GetAcceleratorCount() > 0
	if err := crd.BuildAffinity(&templateSpec.Template, batchJob.JobID.String(),
		machineModelStr, isGPUWorkload, batchJob.RuntimeConfig.EnableAutoFaultTolerance); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s affinity: %v", role, err)
		return fmt.Errorf("failed to set %s affinity: %w", role, err)
	}

	// 添加PriorityClassName
	crd.BuildPriorityClassName(req.GetRuntimeConfig().GetPriority(), &templateSpec.Template.Spec)

	// 构建initContainer环境变量
	if req.IsExpertMode {
		if err := crd.BuildInitContainerEnvVars(&templateSpec.Template.Spec.InitContainers[0],
			req.GetTrainCodeConfig()); err != nil {
			zap.S().Errorf("[Kubeflow Template] Failed to set %s init container environment variables: %v", role, err)
			return fmt.Errorf("failed to set %s init container environment variables: %w", role, err)
		}
	}
	return nil
}
