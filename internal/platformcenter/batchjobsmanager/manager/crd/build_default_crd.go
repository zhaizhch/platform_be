// Package crd defines functions to build Kubernetes CRD templates for different training jobs.
package crd

import (
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"sigs.k8s.io/yaml"
)

// BuildTrainPyTorchJobTemplate builds PyTorchJob template
func BuildTrainPyTorchJobTemplate(req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity,
	originJob any,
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

	jobObjectMeat := buildMetadata(req, &job.ObjectMeta, job.Namespace, batchJob)
	job.ObjectMeta = *jobObjectMeat

	// Calculate nodeTotal first
	// Fill Spec info
	if err := processReplicaSpec(&job, req, batchJob, trainConfig); err != nil {
		return nil, err
	}

	// RunPolicy
	if err := crd.BuildRunPolicy(&job.Spec.RunPolicy, req.GetRuntimeConfig().GetQueueId()); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set RunPolicy: %v", err)
		return nil, fmt.Errorf("failed to set RunPolicy: %w", err)
	}

	return &job, nil
}

// CalculateNodeTotal 计算job节点总数
func CalculateNodeTotal(req *pb.CreateBatchJobRequest) int32 {
	nodeTotal := int32(0)
	if req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)] != nil &&
		req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].GetReplica() > 0 {
		nodeTotal += req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeMaster)].GetReplica()
	}
	if req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)] != nil &&
		req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica() > 0 {
		nodeTotal += req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica()
	}
	return nodeTotal
}

// processReplicaSpec 处理副本规范构建
func processReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity, trainConfig *config.TrainConfig,
) error {
	// 5 Fill spec.pytorchReplicaSpecs.Worker
	if req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)] != nil &&
		req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].GetReplica() > 0 {
		if err := buildWorkerReplicaSpec(job, req, batchJob, trainConfig); err != nil {
			return err
		}
	}

	return nil
}

// buildWorkerReplicaSpec 构建Worker副本规范
func buildWorkerReplicaSpec(job *kubeflowv1.PyTorchJob, req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity, trainConfig *config.TrainConfig,
) error {
	return buildReplicaSpec(
		job.Spec.PyTorchReplicaSpecs[kubeflowv1.PyTorchJobReplicaTypeWorker],
		job.ObjectMeta.Labels,
		string(kubeflowv1.PyTorchJobReplicaTypeWorker),
		req,
		batchJob,
		trainConfig,
		true, // Worker副本需要设置副本数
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
) error {
	templateSpec.Template.ObjectMeta.Labels = jobLabels

	if err := buildModelAndDatasets(&templateSpec.Template.Spec.Volumes,
		&templateSpec.Template.Spec.Containers[0].VolumeMounts, req, trainConfig.Basic.Root, trainConfig.Pod.PVCName, batchJob); err != nil {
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

	if err := buildEnv(&templateSpec.Template.Spec.Containers[0], req, role, batchJob); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s environment variables: %v", role, err)
		return fmt.Errorf("failed to set %s environment variables: %w", role, err)
	}

	if err := buildResources(&templateSpec.Template.Spec.Containers[0], req); err != nil {
		zap.S().Errorf("[Kubeflow Template] Failed to set %s resources: %v", role, err)
		return fmt.Errorf("failed to set %s resources: %w", role, err)
	}

	return nil
}
