package usecase

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
)

// ServingTaskToSchema convert domain object from DB to schema object
func servingTaskInfoToSchema(s *api.ServingTaskInfo) (*ServingTaskListItem, error) {
	if s == nil || s.ID.IsEmpty() {
		return nil, api.ErrInvalidData
	}
	item := &ServingTaskListItem{
		ServingTaskInfo: *s, // 直接浅拷贝内嵌部分
	}
	return item, nil
}

// ServingTaskToSchema convert domain object from DB to schema object
func servingTaskToSchema(s *api.ServingTaskPO) (*ServingTask, error) {
	if s == nil || s.ID.IsEmpty() {
		return nil, api.ErrInvalidData
	}
	task := &ServingTask{
		ServingTaskPO: *s, // 直接浅拷贝内嵌部分
	}
	return task, nil
}

// inferServiceToSchema convert domain object from DB to schema object
func inferServiceToSchema(svc *api.InferServicePO) (*InferService, error) {
	if svc == nil || svc.ID.IsEmpty() {
		return nil, api.ErrInvalidData
	}
	item := &InferService{
		BaseModel: types.BaseModel{
			ID:        svc.ID,
			CreatedAt: svc.CreatedAt,
			UpdatedAt: svc.UpdatedAt,
		},
		Name:           svc.Name,
		InferServingID: svc.InferServingID,
		ScopeType:      types.OwnerType(svc.ScopeType),
		State:          svc.State,
		CreatorID:      svc.CreatorID,
	}
	switch item.ScopeType {
	case types.OwnerTypeOrganization:
		item.OrganizationID = types.MustParseUUID(svc.ScopeID)
	case types.OwnerTypeProject:
		item.ProjectID = types.MustParseUUID(svc.ScopeID)
	case types.OwnerTypeUser:
		// User类型不需要额外处理，ScopeID直接使用字符串形式
	case types.OwnerTypePlatform:
		// Platform类型不需要额外处理，ScopeID直接使用字符串形式
	}
	return item, nil
}

// ownerTypeToOwnership 将types.OwnerType转换为commonpb.Ownership
func ownerTypeToOwnership(ot types.OwnerType) commonpb.Ownership {
	switch ot {
	case types.OwnerTypeUser:
		return commonpb.Ownership_PERSONAL
	case types.OwnerTypeProject:
		return commonpb.Ownership_PROJECT
	case types.OwnerTypeOrganization:
		return commonpb.Ownership_ORGANIZATION
	case types.OwnerTypePlatform:
		return commonpb.Ownership_PLATFORM
	default:
		return commonpb.Ownership_OWNERSHIP_UNSPECIFIED
	}
}

// ToDTO convert InferService object to proto object
func (is *InferService) ToDTO() *pb.InferenceService {
	svc := &pb.InferenceService{
		Id:                 is.ID.String(),
		Name:               is.Name,
		InferenceServiceId: is.InferServingID.String(),
		State:              is.State,
		ScopeType:          ownerTypeToOwnership(is.ScopeType),
		OrganizationId:     is.OrganizationID.String(),
		OrganizationName:   is.Organization,
		ProjectId:          is.ProjectID.String(),
		ProjectName:        is.Project,
		UserId:             is.CreatorID,
		UserName:           is.Creator,
		CreatedAt:          is.CreatedAt.Format(time.RFC3339),
		UpdatedAt:          is.UpdatedAt.Format(time.RFC3339),
	}
	if is.ModelInfo != nil {
		svc.Model = is.ModelInfo.ToDTO()
	}

	return svc
}

// ToDTO convert InferServiceDetail object to proto object
func (is *InferServiceDetail) ToDTO() *pb.InferenceServiceDetail {
	svc := &pb.InferenceServiceDetail{
		Service: is.InferService.ToDTO(),
	}

	// 安全处理Description指针字段
	if is.Description != nil {
		svc.Description = *is.Description
	}

	// 处理RuntimeInfo，将map[string]any转换为protobuf的Struct
	if len(is.RuntimeInfo) > 0 {
		params, err := structpb.NewStruct(is.RuntimeInfo)
		if err != nil {
			zap.S().Errorf("error converting RuntimeInfo to structpb.Struct: %v", err)
			// 转换失败时继续执行，但不设置该字段
		} else {
			svc.RuntimeInfo = params
		}
	}

	return svc
}

// ToDTO convert ServingTaskListItem object to proto object
func (st *ServingTaskListItem) ToDTO() *pb.ServingTaskInfo {
	taskInfo := st.ServingTaskInfo.ToDTO()
	if taskInfo == nil {
		return nil
	}

	// 添加额外的显示信息
	taskInfo.OrganizationName = st.Organization
	taskInfo.ProjectName = st.Project
	taskInfo.UserName = st.Creator

	return taskInfo
}

// ToDTO convert ServingTask object to proto object
func (st *ServingTask) ToDTO() *pb.ServingTask {
	task := st.ServingTaskPO.ToDTO()
	if task == nil {
		return nil
	}

	// 添加额外的显示信息
	if task.Task != nil {
		task.Task.OrganizationName = st.Organization
		task.Task.ProjectName = st.Project
		task.Task.UserName = st.Creator
	}

	return task
}
