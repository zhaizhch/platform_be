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
	_ = userID
	_ = organizationID
	_ = failOnNonActive
	return false, nil
}

func (m *mockAuthClient) IsProjectMember(userID int64, projectID types.UUID, failOnNonActive bool) (bool, error) {
	_ = userID
	_ = projectID
	_ = failOnNonActive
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
