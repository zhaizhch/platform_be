// Package service provides service layer implementations for ticket management.
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/utils"
	modelrepoapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	modelinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/business"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// convertBizTicketsToProto converts business layer ticket items to proto ticket items
func (s *TicketManagerService) convertBizTicketsToProto(bizTickets []*business.BizTicketListItem) []*pb.TicketListItem {
	protoTickets := make([]*pb.TicketListItem, 0, len(bizTickets))
	for _, bizTicket := range bizTickets {
		// Handle duration field
		var duration int64
		if bizTicket.Duration != nil {
			duration = *bizTicket.Duration
		}

		itemType := pb.TicketType(pb.TicketType_value[bizTicket.Type])

		ticketItem := &pb.TicketListItem{
			Id:                 bizTicket.ID.String(),
			Title:              bizTicket.Title,
			Status:             bizTicket.Status,
			Type:               itemType,
			CreatorId:          bizTicket.CreatorID,
			CreatorName:        bizTicket.CreatorName,
			CreatedAt:          bizTicket.CreatedAt.Format(time.RFC3339),
			UpdatedAt:          bizTicket.UpdatedAt.Format(time.RFC3339),
			Duration:           duration,
			OrganizationName:   bizTicket.OrganizationName,
			AdminOperatorId:    bizTicket.AdminOperatorID,
			AdminOperatorName:  bizTicket.AdminOperatorName,
			OrganizationId:     bizTicket.OrganizationID.String(),
			ProjectId:          bizTicket.ProjectID.String(),
			ProjectName:        bizTicket.ProjectName,
			ProjectStatus:      bizTicket.ProjectStatus,
			OrganizationStatus: bizTicket.OrganizationStatus,
			Restart:            bizTicket.Restart, // safe: Restart only stores 0 or 1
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
//
//nolint:funlen // logic is clear, do not optimize length
func (s *TicketManagerService) convertExtraInfo(
	bizTicketDetail *business.BizTicketDetail,
	datasetName string,
	versionName string,
	modelDetails *modelinternalapi.GetModelRevisionDetailsResponse,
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

		// Determine allowed extensions based on format
		var allowedExtensions []string
		var recommendCommand string
		switch dataImportInfo.Category {
		case string(types.DatasetCategorySFT):
			allowedExtensions = constants.LLMFTExtensions
			// Generate rsync command for SFT format
			recommendCommand = generateRsyncCommand(allowedExtensions)
		case string(types.DatasetCategoryContinuePreTraining):
			allowedExtensions = constants.PreTrainingExtensions
			// Generate rsync command for ALPACA_PT format
			recommendCommand = generateRsyncCommand(allowedExtensions)
		default:
			// For other formats, show common file extensions
			allowedExtensions = constants.GeneralExtensions
			// Generate rsync command for other formats with all allowed extensions
			recommendCommand = generateRsyncCommand(allowedExtensions)
		}

		dataExtraInfo = &pb.GetTicketByIdResponse_DataImportInfo{
			DataImportInfo: &pb.DataImportResponseInfo{
				DatasetId:         dataImportInfo.DatasetId,
				VersionId:         dataImportInfo.VersionId,
				Category:          dataImportInfo.Category,
				Format:            dataImportInfo.Format,
				Path:              utils.ConstructFullStoragePath(dataImportInfo.Path, &config.GetConfig().Common),
				Size:              dataImportInfo.Size,
				AllowedExtensions: allowedExtensions,
				DatasetName:       datasetName,
				VersionName:       versionName,
				RecommendCommand:  recommendCommand,
			},
		}
	case api.TicketTypeModelImport:
		// Convert JSON to specific model import info using protojson
		var modelImportInfo pb.ModelImportCreateInfo
		if err := protojson.Unmarshal(bizTicketDetail.ExtraInfo, &modelImportInfo); err != nil {
			return nil, nil, nil, fmt.Errorf("failed to unmarshal model import info: %w", err)
		}

		// Generate rsync command for model import with excluded extensions
		recommendCommand := generateRsyncCommandWithExcludes(constants.ModelDisallowedExtensions)

		var model *pbmodel.Model
		var revision *pbmodel.ModelRevision

		//nolint:nestif // business logic is clear, do not optimize
		if modelDetails != nil {
			if modelDetails.Model != nil {
				var err error
				model, err = convertModelToProto(modelDetails.Model)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("failed to convert model to proto: %w", err)
				}
			}
			if modelDetails.Revision != nil {
				var err error
				revision, err = convertRevisionToProto(modelDetails.Revision)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("failed to convert revision to proto: %w", err)
				}
			}
		}

		modelExtraInfo = &pb.GetTicketByIdResponse_ModelImportInfo{
			ModelImportInfo: &pb.ModelImportResponseInfo{
				ModelId:              modelImportInfo.ModelId,
				VersionId:            modelImportInfo.VersionId,
				Path:                 modelImportInfo.Path,
				Size:                 modelImportInfo.Size,
				DisallowedExtensions: constants.ModelDisallowedExtensions,
				RecommendCommand:     recommendCommand,
				ModelDetails:         model,
				RevisionDetails:      revision,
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
	_ context.Context,
	bizTicketDetail *business.BizTicketDetail,
	datasetName string,
	versionName string,
	modelDetails *modelinternalapi.GetModelRevisionDetailsResponse,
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
	extraInfo, modelExtraInfo, generalExtraInfo, err := s.convertExtraInfo(
		bizTicketDetail,
		datasetName,
		versionName,
		modelDetails,
	)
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
		ProjectStatus:      bizTicketDetail.ProjectStatus,
		OrganizationStatus: bizTicketDetail.OrganizationStatus,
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

// generateRsyncCommand generates an rsync command with include patterns for given file extensions
func generateRsyncCommand(extensions []string) string {
	if len(extensions) == 0 {
		return "rsync -avz --checksum --include='*/' --exclude='*' <source>/ <destination>/"
	}

	includePatterns := make([]string, 0, len(extensions))
	for _, ext := range extensions {
		includePatterns = append(includePatterns, "--include='*."+ext+"'")
	}

	return "rsync -avz --checksum --include='*/' " + strings.Join(
		includePatterns,
		" ",
	) + " --exclude='*' <source>/ <destination>/"
}

// generateRsyncCommandWithExcludes generates an rsync command with exclude patterns for disallowed file extensions
func generateRsyncCommandWithExcludes(disallowedExtensions []string) string {
	if len(disallowedExtensions) == 0 {
		return "rsync -avz --checksum <source>/ <destination>/"
	}

	excludePatterns := make([]string, 0, len(disallowedExtensions))
	for _, ext := range disallowedExtensions {
		excludePatterns = append(excludePatterns, "--exclude='*."+ext+"'")
	}

	return "rsync -avz --checksum " + strings.Join(excludePatterns, " ") + " <source>/ <destination>/"
}

// convertModelToProto converts API layer Model to Proto layer Model
func convertModelToProto(m *modelrepoapi.Model) (*pbmodel.Model, error) {
	if m == nil {
		return nil, nil
	}

	var extraInfo *structpb.Struct
	if m.ExtraInfo != nil {
		var err error
		extraInfo, err = structpb.NewStruct(m.ExtraInfo)
		if err != nil {
			return nil, fmt.Errorf("failed to convert extra info: %w", err)
		}
	}

	var ownerID int64
	if m.OwnerID != nil {
		ownerID = *m.OwnerID
	}
	revisions := make([]*pbmodel.ModelRevision, 0, len(m.Revisions))
	for _, rev := range m.Revisions {
		protoRev, err := convertRevisionToProto(rev)
		if err != nil {
			return nil, fmt.Errorf("failed to convert revision to proto: %w", err)
		}
		revisions = append(revisions, protoRev)
	}
	var specs *pbmodel.ModelSpecs
	if m.Specs != nil {
		specs = &pbmodel.ModelSpecs{
			MaxContextLength:    m.Specs.MaxContextLength,
			ModelFamily:         m.Specs.ModelFamily,
			SupportThinking:     m.Specs.SupportThinking,
			EmbeddingDimensions: m.Specs.EmbeddingDimensions,
			EmbeddingTokens:     m.Specs.EmbeddingTokens,
		}
	}

	return &pbmodel.Model{
		Id:               m.ID,
		Name:             m.Name,
		Type:             pbmodel.ModelType(pbmodel.ModelType_value[string(m.Type)]),
		Usages:           usagesToStrings(m.Usages),
		Language:         pbmodel.Language(pbmodel.Language_value[string(m.Language)]),
		CreatorId:        m.CreatorID,
		CreatorName:      m.CreatorName,
		Builtin:          m.Builtin,
		Recommended:      m.Recommended,
		ClusterId:        util.DerefString(m.ClusterID),
		ClusterName:      m.ClusterName,
		OrganizationId:   util.DerefString(m.OrganizationID),
		OrganizationName: m.OrganizationName,
		ProjectId:        util.DerefString(m.ProjectID),
		ProjectName:      m.ProjectName,
		OwnerId:          ownerID,
		OwnerName:        m.OwnerName,
		Ownertype:        pbcommon.Ownership(m.OwnerType),
		Frameworks:       m.Frameworks,
		Description:      m.Description,
		Readme:           m.Readme,
		State:            pbmodel.ModelState(pbmodel.ModelState_value[string(m.State)]),
		CreatedAt:        timestamppb.New(m.CreatedAt),
		UpdatedAt:        timestamppb.New(m.UpdatedAt),
		SourceWebsite:    pbmodel.SourceWebsite(pbmodel.SourceWebsite_value[string(m.SourceWebsite)]),
		SourceModelId:    m.SourceModelID,
		Specs:            specs,
		ExtraInfo:        extraInfo,
		Revisions:        revisions,
		Tags:             m.Tags,
	}, nil
}

func usagesToStrings(usages []modelrepoapi.Usage) []string {
	if len(usages) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(usages))
	for _, u := range usages {
		s := strings.TrimSpace(string(u))
		if s == "" {
			continue
		}
		out = append(out, s)
	}
	return out
}

// convertRevisionToProto converts API layer ModelRevision to Proto layer ModelRevision
func convertRevisionToProto(r *modelrepoapi.ModelRevision) (*pbmodel.ModelRevision, error) {
	if r == nil {
		return nil, nil
	}

	var extraInfo *structpb.Struct
	if r.ExtraInfo != nil {
		var err error
		extraInfo, err = structpb.NewStruct(r.ExtraInfo)
		if err != nil {
			return nil, fmt.Errorf("failed to convert extra info: %w", err)
		}
	}

	var files *structpb.Struct
	if r.Files != nil {
		var err error
		files, err = structpb.NewStruct(r.Files)
		if err != nil {
			return nil, fmt.Errorf("failed to convert files: %w", err)
		}
	}

	return &pbmodel.ModelRevision{
		Id:                  r.ID,
		Name:                r.Name,
		ModelId:             r.ModelID,
		Description:         r.Description,
		CreatedAt:           timestamppb.New(r.CreatedAt),
		AvailableAt:         timestamppb.New(derefTime(r.AvailableAt)),
		UpdatedAt:           timestamppb.New(r.UpdatedAt),
		State:               pbmodel.RevisionState(pbmodel.RevisionState_value[string(r.State)]),
		ImportMethod:        pbmodel.ImportMethod(pbmodel.ImportMethod_value[string(r.ImportMethod)]),
		SourceId:            r.SourceID,
		FileMountPath:       r.FileMountPath,
		SaveasStoragePath:   r.SaveAsStoragePath,
		Readme:              r.Readme,
		Files:               files,
		TotalSize:           r.TotalSize,
		UploadEstimatedSize: r.UploadEstimatedSize,
		UploadModelId:       r.UploadModelID,
		ExtraInfo:           extraInfo,
	}, nil
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
