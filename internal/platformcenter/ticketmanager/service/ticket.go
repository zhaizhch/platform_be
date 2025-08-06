package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/server"
	pbcommon "gitlab.bjuci.io/platform-be/proto/platform/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/ticketmanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// TicketManagerService struct.
type TicketManagerService struct {
	server.PlatformServiceBase

	pb.UnimplementedTicketManagerServiceServer
}

// NewTicketManagerService just empty for now.
func NewTicketManagerService() (server.PlatformService, error) {
	return &TicketManagerService{}, nil
}

// CollectMetrics just empty for now.
func (s *TicketManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *TicketManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterTicketManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *TicketManagerService) ServiceName() string {
	return "TicketManagerService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *TicketManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterTicketManagerServiceHandler
}

// CreateTicket function.
func (s *TicketManagerService) CreateTicket(ctx context.Context, request *pb.CreateTicketRequest) (reply *pbcommon.SuccessResponse, err error) {
	zap.S().Infof("CreateTicket called with request, Test Infof: %v", request)
	return &pbcommon.SuccessResponse{
		Id: "test",
	}, nil
}

// UpdateTicket function.
func (s *TicketManagerService) UpdateTicket(ctx context.Context, request *pb.UpdateTicketRequest) (reply *pbcommon.SuccessResponse, err error) {
	zap.S().Infof("UpdateTicket called with ticket_id: %v, action: %v, comment: %v", request.TicketId, request.Action, request.Comment)
	return &pbcommon.SuccessResponse{
		Id: request.TicketId,
	}, nil
}

// ListTickets function.
func (s *TicketManagerService) ListTickets(ctx context.Context, request *pb.ListTicketsRequest) (reply *pb.ListTicketsResponse, err error) {
	zap.S().Infof("ListTickets called with request: scope=%v, types=%v, statuses=%v, title=%v, org_names=%v, project_names=%v, date_range=%v-%v",
		request.Scope, request.Type, request.Status, request.Title,
		request.OrganizationId, request.ProjectId, request.CreatedAtStart, request.CreatedAtEnd)

	// 构建分页信息，添加空值检查
	var page, pageSize int32 = 1, 10 // 默认值
	if request.PagingRequest != nil {
		if request.PagingRequest.Page > 0 {
			page = request.PagingRequest.Page
		}
		if request.PagingRequest.PageSize > 0 {
			pageSize = request.PagingRequest.PageSize
		}
	}

	pagingInfo := &pbcommon.PagingInfo{
		Page:     page,
		PageSize: pageSize,
		Total:    8, // fake total count
	}

	// 返回fake数据
	fakeTickets := []*pb.TicketListItem{
		{
			Id:                "ticket-001",
			Title:             "LLM微调数据集导入",
			Status:            "TO_BE_PROCESSED",
			Type:              pb.TicketType_DATA_IMPORT,
			CreatorId:         1001,
			CreatorName:       "张三",
			CreatedAt:         "2025-01-01 10:00:00",
			UpdatedAt:         "2025-01-01 10:00:00",
			OrganizationId:    "105c1f77-507f-468b-9c14-94f488e9b6dc",
			OrganizationName:  "org-001",
			ProjectId:         "746af1b5-03c8-4bc4-b385-3cf4fb023a3a",
			ProjectName:       "proj-001",
			AdminOperatorId:   2001,
			AdminOperatorName: "李四",
			Duration:          7200, // 2小时，单位秒
		},
		{
			Id:                "ticket-002",
			Title:             "GPT模型导入",
			Status:            "PROCESSING",
			Type:              pb.TicketType_MODEL_IMPORT,
			CreatorId:         1002,
			CreatorName:       "王五",
			CreatedAt:         "2025-01-02 14:30:00",
			UpdatedAt:         "2025-01-02 15:00:00",
			OrganizationId:    "ce3e16a6-bf76-4df7-956c-2e68e6a29e76",
			OrganizationName:  "org-002",
			ProjectId:         "890e99d4-9dc6-4369-b693-1f9a10acf467",
			ProjectName:       "proj-002",
			AdminOperatorId:   2002,
			AdminOperatorName: "赵六",
			Duration:          5400, // 1.5小时，单位秒
		},
	}

	return &pb.ListTicketsResponse{
		PagingInfo: pagingInfo,
		Tickets:    fakeTickets,
	}, nil
}
