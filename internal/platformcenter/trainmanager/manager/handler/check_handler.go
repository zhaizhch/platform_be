// Package handler contains the business logic for train manager
package handler

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
)

// CheckFineTuneParameters check fine tune parameters
func CheckFineTuneParameters(fineTuneTask *pb.CreateFinetunesTaskRequest) error {
	// 1 验证fine tune type
	if err := checkFineTuneType(fineTuneTask.GetFineTuneType()); err != nil {
		return err
	}
	// 2 验证fine tune name
	if err := offlinejob.CheckJobName(fineTuneTask.GetName()); err != nil {
		return err
	}

	// 3 验证model
	if err := offlinejob.CheckResourceList([]*pbcommon.ResourceIdentifier{fineTuneTask.Model}, false); err != nil {
		return fmt.Errorf("invalid model resource %w", err)
	}

	// 4 验证dataset
	if err := checkDataset(fineTuneTask.TrainDatasets, false); err != nil {
		return errors.New("invalid training datasets")
	}

	// 5 验证runtime_config
	if err := checkRunTimeForFineTune(fineTuneTask.RuntimeConfig); err != nil {
		return err
	}

	// 6 验证distribution_mode
	if err := checkDistributionMode(fineTuneTask.DistributionMode); err != nil {
		return err
	}

	// 7 验证fine tune parameter strategy
	if err := checkFineTuneParameterStrategy(fineTuneTask.FineTuneParameterStrategy); err != nil {
		return err
	}

	// 8 验证hyper parameters
	if err := checkHyperParameters(fineTuneTask.HyperParameters, fineTuneTask.FineTuneParameterStrategy,
		fineTuneTask.GetFineTuneType(), fineTuneTask.GetDistributionMode(), fineTuneTask.TrainDatasets); err != nil {
		return err
	}

	// 9 验证job type
	if err := checkJobType(fineTuneTask.JobType); err != nil {
		return err
	}

	return nil
}

// CheckTrainParameters check train parameters
func CheckTrainParameters(trainTask *pb.CreateTrainingsTaskRequest) error {
	// 1 验证 job type
	if err := checkJobType(trainTask.JobType); err != nil {
		return err
	}

	// 2 验证 name
	if err := offlinejob.CheckJobName(trainTask.GetName()); err != nil {
		return err
	}

	// 3 验证 image
	if err := offlinejob.CheckResourceList([]*pbcommon.ResourceIdentifier{trainTask.Image}, false); err != nil {
		return fmt.Errorf("invalid image resource%w", err)
	}

	// 4 验证train_code
	if err := offlinejob.CheckTrainCode(trainTask.TrainCode); err != nil {
		return errors.New("invalid train code")
	}

	// 5 验证model
	if err := offlinejob.CheckResourceList(trainTask.Model, true); err != nil {
		return fmt.Errorf("invalid model resource %w", err)
	}

	// 6 验证dataset
	if err := checkDataset(trainTask.TrainDatasets, true); err != nil {
		return fmt.Errorf("invalid training datasets %w", err)
	}

	// 7 验证runtime_config
	if err := checkRunTimeForTrain(trainTask.RuntimeConfig); err != nil {
		return fmt.Errorf("invalid runtime config %w", err)
	}

	// 8 验证framework
	if err := checkFramework(trainTask.TrainFramework); err != nil {
		return err
	}

	return nil
}

// checkFineTuneType validates fine tune type parameters
func checkFineTuneType(fineTuneType string) error {
	if err := check.IsString(fineTuneType); err != nil {
		return errors.New("invalid finetune type")
	}

	if !slices.Contains(api.FineTuneTypeList, fineTuneType) {
		return errors.New("invalid train job type")
	}

	return nil
}

// checkFineTuneParameterStrategy validates fine tune parameter strategy
func checkFineTuneParameterStrategy(strategy string) error {
	if err := check.IsString(strategy); err != nil {
		return errors.New("invalid finetune parameter strategy")
	}

	if !slices.Contains(api.FineTuneParameterStrategyList, strategy) {
		return errors.New("invalid finetune parameter strategy")
	}

	return nil
}

// checkJobType validates job type
func checkJobType(jobType string) error {
	if err := check.IsString(jobType); err != nil {
		return errors.New("invalid train job type")
	}

	if jobType != string(api.JobTypeTrainings) && jobType != string(api.JobTypeFinetunes) {
		return errors.New("invalid train job type")
	}

	return nil
}

// checkDistributionMode validates distribution mode
func checkDistributionMode(mode string) error {
	if err := check.IsString(mode); err != nil {
		return errors.New("invalid distribution mode")
	}

	if !slices.Contains(api.FineTuneDistributeList, mode) {
		return errors.New("invalid distribution mode")
	}

	return nil
}

// checkDataset validates dataset parameters
func checkDataset(datasets *pb.TrainDataset, allowNil bool) error {
	err := offlinejob.CheckResourceList(datasets.GetDatasets(), allowNil)
	if err != nil {
		return fmt.Errorf("invalid datasets resource %w", err)
	}

	// 验证 ValSize 字段 (0-100范围)
	if datasets.GetValSize() < 0 || datasets.GetValSize() > 100 {
		return fmt.Errorf("invalid val_size: %d, must be between 0 and 100", datasets.GetValSize())
	}

	return nil
}

func checkRunTimeForFineTune(rt *pb.TrainingRuntimeConfig) error {
	if rt == nil {
		return errors.New("runtime config is empty")
	}

	if rt.Strategy == "" || !slices.Contains(api.DeployStrategyList, rt.Strategy) {
		return errors.New("invalid strategy")
	}

	if rt.GetResourceGroups()[string(v1.PyTorchJobReplicaTypeWorker)].GetReplica() < 1 {
		return fmt.Errorf(
			"invalid rt count : %d ",
			rt.GetResourceGroups()[string(v1.PyTorchJobReplicaTypeWorker)].GetReplica(),
		)
	}

	return nil
}

// checkRunTimeForTrain validates runtime parameters
func checkRunTimeForTrain(rt *pb.TrainingRuntimeConfig) error {
	if rt == nil {
		return errors.New("runtime config is empty")
	}

	if rt.QueueId == "" {
		return errors.New("queue id is empty")
	}

	if rt.GetPriority() == "" {
		return errors.New("invalid priority")
	}

	if rt.Strategy != "" && !slices.Contains(api.DeployStrategyList, rt.Strategy) {
		return errors.New(" invalid strategy")
	}

	if rt.GetResourceGroups() == nil {
		return errors.New("invalid resource groups")
	}

	return nil
}

// checkLoraTarget validates lora target parameters
func checkLoraTarget(loraTarget string) error {
	if loraTarget != "" {
		// 检查是否包含逗号
		if strings.Contains(loraTarget, ",") {
			// 分割字符串
			targets := strings.Split(loraTarget, ",")
			// 检查每个目标是否为有效的字符串 且不为空
			for _, target := range targets {
				if target == "" || !check.IsModuleName(target) {
					return errors.New("loraTarget must be positive")
				}
			}
		} else if !check.IsModuleName(loraTarget) {
			// 检查是否为有效的字符串 且不为空
			return errors.New("loraTarget must be positive")
		}
	}
	return nil
}

// checkAdditionalTarget validates additional target parameters
func checkAdditionalTarget(additionalTarget string) error {
	if additionalTarget != "" {
		// 检查是否包含逗号
		if strings.Contains(additionalTarget, ",") {
			// 分割字符串
			targets := strings.Split(additionalTarget, ",")
			// 检查每个目标是否为有效的字符串 且不为空
			for _, target := range targets {
				if target == "" || !check.IsModuleName(target) {
					return errors.New("additionalTarget must be positive")
				}
			}
		} else if !check.IsModuleName(additionalTarget) {
			// 检查是否为有效的字符串 且不为空
			return errors.New("additionalTarget must be positive")
		}
	}
	return nil
}

// checkLoraParameters validates lora parameters
func checkLoraParameters(loraParams *pb.LoraParameters) error {
	if loraParams == nil {
		return nil
	}

	if loraParams.LoraRank <= 0 {
		return errors.New("loRA rank must be positive")
	}
	if loraParams.LoraAlpha <= 0 {
		return errors.New("loraAlpha must be positive")
	}
	if loraParams.LoraDropout < 0 || loraParams.LoraDropout >= 1 {
		return errors.New("loraDropout must be positive")
	}

	if err := checkLoraTarget(loraParams.LoraTarget); err != nil {
		return err
	}

	if err := checkAdditionalTarget(loraParams.AdditionalTarget); err != nil {
		return err
	}

	return nil
}

// checkBasicHyperParameters validates basic hyperparameters
func checkBasicHyperParameters(hp *pb.HyperParameters, fineTuneType, distributionMode string,
	datasets *pb.TrainDataset,
) error {
	if hp.LearningRate <= 0 {
		return errors.New("learning rate must be positive")
	}
	if hp.Epochs <= 0 {
		return errors.New("epochs must be positive")
	}
	// MaxSamples 为0时不检查
	if hp.MaxSamples < 0 {
		return errors.New("maxSamples must be positive")
	}
	if hp.WarmupSteps < 0 {
		return errors.New("warmupSteps must be positive")
	}
	if hp.MaxSeqLength <= 0 {
		return errors.New("maxSeqLength must be positive")
	}
	if hp.GradientAccumulationSteps <= 0 {
		return errors.New("gradientAccumulationSteps must be positive")
	}
	if hp.LoggingSteps <= 0 {
		return errors.New("loggingSteps must be positive")
	}
	if hp.SaveSteps <= 0 {
		return errors.New("saveSteps must be positive")
	}
	if fineTuneType == api.FineTuneTypeList[0] {
		hp.SftParams = nil
	} else {
		hp.PtParams = nil
		// 设置验证集比例
		if hp.GetSftParams() != nil && datasets != nil {
			datasets.ValSize = hp.GetSftParams().GetValSize()
		}
	}
	if distributionMode == api.FineTuneDistributeList[1] {
		if hp.GetDeepspeed() == nil {
			hp.Deepspeed = &pb.Deepspeed{}
		}
		hp.GetDeepspeed().TrainMicroBatchSizePerGpu = "auto"
		if hp.GetDeepspeed().GetZeroOptimization() == nil {
			hp.GetDeepspeed().ZeroOptimization = &pb.ZeroOptimization{}
		}
		hp.GetDeepspeed().GetZeroOptimization().Stage = 3
	} else {
		hp.Deepspeed = nil
	}

	return nil
}

// checkOptimizationMethod validates optimization method
func checkOptimizationMethod(method string) error {
	// 给出一个HyperParameters.OptimizationMethod默认值
	if method == "" {
		return nil // Will be set to "auto" later
	}

	// 当不为空时
	if !slices.Contains(api.OptimizationMethodList, method) {
		return fmt.Errorf("[train-api-server] invalid OptimizationMethod param %v, not allowed", method)
	}

	return nil
}

func checkHyperParameters(hp *pb.HyperParameters, parameterStrategy, fineTuneType, distributionMode string,
	datasets *pb.TrainDataset,
) error {
	if err := checkBasicHyperParameters(hp, fineTuneType, distributionMode, datasets); err != nil {
		return err
	}

	// 只有lora才去检查
	if parameterStrategy == api.FineTuneParameterStrategyList[1] {
		if loraCheckErr := checkLoraParameters(hp.LoraParams); loraCheckErr != nil {
			return loraCheckErr
		}
	}

	// 给出一个HyperParameters.OptimizationMethod默认值
	if hp.OptimizationMethod == "" {
		hp.OptimizationMethod = "auto"
	}

	// 当不为空时
	if err := checkOptimizationMethod(hp.OptimizationMethod); err != nil {
		return err
	}

	return nil
}

// checkFramework validates framework parameters
func checkFramework(framework string) error {
	if framework == "" {
		return errors.New("framework is empty")
	}

	if !slices.Contains(api.TrainFrameworkList, framework) {
		return fmt.Errorf("[train-api-server] invalid framework param %v, not allowed", framework)
	}

	return nil
}

// checkListParams validates list parameters
func checkListParams(param *pb.ListTasksRequest, jobType string) error {
	// 验证FineTuneParameterStrategy列表
	if len(param.GetFineTuneParameterStrategy()) > 0 {
		for _, strategy := range param.GetFineTuneParameterStrategy() {
			if !slices.Contains(api.FineTuneParameterStrategyList, strategy) {
				return fmt.Errorf("[train-api-server] invalid FineTuneParameterStrategy param %v, not allowed",
					strategy)
			}
		}
	}

	// 验证TrainFramework列表
	if len(param.GetTrainFramework()) > 0 {
		for _, framework := range param.GetTrainFramework() {
			if !slices.Contains(api.TrainFrameworkList, framework) {
				return fmt.Errorf("[train-api-server] invalid TrainFrameWork param %v, not allowed", framework)
			}
		}
	}

	// 验证FineTuneType列表
	if jobType == string(api.JobTypeFinetunes) {
		if len(param.GetFineTuneType()) > 0 {
			for _, fineTuneType := range param.GetFineTuneType() {
				if !slices.Contains(api.FineTuneTypeList, fineTuneType) {
					return fmt.Errorf("[train-api-server] invalid FineTuneType param %v, not allowed", fineTuneType)
				}
			}
		}
	}

	return nil
}
