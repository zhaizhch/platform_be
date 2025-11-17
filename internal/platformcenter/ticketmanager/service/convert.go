// Package service provides service layer implementations for ticket management.
package service

import (
	"encoding/json"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/business"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

// convertBizTicketsToProto converts business layer ticket items to proto ticket items
func convertBizTicketsToProto(bizTickets []*business.BizTicketListItem) []*pb.TicketListItem {
	protoTickets := make([]*pb.TicketListItem, 0, len(bizTickets))
	for _, bizTicket := range bizTickets {
		// Handle duration field
		var duration int64
		if bizTicket.Duration != nil {
			duration = *bizTicket.Duration
		}

		itemType := pb.TicketType(pb.TicketType_value[bizTicket.Type])

		ticketItem := &pb.TicketListItem{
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
			Restart:           bizTicket.Restart, // safe: Restart only stores 0 or 1
		}

		// Set extra info based on ticket type
		ticketType := api.FromStringTicketType(bizTicket.Type)
		switch ticketType {
		case api.TicketTypeDataImport:
			var dataImportInfo pb.DataImportCreateInfo
			if err := protojson.Unmarshal(bizTicket.ExtraInfo, &dataImportInfo); err == nil {
				ticketItem.ExtraInfo = &pb.TicketListItem_DataImportInfo{
					DataImportInfo: &pb.DataImportListInfo{
						DatasetId: dataImportInfo.DatasetId,
						VersionId: dataImportInfo.VersionId,
					},
				}
			}
		case api.TicketTypeModelImport:
			var modelImportInfo pb.ModelImportCreateInfo
			if err := protojson.Unmarshal(bizTicket.ExtraInfo, &modelImportInfo); err == nil {
				ticketItem.ExtraInfo = &pb.TicketListItem_ModelImportInfo{
					ModelImportInfo: &pb.ModelImportListInfo{
						ModelId:   modelImportInfo.ModelId,
						VersionId: modelImportInfo.VersionId,
					},
				}
			}
		}

		protoTickets = append(protoTickets, ticketItem)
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
		Status:      business.TicketStatusToBeProcessed.String(),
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

// convertActivityLogs converts business layer activity logs to proto format
func (s *TicketManagerService) convertActivityLogs(bizLogs []*business.BizActivityLog) []*pb.ActivityLog {
	activityLogs := make([]*pb.ActivityLog, len(bizLogs))
	for i, log := range bizLogs {
		oldStatus := ""
		if log.OldStatus != nil {
			oldStatus = *log.OldStatus
		}
		comment := ""
		if log.Comment != nil {
			comment = *log.Comment
		}
		activityLogs[i] = &pb.ActivityLog{
			Id:            log.ID,
			OperatorId:    log.OperatorID,
			OperatorName:  log.OperatorName,
			OperatorEmail: log.OperatorEmail,
			Action:        log.Action,
			OldStatus:     oldStatus,
			NewStatus:     log.NewStatus,
			Comment:       comment,
			CreatedAt:     log.CreatedAt.Format(time.RFC3339),
		}
	}
	return activityLogs
}

// convertExtraInfo converts business layer extra info to proto format based on ticket type
func (s *TicketManagerService) convertExtraInfo(
	bizTicketDetail *business.BizTicketDetail,
) (
	*pb.GetTicketByIdResponse_DataImportInfo,
	*pb.GetTicketByIdResponse_ModelImportInfo,
	*pb.GetTicketByIdResponse_GeneralInfo,
	error,
) {
	var dataExtraInfo *pb.GetTicketByIdResponse_DataImportInfo
	var modelExtraInfo *pb.GetTicketByIdResponse_ModelImportInfo
	var generalExtraInfo *pb.GetTicketByIdResponse_GeneralInfo

	ticketType := api.FromStringTicketType(bizTicketDetail.Type)
	switch ticketType {
	case api.TicketTypeDataImport:
		// Convert JSON to specific data import info using protojson
		var dataImportInfo pb.DataImportCreateInfo
		if err := protojson.Unmarshal(bizTicketDetail.ExtraInfo, &dataImportInfo); err != nil {
			return nil, nil, nil, fmt.Errorf("failed to unmarshal data import info: %w", err)
		}
		dataExtraInfo = &pb.GetTicketByIdResponse_DataImportInfo{
			DataImportInfo: &pb.DataImportResponseInfo{
				DatasetId: dataImportInfo.DatasetId,
				VersionId: dataImportInfo.VersionId,
				Category:  dataImportInfo.Category,
				Format:    dataImportInfo.Format,
				Path:      dataImportInfo.Path,
				Size:      dataImportInfo.Size,
				// TODO: wy: 根据数据集类型修改文件格式
				AllowedExtensions: []string{"json", "jsonl", "csv", "parquet"},
			},
		}
	case api.TicketTypeModelImport:
		// Convert JSON to specific model import info using protojson
		var modelImportInfo pb.ModelImportCreateInfo
		if err := protojson.Unmarshal(bizTicketDetail.ExtraInfo, &modelImportInfo); err != nil {
			return nil, nil, nil, fmt.Errorf("failed to unmarshal model import info: %w", err)
		}
		modelExtraInfo = &pb.GetTicketByIdResponse_ModelImportInfo{
			ModelImportInfo: &pb.ModelImportResponseInfo{
				ModelId:   modelImportInfo.ModelId,
				VersionId: modelImportInfo.VersionId,
				Path:      modelImportInfo.Path,
				Size:      modelImportInfo.Size,
				// TODO: wy: 模型格式待补充
				DisallowedExtensions: []string{"exe", "bat", "sh", "py"},
			},
		}
	default:
		// Convert to general struct info
		var extraData map[string]interface{}
		if err := json.Unmarshal(bizTicketDetail.ExtraInfo, &extraData); err != nil {
			return nil, nil, nil, fmt.Errorf("failed to unmarshal extra data: %w", err)
		}
		structData, err := structpb.NewStruct(extraData)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("failed to create struct from extra data: %w", err)
		}
		generalExtraInfo = &pb.GetTicketByIdResponse_GeneralInfo{
			GeneralInfo: structData,
		}
	}

	return dataExtraInfo, modelExtraInfo, generalExtraInfo, nil
}

// convertBizTicketDetailToProto converts business layer ticket detail to proto format
func (s *TicketManagerService) convertBizTicketDetailToProto(
	bizTicketDetail *business.BizTicketDetail,
) (*pb.GetTicketByIdResponse, error) {
	// Convert ticket type
	itemTypeValue, exists := pb.TicketType_value[bizTicketDetail.Type]
	if !exists {
		return nil, fmt.Errorf("unknown ticket type: %s", bizTicketDetail.Type)
	}
	itemType := pb.TicketType(itemTypeValue)

	// Convert activity logs
	activityLogs := s.convertActivityLogs(bizTicketDetail.ActivityLogs)

	// Convert extra info based on ticket type
	extraInfo, modelExtraInfo, generalExtraInfo, err := s.convertExtraInfo(bizTicketDetail)
	if err != nil {
		return nil, err
	}

	// Build response
	response := &pb.GetTicketByIdResponse{
		Id:                 bizTicketDetail.ID.String(),
		Title:              bizTicketDetail.Title,
		Description:        util.DerefString(bizTicketDetail.Description),
		CreatorId:          bizTicketDetail.CreatorID,
		CreatorName:        bizTicketDetail.CreatorName,
		CreatorEmail:       bizTicketDetail.CreatorEmail,
		Status:             bizTicketDetail.Status,
		Type:               itemType,
		CreatedAt:          bizTicketDetail.CreatedAt.Format(time.RFC3339),
		UpdatedAt:          bizTicketDetail.UpdatedAt.Format(time.RFC3339),
		ActivityLogs:       activityLogs,
		AdminOperatorId:    bizTicketDetail.Ticket.AdminOperatorID,
		AdminOperatorName:  bizTicketDetail.AdminOperatorName,
		AdminOperatorEmail: bizTicketDetail.AdminOperatorEmail,
		OrganizationId:     bizTicketDetail.OrganizationID.String(),
		OrganizationName:   bizTicketDetail.OrganizationName,
		ProjectId:          bizTicketDetail.ProjectID.String(),
		ProjectName:        bizTicketDetail.ProjectName,
		Restart:            bizTicketDetail.Restart, // safe: Restart only stores 0 or 1 for now
	}

	// Set extra info based on type
	if extraInfo != nil {
		response.ExtraInfo = extraInfo
	} else if modelExtraInfo != nil {
		response.ExtraInfo = modelExtraInfo
	} else if generalExtraInfo != nil {
		response.ExtraInfo = generalExtraInfo
	}

	return response, nil
}
