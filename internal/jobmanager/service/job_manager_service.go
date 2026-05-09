// Package service 是任务管理服务相关实现
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	internalpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
)

type (
	// JobManagerService 任务管理服务
	JobManagerService struct {
		internalpb.UnimplementedJobManagerServiceServer
		manager *manager.JobManager
	}
)

// GetPodEvents implements [jobmanager.JobManagerServiceServer].
func (j *JobManagerService) GetPodEvents(
	ctx context.Context,
	req *pb.GetPodEventsRequest,
) (*pb.GetPodEventsResponse, error) {
	events, err := resource.Repo.GetPodEvents(ctx, req.Name)

	if kerrors.IsNotFound(err) {
		zap.S().Errorf("GetPodEvents %s failed: pod not found", req.Name)
		return nil, errors.NewRPCErrorf(codes.PodNotFound, "GetPodEvents %s failed: pod not found", req.Name)
	}

	if err != nil {
		zap.S().Errorf("GetPodEvents %s failed: %v", req.Name, err)
		return nil, errors.NewRPCErrorf(codes.GetPodEventsFailed, "GetPodEvents %s failed: %v", req.Name, err)
	}

	return &pb.GetPodEventsResponse{Events: convert.PodEvents(events)}, nil
}

// NewJobManagerService 创建任务管理服务
func NewJobManagerService(mq mq.PlatformMQ) *JobManagerService {
	return &JobManagerService{
		manager: &manager.JobManager{MQ: mq},
	}
}

// GetPodLog implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) GetPodLog(ctx context.Context, req *pb.GetPodLogRequest) (*pb.GetPodLogResponse, error) {
	name, options := convert.GetPodLogRequest(req)

	logs, err := resource.Repo.GetPodLogs(ctx, name, options)

	if kerrors.IsNotFound(err) {
		zap.S().Errorf("GetPodLog %s failed: pod not found", req.Name)
		return nil, errors.NewRPCErrorf(codes.PodNotFound, "GetPodLog %s failed: pod not found", req.Name)
	}

	if err != nil {
		zap.S().Errorf("GetPodLog %s failed: %v", req.Name, err)
		return nil, errors.NewRPCErrorf(codes.GetPodLogFailed, "GetPodLog %s failed: %v", req.Name, err)
	}

	return &pb.GetPodLogResponse{Logs: logs}, nil
}

// DeleteJob implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) DeleteJob(ctx context.Context, req *internalpb.DeleteJobRequest) (*emptypb.Empty, error) {
	job := cache.GetJob(types.MustParseUUID(req.Id))
	if job == nil {
		zap.S().Errorf("DeleteJob <forced: %v> %s failed: job not found", req.Forced, job)
		return nil, errors.NewRPCErrorf(
			codes.JobNotFound,
			"DeleteJob <forced: %v> %s failed: job not found",
			req.Forced,
			job,
		)
	}

	err := j.manager.DeleteJob(ctx, job, req.Forced)
	if err != nil {
		if gerrors.Is(err, domain.ErrInvalidJobTransition) {
			zap.S().
				Errorf("DeleteJob <forced: %v> %s failed: invalid jobLatestOp transition from %v", req.Forced, job, job.Status.LatestOp.Spec.Type)
			return nil, errors.NewRPCErrorf(
				codes.InvalidJobTransition,
				"DeleteJob <forced: %v> %s failed: invalid jobLatestOp transition from %v",
				req.Forced,
				job,
				job.Status.LatestOp.Spec.Type,
			)
		}
		zap.S().
			Errorf("DeleteJob <forced: %v> %s failed: %v", req.Forced, job, err)
		return nil, errors.NewRPCErrorf(
			codes.ScaleJobFailed,
			"ScaleJob <forced: %v> %s failed: %v",
			req.Forced,
			job,
			err,
		)
	}

	zap.S().Infof("DeleteJob <forced: %v> %s", req.Forced, job)
	return &emptypb.Empty{}, nil
}

// StopJob implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) StopJob(ctx context.Context, req *internalpb.StopJobRequest) (*emptypb.Empty, error) {
	job := cache.GetJob(types.MustParseUUID(req.Id))
	if job == nil {
		zap.S().Errorf("StopJob %s failed: job not found", job)
		return nil, errors.NewRPCErrorf(codes.JobNotFound, "StopJob %s failed: job not found", job)
	}

	err := j.manager.StopJob(ctx, job)
	if err != nil {
		if gerrors.Is(err, domain.ErrInvalidJobTransition) {
			zap.S().
				Errorf("StopJob %s failed: invalid jobLatestOp transition from %v", job, job.Status.LatestOp.Spec.Type)
			return nil, errors.NewRPCErrorf(
				codes.InvalidJobTransition,
				"StopJob %s failed: invalid jobLatestOp transition from %v",
				job,
				job.Status.LatestOp.Spec.Type,
			)
		}
		zap.S().Errorf("StopJob %s> failed: %v", job, err)
		return nil, errors.NewRPCErrorf(codes.ScaleJobFailed, "ScaleJob %s failed: %v", job, err)
	}

	zap.S().Infof("StopJob %s", job)
	return &emptypb.Empty{}, nil
}

// CreateJob implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) CreateJob(ctx context.Context, req *pb.CreateJobRequest) (*pb.CreateJobResponse, error) {
	if req.Metadata.Id == "" {
		req.Metadata.Id = types.NewUUID().String()
	}
	req.Spec.JobQuotaRequestDetail.JobId = req.Metadata.Id
	req.Spec.JobQuotaRequestDetail.QueueId = req.Metadata.QueueId
	job := convert.JobAPI(req)
	err := j.manager.CreateJob(ctx, job)
	if err != nil {
		if manager.IsErrDuplicateJobID(err) {
			zap.S().Errorf("CreateJob %s failed: %v", job, err)
			return &pb.CreateJobResponse{}, errors.NewRPCErrorf(codes.DuplicateJobID, "CreateJob failed: %v", err)
		}
		zap.S().Errorf("CreateJob %s failed: %v", job, err)
		return &pb.CreateJobResponse{}, errors.NewRPCErrorf(codes.CreateJobFailed, "CreateJob failed: %v", err)
	}
	zap.S().Infof("CreateJob %s", job)
	return &pb.CreateJobResponse{Id: job.ID.String()}, nil
}

// ScaleJob implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) ScaleJob(ctx context.Context, req *pb.ScaleJobRequest) (*emptypb.Empty, error) {
	job := cache.GetJob(types.MustParseUUID(req.Id))
	if job == nil {
		zap.S().Errorf("ScaleJob %s failed: job not found", job)
		return nil, errors.NewRPCErrorf(codes.JobNotFound, "ScaleJob %s failed: job not found", job)
	}
	req.Spec.JobQuotaRequestDetail.JobId = job.ID.String()
	req.Spec.JobQuotaRequestDetail.QueueId = job.Metadata.Ownership.QueueID.String()
	newSpec := convert.JobSpecAPI(req.Spec)

	err := j.manager.ScaleJob(ctx, job, &newSpec)
	if err != nil {
		if gerrors.Is(err, domain.ErrInvalidJobTransition) {
			zap.S().
				Errorf("ScaleJob %s failed: invalid jobLatestOp transition from %v", job, job.Status.LatestOp.Spec.Type)
			return nil, errors.NewRPCErrorf(
				codes.InvalidJobTransition,
				"ScaleJob %s failed: invalid jobLatestOp transition from %v",
				job,
				job.Status.LatestOp.Spec.Type,
			)
		}
		zap.S().
			Errorf("ScaleJob %s> failed: %v", job, err)
		return nil, errors.NewRPCErrorf(codes.ScaleJobFailed, "ScaleJob %s failed: %v", job, err)
	}

	zap.S().Infof("ScaleJob %s", job)
	return &emptypb.Empty{}, nil
}

// UpdateJobForTest implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) UpdateJobForTest(ctx context.Context,
	req *pb.UpdateJobForTestRequest,
) (*emptypb.Empty, error) {
	job := cache.GetJob(types.MustParseUUID(req.Id))
	if job == nil {
		zap.S().Errorf("UpdateJobForTest %s failed: job not found", job)
		return nil, errors.NewRPCErrorf(codes.JobNotFound, "UpdateJobForTest %s failed: job not found", job)
	}

	var newJobState *domain.JobState
	if req.JobState != nil {
		tmpState := domain.JobState(req.JobState.String())
		newJobState = &tmpState
	}

	return &emptypb.Empty{}, j.manager.UpdateJobForTest(ctx, job, newJobState, req.ReadyReplicas)
}

// LabelNodeUnavailable implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) LabelNodeUnavailable(
	ctx context.Context,
	req *internalpb.LabelNodeUnavailableRequest,
) (*emptypb.Empty, error) {
	if err := resource.Repo.LabelFaultNode(ctx, req.NodeName, req.LabelKey, req.LabelValue); err != nil {
		zap.S().Errorf("LabelFaultNode node=%s failed: %v", req.NodeName, err)
		return nil, errors.NewRPCErrorf(
			codes.LabelNodeUnavailableFailed,
			"LabelFaultNode node=%s failed: %v",
			req.NodeName,
			err,
		)
	}
	return &emptypb.Empty{}, nil
}

// CheckNodeLabel implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) CheckNodeLabel(
	ctx context.Context,
	req *internalpb.CheckNodeLabelRequest,
) (*internalpb.CheckNodeLabelResponse, error) {
	if req.NodeName == "" || req.LabelKey == "" {
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"CheckNodeLabel invalid args: node_name/label_key required",
		)
	}
	has, err := resource.Repo.MatchNodeLabel(ctx, req.NodeName, req.LabelKey, req.LabelValue)
	if err != nil {
		zap.S().Errorf("CheckNodeLabel node=%s label=%s value=%q failed: %v",
			req.NodeName, req.LabelKey, req.LabelValue, err)
		return nil, errors.NewRPCErrorf(
			codes.CheckNodeLabelFailed,
			"CheckNodeLabel node=%s label=%s value=%q failed: %v",
			req.NodeName, req.LabelKey, req.LabelValue, err,
		)
	}
	return &internalpb.CheckNodeLabelResponse{HasLabel: has}, nil
}

// ForceDeletePod implements jobmanager.JobManagerServiceServer.
func (j *JobManagerService) ForceDeletePod(
	ctx context.Context,
	req *internalpb.ForceDeletePodRequest,
) (*emptypb.Empty, error) {
	if req.Namespace == "" || req.PodName == "" {
		return nil, errors.NewRPCErrorf(
			codes.ForceDeletePodInvalidArgs,
			"ForceDeletePod invalid args: namespace/pod_name required",
		)
	}
	if err := resource.Repo.ForceDeletePod(ctx, req.Namespace, req.PodName, req.GracePeriodSeconds); err != nil {
		zap.S().Errorf("ForceDeletePod %s/%s failed: %v", req.Namespace, req.PodName, err)
		return nil, errors.NewRPCErrorf(
			codes.ForceDeletePodFailed,
			"ForceDeletePod %s/%s failed: %v",
			req.Namespace,
			req.PodName,
			err,
		)
	}
	zap.S().Infof("ForceDeletePod %s/%s", req.Namespace, req.PodName)
	return &emptypb.Empty{}, nil
}

// ListFaultTolerancePodsOnNode implements jobmanager.JobManagerServiceServer.
//
// 供 fault-tolerance 引擎在节点故障恢复流程中使用：
//   - 仅返回该节点上启用了 EnableAutoFaultTolerance=true 的平台 AI Pod；
//   - req.OnlyGpu=true 时进一步过滤：只返回至少申请了一种加速器资源的 Pod，
//     用于 GPU 类故障场景避免误伤 CPU 类负载。
func (j *JobManagerService) ListFaultTolerancePodsOnNode(
	ctx context.Context,
	req *internalpb.ListFaultTolerancePodsOnNodeRequest,
) (*internalpb.ListFaultTolerancePodsOnNodeResponse, error) {
	if req.NodeName == "" {
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"ListFaultTolerancePodsOnNode invalid args: node_name required",
		)
	}
	pods, err := resource.Repo.ListFaultTolerancePods(ctx, req.NodeName, req.OnlyGpu)
	if err != nil {
		zap.S().Errorf("ListFaultTolerancePodsOnNode node=%s failed: %v", req.NodeName, err)
		return nil, errors.NewRPCErrorf(
			codes.ListFaultTolerancePodsFailed,
			"ListFaultTolerancePodsOnNode node=%s failed: %v", req.NodeName, err,
		)
	}

	resp := &internalpb.ListFaultTolerancePodsOnNodeResponse{
		Pods: make([]*internalpb.FaultTolerancePod, 0, len(pods)),
	}
	for i := range pods {
		resp.Pods = append(resp.Pods, &internalpb.FaultTolerancePod{
			Namespace: pods[i].Namespace,
			Name:      pods[i].Name,
			Labels:    pods[i].Labels,
			Phase:     pods[i].Phase,
		})
	}
	zap.S().Infof("ListFaultTolerancePodsOnNode node=%s onlyGPU=%v matched=%d",
		req.NodeName, req.OnlyGpu, len(resp.Pods))
	return resp, nil
}

var _ internalpb.JobManagerServiceServer = new(JobManagerService)
