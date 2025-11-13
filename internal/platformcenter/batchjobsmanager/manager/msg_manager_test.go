package manager

import (
	"context"
	"errors"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/proto"
)

// mockBatchJobsManager 实现BatchJobsManagerInterface接口用于测试
type mockBatchJobsManager struct {
	getBatchJobDetailLiteFunc func(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error)
	deleteBatchJobFunc        func(ctx context.Context, job *entity.BatchJobsEntity) error
	updateBatchJobFunc        func(ctx context.Context, job *entity.BatchJobsEntity) error
}

func (m *mockBatchJobsManager) GetBatchJobDetail(
	_ context.Context,
	_ types.UUID,
) (*entity.BatchJobsEntity, error) {
	return nil, nil
}

func (m *mockBatchJobsManager) GetBatchJobDetailLite(
	ctx context.Context,
	jobID types.UUID,
) (*entity.BatchJobsEntity, error) {
	if m.getBatchJobDetailLiteFunc != nil {
		return m.getBatchJobDetailLiteFunc(ctx, jobID)
	}
	return nil, nil
}

func (m *mockBatchJobsManager) BatchGetJobsLite(
	_ context.Context,
	_ []types.UUID,
) ([]*entity.BatchJobsEntity, error) {
	return nil, nil
}

func (m *mockBatchJobsManager) ListBatchJobs(
	_ context.Context,
	_ *api.BaseQueryParams,
) ([]*entity.BatchJobsEntity, int64, error) {
	return nil, 0, nil
}

func (m *mockBatchJobsManager) DeleteBatchJob(ctx context.Context, job *entity.BatchJobsEntity) error {
	if m.deleteBatchJobFunc != nil {
		return m.deleteBatchJobFunc(ctx, job)
	}
	return nil
}

func (m *mockBatchJobsManager) BatchDeleteBatchJobs(
	_ context.Context,
	_ []*entity.BatchJobsEntity,
) ([]string, error) {
	return nil, nil
}

func (m *mockBatchJobsManager) AddBatchJob(_ context.Context, _ *entity.BatchJobsEntity) error {
	return nil
}

func (m *mockBatchJobsManager) UpdateBatchJob(ctx context.Context, job *entity.BatchJobsEntity) error {
	if m.updateBatchJobFunc != nil {
		return m.updateBatchJobFunc(ctx, job)
	}
	return nil
}

func (m *mockBatchJobsManager) BatchUpdateBatchJobs(
	_ context.Context,
	_ []*entity.BatchJobsEntity,
	_ int32,
) ([]string, error) {
	return nil, nil
}

// TestHandleJobManagerMessage_Success 测试成功处理MQ消息的情况
func TestHandleJobManagerMessage_Success(t *testing.T) {
	// 创建mock对象
	var updatedJob *entity.BatchJobsEntity
	mockBatchMgr := &mockBatchJobsManager{
		getBatchJobDetailLiteFunc: func(_ context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
			return &entity.BatchJobsEntity{
				JobID:  jobID,
				Status: int32(types.Pending),
			}, nil
		},
		updateBatchJobFunc: func(_ context.Context, job *entity.BatchJobsEntity) error {
			updatedJob = job
			return nil
		},
	}

	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据
	jobID := types.UUID(uuid.New())
	event := &commonpb.JobEvent{
		WorkloadId: jobID.String(),
		JobState:   commonpb.JobState_RUNNING.Enum(),
	}

	// 序列化消息
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 执行测试
	err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
	assert.NoError(t, err)

	// 验证结果
	assert.NotNil(t, updatedJob)
	assert.Equal(t, int32(types.Running), updatedJob.Status)
	assert.NotNil(t, updatedJob.StartTime)
}

// TestHandleJobManagerMessage_FinalState 测试任务已经处于终态的情况
func TestHandleJobManagerMessage_FinalState(t *testing.T) {
	// 创建mock对象
	updateCalled := false
	mockBatchMgr := &mockBatchJobsManager{
		getBatchJobDetailLiteFunc: func(_ context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
			return &entity.BatchJobsEntity{
				JobID:  jobID,
				Status: int32(types.Succeed), // 已经是终态
			}, nil
		},
		updateBatchJobFunc: func(_ context.Context, _ *entity.BatchJobsEntity) error {
			updateCalled = true
			return nil
		},
	}

	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据
	jobID := types.UUID(uuid.New())
	event := &commonpb.JobEvent{
		WorkloadId: jobID.String(),
		JobState:   commonpb.JobState_RUNNING.Enum(),
	}

	// 序列化消息
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 执行测试
	err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
	assert.NoError(t, err)

	// 验证没有调用更新方法
	assert.False(t, updateCalled)
}

// TestHandleJobManagerMessage_DeleteJob 测试删除任务的情况
func TestHandleJobManagerMessage_DeleteJob(t *testing.T) {
	// 创建mock对象
	deleteCalled := false
	var deletedJob *entity.BatchJobsEntity
	mockBatchMgr := &mockBatchJobsManager{
		getBatchJobDetailLiteFunc: func(_ context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
			return &entity.BatchJobsEntity{
				JobID:  jobID,
				Status: int32(types.Running),
			}, nil
		},
		deleteBatchJobFunc: func(_ context.Context, job *entity.BatchJobsEntity) error {
			deleteCalled = true
			deletedJob = job
			return nil
		},
	}

	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据
	jobID := types.UUID(uuid.New())
	event := &commonpb.JobEvent{
		WorkloadId: jobID.String(),
		JobState:   commonpb.JobState_DELETED.Enum(),
	}

	// 序列化消息
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 执行测试
	err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
	assert.NoError(t, err)

	// 验证结果
	assert.True(t, deleteCalled)
	assert.Equal(t, jobID, deletedJob.JobID)
}

// TestHandleJobManagerMessage_StatusNotUpdate 测试不需要更新状态的情况
func TestHandleJobManagerMessage_StatusNotUpdate(t *testing.T) {
	// 创建mock对象
	updateCalled := false
	mockBatchMgr := &mockBatchJobsManager{
		getBatchJobDetailLiteFunc: func(_ context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
			return &entity.BatchJobsEntity{
				JobID:  jobID,
				Status: int32(types.Running), // 当前状态比新状态高，不会更新
			}, nil
		},
		updateBatchJobFunc: func(_ context.Context, _ *entity.BatchJobsEntity) error {
			updateCalled = true
			return nil
		},
	}

	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据
	jobID := types.UUID(uuid.New())
	event := &commonpb.JobEvent{
		WorkloadId: jobID.String(),
		JobState:   commonpb.JobState_PENDING.Enum(), // 新状态比当前状态小，不会更新
	}

	// 序列化消息
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 执行测试
	err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
	assert.NoError(t, err)

	// 验证没有调用更新方法
	assert.False(t, updateCalled)
}

// TestHandleJobManagerMessage_GetJobError 测试获取任务详情失败的情况
func TestHandleJobManagerMessage_GetJobError(t *testing.T) {
	// 创建mock对象
	mockBatchMgr := &mockBatchJobsManager{
		getBatchJobDetailLiteFunc: func(_ context.Context, _ types.UUID) (*entity.BatchJobsEntity, error) {
			return nil, errors.New("database error")
		},
	}

	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据
	jobID := types.UUID(uuid.New())
	event := &commonpb.JobEvent{
		WorkloadId: jobID.String(),
		JobState:   commonpb.JobState_RUNNING.Enum(),
	}

	// 序列化消息
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 执行测试
	err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
	assert.Error(t, err)
}

// TestHandleJobManagerMessage_UpdateJobError 测试更新任务失败的情况
func TestHandleJobManagerMessage_UpdateJobError(t *testing.T) {
	// 创建mock对象
	mockBatchMgr := &mockBatchJobsManager{
		getBatchJobDetailLiteFunc: func(_ context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
			return &entity.BatchJobsEntity{
				JobID:  jobID,
				Status: int32(types.Running),
			}, nil
		},
		updateBatchJobFunc: func(_ context.Context, _ *entity.BatchJobsEntity) error {
			return errors.New("update error")
		},
	}

	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据
	jobID := types.UUID(uuid.New())
	event := &commonpb.JobEvent{
		WorkloadId: jobID.String(),
		JobState:   commonpb.JobState_SUCCEEDED.Enum(),
	}

	// 序列化消息
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 执行测试
	err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
	assert.Error(t, err)
}

// TestHandleJobManagerMessage_DeleteJobError 测试删除任务失败的情况
func TestHandleJobManagerMessage_DeleteJobError(t *testing.T) {
	// 创建mock对象
	mockBatchMgr := &mockBatchJobsManager{
		getBatchJobDetailLiteFunc: func(_ context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
			return &entity.BatchJobsEntity{
				JobID:  jobID,
				Status: int32(types.Running),
			}, nil
		},
		deleteBatchJobFunc: func(_ context.Context, _ *entity.BatchJobsEntity) error {
			return errors.New("delete error")
		},
	}

	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据
	jobID := types.UUID(uuid.New())
	event := &commonpb.JobEvent{
		WorkloadId: jobID.String(),
		JobState:   commonpb.JobState_DELETED.Enum(),
	}

	// 序列化消息
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 执行测试
	err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
	assert.Error(t, err)
}

// TestHandleJobManagerMessage_ParseUUIDError 测试解析UUID失败的情况
func TestHandleJobManagerMessage_ParseUUIDError(t *testing.T) {
	// 创建mock对象
	mockBatchMgr := &mockBatchJobsManager{}
	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据
	event := &commonpb.JobEvent{
		WorkloadId: "invalid-uuid", // 无效的UUID
		JobState:   commonpb.JobState_RUNNING.Enum(),
	}

	// 序列化消息
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 执行测试
	err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
	assert.Error(t, err)
}

// TestHandleJobManagerMessage_UnmarshalError 测试反序列化消息失败的情况
func TestHandleJobManagerMessage_UnmarshalError(t *testing.T) {
	// 创建mock对象
	mockBatchMgr := &mockBatchJobsManager{}
	msgMgr := NewMsgManager(mockBatchMgr)

	// 准备测试数据 - 使用完全无效的字节序列来模拟损坏的Protobuf消息
	msg := []byte{0xFF, 0xFE, 0xFD, 0xFC} // 非法字节序列

	// 执行测试
	err := msgMgr.HandleJobManagerMessage(context.Background(), msg)
	// 根据现有逻辑，反序列化失败时只记录日志，不返回错误
	assert.Error(t, err)
}

// TestHandleJobManagerMessage_EndTimeSetting 测试任务结束时间设置
func TestHandleJobManagerMessage_EndTimeSetting(t *testing.T) {
	testCases := []struct {
		name           string
		jobState       commonpb.JobState
		expectedStatus types.State
	}{
		{
			name:           "Test Succeed Status",
			jobState:       commonpb.JobState_SUCCEEDED,
			expectedStatus: types.Succeed,
		},
		{
			name:           "Test Failed Status",
			jobState:       commonpb.JobState_FAILED,
			expectedStatus: types.Failed,
		},
		{
			name:           "Test Cancelled Status",
			jobState:       commonpb.JobState_STOPPED,
			expectedStatus: types.Cancelled,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// 创建mock对象
			var updatedJob *entity.BatchJobsEntity
			mockBatchMgr := &mockBatchJobsManager{
				getBatchJobDetailLiteFunc: func(_ context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
					return &entity.BatchJobsEntity{
						JobID:  jobID,
						Status: int32(types.Running),
					}, nil
				},
				updateBatchJobFunc: func(_ context.Context, job *entity.BatchJobsEntity) error {
					updatedJob = job
					return nil
				},
			}

			msgMgr := NewMsgManager(mockBatchMgr)

			// 准备测试数据
			jobID := types.UUID(uuid.New())
			event := &commonpb.JobEvent{
				WorkloadId: jobID.String(),
				JobState:   tc.jobState.Enum(),
			}

			// 序列化消息
			msg, err := proto.Marshal(event)
			assert.NoError(t, err)

			// 执行测试
			err = msgMgr.HandleJobManagerMessage(context.Background(), msg)
			assert.NoError(t, err)

			// 验证结果
			assert.NotNil(t, updatedJob)
			assert.Equal(t, int32(tc.expectedStatus), updatedJob.Status)
			assert.NotNil(t, updatedJob.EndTime)
			// 确保时间在合理范围内
			assert.WithinDuration(t, time.Now(), *updatedJob.EndTime, time.Minute)
		})
	}
}
