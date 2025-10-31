// Package clients 实现工单管理服务客户端
package clients

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbticket "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"

	"google.golang.org/grpc"
)

// realTicketManagerClient 工单管理服务客户端的实际实现
type realTicketManagerClient struct {
	ticketManager pbticket.TicketManagerServiceClient
}

// 确保 realTicketManagerClient 实现了 TicketManagerClient 接口
var _ TicketManagerClient = (*realTicketManagerClient)(nil)

// NewTicketManagerClient 创建新的工单管理服务客户端实例
//
// 参数：
// - conn: gRPC 连接，用于连接工单管理服务
//
// 返回值：
//   - TicketManagerClient：工单管理服务客户端接口的实现
//     如果 conn 为 nil，返回 nil
func NewTicketManagerClient(conn *grpc.ClientConn) TicketManagerClient {
	if conn == nil {
		return nil
	}
	return &realTicketManagerClient{
		ticketManager: pbticket.NewTicketManagerServiceClient(conn),
	}
}

// CreateModelImportTicket 创建模型导入工单
func (c *realTicketManagerClient) CreateModelImportTicket(
	ctx context.Context,
	header *pbcommon.Header,
	modelID, revisionID types.UUID,
	path string,
	size int64,
	title, description, comment string,
) (string, error) {
	// 构造模型导入工单创建信息
	modelImportInfo := &pbticket.ModelImportCreateInfo{
		ModelId:   modelID.String(),
		VersionId: revisionID.String(),
		Path:      path,
		Size:      size,
	}

	// 构造工单创建请求
	request := &pbticket.CreateTicketRequest{
		Header:      header,
		Title:       title,
		Description: description,
		Type:        pbticket.TicketType_MODEL_IMPORT,
		Comment:     comment,
		ExtraInfo: &pbticket.CreateTicketRequest_ModelImportInfo{
			ModelImportInfo: modelImportInfo,
		},
	}

	// 记录请求详情
	logger := trace.GetLogger(ctx)
	logger.Infof("Creating model import ticket: modelID=%s, revisionID=%s, path=%s, size=%d bytes (%.2f MB)",
		modelID.String(), revisionID.String(), path, size, float64(size)/(1024*1024))

	// 调用工单管理服务
	response, err := c.ticketManager.CreateTicket(ctx, request)
	if err != nil {
		logger.Errorf("Failed to create model import ticket: %v", err)
		return "", fmt.Errorf("failed to create model import ticket: %w", err)
	}

	// 检查响应结果
	if response.Id == "" {
		logger.Warnf("No ticket ID returned from ticket manager, generating fake ticket ID")
		// TODO: 目前工单系统没有返回ticket ID，临时生成一个fake的ticket ID（UUID格式），后续修改
		fakeTicketID := types.NewUUID().String()
		logger.Infof("Generated fake ticket ID: %s", fakeTicketID)
		return fakeTicketID, nil
	}

	logger.Infof("Model import ticket created successfully: ticketID=%s", response.Id)
	return response.Id, nil
}

// GetTicketByID 根据工单ID获取工单详情
func (c *realTicketManagerClient) GetTicketByID(
	ctx context.Context,
	header *pbcommon.Header,
	ticketID string,
) (*pbticket.GetTicketByIdResponse, error) {
	// 构造获取工单请求
	request := &pbticket.GetTicketByIdRequest{
		Header:   header,
		TicketId: ticketID,
	}

	// 调用工单管理服务
	response, err := c.ticketManager.GetTicketByID(ctx, request)
	if err != nil {
		trace.GetLogger(ctx).Errorf("Failed to get ticket by ID %s: %v", ticketID, err)
		return nil, fmt.Errorf("failed to get ticket by ID: %w", err)
	}

	return response, nil
}

// UpdateTicket 更新工单状态
func (c *realTicketManagerClient) UpdateTicket(
	ctx context.Context,
	header *pbcommon.Header,
	ticketID string,
	action pbticket.TicketAction,
	comment string,
) error {
	// 构造更新工单请求
	request := &pbticket.UpdateTicketRequest{
		Header:   header,
		TicketId: ticketID,
		Action:   action,
		Comment:  comment,
	}

	// 调用工单管理服务
	_, err := c.ticketManager.UpdateTicket(ctx, request)
	if err != nil {
		trace.GetLogger(ctx).Errorf("Failed to update ticket %s: %v", ticketID, err)
		return fmt.Errorf("failed to update ticket: %w", err)
	}

	trace.GetLogger(ctx).Infof("Ticket %s updated successfully with action %v", ticketID, action)
	return nil
}
