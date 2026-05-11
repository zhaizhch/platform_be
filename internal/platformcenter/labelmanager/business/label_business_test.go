//go:build test

package business

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	labelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

// MockLabelTaskRepo 是 LabelTaskRepoInterface 的 mock 实现
type MockLabelTaskRepo struct {
	mock.Mock
}

func (m *MockLabelTaskRepo) Create(ctx context.Context, db *gorm.DB, task *labelapi.LabelTaskPO) error {
	args := m.Called(ctx, db, task)
	return args.Error(0)
}

func (m *MockLabelTaskRepo) Update(ctx context.Context, db *gorm.DB, task *labelapi.LabelTaskPO) error {
	args := m.Called(ctx, db, task)
	return args.Error(0)
}

func (m *MockLabelTaskRepo) Delete(ctx context.Context, db *gorm.DB, id types.UUID) error {
	args := m.Called(ctx, db, id)
	return args.Error(0)
}

func (m *MockLabelTaskRepo) Get(ctx context.Context, db *gorm.DB, id types.UUID) (*labelapi.LabelTaskPO, error) {
	args := m.Called(ctx, db, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*labelapi.LabelTaskPO), args.Error(1)
}

func (m *MockLabelTaskRepo) GetTaskBasicInfo(ctx context.Context, db *gorm.DB, id types.UUID) (*labelapi.LabelTaskPO, error) {
	args := m.Called(ctx, db, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*labelapi.LabelTaskPO), args.Error(1)
}

func (m *MockLabelTaskRepo) List(ctx context.Context, db *gorm.DB, params *labelapi.LabelTaskQueryParams) ([]*labelapi.LabelTaskPO, int64, error) {
	args := m.Called(ctx, db, params)
	return args.Get(0).([]*labelapi.LabelTaskPO), args.Get(1).(int64), args.Error(2)
}

// TestLogin_Success 测试认证成功场景
func TestLogin_Success(t *testing.T) {
	// 创建模拟的 LabelStudio 服务器
	mockLSServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/login/" && r.Method == http.MethodGet {
			// 返回登录页面和 CSRF token
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<html><input name="csrfmiddlewaretoken" value="test-csrf-token"/></html>`))
		} else if r.URL.Path == "/user/login/" && r.Method == http.MethodPost {
			// 返回登录成功，设置 session cookie
			http.SetCookie(w, &http.Cookie{
				Name:     "sessionid",
				Value:    "test-session-id-12345",
				Path:     "/",
				HttpOnly: true,
			})
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"success": true}`))
		} else {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockLSServer.Close()

	// 准备测试数据
	taskID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	password := base64.StdEncoding.EncodeToString([]byte("test-password"))

	task := &labelapi.LabelTaskPO{
		Status: int32(labelapi.LabelTaskStatusAvailable),
		LabelServiceConfig: labelapi.LabelServiceConfig{
			EndpointURL:  mockLSServer.URL,
			LSEmail:      "test@example.com",
			LSPassword:   password,
			LSInternalID: 123,
		},
	}

	// 创建 mock repo
	mockRepo := new(MockLabelTaskRepo)
	mockRepo.On("Get", mock.Anything, mock.Anything, taskID).Return(task, nil)

	// 创建 business 实例
	business := &labelTaskBusiness{
		labelTaskRepo: mockRepo,
	}

	// 执行测试
	ctx := context.Background()
	resp, err := business.Login(ctx, taskID)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, mockLSServer.URL, resp.EndpointUrl)
	assert.Contains(t, resp.SessionCookie, "sessionid=test-session-id-12345")
	assert.Contains(t, resp.SessionCookie, "Path=/")
	assert.Contains(t, resp.SessionCookie, "HttpOnly")
	assert.Equal(t, fmt.Sprintf("%s/projects/123/data", mockLSServer.URL), resp.RedirectUrl)
	assert.Equal(t, taskID.String(), resp.TaskId)

	// 验证 mock 调用
	mockRepo.AssertExpectations(t)
}

// TestLogin_TaskNotFound 测试任务不存在的场景
func TestLogin_TaskNotFound(t *testing.T) {
	taskID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")

	// 创建 mock repo，返回记录未找到错误
	mockRepo := new(MockLabelTaskRepo)
	mockRepo.On("Get", mock.Anything, mock.Anything, taskID).Return(nil, gorm.ErrRecordNotFound)

	// 创建 business 实例
	business := &labelTaskBusiness{
		labelTaskRepo: mockRepo,
	}

	// 执行测试
	ctx := context.Background()
	resp, err := business.Login(ctx, taskID)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "label task not found")

	// 验证 mock 调用
	mockRepo.AssertExpectations(t)
}

// TestLogin_TaskNotAvailable 测试任务状态不可用的场景
func TestLogin_TaskNotAvailable(t *testing.T) {
	taskID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")

	task := &labelapi.LabelTaskPO{
		Status: int32(labelapi.LabelTaskStatusStopped), // 已停止状态
	}

	// 创建 mock repo
	mockRepo := new(MockLabelTaskRepo)
	mockRepo.On("Get", mock.Anything, mock.Anything, taskID).Return(task, nil)

	// 创建 business 实例
	business := &labelTaskBusiness{
		labelTaskRepo: mockRepo,
	}

	// 执行测试
	ctx := context.Background()
	resp, err := business.Login(ctx, taskID)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "not available for annotation")
	assert.Contains(t, err.Error(), "STOPPED")

	// 验证 mock 调用
	mockRepo.AssertExpectations(t)
}

// TestLogin_IncompleteConfig 测试配置不完整的场景
func TestLogin_IncompleteConfig(t *testing.T) {
	taskID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")

	testCases := []struct {
		name          string
		config        labelapi.LabelServiceConfig
		expectedError string
	}{
		{
			name: "缺少 EndpointURL",
			config: labelapi.LabelServiceConfig{
				LSEmail:    "test@example.com",
				LSPassword: base64.StdEncoding.EncodeToString([]byte("password")),
			},
			expectedError: "configuration is incomplete",
		},
		{
			name: "缺少 LSPassword",
			config: labelapi.LabelServiceConfig{
				EndpointURL: "http://example.com",
				LSEmail:     "test@example.com",
			},
			expectedError: "configuration is incomplete",
		},
		{
			name: "缺少 LSEmail",
			config: labelapi.LabelServiceConfig{
				EndpointURL: "http://example.com",
				LSPassword:  base64.StdEncoding.EncodeToString([]byte("password")),
			},
			expectedError: "configuration is incomplete",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			task := &labelapi.LabelTaskPO{
				Status:             int32(labelapi.LabelTaskStatusAvailable),
				LabelServiceConfig: tc.config,
			}

			// 创建 mock repo
			mockRepo := new(MockLabelTaskRepo)
			mockRepo.On("Get", mock.Anything, mock.Anything, taskID).Return(task, nil)

			// 创建 business 实例
			business := &labelTaskBusiness{
				labelTaskRepo: mockRepo,
			}

			// 执行测试
			ctx := context.Background()
			resp, err := business.Login(ctx, taskID)

			// 验证结果
			assert.Error(t, err)
			assert.Nil(t, resp)
			assert.Contains(t, err.Error(), tc.expectedError)

			// 验证 mock 调用
			mockRepo.AssertExpectations(t)
		})
	}
}

// TestLogin_InvalidPassword 测试密码解码失败的场景
func TestLogin_InvalidPassword(t *testing.T) {
	taskID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")

	task := &labelapi.LabelTaskPO{
		Status: int32(labelapi.LabelTaskStatusAvailable),
		LabelServiceConfig: labelapi.LabelServiceConfig{
			EndpointURL:  "http://example.com",
			LSEmail:      "test@example.com",
			LSPassword:   "invalid-base64!!!", // 无效的 base64 编码
			LSInternalID: 123,
		},
	}

	// 创建 mock repo
	mockRepo := new(MockLabelTaskRepo)
	mockRepo.On("Get", mock.Anything, mock.Anything, taskID).Return(task, nil)

	// 创建 business 实例
	business := &labelTaskBusiness{
		labelTaskRepo: mockRepo,
	}

	// 执行测试
	ctx := context.Background()
	resp, err := business.Login(ctx, taskID)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to decode credentials")

	// 验证 mock 调用
	mockRepo.AssertExpectations(t)
}

// TestLogin_LoginFailed 测试 LabelStudio 登录失败的场景
func TestLogin_LoginFailed(t *testing.T) {
	// 创建模拟的 LabelStudio 服务器，返回登录失败
	mockLSServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/login/" && r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<html><input name="csrfmiddlewaretoken" value="test-csrf-token"/></html>`))
		} else if r.URL.Path == "/user/login/" && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "Invalid credentials"}`))
		} else {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockLSServer.Close()

	taskID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	password := base64.StdEncoding.EncodeToString([]byte("wrong-password"))

	task := &labelapi.LabelTaskPO{
		Status: int32(labelapi.LabelTaskStatusAvailable),
		LabelServiceConfig: labelapi.LabelServiceConfig{
			EndpointURL:  mockLSServer.URL,
			LSEmail:      "test@example.com",
			LSPassword:   password,
			LSInternalID: 123,
		},
	}

	// 创建 mock repo
	mockRepo := new(MockLabelTaskRepo)
	mockRepo.On("Get", mock.Anything, mock.Anything, taskID).Return(task, nil)

	// 创建 business 实例
	business := &labelTaskBusiness{
		labelTaskRepo: mockRepo,
	}

	// 执行测试
	ctx := context.Background()
	resp, err := business.Login(ctx, taskID)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to authenticate with label studio")

	// 验证 mock 调用
	mockRepo.AssertExpectations(t)
}

// TestLogin_NoSessionCookie 测试响应中没有 session cookie 的场景
func TestLogin_NoSessionCookie(t *testing.T) {
	// 创建模拟的 LabelStudio 服务器，返回成功但不设置 cookie
	mockLSServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/login/" && r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<html><input name="csrfmiddlewaretoken" value="test-csrf-token"/></html>`))
		} else if r.URL.Path == "/user/login/" && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"success": true}`)) // 没有设置 cookie
		} else {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockLSServer.Close()

	taskID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	password := base64.StdEncoding.EncodeToString([]byte("test-password"))

	task := &labelapi.LabelTaskPO{
		Status: int32(labelapi.LabelTaskStatusAvailable),
		LabelServiceConfig: labelapi.LabelServiceConfig{
			EndpointURL:  mockLSServer.URL,
			LSEmail:      "test@example.com",
			LSPassword:   password,
			LSInternalID: 123,
		},
	}

	// 创建 mock repo
	mockRepo := new(MockLabelTaskRepo)
	mockRepo.On("Get", mock.Anything, mock.Anything, taskID).Return(task, nil)

	// 创建 business 实例
	business := &labelTaskBusiness{
		labelTaskRepo: mockRepo,
	}

	// 执行测试
	ctx := context.Background()
	resp, err := business.Login(ctx, taskID)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "session cookie not found")

	// 验证 mock 调用
	mockRepo.AssertExpectations(t)
}
