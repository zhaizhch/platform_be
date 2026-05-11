package service

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	pkgerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	apipm "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockAuthClient 用于测试的 AuthClient mock 实现
type mockAuthClient struct {
	isPlatformAdminResult bool
	isPlatformAdminError  error
}

// 确保 mockAuthClient 实现了 AuthClient 接口
var _ clients.AuthClient = (*mockAuthClient)(nil)

// IsPlatformAdmin 实现 AuthClient 接口
func (m *mockAuthClient) IsPlatformAdmin(ctx context.Context, userID int64) (bool, error) {
	_ = ctx
	_ = userID
	if m.isPlatformAdminError != nil {
		return false, m.isPlatformAdminError
	}
	return m.isPlatformAdminResult, nil
}

// IsProjectAdmin 实现 AuthClient 接口
func (m *mockAuthClient) IsProjectAdmin(ctx context.Context, userID int64, projectID types.UUID) (bool, error) {
	_ = ctx
	_ = userID
	_ = projectID
	return false, nil
}

// IsOrganizationAdmin 实现 AuthClient 接口
func (m *mockAuthClient) IsOrganizationAdmin(ctx context.Context, userID int64, orgID types.UUID) (bool, error) {
	_ = ctx
	_ = userID
	_ = orgID
	return false, nil
}

// 其他方法可以留空或返回默认值，因为我们只测试 IsPlatformAdmin
func (m *mockAuthClient) CheckOrganizationPermissions(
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
	return nil
}

func (m *mockAuthClient) CheckProjectPermissions(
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
	return nil
}

func (m *mockAuthClient) IsOrganizationMember(
	userID int64,
	organizationID types.UUID,
	failOnNonActive bool,
	inManagementMode bool,
) (bool, error) {
	_ = inManagementMode
	// 模拟：userID 100 是 orgID 的成员
	isMember := userID == 100 && organizationID.String() == "00000000-0000-0000-0000-000000000001"
	// 模拟：userID 300 是冻结组织的成员（用于测试冻结场景）
	isFrozenOrgMember := userID == 300 && organizationID.String() == "00000000-0000-0000-0000-000000000003"

	if isFrozenOrgMember {
		// 如果 failOnNonActive=true，模拟项目被冻结的情况（返回 false）
		// 如果 failOnNonActive=false，返回 true（用户确实是成员）
		if failOnNonActive {
			return false, nil // 模拟项目冻结，返回 false
		}
		return true, nil // 忽略状态，返回 true
	}

	if isMember {
		return true, nil
	}

	// 模拟：userID 200 检查成员关系时出错
	if userID == 200 {
		return false, errors.New("database error")
	}
	return false, nil
}

func (m *mockAuthClient) IsProjectMember(
	userID int64,
	projectID types.UUID,
	failOnNonActive bool,
	inManagementMode bool,
) (bool, error) {
	_ = inManagementMode
	// 模拟：userID 100 是 projectID 的成员
	isMember := userID == 100 && projectID.String() == "00000000-0000-0000-0000-000000000002"
	// 模拟：userID 300 是冻结项目的成员（用于测试冻结场景）
	isFrozenProjectMember := userID == 300 && projectID.String() == "00000000-0000-0000-0000-000000000004"

	if isFrozenProjectMember {
		// 如果 failOnNonActive=true，模拟项目被冻结的情况（返回 false）
		// 如果 failOnNonActive=false，返回 true（用户确实是成员）
		if failOnNonActive {
			return false, nil // 模拟项目冻结，返回 false
		}
		return true, nil // 忽略状态，返回 true
	}

	if isMember {
		return true, nil
	}

	// 模拟：userID 200 检查成员关系时出错
	if userID == 200 {
		return false, errors.New("database error")
	}
	return false, nil
}

func (m *mockAuthClient) GetUserOrganizationsWithPermission(
	ctx context.Context,
	userID int64,
	permission domain.ModelPermission,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	_ = permission
	return nil, nil
}

func (m *mockAuthClient) GetUserProjectsWithPermission(
	ctx context.Context,
	userID int64,
	permission domain.ModelPermission,
) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	_ = permission
	return nil, nil
}

func (m *mockAuthClient) GetUserAccessibleProjects(ctx context.Context, userID int64) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	return nil, nil
}

func (m *mockAuthClient) GetUserAccessibleOrganizations(ctx context.Context, userID int64) ([]types.UUID, error) {
	_ = ctx
	_ = userID
	return nil, nil
}

func (m *mockAuthClient) GetOrgUnitsUserHasPermission(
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

func (m *mockAuthClient) ResolveAdminScope(userID int64) (apipm.AdminScope, error) {
	_ = userID
	// 返回空的 AdminScope，测试中可以根据需要扩展
	return apipm.NewAdminScopeInfo(nil, 0)
}

// TestModelRepoService_checkSetModelRecommendPermissions 测试 checkSetModelRecommendPermissions 函数
func TestModelRepoService_checkSetModelRecommendPermissions(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name               string
		userID             int64
		inManagementMode   bool
		isPlatformAdmin    bool
		isPlatformAdminErr error
		expectedError      codes.ErrorCode
		expectedMsg        string
		shouldSucceed      bool
	}{
		{
			name:             "成功：平台管理员在管理模式下",
			userID:           100,
			inManagementMode: true,
			isPlatformAdmin:  true,
			shouldSucceed:    true,
		},
		{
			name:             "失败：userID为空",
			userID:           0,
			inManagementMode: true,
			isPlatformAdmin:  true,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "userID cannot be empty",
			shouldSucceed:    false,
		},
		{
			name:             "失败：userID为负数",
			userID:           -1,
			inManagementMode: true,
			isPlatformAdmin:  true,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "userID cannot be empty",
			shouldSucceed:    false,
		},
		{
			name:             "失败：非管理模式下",
			userID:           100,
			inManagementMode: false,
			isPlatformAdmin:  true,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "model recommendation can only be set in management mode",
			shouldSucceed:    false,
		},
		{
			name:             "失败：非平台管理员",
			userID:           100,
			inManagementMode: true,
			isPlatformAdmin:  false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "only platform administrators can set model recommend status",
			shouldSucceed:    false,
		},
		{
			name:               "失败：IsPlatformAdmin返回错误",
			userID:             100,
			inManagementMode:   true,
			isPlatformAdmin:    false,
			isPlatformAdminErr: errors.New("database error"),
			expectedError:      codes.UnknownInternalError,
			expectedMsg:        "failed to check admin permission",
			shouldSucceed:      false,
		},
		{
			name:             "失败：非平台管理员且在非管理模式下（优先检查管理模式）",
			userID:           100,
			inManagementMode: false,
			isPlatformAdmin:  false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "model recommendation can only be set in management mode",
			shouldSucceed:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 创建 mock auth client
			mockAuth := &mockAuthClient{
				isPlatformAdminResult: tt.isPlatformAdmin,
				isPlatformAdminError:  tt.isPlatformAdminErr,
			}

			// 创建 service 实例
			service := &ModelRepoService{
				authClient: mockAuth,
			}

			// 调用被测试的函数
			err := service.checkSetModelRecommendPermissions(ctx, tt.userID, tt.inManagementMode)

			// 验证结果
			if tt.shouldSucceed {
				require.NoError(t, err, "Expected no error but got: %v", err)
			} else {
				require.Error(t, err, "Expected error but got none")
				rpcErr := &pkgerrors.RPCError{}
				ok := errors.As(err, &rpcErr)
				require.True(t, ok, "Expected RPCError but got: %T", err)
				assert.Equal(t, tt.expectedError, rpcErr.ErrorCode, "Error code mismatch")
				if tt.expectedMsg != "" {
					assert.Contains(t, rpcErr.Error(), tt.expectedMsg, "Error message should contain expected text")
				}
			}
		})
	}
}

// TestModelRepoService_checkUserMembership 测试 checkUserMembership 函数
func TestModelRepoService_checkUserMembership(t *testing.T) {
	tests := []struct {
		name             string
		userID           int64
		orgUUID          types.UUID
		projectUUID      types.UUID
		inManagementMode bool
		expectedError    codes.ErrorCode
		expectedMsg      string
		shouldSucceed    bool
	}{
		// 管理模式测试（已废弃，不再跳过检查）
		{
			name:             "管理模式：仍然检查成员关系（如果ID不为空）",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			inManagementMode: true,
			shouldSucceed:    true,
		},
		{
			name:             "管理模式：仍然检查成员关系（如果ID不为空）",
			userID:           100,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			inManagementMode: true,
			shouldSucceed:    true,
		},
		// userID 验证测试
		{
			name:             "失败：userID为空",
			userID:           0,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			inManagementMode: false,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "userID cannot be empty",
			shouldSucceed:    false,
		},
		{
			name:             "失败：userID为负数",
			userID:           -1,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			inManagementMode: false,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "userID cannot be empty",
			shouldSucceed:    false,
		},
		// ID为空时跳过检查测试
		{
			name:             "成功：orgUUID为空，跳过组织检查",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "成功：projectUUID为空，跳过项目检查",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			inManagementMode: false,
			shouldSucceed:    true,
		},
		// 组织成员检查测试
		{
			name:             "成功：orgUUID不为空，用户是组织成员",
			userID:           100,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.UUID{},
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "失败：orgUUID不为空，用户不是组织成员",
			userID:           999,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.UUID{},
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "does not have permission to access",
			shouldSucceed:    false,
		},
		{
			name:             "失败：orgUUID不为空，检查成员关系时出错",
			userID:           200,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.UUID{},
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "failed to check organization membership",
			shouldSucceed:    false,
		},
		// 项目成员检查测试
		{
			name:             "成功：projectUUID不为空，用户是项目成员",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "失败：projectUUID不为空，用户不是项目成员",
			userID:           999,
			orgUUID:          types.UUID{},
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "does not have permission to access",
			shouldSucceed:    false,
		},
		{
			name:             "失败：projectUUID不为空，检查成员关系时出错",
			userID:           200,
			orgUUID:          types.UUID{},
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "failed to check project membership",
			shouldSucceed:    false,
		},
		// 组合场景测试
		{
			name:             "成功：orgUUID和projectUUID都有值，用户都是成员",
			userID:           100,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "失败：orgUUID和projectUUID都有值，用户不是组织成员",
			userID:           999,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "does not have permission to access",
			shouldSucceed:    false,
		},
		{
			name:             "成功：orgUUID和projectUUID都为空，跳过所有检查",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "成功：orgUUID和projectUUID都有值且用户都是成员",
			userID:           100,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			inManagementMode: false,
			shouldSucceed:    true,
		},
		// 项目冻结场景测试（failOnNonActive=true）
		// 注意：由于简化了错误处理，不再区分"不是成员"和"冻结"两种情况
		// 统一返回"无权限，不是成员或者项目处于无法操作的状态"
		{
			name:             "失败：项目被冻结，用户是项目成员但项目不活跃",
			userID:           300,
			orgUUID:          types.UUID{},
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000004"),
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "does not have permission to access",
			shouldSucceed:    false,
		},
		{
			name:             "失败：组织被冻结，用户是组织成员但组织不活跃",
			userID:           300,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000003"),
			projectUUID:      types.UUID{},
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "does not have permission to access",
			shouldSucceed:    false,
		},
		{
			name:             "失败：项目被冻结，用户是项目成员但项目不活跃（failOnNonActive=true）",
			userID:           300,
			orgUUID:          types.UUID{},
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000004"),
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "does not have permission to access",
			shouldSucceed:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 创建 mock auth client
			mockAuth := &mockAuthClient{}

			// 创建 service 实例
			service := &ModelRepoService{
				authClient: mockAuth,
			}

			// 调用被测试的函数
			// 对于项目冻结场景的测试，使用 failOnNonActive=true
			failOnNonActive := false
			if tt.name == "失败：项目被冻结，用户是项目成员但项目不活跃" ||
				tt.name == "失败：组织被冻结，用户是组织成员但组织不活跃" ||
				tt.name == "失败：项目被冻结，用户是项目成员但项目不活跃（failOnNonActive=true）" {
				failOnNonActive = true
			}
			err := service.checkUserMembership(
				tt.userID,
				tt.orgUUID,
				tt.projectUUID,
				tt.inManagementMode,
				failOnNonActive,
			)

			// 验证结果
			if tt.shouldSucceed {
				require.NoError(t, err, "Expected no error but got: %v", err)
			} else {
				require.Error(t, err, "Expected error but got none")
				rpcErr := &pkgerrors.RPCError{}
				ok := errors.As(err, &rpcErr)
				require.True(t, ok, "Expected RPCError but got: %T", err)
				assert.Equal(t, tt.expectedError, rpcErr.ErrorCode, "Error code mismatch")
				if tt.expectedMsg != "" {
					assert.Contains(t, rpcErr.Error(), tt.expectedMsg, "Error message should contain expected text")
				}
			}
		})
	}
}

// TestModelRepoService_checkCreateModelPermissions_DisallowManagementMode 管理模式（代管）下禁止创建模型
func TestModelRepoService_checkCreateModelPermissions_DisallowManagementMode(t *testing.T) {
	mockAuth := &mockAuthClient{}
	svc := &ModelRepoService{authClient: mockAuth}
	orgUUID := types.MustParseUUID("00000000-0000-0000-0000-000000000001")
	projectUUID := types.MustParseUUID("00000000-0000-0000-0000-000000000002")

	err := svc.checkCreateModelPermissions(100, orgUUID, projectUUID, true)
	require.Error(t, err)
	var rpcErr *pkgerrors.RPCError
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Error(), "creating models is not allowed in management mode")
}
