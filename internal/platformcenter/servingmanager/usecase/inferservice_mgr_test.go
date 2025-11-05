package usecase

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

// MockInferServiceRepo for testing
type MockInferServiceRepo struct {
	mock.Mock
}

func (m *MockInferServiceRepo) Add(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	args := m.Called(ctx, tx, service)
	return args.Error(0)
}

func (m *MockInferServiceRepo) Delete(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	args := m.Called(ctx, tx, service)
	return args.Error(0)
}

func (m *MockInferServiceRepo) DeleteByServingTask(ctx context.Context, tx *gorm.DB, servingID types.UUID) error {
	args := m.Called(ctx, tx, servingID)
	return args.Error(0)
}

func (m *MockInferServiceRepo) Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.InferServicePO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.InferServicePO), args.Error(1)
}

func (m *MockInferServiceRepo) GetWithServingTask(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.InferServicePO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.InferServicePO), args.Error(1)
}

func (m *MockInferServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	param *api.InferServiceQueryParams,
) ([]*api.InferServicePO, int64, error) {
	args := m.Called(ctx, tx, param)
	return args.Get(0).([]*api.InferServicePO), args.Get(1).(int64), args.Error(2)
}

func (m *MockInferServiceRepo) Update(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	args := m.Called(ctx, tx, service)
	return args.Error(0)
}

func (m *MockInferServiceRepo) UpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	serviceID types.UUID,
	updates map[string]interface{},
) error {
	args := m.Called(ctx, tx, serviceID, updates)
	return args.Error(0)
}
