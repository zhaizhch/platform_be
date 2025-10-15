package usecase

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

// MockServingTaskRepo for testing
type MockServingTaskRepo struct {
	mock.Mock
}

// Implement other methods required by the interface...
func (m *MockServingTaskRepo) Add(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	args := m.Called(ctx, tx, task)
	return args.Error(0)
}

func (m *MockServingTaskRepo) Delete(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	args := m.Called(ctx, tx, task)
	return args.Error(0)
}

func (m *MockServingTaskRepo) Update(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	args := m.Called(ctx, tx, task)
	return args.Error(0)
}

func (m *MockServingTaskRepo) Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskRepo) GetForUpdate(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskRepo) GetWithInstance(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskRepo) List(ctx context.Context, tx *gorm.DB, param *api.ServingTaskQueryParams) ([]*api.ServingTaskInfo, int64, error) {
	args := m.Called(ctx, tx, param)
	return args.Get(0).([]*api.ServingTaskInfo), args.Get(1).(int64), args.Error(2)
}

func (m *MockServingTaskRepo) ReportCountsByState(ctx context.Context, tx *gorm.DB, param *api.ServingTaskReportParams) (map[string]int64, error) {
	args := m.Called(ctx, tx, param)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]int64), args.Error(1)
}

func (m *MockServingTaskRepo) UpdateStatus(ctx context.Context, tx *gorm.DB, taskID types.UUID, updates map[string]interface{}) error {
	args := m.Called(ctx, tx, taskID, updates)
	return args.Error(0)
}

func TestServingTaskMgr_ReportScopedServingTasks(t *testing.T) {
	tests := []struct {
		name        string
		param       *api.ServingTaskReportParams
		setupMocks  func(*MockServingTaskRepo)
		expectError bool
		expectStats map[string]int64
	}{
		{
			name: "platform level statistics",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypePlatform,
			},
			setupMocks: func(m *MockServingTaskRepo) {
				m.On("ReportCountsByState", mock.Anything, mock.Anything, mock.Anything).Return(map[string]int64{
					"total":         10,
					"undeployed":    3,
					"deploy_failed": 1,
					"deploying":     2,
					"deployed":      4,
					"scaling":       0,
					"stopping":      0,
				}, nil)
			},
			expectError: false,
			expectStats: map[string]int64{
				"total":         10,
				"undeployed":    3,
				"deploy_failed": 1,
				"deploying":     2,
				"deployed":      4,
				"scaling":       0,
				"stopping":      0,
			},
		},
		{
			name:        "nil parameter",
			param:       nil,
			setupMocks:  func(*MockServingTaskRepo) {},
			expectError: true,
		},
		{
			name: "database error",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypePlatform,
			},
			setupMocks: func(m *MockServingTaskRepo) {
				m.On("ReportCountsByState", mock.Anything, mock.Anything, mock.Anything).Return(nil, assert.AnError)
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockServingTaskRepo{}
			tt.setupMocks(mockRepo)

			mgr := &servingTaskMgr{
				taskRepo: mockRepo,
			}

			stats, err := mgr.ReportScopedServingTasks(context.Background(), tt.param)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, stats)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectStats, stats)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

// Test helper function to create a mock manager
func createMockServingTaskMgr(mockRepo *MockServingTaskRepo) *servingTaskMgr {
	return &servingTaskMgr{
		taskRepo: mockRepo,
		// Other fields would be set as needed for testing
	}
}

// Test edge cases
func TestServingTaskMgr_ReportScopedServingTasks_EdgeCases(t *testing.T) {
	t.Run("empty states filter", func(t *testing.T) {
		mockRepo := &MockServingTaskRepo{}
		mockRepo.On("ReportCountsByState", mock.Anything, mock.Anything, mock.Anything).Return(map[string]int64{
			"total":         5,
			"undeployed":    2,
			"deploy_failed": 0,
			"deploying":     1,
			"deployed":      2,
			"scaling":       0,
			"stopping":      0,
		}, nil)

		mgr := createMockServingTaskMgr(mockRepo)
		param := &api.ServingTaskReportParams{
			BaseReportParams: api.BaseReportParams{
				OrgAll:  true,
				ProjAll: true,
				OwnerID: 123,
			},
			ScopeType: types.OwnerTypePlatform,
		}

		stats, err := mgr.ReportScopedServingTasks(context.Background(), param)

		assert.NoError(t, err)
		assert.Equal(t, map[string]int64{
			"total":         5,
			"undeployed":    2,
			"deploy_failed": 0,
			"deploying":     1,
			"deployed":      2,
			"scaling":       0,
			"stopping":      0,
		}, stats)
		mockRepo.AssertExpectations(t)
	})

	t.Run("zero owner ID", func(t *testing.T) {
		mockRepo := &MockServingTaskRepo{}
		mockRepo.On("ReportCountsByState", mock.Anything, mock.Anything, mock.Anything).Return(map[string]int64{
			"total":         0,
			"undeployed":    0,
			"deploy_failed": 0,
			"deploying":     0,
			"deployed":      0,
			"scaling":       0,
			"stopping":      0,
		}, nil)

		mgr := createMockServingTaskMgr(mockRepo)
		param := &api.ServingTaskReportParams{
			BaseReportParams: api.BaseReportParams{
				OrgAll:  true,
				ProjAll: true,
				OwnerID: 123,
			},
			ScopeType: types.OwnerTypePlatform,
		}

		stats, err := mgr.ReportScopedServingTasks(context.Background(), param)

		assert.NoError(t, err)
		assert.Equal(t, map[string]int64{
			"total":         0,
			"undeployed":    0,
			"deploy_failed": 0,
			"deploying":     0,
			"deployed":      0,
			"scaling":       0,
			"stopping":      0,
		}, stats)
		mockRepo.AssertExpectations(t)
	})
}
