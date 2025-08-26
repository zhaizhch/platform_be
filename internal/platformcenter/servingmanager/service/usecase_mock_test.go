package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/mock"
)

// MockServingTaskUsecase 模拟ServingTaskUsecase接口
type MockServingTaskUsecase struct {
	mock.Mock
}

func (m *MockServingTaskUsecase) CreateServingTask(ctx context.Context, task *api.ServingTaskPO) (*types.UUID, error) {
	args := m.Called(ctx, task)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	id := args.Get(0).(*types.UUID)
	return id, args.Error(1)
}

func (m *MockServingTaskUsecase) ListServingTask(ctx context.Context, header *commonpb.Header, params *api.ServingTaskQueryParams) ([]*usecase.ServingTaskListItem, int32, error) {
	args := m.Called(ctx, header, params)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int32), args.Error(2)
	}
	return args.Get(0).([]*usecase.ServingTaskListItem), args.Get(1).(int32), args.Error(2)
}

func (m *MockServingTaskUsecase) GetServingTask(ctx context.Context, header *commonpb.Header, id types.UUID) (*usecase.ServingTask, error) {
	args := m.Called(ctx, header, id)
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

func (m *MockServingTaskUsecase) ScaleServingTask(ctx context.Context, id types.UUID, scaleInfo *api.ServingScaleInfo) error {
	args := m.Called(ctx, id, scaleInfo)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) CancelScaleServingTask(ctx context.Context, id types.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) StartServingTask(ctx context.Context, id types.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) StopServingTask(ctx context.Context, id types.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockServingTaskUsecase) ReportScopedServingTaskByState(ctx context.Context, scopeType int32, scopeID string) (map[string]int32, error) {
	args := m.Called(ctx, scopeType, scopeID)
	return args.Get(0).(map[string]int32), args.Error(1)
}

func (m *MockServingTaskUsecase) PublishServingTask(ctx context.Context, id types.UUID, publishParams map[string]interface{}) error {
	args := m.Called(ctx, id, publishParams)
	return args.Error(0)
}

// MockInferServiceUsecase 模拟InferServiceUsecase接口
type MockInferServiceUsecase struct {
	mock.Mock
}

func (m *MockInferServiceUsecase) ListInferService(ctx context.Context, params *api.InferServiceQueryParams) ([]*api.InferService, int32, error) {
	args := m.Called(ctx, params)
	return args.Get(0).([]*api.InferService), args.Get(1).(int32), args.Error(2)
}

func (m *MockInferServiceUsecase) GetInferService(ctx context.Context, id types.UUID) (*api.InferService, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.InferService), args.Error(1)
}

func (m *MockInferServiceUsecase) UpdateInferService(ctx context.Context, id types.UUID, update *api.InferService) error {
	args := m.Called(ctx, id, update)
	return args.Error(0)
}

func (m *MockInferServiceUsecase) DeleteInferService(ctx context.Context, id types.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockInferServiceUsecase) DeleteScopedInferService(ctx context.Context, scopeType int32, scopeID string) error {
	args := m.Called(ctx, scopeType, scopeID)
	return args.Error(0)
}

func (m *MockInferServiceUsecase) ReportScopedInferServices(ctx context.Context, scopeType int32, scopeID string) (map[string]int32, error) {
	args := m.Called(ctx, scopeType, scopeID)
	return args.Get(0).(map[string]int32), args.Error(1)
}
