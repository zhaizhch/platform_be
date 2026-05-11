//go:build test

package business

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTestConfigForUtils 设置测试配置
func setupTestConfigForUtils(t *testing.T) {
	t.Helper()
	cfg := config.GetConfig()
	cfg.Common.SharefsRoot = "/public"
	cfg.Common.SharefsMethod = "hostpath"
}

// TestGenerateModelImportTicketTitle 验证模型导入工单标题格式（包含日期）
func TestGenerateModelImportTicketTitle(t *testing.T) {
	// 保存原始的时间函数，测试结束后恢复
	originalNowForTicket := nowForTicket
	defer func() {
		nowForTicket = originalNowForTicket
	}()

	tests := []struct {
		name         string
		modelName    string
		revisionName string
		mockTime     time.Time
		want         string
	}{
		{
			name:         "normal case",
			modelName:    "testmodel",
			revisionName: "v1",
			mockTime:     time.Date(2025, 11, 24, 10, 0, 0, 0, time.UTC),
			want:         "模型导入工单-testmodel-v1-20251124",
		},
		{
			name:         "model and revision with dash and underscore",
			modelName:    "my-model_01",
			revisionName: "ver-2_0",
			mockTime:     time.Date(2025, 1, 1, 8, 30, 0, 0, time.UTC),
			want:         "模型导入工单-my-model_01-ver-2_0-20250101",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 为当前子测试注入固定时间
			nowForTicket = func() time.Time {
				return tt.mockTime
			}

			got := GenerateModelImportTicketTitle(tt.modelName, tt.revisionName)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestProcessPagingParams_ReturnsAllWhenNil 测试当 paging 为 nil 时返回全部数据
func TestProcessPagingParams_ReturnsAllWhenNil(t *testing.T) {
	b := &modelBusiness{}
	page, size, sort, order := b.processPagingParams(nil)

	// 当 paging 为 nil 时，应该返回全部数据（pageSize=-1）
	assert.Equal(t, int32(1), page, "page should be 1")
	assert.Equal(t, int32(-1), size, "size should be -1 to return all data")
	assert.Equal(t, string(types.DefaultAPISortKey), sort, "sort should be default")
	assert.Equal(t, types.SortOrderDesc, order, "order should be default DESC")
}

// TestProcessPagingParams_ReturnsAllWhenPageSizeMinusOne 测试当 pageSize 为 -1 时返回全部数据
func TestProcessPagingParams_ReturnsAllWhenPageSizeMinusOne(t *testing.T) {
	b := &modelBusiness{}
	req := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: -1, // pageSize=-1 表示返回全部数据
		Sort:     string(types.APISortKeyUpdatedAt),
		Order:    types.SortOrderAsc,
	}
	page, size, sort, order := b.processPagingParams(req)

	assert.Equal(t, int32(1), page, "page should be 1")
	assert.Equal(t, int32(-1), size, "size should be -1 to return all data")
	assert.Equal(t, string(types.APISortKeyUpdatedAt), sort, "sort should be updated_at")
	assert.Equal(t, types.SortOrderAsc, order, "order should be ASC")
}

// TestProcessPagingParams_ReturnsAllWhenPageSizeMinusOneWithDefaultSort 测试当 pageSize=-1 且不指定排序时使用默认排序
func TestProcessPagingParams_ReturnsAllWhenPageSizeMinusOneWithDefaultSort(t *testing.T) {
	b := &modelBusiness{}
	req := &pbcommon.PagingRequest{
		PageSize: -1, // pageSize=-1 表示返回全部数据
		// 不指定 Sort 和 Order，应该使用默认值
	}
	page, size, sort, order := b.processPagingParams(req)

	assert.Equal(t, int32(1), page, "page should be 1")
	assert.Equal(t, int32(-1), size, "size should be -1 to return all data")
	assert.Equal(t, string(types.DefaultAPISortKey), sort, "sort should be default created_at")
	assert.Equal(t, types.SortOrderDesc, order, "order should be default DESC")
}

func TestProcessPagingParams_OrderAsc(t *testing.T) {
	b := &modelBusiness{}
	req := &pbcommon.PagingRequest{
		Page:     2,
		PageSize: 10,
		Sort:     string(types.APISortKeyCreatedAt),
		Order:    types.SortOrderAsc,
	}
	page, size, sort, order := b.processPagingParams(req)

	if page != 2 || size != 10 {
		t.Fatalf("expected page=2,size=10, got page=%d,size=%d", page, size)
	}
	if sort != string(types.APISortKeyCreatedAt) {
		t.Fatalf("expected sort %s, got %s", string(types.APISortKeyCreatedAt), sort)
	}
	if order != types.SortOrderAsc {
		t.Fatalf("expected order %s, got %s", types.SortOrderAsc, order)
	}
}

// TestProcessPagingParams_OrderDesc 测试降序排序（正常分页）
func TestProcessPagingParams_OrderDesc(t *testing.T) {
	b := &modelBusiness{}
	req := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: 20, // 正常分页，不是返回全部
		Sort:     string(types.APISortKeyUpdatedAt),
		Order:    types.SortOrderDesc,
	}
	page, size, sort, order := b.processPagingParams(req)

	assert.Equal(t, int32(1), page, "page should be 1")
	assert.Equal(t, int32(20), size, "size should be 20")
	assert.Equal(t, string(types.APISortKeyUpdatedAt), sort, "sort should be updated_at")
	assert.Equal(t, types.SortOrderDesc, order, "order should be DESC")
}

// TestProcessPagingParams_SortWhitelistAndDefault 测试排序白名单和默认值（正常分页）
func TestProcessPagingParams_SortWhitelistAndDefault(t *testing.T) {
	b := &modelBusiness{}

	// 空 sort -> 默认，需要指定 pageSize 才能正常分页
	reqEmpty := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: 10,
		Order:    types.SortOrderAsc,
	}
	_, _, sortEmpty, order := b.processPagingParams(reqEmpty)
	assert.Equal(t, string(types.DefaultAPISortKey), sortEmpty, "empty sort should use default")
	assert.Equal(t, types.SortOrderAsc, order, "order should be ASC")

	// 非白名单 -> 回退默认
	reqBad := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: 10,
		Sort:     "NAME",
		Order:    types.SortOrderDesc,
	}
	_, _, sortBad, orderBad := b.processPagingParams(reqBad)
	assert.Equal(t, string(types.DefaultAPISortKey), sortBad, "invalid sort should fallback to default")
	assert.Equal(t, types.SortOrderDesc, orderBad, "order should be DESC")

	// 白名单 updated_at
	reqUpdated := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: 10,
		Sort:     string(types.APISortKeyUpdatedAt),
		Order:    types.SortOrderDesc,
	}
	_, _, sortUpdated, orderUpdated := b.processPagingParams(reqUpdated)
	assert.Equal(t, string(types.APISortKeyUpdatedAt), sortUpdated, "sort should be updated_at")
	assert.Equal(t, types.SortOrderDesc, orderUpdated, "order should be DESC")
}

func TestBuildModelMountPath(t *testing.T) {
	setupTestConfigForUtils(t)
	// 创建测试用的UUID
	orgID := types.NewUUID()
	projID := types.NewUUID()
	targetModelID := types.NewUUID()
	targetVersionID := types.NewUUID()
	userID := int64(12345)

	tests := []struct {
		name            string
		organizationID  *types.UUID
		projectID       *types.UUID
		userID          *int64
		targetModelID   types.UUID
		targetVersionID types.UUID
		expectedPath    string
		expectedError   bool
	}{
		{
			name:            "平台级共享模型",
			organizationID:  nil,
			projectID:       nil,
			userID:          nil,
			targetModelID:   targetModelID,
			targetVersionID: targetVersionID,
			expectedPath:    types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/" + targetModelID.String() + "/" + targetVersionID.String(),
			expectedError:   false,
		},
		{
			name:            "组织级共享模型",
			organizationID:  &orgID,
			projectID:       nil,
			userID:          nil,
			targetModelID:   targetModelID,
			targetVersionID: targetVersionID,
			expectedPath:    types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/" + types.DefaultClusterID + "/" + orgID.String() + "/" + targetModelID.String() + "/" + targetVersionID.String(),
			expectedError:   false,
		},
		{
			name:            "项目级共享模型",
			organizationID:  &orgID,
			projectID:       &projID,
			userID:          nil,
			targetModelID:   targetModelID,
			targetVersionID: targetVersionID,
			expectedPath:    types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/" + types.DefaultClusterID + "/" + orgID.String() + "/" + projID.String() + "/" + targetModelID.String() + "/" + targetVersionID.String(),
			expectedError:   false,
		},
		{
			name:            "私人模型",
			organizationID:  &orgID,
			projectID:       &projID,
			userID:          &userID,
			targetModelID:   targetModelID,
			targetVersionID: targetVersionID,
			expectedPath:    types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/" + types.DefaultClusterID + "/" + orgID.String() + "/" + projID.String() + "/12345/" + targetModelID.String() + "/" + targetVersionID.String(),
			expectedError:   false,
		},
		{
			name:            "无效参数组合 - 只有组织ID和用户ID",
			organizationID:  &orgID,
			projectID:       nil,
			userID:          &userID,
			targetModelID:   targetModelID,
			targetVersionID: targetVersionID,
			expectedPath:    "",
			expectedError:   true,
		},
		{
			name:            "无效参数组合 - 只有项目ID",
			organizationID:  nil,
			projectID:       &projID,
			userID:          nil,
			targetModelID:   targetModelID,
			targetVersionID: targetVersionID,
			expectedPath:    "",
			expectedError:   true,
		},
		{
			name:            "无效参数组合 - 只有用户ID",
			organizationID:  nil,
			projectID:       nil,
			userID:          &userID,
			targetModelID:   targetModelID,
			targetVersionID: targetVersionID,
			expectedPath:    "",
			expectedError:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := BuildModelMountPath(
				tt.organizationID,
				tt.projectID,
				tt.userID,
				tt.targetModelID,
				tt.targetVersionID,
			)

			if tt.expectedError {
				assert.Error(t, err)
				assert.Empty(t, path)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedPath, path)
			}
		})
	}
}

func TestBuildPlatformModelMountPath(t *testing.T) {
	setupTestConfigForUtils(t)
	targetModelID := types.NewUUID()
	targetVersionID := types.NewUUID()

	path, err := BuildPlatformModelMountPath(targetModelID, targetVersionID)

	require.NoError(t, err)
	expected := types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/" + targetModelID.String() + "/" + targetVersionID.String()
	assert.Equal(t, expected, path)
}

func TestBuildOrganizationModelMountPath(t *testing.T) {
	setupTestConfigForUtils(t)
	orgID := types.NewUUID()
	targetModelID := types.NewUUID()
	targetVersionID := types.NewUUID()

	path, err := BuildOrganizationModelMountPath(orgID, targetModelID, targetVersionID)

	require.NoError(t, err)
	expected := types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/" + types.DefaultClusterID + "/" + orgID.String() + "/" + targetModelID.String() + "/" + targetVersionID.String()
	assert.Equal(t, expected, path)
}

func TestBuildProjectModelMountPath(t *testing.T) {
	setupTestConfigForUtils(t)
	orgID := types.NewUUID()
	projID := types.NewUUID()
	targetModelID := types.NewUUID()
	targetVersionID := types.NewUUID()

	path, err := BuildProjectModelMountPath(orgID, projID, targetModelID, targetVersionID)

	require.NoError(t, err)
	expected := types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/" + types.DefaultClusterID + "/" + orgID.String() + "/" + projID.String() + "/" + targetModelID.String() + "/" + targetVersionID.String()
	assert.Equal(t, expected, path)
}

func TestBuildPrivateModelMountPath(t *testing.T) {
	setupTestConfigForUtils(t)
	orgID := types.NewUUID()
	projID := types.NewUUID()
	targetModelID := types.NewUUID()
	targetVersionID := types.NewUUID()
	userID := int64(67890)

	path, err := BuildPrivateModelMountPath(orgID, projID, targetModelID, targetVersionID, userID)

	require.NoError(t, err)
	expected := types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/" + types.DefaultClusterID + "/" + orgID.String() + "/" + projID.String() + "/67890/" + targetModelID.String() + "/" + targetVersionID.String()
	assert.Equal(t, expected, path)
}

// TestPathComponentsNoDoubleSlashes 测试路径中不会出现连续的斜杠
func TestPathComponentsNoDoubleSlashes(t *testing.T) {
	targetModelID := types.NewUUID()
	targetVersionID := types.NewUUID()

	// 测试平台级路径
	path, err := BuildPlatformModelMountPath(targetModelID, targetVersionID)
	require.NoError(t, err)
	assert.NotContains(t, path, "//", "路径中不应包含连续的斜杠")

	// 测试组织级路径
	orgID := types.NewUUID()
	path, err = BuildOrganizationModelMountPath(orgID, targetModelID, targetVersionID)
	require.NoError(t, err)
	assert.NotContains(t, path, "//", "路径中不应包含连续的斜杠")

	// 测试项目级路径
	projID := types.NewUUID()
	path, err = BuildProjectModelMountPath(orgID, projID, targetModelID, targetVersionID)
	require.NoError(t, err)
	assert.NotContains(t, path, "//", "路径中不应包含连续的斜杠")

	// 测试私人路径
	userID := int64(123)
	path, err = BuildPrivateModelMountPath(orgID, projID, targetModelID, targetVersionID, userID)
	require.NoError(t, err)
	assert.NotContains(t, path, "//", "路径中不应包含连续的斜杠")
}

// TestPathFormat 测试路径格式的正确性
func TestPathFormat(t *testing.T) {
	setupTestConfigForUtils(t)
	targetModelID := types.NewUUID()
	targetVersionID := types.NewUUID()

	tests := []struct {
		name             string
		pathFunc         func() (string, error)
		expectedSegments int // 期望的路径段数量（不包括最后的空字符串）
	}{
		{
			name: "平台级路径",
			pathFunc: func() (string, error) {
				return BuildPlatformModelMountPath(targetModelID, targetVersionID)
			},
			expectedSegments: 5, // public/platform-assets/models/modelID/versionID
		},
		{
			name: "组织级路径",
			pathFunc: func() (string, error) {
				orgID := types.NewUUID()
				return BuildOrganizationModelMountPath(orgID, targetModelID, targetVersionID)
			},
			expectedSegments: 7, // public/platform-assets/models/1/orgID/modelID/versionID
		},
		{
			name: "项目级路径",
			pathFunc: func() (string, error) {
				orgID := types.NewUUID()
				projID := types.NewUUID()
				return BuildProjectModelMountPath(orgID, projID, targetModelID, targetVersionID)
			},
			expectedSegments: 8, // public/platform-assets/models/1/orgID/projID/modelID/versionID
		},
		{
			name: "私人路径",
			pathFunc: func() (string, error) {
				orgID := types.NewUUID()
				projID := types.NewUUID()
				return BuildPrivateModelMountPath(orgID, projID, targetModelID, targetVersionID, 123)
			},
			expectedSegments: 9, // public/platform-assets/models/1/orgID/projID/userID/modelID/versionID
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := tt.pathFunc()
			require.NoError(t, err)

			// 检查路径以斜杠开头
			assert.True(t, path != "" && path[0] == '/', "路径应以斜杠开头")

			// 检查路径段数量
			segments := strings.Split(path[1:], "/") // 移除开头的斜杠再分割
			assert.Len(t, segments, tt.expectedSegments, "路径段数量不正确")

			// 检查固定前缀（现在包含 sharefs_root）
			assert.Equal(t, "public", segments[0], "第一段应为public（sharefs_root）")
			assert.Equal(t, types.PlatformAssetsDir, segments[1], "第二段应为platform-assets")
			assert.Equal(t, types.ModelTargetsDir, segments[2], "第三段应为models")
			if len(segments) > 3 {
				// 对于非平台级路径，第四段应为cluster ID
				if tt.expectedSegments > 5 {
					assert.Equal(t, types.DefaultClusterID, segments[3], "第四段应为DefaultClusterID")
				}
			}
		})
	}
}

func TestImportMethodConstants(t *testing.T) {
	// 测试导入方法常量值是否正确
	tests := []struct {
		name     string
		method   types.ImportMethod
		expected string
	}{
		{
			name:     "DOWNLOAD method",
			method:   types.ImportMethodDownload,
			expected: "DOWNLOAD",
		},
		{
			name:     "MANUAL_UPLOAD method",
			method:   types.ImportMethodManualUpload,
			expected: "MANUAL_UPLOAD",
		},
		{
			name:     "SAVE_AS method",
			method:   types.ImportMethodSaveAs,
			expected: "SAVE_AS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.method))
		})
	}
}

// TestCanCreateRevision 测试模型是否可以创建新版本
func TestCanCreateRevision(t *testing.T) {
	tests := []struct {
		name          string
		modelEntity   *domain.ModelEntity
		expectedCan   bool
		expectedError bool
		description   string
	}{
		{
			name: "用户级模型可以创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypeUser),
				Builtin:   false,
				State:     string(types.ModelStateAvailable),
			},
			expectedCan:   true,
			expectedError: false,
			description:   "用户级模型（私有模型）可以创建新版本",
		},
		{
			name: "项目级共享模型不能创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypeProject),
				Builtin:   false,
				State:     string(types.ModelStateAvailable),
			},
			expectedCan:   false,
			expectedError: true,
			description:   "项目级共享模型不能创建新版本",
		},
		{
			name: "组织级共享模型不能创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypeOrganization),
				Builtin:   false,
				State:     string(types.ModelStateAvailable),
			},
			expectedCan:   false,
			expectedError: true,
			description:   "组织级共享模型不能创建新版本",
		},
		{
			name: "平台级共享模型不能创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypePlatform),
				Builtin:   false,
				State:     string(types.ModelStateAvailable),
			},
			expectedCan:   false,
			expectedError: true,
			description:   "平台级共享模型不能创建新版本",
		},
		{
			name: "CREATED状态的内置模型可以创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypePlatform),
				Builtin:   true,
				State:     string(types.ModelStateCreated),
			},
			expectedCan:   true,
			expectedError: false,
			description:   "CREATED状态的内置模型可以创建新版本（特例：模型刚创建，还没有版本）",
		},
		{
			name: "unavailable的内置模型可以创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypePlatform),
				Builtin:   true,
				State:     string(types.ModelStateUnavailable),
			},
			expectedCan:   true,
			expectedError: false,
			description:   "unavailable的内置模型可以创建新版本（特例）",
		},
		{
			name: "available的内置模型不能创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypePlatform),
				Builtin:   true,
				State:     string(types.ModelStateAvailable),
			},
			expectedCan:   false,
			expectedError: true,
			description:   "available的内置模型不能创建新版本",
		},
		{
			name: "unavailable的非内置模型不能创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypePlatform),
				Builtin:   false,
				State:     string(types.ModelStateUnavailable),
			},
			expectedCan:   false,
			expectedError: true,
			description:   "unavailable的非内置模型不能创建新版本",
		},
		{
			name: "importing状态的内置模型不能创建新版本",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypePlatform),
				Builtin:   true,
				State:     string(types.ModelStateImporting),
			},
			expectedCan:   false,
			expectedError: true,
			description:   "importing状态的内置模型不能创建新版本",
		},
		{
			name:          "nil模型实体返回错误",
			modelEntity:   nil,
			expectedCan:   false,
			expectedError: true,
			description:   "nil模型实体应该返回错误",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			canCreate, err := CanCreateRevision(tt.modelEntity)

			assert.Equal(t, tt.expectedCan, canCreate, tt.description)
			assert.Equal(t, tt.expectedError, err != nil, tt.description)

			if tt.expectedError {
				assert.NotNil(t, err, "expected error but got nil")
			} else {
				assert.Nil(t, err, "expected no error but got: %v", err)
			}
		})
	}
}

func TestExtractErrorCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		err      error
		expected string
	}{
		{name: "nil error", err: nil, expected: ""},
		{name: "non rpc error", err: errors.New("plain error"), expected: ""},
		{
			name:     "model in use",
			err:      commonerrors.NewRPCError(codes.ModelRepoModelInUse, "model in use"),
			expected: constants.ErrorCodeModelInUse,
		},
		{
			name:     "revision in use",
			err:      commonerrors.NewRPCError(codes.ModelRepoRevisionInUse, "revision in use"),
			expected: constants.ErrorCodeRevisionInUse,
		},
		{
			name:     "permission denied",
			err:      commonerrors.NewRPCError(codes.PermissionDenied, "permission"),
			expected: constants.ErrorCodePermissionDenied,
		},
		{
			name:     "invalid argument",
			err:      commonerrors.NewRPCError(codes.InvalidArguments, "invalid"),
			expected: constants.ErrorCodeInvalidArgument,
		},
		{
			name:     "not found",
			err:      commonerrors.NewRPCError(codes.ModelRepoModelNotFound, "not found"),
			expected: constants.ErrorCodeNotFound,
		},
		{
			name:     "failed precondition",
			err:      commonerrors.NewRPCError(codes.FailedPrecondition, "precondition"),
			expected: constants.ErrorCodeFailedPrecondition,
		},
		{
			name:     "fallback internal",
			err:      commonerrors.NewRPCError(codes.UnknownInternalError, "internal"),
			expected: constants.ErrorCodeInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := extractErrorCode(tt.err); got != tt.expected {
				t.Fatalf("extractErrorCode() = %q, want %q", got, tt.expected)
			}
		})
	}
}

// TestModelBusiness_BatchEnrichModelListItemsWithAdditionalInfo 覆盖 utils.go 轻量列表批量补全（ListModels 实际路径）。
// 依赖 model_business_test.go 中的 createTestModelBusiness / insertTestUsers（同 package + 同 test tag）。
func TestModelBusiness_BatchEnrichModelListItemsWithAdditionalInfo(t *testing.T) {
	ctx := context.Background()
	orgUUID := "550e8400-e29b-41d4-a716-446655440010"
	projUUID := "550e8400-e29b-41d4-a716-446655440011"

	tests := []struct {
		name            string
		items           []*api.ModelListItem
		orgNames        map[string]string
		projectNames    map[string]string
		pmErr           error
		insertUserIDs   []int64
		wantCreator     string
		wantOwner       string
		wantOrgName     string
		wantProjectName string
		wantErr         bool
	}{
		{
			name: "User归属补全creator与owner",
			items: []*api.ModelListItem{
				{
					CreatorID: 100,
					OwnerID:   util.Int64Ptr(200),
					OwnerType: types.OwnerTypeUser,
				},
			},
			insertUserIDs: []int64{100, 200},
			wantCreator:   "User-100",
			wantOwner:     "User-200",
		},
		{
			name: "组织与项目ID同时存在",
			items: []*api.ModelListItem{
				{
					CreatorID:      300,
					OwnerType:      types.OwnerTypeProject,
					OrganizationID: util.StringPtr(orgUUID),
					ProjectID:      util.StringPtr(projUUID),
				},
			},
			orgNames:        map[string]string{orgUUID: "Org-A"},
			projectNames:    map[string]string{projUUID: "Proj-B"},
			insertUserIDs:   []int64{300},
			wantCreator:     "User-300",
			wantOrgName:     "Org-A",
			wantProjectName: "Proj-B",
		},
		{
			name: "仅组织ID一侧非空",
			items: []*api.ModelListItem{
				{
					CreatorID:      400,
					OwnerType:      types.OwnerTypeOrganization,
					OrganizationID: util.StringPtr(orgUUID),
				},
			},
			orgNames:      map[string]string{orgUUID: "Org-Only"},
			insertUserIDs: []int64{400},
			wantCreator:   "User-400",
			wantOrgName:   "Org-Only",
		},
		{
			name: "无org无project仅creator",
			items: []*api.ModelListItem{
				{
					CreatorID: 500,
					OwnerType: types.OwnerTypePlatform,
				},
			},
			insertUserIDs: []int64{500},
			wantCreator:   "User-500",
		},
		{
			name: "BatchGetOrgUnitNames失败应返回错误",
			items: []*api.ModelListItem{
				{
					CreatorID:      600,
					OrganizationID: util.StringPtr(orgUUID),
				},
			},
			orgNames:      map[string]string{orgUUID: "Org-X"},
			insertUserIDs: []int64{600},
			pmErr:         errors.New("project manager unavailable"),
			wantErr:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			business := createTestModelBusiness(tt.orgNames, tt.projectNames, tt.pmErr)
			insertTestUsers(business.db, tt.insertUserIDs)

			err := business.batchEnrichModelListItemsWithAdditionalInfo(ctx, tt.items)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.NotEmpty(t, tt.items, "items should not be empty")

			it := tt.items[0]
			if tt.wantCreator != "" {
				assert.Equal(t, tt.wantCreator, it.CreatorName)
			}
			if tt.wantOwner != "" {
				assert.Equal(t, tt.wantOwner, it.OwnerName)
			}
			assert.Equal(t, tt.wantOrgName, it.OrganizationName)
			assert.Equal(t, tt.wantProjectName, it.ProjectName)
		})
	}
}
