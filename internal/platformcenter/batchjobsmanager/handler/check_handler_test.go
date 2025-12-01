package handler

import (
	"testing"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/stretchr/testify/assert"
)

func TestCheckJobType(t *testing.T) {
	t.Run("valid job type", func(t *testing.T) {
		err := checkJobType("infer_offline")
		assert.NoError(t, err)
	})

	t.Run("empty job type", func(t *testing.T) {
		err := checkJobType("")
		assert.Error(t, err)
	})

	t.Run("invalid job type", func(t *testing.T) {
		err := checkJobType("invalid_type")
		assert.Error(t, err)
	})
}

func TestCheckRunTime(t *testing.T) {
	t.Run("valid runtime config", func(t *testing.T) {
		rt := &pb.RuntimeConfig{
			Priority: "high",
			QueueId:  "queue-id",
		}
		err := checkRunTime(rt)
		assert.NoError(t, err)
	})

	t.Run("missing priority", func(t *testing.T) {
		rt := &pb.RuntimeConfig{
			QueueId: "queue-id",
		}
		err := checkRunTime(rt)
		assert.Error(t, err)
	})

	t.Run("missing queue id", func(t *testing.T) {
		rt := &pb.RuntimeConfig{
			Priority: "high",
		}
		err := checkRunTime(rt)
		assert.Error(t, err)
	})

	t.Run("missing both priority and queue id", func(t *testing.T) {
		rt := &pb.RuntimeConfig{}
		err := checkRunTime(rt)
		assert.Error(t, err)
	})
}

func TestCheckListParams(t *testing.T) {
	t.Run("valid job type", func(t *testing.T) {
		param := &pb.ListBatchJobsRequest{
			JobType: "infer_offline",
		}
		err := checkListParams(param)
		assert.NoError(t, err)
	})

	t.Run("invalid job type", func(t *testing.T) {
		param := &pb.ListBatchJobsRequest{
			JobType: "invalid_type",
		}
		err := checkListParams(param)
		assert.Error(t, err)
	})
}

func TestCheckBatchJobParameters(t *testing.T) {
	validModelConfig := []*pbcommon.ResourceIdentifier{
		{
			Id:  "model-id",
			Rev: "model-rev",
		},
	}

	validDatasetConfig := []*pbcommon.ResourceIdentifier{
		{
			Id:  "dataset-id",
			Rev: "dataset-rev",
		},
	}

	validResourceConfig := map[string]*pbcommon.ComputingQuotaItem{
		string(kubeflowv1.PyTorchJobReplicaTypeWorker): {
			Replica: 1,
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel: "machine-model",
			},
		},
	}

	validRuntimeConfig := &pb.RuntimeConfig{
		Priority: "high",
		QueueId:  "queue-id",
	}

	t.Run("valid low-code mode parameters", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
			IsExpertMode:   false,
		}

		err := checkBatchJobParameters(request)
		assert.NoError(t, err)
	})

	t.Run("valid expert mode parameters", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:  "image-id",
				Rev: "image-rev",
			},
			TrainCodeConfig: &pbcommon.TrainCodeConfig{
				CodeAddress: "git@test.com#main",
				LaunchCmd:   "python train.py",
				CodeSource:  "git",
			},
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
			IsExpertMode:   true,
		}

		err := checkBatchJobParameters(request)
		assert.NoError(t, err)
	})

	t.Run("invalid job name", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("invalid job type", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "invalid-type",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("invalid model config", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    []*pbcommon.ResourceIdentifier{},
			DatasetsConfig: validDatasetConfig,
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("too many datasets in low-code mode", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:     "test-job",
			JobType:     "infer_offline",
			ModelConfig: validModelConfig,
			DatasetsConfig: []*pbcommon.ResourceIdentifier{
				{Id: "dataset1", Rev: "rev1"},
				{Id: "dataset2", Rev: "rev2"},
			},
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
			IsExpertMode:   false,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("invalid dataset config", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: []*pbcommon.ResourceIdentifier{},
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("expert mode with invalid image config", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			ImageConfig:    &pbcommon.ResourceIdentifier{},
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
			IsExpertMode:   true,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("expert mode with invalid train code config", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:  "image-id",
				Rev: "image-rev",
			},
			TrainCodeConfig: &pbcommon.TrainCodeConfig{
				CodeSource: "git",
			},
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  validRuntimeConfig,
			IsExpertMode:   true,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("missing resource config", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			RuntimeConfig:  validRuntimeConfig,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("too many replicas", func(t *testing.T) {
		resourceConfig := map[string]*pbcommon.ComputingQuotaItem{
			string(kubeflowv1.PyTorchJobReplicaTypeWorker): {
				Replica: 2,
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel: "machine-model",
				},
			},
		}

		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			ResourceConfig: resourceConfig,
			RuntimeConfig:  validRuntimeConfig,
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})

	t.Run("invalid runtime config", func(t *testing.T) {
		request := &pb.CreateBatchJobRequest{
			JobName:        "test-job",
			JobType:        "infer_offline",
			ModelConfig:    validModelConfig,
			DatasetsConfig: validDatasetConfig,
			ResourceConfig: validResourceConfig,
			RuntimeConfig:  &pb.RuntimeConfig{},
		}

		err := checkBatchJobParameters(request)
		assert.Error(t, err)
	})
}
