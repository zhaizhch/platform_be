// Package service contains the business logic for train manager
package service

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"
)

// metricsHandler 处理训练指标相关的业务逻辑
type checkHandler struct {
	taskMgr manager.TrainTaskManagerInterface
}

func newCheckHandler(mgr manager.TrainTaskManagerInterface) *checkHandler {
	return &checkHandler{
		taskMgr: mgr,
	}
}

// checkFineTuneType validates fine tune type parameters
func checkFineTuneType(fineTuneType string) error {
	if err := check.IsString(fineTuneType); err != nil {
		return errors.New("invalid finetune type")
	}

	if !slices.Contains(common.FineTuneTypeList, fineTuneType) {
		return errors.New("invalid finetune type")
	}

	return nil
}

// checkFineTuneName validates fine tune name
func checkFineTuneName(name string) error {
	if err := check.IsString(name); err != nil {
		return errors.New("invalid Name")
	}

	if err := check.IsTrainName(name); err != nil {
		return errors.New("invalid Name")
	}

	return nil
}

// checkFineTuneParameterStrategy validates fine tune parameter strategy
func checkFineTuneParameterStrategy(strategy string) error {
	if err := check.IsString(strategy); err != nil {
		return errors.New("invalid finetune parameter strategy")
	}

	if !slices.Contains(common.FineTuneParameterStrategyList, strategy) {
		return errors.New("invalid finetune parameter strategy")
	}

	return nil
}

// checkJobType validates job type
func checkJobType(jobType string) error {
	if err := check.IsString(jobType); err != nil {
		return errors.New("invalid train job type")
	}

	if jobType != string(common.JobTypeFinetunes) {
		return errors.New("invalid train job type")
	}

	return nil
}

// checkDistributionMode validates distribution mode
func checkDistributionMode(mode string) error {
	if err := check.IsString(mode); err != nil {
		return errors.New("invalid distribution mode")
	}

	if !slices.Contains(common.FineTuneDistributeList, mode) {
		return errors.New("invalid distribution mode")
	}

	return nil
}

// CheckFineTuneParameters validates fine tune parameters
func CheckFineTuneParameters(request *pb.CreateFinetunesTaskRequest) error {
	// Check finetune type
	if err := checkFineTuneType(request.FineTuneType); err != nil {
		return err
	}

	if err := checkFineTuneName(request.Name); err != nil {
		return err
	}

	if err := checkFineTuneParameterStrategy(request.FineTuneParameterStrategy); err != nil {
		return err
	}

	if err := checkJobType(request.JobType); err != nil {
		return err
	}

	if err := checkDistributionMode(request.DistributionMode); err != nil {
		return err
	}

	// Check model
	if request.Model.GetId() == "" || request.Model.GetRev() == "" {
		return errors.New("model ID or revision is empty")
	}

	// check dataset
	if datasetCheckErr := checkDataset(request.TrainDatasets); datasetCheckErr != nil {
		return datasetCheckErr
	}

	if runtimeCheckErr := checkRunTimeForFineTune(request.GetRuntimeConfig()); runtimeCheckErr != nil {
		return runtimeCheckErr
	}

	if paramsCheckErr := checkHyperParameters(request.HyperParameters, request.FineTuneParameterStrategy); paramsCheckErr != nil {
		return paramsCheckErr
	}

	return nil
}

// checkDataset validates dataset parameters
func checkDataset(datasets *pb.TrainDataset) error {
	if len(datasets.GetDatasets()) == 0 || datasets.GetValSize() < 0 {
		return errors.New("invalid training datasets: empty datasets or negative valSize")
	}

	for _, dataset := range datasets.GetDatasets() {
		if dataset.Id == "" || dataset.Rev == "" {
			return errors.New("dataset ID or revision is empty")
		}
	}

	if datasets.GetValSize() < 0 || datasets.GetValSize() > 100 {
		return errors.New("invalid validation size: must be between 0 and 100")
	}

	return nil
}

func checkRunTimeForFineTune(rt *pb.FineTuneRuntimeConfig) error {
	if rt == nil {
		return errors.New("runtime config is empty")
	}

	if rt.Strategy == "" || slices.Contains(common.DeployStrategyList, rt.Strategy) {
		return errors.New("invalid strategy")
	}

	if rt.GetWorker().GetReplica() < 1 {
		return fmt.Errorf("invalid rt count : %d ", rt.GetWorker().GetReplica())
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
		} else if loraTarget == "" || !check.IsModuleName(loraTarget) {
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
		} else if additionalTarget == "" || !check.IsModuleName(additionalTarget) {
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
func checkBasicHyperParameters(hp *pb.HyperParameters) error {
	if hp.LearningRate <= 0 {
		return errors.New("learning rate must be positive")
	}
	if hp.BatchSize <= 0 {
		return errors.New("batch size must be positive")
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
	if hp.MaxGradNorm <= 0 {
		return errors.New("maxGradNorm must be positive")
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
	return nil
}

// checkOptimizationMethod validates optimization method
func checkOptimizationMethod(method string) error {
	// 给出一个HyperParameters.OptimizationMethod默认值
	if method == "" {
		return nil // Will be set to "auto" later
	}

	// 当不为空时
	if !slices.Contains(common.OptimizationMethodList, method) {
		return fmt.Errorf("[train-api-server] invalid OptimizationMethod param %v, not allowed", method)
	}

	return nil
}

func checkHyperParameters(hp *pb.HyperParameters, parameterStrategy string) error {
	if err := checkBasicHyperParameters(hp); err != nil {
		return err
	}

	// 只有lora才去检查
	if parameterStrategy == common.FineTuneParameterStrategyList[1] {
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
