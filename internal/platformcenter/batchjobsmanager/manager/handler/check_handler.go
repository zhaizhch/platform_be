// Package handler contains the business logic for train manager
package handler

import (
	"errors"
	"fmt"
	"slices"

	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
)

// CheckBatchJobParameters check train parameters
func checkBatchJobParameters(batchJob *pb.CreateBatchJobRequest) error {
	// 1 验证 name
	if err := offlinejob.CheckJobName(batchJob.GetJobName()); err != nil {
		return err
	}

	// 2 验证 job type
	if err := checkJobType(batchJob.JobType); err != nil {
		return errors.New("invalid job type")
	}

	// 3 check model
	if err := offlinejob.CheckResourceList(batchJob.GetModelConfig()); err != nil {
		return fmt.Errorf("invalid model: %w", err)
	}

	// 5 专家模式
	if batchJob.GetIsExpertMode() {
		// 1 check Image
		if err := offlinejob.CheckResourceList([]*pbcommon.ResourceIdentifier{batchJob.GetImageConfig()}); err != nil {
			return fmt.Errorf("invalid image: %w", err)
		}

		// 2 check datasets
		if err := offlinejob.CheckResourceList(batchJob.GetDatasetsConfig()); err != nil {
			return fmt.Errorf("invalid dataset: %w", err)
		}

		// 3 check code
		if err := offlinejob.CheckTrainCode(batchJob.GetTrainCodeConfig()); err != nil {
			return fmt.Errorf("invalid code: %w", err)
		}
	}

	// 6 资源
	if batchJob.GetResourceConfig() == nil {
		return errors.New("invalid resource config")
	}

	if batchJob.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)].Replica > 1 {
		return errors.New("only 1 replica allowed")
	}

	// 7 runtime
	if err := checkRunTime(batchJob.GetRuntimeConfig()); err != nil {
		return fmt.Errorf("invalid runtime: %w", err)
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

// checkListParams validates list parameters
func checkListParams(param *pb.ListBatchJobsRequest) error {
	if !slices.Contains(data.BatchJobTypeList, param.GetJobType()) {
		return errors.New("invalid job type")
	}

	return nil
}

// checkRunTime validates runtime parameters
func checkRunTime(rt *pb.RuntimeConfig) error {
	if rt.GetPriority() == "" {
		return errors.New("invalid priority")
	}

	if rt.GetQueueId() == "" {
		return errors.New("invalid queue id")
	}

	return nil
}
