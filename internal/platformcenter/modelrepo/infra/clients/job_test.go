//go:build test

package clients

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

// mockJobManagerServiceClient 是 JobManagerServiceClient 的 mock 实现
type mockJobManagerServiceClient struct {
	mock.Mock
}

// GetPodEvents implements [jobmanager.JobManagerServiceClient].
func (m *mockJobManagerServiceClient) GetPodEvents(_ context.Context, _ *pbjob.GetPodEventsRequest, _ ...grpc.CallOption) (*pbjob.GetPodEventsResponse, error) {
	panic("unimplemented")
}

// 确保 mockJobManagerServiceClient 实现了 JobManagerServiceClient 接口
var _ pbjob.JobManagerServiceClient = (*mockJobManagerServiceClient)(nil)

// ListJobs 实现 ListJobs 方法
func (m *mockJobManagerServiceClient) ListJobs(
	ctx context.Context,
	req *pbjob.ListJobsRequest,
	opts ...grpc.CallOption,
) (*pbjob.ListJobsResponse, error) {
	_ = opts
	return m.Called(ctx, req).Get(0).(*pbjob.ListJobsResponse), m.Called(ctx, req).Error(1)
}

// 其他必需的方法（为了满足接口）
func (m *mockJobManagerServiceClient) CreateJob(
	context.Context,
	*pbjob.CreateJobRequest,
	...grpc.CallOption,
) (*pbjob.CreateJobResponse, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) ScaleJob(
	context.Context,
	*pbjob.ScaleJobRequest,
	...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) StopJobs(
	context.Context,
	*pbjob.StopJobsRequest,
	...grpc.CallOption,
) (*pbcommon.BatchResponse, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) DeleteJobs(
	context.Context,
	*pbjob.DeleteJobsRequest,
	...grpc.CallOption,
) (*pbcommon.BatchResponse, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) GetJob(
	context.Context,
	*pbjob.GetJobRequest,
	...grpc.CallOption,
) (*pbjob.GetJobResponse, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) ListPods(
	context.Context,
	*pbjob.ListPodsRequest,
	...grpc.CallOption,
) (*pbjob.ListPodsResponse, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) GetPodLog(
	context.Context,
	*pbjob.GetPodLogRequest,
	...grpc.CallOption,
) (*pbjob.GetPodLogResponse, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) ListJobsWithAuth(
	context.Context,
	*pbjob.ListJobsWithAuthRequest,
	...grpc.CallOption,
) (*pbjob.ListJobsWithAuthResponse, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) UpdateJobForTest(
	context.Context,
	*pbjob.UpdateJobForTestRequest,
	...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) DeleteWithScope(
	context.Context,
	*pbcommon.DeleteWithScopeRequest,
	...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) ListHotModels(
	context.Context,
	*pbjob.ListHotModelsRequest,
	...grpc.CallOption,
) (*pbjob.ListHotModelsResponse, error) {
	return nil, nil
}

func (m *mockJobManagerServiceClient) CountActiveJobs(
	context.Context,
	*pbjob.CountActiveJobsRequest,
	...grpc.CallOption,
) (*pbjob.CountActiveJobsResponse, error) {
	return nil, nil
}

// TestCheckModelInUse_FiltersTerminalStates 测试 CheckModelInUse 是否正确过滤掉完成态的作业
func TestCheckModelInUse_FiltersTerminalStates(t *testing.T) {
	ctx := context.Background()
	trace.GetLogger(ctx) // 初始化 logger

	testCases := []struct {
		name          string
		jobStates     []pbcommon.JobState
		expectedInUse bool
		description   string
	}{
		{
			name: "只有完成态的作业应该返回false",
			jobStates: []pbcommon.JobState{
				pbcommon.JobState_STOPPED,
				pbcommon.JobState_SUCCEEDED,
				pbcommon.JobState_FAILED,
			},
			expectedInUse: false,
			description:   "完成态的作业（STOPPED、SUCCEEDED、FAILED）应该被过滤掉",
		},
		{
			name: "有非完成态的作业应该返回true",
			jobStates: []pbcommon.JobState{
				pbcommon.JobState_RUNNING,
			},
			expectedInUse: true,
			description:   "非完成态的作业（RUNNING）应该被检测到",
		},
		{
			name: "混合状态时只检测非完成态",
			jobStates: []pbcommon.JobState{
				pbcommon.JobState_RUNNING,
				pbcommon.JobState_STOPPED,
				pbcommon.JobState_SUCCEEDED,
			},
			expectedInUse: true,
			description:   "即使有完成态的作业，只要有非完成态的作业就应该返回true",
		},
		{
			name:          "没有作业应该返回false",
			jobStates:     []pbcommon.JobState{},
			expectedInUse: false,
			description:   "没有作业时应该返回false",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mockClient := new(mockJobManagerServiceClient)
			jobClient := NewJobClient(mockClient)

			modelID := "test-model-id"
			header := &pbcommon.Header{}

			// 创建包含指定状态的作业列表
			var jobs []*pbjob.Job
			for i, state := range tc.jobStates {
				jobID := "job-" + string(rune('0'+i))
				jobs = append(jobs, &pbjob.Job{
					Metadata: &pbjob.JobMeta{
						Id: jobID,
					},
					Status: &pbjob.JobStatus{
						State: state,
					},
				})
			}

			// 设置 mock 期望：验证 filters.JobStates 只包含非完成态的状态
			mockClient.On("ListJobs", mock.Anything, mock.MatchedBy(func(req *pbjob.ListJobsRequest) bool {
				// 验证 filters 不为 nil
				if req.Filters == nil {
					return false
				}

				// 验证 JobStates 只包含非完成态的状态
				expectedStates := []pbcommon.JobState{
					pbcommon.JobState_PENDING,
					pbcommon.JobState_SCHEDULED,
					pbcommon.JobState_STARTING,
					pbcommon.JobState_RUNNING,
					pbcommon.JobState_STOPPING,
				}

				// 检查 JobStates 是否包含所有期望的状态
				if len(req.Filters.JobStates) != len(expectedStates) {
					return false
				}

				stateMap := make(map[pbcommon.JobState]bool)
				for _, state := range req.Filters.JobStates {
					stateMap[state] = true
				}

				for _, expectedState := range expectedStates {
					if !stateMap[expectedState] {
						return false
					}
				}

				// 验证不包含完成态的状态
				terminalStates := []pbcommon.JobState{
					pbcommon.JobState_STOPPED,
					pbcommon.JobState_SUCCEEDED,
					pbcommon.JobState_FAILED,
					pbcommon.JobState_DELETED,
				}
				for _, terminalState := range terminalStates {
					if stateMap[terminalState] {
						return false
					}
				}

				// 验证 RefResourceId 正确设置
				if req.Filters.RefResourceId == nil || *req.Filters.RefResourceId != modelID {
					return false
				}

				return true
			})).Return(&pbjob.ListJobsResponse{
				Jobs: filterJobsByNonTerminalStates(jobs),
			}, nil)

			// 执行测试
			hasReference, err := jobClient.CheckModelInUse(ctx, header, modelID)

			// 验证结果
			assert.NoError(t, err, tc.description)
			assert.Equal(t, tc.expectedInUse, hasReference, tc.description)

			// 验证 mock 被调用
			mockClient.AssertExpectations(t)
		})
	}
}

// TestCheckRevisionInUse_FiltersTerminalStates 测试 CheckRevisionInUse 是否正确过滤掉完成态的作业
func TestCheckRevisionInUse_FiltersTerminalStates(t *testing.T) {
	ctx := context.Background()
	trace.GetLogger(ctx) // 初始化 logger

	testCases := []struct {
		name          string
		jobStates     []pbcommon.JobState
		expectedInUse bool
		description   string
	}{
		{
			name: "只有完成态的作业应该返回false",
			jobStates: []pbcommon.JobState{
				pbcommon.JobState_STOPPED,
				pbcommon.JobState_SUCCEEDED,
				pbcommon.JobState_FAILED,
			},
			expectedInUse: false,
			description:   "完成态的作业应该被过滤掉",
		},
		{
			name: "有非完成态的作业应该返回true",
			jobStates: []pbcommon.JobState{
				pbcommon.JobState_PENDING,
				pbcommon.JobState_RUNNING,
			},
			expectedInUse: true,
			description:   "非完成态的作业应该被检测到",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mockClient := new(mockJobManagerServiceClient)
			jobClient := NewJobClient(mockClient)

			modelID := "test-model-id"
			revisionID := "test-revision-id"
			header := &pbcommon.Header{}

			// 创建包含指定状态的作业列表
			var jobs []*pbjob.Job
			for i, state := range tc.jobStates {
				jobID := "job-" + string(rune('0'+i))
				jobs = append(jobs, &pbjob.Job{
					Metadata: &pbjob.JobMeta{
						Id: jobID,
					},
					Status: &pbjob.JobStatus{
						State: state,
					},
				})
			}

			// 设置 mock 期望：验证 filters.JobStates 只包含非完成态的状态
			mockClient.On("ListJobs", mock.Anything, mock.MatchedBy(func(req *pbjob.ListJobsRequest) bool {
				// 验证 filters 不为 nil
				if req.Filters == nil {
					return false
				}

				// 验证 JobStates 只包含非完成态的状态
				expectedStates := []pbcommon.JobState{
					pbcommon.JobState_PENDING,
					pbcommon.JobState_SCHEDULED,
					pbcommon.JobState_STARTING,
					pbcommon.JobState_RUNNING,
					pbcommon.JobState_STOPPING,
				}

				if len(req.Filters.JobStates) != len(expectedStates) {
					return false
				}

				stateMap := make(map[pbcommon.JobState]bool)
				for _, state := range req.Filters.JobStates {
					stateMap[state] = true
				}

				for _, expectedState := range expectedStates {
					if !stateMap[expectedState] {
						return false
					}
				}

				// 验证 RefResourceId 和 RefResourceVersionId 正确设置
				if req.Filters.RefResourceId == nil || *req.Filters.RefResourceId != modelID {
					return false
				}
				if req.Filters.RefResourceVersionId == nil || *req.Filters.RefResourceVersionId != revisionID {
					return false
				}

				return true
			})).Return(&pbjob.ListJobsResponse{
				Jobs: filterJobsByNonTerminalStates(jobs),
			}, nil)

			// 执行测试
			hasReference, err := jobClient.CheckRevisionInUse(ctx, header, modelID, revisionID)

			// 验证结果
			assert.NoError(t, err, tc.description)
			assert.Equal(t, tc.expectedInUse, hasReference, tc.description)

			// 验证 mock 被调用
			mockClient.AssertExpectations(t)
		})
	}
}

// filterJobsByNonTerminalStates 过滤出非完成态的作业（模拟 JM 服务端的过滤行为）
func filterJobsByNonTerminalStates(jobs []*pbjob.Job) []*pbjob.Job {
	nonTerminalStates := map[pbcommon.JobState]bool{
		pbcommon.JobState_PENDING:   true,
		pbcommon.JobState_SCHEDULED: true,
		pbcommon.JobState_STARTING:  true,
		pbcommon.JobState_RUNNING:   true,
		pbcommon.JobState_STOPPING:  true,
	}

	var filtered []*pbjob.Job
	for _, job := range jobs {
		if job.Status != nil && nonTerminalStates[job.Status.State] {
			filtered = append(filtered, job)
		}
	}
	return filtered
}
