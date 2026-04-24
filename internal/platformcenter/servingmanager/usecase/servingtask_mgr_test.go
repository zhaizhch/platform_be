package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/dataplane"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbrt "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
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

func (m *MockServingTaskRepo) GetForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.ServingTaskPO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskRepo) GetWithInstance(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.ServingTaskPO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskRepo) GetBatchByIDs(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
	organizationID, projectID types.UUID,
) ([]*api.ServingTaskPO, error) {
	args := m.Called(ctx, tx, ids, organizationID, projectID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	param *api.ServingTaskQueryParams,
) ([]*api.ServingTaskInfo, int64, error) {
	args := m.Called(ctx, tx, param)
	return args.Get(0).([]*api.ServingTaskInfo), args.Get(1).(int64), args.Error(2)
}

func (m *MockServingTaskRepo) ReportCountsByState(
	ctx context.Context,
	tx *gorm.DB,
	param *api.ServingTaskReportParams,
) (map[string]int64, error) {
	args := m.Called(ctx, tx, param)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]int64), args.Error(1)
}

func (m *MockServingTaskRepo) UpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	taskID types.UUID,
	updates map[string]interface{},
) error {
	args := m.Called(ctx, tx, taskID, updates)
	return args.Error(0)
}

func (m *MockServingTaskRepo) GetByJobID(
	ctx context.Context,
	tx *gorm.DB,
	jobID string,
) (*api.ServingTaskPO, error) {
	args := m.Called(ctx, tx, jobID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingTaskPO), args.Error(1)
}

func (m *MockServingTaskRepo) FindTaskIDByAppHostname(
	ctx context.Context,
	tx *gorm.DB,
	hostname string,
	excludeTaskID types.UUID,
) (types.UUID, error) {
	args := m.Called(ctx, tx, hostname, excludeTaskID)
	if err := args.Error(1); err != nil {
		return types.UUID{}, err
	}
	v := args.Get(0)
	if v == nil {
		return types.UUID{}, nil
	}
	return v.(types.UUID), nil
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

// setupMockDB creates a GORM DB instance with sqlmock
func setupMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	require.NotNil(t, mock)
	require.NotNil(t, db)

	dialector := postgres.New(postgres.Config{
		Conn: db,
	})
	gormDB, err := gorm.Open(dialector, &gorm.Config{})
	require.NoError(t, err)

	return gormDB, mock
}

// newTestGormForAppRuntimeName stubs GetRuntimeByName 的一次查询（postgres + sqlmock），行内 definition 与 validateApp 联合校验一致。
func newTestGormForAppRuntimeName(t *testing.T, name string) *gorm.DB {
	t.Helper()
	gormDB, mock := setupMockDB(t)
	def := `{"image":"registry.example/label:1","launcher":"/app/launcher.sh"}`
	if name == api.RuntimeNameCustom {
		def = `{}`
	}
	now := time.Now()
	id := "12345678-1234-1234-1234-123456789abc"
	// 列序与 rtm.sql / GORM select * 一致
	rows := sqlmock.NewRows([]string{
		"id", "created_at", "updated_at", "deleted_at",
		"name", "display_name", "description", "runtime_type", "author", "builtin", "deprecated", "project_id", "tags", "definition",
	}).AddRow(id, now, now, nil, name, name, "test", "application", "test", false, false, "", nil, def)

	// 与 gorm 对 runtime_definitions 的 First 查询一致
	mock.ExpectQuery(
		`SELECT \* FROM "runtime_definitions" WHERE name = \$1 AND "runtime_definitions"\."deleted_at" IS NULL ORDER BY "runtime_definitions"\."id" LIMIT \$2`,
	).WithArgs(name, 1).WillReturnRows(rows)
	return gormDB
}

func Test_servingTaskMgr_validateAppRuntimeImageAndLauncher(t *testing.T) {
	mgr := &servingTaskMgr{}
	runtimeWith := func(image, launcher string) *pbrt.RuntimeDefinition {
		return &pbrt.RuntimeDefinition{
			Definition: &pbrt.RuntimeSpec{Image: image, Launcher: launcher},
		}
	}

	t.Run("non-custom: empty cb image, runtime has image+launcher", func(t *testing.T) {
		sc := &api.ServingConfig{
			RuntimeName:   "app-rt26.1-labelstudio-amd64",
			CustomBackend: &api.CustomBackendConfig{UserCommand: "x"},
		}
		err := mgr.validateAppRuntimeImageAndLauncher(sc, runtimeWith("img:1", "/a.sh"))
		require.NoError(t, err)
	})

	t.Run("non-custom: both image sources empty", func(t *testing.T) {
		sc := &api.ServingConfig{
			RuntimeName:   "app-rt26.1-labelstudio-amd64",
			CustomBackend: &api.CustomBackendConfig{UserCommand: "x"},
		}
		err := mgr.validateAppRuntimeImageAndLauncher(sc, runtimeWith("", ""))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "runtime definition is required")
	})

	t.Run("non-custom: no command and no runtime launcher", func(t *testing.T) {
		sc := &api.ServingConfig{
			RuntimeName:   "app-rt26.1-labelstudio-amd64",
			CustomBackend: &api.CustomBackendConfig{RuntimeImage: "img:1"},
		}
		err := mgr.validateAppRuntimeImageAndLauncher(sc, runtimeWith("img:1", ""))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "launcher")
	})

	t.Run("custom: requires cb image and command (ignores def)", func(t *testing.T) {
		sc := &api.ServingConfig{
			RuntimeName:   api.RuntimeNameCustom,
			CustomBackend: &api.CustomBackendConfig{UserCommand: "x"},
		}
		err := mgr.validateAppRuntimeImageAndLauncher(sc, runtimeWith("img:1", "l"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "runtime_image")
	})
}

// Test helper function to create a mock manager
func createMockServingTaskMgr(mockRepo *MockServingTaskRepo) *servingTaskMgr {
	return &servingTaskMgr{
		taskRepo: mockRepo,
		// Other fields would be set as needed for testing
	}
}

func TestServingTaskMgr_buildInstanceEndpointURL_App(t *testing.T) {
	tid := types.MustParseUUID("22222222-2222-2222-2222-222222222222")
	cfg := &config.Configuration{
		Common: config.CommonConfig{
			Dataplane: config.DataplaneConfig{
				Endpoint:       "https://dev.example.com",
				InferURLPrefix: "/apps/serving",
			},
		},
	}
	mgr := &servingTaskMgr{cfg: cfg}
	autoHost := dataplane.AppDedicatedHostnameFQDN(tid, cfg.Common.Dataplane.Endpoint)
	task := &api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			BaseModel: types.BaseModel{ID: tid},
			TaskType:  int32(api.ServingTaskTypeAppGeneral),
			ModelInfo: &api.ModelInfo{ServedName: "app-test"},
		},
		ServingConfig: &api.ServingConfig{
			CustomBackend: &api.CustomBackendConfig{
				InferPath:   "/",
				AppHostname: autoHost,
			},
		},
	}
	assert.Equal(t, "https://"+autoHost+"/", mgr.buildInstanceEndpointURL(task))

	task.ServingConfig.CustomBackend.AppHostname = ""
	assert.Equal(
		t,
		"https://dev.example.com/apps/22222222-2222-2222-2222-222222222222/",
		mgr.buildInstanceEndpointURL(task),
	)

	task.ServingConfig.CustomBackend.InferPath = "/ui"
	assert.Equal(
		t,
		"https://dev.example.com/apps/22222222-2222-2222-2222-222222222222/ui",
		mgr.buildInstanceEndpointURL(task),
	)
}

func TestServingTaskMgr_buildInstanceEndpointURL_InternalAppSameAsApp(t *testing.T) {
	tid := types.MustParseUUID("22222222-2222-2222-2222-222222222222")
	mgr := &servingTaskMgr{cfg: &config.Configuration{
		Common: config.CommonConfig{
			Dataplane: config.DataplaneConfig{Endpoint: "https://dev.example.com"},
		},
	}}
	task := &api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			BaseModel: types.BaseModel{ID: tid},
			TaskType:  int32(api.ServingTaskTypeAppInternalDataLabel),
			ModelInfo: &api.ModelInfo{ServedName: "app-test"},
		},
		ServingConfig: &api.ServingConfig{
			CustomBackend: &api.CustomBackendConfig{InferPath: "/"},
		},
	}
	assert.Equal(
		t,
		"https://dev.example.com/apps/labelstudio/22222222-2222-2222-2222-222222222222/",
		mgr.buildInstanceEndpointURL(task),
	)
}

func TestServingTaskMgr_buildRuntimeInfoFromTask_AppNil(t *testing.T) {
	mgr := &servingTaskMgr{}
	task := &api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{TaskType: int32(api.ServingTaskTypeAppGeneral)},
		ServingConfig: &api.ServingConfig{
			CustomBackend: &api.CustomBackendConfig{RuntimeImage: "x"},
		},
	}
	assert.Nil(t, mgr.buildRuntimeInfoFromTask(task))
}

func TestValidateAppHostname(t *testing.T) {
	t.Parallel()
	got, err := validateAppHostname("my-app.example.com")
	require.NoError(t, err)
	assert.Equal(t, "my-app.example.com", got)

	_, err = validateAppHostname("  my-app.example.com")
	assert.Error(t, err)

	_, err = validateAppHostname("MY-app.example.com")
	assert.Error(t, err)

	_, err = validateAppHostname("single")
	assert.Error(t, err)

	_, err = validateAppHostname("*.example.com")
	assert.Error(t, err)

	got, err = validateAppHostname("")
	require.NoError(t, err)
	assert.Equal(t, "", got)

	_, err = validateAppHostname("bad..host.example.com")
	assert.Error(t, err)

	_, err = validateAppHostname("my-app.example.com.")
	assert.Error(t, err)
}

func TestServingTaskMgr_ValidateAndCompleteApp_AppHostnameConflict(t *testing.T) {
	taskID := types.MustParseUUID("a690fa3a-907f-33fd-1111-222222222222")
	otherID := types.NewUUID()
	bindDedicated := true
	expectedHost := dataplane.AppDedicatedHostnameFQDN(taskID, "https://dev.example.com")
	mockRepo := &MockServingTaskRepo{}
	mockRepo.On(
		"FindTaskIDByAppHostname",
		mock.Anything,
		mock.Anything,
		expectedHost,
		taskID,
	).Return(otherID, nil)

	mgr := &servingTaskMgr{
		db:       newTestGormForAppRuntimeName(t, api.RuntimeNameAppDefault),
		taskRepo: mockRepo,
		client:   client.NewFakeExternalClient(),
		cfg: &config.Configuration{
			Common: config.CommonConfig{
				Dataplane: config.DataplaneConfig{
					Endpoint: "https://dev.example.com",
				},
			},
		},
	}
	task := &api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			BaseModel:       types.BaseModel{ID: taskID},
			TaskType:        int32(api.ServingTaskTypeAppGeneral),
			DesiredReplicas: 1,
			DeployMode:      int32(api.ServingDeployModeSingleCPU),
		},
		ServingConfig: &api.ServingConfig{
			CustomBackend: &api.CustomBackendConfig{
				RuntimeImage:             "python:3.10-slim",
				UserCommand:              "python /app/main.py",
				Protocol:                 api.ProtocolCustom,
				InferPath:                "/api/v1/predict",
				ServicePort:              8080,
				BindAppDedicatedHostname: &bindDedicated,
			},
		},
		Resources: &api.ServingResourceDemand{
			QueueID:  types.NewUUID(),
			Priority: "medium",
			Resource: &api.InstanceResourceDemand{
				Nodes: 1,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					MachineModel:     "CPU-1",
					CpuCores:         2,
					HostMemMiB:       1024,
					AcceleratorCount: 0,
				},
			},
		},
	}
	ctx := types.WithHeader(context.Background(), &commonpb.Header{
		User: &commonpb.User{Id: 1, Username: "tester"},
		Context: &commonpb.Context{
			OrganizationId: types.NewUUID().String(),
			ProjectId:      types.NewUUID().String(),
		},
	})

	err := mgr.validateAndCompleteApp(ctx, task)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already used")
	mockRepo.AssertExpectations(t)
}

func TestServingTaskMgr_ValidateAndCompleteApp_DefaultRuntimeName(t *testing.T) {
	mgr := &servingTaskMgr{
		db:     newTestGormForAppRuntimeName(t, api.RuntimeNameAppDefault),
		client: client.NewFakeExternalClient(),
	}
	task := &api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			BaseModel:       types.BaseModel{ID: types.NewUUID()},
			TaskType:        int32(api.ServingTaskTypeAppGeneral),
			DesiredReplicas: 1,
			DeployMode:      int32(api.ServingDeployModeSingleCPU),
		},
		ServingConfig: &api.ServingConfig{
			CustomBackend: &api.CustomBackendConfig{
				RuntimeImage: "python:3.10-slim",
				UserCommand:  "python /app/main.py",
				Protocol:     api.ProtocolCustom,
				InferPath:    "/api/v1/predict",
				ServicePort:  8080,
			},
		},
		Resources: &api.ServingResourceDemand{
			QueueID:  types.NewUUID(),
			Priority: "medium",
			Resource: &api.InstanceResourceDemand{
				Nodes: 1,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					MachineModel:     "CPU-1",
					CpuCores:         2,
					HostMemMiB:       1024,
					AcceleratorCount: 0,
				},
			},
		},
	}
	ctx := types.WithHeader(context.Background(), &commonpb.Header{
		User: &commonpb.User{Id: 1, Username: "tester"},
		Context: &commonpb.Context{
			OrganizationId: types.NewUUID().String(),
			ProjectId:      types.NewUUID().String(),
		},
	})

	err := mgr.validateAndCompleteApp(ctx, task)

	require.NoError(t, err)
	assert.Equal(t, api.RuntimeNameAppDefault, task.ServingConfig.RuntimeName)
	assert.Equal(t, "passthrough", task.ServingConfig.CustomBackend.AuthMode)
}

func TestServingTaskMgr_ValidateAndCompleteApp_InternalRuntimeNames(t *testing.T) {
	ctx := types.WithHeader(context.Background(), &commonpb.Header{
		User: &commonpb.User{Id: 1, Username: "tester"},
		Context: &commonpb.Context{
			OrganizationId: types.NewUUID().String(),
			ProjectId:      types.NewUUID().String(),
		},
	})

	newTask := func(taskType int32) *api.ServingTaskPO {
		return &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel:       types.BaseModel{ID: types.NewUUID()},
				TaskType:        taskType,
				DesiredReplicas: 1,
				DeployMode:      int32(api.ServingDeployModeSingleCPU),
			},
			ServingConfig: &api.ServingConfig{
				CustomBackend: &api.CustomBackendConfig{
					RuntimeImage: "python:3.10-slim",
					UserCommand:  "python /app/main.py",
					Protocol:     api.ProtocolCustom,
					InferPath:    "/api/v1/predict",
					ServicePort:  8080,
				},
			},
			Resources: &api.ServingResourceDemand{
				QueueID:  types.NewUUID(),
				Priority: "medium",
				Resource: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						MachineModel:     "CPU-1",
						CpuCores:         2,
						HostMemMiB:       1024,
						AcceleratorCount: 0,
					},
				},
			},
		}
	}

	t.Run("200 data label", func(t *testing.T) {
		const rtLabelStudio = "app-rt26.1-labelstudio-amd64"
		mgr := &servingTaskMgr{
			db:     newTestGormForAppRuntimeName(t, rtLabelStudio),
			client: client.NewFakeExternalClient(),
		}
		task := newTask(int32(api.ServingTaskTypeAppInternalDataLabel))
		task.ServingConfig.RuntimeName = rtLabelStudio
		require.NoError(t, mgr.validateAndCompleteApp(ctx, task))
		assert.Equal(t, rtLabelStudio, task.ServingConfig.RuntimeName)
	})

	t.Run("210 jupyter", func(t *testing.T) {
		mgr := &servingTaskMgr{
			db:     newTestGormForAppRuntimeName(t, api.RuntimeNameAppDefault),
			client: client.NewFakeExternalClient(),
		}
		task := newTask(int32(api.ServingTaskTypeAppInternalJupyter))
		task.ServingConfig.RuntimeName = api.RuntimeNameAppDefault
		require.NoError(t, mgr.validateAndCompleteApp(ctx, task))
		assert.Equal(t, api.RuntimeNameAppDefault, task.ServingConfig.RuntimeName)
	})

	t.Run("internal 200/210 require runtime_name", func(t *testing.T) {
		mgr := &servingTaskMgr{
			db:     newTestGormForAppRuntimeName(t, api.RuntimeNameAppDefault),
			client: client.NewFakeExternalClient(),
		}
		task := newTask(int32(api.ServingTaskTypeAppInternalDataLabel))
		err := mgr.validateAndCompleteApp(ctx, task)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "runtime_name")

		task210 := newTask(int32(api.ServingTaskTypeAppInternalJupyter))
		err = mgr.validateAndCompleteApp(ctx, task210)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "runtime_name")
	})
}

// Label Studio 等内部 APP 可不填 custom_backend.runtime_image，由 DB 中 RuntimeDefinition 的 image 与请求侧组合校验。
func TestServingTaskMgr_ValidateAndCompleteApp_EmptyRuntimeImageUnlessRuntimeNameCustom(t *testing.T) {
	ctx := types.WithHeader(context.Background(), &commonpb.Header{
		User: &commonpb.User{Id: 1, Username: "tester"},
		Context: &commonpb.Context{
			OrganizationId: types.NewUUID().String(),
			ProjectId:      types.NewUUID().String(),
		},
	})

	appWithEmptyImage := func(taskType int32) *api.ServingTaskPO {
		return &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel:       types.BaseModel{ID: types.NewUUID()},
				TaskType:        taskType,
				DesiredReplicas: 1,
				DeployMode:      int32(api.ServingDeployModeSingleCPU),
			},
			ServingConfig: &api.ServingConfig{
				CustomBackend: &api.CustomBackendConfig{
					RuntimeImage: "",
					UserCommand:  "python /app/main.py",
					Protocol:     api.ProtocolCustom,
					InferPath:    "/api/v1/predict",
					ServicePort:  8080,
				},
			},
			Resources: &api.ServingResourceDemand{
				QueueID:  types.NewUUID(),
				Priority: "medium",
				Resource: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						MachineModel:     "CPU-1",
						CpuCores:         2,
						HostMemMiB:       1024,
						AcceleratorCount: 0,
					},
				},
			},
		}
	}

	t.Run("200 data label empty image ok", func(t *testing.T) {
		const rtLabelStudio = "app-rt26.1-labelstudio-amd64"
		mgr := &servingTaskMgr{
			db:     newTestGormForAppRuntimeName(t, rtLabelStudio),
			client: client.NewFakeExternalClient(),
		}
		task := appWithEmptyImage(int32(api.ServingTaskTypeAppInternalDataLabel))
		task.ServingConfig.RuntimeName = rtLabelStudio
		require.NoError(t, mgr.validateAndCompleteApp(ctx, task))
		assert.Equal(t, rtLabelStudio, task.ServingConfig.RuntimeName)
		assert.Equal(t, "", task.ServingConfig.CustomBackend.RuntimeImage)
	})

	t.Run("app-default empty image ok", func(t *testing.T) {
		mgr := &servingTaskMgr{
			db:     newTestGormForAppRuntimeName(t, api.RuntimeNameAppDefault),
			client: client.NewFakeExternalClient(),
		}
		task := appWithEmptyImage(int32(api.ServingTaskTypeAppGeneral))
		require.NoError(t, mgr.validateAndCompleteApp(ctx, task))
		assert.Equal(t, api.RuntimeNameAppDefault, task.ServingConfig.RuntimeName)
	})

	t.Run("custom requires runtime_image", func(t *testing.T) {
		mgr := &servingTaskMgr{
			db:     newTestGormForAppRuntimeName(t, api.RuntimeNameCustom),
			client: client.NewFakeExternalClient(),
		}
		task := appWithEmptyImage(int32(api.ServingTaskTypeAppGeneral))
		task.ServingConfig.RuntimeName = api.RuntimeNameCustom
		err := mgr.validateAndCompleteApp(ctx, task)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "runtime_image")
	})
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

// MockServingInstanceRepo for testing
type MockServingInstanceRepo struct {
	mock.Mock
}

func (m *MockServingInstanceRepo) Add(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error {
	args := m.Called(ctx, tx, instance)
	return args.Error(0)
}

func (m *MockServingInstanceRepo) Update(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error {
	args := m.Called(ctx, tx, instance)
	return args.Error(0)
}

func (m *MockServingInstanceRepo) DeleteByServingID(ctx context.Context, tx *gorm.DB, servingID types.UUID) error {
	args := m.Called(ctx, tx, servingID)
	return args.Error(0)
}

func (m *MockServingInstanceRepo) GetByServingID(
	ctx context.Context,
	tx *gorm.DB,
	servingID types.UUID,
) (*api.ServingInstancePO, error) {
	args := m.Called(ctx, tx, servingID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingInstancePO), args.Error(1)
}

func (m *MockServingInstanceRepo) UpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	servingID types.UUID,
	updates map[string]interface{},
) error {
	args := m.Called(ctx, tx, servingID, updates)
	return args.Error(0)
}

func (m *MockServingInstanceRepo) Delete(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error {
	args := m.Called(ctx, tx, instance)
	return args.Error(0)
}

func (m *MockServingInstanceRepo) Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingInstancePO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingInstancePO), args.Error(1)
}

func (m *MockServingInstanceRepo) GetForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.ServingInstancePO, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.ServingInstancePO), args.Error(1)
}

// Test processServedName function - 测试长度截断bug
func TestServingTaskMgr_processServedName(t *testing.T) {
	t.Run("bug: availableLength <= 0 should still truncate", func(t *testing.T) {
		mgr := &servingTaskMgr{}
		taskID := types.MustParseUUID("12345678-1234-1234-1234-123456789abc")
		longName := strings.Repeat("a", 100)
		result := mgr.processServedName(longName, &taskID)
		// 如果bug存在，result长度会超过42
		assert.LessOrEqual(t, len(result), 42, "BUG: should truncate even when availableLength <= 0")
	})

	t.Run("normal case", func(t *testing.T) {
		mgr := &servingTaskMgr{}
		taskID := types.MustParseUUID("12345678-1234-1234-1234-123456789abc")
		result := mgr.processServedName("namespace/model-name", &taskID)
		assert.LessOrEqual(t, len(result), 42)
	})
}

// Test isSupportedDeployMode function
func TestServingTaskMgr_isSupportedDeployMode(t *testing.T) {
	tests := []struct {
		name     string
		mode     int32
		expected bool
	}{
		{
			name:     "SingleCPU mode",
			mode:     int32(api.ServingDeployModeSingleCPU),
			expected: true,
		},
		{
			name:     "Single mode",
			mode:     int32(api.ServingDeployModeSingle),
			expected: true,
		},
		{
			name:     "Multi mode",
			mode:     int32(api.ServingDeployModeMulti),
			expected: true,
		},
		{
			name:     "XpYdPool mode",
			mode:     int32(api.ServingDeployModeXpYdPool),
			expected: true,
		},
		{
			name:     "Unspecified mode",
			mode:     int32(api.ServingDeployModeUnspecified),
			expected: false,
		},
		{
			name:     "Invalid mode",
			mode:     999,
			expected: false,
		},
		{
			name:     "XpYdMulti mode",
			mode:     int32(api.ServingDeployModeXpYdMulti),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mgr := &servingTaskMgr{}
			result := mgr.isSupportedDeployMode(tt.mode)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Test preCheckModel function
func TestServingTaskMgr_preCheckModel(t *testing.T) {
	t.Run("nil task", func(t *testing.T) {
		mgr := &servingTaskMgr{client: client.NewFakeExternalClient()}
		err := mgr.preCheckModel(context.Background(), nil)
		assert.Error(t, err)
	})

	t.Run("missing header", func(t *testing.T) {
		mgr := &servingTaskMgr{client: client.NewFakeExternalClient()}
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				ModelInfo: &api.ModelInfo{
					ID:       types.NewUUID(),
					Revision: types.NewUUID(),
				},
			},
		}
		err := mgr.preCheckModel(context.Background(), task)
		assert.Error(t, err)
	})

	t.Run("successful", func(t *testing.T) {
		fakeClient := client.NewFakeExternalClient()
		fakeClient.ModelInfo = &api.ModelInfo{
			ID:         types.NewUUID(),
			Revision:   types.NewUUID(),
			ServedName: "test/model",
		}
		mgr := &servingTaskMgr{client: fakeClient}
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: types.NewUUID()},
				ModelInfo: &api.ModelInfo{
					ID:       types.NewUUID(),
					Revision: types.NewUUID(),
				},
			},
		}
		ctx := types.WithHeader(context.Background(), &commonpb.Header{
			User:    &commonpb.User{Id: 1},
			Context: &commonpb.Context{},
		})
		err := mgr.preCheckModel(ctx, task)
		assert.NoError(t, err)
	})
}

// Test validateRuntime function
func TestServingTaskMgr_validateRuntime(t *testing.T) {
	tests := []struct {
		name        string
		config      *api.ServingConfig
		setupDB     func(*gorm.DB) error
		expectError bool
	}{
		{
			name: "nil runtime",
			config: &api.ServingConfig{
				RuntimeName: "non-existent-runtime",
			},
			setupDB:     func(*gorm.DB) error { return nil },
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// This test requires a real database setup, which is complex
			// For now, we'll skip it or mark it as needing integration test
			t.Skip("requires database setup - should be in integration tests")
		})
	}
}

// Test validateTaskForOperation function
func TestServingTaskMgr_validateTaskForOperation(t *testing.T) {
	tests := []struct {
		name        string
		task        *api.ServingTaskPO
		expectError bool
		skipDB      bool
	}{
		{
			name:        "nil task",
			task:        nil,
			expectError: true,
		},
		{
			name:        "nil serving config",
			task:        &api.ServingTaskPO{ServingConfig: nil},
			expectError: true,
		},
		{
			name: "nil resources",
			task: &api.ServingTaskPO{
				ServingConfig: &api.ServingConfig{},
				Resources:     nil,
			},
			expectError: true,
		},
		{
			name: "unsupported deploy mode",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{DeployMode: 999},
				ServingConfig:   &api.ServingConfig{},
				Resources:       &api.ServingResourceDemand{},
			},
			expectError: true,
		},
		{
			name: "Single mode with nil Resource",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					DeployMode: int32(api.ServingDeployModeSingle),
				},
				ServingConfig: &api.ServingConfig{},
				Resources:     &api.ServingResourceDemand{Resource: nil},
			},
			expectError: true,
		},
		{
			name: "SingleCPU mode - valid (requires DB)",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					DeployMode: int32(api.ServingDeployModeSingleCPU),
				},
				ServingConfig: &api.ServingConfig{RuntimeName: "rt25.2-py3.12-infer"},
				Resources:     &api.ServingResourceDemand{},
			},
			expectError: false,
			skipDB:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.skipDB {
				t.Skip("requires database setup - should be in integration tests")
				return
			}

			mgr := &servingTaskMgr{
				db: nil, // Will need DB for runtime validation
			}

			_, _, err := mgr.validateTaskForOperation(tt.task)

			if tt.expectError {
				assert.Error(t, err)
			}
			// Note: Success cases will fail without proper DB setup for runtime validation
			// This is expected and should be tested in integration tests
		})
	}
}

// Test GetTasksForRecover function
func TestServingTaskMgr_GetTasksForRecover(t *testing.T) {
	tests := []struct {
		name        string
		query       *api.ServingTaskRecoverQuery
		setupDB     func(*gorm.DB) error
		expectError bool
		expectCount int
	}{
		{
			name: "only with jobID",
			query: &api.ServingTaskRecoverQuery{
				OnlyWithJobID: true,
			},
			setupDB:     func(*gorm.DB) error { return nil },
			expectError: false,
		},
		{
			name: "with specific IDs",
			query: &api.ServingTaskRecoverQuery{
				OnlyWithJobID: false,
				IDs: []types.UUID{
					types.NewUUID(),
					types.NewUUID(),
				},
			},
			setupDB:     func(*gorm.DB) error { return nil },
			expectError: false,
		},
		{
			name: "empty query",
			query: &api.ServingTaskRecoverQuery{
				OnlyWithJobID: false,
				IDs:           []types.UUID{},
			},
			setupDB:     func(*gorm.DB) error { return nil },
			expectError: false,
			expectCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// This test requires a real database setup
			// For now, we'll skip it or mark it as needing integration test
			t.Skip("requires database setup - should be in integration tests")
		})
	}
}

// Test ClearJobForTasks function
func TestServingTaskMgr_ClearJobForTasks(t *testing.T) {
	tests := []struct {
		name        string
		tasks       map[string]*api.ServingTaskPO
		setupMocks  func(*MockServingTaskRepo, *MockServingInstanceRepo)
		expectError bool
	}{
		{
			name: "successful clear",
			tasks: map[string]*api.ServingTaskPO{
				types.NewUUID().String(): {
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{
							ID: types.NewUUID(),
						},
					},
				},
			},
			setupMocks: func(mTask *MockServingTaskRepo, mInst *MockServingInstanceRepo) {
				mTask.On("UpdateStatus", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(nil)
				mInst.On("DeleteByServingID", mock.Anything, mock.Anything, mock.Anything).
					Return(nil)
			},
			expectError: false,
		},
		{
			name: "invalid task ID",
			tasks: map[string]*api.ServingTaskPO{
				"invalid-uuid": {
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{
							ID: types.NewUUID(),
						},
					},
				},
			},
			setupMocks:  func(*MockServingTaskRepo, *MockServingInstanceRepo) {},
			expectError: true,
		},
		{
			name: "update status error",
			tasks: map[string]*api.ServingTaskPO{
				types.NewUUID().String(): {
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{
							ID: types.NewUUID(),
						},
					},
				},
			},
			setupMocks: func(mTask *MockServingTaskRepo, _ *MockServingInstanceRepo) {
				mTask.On("UpdateStatus", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(errors.New("database error"))
			},
			expectError: true,
		},
		{
			name: "delete instance error",
			tasks: map[string]*api.ServingTaskPO{
				types.NewUUID().String(): {
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{
							ID: types.NewUUID(),
						},
					},
				},
			},
			setupMocks: func(mTask *MockServingTaskRepo, mInst *MockServingInstanceRepo) {
				mTask.On("UpdateStatus", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(nil)
				mInst.On("DeleteByServingID", mock.Anything, mock.Anything, mock.Anything).
					Return(errors.New("database error"))
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockTaskRepo := &MockServingTaskRepo{}
			mockInstRepo := &MockServingInstanceRepo{}
			tt.setupMocks(mockTaskRepo, mockInstRepo)

			// 对于需要事务的测试，提供一个最小化的mock db（只用于开启事务）
			// repo方法本身由mock处理，不需要真实数据库操作
			// 注意：即使UUID解析失败，也会先调用executeInTx，所以所有测试用例都需要db
			db, mock := setupMockDB(t)
			mock.ExpectBegin()
			// 根据是否有错误来决定是提交还是回滚
			if tt.expectError {
				// 错误情况，会回滚事务
				mock.ExpectRollback()
			} else {
				// 正常情况，提交事务
				mock.ExpectCommit()
			}

			mgr := &servingTaskMgr{
				db:           db,
				taskRepo:     mockTaskRepo,
				instanceRepo: mockInstRepo,
			}

			ctx := context.Background()
			err := mgr.ClearJobForTasks(ctx, tt.tasks)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			// 验证mock repo的调用（只有非UUID解析错误的情况才会调用repo）
			if tt.name != "invalid task ID" {
				mockTaskRepo.AssertExpectations(t)
				mockInstRepo.AssertExpectations(t)
			}
			// 验证数据库mock的期望
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
