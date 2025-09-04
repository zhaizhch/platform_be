// Package service implements the gRPC service for managing training tasks.
package service

import (
	"context"
	stderrors "errors"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/infra/external"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// TrainService is online inference service
type TrainService struct {
	server.PlatformServiceBase
	pb.UnimplementedTrainServiceServer

	taskMgr manager.TrainTaskManagerInterface
}

// NewTrainService 创建 TrainService 实例
func NewTrainService(comp components.PlatformComponents) (server.PlatformService, error) {
	// 从components中获取gorm.DB实例并初始化manager
	taskMgr := manager.NewTrainTaskManager(comp.GetDB())

	return &TrainService{
		taskMgr: taskMgr,
	}, nil
}

// GetFineTuneTask 获取微调任务详情
//
//	@Summary		获取微调任务详情
//	@Description	根据训练ID获取微调任务的详细信息
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.QueryTaskRequest	true	"查询任务请求参数"
//
//	@Success		200		{object}	pb.GetTaskDetailResponse	"成功返回训练任务详情"
//	@Failure		400		{object}	pb.GetTaskDetailResponse	"请求参数错误"
//	@Failure		401		{object}	pb.GetTaskDetailResponse	"未授权访问"
//	@Failure		403		{object}	pb.GetTaskDetailResponse	"权限不足"
//	@Failure		404		{object}	pb.GetTaskDetailResponse	"任务未找到"
//	@Failure		500		{object}	pb.GetTaskDetailResponse	"内部服务器错误"
//
//	@Router			/api/v2/finetunes/{train_id} [get]
func (s *TrainService) GetFineTuneTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
) (*pb.GetTaskDetailResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to get fine tune task: %v", req.GetTrainId())

	// 2，对project进行通用鉴权
	err := external.CheckAuth(ctx)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	_id := types.MustParseUUID(req.GetTrainId())
	logger.Infof("starting to get fine tune task: %v", _id)

	// 3，获取指定对象，并检查属主
	_task, err := s.taskMgr.GetFineTuneTask(ctx, _id)
	if err != nil {
		logger.Error(err)
		errorCode := codes.GetTrainDetailFailed
		switch {
		case stderrors.Is(err, api.ErrNotFound):
			errorCode = codes.InvalidArguments
		case stderrors.Is(err, api.ErrPermissionDenied):
			errorCode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(errorCode, "failed to get fine tune task: %v", err)
	}

	// 4，转换DTO并返回
	detail := s.taskMgr.ConvertToPBTrainDetail(_task)
	return &pb.GetTaskDetailResponse{
		TrainId:     detail.TrainId,
		TrainDetail: detail,
	}, nil
}

// AttachToServer binds the TrainService to the given gRPC server.
func (s *TrainService) AttachToServer(server *grpc.Server) {
	pb.RegisterTrainServiceServer(server, s)
}

// GetServiceHandlerRegisterFn returns the function to register the service as a grpc-gateway handler.
func (s *TrainService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterTrainServiceHandler
}

// CollectMetrics returns the Prometheus collectors for the service (currently empty).
func (s *TrainService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ServiceName returns the name of the train manager service.
func (s *TrainService) ServiceName() string {
	return "TrainService"
}
