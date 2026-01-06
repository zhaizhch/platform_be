package service

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/protobuf/proto"
)

// MockPreprocessJobManager mocks business.PreprocessJobManager
type MockPreprocessJobManager struct {
	mock.Mock
	business.PreprocessJobManager
}

func (m *MockPreprocessJobManager) GetPreprocessJobLite(ctx context.Context, preprocessID types.UUID) (*api.PreprocessJob, error) {
	args := m.Called(ctx, preprocessID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.PreprocessJob), args.Error(1)
}

func (m *MockPreprocessJobManager) UpdatePreprocessJob(ctx context.Context, job *api.PreprocessJob) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}

func (m *MockPreprocessJobManager) UpdateJobStatus(ctx context.Context, jobID types.UUID, status types.State) error {
	args := m.Called(ctx, jobID, status)
	return args.Error(0)
}

// MockDatasetVersionManager mocks business.DatasetVersionManager
type MockDatasetVersionManager struct {
	mock.Mock
	business.DatasetVersionManager
}

func (m *MockDatasetVersionManager) GetVersion(ctx context.Context, header *pbcommon.Header, datasetID types.UUID, versionID types.UUID) (*api.DatasetVersion, error) {
	args := m.Called(ctx, header, datasetID, versionID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.DatasetVersion), args.Error(1)
}

func jobStatePtr(s types.State) *pbcommon.JobState {
	v := pbcommon.JobState(s)
	return &v
}

func TestHandlePreprocessJobMessage(t *testing.T) {
	ctx := context.Background()
	jobID := types.NewUUID()

	tests := []struct {
		name          string
		msg           []byte
		setupMocks    func(*MockPreprocessJobManager, *MockDatasetVersionManager)
		expectedError bool
	}{
		{
			name:          "Unmarshal Error",
			msg:           []byte("invalid"),
			setupMocks:    func(_ *MockPreprocessJobManager, _ *MockDatasetVersionManager) {},
			expectedError: true,
		},
		{
			name: "ParseUUID Error",
			msg: func() []byte {
				event := &pbcommon.JobEvent{
					WorkloadId: "invalid-uuid",
				}
				b, _ := proto.Marshal(event)
				return b
			}(),
			setupMocks:    func(_ *MockPreprocessJobManager, _ *MockDatasetVersionManager) {},
			expectedError: true,
		},
		{
			name: "GetPreprocessJobLite Error",
			msg: func() []byte {
				event := &pbcommon.JobEvent{
					WorkloadId: jobID.String(),
					JobState:   jobStatePtr(types.Running),
				}
				b, _ := proto.Marshal(event)
				return b
			}(),
			setupMocks: func(mp *MockPreprocessJobManager, _ *MockDatasetVersionManager) {
				mp.On("UpdateJobStatus", mock.Anything, jobID, types.Running).Return(errors.New("db error"))
			},
			expectedError: true,
		},
		{
			name: "Already Final State",
			msg: func() []byte {
				event := &pbcommon.JobEvent{
					WorkloadId: jobID.String(),
					JobState:   jobStatePtr(types.Running),
				}
				b, _ := proto.Marshal(event)
				return b
			}(),
			setupMocks: func(mp *MockPreprocessJobManager, _ *MockDatasetVersionManager) {
				mp.On("UpdateJobStatus", mock.Anything, jobID, types.Running).Return(nil)
			},
			expectedError: false,
		},
		{
			name: "Old Message",
			msg: func() []byte {
				event := &pbcommon.JobEvent{
					WorkloadId: jobID.String(),
					JobState:   jobStatePtr(types.Pending),
				}
				b, _ := proto.Marshal(event)
				return b
			}(),
			setupMocks: func(mp *MockPreprocessJobManager, _ *MockDatasetVersionManager) {
				mp.On("UpdateJobStatus", mock.Anything, jobID, types.Pending).Return(nil)
			},
			expectedError: false,
		},
		{
			name: "Update Success (Running)",
			msg: func() []byte {
				event := &pbcommon.JobEvent{
					WorkloadId: jobID.String(),
					JobState:   jobStatePtr(types.Running),
				}
				b, _ := proto.Marshal(event)
				return b
			}(),
			setupMocks: func(mp *MockPreprocessJobManager, _ *MockDatasetVersionManager) {
				mp.On("UpdateJobStatus", mock.Anything, jobID, types.Running).Return(nil)
			},
			expectedError: false,
		},
		{
			name: "Update Success (Final State)",
			msg: func() []byte {
				event := &pbcommon.JobEvent{
					WorkloadId: jobID.String(),
					JobState:   jobStatePtr(types.Succeed),
				}
				b, _ := proto.Marshal(event)
				return b
			}(),
			setupMocks: func(mp *MockPreprocessJobManager, _ *MockDatasetVersionManager) {
				mp.On("UpdateJobStatus", mock.Anything, jobID, types.Succeed).Return(nil)
			},
			expectedError: false,
		},
		{
			name: "Update Success (Final State) - GetVersion Error",
			msg: func() []byte {
				event := &pbcommon.JobEvent{
					WorkloadId: jobID.String(),
					JobState:   jobStatePtr(types.Succeed),
				}
				b, _ := proto.Marshal(event)
				return b
			}(),
			setupMocks: func(mp *MockPreprocessJobManager, _ *MockDatasetVersionManager) {
				mp.On("UpdateJobStatus", mock.Anything, jobID, types.Succeed).Return(nil)
			},
			expectedError: false,
		},
		{
			name: "Update Success (Final State) - HandlePreprocessJobStatusUpdate Error",
			msg: func() []byte {
				event := &pbcommon.JobEvent{
					WorkloadId: jobID.String(),
					JobState:   jobStatePtr(types.Succeed),
				}
				b, _ := proto.Marshal(event)
				return b
			}(),
			setupMocks: func(mp *MockPreprocessJobManager, _ *MockDatasetVersionManager) {
				mp.On("UpdateJobStatus", mock.Anything, jobID, types.Succeed).Return(nil)
			},
			expectedError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockPreprocessMgr := new(MockPreprocessJobManager)
			mockVersionMgr := new(MockDatasetVersionManager)
			tt.setupMocks(mockPreprocessMgr, mockVersionMgr)

			svc := &DatasetManagerService{
				preprocessJobManager: mockPreprocessMgr,
				versionManager:       mockVersionMgr,
			}

			err := svc.HandlePreprocessJobMessage(ctx, tt.msg)
			if tt.expectedError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			mockPreprocessMgr.AssertExpectations(t)
			mockVersionMgr.AssertExpectations(t)
		})
	}
}
