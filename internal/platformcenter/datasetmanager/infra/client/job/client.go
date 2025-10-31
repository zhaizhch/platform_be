// Package job provides client utilities for interacting with the job manager service.
// It includes functions for managing job lifecycle operations such as stopping jobs.
package job

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// StopJobs JobManager 停止任务
func StopJobs(ctx context.Context,
	header *pbcommon.Header,
	idList types.UUIDList,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbcommon.BatchResponse, error) {
	logger := trace.GetLogger(ctx)
	resp, err := jobManagerClient.StopJobs(
		ctx,
		&pbjob.StopJobsRequest{
			Header: header,
			Ids:    idList.StringList(),
		},
	)
	if err != nil {
		logger.Error("StopJobs failed",
			"error", err,
			"job_id", idList,
		)
		return nil, errors.NewRPCErrorf(
			codes.PreprocessJobExternalServiceError,
			"job-manager : failed to stop job: %v",
			err,
		)
	}
	logger.Info("StopJobs succeeded",
		"job_id", idList,
		"response", resp,
	)

	return resp, nil
}
