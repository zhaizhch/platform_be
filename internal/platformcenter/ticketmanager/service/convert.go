// Package service provides service layer implementations for ticket management.
package service

import (
	"encoding/json"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/business"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"
)

// convertBizTicketsToProto converts business layer ticket items to proto ticket items
func convertBizTicketsToProto(bizTickets []*business.BizTicketListItem) []*pb.TicketListItem {
	protoTickets := make([]*pb.TicketListItem, 0, len(bizTickets))
	for _, bizTicket := range bizTickets {
		// 处理duration字段
		var duration int64
		if bizTicket.Duration != nil {
			duration = *bizTicket.Duration
		}

		itemType := pb.TicketType(pb.TicketType_value[bizTicket.Type])

		protoTickets = append(protoTickets, &pb.TicketListItem{
			Id:                bizTicket.ID.String(),
			Title:             bizTicket.Title,
			Status:            bizTicket.Status,
			Type:              itemType,
			CreatorId:         bizTicket.CreatorID,
			CreatorName:       bizTicket.CreatorName,
			CreatedAt:         bizTicket.CreatedAt.Format(time.RFC3339),
			UpdatedAt:         bizTicket.UpdatedAt.Format(time.RFC3339),
			Duration:          duration,
			OrganizationName:  bizTicket.OrganizationName,
			AdminOperatorId:   bizTicket.AdminOperatorID,
			AdminOperatorName: bizTicket.AdminOperatorName,
			OrganizationId:    bizTicket.OrganizationID.String(),
			ProjectId:         bizTicket.ProjectID.String(),
			ProjectName:       bizTicket.ProjectName,
		})
	}

	return protoTickets
}

// convertProtoToTicket 将 protobuf CreateTicketRequest 转换为 api.Ticket 对象
// 处理工单创建请求中的各种字段，包括标题、描述、类型、引用工单ID等
// 参数:
//   - req: 来自客户端的工单创建请求
//
// 返回值:
//   - *api.Ticket: 转换后的工单对象
//   - *types.UUID: 引用工单的ID（如果入参有）
//   - error: 转换过程中遇到的错误，成功时为nil
func (s *TicketManagerService) convertProtoToTicket(req *pb.CreateTicketRequest) (*api.Ticket, *types.UUID, error) {
	ticket := &api.Ticket{
		Title:       req.Title,
		Description: nil,
		Type:        req.Type.String(),
		CreatorID:   req.Header.User.Id,
		Status:      pb.TicketStatus_TO_BE_PROCESSED.String(),
	}

	// Set description
	if req.Description != "" {
		ticket.Description = &req.Description
	}

	// Handle RefTicketID from the protobuf request
	var refTicketID *types.UUID
	if req.TicketId != nil && *req.TicketId != "" {
		// 如果指定了工单id，相关信息直接复制数据库中的工单内容
		parsedUUID, err := types.ParseUUID(*req.TicketId)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid ticket ID format: %w", err)
		}
		refTicketID = &parsedUUID
		return ticket, refTicketID, nil
	}

	// Set organization ID and project ID from context
	orgID, projectID, err := types.ExtractOrgAndProjectIDs(req.Header)
	if err != nil {
		return nil, nil, err
	}
	if !orgID.IsEmpty() {
		ticket.OrganizationID = orgID
	}
	if !projectID.IsEmpty() {
		ticket.ProjectID = projectID
	}

	// Convert extra_info from protobuf oneof to JSON
	extraInfo, err := s.convertExtraInfoToJSON(req)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to convert extra info: %w", err)
	}
	ticket.ExtraInfo = extraInfo

	return ticket, nil, nil
}

// convertExtraInfoToJSON converts protobuf oneof extra_info to JSON
func (s *TicketManagerService) convertExtraInfoToJSON(req *pb.CreateTicketRequest) ([]byte, error) {
	switch info := req.ExtraInfo.(type) {
	case *pb.CreateTicketRequest_DataImportInfo:
		return json.Marshal(info.DataImportInfo)
	case *pb.CreateTicketRequest_ModelImportInfo:
		return json.Marshal(info.ModelImportInfo)
	default:
		return []byte("{}"), nil
	}
}
