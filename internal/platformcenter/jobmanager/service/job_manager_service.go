package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/jmutil"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	modelinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/internalapi"
	modelsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/service"
	projectinternal "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	internalpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	modelrepo "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"
)

// JobManagerService job manager service
type JobManagerService struct {
	pb.UnimplementedJobManagerServiceServer
	db               *gorm.DB
	internalJMClient internalpb.JobManagerServiceClient
	modelLister      modelLister
}

// GetPodEvents implements [jobmanager.JobManagerServiceServer].
func (s *JobManagerService) GetPodEvents(
	ctx context.Context,
	req *pb.GetPodEventsRequest,
) (*pb.GetPodEventsResponse, error) {
	if err := jmutil.CheckViewPodAuth(ctx, req.Header, s.db); err != nil {
		zap.S().Errorf("GetPodEvents %s failed: %v", req.Name, err)
		return nil, err
	}

	resp, err := s.internalJMClient.GetPodEvents(ctx, req)
	if err != nil {
		zap.S().Errorf("GetPodEvents %s failed: %v", req.Name, err)
		return nil, err
	}
	zap.S().Infof("GetPodEvents %s", req.Name)
	return resp, nil
}

var _ pb.JobManagerServiceServer = new(JobManagerService)

type modelLister interface {
	ListModels(ctx context.Context, db *gorm.DB, modelIDs []types.UUID) (*modelinternalapi.ListModelsResponse, error)
}

type defaultModelLister struct{}

func (defaultModelLister) ListModels(
	ctx context.Context,
	db *gorm.DB,
	modelIDs []types.UUID,
) (*modelinternalapi.ListModelsResponse, error) {
	return modelinternalapi.ListModels(ctx, db, modelIDs)
}

// CreateJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) CreateJob(ctx context.Context, req *pb.CreateJobRequest) (*pb.CreateJobResponse, error) {
	// todo: 解析Header，校验&traceID
	if err := validateJobSpecAPI(req.Spec); err != nil {
		zap.S().Errorf("CreateJob failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.JobSpecInvalid, "CreateJob failed: %v", err)
	}

	queueName, err := s.getQueueName(types.MustParseUUID(req.Metadata.QueueId))
	if err != nil {
		return nil, err
	}
	req.Metadata.QueueName = queueName

	if err := s.fillModelTypes(ctx, req.Metadata.ResourceRefs); err != nil {
		return nil, err
	}

	resp, err := s.internalJMClient.CreateJob(ctx, req)
	if err != nil {
		zap.S().Errorf("CreateJob failed: %v", err)
		return nil, err
	}
	zap.S().Infof("CreateJob<%v>", req.Metadata.Id)
	return resp, nil
}

func (s *JobManagerService) getQueueName(queueID types.UUID) (string, error) {
	orgUnitMap, badIDs, err := projectinternal.GetOrgUnitsWithIDs(s.db, []*projectinternal.OrgUnit{
		{
			Type: types.QueueLevel,
			ID:   queueID,
		},
	}, false)
	if err != nil {
		return "", errors.NewRPCErrorf(codes.CreateJobFailed, "getQueueName failed: %v", err)
	}

	orgUnit := orgUnitMap[queueID.String()]
	if orgUnit == nil {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "queue %s not found, badIDs: %v", queueID, badIDs)
	}

	return orgUnit.Name, nil
}

func (s *JobManagerService) fillModelTypes(ctx context.Context, resources []*pb.VersionedResource) error {
	var modelIDs []types.UUID
	for _, resource := range resources {
		if resource.ResourceType == pb.VersionedResourceType_MODEL {
			modelIDs = append(modelIDs, types.MustParseUUID(resource.ResourceId))
		}
	}
	if len(modelIDs) == 0 {
		return nil
	}

	lister := s.modelLister
	if lister == nil {
		lister = defaultModelLister{}
	}
	modelResp, err := lister.ListModels(ctx, s.db, modelIDs)
	if err != nil {
		return errors.NewRPCErrorf(codes.CreateJobFailed, "fillModelTypes failed: %v", err)
	}
	if len(modelResp.Models) < len(modelIDs) {
		var invalidModelIDs []types.UUID
		for _, modelID := range modelIDs {
			var found bool
			for _, model := range modelResp.Models {
				if model.ID == modelID.String() {
					found = true
					break
				}
			}
			if !found {
				invalidModelIDs = append(invalidModelIDs, modelID)
			}
		}
		return errors.NewRPCErrorf(codes.InvalidArguments, "modelRefs not found in db: %v", invalidModelIDs)
	}

	for _, resource := range resources {
		for _, model := range modelResp.Models {
			if resource.ResourceId == model.ID {
				resource.ModelType = string(model.Type)
				resource.OwnerType = int32(model.OwnerType)
			}
		}
	}
	return nil
}

func validateJobSpecAPI(api *pb.JobSpec) error {
	crucialObjCount := 0
	for _, k8sObjAPI := range api.K8SObjects {
		if _, err := types.NewWrappedK8sObject(types.JobK8sObjectType(k8sObjAPI.Type.String()), k8sObjAPI.IsCrucial, k8sObjAPI.K8SObject); err != nil {
			return gerrors.Errorf("validate WrappedK8sObject<%v> failed:%v", k8sObjAPI.Type.String(), err)
		}
		if k8sObjAPI.IsCrucial {
			crucialObjCount++
		}
	}
	if crucialObjCount > 1 {
		return gerrors.New("more than 1 crucial k8sObjects in job spec")
	}
	if crucialObjCount == 0 {
		return gerrors.New("no crucial k8s object in job spec")
	}
	return nil
}

func (s *JobManagerService) deleteJobsOfWorkload(ctx context.Context, workloadID string, forced bool) error {
	jobs, _, err := repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{Filters: &pb.JobFilters{
		WorkloadIds: []string{workloadID},
	}})
	if err != nil {
		zap.S().Errorf("DeleteJobs workload<%s> failed: %v", workloadID, err)
		return errors.NewRPCErrorf(codes.DeleteJobsFailed, "deleteJobs workload<%s> failed: %v", workloadID, err)
	}

	for _, job := range jobs {
		if _, err := s.internalJMClient.DeleteJob(ctx, &internalpb.DeleteJobRequest{Id: job.ID.String(), Forced: forced}); err != nil {
			zap.S().Errorf("DeleteJob workload<%s> %s failed: %v", workloadID, job, err)
			return err
		}
		zap.S().Infof("DeleteJob workload<%s> %s", workloadID, job)
	}

	return nil
}

// DeleteJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) DeleteJobs(
	ctx context.Context,
	req *pb.DeleteJobsRequest,
) (*commonpb.BatchResponse, error) {
	// todo: 解析Header，鉴权&traceID

	var err error

	succeededIDs := make([]string, 0)

	for _, id := range req.WorkloadIds {
		if err = s.deleteJobsOfWorkload(ctx, id, req.Forced); err != nil {
			break
		}
		succeededIDs = append(succeededIDs, id)
	}

	if len(succeededIDs) == 0 {
		if err != nil {
			err = errors.NewRPCErrorf(codes.DeleteJobsFailed, "delete jobs failed: %v", err)
		} else {
			err = errors.NewRPCErrorf(codes.DeleteJobsFailed, "no jobs deleted")
		}
		return &commonpb.BatchResponse{}, err
	}

	return &commonpb.BatchResponse{
		SucceededIds: succeededIDs,
		Error:        rpcError2Pb(err),
	}, nil
}

// GetJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) GetJob(ctx context.Context, req *pb.GetJobRequest) (resp *pb.GetJobResponse, err error) {
	// todo: 解析Header，鉴权&traceID

	var job *domain.Job
	if job, err = repo.JobRepo.GetJob(ctx, s.db, types.MustParseUUID(req.Id)); err != nil {
		zap.S().Errorf("GetJob<%s> failed: %v", req.Id, err)
		if gerrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.NewRPCErrorf(codes.JobNotFound, "GetJob failed: %v", err)
		}
		return nil, errors.NewRPCErrorf(codes.GetJobFailed, "GetJob failed: %v", err)
	}
	jobAPI := convert.Job(job, true, true, true)
	zap.S().Infof("GetJob<%v>", job.ID)

	return &pb.GetJobResponse{
		Job: jobAPI,
	}, nil
}

// GetPodLog implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) GetPodLog(ctx context.Context, req *pb.GetPodLogRequest) (*pb.GetPodLogResponse, error) {
	if err := jmutil.CheckViewPodAuth(ctx, req.Header, s.db); err != nil {
		zap.S().Errorf("GetPodLog %s failed: %v", req.Name, err)
		return nil, err
	}

	resp, err := s.internalJMClient.GetPodLog(ctx, req)
	if err != nil {
		zap.S().Errorf("GetPodLog %s failed: %v", req.Name, err)
		return nil, err
	}
	zap.S().Infof("GetPodLog %s", req.Name)
	return resp, nil
}

// ListJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ListJobs(ctx context.Context, req *pb.ListJobsRequest) (*pb.ListJobsResponse, error) {
	// todo: 解析Header，鉴权&traceID

	jobs, total, err := repo.JobRepo.ListJobs(ctx, s.db, req)
	if err != nil {
		zap.S().Errorf("ListJobs failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.ListJobsFailed, "ListJobs failed: %v", err)
	}
	jobsAPI := make([]*pb.Job, len(jobs))
	includeMetadata, includeSpec, includeStatus := true, true, true
	if req.ExcludeQuotaReq {
		includeSpec = false
	}
	if req.ReturnOnlyMetadata {
		includeSpec, includeStatus = false, false
	}
	if req.ReturnOnlyStatus {
		includeMetadata, includeSpec = false, false
	}
	for i := range jobs {
		jobsAPI[i] = convert.Job(jobs[i], includeMetadata, includeSpec, includeStatus)
	}
	return &pb.ListJobsResponse{
		Jobs:       jobsAPI,
		PagingInfo: buildPagingInfo(req.Paging, total),
	}, nil
}

func buildPagingInfo(pagingReq *commonpb.PagingRequest, total *int64) *commonpb.PagingInfo {
	pagingInfo := &commonpb.PagingInfo{}
	if pagingReq != nil {
		pagingInfo.Page = pagingReq.Page
		pagingInfo.PageSize = pagingReq.PageSize
	}
	if total != nil {
		pagingInfo.Total = *total
	}
	return pagingInfo
}

// ListPods implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ListPods(ctx context.Context, req *pb.ListPodsRequest) (*pb.ListPodsResponse, error) {
	if err := jmutil.CheckViewPodAuth(ctx, req.Header, s.db); err != nil {
		zap.S().Errorf("ListPods failed: %v", err)
		return nil, err
	}

	pods, total, err := repo.PodRepo.ListPods(ctx, s.db, req)
	if err != nil {
		zap.S().Errorf("ListPods failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.ListPodsFailed, "ListJobs failed: %v", err)
	}
	podsAPI := make([]*pb.Pod, len(pods))
	for i := range pods {
		podsAPI[i] = convert.Pod(pods[i])
	}
	return &pb.ListPodsResponse{
		Pods:       podsAPI,
		PagingInfo: buildPagingInfo(req.Paging, total),
	}, nil
}

// ScaleJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ScaleJob(ctx context.Context, req *pb.ScaleJobRequest) (*emptypb.Empty, error) {
	// todo: 解析Header，校验&traceID

	var err error
	if err := validateJobSpecAPI(req.Spec); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", req.Id, err)
		return &emptypb.Empty{}, errors.NewRPCErrorf(codes.JobSpecInvalid, "ScaleJob<%s> failed: %v", req.Id, err)
	}

	var job *domain.Job
	if job, err = repo.JobRepo.GetJob(ctx, s.db, types.MustParseUUID(req.Id)); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", req.Id, err)
		if gerrors.Is(err, gorm.ErrRecordNotFound) {
			return &emptypb.Empty{}, errors.NewRPCErrorf(codes.JobNotFound, "ScaleJob<%s> failed: %v", req.Id, err)
		}
		return &emptypb.Empty{}, errors.NewRPCErrorf(codes.ScaleJobFailed, "ScaleJob<%s> failed: %v", req.Id, err)
	}

	// 任务是否支持扩缩容
	if !job.Scalable() {
		zap.S().Errorf("ScaleJob<%s> failed: not scalable for workload type<%v>", req.Id, job.Metadata.WorkloadType)
		return &emptypb.Empty{}, errors.NewRPCErrorf(
			codes.ScaleJobNotAllowed,
			"ScaleJob<%s> failed: not scalable for workload type<%v>",
			req.Id,
			job.Metadata.WorkloadType,
		)
	}

	if _, err := s.internalJMClient.ScaleJob(ctx, req); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", job.ID, err)
		return &emptypb.Empty{}, err
	}

	zap.S().Infof("ScaleJob<%s>", job.ID)
	return &emptypb.Empty{}, nil
}

func (s *JobManagerService) stopJob(ctx context.Context, job *domain.Job) error {
	if _, err := s.internalJMClient.StopJob(ctx, &internalpb.StopJobRequest{Id: job.ID.String()}); err != nil {
		zap.S().Errorf("StopJob %s failed: %v", job, err)
		return err
	}

	zap.S().Infof("StopJob %s", job)
	return nil
}

func rpcError2Pb(err error) *commonpb.ErrorResponse {
	rpcError := errors.AsRPCError(err)
	if rpcError == nil {
		return nil
	}
	return &commonpb.ErrorResponse{
		Code:    rpcError.Code,
		Message: rpcError.Message,
		Reason:  rpcError.Reason,
	}
}

// StopJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) StopJobs(ctx context.Context, req *pb.StopJobsRequest) (*commonpb.BatchResponse, error) {
	// todo: 解析Header，校验&traceID

	var err error

	var jobs []*domain.Job
	if jobs, _, err = repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{Filters: &pb.JobFilters{Ids: req.Ids}}); err != nil {
		zap.S().Errorf("StopJobs.ListJobs %+v failed: %v", req.Ids, err)
		return nil, errors.NewRPCErrorf(codes.StopJobFailed, "StopJobs.ListJobs failed: %v", err)
	}

	succeededIDs := make([]string, 0)

	for _, job := range jobs {
		if err = s.stopJob(ctx, job); err != nil {
			break
		}
		succeededIDs = append(succeededIDs, job.ID.String())
	}

	return &commonpb.BatchResponse{
		SucceededIds: succeededIDs,
		Error:        rpcError2Pb(err),
	}, nil
}

// ListHotModels implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ListHotModels(
	ctx context.Context,
	req *pb.ListHotModelsRequest,
) (*pb.ListHotModelsResponse, error) {
	// todo: jxw: 解析Header，校验&traceID

	modelCounts, err := repo.JobRepo.ListHotModels(ctx, s.db, req)
	if err != nil {
		zap.S().Errorf("ListHotModels failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.ListHotModelsFailed, "ListHotModels failed: %v", err)
	}

	m := make(map[string]*modelrepo.Model)
	modelIDs := make([]types.UUID, len(modelCounts))
	for i := range modelCounts {
		modelIDs[i] = types.MustParseUUID(modelCounts[i].ModelID)
	}

	lister := s.modelLister
	if lister == nil {
		lister = defaultModelLister{}
	}
	modelResp, err := lister.ListModels(ctx, s.db, modelIDs)
	if err != nil {
		zap.S().Errorf("ListHotModels.ListModels failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.ListHotModelsFailed, "ListHotModels.ListModels failed: %v", err)
	}
	for _, model := range modelResp.Models {
		m[model.ID] = modelsvc.ConvertAPIModelToPB(model)
	}

	modelCountsAPI := make([]*pb.ModelAndCount, len(modelCounts))
	for i := range modelCounts {
		modelCountsAPI[i] = &pb.ModelAndCount{
			Model:    m[modelCounts[i].ModelID],
			RefCount: modelCounts[i].RefCount,
		}
	}
	return &pb.ListHotModelsResponse{ModelAndCounts: modelCountsAPI}, nil
}

// DeleteWithScope implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) DeleteWithScope(
	ctx context.Context,
	req *commonpb.DeleteWithScopeRequest,
) (*emptypb.Empty, error) {
	if req.IsRemoveMember {
		return &emptypb.Empty{}, s.deleteUserJobs(ctx, req.UserId, req.ScopeType, req.ScopeId)
	}
	return &emptypb.Empty{}, s.deleteScopeJobs(ctx, req.ScopeType, req.ScopeId)
}

func (s *JobManagerService) addScopeFilters(
	filters *pb.JobFilters,
	scopeType commonpb.ScopeType,
	scopeID string,
) *pb.JobFilters {
	if filters == nil {
		filters = &pb.JobFilters{}
	}
	switch scopeType {
	case commonpb.ScopeType_SCOPE_ORGANIZATION:
		filters.OrganizationId = &scopeID
	case commonpb.ScopeType_SCOPE_PROJECT:
		filters.ProjectId = &scopeID
	case commonpb.ScopeType_SCOPE_QUEUE:
		filters.QueueId = &scopeID
	case commonpb.ScopeType_SCOPE_PLATFORM:
		filters.ClusterId = &scopeID
	}
	return filters
}

// deleteScopeJobs 使用常规删除
func (s *JobManagerService) deleteScopeJobs(ctx context.Context, scopeType commonpb.ScopeType, scopeID string) error {
	filters := &pb.JobFilters{}
	filters = s.addScopeFilters(filters, scopeType, scopeID)

	jobs, _, err := repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{
		Filters: filters,
	})
	if err != nil {
		zap.S().Errorf("DeleteWithScope scope<%s,%s> failed: %v", scopeType, scopeID, err)
		return errors.NewRPCErrorf(
			codes.DeleteWithScopeFailed,
			"DeleteWithScope scope<%s,%s> failed: %v",
			scopeType,
			scopeID,
			err,
		)
	}

	for _, job := range jobs {
		if _, err := s.internalJMClient.DeleteJob(ctx, &internalpb.DeleteJobRequest{Id: job.ID.String()}); err != nil {
			zap.S().Errorf("DeleteWithScope scope<%s,%s> %s failed: %v", scopeType, scopeID, job, err)
			return errors.NewRPCErrorf(
				codes.DeleteWithScopeFailed,
				"DeleteWithScope scope<%s,%s> %s failed: %v",
				scopeType,
				scopeID,
				job,
				err,
			)
		}
		zap.S().Errorf("DeleteWithScope scope<%s,%s> %s", scopeType, scopeID, job)
	}
	return nil
}

// deleteUserJobs 使用强制删除
func (s *JobManagerService) deleteUserJobs(
	ctx context.Context,
	userID int64,
	scopeType commonpb.ScopeType,
	scopeID string,
) error {
	filters := &pb.JobFilters{OwnerId: &userID}
	filters = s.addScopeFilters(filters, scopeType, scopeID)

	jobs, _, err := repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{
		Filters: filters,
	})
	if err != nil {
		zap.S().Errorf("DeleteWithScope userID<%v> failed: %v", userID, err)
		return errors.NewRPCErrorf(codes.DeleteWithScopeFailed, "DeleteWithScope userID<%v> failed: %v", userID, err)
	}

	for _, job := range jobs {
		if _, err := s.internalJMClient.DeleteJob(ctx, &internalpb.DeleteJobRequest{Id: job.ID.String(), Forced: true}); err != nil {
			zap.S().Errorf("DeleteWithScope userID<%v> %s failed: %v", userID, job, err)
			return errors.NewRPCErrorf(
				codes.DeleteWithScopeFailed,
				"DeleteWithScope userID<%v> %s failed: %v",
				userID,
				job,
				err,
			)
		}
		zap.S().Infof("DeleteWithScope userID<%v> %s", userID, job)
	}

	return nil
}

// UpdateJobForTest implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) UpdateJobForTest(ctx context.Context,
	req *pb.UpdateJobForTestRequest,
) (*emptypb.Empty, error) {
	if _, err := s.internalJMClient.UpdateJobForTest(ctx, req); err != nil {
		zap.S().Errorf("UpdateJobForTest jobID<%v> failed: %v", req.Id, err)
		return &emptypb.Empty{}, err
	}
	zap.S().Infof("UpdateJobForTest jobID<%v>", req.Id)
	if req.JobState == nil && req.ReadyReplicas == nil {
		zap.S().Errorf("UpdateJobForTest jobID<%v> failed: empty new jobState and readyReplicas", req.Id)
		return &emptypb.Empty{}, gerrors.New("empty new jobState and readyReplicas")
	}
	zap.S().Infof("UpdateJobForTest jobID<%v>", req.Id)
	return &emptypb.Empty{}, nil
}

// CountActiveJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) CountActiveJobs(
	ctx context.Context,
	req *pb.CountActiveJobsRequest,
) (*pb.CountActiveJobsResponse, error) {
	if err := types.ValidateHeader(req.Header, true, false, false, false); err != nil {
		zap.S().Errorf("CountActiveJobs failed: %v", err)
		return nil, err
	}
	userID, organizationID, projectID, _ := types.GetHeaderInfo(req.Header)

	excludeWT := make([]string, 0, len(req.ExcludeWorkloadTypes))
	for _, wt := range req.GetExcludeWorkloadTypes() {
		excludeWT = append(excludeWT, wt.String())
	}

	jobCounts, err := repo.JobRepo.CountActiveJobs(ctx, s.db, userID, organizationID, projectID, excludeWT)
	if err != nil {
		zap.S().Errorf("CountActiveJobs failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CountActiveJobsFailed, "CountActiveJobs failed: %v", err)
	}
	jobCountsAPI := make([]*pb.JobCount, len(jobCounts))
	for i := range jobCounts {
		jobCountsAPI[i] = &pb.JobCount{
			JobType: jobCounts[i].JobType,
			Count:   jobCounts[i].Count,
		}
	}
	return &pb.CountActiveJobsResponse{JobCounts: jobCountsAPI}, nil
}

// ListJobsWithAuth implements jobmanager.JobManagerServiceServer.
// todo: 支持管理员模式
func (s *JobManagerService) ListJobsWithAuth(
	ctx context.Context,
	req *pb.ListJobsWithAuthRequest,
) (*pb.ListJobsWithAuthResponse, error) {
	if err := types.ValidateHeader(req.Header, true, false, false, false); err != nil {
		zap.S().Errorf("ListActiveJobs failed: %v", err)
		return nil, err
	}

	jobs, total, err := repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{
		Paging:      req.Paging,
		Filters:     req.Filters,
		ReturnTotal: req.ReturnTotal,
	})
	if err != nil {
		zap.S().Errorf("ListJobsWithAuth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.ListJobsWithAuthFailed, "ListJobsWithAuth failed: %v", err)
	}
	jobsAPI := make([]*pb.Job, len(jobs))
	for i := range jobs {
		jobsAPI[i] = convert.Job(jobs[i], true, false, true)
	}
	return &pb.ListJobsWithAuthResponse{
		Jobs:       jobsAPI,
		PagingInfo: buildPagingInfo(req.Paging, total),
	}, nil
}
