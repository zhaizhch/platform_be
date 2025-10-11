// Package manager 负责处理训练任务的业务逻辑
package manager

import (
	"context"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/infra/external"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"google.golang.org/protobuf/encoding/protojson"
)

// BuildListTasksParams 构建任务列表查询参数
func BuildListTasksParams(
	req *pb.ListTasksRequest,
	userID int64,
	jobType common.JobType,
	projectList []types.UUID,
) common.TrainServiceQueryParams {
	params := common.TrainServiceQueryParams{
		BaseQueryParams: common.BaseQueryParams{
			Paging: types.Paging{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
				Sort:     req.Paging.GetSort(),
				Order:    req.Paging.GetOrder(),
			},
			Name:   req.GetName(),
			UserID: userID,
		},
		FineTuneType:              req.GetFineTuneType(),
		FineTuneParameterStrategy: req.GetFineTuneParameterStrategy(),
		TrainFramework:            req.GetTrainFramework(),
		Priority:                  req.GetPriority(),
		JobType:                   jobType,
	}

	// 处理项目ID
	if req.Header.Context.ProjectId != "" {
		params.BaseQueryParams.ProjectID = types.MustParseUUID(req.Header.Context.ProjectId)
	}

	// 处理组织ID
	if req.Header.Context.OrganizationId != "" {
		params.BaseQueryParams.OrganizationID = types.MustParseUUID(req.Header.Context.OrganizationId)
	}

	// 处理队列ID
	if req.GetQueueId() != "" {
		params.QueueID = types.MustParseUUID(req.GetQueueId())
	}

	// 处理状态列表
	if len(req.JobStatus) > 0 {
		states := make([]int, 0, len(req.JobStatus))
		for _, status := range req.JobStatus {
			if state, err := strconv.Atoi(status); err == nil {
				states = append(states, state)
			}
		}
		params.BaseQueryParams.States = states
	}

	// 处理项目列表 如果项目列表不为空，则只返回指定项目的任务 如果为空 则使用BaseQueryParams中的ProjectID（如果有）
	if len(projectList) > 0 {
		params.ProjectList = projectList
	} else {
		params.ProjectList = []types.UUID{params.BaseQueryParams.ProjectID}
	}

	return params
}

// FilterTasksForDelete 筛选可删除的任务
func (m *TrainTaskManager) FilterTasksForDelete(
	ctx context.Context,
	trainIDs []types.UUID,
	userID int64,
	permissions []string,
	inManagementMode bool,
) (allowedJobIDs []types.UUID, failedJobIDs []string, failedReasons []string, err error) {
	// 获取指定对象，并检查主属性
	allowJobIDs := make([]types.UUID, 0, len(trainIDs))

	failedJobIDs = make([]string, 0)
	failedReasons = make([]string, 0)

	for _, trainID := range trainIDs {
		task, err := m.GetTrainDetailLite(ctx, trainID)
		if err != nil {
			zap.S().Errorf("get train detail failed: %v", err)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "job not found")
			continue
		}

		// 检查是否为管理员模式
		if !inManagementMode {
			if userID != task.UserID {
				zap.S().Warnf("user does not have permission to get train task: %v", trainID)
				failedJobIDs = append(failedJobIDs, trainID.String())
				failedReasons = append(failedReasons, "permission denied")
				continue
			}
		}

		// 在管理员模式下，不需要检查用户权限；在普通模式下需要检查用户权限
		if !inManagementMode && task.UserID != userID {
			// 用户ID不匹配，检查权限数组
			hasDeletePermission := CheckCancelPermission(permissions)
			if !hasDeletePermission {
				zap.S().
					Warnf("user does not have permission to delete this task. user ID: %v, task owner ID: %v", userID, task.UserID)
				failedJobIDs = append(failedJobIDs, trainID.String())
				failedReasons = append(failedReasons, "permission denied")
				continue
			}
			// 如果具有删除权限，则允许继续执行
			zap.S().
				Debugf("user has permission to delete task. user ID: %v, task owner ID: %v", userID, task.UserID)
		}

		// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
		if !IsTaskInFinalState(task.TrainStatus) {
			zap.S().Errorf("task is not in final state, cannot delete. current status: %v", task.TrainStatus)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "task is not in final state")
			continue
		}

		// 添加到待处理任务列表
		allowJobIDs = append(allowJobIDs, task.TrainID)
	}

	return allowJobIDs, failedJobIDs, failedReasons, nil
}

// FilterTasksForCancel 筛选可取消的任务
func (m *TrainTaskManager) FilterTasksForCancel(
	ctx context.Context,
	trainIDs []types.UUID,
	userID int64,
	permissions []string,
	inManagementMode bool,
) (allowedTasks []*entity.TrainDetailEntity, failedJobIDs []string, failedReasons []string, err error) {
	// 获取指定对象，并检查
	tasks := make([]*entity.TrainDetailEntity, 0, len(trainIDs))
	failedJobIDs = make([]string, 0)
	failedReasons = make([]string, 0)

	for _, trainID := range trainIDs {
		task, err := m.GetTrainDetailLite(ctx, trainID)
		if err != nil {
			zap.S().Errorf("get train detail failed: %v", err)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "job not found")
			continue
		}

		// 检查任务状态及权限，仅允许取消处于非终态的任务
		// 检查用户ID是否匹配以及权限 如果用户ID匹配，则一定有权限修改 如果用户ID不匹配，需要检查是否具有特殊权限
		if !inManagementMode {
			if userID != task.UserID {
				zap.S().Warnf("user does not have permission to get train task: %v", trainID)
				failedJobIDs = append(failedJobIDs, trainID.String())
				failedReasons = append(failedReasons, "permission denied")
				continue
			}
		}

		// 在管理员模式下，不需要检查用户权限；在普通模式下需要检查用户权限
		if task.UserID != userID {
			hasCancelPermission := CheckCancelPermission(permissions)
			if !hasCancelPermission {
				zap.S().
					Warnf("user does not have permission to cancel this task. user ID: %v, task owner ID: %v", userID, task.UserID)
				failedJobIDs = append(failedJobIDs, trainID.String())
				failedReasons = append(failedReasons, "permission denied")
				continue
			}

			// 如果permissions为空或者具有取消权限，则允许继续
			zap.S().Debugf("user has permission to cancel task. user ID: %v, task owner ID: %v", userID, task.UserID)
		}

		// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
		if IsTaskInFinalState(task.TrainStatus) || task.TrainStatus == int32(types.Canceling) {
			zap.S().Warnf("task is in final state, cannot cancel. current status: %v", task.TrainStatus)
			failedJobIDs = append(failedJobIDs, trainID.String())
			failedReasons = append(failedReasons, "task is in final state or cancelling")
			continue
		}

		// 添加到待处理任务列表
		tasks = append(tasks, task)
	}

	return tasks, failedJobIDs, failedReasons, nil
}

// CheckCancelPermission 检查用户是否具有取消任务的权限
func CheckCancelPermission(permissions []string) bool {
	for _, perm := range permissions {
		if perm == "cancel_task" || perm == "admin" {
			return true
		}
	}
	return false
}

// IsTaskInFinalState 检查任务是否处于终态
func IsTaskInFinalState(status int32) bool {
	return status == int32(types.Succeed) ||
		status == int32(types.Failed) ||
		status == int32(types.Cancelled)
}

// PrepareTasksForCancel 准备要取消的任务实体
func PrepareTasksForCancel(tasks []*entity.TrainDetailEntity) []*entity.TrainDetailEntity {
	taskEntities := make([]*entity.TrainDetailEntity, 0, len(tasks))
	for _, task := range tasks {
		task.TrainStatus = int32(types.Canceling)
		taskEntities = append(taskEntities, task)
	}
	return taskEntities
}

// CheckTrainResource 检查训练涉及资源是否可用
func CheckTrainResource(ctx context.Context) error {
	if err := external.GetModelStatus(ctx); err != nil {
		return err
	}
	if err := external.GetDatasetStatus(ctx); err != nil {
		return err
	}
	if err := external.PreCheckQuota(ctx); err != nil {
		return err
	}
	if err := external.CheckProjectStatus(ctx); err != nil {
		return err
	}

	return nil
}

// BuildEntityFromFineTuneRequest 从CreateFinetunesTaskRequest构建TrainDetailEntity
func BuildEntityFromFineTuneRequest(
	req *pb.CreateFinetunesTaskRequest,
) *entity.TrainDetailEntity {
	result := entity.TrainDetailEntity{
		Name:                      req.GetName(),
		Description:               req.GetDescription(),
		UserID:                    req.GetHeader().GetUser().GetId(),
		ProjectID:                 types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetProjectId()),
		OrganizationID:            types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetOrganizationId()),
		JobType:                   string(common.JobTypeFinetunes),
		TrainFramework:            v1.PyTorchJobKind, // 需要从req中获取训练框架
		FineTuneType:              req.FineTuneType,
		FineTuneParameterStrategy: req.FineTuneParameterStrategy,
		TrainStatus:               int32(types.Init),
		Version:                   1,
		RetryCount:                0,
	}

	// 将ResourceIdentifier转换为JSON格式存储
	if model, err := trainutils.ConvertToJSON(req.GetModel()); err == nil {
		result.Model = model
	}
	if trainDatasets, err := trainutils.ConvertToJSON(req.GetTrainDatasets()); err == nil {
		result.TrainDatasets = trainDatasets
	}
	if hyperParameters, err := trainutils.ConvertToJSON(req.GetHyperParameters()); err == nil {
		result.HyperParameters = hyperParameters
	}
	if runtimeConfig, err := trainutils.ConvertToJSON(req.GetRuntimeConfig()); err == nil {
		result.RuntimeConfig = runtimeConfig
	}

	return &result
}

// BuildEntityFromTrainRequest 从CreateTrainingsTaskRequest构建TrainDetailEntity
func BuildEntityFromTrainRequest(req *pb.CreateTrainingsTaskRequest) *entity.TrainDetailEntity {
	result := entity.TrainDetailEntity{
		Name:           req.GetName(),
		Description:    req.GetDescription(),
		UserID:         req.GetHeader().GetUser().GetId(),
		ProjectID:      types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetProjectId()),
		OrganizationID: types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetOrganizationId()),
		JobType:        string(common.JobTypeTrainings),
		TrainFramework: req.GetTrainFramework(),
		TrainStatus:    int32(types.Init),
		Version:        1,
		RetryCount:     0,
	}

	// 将ResourceIdentifier转换为JSON格式存储
	if model, err := trainutils.ConvertToJSON(req.GetModel()); err == nil {
		result.Model = model
	}
	if trainDatasets, err := trainutils.ConvertToJSON(req.GetTrainDatasets()); err == nil {
		result.TrainDatasets = trainDatasets
	}
	if runtimeConfig, err := trainutils.ConvertToJSON(req.GetRuntimeConfig()); err == nil {
		result.RuntimeConfig = runtimeConfig
	}

	return &result
}

// ConvertToPBTrainDetail 将TrainDetailEntity转换为PB格式的TrainDetailResponse
func ConvertToPBTrainDetail(entity *entity.TrainDetailEntity) *pb.TrainDetailResponse {
	if entity == nil {
		return nil
	}

	// 简单字段映射
	detail := &pb.TrainDetailResponse{
		Id:                entity.ID,
		CreatedAt:         entity.CreatedAt.String(),
		UpdatedAt:         entity.UpdatedAt.String(),
		UserId:            entity.UserID,
		ProjectId:         entity.ProjectID.String(),
		JobType:           entity.JobType,
		TrainFramework:    entity.TrainFramework,
		Name:              entity.Name,
		TrainId:           entity.TrainID.String(),
		TrainType:         entity.FineTuneType,
		ParameterStrategy: entity.FineTuneParameterStrategy,
		Description:       entity.Description,
		TrainStatus:       types.StatusToString(types.State(entity.TrainStatus)),
		TrainMsg:          entity.TrainMsg,
	}

	// 处理时间字段
	handleTimeFields(entity, detail)

	// 处理复杂JSON字段
	handleJSONFields(entity, detail)

	return detail
}

// ConvertToPBTrainList 将TrainDetailEntity转换为PB格式的TrainListResponse
func ConvertToPBTrainList(entity *entity.TrainDetailEntity) *pb.TrainListResponse {
	if entity == nil {
		return nil
	}

	// 简单字段映射
	list := &pb.TrainListResponse{
		Id:                entity.ID,
		CreatedAt:         entity.CreatedAt.String(),
		UserId:            entity.UserID,
		ProjectId:         entity.ProjectID.String(),
		OrganizationId:    entity.OrganizationID.String(),
		JobType:           entity.JobType,
		Name:              entity.Name,
		TrainId:           entity.TrainID.String(),
		TrainType:         entity.FineTuneType,
		ParameterStrategy: entity.FineTuneParameterStrategy,
		TrainStatus:       types.StatusToString(types.State(entity.TrainStatus)),
	}

	// 处理时间字段
	if entity.BeginTime != nil {
		list.BeginTime = entity.BeginTime.String()
	}
	if entity.EndTime != nil {
		list.EndTime = entity.EndTime.String()
	}

	// 处理复杂字段: Model
	if len(entity.Model) > 0 {
		model := &pb.ResourceIdentifier{}
		if err := protojson.Unmarshal(entity.Model, model); err == nil {
			list.Model = model
		}
	}

	// 处理复杂字段: TrainDatasets
	if len(entity.TrainDatasets) > 0 {
		trainDataset := &pb.TrainDataset{}
		if err := protojson.Unmarshal(entity.TrainDatasets, trainDataset); err == nil {
			list.TrainDatasets = trainDataset
		}
	}

	return list
}

// handleTimeFields 处理时间字段
func handleTimeFields(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if entity.BeginTime != nil {
		detail.BeginTime = entity.BeginTime.String()
	}
	if entity.EndTime != nil {
		detail.EndTime = entity.EndTime.String()
	}
}

// handleJSONFields 处理JSON格式的复杂字段
func handleJSONFields(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	// 处理复杂字段: TrainDatasets
	if len(entity.TrainDatasets) > 0 {
		trainDataset := &pb.TrainDataset{}
		if err := protojson.Unmarshal(entity.TrainDatasets, trainDataset); err == nil {
			detail.TrainDatasets = trainDataset
		}
	}

	// 处理复杂字段: HyperParameters
	if len(entity.HyperParameters) > 0 {
		hyperParams := &pb.HyperParameters{}
		if err := protojson.Unmarshal(entity.HyperParameters, hyperParams); err == nil {
			detail.HyperParameters = hyperParams
		}
	}

	// 处理复杂字段: TrainCode
	if len(entity.TrainCode) > 0 {
		trainCode := &pb.TrainCodeConfig{}
		if err := protojson.Unmarshal(entity.TrainCode, trainCode); err == nil {
			detail.TrainCode = trainCode
		}
	}

	// 处理复杂字段: RuntimeConfig
	if len(entity.RuntimeConfig) > 0 {
		runtimeConfig := &pb.RuntimeConfig{}
		if err := protojson.Unmarshal(entity.RuntimeConfig, runtimeConfig); err == nil {
			detail.RuntimeConfig = runtimeConfig
		}
	}

	// 处理复杂字段: TrainResults
	if len(entity.TrainResults) > 0 {
		trainResults := &pb.TrainResults{}
		if err := protojson.Unmarshal(entity.TrainResults, trainResults); err == nil {
			detail.TrainResults = trainResults
		}
	}
}
