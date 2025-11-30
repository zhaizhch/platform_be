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
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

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
) (bool, error) {
	_ = failOnNonActive
	// 模拟：userID 100 是 orgID 的成员
	if userID == 100 && organizationID.String() == "00000000-0000-0000-0000-000000000001" {
		return true, nil
	}
	// 模拟：userID 200 检查成员关系时出错
	if userID == 200 {
		return false, errors.New("database error")
	}
	return false, nil
}

func (m *mockAuthClient) IsProjectMember(userID int64, projectID types.UUID, failOnNonActive bool) (bool, error) {
	_ = failOnNonActive
	// 模拟：userID 100 是 projectID 的成员
	if userID == 100 && projectID.String() == "00000000-0000-0000-0000-000000000002" {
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
		requireOrg       bool
		requireProject   bool
		inManagementMode bool
		expectedError    codes.ErrorCode
		expectedMsg      string
		shouldSucceed    bool
	}{
		// 管理模式测试
		{
			name:             "管理模式：跳过所有检查，即使参数不完整",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			requireOrg:       true,
			requireProject:   true,
			inManagementMode: true,
			shouldSucceed:    true,
		},
		{
			name:             "管理模式：跳过所有检查，即使不是成员",
			userID:           999,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			requireOrg:       true,
			requireProject:   true,
			inManagementMode: true,
			shouldSucceed:    true,
		},
		// userID 验证测试
		{
			name:             "失败：userID为空",
			userID:           0,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			requireOrg:       false,
			requireProject:   false,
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
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "userID cannot be empty",
			shouldSucceed:    false,
		},
		// requireOrg 测试
		{
			name:             "失败：requireOrg=true但orgUUID为空",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			requireOrg:       true,
			requireProject:   false,
			inManagementMode: false,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "organizationID cannot be empty",
			shouldSucceed:    false,
		},
		{
			name:             "成功：requireOrg=false，orgUUID为空",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			shouldSucceed:    true,
		},
		// requireProject 测试
		{
			name:             "失败：requireProject=true但projectUUID为空",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			requireOrg:       false,
			requireProject:   true,
			inManagementMode: false,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "projectUUID cannot be empty",
			shouldSucceed:    false,
		},
		{
			name:             "成功：requireProject=false，projectUUID为空",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			shouldSucceed:    true,
		},
		// 组织成员检查测试
		{
			name:             "成功：orgUUID不为空，用户是组织成员",
			userID:           100,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.UUID{},
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "失败：orgUUID不为空，用户不是组织成员",
			userID:           999,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.UUID{},
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "is not a member of organization",
			shouldSucceed:    false,
		},
		{
			name:             "失败：orgUUID不为空，检查成员关系时出错",
			userID:           200,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.UUID{},
			requireOrg:       false,
			requireProject:   false,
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
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "失败：projectUUID不为空，用户不是项目成员",
			userID:           999,
			orgUUID:          types.UUID{},
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "is not a member of project",
			shouldSucceed:    false,
		},
		{
			name:             "失败：projectUUID不为空，检查成员关系时出错",
			userID:           200,
			orgUUID:          types.UUID{},
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "failed to check project membership",
			shouldSucceed:    false,
		},
		// 组合场景测试
		{
			name:             "成功：requireOrg=true, requireProject=true，用户都是成员",
			userID:           100,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			requireOrg:       true,
			requireProject:   true,
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "失败：requireOrg=true, requireProject=true，用户不是组织成员",
			userID:           999,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			requireOrg:       true,
			requireProject:   true,
			inManagementMode: false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "is not a member of organization",
			shouldSucceed:    false,
		},
		{
			name:             "成功：宽松模式，orgUUID和projectUUID都为空",
			userID:           100,
			orgUUID:          types.UUID{},
			projectUUID:      types.UUID{},
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			shouldSucceed:    true,
		},
		{
			name:             "成功：宽松模式，orgUUID和projectUUID都有值且用户都是成员",
			userID:           100,
			orgUUID:          types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			projectUUID:      types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			requireOrg:       false,
			requireProject:   false,
			inManagementMode: false,
			shouldSucceed:    true,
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
			err := service.checkUserMembership(
				tt.userID,
				tt.orgUUID,
				tt.projectUUID,
				tt.requireOrg,
				tt.requireProject,
				tt.inManagementMode,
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
