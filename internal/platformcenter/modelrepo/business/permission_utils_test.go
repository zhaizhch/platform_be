package business

import (
	"context"
	"fmt"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// Mock 实现
// ============================================================================

// mockAuthClientForCheckModelAccessPermission 用于测试 CheckModelAccessPermission 的 mock AuthClient
type mockAuthClientForCheckModelAccessPermission struct {
	checkOrgPermissionError     error
	checkProjectPermissionError error
}

// 确保实现了 AuthClient 接口
var _ clients.AuthClient = (*mockAuthClientForCheckModelAccessPermission)(nil)

func (m *mockAuthClientForCheckModelAccessPermission) CheckOrganizationPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
	permission domain.ModelPermission,
) error {
	_ = ctx
	_ = inManagementMode
	_ = userID
	_ = orgID
	_ = permission
	return m.checkOrgPermissionError
}

func (m *mockAuthClientForCheckModelAccessPermission) CheckProjectPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID *types.UUID,
	projectID types.UUID,
	permission domain.ModelPermission,
) error {
	_ = ctx
	_ = inManagementMode
	_ = userID
	_ = orgID
	_ = projectID
	_ = permission
	return m.checkProjectPermissionError
}

// 其他方法留空，因为我们只测试 CheckOrganizationPermissions 和 CheckProjectPermissions
func (m *mockAuthClientForCheckModelAccessPermission) IsPlatformAdmin(ctx context.Context, userID int64) (bool, error) {
	_ = ctx
	_ = userID
	return false, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) IsOrganizationMember(
	userID int64,
	organizationID types.UUID,
	failOnNonActive bool,
) (bool, error) {
	_ = userID
	_ = organizationID
	_ = failOnNonActive
	return false, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) IsProjectMember(
	userID int64,
	projectID types.UUID,
	failOnNonActive bool,
) (bool, error) {
	_ = userID
	_ = projectID
	_ = failOnNonActive
	return false, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) GetUserOrganizationsWithPermission(
	ctx context.Context,
	userID int64,
	permission domain.ModelPermission,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	_ = permission
	return nil, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) GetUserProjectsWithPermission(
	ctx context.Context,
	userID int64,
	permission domain.ModelPermission,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	_ = permission
	return nil, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) GetUserAccessibleProjects(
	ctx context.Context,
	userID int64,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	return nil, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) GetUserAccessibleOrganizations(
	ctx context.Context,
	userID int64,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	return nil, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) GetOrgUnitsUserHasPermission(
	ctx context.Context,
	userID int64,
	permissionID int64,
	inManagementMode bool,
) ([]*apipm.OrgUnit, error) {
	_ = ctx
	_ = userID
	_ = permissionID
	_ = inManagementMode
	return nil, nil
}

// ============================================================================
// CheckModelBelongsTo 相关测试
// ============================================================================

// TestCheckModelBelongsTo 测试 CheckModelBelongsTo 函数的分层权限检查逻辑
func TestCheckModelBelongsTo(t *testing.T) {
	// 创建测试用的UUID和用户ID
	orgUUID := types.NewUUID()
	projectUUID := types.NewUUID()
	userID := int64(12345)
	ownerID := int64(54321)

	tests := []struct {
		name               string
		modelEntity        *domain.ModelEntity
		currentUserID      int64
		currentOrgUUID     types.UUID
		currentProjectUUID types.UUID
		inManagementMode   bool
		expectedError      bool
		expectedErrorCode  codes.ErrorCode
		expectedErrorMsg   string
	}{
		// ==================== OwnerTypePlatform 测试用例 ====================
		{
			name: "OwnerTypePlatform_应该允许所有用户访问",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypePlatform),
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      false,
		},
		{
			name: "OwnerTypePlatform_即使没有用户信息也应该允许访问",
			modelEntity: &domain.ModelEntity{
				OwnerType: int32(types.OwnerTypePlatform),
			},
			currentUserID:      0,
			currentOrgUUID:     types.UUID{},
			currentProjectUUID: types.UUID{},
			inManagementMode:   false,
			expectedError:      false,
		},

		// ==================== OwnerTypeOrganization 测试用例 ====================
		{
			name: "OwnerTypeOrganization_匹配的组织应该允许访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      false,
		},
		{
			name: "OwnerTypeOrganization_组织ID为nil应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: nil,
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model organization id is empty",
		},
		{
			name: "OwnerTypeOrganization_当前用户组织ID为空应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.UUID{},
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "current user organization id is empty",
		},
		{
			name: "OwnerTypeOrganization_组织不匹配应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to your organization",
		},
		{
			name: "OwnerTypeOrganization_管理模式应该跳过归属检查",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.UUID{}, // 管理模式 org UUID 为空
			currentProjectUUID: types.UUID{},
			inManagementMode:   true,
			expectedError:      false,
		},
		{
			name: "OwnerTypeOrganization_管理模式组织不匹配也应该允许访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: types.UUID{},
			inManagementMode:   true,
			expectedError:      false,
		},

		// ==================== OwnerTypeProject 测试用例 ====================
		{
			name: "OwnerTypeProject_匹配的项目和组织应该允许访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      false,
		},
		{
			name: "OwnerTypeProject_项目ID为nil应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      nil,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model project id is empty",
		},
		{
			name: "OwnerTypeProject_当前用户项目ID为空应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: types.UUID{},
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "current user project id is empty",
		},
		{
			name: "OwnerTypeProject_项目不匹配应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: types.NewUUID(), // 不同的项目UUID
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to your project",
		},
		{
			name: "OwnerTypeProject_项目匹配但组织不匹配应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to your organization",
		},
		{
			name: "OwnerTypeProject_管理模式应该跳过归属检查",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.UUID{}, // 管理模式 org UUID 为空
			currentProjectUUID: types.UUID{}, // 管理模式 project UUID 为空
			inManagementMode:   true,
			expectedError:      false,
		},
		{
			name: "OwnerTypeProject_管理模式项目不匹配也应该允许访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: types.NewUUID(), // 不同的项目UUID
			inManagementMode:   true,
			expectedError:      false,
		},

		// ==================== OwnerTypeUser 测试用例 ====================
		{
			name: "OwnerTypeUser_匹配的所有者、项目和组织应该允许访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      ownerID, // 匹配所有者
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      false,
		},
		{
			name: "OwnerTypeUser_所有者ID为nil应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        nil,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model owner id is empty",
		},
		{
			name: "OwnerTypeUser_当前用户ID为0应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      0,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "current user id is empty",
		},
		{
			name: "OwnerTypeUser_所有者不匹配但管理模式应该允许访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID, // 不匹配所有者
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   true, // 管理模式
			expectedError:      false,
		},
		{
			name: "OwnerTypeUser_所有者不匹配且非管理模式应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID, // 不匹配所有者
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false, // 非管理模式
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to you",
		},
		{
			name: "OwnerTypeUser_所有者匹配但项目不匹配应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      ownerID, // 匹配所有者
			currentOrgUUID:     orgUUID,
			currentProjectUUID: types.NewUUID(), // 不同的项目UUID
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to your project",
		},
		{
			name: "OwnerTypeUser_所有者匹配项目匹配但组织不匹配应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      ownerID,         // 匹配所有者
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to your organization",
		},
		{
			name: "OwnerTypeUser_管理模式应该跳过归属检查即使org/project为空",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,       // 不匹配所有者
			currentOrgUUID:     types.UUID{}, // 管理模式 org UUID 为空
			currentProjectUUID: types.UUID{}, // 管理模式 project UUID 为空
			inManagementMode:   true,
			expectedError:      false,
		},
		{
			name: "OwnerTypeUser_管理模式应该跳过归属检查即使org/project不匹配",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,          // 不匹配所有者
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: types.NewUUID(), // 不同的项目UUID
			inManagementMode:   true,
			expectedError:      false,
		},

		// ==================== 错误情况测试用例 ====================
		{
			name: "未知的OwnerType应该返回错误",
			modelEntity: &domain.ModelEntity{
				OwnerType: 999, // 无效的OwnerType
			},
			currentUserID:      userID,
			currentOrgUUID:     orgUUID,
			currentProjectUUID: projectUUID,
			inManagementMode:   false,
			expectedError:      true,
			expectedErrorCode:  codes.InvalidArguments,
			expectedErrorMsg:   "unknown owner type: 999",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckModelBelongsTo(
				tt.modelEntity,
				tt.currentUserID,
				tt.currentOrgUUID,
				tt.currentProjectUUID,
				tt.inManagementMode,
			)

			if tt.expectedError {
				require.Error(t, err, "期望返回错误但没有返回")

				// 检查错误类型和消息
				var rpcErr *commonerrors.RPCError
				require.True(t, commonerrors.AsRPCError(err) != nil, "期望返回RPCError类型")
				rpcErr = commonerrors.AsRPCError(err)

				assert.Equal(t, tt.expectedErrorCode, rpcErr.ErrorCode, "错误码不匹配")
				assert.Contains(t, rpcErr.Message, tt.expectedErrorMsg, "错误消息不匹配")
			} else {
				assert.NoError(t, err, "期望不返回错误但返回了: %v", err)
			}
		})
	}
}

// TestCheckModelBelongsTo_EdgeCases 测试边界情况
func TestCheckModelBelongsTo_EdgeCases(t *testing.T) {
	t.Run("nil_modelEntity应该panic", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("期望panic但没有发生")
			}
		}()

		CheckModelBelongsTo(
			nil, // nil modelEntity
			12345,
			types.NewUUID(),
			types.NewUUID(),
			false,
		)
	})

	t.Run("空UUID的边界情况", func(t *testing.T) {
		emptyUUID := types.UUID{}
		validUUID := types.NewUUID()

		// 测试空UUID与空UUID的比较 - 现在应该返回错误
		modelEntity := &domain.ModelEntity{
			OwnerType:      int32(types.OwnerTypeOrganization),
			OrganizationID: &emptyUUID,
		}

		err := CheckModelBelongsTo(
			modelEntity,
			12345,
			emptyUUID, // 当前用户组织UUID也为空
			validUUID,
			false,
		)

		assert.Error(t, err, "空UUID应该返回错误")
		assert.Contains(t, err.Error(), "current user organization id is empty")
	})
}

// TestCheckModelBelongsTo_Integration 测试集成场景
func TestCheckModelBelongsTo_Integration(t *testing.T) {
	// 创建测试数据
	orgUUID := types.NewUUID()
	projectUUID := types.NewUUID()
	userID := int64(12345)
	ownerID := int64(54321)

	t.Run("完整的权限检查流程", func(t *testing.T) {
		// 测试个人模型：需要同时满足所有者、项目和组织的权限
		modelEntity := &domain.ModelEntity{
			OwnerType:      int32(types.OwnerTypeUser),
			OwnerID:        &ownerID,
			ProjectID:      &projectUUID,
			OrganizationID: &orgUUID,
		}

		// 场景1：所有权限都匹配
		err := CheckModelBelongsTo(
			modelEntity,
			ownerID,     // 匹配所有者
			orgUUID,     // 匹配组织
			projectUUID, // 匹配项目
			false,
		)
		assert.NoError(t, err, "所有权限都匹配应该允许访问")

		// 场景2：所有者不匹配，但管理模式
		err = CheckModelBelongsTo(
			modelEntity,
			userID,      // 不匹配所有者
			orgUUID,     // 匹配组织
			projectUUID, // 匹配项目
			true,        // 管理模式
		)
		assert.NoError(t, err, "管理模式应该允许访问其他用户的模型")

		// 场景3：所有者不匹配，非管理模式
		err = CheckModelBelongsTo(
			modelEntity,
			userID,      // 不匹配所有者
			orgUUID,     // 匹配组织
			projectUUID, // 匹配项目
			false,       // 非管理模式
		)
		assert.Error(t, err, "非管理模式且所有者不匹配应该拒绝访问")
		assert.Contains(t, err.Error(), "model does not belong to you")
	})

	t.Run("不同OwnerType的权限检查顺序", func(t *testing.T) {
		// 测试项目级模型：先检查项目，再检查组织
		projectModel := &domain.ModelEntity{
			OwnerType:      int32(types.OwnerTypeProject),
			ProjectID:      &projectUUID,
			OrganizationID: &orgUUID,
		}

		// 项目不匹配，应该直接拒绝（不会检查组织）
		err := CheckModelBelongsTo(
			projectModel,
			userID,
			orgUUID,         // 组织匹配
			types.NewUUID(), // 项目不匹配
			false,
		)
		assert.Error(t, err, "项目不匹配应该拒绝访问")
		assert.Contains(t, err.Error(), "model does not belong to your project")

		// 测试组织级模型：只检查组织
		orgModel := &domain.ModelEntity{
			OwnerType:      int32(types.OwnerTypeOrganization),
			OrganizationID: &orgUUID,
		}

		// 组织匹配，应该允许访问
		err = CheckModelBelongsTo(
			orgModel,
			userID,
			orgUUID,         // 组织匹配
			types.NewUUID(), // 项目不匹配（但组织级模型不检查项目）
			false,
		)
		assert.NoError(t, err, "组织级模型只检查组织权限")
	})
}

// ============================================================================
// CheckModelAccessPermission 相关测试
// ============================================================================

// TestCheckModelAccessPermission 测试 CheckModelAccessPermission 函数
func TestCheckModelAccessPermission(t *testing.T) {
	ctx := context.Background()
	orgUUID := types.NewUUID()
	projectUUID := types.NewUUID()
	userID := int64(12345)
	ownerID := int64(54321)
	modelID := types.NewUUID()

	tests := []struct {
		name                  string
		modelEntity           *domain.ModelEntity
		currentUserID         int64
		authClient            clients.AuthClient
		expectedHasPermission bool
		expectedError         bool
		expectedErrorCode     codes.ErrorCode
		expectedErrorMsg      string
		expectRPCError        bool // 是否期望返回 RPCError 类型（系统错误可能不是 RPCError）
	}{
		// ==================== OwnerTypePlatform 测试用例 ====================
		{
			name: "OwnerTypePlatform_应该允许所有用户访问",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: int32(types.OwnerTypePlatform),
			},
			currentUserID:         userID,
			authClient:            nil, // 平台级模型不需要 authClient
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true, // 默认值
		},
		{
			name: "OwnerTypePlatform_即使没有用户信息也应该允许访问",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: int32(types.OwnerTypePlatform),
			},
			currentUserID:         0,
			authClient:            nil,
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true, // 默认值
		},

		// ==================== OwnerTypeOrganization 测试用例 ====================
		{
			name: "OwnerTypeOrganization_组织ID为nil应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: nil,
			},
			currentUserID:         userID,
			authClient:            &mockAuthClientForCheckModelAccessPermission{},
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.PermissionDenied,
			expectedErrorMsg:      "organization model missing organization ID",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeOrganization_authClient为nil应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID:         userID,
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.UnknownInternalError,
			expectedErrorMsg:      "auth client is not configured",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeOrganization_有权限应该返回true",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID: userID,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkOrgPermissionError: nil, // 没有错误，表示有权限
			},
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeOrganization_权限被拒绝应该返回false",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID: userID,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkOrgPermissionError: commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission"),
			},
			expectedHasPermission: false,
			expectedError:         false, // PermissionDenied 不返回错误，只返回 false
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeOrganization_系统错误应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID: userID,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkOrgPermissionError: fmt.Errorf("database connection failed"),
			},
			expectedHasPermission: false,
			expectedError:         true,  // 系统错误需要向上传播
			expectRPCError:        false, // 系统错误可能是普通 error，不一定是 RPCError
		},

		// ==================== OwnerTypeProject 测试用例 ====================
		{
			name: "OwnerTypeProject_项目ID为nil应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      nil,
				OrganizationID: &orgUUID,
			},
			currentUserID:         userID,
			authClient:            &mockAuthClientForCheckModelAccessPermission{},
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.PermissionDenied,
			expectedErrorMsg:      "project model missing project ID",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeProject_组织ID为nil应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: nil,
			},
			currentUserID:         userID,
			authClient:            &mockAuthClientForCheckModelAccessPermission{},
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.PermissionDenied,
			expectedErrorMsg:      "project model missing organization ID",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeProject_authClient为nil应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:         userID,
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.UnknownInternalError,
			expectedErrorMsg:      "auth client is not configured",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeProject_有权限应该返回true",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID: userID,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkProjectPermissionError: nil, // 没有错误，表示有权限
			},
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeProject_权限被拒绝应该返回false",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID: userID,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkProjectPermissionError: commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission"),
			},
			expectedHasPermission: false,
			expectedError:         false, // PermissionDenied 不返回错误，只返回 false
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeProject_系统错误应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID: userID,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkProjectPermissionError: fmt.Errorf("database connection failed"),
			},
			expectedHasPermission: false,
			expectedError:         true,  // 系统错误需要向上传播
			expectRPCError:        false, // 系统错误可能是普通 error，不一定是 RPCError
		},

		// ==================== OwnerTypeUser 测试用例 ====================
		{
			name: "OwnerTypeUser_ownerID为nil应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: int32(types.OwnerTypeUser),
				OwnerID:   nil,
			},
			currentUserID:         userID,
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.PermissionDenied,
			expectedErrorMsg:      "user model missing owner ID",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_当前用户ID为空应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: int32(types.OwnerTypeUser),
				OwnerID:   &ownerID,
			},
			currentUserID:         0,
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.PermissionDenied,
			expectedErrorMsg:      "current user id is empty",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_ownerID匹配应该返回true",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: int32(types.OwnerTypeUser),
				OwnerID:   &ownerID,
			},
			currentUserID:         ownerID, // 匹配 ownerID
			authClient:            nil,
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_ownerID不匹配应该返回false",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: int32(types.OwnerTypeUser),
				OwnerID:   &ownerID,
			},
			currentUserID:         userID, // 不匹配 ownerID
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         false, // 没有权限但不返回错误
			expectRPCError:        true,
		},

		// ==================== 错误情况测试用例 ====================
		{
			name:                  "modelEntity为nil应该返回错误",
			modelEntity:           nil,
			currentUserID:         userID,
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.InvalidArguments,
			expectedErrorMsg:      "model entity is nil",
			expectRPCError:        true,
		},
		{
			name: "未知的OwnerType应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: 999, // 无效的OwnerType
			},
			currentUserID:         userID,
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.InvalidArguments,
			expectedErrorMsg:      "unknown owner type: 999",
			expectRPCError:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hasPermission, err := CheckModelAccessPermission(
				ctx,
				tt.modelEntity,
				tt.currentUserID,
				tt.authClient,
			)

			assert.Equal(t, tt.expectedHasPermission, hasPermission, "权限检查结果不匹配")

			//nolint:nestif // 测试代码需要区分不同的错误类型和期望，嵌套逻辑清晰
			if tt.expectedError {
				require.Error(t, err, "期望返回错误但没有返回")

				// 如果期望 RPCError，检查错误类型和消息
				if tt.expectRPCError {
					var rpcErr *commonerrors.RPCError
					require.True(t, commonerrors.AsRPCError(err) != nil, "期望返回RPCError类型")
					rpcErr = commonerrors.AsRPCError(err)

					assert.Equal(t, tt.expectedErrorCode, rpcErr.ErrorCode, "错误码不匹配")
					assert.Contains(t, rpcErr.Message, tt.expectedErrorMsg, "错误消息不匹配")
				} else {
					// 系统错误可能是普通 error，只检查是否有错误
					assert.Error(t, err, "期望返回错误")
					if tt.expectedErrorMsg != "" {
						assert.Contains(t, err.Error(), tt.expectedErrorMsg, "错误消息不匹配")
					}
				}
			} else {
				assert.NoError(t, err, "期望不返回错误但返回了: %v", err)
			}
		})
	}
}

// ============================================================================
// Benchmark 测试
// ============================================================================

// BenchmarkCheckModelBelongsTo 性能测试
func BenchmarkCheckModelBelongsTo(b *testing.B) {
	orgUUID := types.NewUUID()
	projectUUID := types.NewUUID()
	userID := int64(12345)
	ownerID := int64(54321)

	modelEntity := &domain.ModelEntity{
		OwnerType:      int32(types.OwnerTypeUser),
		OwnerID:        &ownerID,
		ProjectID:      &projectUUID,
		OrganizationID: &orgUUID,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CheckModelBelongsTo(
			modelEntity,
			userID,
			orgUUID,
			projectUUID,
			false,
		)
	}
}
