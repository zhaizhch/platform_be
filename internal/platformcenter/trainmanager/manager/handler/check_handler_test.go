package handler

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/stretchr/testify/assert"
)

func TestCheckFineTuneType(t *testing.T) {
	// 测试有效地微调类型
	validTypes := api.FineTuneTypeList
	for _, validType := range validTypes {
		err := checkFineTuneType(validType)
		assert.NoError(t, err, "Expected no error for valid fine tune type: %s", validType)
	}

	// 测试无效的微调类型
	invalidTypes := []string{"", "invalid", "unknown"}
	for _, invalidType := range invalidTypes {
		err := checkFineTuneType(invalidType)
		assert.Error(t, err, "Expected error for invalid fine tune type: %s", invalidType)
	}
}

func TestCheckFineTuneName(t *testing.T) {
	// 测试有效的名称
	validNames := []string{"valid_name", "test123", "my-fine-tune-task", "name_with_特殊字符"}
	for _, validName := range validNames {
		err := offlinejob.CheckJobName(validName)
		assert.NoError(t, err, "Expected no error for valid name: %s", validName)
	}

	// 测试无效的名称
	invalidNames := []string{"", "name with spaces"}
	for _, invalidName := range invalidNames {
		err := offlinejob.CheckJobName(invalidName)
		assert.Error(t, err, "Expected error for invalid name: %s", invalidName)
	}
}

func TestCheckFineTuneParameterStrategy(t *testing.T) {
	// 测试有效的参数策略
	validStrategies := api.FineTuneParameterStrategyList
	for _, validStrategy := range validStrategies {
		err := checkFineTuneParameterStrategy(validStrategy)
		assert.NoError(t, err, "Expected no error for valid parameter strategy: %s", validStrategy)
	}

	// 测试无效的参数策略
	invalidStrategies := []string{"", "invalid", "unknown"}
	for _, invalidStrategy := range invalidStrategies {
		err := checkFineTuneParameterStrategy(invalidStrategy)
		assert.Error(t, err, "Expected error for invalid parameter strategy: %s", invalidStrategy)
	}
}

func TestCheckJobType(t *testing.T) {
	// 测试有效的任务类型
	validJobTypes := []string{string(api.JobTypeTrainings), string(api.JobTypeFinetunes)}
	for _, validJobType := range validJobTypes {
		err := checkJobType(validJobType)
		assert.NoError(t, err, "Expected no error for valid job type: %s", validJobType)
	}

	// 测试无效的任务类型
	invalidJobTypes := []string{"", "invalid"}
	for _, invalidJobType := range invalidJobTypes {
		err := checkJobType(invalidJobType)
		assert.Error(t, err, "Expected error for invalid job type: %s", invalidJobType)
	}
}

func TestCheckDistributionMode(t *testing.T) {
	// 测试有效的分布式模式
	validModes := api.FineTuneDistributeList
	for _, validMode := range validModes {
		err := checkDistributionMode(validMode)
		assert.NoError(t, err, "Expected no error for valid distribution mode: %s", validMode)
	}

	// 测试无效的分布式模式
	invalidModes := []string{"", "invalid", "unknown"}
	for _, invalidMode := range invalidModes {
		err := checkDistributionMode(invalidMode)
		assert.Error(t, err, "Expected error for invalid distribution mode: %s", invalidMode)
	}
}

func TestCheckDataset(t *testing.T) {
	// 测试有效的数据集
	validDataset := &pb.TrainDataset{
		Datasets: []*commonpb.ResourceIdentifier{
			{
				Id:  "dataset1",
				Rev: "rev1",
			},
		},
		ValSize: 10,
	}
	err := checkDataset(validDataset, true)
	assert.NoError(t, err, "Expected no error for valid dataset")

	// 测试空数据集
	emptyDataset := &pb.TrainDataset{
		Datasets: []*commonpb.ResourceIdentifier{},
		ValSize:  10,
	}
	err = checkDataset(emptyDataset, false)
	assert.Error(t, err, "Expected error for empty dataset")

	// 测试负验证大小
	negativeValSizeDataset := &pb.TrainDataset{
		Datasets: []*commonpb.ResourceIdentifier{
			{
				Id:  "dataset1",
				Rev: "rev1",
			},
		},
		ValSize: -1,
	}
	err = checkDataset(negativeValSizeDataset, true)
	assert.Error(t, err, "Expected error for negative val size")

	// 测试无效的数据集ID或版本
	invalidDataset := &pb.TrainDataset{
		Datasets: []*commonpb.ResourceIdentifier{
			{
				Id:  "",
				Rev: "rev1",
			},
		},
		ValSize: 10,
	}
	err = checkDataset(invalidDataset, true)
	assert.Error(t, err, "Expected error for invalid dataset ID")

	// 测试验证大小超出范围
	outOfRangeValSizeDataset := &pb.TrainDataset{
		Datasets: []*commonpb.ResourceIdentifier{
			{
				Id:  "dataset1",
				Rev: "rev1",
			},
		},
		ValSize: 101,
	}
	err = checkDataset(outOfRangeValSizeDataset, true)
	assert.Error(t, err, "Expected error for out of range val size")
}

func TestCheckRunTimeForFineTune(t *testing.T) {
	// 测试有效的运行时配置
	validRuntime := &pb.TrainingRuntimeConfig{
		Strategy: "single",
		ResourceGroups: map[string]*commonpb.ComputingQuotaItem{
			string(v1.PyTorchJobReplicaTypeWorker): {
				Replica: 1,
			},
		},
	}
	err := checkRunTimeForFineTune(validRuntime)
	assert.NoError(t, err, "Expected no error for valid runtime config")

	// 测试nil运行时配置
	err = checkRunTimeForFineTune(nil)
	assert.Error(t, err, "Expected error for nil runtime config")

	// 测试无效策略
	invalidStrategyRuntime := &pb.TrainingRuntimeConfig{
		Strategy: "invalid",
		ResourceGroups: map[string]*commonpb.ComputingQuotaItem{
			"worker": {
				Replica: 1,
			},
		},
	}
	err = checkRunTimeForFineTune(invalidStrategyRuntime)
	assert.Error(t, err, "Expected error for invalid strategy")

	// 测试副本数小于1
	invalidReplicaRuntime := &pb.TrainingRuntimeConfig{
		Strategy: "single",
		ResourceGroups: map[string]*commonpb.ComputingQuotaItem{
			"worker": {
				Replica: 0,
			},
		},
	}
	err = checkRunTimeForFineTune(invalidReplicaRuntime)
	assert.Error(t, err, "Expected error for invalid replica count")
}

func TestCheckLoraTarget(t *testing.T) {
	// 测试有效的LoRA目标
	validTargets := []string{"target1", "target1,target2", ""}
	for _, validTarget := range validTargets {
		err := checkLoraTarget(validTarget)
		assert.NoError(t, err, "Expected no error for valid LoRA target: %s", validTarget)
	}

	// 测试无效的LoRA目标
	invalidTargets := []string{",", "target1,", ",target2"}
	for _, invalidTarget := range invalidTargets {
		err := checkLoraTarget(invalidTarget)
		assert.Error(t, err, "Expected error for invalid LoRA target: %s", invalidTarget)
	}
}

func TestCheckAdditionalTarget(t *testing.T) {
	// 测试有效的附加目标
	validTargets := []string{"target1", "target1,target2", ""}
	for _, validTarget := range validTargets {
		err := checkAdditionalTarget(validTarget)
		assert.NoError(t, err, "Expected no error for valid additional target: %s", validTarget)
	}

	// 测试无效的附加目标
	invalidTargets := []string{",", "target1,", ",target2"}
	for _, invalidTarget := range invalidTargets {
		err := checkAdditionalTarget(invalidTarget)
		assert.Error(t, err, "Expected error for invalid additional target: %s", invalidTarget)
	}
}

func TestCheckLoraParameters(t *testing.T) {
	// 测试nil参数
	err := checkLoraParameters(nil)
	assert.NoError(t, err, "Expected no error for nil LoRA parameters")

	// 测试有效的LoRA参数
	validLoraParams := &pb.LoraParameters{
		LoraRank:         8,
		LoraAlpha:        16,
		LoraDropout:      0.1,
		LoraTarget:       "target1",
		AdditionalTarget: "target2",
	}
	err = checkLoraParameters(validLoraParams)
	assert.NoError(t, err, "Expected no error for valid LoRA parameters")

	// 测试无效的LoRA rank
	invalidLoraRankParams := &pb.LoraParameters{
		LoraRank:    0,
		LoraAlpha:   16,
		LoraDropout: 0.1,
	}
	err = checkLoraParameters(invalidLoraRankParams)
	assert.Error(t, err, "Expected error for invalid LoRA rank")

	// 测试无效的LoRA alpha
	invalidLoraAlphaParams := &pb.LoraParameters{
		LoraRank:    8,
		LoraAlpha:   0,
		LoraDropout: 0.1,
	}
	err = checkLoraParameters(invalidLoraAlphaParams)
	assert.Error(t, err, "Expected error for invalid LoRA alpha")

	// 测试无效的LoRA dropout
	invalidLoraDropoutParams := &pb.LoraParameters{
		LoraRank:    8,
		LoraAlpha:   16,
		LoraDropout: -0.1,
	}
	err = checkLoraParameters(invalidLoraDropoutParams)
	assert.Error(t, err, "Expected error for invalid LoRA dropout")

	// 测试无效的LoRA dropout >= 1
	invalidLoraDropoutParams2 := &pb.LoraParameters{
		LoraRank:    8,
		LoraAlpha:   16,
		LoraDropout: 1.0,
	}
	err = checkLoraParameters(invalidLoraDropoutParams2)
	assert.Error(t, err, "Expected error for invalid LoRA dropout >= 1")
}

func TestCheckBasicHyperParameters(t *testing.T) {
	// 测试有效地超参数
	validHyperParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSamples:                1000,
		WarmupSteps:               100,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
	}
	err := checkBasicHyperParameters(validHyperParams, "sft", "ddp", &pb.TrainDataset{})
	assert.NoError(t, err, "Expected no error for valid hyper parameters")

	// 测试无效的学习率
	invalidLearningRateParams := &pb.HyperParameters{
		LearningRate:              0,
		Epochs:                    10,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
		SftParams: &pb.SFTParameters{
			MaxGradNorm: 1.0,
		},
	}
	err = checkBasicHyperParameters(invalidLearningRateParams, "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid learning rate")

	// 测试无效的批次大小 - 现在批次大小在SftParams或PtParams中
	invalidBatchSizeParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
		SftParams: &pb.SFTParameters{
			BatchSize:   0,
			MaxGradNorm: 1.0,
		},
	}
	err = checkBasicHyperParameters(invalidBatchSizeParams, "sft", "ddp", &pb.TrainDataset{})
	assert.NoError(t, err, "Expected no error for valid hyper parameters, batch size is checked separately")

	// 测试负的最大样本数（0是允许的）
	validZeroMaxSamplesParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSamples:                0,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
		SftParams: &pb.SFTParameters{
			MaxGradNorm: 1.0,
		},
	}
	err = checkBasicHyperParameters(validZeroMaxSamplesParams, "sft", "ddp", &pb.TrainDataset{})
	assert.NoError(t, err, "Expected no error for valid zero max samples")

	// 测试负的最大样本数
	invalidMaxSamplesParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSamples:                -1,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
	}
	err = checkBasicHyperParameters(invalidMaxSamplesParams, "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid negative max samples")
	// 测试负的预热步数
	invalidWarmupStepsParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSamples:                100,
		WarmupSteps:               -1,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
	}
	err = checkBasicHyperParameters(invalidWarmupStepsParams, "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid negative warmup steps")

	// 测试无效的序列长度
	invalidMaxSeqLengthParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSamples:                100,
		MaxSeqLength:              0,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
	}
	err = checkBasicHyperParameters(invalidMaxSeqLengthParams, "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid max seq length")

	// 测试无效的梯度累积步数
	invalidGradientAccumulationStepsParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSamples:                100,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 0,
		LoggingSteps:              100,
		SaveSteps:                 500,
	}
	err = checkBasicHyperParameters(invalidGradientAccumulationStepsParams, "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid gradient accumulation steps")

	// 测试无效的日志记录步数
	invalidLoggingStepsParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSamples:                100,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              0,
		SaveSteps:                 500,
	}
	err = checkBasicHyperParameters(invalidLoggingStepsParams, "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid logging steps")

	// 测试无效的保存步数
	invalidSaveStepsParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSamples:                100,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 0,
	}
	err = checkBasicHyperParameters(invalidSaveStepsParams, "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid save steps")
}

func TestCheckOptimizationMethod(t *testing.T) {
	// 测试空优化方法
	err := checkOptimizationMethod("")
	assert.NoError(t, err, "Expected no error for empty optimization method")

	// 测试有效的优化方法
	validMethods := api.OptimizationMethodList
	for _, validMethod := range validMethods {
		err := checkOptimizationMethod(validMethod)
		assert.NoError(t, err, "Expected no error for valid optimization method: %s", validMethod)
	}

	// 测试无效的优化方法
	invalidMethods := []string{"invalid", "unknown"}
	for _, invalidMethod := range invalidMethods {
		err := checkOptimizationMethod(invalidMethod)
		assert.Error(t, err, "Expected error for invalid optimization method: %s", invalidMethod)
	}
}

func TestCheckImage(t *testing.T) {
	// 测试有效的镜像
	validImage := &commonpb.ResourceIdentifier{
		Id:   "image1",
		Name: "image_name",
		Rev:  "rev1",
	}
	err := offlinejob.CheckResourceList([]*commonpb.ResourceIdentifier{validImage}, false)
	assert.NoError(t, err, "Expected no error for valid image")

	// 测试nil镜像
	err = offlinejob.CheckResourceList(nil, true)
	assert.NoError(t, err, "Expected no error for nil image when allowNil is true")

	// 测试nil镜像但不允许为空
	err = offlinejob.CheckResourceList(nil, false)
	assert.Error(t, err, "Expected error for nil image when allowNil is false")

	// 测试无效的镜像ID
	invalidImageID := &commonpb.ResourceIdentifier{
		Id:   "",
		Name: "image_name",
		Rev:  "rev1",
	}
	err = offlinejob.CheckResourceList([]*commonpb.ResourceIdentifier{invalidImageID}, true)
	assert.Error(t, err, "Expected error for invalid image ID")

	// 测试无效的镜像名称 - 注意CheckResourceList实际上并不检查名称字段
	invalidImageName := &commonpb.ResourceIdentifier{
		Id:   "image1",
		Name: "",
		Rev:  "rev1",
	}
	err = offlinejob.CheckResourceList([]*commonpb.ResourceIdentifier{invalidImageName}, true)
	assert.NoError(t, err, "CheckResourceList does not validate name field, so this should not error")

	// 测试无效的镜像版本
	invalidImageRev := &commonpb.ResourceIdentifier{
		Id:   "image1",
		Name: "image_name",
		Rev:  "",
	}
	err = offlinejob.CheckResourceList([]*commonpb.ResourceIdentifier{invalidImageRev}, true)
	assert.Error(t, err, "Expected error for invalid image rev")
}

func TestCheckFramework(t *testing.T) {
	// 测试有效的框架
	validFrameworks := api.TrainFrameworkList
	for _, validFramework := range validFrameworks {
		err := checkFramework(validFramework)
		assert.NoError(t, err, "Expected no error for valid framework: %s", validFramework)
	}

	// 测试空框架
	err := checkFramework("")
	assert.Error(t, err, "Expected error for empty framework")

	// 测试无效的框架
	invalidFrameworks := []string{"invalid", "unknown"}
	for _, invalidFramework := range invalidFrameworks {
		err := checkFramework(invalidFramework)
		assert.Error(t, err, "Expected error for invalid framework: %s", invalidFramework)
	}
}

func TestCheckFineTuneParameters(t *testing.T) {
	// 测试有效地微调参数
	validRequest := &pb.CreateFinetunesTaskRequest{
		FineTuneType:              "sft",
		Name:                      "test-finetune",
		FineTuneParameterStrategy: "full",
		JobType:                   string(api.JobTypeFinetunes),
		DistributionMode:          "ddp",
		Model: &commonpb.ResourceIdentifier{
			Id:   "model1",
			Name: "model_name",
			Rev:  "rev1",
		},
		TrainDatasets: &pb.TrainDataset{
			Datasets: []*commonpb.ResourceIdentifier{
				{
					Id:   "dataset1",
					Name: "dataset_name",
					Rev:  "rev1",
				},
			},
			ValSize: 10,
		},
		RuntimeConfig: &pb.TrainingRuntimeConfig{
			Strategy: "single",
			ResourceGroups: map[string]*commonpb.ComputingQuotaItem{
				string(v1.PyTorchJobReplicaTypeWorker): {
					Replica: 1,
				},
			},
		},
		HyperParameters: &pb.HyperParameters{
			LearningRate:              0.001,
			Epochs:                    10,
			MaxSeqLength:              512,
			GradientAccumulationSteps: 1,
			LoggingSteps:              100,
			SaveSteps:                 500,
			SftParams: &pb.SFTParameters{
				MaxGradNorm: 1.0,
			},
			PtParams: &pb.PTParameters{
				PerDeviceTrainBatchSize: 1,
				LrSchedulerType:         "cosine",
				DoTrain:                 true,
				OverwriteCache:          true,
				PreprocessingNumWorkers: 16,
				PlotLoss:                true,
				OverwriteOutputDir:      true,
				Bf16:                    true,
				DdpTimeout:              180000000,
			},
		},
	}
	err := CheckFineTuneParameters(validRequest)
	assert.NoError(t, err, "Expected no error for valid fine tune parameters")

	// 测试无效的微调类型
	invalidRequest := &pb.CreateFinetunesTaskRequest{
		FineTuneType:              "invalid",
		Name:                      "test-finetune",
		FineTuneParameterStrategy: "full",
		JobType:                   string(api.JobTypeFinetunes),
		DistributionMode:          "ddp",
		Model: &commonpb.ResourceIdentifier{
			Id:   "model1",
			Name: "model_name",
			Rev:  "rev1",
		},
		TrainDatasets: &pb.TrainDataset{
			Datasets: []*commonpb.ResourceIdentifier{
				{
					Id:   "dataset1",
					Name: "dataset_name",
					Rev:  "rev1",
				},
			},
			ValSize: 10,
		},
		RuntimeConfig: &pb.TrainingRuntimeConfig{
			Strategy: "single",
			ResourceGroups: map[string]*commonpb.ComputingQuotaItem{
				string(v1.PyTorchJobReplicaTypeWorker): {
					Replica: 1,
				},
			},
		},
		HyperParameters: &pb.HyperParameters{
			LearningRate:              0.001,
			Epochs:                    10,
			MaxSeqLength:              512,
			GradientAccumulationSteps: 1,
			LoggingSteps:              100,
			SaveSteps:                 500,
			SftParams: &pb.SFTParameters{
				MaxGradNorm: 1.0,
			},
			PtParams: &pb.PTParameters{
				PerDeviceTrainBatchSize: 1,
				LrSchedulerType:         "cosine",
				DoTrain:                 true,
				OverwriteCache:          true,
				PreprocessingNumWorkers: 16,
				PlotLoss:                true,
				OverwriteOutputDir:      true,
				Bf16:                    true,
				DdpTimeout:              180000000,
			},
		},
	}
	err = CheckFineTuneParameters(invalidRequest)
	assert.Error(t, err, "Expected error for invalid fine tune type")
}

func TestCheckTrainParameters(t *testing.T) {
	// 测试无效的任务类型 (使用finetunes类型应该会失败，因为CreateTrainingsTaskRequest应该是trainings类型)
	invalidRequest := &pb.CreateTrainingsTaskRequest{
		JobType:        string(api.JobTypeFinetunes), // 使用finetunes类型，但CreateTrainingsTaskRequest应该是trainings类型
		Name:           "test-training",
		TrainFramework: "PyTorchJob",
		Image: &commonpb.ResourceIdentifier{
			Id:   "image1",
			Name: "image_name",
			Rev:  "rev1",
		},
		TrainDatasets: &pb.TrainDataset{
			Datasets: []*commonpb.ResourceIdentifier{
				{
					Id:   "dataset1",
					Name: "dataset_name",
					Rev:  "rev1",
				},
			},
			ValSize: 10,
		},
	}
	err := CheckTrainParameters(invalidRequest)
	assert.Error(t, err, "Expected error for invalid job type")

	// 测试无效的模型参数
	invalidModelRequest := &pb.CreateTrainingsTaskRequest{
		JobType:        string(api.JobTypeTrainings),
		Name:           "test-training",
		TrainFramework: "PyTorchJob",
		Image: &commonpb.ResourceIdentifier{
			Id:   "image1",
			Name: "image_name",
			Rev:  "rev1",
		},
		TrainDatasets: &pb.TrainDataset{
			Datasets: []*commonpb.ResourceIdentifier{
				{
					Id:   "dataset1",
					Name: "dataset_name",
					Rev:  "rev1",
				},
			},
			ValSize: 10,
		},
		Model: []*commonpb.ResourceIdentifier{
			{
				Id:   "",
				Name: "model_name",
				Rev:  "rev1",
			},
		},
	}
	err = CheckTrainParameters(invalidModelRequest)
	assert.Error(t, err, "Expected error for invalid model parameters")

	// 测试没有数据集的请求
	missingDatasetRequest := &pb.CreateTrainingsTaskRequest{
		JobType:        string(api.JobTypeTrainings),
		Name:           "test-training",
		TrainFramework: "PyTorchJob",
		Image: &commonpb.ResourceIdentifier{
			Id:   "image1",
			Name: "image_name",
			Rev:  "rev1",
		},
	}
	err = CheckTrainParameters(missingDatasetRequest)
	assert.Error(t, err, "Expected error for missing datasets")
}

func TestCheckHyperParameters(t *testing.T) {
	// 测试有效的超参数（full策略）
	validFullParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
		SftParams: &pb.SFTParameters{
			MaxGradNorm: 1.0,
		},
		PtParams: &pb.PTParameters{
			PerDeviceTrainBatchSize: 1,
			LrSchedulerType:         "cosine",
			DoTrain:                 true,
			OverwriteCache:          true,
			PreprocessingNumWorkers: 16,
			PlotLoss:                true,
			OverwriteOutputDir:      true,
			Bf16:                    true,
			DdpTimeout:              180000000,
		},
	}
	err := checkHyperParameters(validFullParams, "full", "sft", "ddp", &pb.TrainDataset{})
	assert.NoError(t, err, "Expected no error for valid full strategy hyper parameters")

	// 测试有效的超参数（lora策略）
	validLoraParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
		LoraParams: &pb.LoraParameters{
			LoraRank:         8,
			LoraAlpha:        16,
			LoraDropout:      0.1,
			LoraTarget:       "target1",
			AdditionalTarget: "target2",
		},
		SftParams: &pb.SFTParameters{
			MaxGradNorm: 1.0,
		},
		PtParams: &pb.PTParameters{
			PerDeviceTrainBatchSize: 1,
			LrSchedulerType:         "cosine",
			DoTrain:                 true,
			OverwriteCache:          true,
			PreprocessingNumWorkers: 16,
			PlotLoss:                true,
			OverwriteOutputDir:      true,
			Bf16:                    true,
			DdpTimeout:              180000000,
		},
	}
	err = checkHyperParameters(validLoraParams, "lora", "sft", "ddp", &pb.TrainDataset{})
	assert.NoError(t, err, "Expected no error for valid lora strategy hyper parameters")

	// 测试无效的LoRA参数（lora策略）
	invalidLoraParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
		LoraParams: &pb.LoraParameters{
			LoraRank: 0, // 无效值
		},
		SftParams: &pb.SFTParameters{
			MaxGradNorm: 1.0,
		},
		PtParams: &pb.PTParameters{
			PerDeviceTrainBatchSize: 1,
			LrSchedulerType:         "cosine",
			DoTrain:                 true,
			OverwriteCache:          true,
			PreprocessingNumWorkers: 16,
			PlotLoss:                true,
			OverwriteOutputDir:      true,
			Bf16:                    true,
			DdpTimeout:              180000000,
		},
	}
	err = checkHyperParameters(invalidLoraParams, "lora", "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid lora parameters with lora strategy")

	// 测试有效的超参数（带优化方法）
	validParamsWithOptimization := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
		OptimizationMethod:        "auto",
		SftParams: &pb.SFTParameters{
			MaxGradNorm: 1.0,
		},
		PtParams: &pb.PTParameters{
			PerDeviceTrainBatchSize: 1,
			LrSchedulerType:         "cosine",
			DoTrain:                 true,
			OverwriteCache:          true,
			PreprocessingNumWorkers: 16,
			PlotLoss:                true,
			OverwriteOutputDir:      true,
			Bf16:                    true,
			DdpTimeout:              180000000,
		},
	}
	err = checkHyperParameters(validParamsWithOptimization, "full", "sft", "ddp", &pb.TrainDataset{})
	assert.NoError(t, err, "Expected no error for valid hyper parameters with optimization method")

	// 测试无效的优化方法
	invalidOptimizationParams := &pb.HyperParameters{
		LearningRate:              0.001,
		Epochs:                    10,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		LoggingSteps:              100,
		SaveSteps:                 500,
		OptimizationMethod:        "invalid",
		SftParams: &pb.SFTParameters{
			MaxGradNorm: 1.0,
		},
		PtParams: &pb.PTParameters{
			PerDeviceTrainBatchSize: 1,
			LrSchedulerType:         "cosine",
			DoTrain:                 true,
			OverwriteCache:          true,
			PreprocessingNumWorkers: 16,
			PlotLoss:                true,
			OverwriteOutputDir:      true,
			Bf16:                    true,
			DdpTimeout:              180000000,
		},
	}
	err = checkHyperParameters(invalidOptimizationParams, "full", "sft", "ddp", &pb.TrainDataset{})
	assert.Error(t, err, "Expected error for invalid optimization method")
}
