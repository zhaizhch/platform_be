package usecase

import (
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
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
		InferServicePO: *svc, // 直接浅拷贝内嵌部分
	}

	return item, nil
}

// ToDTO convert InferService object to proto object
func (is *InferService) ToDTO() *pb.InferenceService {
	svc := &pb.InferenceService{
		Id:                 is.ID.String(),
		Name:               is.Name,
		InferenceServiceId: is.InferServingID.String(),
		State:              is.State,
		OwnerType:          types.OwnerType(is.ScopeType).String(),
		OrganizationId:     is.OrganizationID.String(),
		OrganizationName:   is.Organization,
		ProjectId:          is.ProjectID.String(),
		ProjectName:        is.Project,
		OwnerId:            is.OwnerID,
		OwnerName:          is.Owner,
		CreatedAt:          is.CreatedAt.Format(time.RFC3339),
		UpdatedAt:          is.UpdatedAt.Format(time.RFC3339),
		CreatorId:          is.CreatorID,
		CreatorName:        is.Creator,
		HealthStatus:       is.HealthStatus, // 添加健康状态转换
		EndpointUrl:        is.EndpointURL,  // 添加端点URL转换
		Protocol:           is.Protocol,     // 添加协议类型
	}
	if is.ModelInfo != nil {
		svc.Model = is.ModelInfo.ToDTO()
	}
	if is.Description != nil {
		svc.Description = *is.Description
	}

	return svc
}

// ToDTOOInUseModel convert InferService object to OpenAI model proto object
func (is *InferService) ToDTOOInUseModel(detailsMode bool) *pb.InUseModel {
	svc := &pb.InUseModel{
		Object:       "model",
		Created:      is.CreatedAt.Unix(),
		HealthStatus: is.HealthStatus,
	}
	if is.ModelInfo != nil {
		svc.Id = is.ModelInfo.ServedName
	}

	var buf strings.Builder
	if !is.OrganizationID.IsEmpty() {
		buf.WriteString(is.OrganizationID.String())
		buf.WriteByte('/')
	}
	if !is.ProjectID.IsEmpty() {
		buf.WriteString(is.ProjectID.String())
		buf.WriteByte('/')
	}
	if is.OwnerID != 0 {
		buf.WriteString(strconv.Itoa(int(is.OwnerID)))
	}

	if buf.Cap() > 0 {
		svc.OwnedBy = strings.TrimSuffix(buf.String(), "/")
	}

	// 详情模式，补充额外数据
	if detailsMode {
		if is.ModelInfo != nil {
			svc.Model = is.ModelInfo.ToDTO()
		}
		if is.Description != nil {
			svc.Description = *is.Description
		}

		svc.Name = is.Name
		svc.OwnerId = is.OwnerID
		svc.CreatorId = is.CreatorID
		svc.ProjectId = is.ProjectID.String()
		svc.OrganizationId = is.OrganizationID.String()
		svc.CreatedAt = is.CreatedAt.Format(time.RFC3339)
		svc.UpdatedAt = is.UpdatedAt.Format(time.RFC3339)
		svc.InferenceServiceId = is.InferServingID.String()
		svc.OwnerType = types.OwnerType(is.ScopeType).String()
		svc.EndpointUrl = is.EndpointURL
		svc.Protocol = is.Protocol
	}

	return svc
}

// ToDTO convert InferServiceDetail object to proto object
func (is *InferServiceDetail) ToDTO() *pb.InferenceServiceDetail {
	svc := &pb.InferenceServiceDetail{
		Service: is.InferService.ToDTO(),
	}

	// 处理RuntimeInfo，将map[string]any转换为protobuf的Struct
	if len(is.RuntimeInfo) > 0 {
		params, err := structpb.NewStruct(is.RuntimeInfo)
		if err != nil {
			// 转换失败时继续执行，但不设置该字段
			zap.S().Errorf("error converting RuntimeInfo to structpb.Struct: %v", err)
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
