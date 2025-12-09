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

func (m *MockDatasetVersionManager) HandlePreprocessJobStatusUpdate(ctx context.Context, header *pbcommon.Header, version *api.DatasetVersion, jobStatus types.State) error {
	args := m.Called(ctx, header, version, jobStatus)
	return args.Error(0)
}

func jobStatePtr(s types.State) *pbcommon.JobState {
	v := pbcommon.JobState(s)
	return &v
}

func TestHandlePreprocessJobMessage(t *testing.T) {
	ctx := context.Background()
	jobID := types.NewUUID()
	datasetID := types.NewUUID()
	versionID := types.NewUUID()
	projectID := types.NewUUID()
	creatorID := int64(123)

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
				mp.On("GetPreprocessJobLite", mock.Anything, jobID).Return(nil, errors.New("db error"))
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
				job := &api.PreprocessJob{
					BaseModel: types.BaseModel{ID: jobID},
					Status:    types.Succeed,
				}
				mp.On("GetPreprocessJobLite", mock.Anything, jobID).Return(job, nil)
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
				job := &api.PreprocessJob{
					BaseModel: types.BaseModel{ID: jobID},
					Status:    types.Running,
				}
				mp.On("GetPreprocessJobLite", mock.Anything, jobID).Return(job, nil)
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
				job := &api.PreprocessJob{
					BaseModel: types.BaseModel{ID: jobID},
					Status:    types.Pending,
				}
				mp.On("GetPreprocessJobLite", mock.Anything, jobID).Return(job, nil)
				mp.On("UpdatePreprocessJob", mock.Anything, mock.MatchedBy(func(j *api.PreprocessJob) bool {
					return j.Status == types.Running && j.StartedAt != nil
				})).Return(nil)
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
			setupMocks: func(mp *MockPreprocessJobManager, mv *MockDatasetVersionManager) {
				job := &api.PreprocessJob{
					BaseModel:       types.BaseModel{ID: jobID},
					Status:          types.Running,
					DatasetID:       datasetID,
					TargetVersionID: versionID,
					ProjectID:       projectID,
					CreatorID:       creatorID,
				}
				mp.On("GetPreprocessJobLite", mock.Anything, jobID).Return(job, nil)
				mp.On("UpdatePreprocessJob", mock.Anything, mock.MatchedBy(func(j *api.PreprocessJob) bool {
					return j.Status == types.Succeed && j.CompletedAt != nil
				})).Return(nil)

				version := &api.DatasetVersion{
					BaseModel: types.BaseModel{ID: versionID},
				}
				mv.On("GetVersion", mock.Anything, mock.Anything, datasetID, versionID).Return(version, nil)
				mv.On("HandlePreprocessJobStatusUpdate", mock.Anything, mock.Anything, version, types.Succeed).Return(nil)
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
			setupMocks: func(mp *MockPreprocessJobManager, mv *MockDatasetVersionManager) {
				job := &api.PreprocessJob{
					BaseModel:       types.BaseModel{ID: jobID},
					Status:          types.Running,
					DatasetID:       datasetID,
					TargetVersionID: versionID,
					ProjectID:       projectID,
					CreatorID:       creatorID,
				}
				mp.On("GetPreprocessJobLite", mock.Anything, jobID).Return(job, nil)
				mp.On("UpdatePreprocessJob", mock.Anything, mock.MatchedBy(func(j *api.PreprocessJob) bool {
					return j.Status == types.Succeed
				})).Return(nil)

				mv.On("GetVersion", mock.Anything, mock.Anything, datasetID, versionID).Return(nil, errors.New("not found"))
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
			setupMocks: func(mp *MockPreprocessJobManager, mv *MockDatasetVersionManager) {
				job := &api.PreprocessJob{
					BaseModel:       types.BaseModel{ID: jobID},
					Status:          types.Running,
					DatasetID:       datasetID,
					TargetVersionID: versionID,
					ProjectID:       projectID,
					CreatorID:       creatorID,
				}
				mp.On("GetPreprocessJobLite", mock.Anything, jobID).Return(job, nil)
				mp.On("UpdatePreprocessJob", mock.Anything, mock.MatchedBy(func(j *api.PreprocessJob) bool {
					return j.Status == types.Succeed
				})).Return(nil)

				version := &api.DatasetVersion{
					BaseModel: types.BaseModel{ID: versionID},
				}
				mv.On("GetVersion", mock.Anything, mock.Anything, datasetID, versionID).Return(version, nil)
				mv.On("HandlePreprocessJobStatusUpdate", mock.Anything, mock.Anything, version, types.Succeed).Return(errors.New("update failed"))
			},
			expectedError: true,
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
