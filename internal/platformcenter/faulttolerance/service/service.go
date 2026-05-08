// Package service implements the platformcenter fault tolerance gRPC service and async engine.
package service

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	ftmanager "gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/repo"
	ftrunner "gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/runner"
	jmsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/service"
	trainrepo "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	jmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/faulttolerance"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// trainFtMaxRetriesFromDB implements ftmanager.FtMaxRetriesLookup using train_service.runtime_config.
type trainFtMaxRetriesFromDB struct {
	db *gorm.DB
}

func (l *trainFtMaxRetriesFromDB) MaxRetriesForJob(ctx context.Context, jobID string) (int, error) {
	id, err := types.ParseUUID(jobID)
	if err != nil {
		return 0, nil
	}
	task, err := trainrepo.NewTrainServiceRepo().GetLite(ctx, l.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, nil
		}
		return 0, err
	}
	n := int(task.RuntimeConfig.FtMaxRetries)
	if n < 0 {
		return 0, nil
	}
	return n, nil
}

// FaultToleranceService 容错模块对外 gRPC 服务。
//
// 职责：
//  1. 通过 gRPC 接收监控系统推送的节点级故障事件（ReportNodeFault），上游已去重，每条请求均落库。
//  2. 提供故障记录查询接口（ListNodeFaultRecords，可经 grpc-gateway 暴露 REST）供审计/运维大盘使用。
type FaultToleranceService struct {
	server.PlatformServiceBase
	pb.UnimplementedFaultToleranceServiceServer

	mgr      *ftmanager.Manager
	jmClient jmpb.JobManagerServiceClient
	engine   *ftrunner.Engine
}

// NewFaultToleranceService 构造 FaultToleranceService。
//
// jobManagerEndpoint 为 jobmanager 内部 gRPC 地址，在此函数内完成拨号；失败则返回错误。
// fakeK8sClient 为 true 时不拨号，使用与 platformcenter jobmanager 模块一致的内存 mock（localfvt）。
func NewFaultToleranceService(
	db *gorm.DB,
	jobManagerEndpoint string,
	fakeK8sClient bool,
) (*FaultToleranceService, error) {
	if db == nil {
		return nil, fmt.Errorf("faulttolerance service: db is nil")
	}
	var jmConn *grpc.ClientConn
	var jmClient jmpb.JobManagerServiceClient
	if fakeK8sClient {
		jmClient = jmsvc.NewFakeInternalJobManagerClient()
	} else {
		if jobManagerEndpoint == "" {
			return nil, fmt.Errorf("faulttolerance service: jobManagerEndpoint is empty")
		}
		var err error
		jmConn, err = grpc.NewClient(
			jobManagerEndpoint,
			grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
		)
		if err != nil {
			return nil, fmt.Errorf("faulttolerance service: dial jobmanager: %w", err)
		}
		jmClient = jmpb.NewJobManagerServiceClient(jmConn)
	}
	actionRepo := repo.NewFaultToleranceActionRepo(db)
	mgr := ftmanager.NewManager(
		repo.NewNodeFaultRepo(db),
		actionRepo,
		jmClient,
		&trainFtMaxRetriesFromDB{db: db},
	)
	s := &FaultToleranceService{
		mgr:      mgr,
		jmClient: jmClient,
	}
	s.engine = ftrunner.NewEngine(mgr)
	if jmConn != nil {
		s.AddDownwardClientConn("jobmanager", jmConn)
	}
	return s, nil
}

// ==============================
// PlatformService 接口实现
// ==============================

// ServiceName 返回服务名（用于日志/metrics 识别）。
func (s *FaultToleranceService) ServiceName() string {
	return "FaultToleranceService"
}

// AttachToServer 向 gRPC 服务器注册该 service。
func (s *FaultToleranceService) AttachToServer(grpcSrv *grpc.Server) {
	pb.RegisterFaultToleranceServiceServer(grpcSrv, s)
}

// GetServiceHandlerRegisterFn 返回 grpc-gateway 的注册函数，用于暴露 RESTful。
func (s *FaultToleranceService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterFaultToleranceServiceHandler
}

// CollectMetrics 当前无自定义 metrics。
func (s *FaultToleranceService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// EngineRunner 暴露内部异步容错引擎作为 server.Runner，供 platformServer.AddRunner 挂载。
func (s *FaultToleranceService) EngineRunner() server.Runner {
	return s.engine
}

// ==============================
// RPC: ReportNodeFault
// ==============================

// ReportNodeFault 监控告警系统推送节点故障事件的入口（协议层校验后落库，不做去重）。
func (s *FaultToleranceService) ReportNodeFault(
	ctx context.Context,
	req *pb.NodeFaultRequest,
) (*pb.NodeFaultResponse, error) {
	_, _, _, traceID := types.GetHeaderInfo(req.GetHeader())
	ctx = trace.SetTraceInfo(ctx, traceID, 0)
	logger := trace.GetLogger(ctx)

	logger.Infow("faulttolerance.ReportNodeFault received",
		"node_name", req.GetNodeName(),
		"fault_type", req.GetFaultType(),
		"fault_level", req.GetFaultLevel(),
		"remediation_scope", req.GetRemediationScope().String(),
		"alert_timestamp", req.GetTimestamp(),
		"detail_message", req.GetDetailMessage(),
	)

	record, err := s.mgr.ReportNodeFault(
		ctx,
		req.GetNodeName(),
		req.GetFaultType(),
		req.GetFaultLevel(),
		ftmanager.ProtoRemediationScopeToModel(req.GetRemediationScope()),
		req.GetTimestamp(),
		req.GetDetailMessage(),
	)
	if err != nil {
		logger.Errorf("ReportNodeFault: failed, node=%s: %v", req.GetNodeName(), err)
		return nil, commonerrors.NewRPCErrorf(codes.UnknownInternalError, "report node fault failed")
	}
	if record == nil {
		logger.Errorf("ReportNodeFault: unexpected empty record, node=%s", req.GetNodeName())
		return nil, commonerrors.NewRPCErrorf(codes.UnknownInternalError, "report node fault failed")
	}
	logger.Infof("ReportNodeFault: new record persisted, id=%s, node=%s, faultType=%s",
		record.ID.String(), req.GetNodeName(), req.GetFaultType())
	return &pb.NodeFaultResponse{
		Success:  true,
		RecordId: record.ID.String(),
	}, nil
}

// ==============================
// RPC: ListNodeFaultRecords
// ==============================

// ListNodeFaultRecords 按 (node_name, fault_type, status, 时间区间...) 条件分页查询故障记录。
func (s *FaultToleranceService) ListNodeFaultRecords(
	ctx context.Context,
	req *pb.ListNodeFaultRecordsRequest,
) (*pb.ListNodeFaultRecordsResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.GetHeader())
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	params, err := ftmanager.BuildListParams(req)
	if err != nil {
		return nil, err
	}

	records, total, err := s.mgr.ListNodeFaultRecords(ctx, params)
	if err != nil {
		logger.Errorf("ListNodeFaultRecords: query failed: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.ListFaultRecordsFailed, "list fault records failed")
	}

	items := make([]*pb.NodeFaultRecordItem, 0, len(records))
	for i := range records {
		items = append(items, ftmanager.ModelRecordToProto(&records[i]))
	}

	return &pb.ListNodeFaultRecordsResponse{
		Paging: &pbcommon.PagingInfo{
			Page:     params.Page,
			PageSize: params.PageSize,
			Total:    total,
		},
		Records: items,
	}, nil
}

// ListJobFaultToleranceActions handles the ListJobFaultToleranceActions RPC.
func (s *FaultToleranceService) ListJobFaultToleranceActions(
	ctx context.Context,
	req *pb.ListJobFaultToleranceActionsRequest,
) (*pb.ListJobFaultToleranceActionsResponse, error) {
	// TODO： 权限校验
	userID, _, _, traceID := types.GetHeaderInfo(req.GetHeader())
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	params, err := ftmanager.BuildListJobActionsParams(req)
	if err != nil {
		return nil, err
	}
	actions, total, err := s.mgr.ListJobFaultToleranceActions(ctx, params)
	if err != nil {
		logger.Errorf("ListJobFaultToleranceActions: query failed: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.ListFaultRecordsFailed, "list job fault tolerance actions failed")
	}
	items := make([]*pb.JobFaultToleranceActionItem, 0, len(actions))
	for i := range actions {
		items = append(items, ftmanager.ModelActionToProto(&actions[i]))
	}
	return &pb.ListJobFaultToleranceActionsResponse{
		Paging: &pbcommon.PagingInfo{
			Page:     params.Page,
			PageSize: params.PageSize,
			Total:    total,
		},
		Actions: items,
	}, nil
}
