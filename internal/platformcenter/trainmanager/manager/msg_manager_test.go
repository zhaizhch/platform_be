package manager

import (
	"context"
	"errors"
	"testing"

	commonApi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

// MockTrainTaskManagerInterface 是 TrainTaskManagerInterface 的模拟实现
type MockTrainTaskManagerInterface struct {
	mock.Mock
}

func (m *MockTrainTaskManagerInterface) GetTrainDetail(
	ctx context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, trainID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) GetTrainDetailLite(
	ctx context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, trainID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) BatchGetTrainDetailLite(
	ctx context.Context,
	trainIDs types.UUIDList,
) ([]*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, trainIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) ListTasks(
	ctx context.Context,
	params *commonApi.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Get(1).(int64), args.Error(2)
}

func (m *MockTrainTaskManagerInterface) DeleteTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) CancelTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) AddTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) UpdateTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) BatchUpdateStatus(
	ctx context.Context,
	jobs []*entity.TrainDetailEntity,
) ([]*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, jobs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) BatchDelete(ctx context.Context, jobIDs []types.UUID) ([]types.UUID, error) {
	args := m.Called(ctx, jobIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]types.UUID), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) CreateMetrics(
	ctx context.Context,
	metrics *[]entity.TrainMetricsDetailEntity,
) error {
	args := m.Called(ctx, metrics)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) GetTrainMetrics(
	ctx context.Context,
	trainID types.UUID,
	limit int32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	args := m.Called(ctx, trainID, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*[]entity.TrainMetricsDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) GetTrainMetricsByStep(
	ctx context.Context,
	trainID types.UUID,
	minStep, maxStep float32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	args := m.Called(ctx, trainID, minStep, maxStep)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*[]entity.TrainMetricsDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) ConvertToPBTrainDetail(
	entity *entity.TrainDetailEntity,
) *pb.TrainDetailResponse {
	args := m.Called(entity)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*pb.TrainDetailResponse)
}

func (m *MockTrainTaskManagerInterface) ConvertToPBTrainList(entity *entity.TrainDetailEntity) *pb.TrainListResponse {
	args := m.Called(entity)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*pb.TrainListResponse)
}

func (m *MockTrainTaskManagerInterface) BuildListTasksParams(
	req *pb.ListTasksRequest,
	userID int64,
	jobType api.JobType,
	projectList []types.UUID,
) commonApi.TrainServiceQueryParams {
	args := m.Called(req, userID, jobType, projectList)
	return args.Get(0).(commonApi.TrainServiceQueryParams)
}

func (m *MockTrainTaskManagerInterface) FilterTasksForDelete(
	ctx context.Context,
	trainIDs []types.UUID,
	permissions types.UUIDList,
) (allowedJobIDs []types.UUID, failedJobIDs []string, failedReasons []string, err error) {
	args := m.Called(ctx, trainIDs, permissions)
	if args.Get(0) == nil {
		return args.Get(1).([]types.UUID), args.Get(2).([]string), args.Get(3).([]string), args.Error(4)
	}
	return args.Get(0).([]types.UUID), args.Get(1).([]string), args.Get(2).([]string), args.Error(3)
}

func (m *MockTrainTaskManagerInterface) FilterTasksForCancel(
	ctx context.Context,
	trainIDs []types.UUID,
	permissions types.UUIDList,
) (allowedTasks []*entity.TrainDetailEntity, failedJobIDs []string, failedReasons []string, err error) {
	args := m.Called(ctx, trainIDs, permissions)
	if args.Get(0) == nil {
		return nil, args.Get(1).([]string), args.Get(2).([]string), args.Error(3)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Get(1).([]string), args.Get(2).([]string), args.Error(3)
}

func (m *MockTrainTaskManagerInterface) CheckCancelPermission(permissions []string) bool {
	args := m.Called(permissions)
	return args.Bool(0)
}

func (m *MockTrainTaskManagerInterface) IsTaskInFinalState(status int32) bool {
	args := m.Called(status)
	return args.Bool(0)
}

func (m *MockTrainTaskManagerInterface) PrepareTasksForCancel(
	tasks []*entity.TrainDetailEntity,
) []*entity.TrainDetailEntity {
	args := m.Called(tasks)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).([]*entity.TrainDetailEntity)
}

func (m *MockTrainTaskManagerInterface) CheckTrainResource(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) BuildEntityFromFineTuneRequest(
	req *pb.CreateFinetunesTaskRequest,
) *entity.TrainDetailEntity {
	args := m.Called(req)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*entity.TrainDetailEntity)
}

func (m *MockTrainTaskManagerInterface) BuildEntityFromTrainRequest(
	req *pb.CreateTrainingsTaskRequest,
) *entity.TrainDetailEntity {
	args := m.Called(req)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*entity.TrainDetailEntity)
}

// GetDB 返回数据库引用
func (m *MockTrainTaskManagerInterface) GetDB() *gorm.DB {
	args := m.Called()
	return args.Get(0).(*gorm.DB)
}

func TestNewMsgManager(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	assert.NotNil(t, manager)
	assert.Equal(t, mockTaskMgr, manager.taskMgr)
}

func TestMsgManager_HandleTrainTaskMessage_InvalidJSON(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)
	defer mockTaskMgr.AssertExpectations(t)

	// 无效的JSON消息
	invalidMsg := []byte("{invalid json}")

	err := manager.HandleJobManagerMessage(context.Background(), invalidMsg)

	assert.Error(t, err)
}

func TestMsgManager_HandleTrainTaskMessage_InvalidUUID(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)
	defer mockTaskMgr.AssertExpectations(t)

	// 无效的UUID
	msg := []byte(`{"workload_id": "invalid-uuid", "workload_status": 3}`)

	err := manager.HandleJobManagerMessage(context.Background(), msg)

	assert.Error(t, err)
	// 确保没有调用GetTrainDetailLite，因为会在解析UUID时就失败
	mockTaskMgr.AssertNotCalled(t, "GetTrainDetailLite", mock.Anything, mock.Anything)
}

func TestMsgManager_HandleTrainTaskMessage_GetTrainDetailLiteError(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)
	defer mockTaskMgr.AssertExpectations(t)

	// 使用protobuf格式构造消息
	trainID := types.NewUUID()
	jobState := commonpb.JobState_SUCCEEDED
	event := &commonpb.JobEvent{
		WorkloadId: trainID.String(),
		JobState:   &jobState,
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	expectedError := errors.New("database error")
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(nil, expectedError)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	mockTaskMgr.AssertExpectations(t)
}

func TestMsgManager_HandleTrainTaskMessage_AlreadyInFinalState(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	// 使用protobuf格式构造消息
	jobState := commonpb.JobState_FAILED
	event := &commonpb.JobEvent{
		WorkloadId: trainID.String(),
		JobState:   &jobState,
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 训练任务已经在终态
	trainTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: int32(types.Succeed), // 终态
		Version:     1,
	}
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(trainTask, nil)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.NoError(t, err)
	mockTaskMgr.AssertExpectations(t)
}

func TestMsgManager_HandleTrainTaskMessage_StatusNotGreaterThanCurrent(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	// 使用protobuf格式构造消息
	jobState := commonpb.JobState_RUNNING
	event := &commonpb.JobEvent{
		WorkloadId: trainID.String(),
		JobState:   &jobState,
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 数据库中的状态大于等于消息状态
	trainTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: int32(types.Succeed), // 数据库状态更高
		Version:     1,
	}
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(trainTask, nil)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.NoError(t, err)
	mockTaskMgr.AssertExpectations(t)
}

func TestIsFinalState(t *testing.T) {
	// 测试终态
	assert.True(t, check.IsFinalState(int32(types.Succeed)))
	assert.True(t, check.IsFinalState(int32(types.Failed)))
	assert.True(t, check.IsFinalState(int32(types.Cancelled)))

	// 测试非终态
	assert.False(t, check.IsFinalState(int32(types.Pending)))
	assert.False(t, check.IsFinalState(int32(types.Running)))
	assert.False(t, check.IsFinalState(int32(types.Starting)))
}

func TestMsgManager_HandleTrainTaskMessage_SuccessfulUpdate(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	// 使用protobuf格式构造消息
	jobState := commonpb.JobState_RUNNING
	event := &commonpb.JobEvent{
		WorkloadId: trainID.String(),
		JobState:   &jobState,
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 数据库中的状态小于消息状态
	trainTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: int32(types.Pending), // 数据库状态更低
		Version:     1,
	}
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(trainTask, nil)
	mockTaskMgr.On("UpdateTrainTask", mock.Anything, trainTask).Return(nil)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.NoError(t, err)
	// 验证状态是否正确更新
	assert.Equal(t, int32(types.Running), trainTask.TrainStatus)
	mockTaskMgr.AssertExpectations(t)
}

func TestMsgManager_HandleTrainTaskMessage_UpdateError(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	// 使用protobuf格式构造消息
	jobState := commonpb.JobState_RUNNING
	event := &commonpb.JobEvent{
		WorkloadId: trainID.String(),
		JobState:   &jobState,
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 数据库中的状态小于消息状态
	trainTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: int32(types.Pending), // 数据库状态更低
		Version:     1,
	}
	expectedError := errors.New("update failed")
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(trainTask, nil)
	mockTaskMgr.On("UpdateTrainTask", mock.Anything, trainTask).Return(expectedError)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	mockTaskMgr.AssertExpectations(t)
}

func TestIsFinalState_AllFinalStates(t *testing.T) {
	// 测试所有终态值
	finalStates := []int32{
		int32(types.Succeed),
		int32(types.Failed),
		int32(types.Cancelled),
	}

	for _, state := range finalStates {
		assert.True(t, check.IsFinalState(state), "State %d should be a final state", state)
	}
}

func TestIsFinalState_NonFinalStates(t *testing.T) {
	// 测试所有非终态值
	nonFinalStates := []int32{
		int32(types.Init),
		int32(types.Pending),
		int32(types.Running),
		int32(types.Starting),
		int32(types.Canceling),
		// 添加一些其他随机值
		-1, 0, 9, 10, 100,
	}

	for _, state := range nonFinalStates {
		assert.False(t, check.IsFinalState(state), "State %d should not be a final state", state)
	}
}
