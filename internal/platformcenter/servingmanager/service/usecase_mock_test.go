package service

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/stretchr/testify/mock"
)

// MockServingTaskUsecase 模拟ServingTaskUsecase接口
type MockServingTaskUsecase struct {
	mock.Mock
}

func (m *MockServingTaskUsecase) InitResourceMap(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) CreateServingTask(ctx context.Context, task *api.ServingTaskPO) (*types.UUID, error) {
	args := m.Called(ctx, task)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	id := args.Get(0).(*types.UUID)
	return id, args.Error(1)
}

func (m *MockServingTaskUsecase) ListServingTask(
	ctx context.Context,
	params *api.ServingTaskQueryParams,
) ([]*usecase.ServingTaskListItem, int64, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*usecase.ServingTaskListItem), args.Get(1).(int64), args.Error(2)
}

func (m *MockServingTaskUsecase) GetTasksForRecover(ctx context.Context, arg *api.ServingTaskRecoverQuery) ([]*api.ServingTaskPO, error) {
	args := m.Called(ctx, arg)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskUsecase) FindTasksStuckInSending(
	ctx context.Context,
	minAge time.Duration,
	limit int,
) ([]*api.ServingTaskPO, error) {
	args := m.Called(ctx, minAge, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskUsecase) RetryDeploySubmitForStuckSending(ctx context.Context, task *api.ServingTaskPO) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) GetServingTaskPO(
	ctx context.Context,
	id types.UUID,
) (*api.ServingTaskPO, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskUsecase) GetBatchServingTaskPO(
	ctx context.Context,
	ids []types.UUID,
) ([]*api.ServingTaskPO, error) {
	args := m.Called(ctx, ids)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskUsecase) GetServingTask(
	ctx context.Context,
	id types.UUID,
) (*usecase.ServingTask, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*usecase.ServingTask), args.Error(1)
}

func (m *MockServingTaskUsecase) DeleteServingTask(ctx context.Context, id types.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) DeleteScopedServingTask(ctx context.Context, scopeType int32, scopeID string) error {
	args := m.Called(ctx, scopeType, scopeID)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) UpdateServingTask(ctx context.Context, id types.UUID, task *api.ServingTaskPO) error {
	args := m.Called(ctx, id, task)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) UpdateTaskStateToScaling(
	ctx context.Context,
	task *api.ServingTaskPO,
	cancel bool,
) error {
	args := m.Called(ctx, task, cancel)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) ScaleServingTask(
	ctx context.Context,
	task *api.ServingTaskPO,
) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) CancelScaleServingTask(
	ctx context.Context,
	task *api.ServingTaskPO,
) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) StartServingTask(
	ctx context.Context,
	task *api.ServingTaskPO,
) (types.UUID, error) {
	args := m.Called(ctx, task)
	return args.Get(0).(types.UUID), args.Error(1)
}

func (m *MockServingTaskUsecase) StopServingTask(
	ctx context.Context,
	task *api.ServingTaskPO,
) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) ReportScopedServingTasks(
	ctx context.Context,
	param *api.ServingTaskReportParams,
) (map[string]int64, error) {
	args := m.Called(ctx, param)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]int64), args.Error(1)
}

func (m *MockServingTaskUsecase) PublishServingTask(
	ctx context.Context,
	id types.UUID,
	publishParam *api.ServingTaskPublishParams,
) (*types.UUID, error) {
	args := m.Called(ctx, id, publishParam)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.UUID), args.Error(1)
}

func (m *MockServingTaskUsecase) ExecuteTaskStateChange(ctx context.Context, event *commonpb.JobEvent, currentState string) (string, *pbjm.JobStatus, error) {
	args := m.Called(ctx, event, currentState)
	return args.Get(0).(string), args.Get(1).(*pbjm.JobStatus), args.Error(2)
}

func (m *MockServingTaskUsecase) PostProcessTaskStateChange(ctx context.Context, params *api.PostProcessTaskStateChangeParams) error {
	args := m.Called(ctx, params)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) HandleJobReplicasChanged(ctx context.Context, event *commonpb.JobEvent) error {
	args := m.Called(ctx, event)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) ClearJobForTasks(ctx context.Context, tasks map[string]*api.ServingTaskPO) error {
	args := m.Called(ctx, tasks)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) UpdateInstanceHealthStatus(
	ctx context.Context,
	servingID types.UUID,
	healthInfo *api.WorkloadHealthInfo,
) error {
	args := m.Called(ctx, servingID, healthInfo)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) UpdateHealthByK8sReadiness(ctx context.Context, jobID string, readyReplicas int32, desiredReplicas int32) error {
	args := m.Called(ctx, jobID, readyReplicas, desiredReplicas)
	return args.Error(0)
}

// MockInferServiceUsecase 模拟InferServiceUsecase接口
type MockInferServiceUsecase struct {
	mock.Mock
}

func (m *MockInferServiceUsecase) ListInferService(
	ctx context.Context,
	params *api.InferServiceQueryParams,
) ([]*usecase.InferService, int64, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*usecase.InferService), args.Get(1).(int64), args.Error(2)
}

func (m *MockInferServiceUsecase) ListInferService2(
	ctx context.Context,
	header *commonpb.Header,
	params *api.InferServiceQueryParams,
) ([]*usecase.InferService, error) {
	_ = header // satisfy linter, reserved for future use
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*usecase.InferService), args.Error(1)
}

func (m *MockInferServiceUsecase) AuthorizeInferenceService(
	ctx context.Context,
	header *commonpb.Header,
	params *api.InferServiceQueryParams,
) (bool, int32, error) {
	_ = header // satisfy linter, reserved for future use
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return false, 0, args.Error(2)
	}
	return args.Get(0).(bool), args.Get(1).(int32), args.Error(2)
}

func (m *MockInferServiceUsecase) GetInferService(
	ctx context.Context,
	id types.UUID,
) (*usecase.InferServiceDetail, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*usecase.InferServiceDetail), args.Error(1)
}

func (m *MockInferServiceUsecase) DeleteInferService(ctx context.Context, id types.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockInferServiceUsecase) BatchDeleteInferService(
	ctx context.Context,
	ids []types.UUID,
) (*commonpb.BatchResponse, error) {
	args := m.Called(ctx, ids)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*commonpb.BatchResponse), args.Error(1)
}

func (m *MockInferServiceUsecase) UpdateInferService(
	ctx context.Context,
	id types.UUID,
	update *api.InferServiceUpdateParams,
) error {
	args := m.Called(ctx, id, update)
	return args.Error(0)
}

func (m *MockInferServiceUsecase) DeleteScopedInferService(
	ctx context.Context,
	scopeType types.OwnerType,
	scopeID types.UUID,
	isRemoveMember bool,
	userID int64,
) error {
	args := m.Called(ctx, scopeType, scopeID, isRemoveMember, userID)
	return args.Error(0)
}

func (m *MockInferServiceUsecase) ReportScopedInferServices(
	ctx context.Context,
	param *api.InferServiceReportParams,
) (map[string]int64, error) {
	args := m.Called(ctx, param)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]int64), args.Error(1)
}
