// Package service 容错模块对外 gRPC 服务。
//
// zzc/fault-rest-scaffold 分支脚手架：
//   - 通过 grpc-gateway 暴露 /api/v2/faulttolerance/* RESTful 路由；
//   - 所有 RPC 仅打印入参日志 + 返回占位响应；
//   - 主逻辑以 TODO(zzc) 标注，真实防抖 / 标签校验 / 持久化随后续 PR 接入。
package service

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/model"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/faulttolerance"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// FaultToleranceService 自动容错模块的 gRPC 服务。
// labelChecker 为 nil 时退化为 permissive 实现，sweeper 由 platformServer 统一调度。
type FaultToleranceService struct {
	server.PlatformServiceBase
	pb.UnimplementedFaultToleranceServiceServer

	repo    repo.NodeFaultRepoInterface
	sweeper *sweeper
}

// NewFaultToleranceService 构造服务实例。db 可为 nil，脚手架场景下 repo 仅打日志。
// sweeperInterval=0 时走 defaultSweeperInterval (1min)。
func NewFaultToleranceService(
	db *gorm.DB,
	sweeperInterval time.Duration,
) (*FaultToleranceService, error) {
	r := repo.NewNodeFaultRepo(db)
	return &FaultToleranceService{
		sweeper: newSweeper(r, defaultDebounceWindow, sweeperInterval),
		repo:    r,
	}, nil
}

// ==============================
// PlatformService 接口实现
// ==============================

// ServiceName 返回服务名（用于日志/metrics 识别）。
func (s *FaultToleranceService) ServiceName() string { return "FaultToleranceService" }

// AttachToServer 将 gRPC handler 挂到 platformServer 的 grpc.Server 上。
func (s *FaultToleranceService) AttachToServer(grpcSrv *grpc.Server) {
	pb.RegisterFaultToleranceServiceServer(grpcSrv, s)
}

// GetServiceHandlerRegisterFn 返回 grpc-gateway 注册函数，用于暴露 RESTful。
func (s *FaultToleranceService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterFaultToleranceServiceHandler
}

// CollectMetrics 脚手架阶段暂不暴露自定义 metrics。
func (s *FaultToleranceService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// SweeperRunner 供 platformServer.AddRunner 调度内置 sweeper。
func (s *FaultToleranceService) SweeperRunner() server.Runner { return s.sweeper }

// ==============================
// RPC: ReportNodeFault
// ==============================

// ReportNodeFault 监控告警系统推送节点故障事件的入口。
//
// 脚手架阶段：仅打印入参 + 返回 success=true 占位 record_id，不做防抖 / 持久化。
// TODO(zzc): 依次接入
//  1. 基础字段校验 (node_name / fault_type / fault_level)；
//  2. labelChecker.HasFaultLabel，命中则 debounce 拒绝；
//  3. repo.CheckAndCreateRecord，DB 事务层兜底的防抖；
//  4. 出参带 Success=false + Message 的拒绝分支。
func (s *FaultToleranceService) ReportNodeFault(
	ctx context.Context, req *pb.NodeFaultRequest,
) (*pb.NodeFaultResponse, error) {
	_, _, _, traceID := types.GetHeaderInfo(req.GetHeader())
	ctx = trace.SetTraceInfo(ctx, traceID, 0)
	logger := trace.GetLogger(ctx)

	logger.Infow("faulttolerance.ReportNodeFault received",
		"node_name", req.GetNodeName(),
		"fault_type", req.GetFaultType().String(),
		"fault_level", req.GetFaultLevel().String(),
		"alert_timestamp", req.GetTimestamp(),
		"pods_name", req.GetPodsName(),
		"detail_len", len(req.GetDetailMessage()),
	)

	recordID := types.NewUUID().String()
	logger.Infow("faulttolerance.ReportNodeFault accepted (scaffold)", "record_id", recordID)
	return &pb.NodeFaultResponse{Success: true, RecordId: recordID}, nil
}

// ==============================
// RPC: MarkFaultRecordCompleted
// ==============================

// MarkFaultRecordCompleted 运维平台显式将故障记录归档为 COMPLETED。
//
// TODO(zzc): 依次接入
//  1. record_id UUID 合法性校验；
//  2. repo.GetByID + 幂等 already_completed 分支；
//  3. labelChecker.HasFaultLabel + FAILED_PRECONDITION；
//  4. repo.MarkCompletedByID 并发写入兼容 affected==0 幂等。
func (s *FaultToleranceService) MarkFaultRecordCompleted(
	ctx context.Context, req *pb.MarkFaultRecordCompletedRequest,
) (*pb.MarkFaultRecordCompletedResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.GetHeader())
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Infow("faulttolerance.MarkFaultRecordCompleted received",
		"record_id", req.GetRecordId(), "comment", req.GetComment(), "user_id", userID)

	return &pb.MarkFaultRecordCompletedResponse{Success: true, AlreadyCompleted: false}, nil
}

// ==============================
// RPC: ListNodeFaultRecords
// ==============================

// ListNodeFaultRecords 按筛选条件 + 分页查询故障记录，供运维大盘 / 审计使用。
//
// TODO(zzc): 依次接入
//  1. 完整 buildListParams（fault_type / fault_level / statuses / 时间窗口）；
//  2. repo.ListRecords + 分页；
//  3. modelRecordToProto 投影。
func (s *FaultToleranceService) ListNodeFaultRecords(
	ctx context.Context, req *pb.ListNodeFaultRecordsRequest,
) (*pb.ListNodeFaultRecordsResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.GetHeader())
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Infow("faulttolerance.ListNodeFaultRecords received",
		"node_name", req.GetNodeName(),
		"page", req.GetPaging().GetPage(),
		"page_size", req.GetPaging().GetPageSize(),
		"fault_type", req.GetFaultType().String(),
		"fault_level", req.GetFaultLevel().String(),
		"status_count", len(req.GetStatus()),
		"created_at_start", req.GetCreatedAtStart(),
		"created_at_end", req.GetCreatedAtEnd(),
	)

	// 预留空查询，避免 repo 返回 nil 时后续代码取长报 panic。
	_ = s.repo
	_ = model.FaultTypeUnspecified
	return &pb.ListNodeFaultRecordsResponse{Records: nil}, nil
}
