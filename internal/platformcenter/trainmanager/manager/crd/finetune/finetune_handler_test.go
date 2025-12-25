package finetune

import (
	"encoding/json"
	"fmt"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestExtractHyperParamsFromRequest(t *testing.T) {
	// 构造测试数据，参考提供的test_train.py中的结构

	hyperParams := &entity.HyperParameters{
		Epochs:                    3,
		LearningRate:              0.001,
		MaxSamples:                1000,
		WarmupSteps:               1000,
		MaxSeqLength:              512,
		GradientAccumulationSteps: 1,
		OptimizationMethod:        "auto",
		LoggingSteps:              10,
		SaveSteps:                 1000,
		Template:                  "none",
		DistributionMode:          "deepspeed",
		QuantizationBit:           4,
		LoraParams: &entity.LoraParameters{
			LoraRank:         8,
			LoraAlpha:        32,
			LoraDropout:      0.1,
			LoraTarget:       "all",
			AdditionalTarget: "",
		},
		SFTParams: &entity.SFTParameters{
			BatchSize:   4,
			MaxGradNorm: 1.0,
			ValSize:     10,
		},
		PTParams: &entity.PTParameters{
			PerDeviceTrainBatchSize: 4,
			LrSchedulerType:         "cosine",
			DoTrain:                 true,
			OverwriteCache:          true,
			PreprocessingNumWorkers: 16,
			PlotLoss:                true,
			OverwriteOutputDir:      true,
			BF16:                    true,
			DdpTimeout:              180000000,
		},
		ExtraParams: map[string]interface{}{
			"custom_param1": "value1",
			"custom_param2": "123",
			"bf16":          "false",
			"test":          "true",
		},
		FSDPParams: &entity.FSDPParams{
			FSDPAutoWrapPolicy:         "TRANSFORMER_BASED_WRAP",
			FSDPBackwardPrefetch:       "BACKWARD_PRE",
			FSDPForwardPrefetch:        true,
			FSDPCPURAMEfficientLoading: true,
			FSDPOffloadParams:          true,
			FSDPShardingStrategy:       "FULL_SHARD",
			FSDPStateDictType:          "FULL_STATE_DICT",
			FSDPSyncModuleStates:       true,
			FSDPUseOrigParams:          true,
		},
		Deepspeed: &entity.Deepspeed{
			TrainMicroBatchSizePerGpu: "auto",
			ZeroOptimization: &entity.ZeroOptimization{
				Stage: 3,
				OffloadOptimizer: &entity.OffloadOptimizerConfig{
					Device:    "cpu",
					PinMemory: true,
				},
				OffloadParam: &entity.OffloadOptimizerConfig{
					Device:    "cpu",
					PinMemory: true,
				},
			},
		},
	}

	// 调用函数
	target := make(map[string]interface{})
	extractHyperParamsFromRequest(hyperParams, target, "deepspeed")

	// 打印输出结果
	fmt.Println("Output:")
	jsonData, _ := json.MarshalIndent(target, "", "  ")
	fmt.Println(string(jsonData))

	// 创建测试用的ExtraParams数据
	extraParamsMap := map[string]interface{}{
		"custom_param1": "value1",
		"custom_param2": "123",
		"bf16":          "false",
		"fp16":          "true",
	}

	extraParams, err := structpb.NewStruct(extraParamsMap)
	assert.NoError(t, err)

	// 调用mergeExtraParams函数
	crd.MergeExtraParams(extraParams, target)
	// 打印输出结果
	fmt.Println("Output:")
	jsonData, _ = json.MarshalIndent(target, "", "  ")
	fmt.Println(string(jsonData))
}
