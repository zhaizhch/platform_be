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
	inManagementMode bool,
) (bool, error) {
	_ = userID
	_ = organizationID
	_ = failOnNonActive
	// 管理模式时返回 true，允许访问
	if inManagementMode {
		return true, nil
	}
	return false, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) IsProjectMember(
	userID int64,
	projectID types.UUID,
	failOnNonActive bool,
	inManagementMode bool,
) (bool, error) {
	_ = userID
	_ = projectID
	_ = failOnNonActive
	// 管理模式时返回 true，允许访问
	if inManagementMode {
		return true, nil
	}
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

func (m *mockAuthClientForCheckModelAccessPermission) IsOrganizationAdmin(
	ctx context.Context,
	userID int64,
	orgID types.UUID,
) (bool, error) {
	_ = ctx
	_ = userID
	_ = orgID
	return false, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) IsProjectAdmin(
	ctx context.Context,
	userID int64,
	projectID types.UUID,
) (bool, error) {
	_ = ctx
	_ = userID
	_ = projectID
	return false, nil
}

func (m *mockAuthClientForCheckModelAccessPermission) ResolveAdminScope(userID int64) (apipm.AdminScope, error) {
	_ = userID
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
			expectedErrorMsg:   "is not a member of organization",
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
			name: "OwnerTypeOrganization_管理模式组织不匹配应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: types.UUID{},
			inManagementMode:   true,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to your organization",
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
			expectedErrorMsg:   "is not a member of project",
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
			name: "OwnerTypeProject_管理模式项目不匹配应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: types.NewUUID(), // 不同的项目UUID
			inManagementMode:   true,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to your project",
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
			name: "OwnerTypeUser_管理模式组织不匹配应该拒绝访问",
			modelEntity: &domain.ModelEntity{
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:      userID,          // 不匹配所有者（管理模式跳过）
			currentOrgUUID:     types.NewUUID(), // 不同的组织UUID
			currentProjectUUID: types.NewUUID(), // 不同的项目UUID
			inManagementMode:   true,
			expectedError:      true,
			expectedErrorCode:  codes.PermissionDenied,
			expectedErrorMsg:   "model does not belong to your project",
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
			// 创建一个简单的 mock authClient，默认返回 false（不是成员）
			mockAuthClient := &mockAuthClientForCheckModelAccessPermission{}
			err := CheckModelBelongsTo(
				tt.modelEntity,
				tt.currentUserID,
				tt.currentOrgUUID,
				tt.currentProjectUUID,
				tt.inManagementMode,
				mockAuthClient,
				false, // 测试中默认 failOnNonActive 为 false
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

		mockAuthClient := &mockAuthClientForCheckModelAccessPermission{}
		CheckModelBelongsTo(
			nil, // nil modelEntity
			12345,
			types.NewUUID(),
			types.NewUUID(),
			false,
			mockAuthClient,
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

		mockAuthClient := &mockAuthClientForCheckModelAccessPermission{}
		err := CheckModelBelongsTo(
			modelEntity,
			12345,
			emptyUUID, // 当前用户组织UUID也为空
			validUUID,
			false,
			mockAuthClient,
			false,
		)

		assert.Error(t, err, "空UUID应该返回错误")
		assert.Contains(t, err.Error(), "is not a member of organization")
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

		mockAuthClient := &mockAuthClientForCheckModelAccessPermission{}
		// 场景1：所有权限都匹配
		err := CheckModelBelongsTo(
			modelEntity,
			ownerID,     // 匹配所有者
			orgUUID,     // 匹配组织
			projectUUID, // 匹配项目
			false,
			mockAuthClient,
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
			mockAuthClient,
			false,
		)
		assert.NoError(t, err, "管理模式应该允许访问其他用户的模型")

		// 场景3：所有者不匹配，非管理模式
		err = CheckModelBelongsTo(
			modelEntity,
			userID,      // 不匹配所有者
			orgUUID,     // 匹配组织
			projectUUID, // 匹配项目
			false,       // 非管理模式
			mockAuthClient,
			false,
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

		mockAuthClient := &mockAuthClientForCheckModelAccessPermission{}
		// 项目不匹配，应该直接拒绝（不会检查组织）
		err := CheckModelBelongsTo(
			projectModel,
			userID,
			orgUUID,         // 组织匹配
			types.NewUUID(), // 项目不匹配
			false,
			mockAuthClient,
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
			mockAuthClient,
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
		inManagementMode      bool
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
			inManagementMode:      false,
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
			inManagementMode:      false,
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
			inManagementMode:      false,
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
			inManagementMode:      false,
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
			currentUserID:    userID,
			inManagementMode: false,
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
			currentUserID:    userID,
			inManagementMode: false,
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
			currentUserID:    userID,
			inManagementMode: false,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkOrgPermissionError: fmt.Errorf("database connection failed"),
			},
			expectedHasPermission: false,
			expectedError:         true,  // 系统错误需要向上传播
			expectRPCError:        false, // 系统错误可能是普通 error，不一定是 RPCError
		},
		{
			name: "OwnerTypeOrganization_管理模式有权限应该返回true",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeOrganization),
				OrganizationID: &orgUUID,
			},
			currentUserID:    userID,
			inManagementMode: true,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkOrgPermissionError: nil, // 没有错误，表示有权限
			},
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true,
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
			inManagementMode:      false,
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
			inManagementMode:      false,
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
			inManagementMode:      false,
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
			currentUserID:    userID,
			inManagementMode: false,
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
			currentUserID:    userID,
			inManagementMode: false,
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
			currentUserID:    userID,
			inManagementMode: false,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkProjectPermissionError: fmt.Errorf("database connection failed"),
			},
			expectedHasPermission: false,
			expectedError:         true,  // 系统错误需要向上传播
			expectRPCError:        false, // 系统错误可能是普通 error，不一定是 RPCError
		},
		{
			name: "OwnerTypeProject_管理模式有权限应该返回true",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeProject),
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:    userID,
			inManagementMode: true,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkProjectPermissionError: nil, // 没有错误，表示有权限
			},
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true,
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
			inManagementMode:      false,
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
			inManagementMode:      false,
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
			inManagementMode:      false,
			authClient:            nil,
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_ownerID不匹配非管理模式应该返回false",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: int32(types.OwnerTypeUser),
				OwnerID:   &ownerID,
			},
			currentUserID:         userID, // 不匹配 ownerID
			inManagementMode:      false,
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         false, // 没有权限但不返回错误
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_管理模式ProjectID为空应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      nil,
				OrganizationID: &orgUUID,
			},
			currentUserID:         userID,
			inManagementMode:      true,
			authClient:            &mockAuthClientForCheckModelAccessPermission{},
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.PermissionDenied,
			expectedErrorMsg:      "user model missing project ID",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_管理模式OrganizationID为空应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel: types.NewBaseModel(modelID),
				OwnerType: int32(types.OwnerTypeUser),
				OwnerID:   &ownerID,
				ProjectID: &projectUUID,
				// OrganizationID 为 nil
			},
			currentUserID:         userID,
			inManagementMode:      true,
			authClient:            &mockAuthClientForCheckModelAccessPermission{},
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.PermissionDenied,
			expectedErrorMsg:      "user model missing organization ID",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_管理模式authClient为nil应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:         userID,
			inManagementMode:      true,
			authClient:            nil,
			expectedHasPermission: false,
			expectedError:         true,
			expectedErrorCode:     codes.UnknownInternalError,
			expectedErrorMsg:      "auth client is not configured",
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_管理模式有权限应该返回true",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:    userID, // 不匹配 ownerID，但在管理模式下
			inManagementMode: true,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkProjectPermissionError: nil, // 有项目权限
			},
			expectedHasPermission: true,
			expectedError:         false,
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_管理模式无权限应该返回false",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:    userID, // 不匹配 ownerID，但在管理模式下
			inManagementMode: true,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkProjectPermissionError: commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission"),
			},
			expectedHasPermission: false,
			expectedError:         false, // 没有权限但不返回错误
			expectRPCError:        true,
		},
		{
			name: "OwnerTypeUser_管理模式系统错误应该返回错误",
			modelEntity: &domain.ModelEntity{
				BaseModel:      types.NewBaseModel(modelID),
				OwnerType:      int32(types.OwnerTypeUser),
				OwnerID:        &ownerID,
				ProjectID:      &projectUUID,
				OrganizationID: &orgUUID,
			},
			currentUserID:    userID,
			inManagementMode: true,
			authClient: &mockAuthClientForCheckModelAccessPermission{
				checkProjectPermissionError: fmt.Errorf("database connection failed"),
			},
			expectedHasPermission: false,
			expectedError:         true,  // 系统错误需要向上传播
			expectRPCError:        false, // 系统错误可能是普通 error，不一定是 RPCError
		},

		// ==================== 错误情况测试用例 ====================
		{
			name:                  "modelEntity为nil应该返回错误",
			modelEntity:           nil,
			currentUserID:         userID,
			inManagementMode:      false,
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
			inManagementMode:      false,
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
				tt.inManagementMode,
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
		mockAuthClient := &mockAuthClientForCheckModelAccessPermission{}
		_ = CheckModelBelongsTo(
			modelEntity,
			userID,
			orgUUID,
			projectUUID,
			false,
			mockAuthClient,
			false,
		)
	}
}

// mockAdminScope 用于测试的 AdminScope mock 实现
type mockAdminScope struct {
	projectIDs        map[types.UUID]struct{}
	organizationIDs   map[types.UUID]struct{}
	projectsByOrg     map[types.UUID][]types.UUID
	projectNames      map[types.UUID]string
	organizationNames map[types.UUID]string
}

func newMockAdminScope() *mockAdminScope {
	return &mockAdminScope{
		projectIDs:        make(map[types.UUID]struct{}),
		organizationIDs:   make(map[types.UUID]struct{}),
		projectsByOrg:     make(map[types.UUID][]types.UUID),
		projectNames:      make(map[types.UUID]string),
		organizationNames: make(map[types.UUID]string),
	}
}

func (m *mockAdminScope) HasProject(id types.UUID) bool {
	if m == nil {
		return false
	}
	_, ok := m.projectIDs[id]
	return ok
}

func (m *mockAdminScope) HasOrganization(id types.UUID) bool {
	if m == nil {
		return false
	}
	_, ok := m.organizationIDs[id]
	return ok
}

func (m *mockAdminScope) ProjectsForOrg(id types.UUID) []types.UUID {
	if m == nil {
		return nil
	}
	projects := m.projectsByOrg[id]
	if len(projects) == 0 {
		return nil
	}
	out := make([]types.UUID, len(projects))
	copy(out, projects)
	return out
}

func (m *mockAdminScope) ProjectIDs() []types.UUID {
	if m == nil || len(m.projectIDs) == 0 {
		return nil
	}
	out := make([]types.UUID, 0, len(m.projectIDs))
	for id := range m.projectIDs {
		out = append(out, id)
	}
	return out
}

func (m *mockAdminScope) OrganizationIDs() []types.UUID {
	if m == nil || len(m.organizationIDs) == 0 {
		return nil
	}
	out := make([]types.UUID, 0, len(m.organizationIDs))
	for id := range m.organizationIDs {
		out = append(out, id)
	}
	return out
}

func (m *mockAdminScope) OrganizationNames() map[types.UUID]string {
	if m == nil || len(m.organizationNames) == 0 {
		return nil
	}
	out := make(map[types.UUID]string, len(m.organizationNames))
	for id, name := range m.organizationNames {
		out[id] = name
	}
	return out
}

func (m *mockAdminScope) ProjectNames() map[types.UUID]string {
	if m == nil || len(m.projectNames) == 0 {
		return nil
	}
	out := make(map[types.UUID]string, len(m.projectNames))
	for id, name := range m.projectNames {
		out[id] = name
	}
	return out
}

// mockAuthClientForManagement 用于管理模式测试的 AuthClient mock 实现
type mockAuthClientForManagement struct {
	adminScope           apipm.AdminScope
	resolveAdminScopeErr error
	isPlatformAdmin      bool
	isPlatformAdminErr   error
	checkProjectPermErr  error
	checkOrgPermErr      error
}

var _ clients.AuthClient = (*mockAuthClientForManagement)(nil)

func (m *mockAuthClientForManagement) ResolveAdminScope(userID int64) (apipm.AdminScope, error) {
	_ = userID // 参数必须匹配接口签名，但在 mock 中未使用
	if m.resolveAdminScopeErr != nil {
		return nil, m.resolveAdminScopeErr
	}
	return m.adminScope, nil
}

func (m *mockAuthClientForManagement) IsPlatformAdmin(ctx context.Context, userID int64) (bool, error) {
	_ = ctx
	_ = userID // 参数必须匹配接口签名，但在 mock 中未使用
	if m.isPlatformAdminErr != nil {
		return false, m.isPlatformAdminErr
	}
	return m.isPlatformAdmin, nil
}

func (m *mockAuthClientForManagement) IsProjectAdmin(
	ctx context.Context,
	userID int64,
	projectID types.UUID,
) (bool, error) {
	_ = ctx
	_ = userID
	_ = projectID // 参数必须匹配接口签名，但在 mock 中未使用
	return false, nil
}

func (m *mockAuthClientForManagement) IsOrganizationAdmin(
	ctx context.Context,
	userID int64,
	orgID types.UUID,
) (bool, error) {
	_ = ctx
	_ = userID
	_ = orgID // 参数必须匹配接口签名，但在 mock 中未使用
	return false, nil
}

func (m *mockAuthClientForManagement) CheckProjectPermissions(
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
	_ = permission // 参数必须匹配接口签名，但在 mock 中未使用
	return m.checkProjectPermErr
}

func (m *mockAuthClientForManagement) CheckOrganizationPermissions(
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
	_ = permission // 参数必须匹配接口签名，但在 mock 中未使用
	return m.checkOrgPermErr
}

func (m *mockAuthClientForManagement) IsOrganizationMember(
	userID int64,
	organizationID types.UUID,
	failOnNonActive bool,
	inManagementMode bool,
) (bool, error) {
	_ = userID
	_ = organizationID
	_ = failOnNonActive // 参数必须匹配接口签名，但在 mock 中未使用
	_ = inManagementMode
	return false, nil
}

func (m *mockAuthClientForManagement) IsProjectMember(
	userID int64,
	projectID types.UUID,
	failOnNonActive bool,
	inManagementMode bool,
) (bool, error) {
	_ = userID
	_ = projectID
	_ = failOnNonActive // 参数必须匹配接口签名，但在 mock 中未使用
	_ = inManagementMode
	return false, nil
}

func (m *mockAuthClientForManagement) GetUserOrganizationsWithPermission(
	ctx context.Context,
	userID int64,
	permission domain.ModelPermission,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	_ = permission // 参数必须匹配接口签名，但在 mock 中未使用
	return nil, nil
}

func (m *mockAuthClientForManagement) GetUserProjectsWithPermission(
	ctx context.Context,
	userID int64,
	permission domain.ModelPermission,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	_ = permission // 参数必须匹配接口签名，但在 mock 中未使用
	return nil, nil
}

func (m *mockAuthClientForManagement) GetUserAccessibleProjects(
	ctx context.Context,
	userID int64,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID // 参数必须匹配接口签名，但在 mock 中未使用
	return nil, nil
}

func (m *mockAuthClientForManagement) GetUserAccessibleOrganizations(
	ctx context.Context,
	userID int64,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID // 参数必须匹配接口签名，但在 mock 中未使用
	return nil, nil
}

func (m *mockAuthClientForManagement) GetOrgUnitsUserHasPermission(
	ctx context.Context,
	userID int64,
	permissionID int64,
	inManagementMode bool,
) ([]*apipm.OrgUnit, error) {
	_ = ctx
	_ = userID
	_ = permissionID
	_ = inManagementMode // 参数必须匹配接口签名，但在 mock 中未使用
	return nil, nil
}

// TestCheckListModelPermissionBasedOnLocation_ManagementMode 测试管理模式下的权限检查
// 注意：此测试已废弃，因为管理模式下的权限检查已移至 buildScopeConditions 中通过 ResolveAdminScope 处理
// 管理模式的权限检查现在由 TestBuildManagementModeScopeConditions 测试覆盖
// func TestCheckListModelPermissionBasedOnLocation_ManagementMode(t *testing.T) {
// 	... 测试代码已移除，因为 checkListModelPermissionBasedOnLocation 不再处理管理模式
// }

// TestBuildManagementModeScopeConditions 测试管理模式下构建 scope conditions
func TestBuildManagementModeScopeConditions(t *testing.T) {
	ctx := context.Background()
	userID := int64(12345)
	orgID := types.NewUUID()
	projectID := types.NewUUID()
	projectID2 := types.NewUUID()
	orgID2 := types.NewUUID()

	tests := []struct {
		name               string
		adminScope         *mockAdminScope
		resolveAdminErr    error
		isPlatformAdmin    bool
		isPlatformAdminErr error
		expectedScope      *types.ScopeConditions
		expectedError      bool
		expectedErrorMsg   string
	}{
		{
			name: "有管理权限的组织和项目_是平台管理员_应该包含平台级和所有管理范围",
			adminScope: func() *mockAdminScope {
				scope := newMockAdminScope()
				scope.organizationIDs[orgID] = struct{}{}
				scope.organizationIDs[orgID2] = struct{}{}
				scope.projectIDs[projectID] = struct{}{}
				scope.projectIDs[projectID2] = struct{}{}
				return scope
			}(),
			isPlatformAdmin: true,
			expectedScope: &types.ScopeConditions{
				IncludePlatform:   true,
				VisibleOrgIDs:     []string{orgID.String(), orgID2.String()},
				VisibleProjectIDs: []string{projectID.String(), projectID2.String()},
				OwnerID:           nil,
				InManagementMode:  true,
			},
			expectedError: false,
		},
		{
			name: "有管理权限的组织和项目_不是平台管理员_应该只包含管理范围不包含平台级",
			adminScope: func() *mockAdminScope {
				scope := newMockAdminScope()
				scope.organizationIDs[orgID] = struct{}{}
				scope.projectIDs[projectID] = struct{}{}
				return scope
			}(),
			isPlatformAdmin: false,
			expectedScope: &types.ScopeConditions{
				IncludePlatform:   false,
				VisibleOrgIDs:     []string{orgID.String()},
				VisibleProjectIDs: []string{projectID.String()},
				OwnerID:           nil,
				InManagementMode:  true,
			},
			expectedError: false,
		},
		{
			name:       "没有管理权限_应该返回空范围",
			adminScope: newMockAdminScope(), // 没有管理权限
			expectedScope: &types.ScopeConditions{
				IncludePlatform:   false,
				VisibleOrgIDs:     []string{},
				VisibleProjectIDs: []string{},
				OwnerID:           nil,
				InManagementMode:  true,
			},
			expectedError: false,
		},
		{
			name:               "检查平台管理员权限失败_应该返回错误",
			adminScope:         newMockAdminScope(),
			isPlatformAdminErr: commonerrors.NewRPCErrorf(codes.FailOnDBOperations, "database error"),
			expectedError:      true,
			expectedErrorMsg:   "failed to check platform admin",
		},
		{
			name:             "ResolveAdminScope失败_应该返回错误",
			adminScope:       nil,
			resolveAdminErr:  commonerrors.NewRPCErrorf(codes.FailOnDBOperations, "database error"),
			expectedError:    true,
			expectedErrorMsg: "failed to resolve admin scope",
		},
		{
			name:             "authClient为nil_应该返回错误",
			adminScope:       nil,
			expectedError:    true,
			expectedErrorMsg: "auth client is not configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var authClient clients.AuthClient
			if tt.adminScope != nil || tt.resolveAdminErr != nil {
				authClient = &mockAuthClientForManagement{
					adminScope:           tt.adminScope,
					resolveAdminScopeErr: tt.resolveAdminErr,
					isPlatformAdmin:      tt.isPlatformAdmin,
					isPlatformAdminErr:   tt.isPlatformAdminErr,
				}
			}

			result, err := buildManagementModeScopeConditions(
				ctx,
				userID,
				authClient,
			)

			if tt.expectedError {
				require.Error(t, err, "期望返回错误但没有返回")
				if tt.expectedErrorMsg != "" {
					assert.Contains(t, err.Error(), tt.expectedErrorMsg, "错误消息不匹配")
				}
				assert.Nil(t, result, "错误时应该返回 nil")
			} else {
				require.NoError(t, err, "期望不返回错误但返回了: %v", err)
				require.NotNil(t, result, "成功时应该返回结果")
				assert.Equal(t, tt.expectedScope.IncludePlatform, result.IncludePlatform, "IncludePlatform 不匹配")
				// VisibleOrgIDs 的顺序可能不同（因为来自 map 遍历），所以使用集合比较
				assert.ElementsMatch(t, tt.expectedScope.VisibleOrgIDs, result.VisibleOrgIDs, "VisibleOrgIDs 不匹配")
				// VisibleProjectIDs 的顺序可能不同，所以使用集合比较
				assert.ElementsMatch(t, tt.expectedScope.VisibleProjectIDs, result.VisibleProjectIDs, "VisibleProjectIDs 不匹配")
				assert.Equal(t, tt.expectedScope.OwnerID, result.OwnerID, "OwnerID 不匹配")
			}
		})
	}
}

// TestBuildManagementModeStatisticsScopeConditions 测试管理模式下构建统计 scope conditions
func TestBuildManagementModeStatisticsScopeConditions(t *testing.T) {
	ctx := context.Background()
	userID := int64(12345)
	orgID := types.NewUUID()
	projectID := types.NewUUID()
	projectID2 := types.NewUUID()

	tests := []struct {
		name             string
		location         types.Location
		orgID            types.UUID
		projectID        types.UUID
		adminScope       *mockAdminScope
		resolveAdminErr  error
		expectedScope    *types.ScopeConditions
		expectedError    bool
		expectedErrorMsg string
	}{
		{
			name:      "项目级别统计_有项目管理员权限_应该只包含项目",
			location:  types.ProjectLevel,
			orgID:     orgID,
			projectID: projectID,
			adminScope: func() *mockAdminScope {
				scope := newMockAdminScope()
				scope.projectIDs[projectID] = struct{}{}
				return scope
			}(),
			expectedScope: &types.ScopeConditions{
				IncludePlatform:   false, // 统计不包含平台级
				VisibleOrgIDs:     []string{},
				VisibleProjectIDs: []string{projectID.String()},
				OwnerID:           nil,
			},
			expectedError: false,
		},
		{
			name:      "组织级别统计_有组织管理员权限_应该包含组织和其下项目",
			location:  types.OrganizationLevel,
			orgID:     orgID,
			projectID: types.UUID{},
			adminScope: func() *mockAdminScope {
				scope := newMockAdminScope()
				scope.organizationIDs[orgID] = struct{}{}
				scope.projectsByOrg[orgID] = []types.UUID{projectID, projectID2}
				scope.projectIDs[projectID] = struct{}{}
				scope.projectIDs[projectID2] = struct{}{}
				return scope
			}(),
			expectedScope: &types.ScopeConditions{
				IncludePlatform:   false, // 统计不包含平台级
				VisibleOrgIDs:     []string{orgID.String()},
				VisibleProjectIDs: []string{projectID.String(), projectID2.String()},
				OwnerID:           nil,
			},
			expectedError: false,
		},
		{
			name:      "平台级别统计_应该包含所有管理范围但不包含平台级",
			location:  types.PlatformLevel,
			orgID:     types.UUID{},
			projectID: types.UUID{},
			adminScope: func() *mockAdminScope {
				scope := newMockAdminScope()
				scope.organizationIDs[orgID] = struct{}{}
				scope.projectIDs[projectID] = struct{}{}
				scope.projectIDs[projectID2] = struct{}{}
				return scope
			}(),
			expectedScope: &types.ScopeConditions{
				IncludePlatform:   false, // 统计不包含平台级
				VisibleOrgIDs:     []string{orgID.String()},
				VisibleProjectIDs: []string{projectID.String(), projectID2.String()},
				OwnerID:           nil,
			},
			expectedError: false,
		},
		{
			name:             "ResolveAdminScope失败_应该返回错误",
			location:         types.ProjectLevel,
			orgID:            orgID,
			projectID:        projectID,
			adminScope:       nil,
			resolveAdminErr:  commonerrors.NewRPCErrorf(codes.FailOnDBOperations, "database error"),
			expectedError:    true,
			expectedErrorMsg: "failed to resolve admin scope",
		},
		{
			name:             "authClient为nil_应该返回错误",
			location:         types.ProjectLevel,
			orgID:            orgID,
			projectID:        projectID,
			adminScope:       nil,
			expectedError:    true,
			expectedErrorMsg: "auth client is not configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var authClient clients.AuthClient
			if tt.adminScope != nil || tt.resolveAdminErr != nil {
				authClient = &mockAuthClientForManagement{
					adminScope:           tt.adminScope,
					resolveAdminScopeErr: tt.resolveAdminErr,
				}
			}

			result, err := buildManagementModeStatisticsScopeConditions(
				ctx,
				tt.location,
				userID,
				tt.orgID,
				tt.projectID,
				authClient,
			)

			if tt.expectedError {
				require.Error(t, err, "期望返回错误但没有返回")
				if tt.expectedErrorMsg != "" {
					assert.Contains(t, err.Error(), tt.expectedErrorMsg, "错误消息不匹配")
				}
				assert.Nil(t, result, "错误时应该返回 nil")
			} else {
				require.NoError(t, err, "期望不返回错误但返回了: %v", err)
				require.NotNil(t, result, "成功时应该返回结果")
				assert.Equal(t, tt.expectedScope.IncludePlatform, result.IncludePlatform, "IncludePlatform 不匹配")
				// VisibleOrgIDs 的顺序可能不同（因为来自 map 遍历），所以使用集合比较
				assert.ElementsMatch(t, tt.expectedScope.VisibleOrgIDs, result.VisibleOrgIDs, "VisibleOrgIDs 不匹配")
				// VisibleProjectIDs 的顺序可能不同，所以使用集合比较
				assert.ElementsMatch(t, tt.expectedScope.VisibleProjectIDs, result.VisibleProjectIDs, "VisibleProjectIDs 不匹配")
				assert.Equal(t, tt.expectedScope.OwnerID, result.OwnerID, "OwnerID 不匹配")
			}
		})
	}
}
