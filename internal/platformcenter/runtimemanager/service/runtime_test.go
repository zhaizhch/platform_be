package service

import (
	"context"
	"testing"

	types "gitlab.bjuci.io/platform-be/internal/common/types"
	api "gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api/helper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/store"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// MockRuntimeService mocks store.RuntimeServiceInterface for unit testing
// Only methods used in Service will be mocked
type MockRuntimeService struct {
	mock.Mock
}

var _ store.RuntimeServiceInterface = (*MockRuntimeService)(nil)

func (m *MockRuntimeService) GetRuntimeByName(name string) (*api.RuntimePO, error) {
	args := m.Called(name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.RuntimePO), args.Error(1)
}

func (m *MockRuntimeService) GetRuntimes(runtimeType string) ([]*api.RuntimePO, error) {
	args := m.Called(runtimeType)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*api.RuntimePO), args.Error(1)
}

func (m *MockRuntimeService) GetRuntimeByID(id types.UUID) (*api.RuntimePO, error) {
	args := m.Called(id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.RuntimePO), args.Error(1)
}

func (m *MockRuntimeService) DeleteRuntime(id types.UUID) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockRuntimeService) CreateRuntime(def *pb.RuntimeDefinition) (*api.RuntimePO, error) {
	args := m.Called(def)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.RuntimePO), args.Error(1)
}

func (m *MockRuntimeService) UpdateRuntime(rtdef *pb.RuntimeDefinition) (*api.RuntimePO, error) {
	args := m.Called(rtdef)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.RuntimePO), args.Error(1)
}

// MockPermissionChecker mocks the PermissionChecker interface for testing
type MockPermissionChecker struct {
	mock.Mock
}

func (m *MockPermissionChecker) IsAllowed(ctx context.Context, h *pbcommon.Header) bool {
	args := m.Called(ctx, h)
	return args.Bool(0)
}

func newTestService(mockRS store.RuntimeServiceInterface, mockPC PermissionChecker) *Service {
	return &Service{
		runtimeService: mockRS,
		auth:           mockPC,
	}
}

func strPtr(s string) *string { return &s }

func TestListRuntimes(t *testing.T) {
	mockRS := new(MockRuntimeService)
	mockPC := new(MockPermissionChecker)
	svc := newTestService(mockRS, mockPC)
	ctx := context.Background()

	t.Run("empty request - calls GetRuntimes with empty string", func(t *testing.T) {
		req := &pb.ListRuntimesRequest{Header: &pbcommon.Header{User: &pbcommon.User{}}}
		// When both name and runtimeType are empty, the code calls GetRuntimes("")
		mockRS.On("GetRuntimes", "").Return(nil, assert.AnError).Once()
		resp, err := svc.ListRuntimes(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
	})

	t.Run("invalid arguments: name and runtimeType both set", func(t *testing.T) {
		req := &pb.ListRuntimesRequest{Header: &pbcommon.Header{User: &pbcommon.User{}}, Name: "a", RuntimeType: "b"}
		resp, err := svc.ListRuntimes(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
	})

	t.Run("get by name: not found", func(t *testing.T) {
		req := &pb.ListRuntimesRequest{Header: &pbcommon.Header{User: &pbcommon.User{}}, Name: "foo"}
		mockRS.On("GetRuntimeByName", "foo").Return(nil, gorm.ErrRecordNotFound).Once()
		resp, err := svc.ListRuntimes(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
	})

	t.Run("get by name: error", func(t *testing.T) {
		req := &pb.ListRuntimesRequest{Header: &pbcommon.Header{User: &pbcommon.User{}}, Name: "foo"}
		mockRS.On("GetRuntimeByName", "foo").Return(nil, assert.AnError).Once()
		resp, err := svc.ListRuntimes(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
	})

	// 省略 helper.RuntimePOToSchema 异常分支（如需可用 monkey patch 或接口注入）

	t.Run("get by name: success", func(t *testing.T) {
		runtimePO := &api.RuntimePO{
			Name: "foo",
			// 其他必要字段可按需补充
		}
		req := &pb.ListRuntimesRequest{Header: &pbcommon.Header{User: &pbcommon.User{}}, Name: "foo"}
		mockRS.On("GetRuntimeByName", "foo").Return(runtimePO, nil).Once()
		resp, err := svc.ListRuntimes(ctx, req)
		// 这里只能断言 resp 不为 nil，具体内容依赖 helper
		assert.NotNil(t, resp)
		assert.NoError(t, err)
		mockRS.AssertExpectations(t)
	})

	t.Run("get by type: error", func(t *testing.T) {
		req := &pb.ListRuntimesRequest{Header: &pbcommon.Header{User: &pbcommon.User{}}, RuntimeType: "python"}
		mockRS.On("GetRuntimes", "python").Return(nil, assert.AnError).Once()
		resp, err := svc.ListRuntimes(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
	})

	t.Run("get by type: success", func(t *testing.T) {
		poList := []*api.RuntimePO{
			{Name: "foo"},
			{Name: "bar"},
		}
		req := &pb.ListRuntimesRequest{Header: &pbcommon.Header{User: &pbcommon.User{}}, RuntimeType: "python"}
		mockRS.On("GetRuntimes", "python").Return(poList, nil).Once()
		resp, err := svc.ListRuntimes(ctx, req)
		assert.NotNil(t, resp)
		assert.NoError(t, err)
		mockRS.AssertExpectations(t)
	})
}

func TestGetRuntime(t *testing.T) {
	mockRS := new(MockRuntimeService)
	mockPC := new(MockPermissionChecker)
	svc := newTestService(mockRS, mockPC)
	ctx := context.Background()

	t.Run("not found", func(t *testing.T) {
		mockRS.On("GetRuntimeByID", mock.Anything).Return(nil, gorm.ErrRecordNotFound).Once()
		req := &pb.GetRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.GetRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
	})

	t.Run("db error", func(t *testing.T) {
		mockRS.On("GetRuntimeByID", mock.Anything).Return(nil, assert.AnError).Once()
		req := &pb.GetRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.GetRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
	})

	t.Run("success", func(t *testing.T) {
		mockRS.On("GetRuntimeByID", mock.Anything).Return(&api.RuntimePO{Name: "foo"}, nil).Once()
		req := &pb.GetRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.GetRuntime(ctx, req)
		assert.NotNil(t, resp)
		assert.NoError(t, err)
		mockRS.AssertExpectations(t)
	})
}

func TestDeleteRuntime(t *testing.T) {
	mockRS := new(MockRuntimeService)
	mockPC := new(MockPermissionChecker)
	svc := newTestService(mockRS, mockPC)
	ctx := context.Background()

	t.Run("permission denied", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(false).Once()
		req := &pb.DeleteRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.DeleteRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
	})

	t.Run("not found", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("DeleteRuntime", mock.Anything).Return(gorm.ErrRecordNotFound).Once()
		req := &pb.DeleteRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.DeleteRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("validation error", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("DeleteRuntime", mock.Anything).Return(&helper.ValidationError{}).Once()
		req := &pb.DeleteRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.DeleteRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("db error", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("DeleteRuntime", mock.Anything).Return(assert.AnError).Once()
		req := &pb.DeleteRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.DeleteRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("success", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("DeleteRuntime", mock.Anything).Return(nil).Once()
		req := &pb.DeleteRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.DeleteRuntime(ctx, req)
		assert.NotNil(t, resp)
		assert.NoError(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})
}

func TestUpdateRuntime(t *testing.T) {
	mockRS := new(MockRuntimeService)
	mockPC := new(MockPermissionChecker)
	svc := newTestService(mockRS, mockPC)
	ctx := context.Background()

	t.Run("permission denied", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(false).Once()
		req := &pb.UpdateRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.UpdateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
	})

	t.Run("not found", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("GetRuntimeByID", mock.Anything).Return(nil, gorm.ErrRecordNotFound).Once()
		req := &pb.UpdateRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			Id:     "00000000-0000-0000-0000-000000000000",
		}
		resp, err := svc.UpdateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("update failed", func(t *testing.T) {
		uuid := types.NewUUID()
		// 提供一个较完整的 RuntimePO，避免校验失败
		runtimePO := &api.RuntimePO{
			BaseModel:   types.BaseModel{ID: uuid},
			Name:        "foo",
			DisplayName: "Foo-Runtime",
			RuntimeType: "python",
			Author:      "test-user",
			Definition: datatypes.JSON(`{
				"image": "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.1-py3.12:1.6.0-amd64",
				"launcher": "test-launcher.sh"
			}`),
			Tags: datatypes.JSON(`{"frameworks":["pytorch"],"machine_type":["x86_64"],"gpu_types":["nvidia"]}`),
		}

		// 设置mock期望
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("GetRuntimeByID", mock.Anything).Return(runtimePO, nil).Once()
		mockRS.On("UpdateRuntime", mock.Anything).Return(nil, assert.AnError).Once()

		// 添加要更新的字段，确保代码能执行到 UpdateRuntime 调用
		req := &pb.UpdateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			Id:          uuid.String(),
			DisplayName: strPtr("Updated-Foo-Runtime"), // 添加要更新的字段
		}

		resp, err := svc.UpdateRuntime(ctx, req)

		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("success", func(t *testing.T) {
		uuid := types.NewUUID()
		// 提供一个较完整的 RuntimePO，避免校验失败
		runtimePO := &api.RuntimePO{
			BaseModel:   types.BaseModel{ID: uuid},
			Name:        "foo",
			DisplayName: "Foo-Runtime",
			RuntimeType: "python",
			Author:      "test-user",
			Definition: datatypes.JSON(`{
				"image": "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.1-py3.12:1.6.0-amd64",
				"launcher": "test-launcher.sh"
			}`),
			Tags: datatypes.JSON(`{"frameworks":["pytorch"],"machine_type":["x86_64"],"gpu_types":["nvidia"]}`),
		}
		updatedPO := &api.RuntimePO{
			Name:        "foo",
			DisplayName: "Updated-Foo-Runtime",
			RuntimeType: "python",
			Author:      "test-user",
			BaseModel:   types.BaseModel{ID: uuid},
			Definition: datatypes.JSON(`{
				"image": "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.1-py3.12:1.7.0-amd64",
				"launcher": "test-launcher.sh"
			}`),
			Tags: datatypes.JSON(`{"frameworks":["pytorch"],"machine_type":["x86_64"],"gpu_types":["nvidia"]}`),
		}
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("GetRuntimeByID", mock.Anything).Return(runtimePO, nil).Once()
		mockRS.On("UpdateRuntime", mock.Anything).Return(updatedPO, nil).Once()
		req := &pb.UpdateRuntimeRequest{Header: &pbcommon.Header{User: &pbcommon.User{}}, Id: uuid.String()}
		resp, err := svc.UpdateRuntime(ctx, req)
		assert.NotNil(t, resp)
		assert.NoError(t, err)
		assert.Equal(t, updatedPO.ID.String(), resp.Id)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})
}

func TestCreateRuntime(t *testing.T) {
	ctx := context.Background()

	t.Run("permission denied", func(t *testing.T) {
		mockRS := new(MockRuntimeService)
		mockPC := new(MockPermissionChecker)
		svc := newTestService(mockRS, mockPC)

		// 设置mock期望，权限检查失败
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(false).Once()

		req := &pb.CreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			Name:        "foo",
			DisplayName: "FooRuntime",
			RuntimeType: "python",
			Author:      "test-user",
			Image:       "python:3.8",
			Launcher:    "/opt/launcher.sh",
		}
		resp, err := svc.CreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)

		// 检查mock是否被调用
		mockPC.AssertExpectations(t)
	})

	t.Run("pgv validation error", func(t *testing.T) {
		mockRS := new(MockRuntimeService)
		mockPC := new(MockPermissionChecker)
		svc := newTestService(mockRS, mockPC)

		// 创建一个缺少必填字段的请求，PGV 验证会失败
		req := &pb.CreateRuntimeRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{}},
			// 缺少 Name, DisplayName 等必填字段
		}
		resp, err := svc.CreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		// 不需要设置 mock 期望，因为验证失败不会调用 store 层
	})

	t.Run("store validation error", func(t *testing.T) {
		mockRS := new(MockRuntimeService)
		mockPC := new(MockPermissionChecker)
		svc := newTestService(mockRS, mockPC)

		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		req := &pb.CreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			Name:        "foo",
			DisplayName: "FooRuntime",
			RuntimeType: "python",
			Author:      "test-user",
			Image:       "python:3.8",
			Launcher:    "/opt/launcher.sh",
		}
		mockRS.On("CreateRuntime", mock.MatchedBy(func(def *pb.RuntimeDefinition) bool {
			return def != nil && def.Name == "foo" && def.DisplayName == "FooRuntime"
		})).Return(nil, &helper.ValidationError{}).Once()
		resp, err := svc.CreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("store database error", func(t *testing.T) {
		mockRS := new(MockRuntimeService)
		mockPC := new(MockPermissionChecker)
		svc := newTestService(mockRS, mockPC)

		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		req := &pb.CreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			Name:        "foo",
			DisplayName: "FooRuntime",
			RuntimeType: "python",
			Author:      "test-user",
			Image:       "python:3.8",
			Launcher:    "/opt/launcher.sh",
		}
		mockRS.On("CreateRuntime", mock.MatchedBy(func(def *pb.RuntimeDefinition) bool {
			return def != nil && def.Name == "foo" && def.DisplayName == "FooRuntime"
		})).Return(nil, assert.AnError).Once()
		resp, err := svc.CreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("success", func(t *testing.T) {
		mockRS := new(MockRuntimeService)
		mockPC := new(MockPermissionChecker)
		svc := newTestService(mockRS, mockPC)

		req := &pb.CreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			Name:        "foo",
			DisplayName: "foo-testing",
			Description: "AI运行时25.1, 提供Python 3.12环境上的各种常用的机器/深度学习库和框架",
			RuntimeType: "python",
			Author:      "test-user",
			Builtin:     false,
			Tags: &pb.RuntimeTags{
				Frameworks: []string{
					"pytorch",
				},
				MachineType: []string{
					"x86_64",
				},
				GpuTypes: []string{
					"nvidia",
				},
			},
			Image:        "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.1-py3.12:1.6.0-amd64",
			Launcher:     "/opt/uci/ai-platform/launcher/dlrun.sh",
			CondaHome:    "/opt/conda",
			CondaEnvname: "dlpy3",
			Envs:         map[string]string{},
			Labels:       map[string]string{},
			Annotations:  map[string]string{},
			Resources: &pb.RuntimeResources{
				Cpu:    1,
				Gpu:    1,
				Memory: 4096,
			},
		}

		expectedRuntimePO := &api.RuntimePO{
			Name:        "foo",
			DisplayName: "foo-testing",
			RuntimeType: "python",
			Author:      "test-user",
			Builtin:     false,
			BaseModel:   types.BaseModel{ID: types.NewUUID()},
		}

		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("CreateRuntime", mock.MatchedBy(func(def *pb.RuntimeDefinition) bool {
			return def != nil &&
				def.Name == req.Name &&
				def.DisplayName == req.DisplayName &&
				def.RuntimeType == req.RuntimeType &&
				def.Author == req.Author &&
				def.Builtin == req.Builtin &&
				def.Definition != nil
		})).Return(expectedRuntimePO, nil).Once()

		resp, err := svc.CreateRuntime(ctx, req)
		assert.NotNil(t, resp)
		assert.NoError(t, err)
		assert.Equal(t, expectedRuntimePO.ID.String(), resp.Id)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})
}

func TestCopyCreateRuntime(t *testing.T) {
	mockRS := new(MockRuntimeService)
	mockPC := new(MockPermissionChecker)
	svc := newTestService(mockRS, mockPC)
	ctx := context.Background()

	t.Run("permission denied", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(false).Once()
		req := &pb.CopyCreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			CopyFrom:    "00000000-0000-0000-0000-000000000000",
			Name:        "foo",
			DisplayName: "Foo-Runtime",
		}
		resp, err := svc.CopyCreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
	})

	t.Run("pgv validation error", func(t *testing.T) {
		// 创建一个缺少必填字段的请求，PGV 验证会失败
		req := &pb.CopyCreateRuntimeRequest{
			Header:   &pbcommon.Header{User: &pbcommon.User{}},
			CopyFrom: "00000000-0000-0000-0000-000000000000",
			Name:     "foo",
		}
		resp, err := svc.CopyCreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
	})

	t.Run("pgv validation error2", func(t *testing.T) {
		// 创建一个字段修改错误的请求，PGV 验证会失败
		req := &pb.CopyCreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			CopyFrom:    "00000000-0000-0000-0000-000000000000",
			DisplayName: "Foo-Runtime",
			Image:       strPtr("aaa"),
		}
		resp, err := svc.CopyCreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
	})

	t.Run("copy_from invalid format", func(t *testing.T) {
		req := &pb.CopyCreateRuntimeRequest{
			Header:   &pbcommon.Header{User: &pbcommon.User{}},
			CopyFrom: "bad-uuid",
		}
		resp, err := svc.CopyCreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
	})

	t.Run("parent not found", func(t *testing.T) {
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("GetRuntimeByID", mock.Anything).Return(nil, gorm.ErrRecordNotFound).Once()
		req := &pb.CopyCreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			CopyFrom:    "00000000-0000-0000-0000-000000000000",
			Name:        "foo",
			DisplayName: "Foo-Runtime",
		}
		resp, err := svc.CopyCreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("store validation error", func(t *testing.T) {
		uuid := types.NewUUID()
		spec := &pb.RuntimeSpec{Image: "python:3.8", Launcher: "/a/b/c.sh"}
		jsonBytes, _ := protojson.Marshal(spec)
		parentPO := &api.RuntimePO{
			BaseModel:   types.BaseModel{ID: uuid},
			Name:        "parent",
			DisplayName: "parent-Test-Runtime",
			Description: "A test runtime",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     false,
			Deprecated:  false,
			ProjectID:   "proj-1",
			Definition:  datatypes.JSON(jsonBytes),
		}
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("GetRuntimeByID", mock.Anything).Return(parentPO, nil).Once()

		req := &pb.CopyCreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			CopyFrom:    uuid.String(),
			Name:        "foo",
			DisplayName: "Foo-Runtime",
		}

		mockRS.On("CreateRuntime", mock.MatchedBy(func(def *pb.RuntimeDefinition) bool {
			return def != nil && def.Name == "foo" && def.DisplayName == "Foo-Runtime"
		})).Return(nil, &helper.ValidationError{}).Once()

		resp, err := svc.CopyCreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		// 不校验具体 error 类型，因为可能有多种错误
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("store database error", func(t *testing.T) {
		uuid := types.NewUUID()
		spec := &pb.RuntimeSpec{Image: "python:3.8", Launcher: "/a/b/c.sh"}
		jsonBytes, _ := protojson.Marshal(spec)
		parentPO := &api.RuntimePO{
			BaseModel:   types.BaseModel{ID: uuid},
			Name:        "parent",
			DisplayName: "parent-Test-Runtime",
			Description: "A test runtime",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     false,
			Deprecated:  false,
			ProjectID:   "proj-1",
			Definition:  datatypes.JSON(jsonBytes),
		}
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("GetRuntimeByID", mock.Anything).Return(parentPO, nil).Once()

		req := &pb.CopyCreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			CopyFrom:    uuid.String(),
			Name:        "foo",
			DisplayName: "Foo-Runtime",
		}

		mockRS.On("CreateRuntime", mock.MatchedBy(func(def *pb.RuntimeDefinition) bool {
			return def != nil && def.Name == "foo" && def.DisplayName == "Foo-Runtime"
		})).Return(nil, assert.AnError).Once()
		resp, err := svc.CopyCreateRuntime(ctx, req)
		assert.Nil(t, resp)
		assert.Error(t, err)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})

	t.Run("success", func(t *testing.T) {
		uuid := types.NewUUID()
		spec := &pb.RuntimeSpec{Image: "python:3.8", Launcher: "/a/b/c.sh"}
		jsonBytes, _ := protojson.Marshal(spec)
		parentPO := &api.RuntimePO{
			BaseModel:   types.BaseModel{ID: uuid},
			Name:        "parent",
			DisplayName: "parent-Test-Runtime",
			Description: "A test runtime",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     false,
			Deprecated:  false,
			ProjectID:   "proj-1",
			Definition:  datatypes.JSON(jsonBytes),
		}
		mockPC.On("IsAllowed", mock.Anything, mock.Anything).Return(true).Once()
		mockRS.On("GetRuntimeByID", mock.Anything).Return(parentPO, nil).Once()

		req := &pb.CopyCreateRuntimeRequest{
			Header:      &pbcommon.Header{User: &pbcommon.User{}},
			CopyFrom:    uuid.String(),
			Name:        "foo",
			DisplayName: "Foo-Runtime",
		}

		expectedRuntimePO := &api.RuntimePO{
			Name:        "foo",
			DisplayName: "Foo-Runtime",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     false,
			BaseModel:   types.BaseModel{ID: types.NewUUID()},
		}

		mockRS.On("CreateRuntime", mock.MatchedBy(func(def *pb.RuntimeDefinition) bool {
			return def != nil && def.Name == "foo" && def.DisplayName == "Foo-Runtime"
		})).Return(expectedRuntimePO, nil).Once()
		resp, err := svc.CopyCreateRuntime(ctx, req)
		assert.NotNil(t, resp)
		assert.NoError(t, err)
		assert.Equal(t, expectedRuntimePO.ID.String(), resp.Id)
		mockPC.AssertExpectations(t)
		mockRS.AssertExpectations(t)
	})
}

// Test cases for the newly added helper functions

// MockLogger implements the logger interface for testing
type MockLogger struct {
	mock.Mock
}

func (m *MockLogger) Infof(format string, args ...interface{}) {
	m.Called(format, args)
}

func TestListRuntimesByName(t *testing.T) {
	mockRS := new(MockRuntimeService)
	mockPC := new(MockPermissionChecker)
	svc := newTestService(mockRS, mockPC)
	mockLogger := new(MockLogger)

	t.Run("runtime not found", func(t *testing.T) {
		mockRS.On("GetRuntimeByName", "nonexistent").Return(nil, gorm.ErrRecordNotFound).Once()
		mockLogger.On("Infof", mock.Anything, mock.Anything).Once()

		result, err := svc.listRuntimesByName("nonexistent", mockLogger)
		assert.Nil(t, result)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
		mockLogger.AssertExpectations(t)
	})

	t.Run("database error", func(t *testing.T) {
		mockRS.On("GetRuntimeByName", "test").Return(nil, assert.AnError).Once()
		mockLogger.On("Infof", mock.Anything, mock.Anything).Once()

		result, err := svc.listRuntimesByName("test", mockLogger)
		assert.Nil(t, result)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
		mockLogger.AssertExpectations(t)
	})

	t.Run("success", func(t *testing.T) {
		runtimePO := &api.RuntimePO{
			Name:        "test-runtime",
			DisplayName: "Test Runtime",
			RuntimeType: "python",
			Author:      "test-user",
		}
		mockRS.On("GetRuntimeByName", "test-runtime").Return(runtimePO, nil).Once()
		mockLogger.On("Infof", mock.Anything, mock.Anything).Once()

		result, err := svc.listRuntimesByName("test-runtime", mockLogger)
		assert.NotNil(t, result)
		assert.NoError(t, err)
		assert.Len(t, result, 1)
		mockRS.AssertExpectations(t)
		mockLogger.AssertExpectations(t)
	})
}

func TestListRuntimesByType(t *testing.T) {
	mockRS := new(MockRuntimeService)
	mockPC := new(MockPermissionChecker)
	svc := newTestService(mockRS, mockPC)
	mockLogger := new(MockLogger)

	t.Run("database error", func(t *testing.T) {
		mockRS.On("GetRuntimes", "python").Return(nil, assert.AnError).Once()
		mockLogger.On("Infof", mock.Anything, mock.Anything).Once()

		result, err := svc.listRuntimesByType("python", mockLogger)
		assert.Nil(t, result)
		assert.Error(t, err)
		mockRS.AssertExpectations(t)
		mockLogger.AssertExpectations(t)
	})

	t.Run("success with empty result", func(t *testing.T) {
		emptyList := []*api.RuntimePO{}
		mockRS.On("GetRuntimes", "python").Return(emptyList, nil).Once()
		mockLogger.On("Infof", mock.Anything, mock.Anything).Once()

		result, err := svc.listRuntimesByType("python", mockLogger)
		assert.NotNil(t, result)
		assert.NoError(t, err)
		assert.Len(t, result, 0)
		mockRS.AssertExpectations(t)
		mockLogger.AssertExpectations(t)
	})

	t.Run("success with multiple results", func(t *testing.T) {
		runtimePOs := []*api.RuntimePO{
			{
				Name:        "runtime1",
				DisplayName: "Runtime 1",
				RuntimeType: "python",
				Author:      "user1",
			},
			{
				Name:        "runtime2",
				DisplayName: "Runtime 2",
				RuntimeType: "python",
				Author:      "user2",
			},
		}
		mockRS.On("GetRuntimes", "python").Return(runtimePOs, nil).Once()
		mockLogger.On("Infof", mock.Anything, mock.Anything).Once()

		result, err := svc.listRuntimesByType("python", mockLogger)
		assert.NotNil(t, result)
		assert.NoError(t, err)
		assert.Len(t, result, 2)
		mockRS.AssertExpectations(t)
		mockLogger.AssertExpectations(t)
	})
}
