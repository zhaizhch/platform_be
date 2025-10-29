package business

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
				var rpcErr *errors.RPCError
				require.True(t, errors.AsRPCError(err) != nil, "期望返回RPCError类型")
				rpcErr = errors.AsRPCError(err)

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
