// Package handler contains the business logic for train manager
package handler

import (
	"errors"
	"fmt"
	"slices"

	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"
)

// CheckBatchJobParameters check train parameters
func checkBatchJobParameters(batchJob *pb.CreateBatchJobRequest) error {
	if err := check.IsString(batchJob.GetJobName()); err != nil {
		return errors.New("invalid Name")
	}

	if err := checkJobType(batchJob.JobType); err != nil {
		return errors.New("invalid job type")
	}

	// check model
	if err := checkResourceList(batchJob.GetModelConfig()); err != nil {
		return fmt.Errorf("invalid model: %w", err)
	}

	// check Image
	if err := checkImage(batchJob.GetImageConfig()); err != nil {
		return fmt.Errorf("invalid image: %w", err)
	}

	if batchJob.GetIsExpertMode() {
		if err := checkPathConfig(batchJob.GetPathConfig()); err != nil {
			return fmt.Errorf("invalid path config: %w", err)
		}

		// check datasets
		if err := checkResourceList(batchJob.GetDatasetsConfig()); err != nil {
			return fmt.Errorf("invalid dataset: %w", err)
		}

		// check code
		if err := checkCode(batchJob.GetTrainCodeConfig()); err != nil {
			return fmt.Errorf("invalid code: %w", err)
		}

	}

	return nil
}

// checkJobType validates job type
func checkJobType(jobType string) error {
	if err := check.IsString(jobType); err != nil {
		return errors.New("invalid job type")
	}

	if !slices.Contains(data.BatchJobTypeList, jobType) {
		return errors.New("invalid job type")
	}

	return nil
}

// checkModel validates model parameters
func checkResourceList(resourceList []*pb.ResourceIdentifier) error {
	if len(resourceList) == 0 {
		return errors.New("model is empty")
	}

	for _, model := range resourceList {
		if err := check.IsString(model.GetId()); err != nil {
			return errors.New("invalid model id")
		}
		if err := check.IsString(model.GetRev()); err != nil {
			return errors.New("invalid model rev")
		}
		if model.GetName() == "" {
			return errors.New("model name is empty")
		}
	}

	return nil
}

// checkPathConfig validates path configuration parameters
func checkPathConfig(pathConfig *pb.PathConfig) error {
	if pathConfig == nil {
		return errors.New("path config is nil")
	}

	if err := check.IsString(pathConfig.GetInputPath()); err != nil {
		return errors.New("invalid input path")
	}

	if err := check.IsString(pathConfig.GetOutputPath()); err != nil {
		return errors.New("invalid output path")
	}

	return nil
}

// checkImage validates image parameters
func checkImage(imageConfig *pb.ResourceIdentifier) error {
	if imageConfig == nil {
		return errors.New("image config is nil")
	}

	if err := check.IsString(imageConfig.GetId()); err != nil {
		return errors.New("invalid image")
	}
	if err := check.IsString(imageConfig.GetRev()); err != nil {
		return errors.New("invalid image")
	}
	if imageConfig.GetName() == "" {
		return errors.New("image name is empty")
	}

	return nil
}

// checkCode validates code parameters
func checkCode(codeConfig *pb.TrainCodeConfig) error {
	if codeConfig == nil {
		return errors.New("code config is nil")
	}

	if err := check.IsString(codeConfig.GetCodeAddress()); err != nil {
		return errors.New("invalid code path")
	}

	if err := check.IsString(codeConfig.GetLaunchCmd()); err != nil {
		return errors.New("invalid code rev")
	}

	return nil
}

// checkListParams validates list parameters
func checkListParams(param *pb.ListBatchJobsRequest) error {
	if !slices.Contains(data.BatchJobTypeList, param.GetJobType()) {
		return errors.New("invalid job type")
	}

	return nil
}
