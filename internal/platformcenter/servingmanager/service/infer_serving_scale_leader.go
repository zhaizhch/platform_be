package service

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	comerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"go.uber.org/zap"
	"google.golang.org/grpc"
)

const defaultLeaderDelegateGRPCPort = 22111

// InternalDelegateLeaderScale leader 侧：在 follower 已提交 scaling+sending 后执行 FSM 同步与 JM 调用。
func (s *Service) InternalDelegateLeaderScale(
	ctx context.Context,
	req *pb.InternalDelegateLeaderScaleRequest,
) (*common.SuccessResponse, error) {
	if req == nil {
		return nil, comerrors.NewRPCErrorf(codes.InvalidArguments, "request is nil")
	}
	if !s.isLeader {
		return nil, comerrors.NewRPCErrorf(codes.FailedPrecondition, "NOT_LEADER")
	}
	ctx = types.WithHeader(ctx, req.Header)
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	var op rune
	switch req.Op {
	case "scale":
		op = 's'
	case "cancel_scale":
		op = 'c'
	default:
		return nil, comerrors.NewRPCErrorf(codes.InvalidArguments, "invalid op %q", req.Op)
	}
	tid, err := types.ParseUUID(req.TaskId)
	if err != nil {
		return nil, comerrors.NewRPCErrorf(codes.InvalidArguments, "bad task_id: %v", err)
	}
	if err := s.executeLeaderScaleAfterFollowerDBCommit(ctx, tid, op); err != nil {
		return nil, handleOperateTaskError(err)
	}
	return &common.SuccessResponse{}, nil
}

// delegateLeaderScaleViaRPC follower 在 UpdateTaskStateToScaling 成功后调用，轮询副本直至 leader 执行或明确失败。
func (s *Service) delegateLeaderScaleViaRPC(
	ctx context.Context,
	op rune,
	taskID types.UUID,
	header *common.Header,
) error {
	cfg := config.GetConfig()
	if cfg == nil {
		return fmt.Errorf("config not loaded")
	}
	if header == nil {
		return fmt.Errorf("header is required for leader delegate")
	}
	addrs, err := resolveLeaderDelegateTargets(ctx, cfg.InferCenter.LeaderDelegate)
	if err != nil {
		return err
	}
	rand.Shuffle(len(addrs), func(i, j int) { addrs[i], addrs[j] = addrs[j], addrs[i] })

	opStr, ok := map[rune]string{'s': "scale", 'c': "cancel_scale"}[op]
	if !ok {
		return fmt.Errorf("unknown op %q", op)
	}
	var lastErr error
	for _, addr := range addrs {
		err := s.tryInternalDelegateLeaderScaleRPC(ctx, addr, opStr, taskID, header)
		if err == nil {
			return nil
		}
		lastErr = err
		if re := comerrors.AsRPCError(err); re != nil {
			if re.Message == "NOT_LEADER" {
				continue
			}
			return err
		}
		// 传输层错误：尝试下一副本（如无头解析到已退出 Pod 等）
		zap.S().Debugw("leader delegate: peer failed, trying next", "addr", addr, "error", err)
	}
	if lastErr != nil {
		return fmt.Errorf("leader delegate exhausted %d peers: %w", len(addrs), lastErr)
	}
	return fmt.Errorf("leader delegate: empty peer list")
}

func resolveLeaderDelegateTargets(ctx context.Context, ld config.LeaderDelegateConfig) ([]string, error) {
	port := ld.GRPCPort
	if port <= 0 {
		port = defaultLeaderDelegateGRPCPort
	}
	if len(ld.StaticTargets) > 0 {
		out := make([]string, len(ld.StaticTargets))
		copy(out, ld.StaticTargets)
		for _, a := range out {
			if a == "" || !strings.Contains(a, ":") {
				return nil, fmt.Errorf("infercenter.leaderDelegate.staticTargets entries must be host:port")
			}
		}
		return out, nil
	}
	if ld.HeadlessHost == "" {
		return nil, fmt.Errorf(
			"infercenter.leaderDelegate.headlessHost or staticTargets must be set for follower scale delegation",
		)
	}
	ips, err := net.DefaultResolver.LookupHost(ctx, ld.HeadlessHost)
	if err != nil {
		return nil, fmt.Errorf("lookup leaderDelegate.headlessHost %q: %w", ld.HeadlessHost, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no addresses for leaderDelegate.headlessHost %q", ld.HeadlessHost)
	}
	addrs := make([]string, 0, len(ips))
	for _, ip := range ips {
		addrs = append(addrs, net.JoinHostPort(ip, strconv.Itoa(port)))
	}
	return addrs, nil
}

func (s *Service) tryInternalDelegateLeaderScaleRPC(
	ctx context.Context,
	addr, opStr string,
	taskID types.UUID,
	header *common.Header,
) error {
	dialOpts := grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))
	conn, err := grpc.NewClient(addr, dialOpts...)
	if err != nil {
		return fmt.Errorf("grpc dial %s: %w", addr, err)
	}
	defer func() { _ = conn.Close() }()

	cli := pb.NewOnlineInferenceServiceClient(conn)
	_, err = cli.InternalDelegateLeaderScale(ctx, &pb.InternalDelegateLeaderScaleRequest{
		Header: header,
		TaskId: taskID.String(),
		Op:     opStr,
	})
	return err
}

// executeLeaderScaleAfterFollowerDBCommit DB 已由 follower 写入 scaling+sending 与副本目标，此处不再走 buildServingTaskScaleParams。
func (s *Service) executeLeaderScaleAfterFollowerDBCommit(
	ctx context.Context,
	taskID types.UUID,
	op rune,
) error {
	logger := trace.GetLogger(ctx)
	_task, err := s.taskMgr.GetServingTaskPO(ctx, taskID)
	if err != nil {
		return fmt.Errorf("get task: %w", err)
	}

	if api.ServingTaskState(_task.State) != api.ServingTaskStateScaling ||
		api.ServingOngoingStatus(_task.OngoingStatus) != api.ServingOngoingStatusSending {
		logger.Warnw("infer_serving_scale_leader: task not in scaling+sending, skip",
			"task_id", taskID,
			"state", api.ServingTaskState(_task.State).String(),
			"ongoing", _task.OngoingStatus,
		)
		return nil
	}

	switch op {
	case 's':
		if !_task.JobID.IsEmpty() {
			stater := s.getOrCreateServingTaskStater(ctx, _task.JobID, taskID)
			newStateStr := fsm.MapTaskStateToFSMState(
				api.ServingTaskStateScaling,
				api.ServingOngoingStatusSending,
			)
			stater.SetState(newStateStr)
			logger.Infow("infer_serving_scale_leader: FSM updated", "task_id", taskID, "state", newStateStr)
		}
		if err := s.taskMgr.ScaleServingTask(ctx, _task); err != nil {
			return fmt.Errorf("ScaleServingTask: %w", err)
		}
	case 'c':
		if _task.LastReplicas == nil {
			logger.Warnw("infer_serving_scale_leader: cancel scale but last_replicas nil", "task_id", taskID)
			return nil
		}
		if !_task.JobID.IsEmpty() {
			stater := s.getOrCreateServingTaskStater(ctx, _task.JobID, taskID)
			newStateStr := fsm.MapTaskStateToFSMState(
				api.ServingTaskStateScaling,
				api.ServingOngoingStatusSending,
			)
			stater.SetState(newStateStr)
			logger.Infow("infer_serving_scale_leader: FSM updated (cancel)", "task_id", taskID, "state", newStateStr)
		}
		if err := s.taskMgr.CancelScaleServingTask(ctx, _task); err != nil {
			return fmt.Errorf("CancelScaleServingTask: %w", err)
		}
	default:
		return fmt.Errorf("unknown op %q", op)
	}
	return nil
}
