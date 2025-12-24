// Package job provides client utilities for interacting with the job manager service.
// It includes functions for managing job lifecycle operations such as creating preprocess jobs.
package job

import (
	"context"
	"encoding/json"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	batchv1 "k8s.io/api/batch/v1"
)

// PreprocessJobContext contains all the parameters needed for building a preprocess job spec and meta
type PreprocessJobContext struct {
	OrgID             types.UUID
	ProjID            types.UUID
	UserID            int64
	OriginalDatasetID types.UUID
	OriginalVersionID types.UUID
	NewVersionID      types.UUID
	QueueID           types.UUID
	ComputingQuota    *pbcommon.ComputingQuotaItem
	PreprocessJobID   types.UUID
	SizeBytes         int64
	JobName           string
	JobDescription    string
}

// CreatePreprocessJob JobManager 提交预处理任务
func CreatePreprocessJob(ctx context.Context,
	header *pbcommon.Header,
	jobCtx *PreprocessJobContext,
	jobItem *batchv1.Job,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbjob.CreateJobResponse, error) {
	logger := trace.GetLogger(ctx)

	// Build JobSpec and JobMeta
	jobSpec, jobMeta, err := buildPreprocessJobSpecAndMeta(jobCtx, jobItem)
	if err != nil {
		logger.Error("CreatePreprocessJob failed to build job spec and meta",
			"error", err,
			"preprocess_job_id", jobCtx.PreprocessJobID,
		)
		return nil, err
	}

	// Call JobManager to create the job
	resp, err := jobManagerClient.CreateJob(
		ctx,
		&pbjob.CreateJobRequest{
			Header:   header,
			Metadata: jobMeta,
			Spec:     jobSpec,
		},
	)
	if err != nil {
		logger.Error("CreatePreprocessJob failed",
			"error", err,
			"preprocess_job_id", jobCtx.PreprocessJobID,
		)
		return nil, errors.NewRPCErrorf(
			codes.PreprocessJobExternalServiceError,
			"job-manager : failed to create job: %v",
			err,
		)
	}
	logger.Info("CreatePreprocessJob succeeded",
		"preprocess_job_id", jobCtx.PreprocessJobID,
		"job_id", resp.GetId(),
	)
	logger.Debugf("CreatePreprocessJob response: %+v", resp)

	return resp, nil
}

// buildPreprocessJobSpecAndMeta 构建预处理任务的JobSpec和JobMeta
func buildPreprocessJobSpecAndMeta(
	jobCtx *PreprocessJobContext,
	jobItem *batchv1.Job,
) (*pbjob.JobSpec, *pbjob.JobMeta, error) {
	// Convert the K8s job to bytes
	jobBytes, err := json.Marshal(jobItem)
	if err != nil {
		return nil, nil, errors.NewRPCErrorf(
			codes.PreprocessJobExternalServiceError,
			"failed to marshal K8s job to bytes: %v",
			err,
		)
	}

	// Build JobMeta with comprehensive metadata
	jobMeta := &pbjob.JobMeta{
		Id:             jobCtx.PreprocessJobID.String(),
		WorkloadType:   pbcommon.WorkloadType_DS_PREPROCESS,
		WorkloadId:     jobCtx.PreprocessJobID.String(),
		Priority:       jobCtx.ComputingQuota.Priority,
		OwnerId:        jobCtx.UserID,
		OrganizationId: jobCtx.OrgID.String(),
		ProjectId:      jobCtx.ProjID.String(),
		QueueId:        jobCtx.QueueID.String(),
		Name:           jobCtx.JobName,
	}

	// Build resource references (dataset and version)
	resourceRefs := []*pbjob.VersionedResource{
		{
			ResourceId:   jobCtx.OriginalDatasetID.String(),
			VersionId:    jobCtx.OriginalVersionID.String(),
			ResourceType: pbjob.VersionedResourceType_DATASET,
		},
		{
			ResourceId:   jobCtx.OriginalDatasetID.String(),
			VersionId:    jobCtx.NewVersionID.String(),
			ResourceType: pbjob.VersionedResourceType_DATASET,
		},
	}

	jobMeta.ResourceRefs = resourceRefs

	// Build JobSpec with the K8s job
	k8sObjects := &pbjob.WrappedK8SObject{
		Type:      pbjob.JobK8SObjectType_JOB,
		IsCrucial: true,
		K8SObject: jobBytes,
	}

	// Build quota items if ComputingQuota is available
	var quotaItems []*pbcommon.ComputingQuotaItem
	if jobCtx.ComputingQuota != nil {
		quotaItems = []*pbcommon.ComputingQuotaItem{jobCtx.ComputingQuota}
	}

	// Build storage quota usage based on input size
	storageQuotaUsage := &pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    jobCtx.UserID,
				ProjectId: jobCtx.ProjID.String(),
			},
		},
		AssetType:  node.AssetTypeData,
		AssetId:    jobCtx.NewVersionID.String(),
		UsageBytes: jobCtx.SizeBytes,
		Enforce:    false,
		Precheck:   false,
	}

	jobSpec := &pbjob.JobSpec{
		JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
			JobId:              jobCtx.PreprocessJobID.String(),
			QueueId:            jobCtx.QueueID.String(),
			Priority:           jobCtx.ComputingQuota.Priority,
			QuotaItems:         quotaItems,
			StorageQuotaUsages: storageQuotaUsage,
		},
		K8SObjects: []*pbjob.WrappedK8SObject{k8sObjects},
	}

	return jobSpec, jobMeta, nil
}

// ListJobs JobManager 列出任务
func ListJobs(ctx context.Context,
	header *pbcommon.Header,
	paging *pbcommon.PagingRequest,
	refResourceID *string,
	refResourceVersionID *string,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbjob.ListJobsResponse, error) {
	traceLogger := trace.GetLogger(ctx)

	// 构造筛选条件
	filters := &pbjob.JobFilters{}
	// 只检查非终止态的作业，排除终止态的作业（STOPPED、SUCCEEDED、FAILED、DELETED）
	filters.NonTerminatedOnly = true

	// 设置引用资源ID（如果提供）
	if refResourceID != nil {
		filters.RefResourceId = refResourceID
	}

	// 设置引用资源版本ID（如果提供）
	if refResourceVersionID != nil {
		filters.RefResourceVersionId = refResourceVersionID
	}

	traceLogger.Infof("ListJobs request: paging=%+v, filters=%+v, returnOnlyStatus=true", paging, filters)

	resp, err := jobManagerClient.ListJobs(
		ctx,
		&pbjob.ListJobsRequest{
			Header:           header,
			Paging:           paging,
			Filters:          filters,
			ReturnOnlyStatus: true,
		},
	)
	if err != nil {
		traceLogger.Error("ListJobs",
			"error", err,
			"ref_resource_id", refResourceID,
			"ref_resource_version_id", refResourceVersionID,
		)
		return nil, errors.NewRPCErrorf(codes.DatasetExternalServiceError, "job-manager : failed to list jobs: %v", err)
	}
	traceLogger.Info("ListJobs",
		"ref_resource_id", refResourceID,
		"ref_resource_version_id", refResourceVersionID)
	traceLogger.Infof("ListJobs response: %+v", resp)

	return resp, nil
}

// CheckVersionReference checks if a version is referenced by any jobs using ListJobs
func CheckVersionReference(ctx context.Context,
	header *pbcommon.Header,
	datasetID string,
	versionID string,
	jobManagerClient pbjob.JobManagerServiceClient,
) (bool, error) {
	traceLogger := trace.GetLogger(ctx)

	// 构造分页参数，只需要检查是否存在引用
	paging := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: 1,
	}

	// 调用ListJobs函数
	resp, err := ListJobs(
		ctx,
		header,
		paging,
		&datasetID,
		&versionID,
		jobManagerClient,
	)
	if err != nil {
		traceLogger.Error("Failed to list jobs when checking version reference",
			"error", err,
			"dataset_id", datasetID,
			"version_id", versionID,
		)
		return false, err
	}

	// 如果返回的jobs数量大于0，说明有引用
	hasReference := len(resp.Jobs) > 0
	if hasReference {
		traceLogger.Infof("Version %s of dataset %s is referenced by %d jobs", versionID, datasetID, len(resp.Jobs))
	}

	return hasReference, nil
}
