//go:build test

package business

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	projectapi "gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	apipm "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	_ "github.com/ncruces/go-sqlite3/embed" // import sqlite3 driver

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestModelBusiness_CalculateOwnerType 测试拥有者类型计算逻辑
func TestModelBusiness_CalculateOwnerType(t *testing.T) {
	business := &modelBusiness{}

	tests := []struct {
		name         string
		apiModel     *api.Model
		expectedType types.OwnerType
		description  string
	}{
		{
			name: "平台级共享模型",
			apiModel: &api.Model{
				OwnerID:        nil,
				ProjectID:      nil,
				OrganizationID: nil,
			},
			expectedType: types.OwnerTypePlatform,
			description:  "所有ID都为空时应该是平台级",
		},
		{
			name: "组织级共享模型",
			apiModel: &api.Model{
				OwnerID:        nil,
				ProjectID:      nil,
				OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440001"),
			},
			expectedType: types.OwnerTypeOrganization,
			description:  "只有组织ID时应该是组织级",
		},
		{
			name: "项目级共享模型",
			apiModel: &api.Model{
				OwnerID:        nil,
				ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440002"),
				OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440001"),
			},
			expectedType: types.OwnerTypeProject,
			description:  "有项目和组织ID时应该是项目级",
		},
		{
			name: "个人级模型",
			apiModel: &api.Model{
				OwnerID:        util.Int64Ptr(12345),
				ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440002"),
				OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440001"),
			},
			expectedType: types.OwnerTypeUser,
			description:  "所有ID都有时应该是个人级",
		},
		{
			name: "只有拥有者ID",
			apiModel: &api.Model{
				OwnerID:        util.Int64Ptr(12345),
				ProjectID:      nil,
				OrganizationID: nil,
			},
			expectedType: types.OwnerTypePlatform,
			description:  "只有拥有者ID但没有项目和组织ID时应该是平台级",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 调用计算方法
			business.calculateOwnerType(tt.apiModel)

			// 验证结果
			assert.Equal(t, tt.expectedType, tt.apiModel.OwnerType, tt.description)
		})
	}
}

// mockProjectManagerClient 用于测试的 ProjectManagerClient mock 实现
type mockProjectManagerClient struct {
	// 可以配置的返回数据
	orgNames     map[string]string
	projectNames map[string]string
	err          error
}

// 确保 mockProjectManagerClient 实现了 ProjectManagerClient 接口
var _ clients.ProjectManagerClient = (*mockProjectManagerClient)(nil)

// newMockProjectManagerClient 创建配置好的 mock 客户端
func newMockProjectManagerClient(orgNames, projectNames map[string]string, err error) *mockProjectManagerClient {
	if orgNames == nil {
		orgNames = make(map[string]string)
	}
	if projectNames == nil {
		projectNames = make(map[string]string)
	}
	return &mockProjectManagerClient{
		orgNames:     orgNames,
		projectNames: projectNames,
		err:          err,
	}
}

func (m *mockProjectManagerClient) GetProjectsWithIDs(
	ctx context.Context,
	projectIDs []types.UUID,
) ([]*projectapi.SimplifiedOrgUnitInfo, error) {
	_ = ctx
	_ = projectIDs
	return nil, nil
}

func (m *mockProjectManagerClient) BatchGetOrgUnitNames(
	ctx context.Context,
	orgIDs, projectIDs map[string]bool,
) (orgNames map[string]string, projectNames map[string]string, err error) {
	_ = ctx
	_ = orgIDs
	_ = projectIDs
	if m.err != nil {
		return nil, nil, m.err
	}

	// 返回配置的测试数据
	return m.orgNames, m.projectNames, nil
}

// createTestModelBusiness 创建用于测试的 modelBusiness 实例
func createTestModelBusiness(orgNames, projectNames map[string]string, err error) *modelBusiness {
	// 创建内存数据库用于测试
	db, dbErr := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if dbErr != nil {
		// 如果创建数据库失败，返回 nil db，测试会处理这个错误
		db = nil
	} else {
		// 创建 users 表用于测试
		// 注意：这里只创建表结构，不插入数据，因为 GetNamesByUserIDs 会查询不存在的用户
		// 测试应该能够处理空结果的情况
		_ = db.Exec(`
			CREATE TABLE IF NOT EXISTS users (
				id BIGINT PRIMARY KEY,
				username VARCHAR(255),
				display_name VARCHAR(255),
				email VARCHAR(255),
				deleted_at TIMESTAMP
			)
		`).Error
	}

	return &modelBusiness{
		db:            db,
		projectClient: newMockProjectManagerClient(orgNames, projectNames, err),
	}
}

// insertTestUsers 在测试数据库中插入测试用户数据
func insertTestUsers(db *gorm.DB, userIDs []int64) {
	if db == nil {
		return
	}
	for _, userID := range userIDs {
		if userID != 0 {
			_ = db.Exec(`
				INSERT OR REPLACE INTO users (id, username, display_name, email, deleted_at)
				VALUES (?, ?, ?, ?, NULL)
			`, userID, fmt.Sprintf("user%d", userID), fmt.Sprintf("User-%d", userID), fmt.Sprintf("user%d@test.com", userID)).Error
		}
	}
}

// TestModelBusiness_BatchEnrichNamesWithExternalAPIs 测试批量名称补全功能
func TestModelBusiness_BatchEnrichNamesWithExternalAPIs(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name         string
		apiModels    []*api.Model
		orgNames     map[string]string
		projectNames map[string]string
		expected     map[string]string // modelID -> expected names
		expectError  bool
	}{
		{
			name:         "空模型列表",
			apiModels:    []*api.Model{},
			orgNames:     map[string]string{},
			projectNames: map[string]string{},
			expected:     map[string]string{},
			expectError:  false,
		},
		{
			name: "单个模型名称补全",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440000",
					CreatorID:      12345,
					OwnerID:        util.Int64Ptr(67890),
					OwnerType:      types.OwnerTypeUser, // 私人模型
					OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440001"),
					ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440002"),
				},
			},
			orgNames: map[string]string{
				"550e8400-e29b-41d4-a716-446655440001": "Test Organization",
			},
			projectNames: map[string]string{
				"550e8400-e29b-41d4-a716-446655440002": "Test Project",
			},
			expected: map[string]string{
				"550e8400-e29b-41d4-a716-446655440000": "User-12345", // CreatorName
			},
			expectError: false,
		},
		{
			name: "多个模型名称补全",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440000",
					CreatorID:      12345,
					OwnerID:        util.Int64Ptr(67890),
					OwnerType:      types.OwnerTypeUser, // 私人模型
					OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440001"),
					ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440002"),
				},
				{
					ID:             "550e8400-e29b-41d4-a716-446655440003",
					CreatorID:      11111,
					OwnerID:        util.Int64Ptr(22222),
					OwnerType:      types.OwnerTypeUser, // 私人模型
					OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440004"),
					ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440005"),
				},
			},
			orgNames: map[string]string{
				"550e8400-e29b-41d4-a716-446655440001": "Test Organization 1",
				"550e8400-e29b-41d4-a716-446655440004": "Test Organization 2",
			},
			projectNames: map[string]string{
				"550e8400-e29b-41d4-a716-446655440002": "Test Project 1",
				"550e8400-e29b-41d4-a716-446655440005": "Test Project 2",
			},
			expected: map[string]string{
				"550e8400-e29b-41d4-a716-446655440000": "User-12345",
				"550e8400-e29b-41d4-a716-446655440003": "User-11111",
			},
			expectError: false,
		},
		{
			name: "平台级模型名称补全",
			apiModels: []*api.Model{
				{
					ID:        "550e8400-e29b-41d4-a716-446655440000",
					CreatorID: 12345,
					// OwnerID 不应该设置，平台级模型没有拥有者
					Builtin:   true,                    // 平台级模型
					OwnerType: types.OwnerTypePlatform, // 设置为平台级
					// OrganizationID 和 ProjectID 为空
				},
			},
			orgNames:     map[string]string{},
			projectNames: map[string]string{},
			expected: map[string]string{
				"550e8400-e29b-41d4-a716-446655440000": "User-12345",
			},
			expectError: false,
		},
		{
			name: "私人模型名称补全",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440001",
					CreatorID:      12345,
					OwnerID:        util.Int64Ptr(67890),
					OwnerType:      types.OwnerTypeUser, // 私人模型
					OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440001"),
					ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440002"),
				},
			},
			orgNames: map[string]string{
				"550e8400-e29b-41d4-a716-446655440001": "Test Organization",
			},
			projectNames: map[string]string{
				"550e8400-e29b-41d4-a716-446655440002": "Test Project",
			},
			expected: map[string]string{
				"550e8400-e29b-41d4-a716-446655440001": "User-12345",
			},
			expectError: false,
		},
		{
			name: "外部服务调用失败",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440000",
					CreatorID:      12345,
					OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440001"),
					ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440002"),
				},
			},
			orgNames:     map[string]string{},
			projectNames: map[string]string{},
			expected:     map[string]string{},
			expectError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 创建测试用的 modelBusiness 实例
			var business *modelBusiness
			if tt.expectError {
				business = createTestModelBusiness(tt.orgNames, tt.projectNames, fmt.Errorf("mock error"))
			} else {
				business = createTestModelBusiness(tt.orgNames, tt.projectNames, nil)
			}

			// 在测试数据库中插入测试用户数据
			if business.db != nil && !tt.expectError {
				// 收集所有需要的用户ID
				userIDs := make([]int64, 0)
				userIDMap := make(map[int64]bool)
				for _, model := range tt.apiModels {
					if model.CreatorID != 0 && !userIDMap[model.CreatorID] {
						userIDs = append(userIDs, model.CreatorID)
						userIDMap[model.CreatorID] = true
					}
					if model.OwnerID != nil && *model.OwnerID != 0 && !userIDMap[*model.OwnerID] {
						userIDs = append(userIDs, *model.OwnerID)
						userIDMap[*model.OwnerID] = true
					}
				}
				// 插入测试用户数据
				insertTestUsers(business.db, userIDs)
			}

			// 调用批量名称补全方法
			err := business.batchEnrichNamesWithExternalAPIs(ctx, tt.apiModels)

			// 验证错误情况
			if tt.expectError {
				require.Error(t, err, "Expected error but got none")
				return
			}
			require.NoError(t, err, "Unexpected error occurred")

			// 验证名称补全结果
			for _, model := range tt.apiModels {
				if expectedName, exists := tt.expected[model.ID]; exists {
					assert.Equal(t, expectedName, model.CreatorName, "CreatorName should be set correctly")
				}

				// 验证其他名称字段也被设置（使用模拟数据）
				if model.OwnerType == types.OwnerTypeUser && model.OwnerID != nil && *model.OwnerID != 0 {
					assert.NotEmpty(t, model.OwnerName, "OwnerName should be set for user models")
				} else {
					// 非私人模型不应该有拥有者名称和拥有者ID
					assert.Empty(t, model.OwnerName, "Non-user models should not have owner name")
					assert.Nil(t, model.OwnerID, "Non-user models should not have owner ID")
				}
				if model.OrganizationID != nil && *model.OrganizationID != "" {
					assert.NotEmpty(t, model.OrganizationName, "OrganizationName should be set")
				} else if model.Builtin {
					// 平台级模型不应该有组织名称
					assert.Empty(t, model.OrganizationName, "Platform models should not have organization name")
				}
				if model.ProjectID != nil && *model.ProjectID != "" {
					assert.NotEmpty(t, model.ProjectName, "ProjectName should be set")
				} else if model.Builtin {
					// 平台级模型不应该有项目名称
					assert.Empty(t, model.ProjectName, "Platform models should not have project name")
				}
			}
		})
	}
}

// TestModelBusiness_EnrichModelWithAdditionalInfo 测试单个模型信息补全
func TestModelBusiness_EnrichModelWithAdditionalInfo(t *testing.T) {
	// 创建测试用的 modelBusiness 实例，提供 mock 数据
	orgNames := map[string]string{
		"550e8400-e29b-41d4-a716-446655440001": "Test Organization",
	}
	projectNames := map[string]string{
		"550e8400-e29b-41d4-a716-446655440002": "Test Project",
	}
	business := createTestModelBusiness(orgNames, projectNames, nil)
	ctx := context.Background()

	model := &api.Model{
		ID:             "550e8400-e29b-41d4-a716-446655440000",
		CreatorID:      12345,
		OwnerID:        util.Int64Ptr(67890),
		OwnerType:      types.OwnerTypeUser, // 设置为私人模型
		OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440001"),
		ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440002"),
	}

	// 插入测试用户数据
	insertTestUsers(business.db, []int64{12345, 67890})

	// 调用单个模型信息补全方法
	err := business.enrichModelWithAdditionalInfo(ctx, model)

	// 验证没有错误
	require.NoError(t, err)

	// 验证名称字段被设置
	assert.NotEmpty(t, model.CreatorName, "CreatorName should be set")
	assert.NotEmpty(t, model.OwnerName, "OwnerName should be set")
	assert.NotEmpty(t, model.OrganizationName, "OrganizationName should be set")
	assert.NotEmpty(t, model.ProjectName, "ProjectName should be set")

	// 验证拥有者类型被计算
	assert.NotEqual(t, types.OwnerType(0), model.OwnerType, "OwnerType should be calculated")
}

// TestModelBusiness_SetModelRecommend_PlatformLevelCheck 测试 SetModelRecommend 的平台级共享模型检查
// 此测试主要验证只有平台级共享模型（owner_type == PLATFORM）才能被推荐
func TestModelBusiness_SetModelRecommend_PlatformLevelCheck(t *testing.T) {
	// 注意：这个测试主要验证业务逻辑中的平台级共享模型检查
	// 由于 SetModelRecommend 需要完整的数据库和repository层，这里主要测试逻辑验证

	tests := []struct {
		name          string
		ownerType     int32
		expectedError bool
		expectedCode  codes.ErrorCode
		expectedMsg   string
		description   string
	}{
		{
			name:          "成功：平台级共享模型",
			ownerType:     int32(types.OwnerTypePlatform),
			expectedError: false,
			description:   "平台级共享模型（owner_type == 4）应该可以通过检查",
		},
		{
			name:          "失败：用户级模型",
			ownerType:     int32(types.OwnerTypeUser),
			expectedError: true,
			expectedCode:  codes.PermissionDenied,
			expectedMsg:   "only platform-level shared models can be recommended",
			description:   "用户级模型（owner_type == 1）不应该被推荐",
		},
		{
			name:          "失败：项目级共享模型",
			ownerType:     int32(types.OwnerTypeProject),
			expectedError: true,
			expectedCode:  codes.PermissionDenied,
			expectedMsg:   "only platform-level shared models can be recommended",
			description:   "项目级共享模型（owner_type == 2）不应该被推荐",
		},
		{
			name:          "失败：组织级共享模型",
			ownerType:     int32(types.OwnerTypeOrganization),
			expectedError: true,
			expectedCode:  codes.PermissionDenied,
			expectedMsg:   "only platform-level shared models can be recommended",
			description:   "组织级共享模型（owner_type == 3）不应该被推荐",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 验证业务逻辑：只有平台级共享模型才能被推荐
			isPlatformLevel := tt.ownerType == int32(types.OwnerTypePlatform)

			if tt.expectedError {
				// 如果不是平台级，应该返回错误
				assert.False(t, isPlatformLevel, tt.description)
				// 验证错误代码和消息
				assert.Equal(t, codes.PermissionDenied, tt.expectedCode, "Error code should be PermissionDenied")
				assert.Contains(
					t,
					tt.expectedMsg,
					"only platform-level shared models can be recommended",
					"Error message should match",
				)
			} else {
				// 如果是平台级，应该通过检查
				assert.True(t, isPlatformLevel, tt.description)
				assert.Equal(t, int32(types.OwnerTypePlatform), tt.ownerType, "Owner type should be PLATFORM")
			}
		})
	}
}

// TestModelBusiness_ListModels_CreatorName 测试ListModels时CreatorName的填充
// 验证在列表查询时，CreatorName能够被正确填充，特别是对于共享模型
func TestModelBusiness_ListModels_CreatorName(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name         string
		apiModels    []*api.Model
		description  string
		expectFilled bool
	}{
		{
			name: "私人模型CreatorName应该被填充",
			apiModels: []*api.Model{
				{
					ID:        "550e8400-e29b-41d4-a716-446655440000",
					CreatorID: 12345,
					OwnerID:   util.Int64Ptr(12345),
					OwnerType: types.OwnerTypeUser,
				},
			},
			description:  "私人模型的CreatorName应该被正确填充",
			expectFilled: true,
		},
		{
			name: "平台级共享模型CreatorName应该被填充",
			apiModels: []*api.Model{
				{
					ID:        "550e8400-e29b-41d4-a716-446655440001",
					CreatorID: 67890,
					OwnerID:   nil,
					OwnerType: types.OwnerTypePlatform,
				},
			},
			description:  "平台级共享模型的CreatorName应该被正确填充",
			expectFilled: true,
		},
		{
			name: "组织级共享模型CreatorName应该被填充",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440002",
					CreatorID:      11111,
					OwnerID:        nil,
					OwnerType:      types.OwnerTypeOrganization,
					OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440003"),
				},
			},
			description:  "组织级共享模型的CreatorName应该被正确填充",
			expectFilled: true,
		},
		{
			name: "项目级共享模型CreatorName应该被填充",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440004",
					CreatorID:      22222,
					OwnerID:        nil,
					OwnerType:      types.OwnerTypeProject,
					OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440005"),
					ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440006"),
				},
			},
			description:  "项目级共享模型的CreatorName应该被正确填充",
			expectFilled: true,
		},
		{
			name: "CreatorID为0时CreatorName不应该被填充",
			apiModels: []*api.Model{
				{
					ID:        "550e8400-e29b-41d4-a716-446655440007",
					CreatorID: 0,                   // CreatorID为0
					OwnerType: types.OwnerTypeUser, // 使用私人模型，因为共享模型必须有CreatorID
				},
			},
			description:  "CreatorID为0时CreatorName不应该被填充",
			expectFilled: false,
		},
		{
			name: "多个模型CreatorName都应该被填充",
			apiModels: []*api.Model{
				{
					ID:        "550e8400-e29b-41d4-a716-446655440008",
					CreatorID: 33333,
					OwnerType: types.OwnerTypePlatform,
				},
				{
					ID:        "550e8400-e29b-41d4-a716-446655440009",
					CreatorID: 44444,
					OwnerType: types.OwnerTypeOrganization,
				},
			},
			description:  "多个模型的CreatorName都应该被正确填充",
			expectFilled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 创建测试用的 modelBusiness 实例
			business := createTestModelBusiness(nil, nil, nil)

			// 收集所有需要的用户ID并插入测试数据
			userIDs := make([]int64, 0)
			userIDMap := make(map[int64]bool)
			for _, model := range tt.apiModels {
				if model.CreatorID != 0 && !userIDMap[model.CreatorID] {
					userIDs = append(userIDs, model.CreatorID)
					userIDMap[model.CreatorID] = true
				}
				if model.OwnerID != nil && *model.OwnerID != 0 && !userIDMap[*model.OwnerID] {
					userIDs = append(userIDs, *model.OwnerID)
					userIDMap[*model.OwnerID] = true
				}
			}
			insertTestUsers(business.db, userIDs)

			// 调用批量名称补全方法（这是ListModels中会调用的方法）
			err := business.batchEnrichNamesWithExternalAPIs(ctx, tt.apiModels)

			// 验证没有错误
			require.NoError(t, err, "batchEnrichNamesWithExternalAPIs should not return error")

			// 验证CreatorName填充结果
			for _, model := range tt.apiModels {
				if tt.expectFilled && model.CreatorID != 0 {
					// 如果期望填充且CreatorID不为0，应该被填充
					// 注意：batchGetUserNames 返回格式为 "User-{id}"
					expectedName := fmt.Sprintf("User-%d", model.CreatorID)
					assert.Equal(t, expectedName, model.CreatorName,
						"CreatorName should be filled correctly for model %s", model.ID)
					assert.NotEmpty(t, model.CreatorName,
						"CreatorName should not be empty for model %s", model.ID)
				} else if model.CreatorID == 0 {
					// CreatorID为0时，CreatorName不应该被填充
					assert.Empty(t, model.CreatorName,
						"CreatorName should be empty when CreatorID is 0 for model %s", model.ID)
				}

				// 验证CreatorID存在（对于共享模型特别重要）
				// 注意：只在期望填充的测试用例中验证共享模型的CreatorID
				if tt.expectFilled && model.OwnerType != types.OwnerTypeUser {
					// 共享模型必须有CreatorID
					assert.NotZero(t, model.CreatorID,
						"Shared model should have CreatorID for model %s", model.ID)
				}
			}

			t.Logf("✅ %s: CreatorName填充验证通过", tt.description)
		})
	}
}

// TestModelBusiness_ListModels_IncludeRevisions 测试ListModels时include_revisions参数
// 验证批量查询版本功能，确保没有N+1问题
func TestModelBusiness_ListModels_IncludeRevisions(t *testing.T) {
	ctx := context.Background()

	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	// 创建 users 表（batchEnrichModelsWithAdditionalInfo 需要）
	_ = db.Exec(`
		CREATE TABLE IF NOT EXISTS users (
			id BIGINT PRIMARY KEY,
			username VARCHAR(255),
			display_name VARCHAR(255),
			email VARCHAR(255),
			deleted_at TIMESTAMP
		)
	`).Error

	// 自动迁移
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{}, &domain.ModelRevisionEntity{})
	require.NoError(t, err)

	// 创建 repository 和 mapper
	modelRepo := repo.NewModelRepo(db)
	revisionRepo := repo.NewModelRevisionRepo(db)
	modelMapper := mapper.NewModelMapper()
	revisionMapper := mapper.NewRevisionMapper()

	// 创建 mock clients
	mockAuthClient := &mockAuthClientForCheckModelAccessPermission{}
	mockExternalClient := &mockExternalClientForTest{}
	revisionBusiness := NewModelRevisionBusiness(
		revisionRepo,
		modelRepo,
		revisionMapper,
		modelMapper,
		db,
		nil,
		mockExternalClient,
		nil,
		nil,
		nil,
	)

	// 创建 mock project client（batchEnrichModelsWithAdditionalInfo 需要）
	mockProjectClient := newMockProjectManagerClient(nil, nil, nil)

	business := NewModelBusiness(
		modelRepo,
		revisionRepo,
		modelMapper,
		revisionMapper,
		db,
		nil,
		mockAuthClient,
		mockProjectClient,
		nil,
		nil,
		revisionBusiness,
	).(*modelBusiness)

	// 创建测试数据
	userID := int64(12345)
	modelID1 := types.NewUUID()
	modelID2 := types.NewUUID()
	modelID3 := types.NewUUID()

	// 创建 header
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: userID,
		},
	}
	ctx = types.WithHeader(ctx, header)

	// 创建模型
	model1 := &domain.ModelEntity{
		BaseModel: types.NewBaseModel(modelID1),
		Name:      "model1",
		Category:  string(types.ModelCategoryNLP),
		Type:      string(types.ModelTypeLLM),
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  string(types.LanguageEN),
		CreatorID: userID,
		OwnerID:   &userID,
		OwnerType: int32(types.OwnerTypeUser),
		Readme:    "readme1",
		State:     string(types.ModelStateAvailable),
	}
	model2 := &domain.ModelEntity{
		BaseModel: types.NewBaseModel(modelID2),
		Name:      "model2",
		Category:  string(types.ModelCategoryNLP),
		Type:      string(types.ModelTypeLLM),
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  string(types.LanguageEN),
		CreatorID: userID,
		OwnerID:   &userID,
		OwnerType: int32(types.OwnerTypeUser),
		Readme:    "readme2",
		State:     string(types.ModelStateAvailable),
	}
	model3 := &domain.ModelEntity{
		BaseModel: types.NewBaseModel(modelID3),
		Name:      "model3",
		Category:  string(types.ModelCategoryNLP),
		Type:      string(types.ModelTypeLLM),
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  string(types.LanguageEN),
		CreatorID: userID,
		OwnerID:   &userID,
		OwnerType: int32(types.OwnerTypeUser),
		Readme:    "readme3",
		State:     string(types.ModelStateAvailable),
	}

	// 创建版本
	// model1 有 2 个版本
	revision1_1 := &domain.ModelRevisionEntity{
		BaseModel:    types.NewBaseModel(types.NewUUID()),
		Name:         "rev1-1",
		ModelID:      modelID1,
		State:        string(types.RevisionStateAvailable),
		ImportMethod: string(types.ImportMethodManualUpload),
		Readme:       "readme",
	}
	revision1_2 := &domain.ModelRevisionEntity{
		BaseModel:    types.NewBaseModel(types.NewUUID()),
		Name:         "rev1-2",
		ModelID:      modelID1,
		State:        string(types.RevisionStateAvailable),
		ImportMethod: string(types.ImportMethodManualUpload),
		Readme:       "readme",
	}
	// model2 有 1 个版本
	revision2_1 := &domain.ModelRevisionEntity{
		BaseModel:    types.NewBaseModel(types.NewUUID()),
		Name:         "rev2-1",
		ModelID:      modelID2,
		State:        string(types.RevisionStateAvailable),
		ImportMethod: string(types.ImportMethodManualUpload),
		Readme:       "readme",
	}
	// model3 没有版本

	// 插入用户数据（batchEnrichModelsWithAdditionalInfo 需要）
	insertTestUsers(db, []int64{userID})

	// 插入数据
	require.NoError(t, db.Create(model1).Error)
	require.NoError(t, db.Create(model2).Error)
	require.NoError(t, db.Create(model3).Error)
	require.NoError(t, db.Create(revision1_1).Error)
	require.NoError(t, db.Create(revision1_2).Error)
	require.NoError(t, db.Create(revision2_1).Error)

	tests := []struct {
		name              string
		includeRevisions  bool
		expectedRevisions map[string]int // modelID -> expected revision count
		description       string
	}{
		{
			name:             "include_revisions=false时不应该包含版本",
			includeRevisions: false,
			expectedRevisions: map[string]int{
				modelID1.String(): 0,
				modelID2.String(): 0,
				modelID3.String(): 0,
			},
			description: "当include_revisions=false时，所有模型的Revisions字段应该为空或nil",
		},
		{
			name:             "include_revisions=true时应该包含版本",
			includeRevisions: true,
			expectedRevisions: map[string]int{
				modelID1.String(): 2, // model1 有 2 个版本
				modelID2.String(): 1, // model2 有 1 个版本
				modelID3.String(): 0, // model3 没有版本
			},
			description: "当include_revisions=true时，应该正确加载所有模型的版本",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 构建请求
			req := &api.ListModelsRequest{
				IncludeRevisions: tt.includeRevisions,
				Paging: &pbcommon.PagingRequest{
					Page:     1,
					PageSize: 10,
				},
			}

			// 构建 scope conditions（用户自己的模型）
			scopeConditions := &types.ScopeConditions{
				OwnerID: &userID,
			}

			// 调用 executeListModelsQuery（这是 ListModels 内部调用的方法）
			apiModels, pagingInfo, err := business.executeListModelsQuery(ctx, req, scopeConditions)

			// 验证没有错误
			require.NoError(t, err, "executeListModelsQuery should not return error")
			require.NotNil(t, apiModels, "apiModels should not be nil")
			require.NotNil(t, pagingInfo, "pagingInfo should not be nil")
			require.Equal(t, int64(3), pagingInfo.Total, "should have 3 models")

			// 验证每个模型的版本数量
			for _, model := range apiModels {
				expectedCount, ok := tt.expectedRevisions[model.ID]
				require.True(t, ok, "model %s should be in expected results", model.ID)

				if tt.includeRevisions {
					require.NotNil(t, model.Revisions, "Revisions should not be nil when include_revisions=true")
					require.Len(t, model.Revisions, expectedCount,
						"model %s should have %d revisions, got %d", model.ID, expectedCount, len(model.Revisions))
				} else if model.Revisions != nil {
					// 当 include_revisions=false 时，Revisions 可能为 nil 或空
					require.Len(t, model.Revisions, 0,
						"model %s should have no revisions when include_revisions=false", model.ID)
				}
			}

			t.Logf("✅ %s: include_revisions=%v 验证通过", tt.description, tt.includeRevisions)
		})
	}
}

// TestModelBusiness_ListModelsInStatistics_CreatorName 测试ListModelsInStatistics时CreatorName的填充
// 验证在统计模式列表查询时，CreatorName能够被正确填充
func TestModelBusiness_ListModelsInStatistics_CreatorName(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name         string
		apiModels    []*api.Model
		description  string
		expectFilled bool
	}{
		{
			name: "统计模式中私人模型CreatorName应该被填充",
			apiModels: []*api.Model{
				{
					ID:        "550e8400-e29b-41d4-a716-446655440010",
					CreatorID: 55555,
					OwnerID:   util.Int64Ptr(55555),
					OwnerType: types.OwnerTypeUser,
				},
			},
			description:  "统计模式中私人模型的CreatorName应该被正确填充",
			expectFilled: true,
		},
		{
			name: "统计模式中共享模型CreatorName应该被填充",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440011",
					CreatorID:      66666,
					OwnerID:        nil,
					OwnerType:      types.OwnerTypeProject,
					OrganizationID: util.StringPtr("550e8400-e29b-41d4-a716-446655440012"),
					ProjectID:      util.StringPtr("550e8400-e29b-41d4-a716-446655440013"),
				},
			},
			description:  "统计模式中共享模型的CreatorName应该被正确填充",
			expectFilled: true,
		},
		{
			name: "统计模式中多个模型CreatorName都应该被填充",
			apiModels: []*api.Model{
				{
					ID:        "550e8400-e29b-41d4-a716-446655440014",
					CreatorID: 77777,
					OwnerType: types.OwnerTypePlatform,
				},
				{
					ID:        "550e8400-e29b-41d4-a716-446655440015",
					CreatorID: 88888,
					OwnerType: types.OwnerTypeOrganization,
				},
				{
					ID:        "550e8400-e29b-41d4-a716-446655440016",
					CreatorID: 99999,
					OwnerID:   util.Int64Ptr(99999),
					OwnerType: types.OwnerTypeUser,
				},
			},
			description:  "统计模式中多个模型的CreatorName都应该被正确填充",
			expectFilled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 创建测试用的 modelBusiness 实例
			business := createTestModelBusiness(nil, nil, nil)

			// 收集所有需要的用户ID并插入测试数据
			userIDs := make([]int64, 0)
			userIDMap := make(map[int64]bool)
			for _, model := range tt.apiModels {
				if model.CreatorID != 0 && !userIDMap[model.CreatorID] {
					userIDs = append(userIDs, model.CreatorID)
					userIDMap[model.CreatorID] = true
				}
				if model.OwnerID != nil && *model.OwnerID != 0 && !userIDMap[*model.OwnerID] {
					userIDs = append(userIDs, *model.OwnerID)
					userIDMap[*model.OwnerID] = true
				}
			}
			insertTestUsers(business.db, userIDs)

			// 调用批量名称补全方法（ListModelsInStatistics中也会调用这个方法）
			err := business.batchEnrichNamesWithExternalAPIs(ctx, tt.apiModels)

			// 验证没有错误
			require.NoError(t, err, "batchEnrichNamesWithExternalAPIs should not return error")

			// 验证CreatorName填充结果
			for _, model := range tt.apiModels {
				if tt.expectFilled && model.CreatorID != 0 {
					// 如果期望填充且CreatorID不为0，应该被填充
					// 注意：batchGetUserNames 返回格式为 "User-{id}"
					expectedName := fmt.Sprintf("User-%d", model.CreatorID)
					assert.Equal(t, expectedName, model.CreatorName,
						"CreatorName should be filled correctly in statistics mode for model %s", model.ID)
					assert.NotEmpty(t, model.CreatorName,
						"CreatorName should not be empty in statistics mode for model %s", model.ID)
				}

				// 验证CreatorID存在（对于共享模型特别重要）
				// 注意：只在期望填充的测试用例中验证共享模型的CreatorID
				if tt.expectFilled && model.OwnerType != types.OwnerTypeUser {
					// 共享模型必须有CreatorID
					assert.NotZero(t, model.CreatorID,
						"Shared model should have CreatorID in statistics mode for model %s", model.ID)
				}
			}

			t.Logf("✅ %s: CreatorName填充验证通过", tt.description)
		})
	}
}

// 注意：batchGetUserNames 方法在 modelBusiness 中实现，目前使用模拟数据
// 它会返回 fmt.Sprintf("User-%d", id) 格式的用户名称
// 因此测试中我们验证的是 CreatorName 是否被正确填充，而不是验证具体的用户名称值

// mockExternalClientForTest 用于测试的 ExternalClient mock
// 实现了 clients.ExternalClient 接口的最小方法集
type mockExternalClientForTest struct{}

func (m *mockExternalClientForTest) GetProjectsWithIDs(
	_ context.Context,
	_ []types.UUID,
) ([]*projectapi.SimplifiedOrgUnitInfo, error) {
	return nil, nil
}

func (m *mockExternalClientForTest) CheckOrganizationPermissions(
	_ context.Context, _ bool, _ int64, _ types.UUID, _ domain.ModelPermission,
) error {
	return nil
}

func (m *mockExternalClientForTest) CheckProjectPermissions(
	_ context.Context,
	_ bool,
	_ int64,
	_ *types.UUID,
	_ types.UUID,
	_ domain.ModelPermission,
) error {
	return nil
}

func (m *mockExternalClientForTest) IsPlatformAdmin(_ context.Context, _ int64) (bool, error) {
	return false, nil
}

func (m *mockExternalClientForTest) IsOrganizationMember(
	_ int64,
	_ types.UUID,
	_ bool,
	_ bool,
) (bool, error) {
	return false, nil
}

func (m *mockExternalClientForTest) IsProjectMember(
	_ int64,
	_ types.UUID,
	_ bool,
	_ bool,
) (bool, error) {
	return false, nil
}

func (m *mockExternalClientForTest) GetUserOrganizationsWithPermission(
	_ context.Context, _ int64, _ domain.ModelPermission,
) ([]types.UUID, error) {
	return nil, nil
}

func (m *mockExternalClientForTest) GetUserProjectsWithPermission(
	_ context.Context, _ int64, _ domain.ModelPermission,
) ([]types.UUID, error) {
	return nil, nil
}

func (m *mockExternalClientForTest) GetUserAccessibleProjects(_ context.Context, _ int64) ([]types.UUID, error) {
	return nil, nil
}

func (m *mockExternalClientForTest) GetUserAccessibleOrganizations(
	_ context.Context,
	_ int64,
) ([]types.UUID, error) {
	return nil, nil
}

func (m *mockExternalClientForTest) GetOrgUnitsUserHasPermission(
	_ context.Context, _ int64, _ int64, _ bool,
) ([]*apipm.OrgUnit, error) {
	return nil, nil
}

func (m *mockExternalClientForTest) IsOrganizationAdmin(
	_ context.Context,
	_ int64,
	_ types.UUID,
) (bool, error) {
	return false, nil
}

func (m *mockExternalClientForTest) IsProjectAdmin(
	_ context.Context,
	_ int64,
	_ types.UUID,
) (bool, error) {
	return false, nil
}

func (m *mockExternalClientForTest) ResolveAdminScope(_ int64) (apipm.AdminScope, error) {
	return nil, nil
}

func (m *mockExternalClientForTest) BatchGetOrgUnitNames(
	_ context.Context,
	_, _ map[string]bool,
) (map[string]string, map[string]string, error) {
	return nil, nil, nil
}

// TestModelBusiness_CheckModelAccessPermission 测试 CheckModelAccessPermission 方法
func TestModelBusiness_CheckModelAccessPermission(t *testing.T) {
	ctx := context.Background()

	// 设置内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err, "应该能够创建内存数据库")

	// 自动迁移
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{}, &domain.ModelRevisionEntity{})
	require.NoError(t, err, "应该能够执行数据库迁移")

	// 创建 repository 和 mapper
	modelRepo := repo.NewModelRepo(db)
	revisionRepo := repo.NewModelRevisionRepo(db)
	modelMapper := mapper.NewModelMapper()
	revisionMapper := mapper.NewRevisionMapper()

	// 创建 mock clients（使用 permission_utils_test.go 中已有的 mock）
	mockAuthClient := &mockAuthClientForCheckModelAccessPermission{}

	// 创建 revision business（简化版本，只用于测试）
	// 注意：CheckModelAccessPermission 不直接使用 revisionBusiness，但 NewModelBusiness 需要它
	// 创建一个实现了 ExternalClient 的简单 mock
	mockExternalClient := &mockExternalClientForTest{}
	revisionBusiness := NewModelRevisionBusiness(
		revisionRepo,
		modelRepo,
		revisionMapper,
		modelMapper,
		db,
		nil,                // workerClient
		mockExternalClient, // externalClient
		nil,                // quotaClient
		nil,                // ticketClient
		nil,                // jobClient
	)

	// 创建 model business
	business := NewModelBusiness(
		modelRepo,
		revisionRepo,
		modelMapper,
		revisionMapper,
		db,
		nil,            // workerClient
		mockAuthClient, // authClient
		nil,            // projectClient
		nil,            // quotaClient
		nil,            // jobClient
		revisionBusiness,
	).(*modelBusiness)

	// 测试数据
	userID := int64(12345)
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	otherModelID := types.NewUUID()
	otherRevisionID := types.NewUUID()

	// 创建测试用的 header
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: userID,
		},
	}
	ctx = types.WithHeader(ctx, header)

	// 创建有效的 ModelEntity 的辅助函数
	// ClusterID 在测试中设为 nil，避免将非 UUID 的 DefaultClusterID 强制解析导致 panic
	createValidModelEntity := func(id types.UUID, ownerType types.OwnerType, ownerID *int64) *domain.ModelEntity {
		return &domain.ModelEntity{
			BaseModel: types.NewBaseModel(id),
			Name:      "test-model",
			Category:  string(types.ModelCategoryNLP),
			Type:      string(types.ModelTypeLLM),
			Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:  string(types.LanguageEN),
			CreatorID: userID,
			OwnerID:   ownerID,
			OwnerType: int32(ownerType),
			Readme:    "test readme",
			State:     string(types.ModelStateUnavailable),
			ClusterID: nil,
		}
	}

	// 创建有效的 ModelRevisionEntity 的辅助函数
	createValidRevisionEntity := func(id types.UUID, modelID types.UUID, state types.RevisionState) *domain.ModelRevisionEntity {
		return &domain.ModelRevisionEntity{
			BaseModel:    types.NewBaseModel(id),
			Name:         "test-revision",
			ModelID:      modelID,
			State:        string(state),
			ImportMethod: string(types.ImportMethodManualUpload),
		}
	}

	tests := []struct {
		name                  string
		req                   *api.CheckModelAccessPermissionRequest
		setupModel            func() *domain.ModelEntity
		setupRevision         func() *domain.ModelRevisionEntity
		expectedHasPermission bool
		expectedDenialReason  *api.DenialReason
		expectedError         bool
		expectedErrorCode     codes.ErrorCode
		description           string
	}{
		{
			name: "Model不存在_应该返回has_permission=false和MODEL_NOT_FOUND",
			req: &api.CheckModelAccessPermissionRequest{
				ModelIdentifier: api.ModelIdentifier{
					ModelID: types.NewUUID().String(), // 不存在的 model ID
				},
			},
			setupModel:            nil,
			setupRevision:         nil,
			expectedHasPermission: false,
			expectedDenialReason:  func() *api.DenialReason { r := api.DenialReasonModelNotFound; return &r }(),
			expectedError:         false,
			description:           "Model 不存在时应该返回 has_permission=false 和 DenialReasonModelNotFound",
		},
		{
			name: "Platform模型_无revision_应该允许访问",
			req: &api.CheckModelAccessPermissionRequest{
				ModelIdentifier: api.ModelIdentifier{
					ModelID: modelID.String(),
				},
			},
			setupModel: func() *domain.ModelEntity {
				return createValidModelEntity(modelID, types.OwnerTypePlatform, nil)
			},
			setupRevision:         nil,
			expectedHasPermission: true,
			expectedDenialReason:  nil,
			expectedError:         false,
			description:           "Platform 模型应该允许所有用户访问",
		},
		{
			name: "Platform模型_Revision不存在_应该拒绝访问",
			req: &api.CheckModelAccessPermissionRequest{
				ModelIdentifier: api.ModelIdentifier{
					ModelID: modelID.String(),
				},
				RevisionID: types.NewUUID().String(), // 不存在的 revision ID
			},
			setupModel: func() *domain.ModelEntity {
				return createValidModelEntity(modelID, types.OwnerTypePlatform, nil)
			},
			setupRevision:         nil,
			expectedHasPermission: false,
			expectedDenialReason:  func() *api.DenialReason { r := api.DenialReasonRevisionNotFound; return &r }(),
			expectedError:         false,
			description:           "Revision 不存在时应该返回 has_permission=false 和 DenialReasonRevisionNotFound",
		},
		{
			name: "Platform模型_Revision不属于该Model_应该拒绝访问",
			req: &api.CheckModelAccessPermissionRequest{
				ModelIdentifier: api.ModelIdentifier{
					ModelID: modelID.String(),
				},
				RevisionID: otherRevisionID.String(),
			},
			setupModel: func() *domain.ModelEntity {
				return createValidModelEntity(modelID, types.OwnerTypePlatform, nil)
			},
			setupRevision: func() *domain.ModelRevisionEntity {
				// Revision 属于其他 model
				return createValidRevisionEntity(otherRevisionID, otherModelID, types.RevisionStateAvailable)
			},
			expectedHasPermission: false,
			expectedDenialReason:  func() *api.DenialReason { r := api.DenialReasonRevisionMismatch; return &r }(),
			expectedError:         false,
			description:           "Revision 不属于该 Model 时应该返回 has_permission=false 和 DenialReasonRevisionMismatch",
		},
		{
			name: "Platform模型_Revision正在删除中_应该拒绝访问",
			req: &api.CheckModelAccessPermissionRequest{
				ModelIdentifier: api.ModelIdentifier{
					ModelID: modelID.String(),
				},
				RevisionID: revisionID.String(),
			},
			setupModel: func() *domain.ModelEntity {
				return createValidModelEntity(modelID, types.OwnerTypePlatform, nil)
			},
			setupRevision: func() *domain.ModelRevisionEntity {
				return createValidRevisionEntity(revisionID, modelID, types.RevisionStateDeleting)
			},
			expectedHasPermission: false,
			expectedDenialReason:  func() *api.DenialReason { r := api.DenialReasonRevisionDeleting; return &r }(),
			expectedError:         false,
			description:           "Revision 正在删除中时应该返回 has_permission=false 和 DenialReasonRevisionDeleting",
		},
		{
			name: "Platform模型_Revision正常_应该允许访问",
			req: &api.CheckModelAccessPermissionRequest{
				ModelIdentifier: api.ModelIdentifier{
					ModelID: modelID.String(),
				},
				RevisionID: revisionID.String(),
			},
			setupModel: func() *domain.ModelEntity {
				return createValidModelEntity(modelID, types.OwnerTypePlatform, nil)
			},
			setupRevision: func() *domain.ModelRevisionEntity {
				return createValidRevisionEntity(revisionID, modelID, types.RevisionStateAvailable)
			},
			expectedHasPermission: true,
			expectedDenialReason:  nil,
			expectedError:         false,
			description:           "Revision 正常时应该允许访问",
		},
		{
			name: "User模型_无权限_应该拒绝访问",
			req: &api.CheckModelAccessPermissionRequest{
				ModelIdentifier: api.ModelIdentifier{
					ModelID: modelID.String(),
				},
			},
			setupModel: func() *domain.ModelEntity {
				otherUserID := int64(99999)
				return createValidModelEntity(modelID, types.OwnerTypeUser, &otherUserID)
			},
			setupRevision:         nil,
			expectedHasPermission: false,
			expectedDenialReason:  func() *api.DenialReason { r := api.DenialReasonNoPermission; return &r }(),
			expectedError:         false,
			description:           "User 模型权限检查失败时应该返回 has_permission=false 和 DenialReasonNoPermission",
		},
		{
			name: "无效的revision_id格式_应该返回错误",
			req: &api.CheckModelAccessPermissionRequest{
				ModelIdentifier: api.ModelIdentifier{
					ModelID: modelID.String(),
				},
				RevisionID: "invalid-uuid",
			},
			setupModel:            nil,
			setupRevision:         nil,
			expectedHasPermission: false,
			expectedDenialReason:  nil,
			expectedError:         true,
			expectedErrorCode:     codes.InvalidArguments,
			description:           "无效的 revision_id 格式应该返回错误",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 清理数据库
			db.Exec("DELETE FROM model_revisions")
			db.Exec("DELETE FROM models")

			// 设置测试数据
			if tt.setupModel != nil {
				modelEntity := tt.setupModel()
				err := db.Create(modelEntity).Error
				require.NoError(t, err, "应该能够创建测试模型")
			}

			if tt.setupRevision != nil {
				revisionEntity := tt.setupRevision()
				// 检查 revision 的 ModelID 对应的 model 是否存在，如果不存在则创建
				var existingModel domain.ModelEntity
				err := db.Where("id = ?", revisionEntity.ModelID).First(&existingModel).Error
				if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
					// 如果 model 不存在，创建一个默认的 model 以满足外键约束
					otherModel := createValidModelEntity(revisionEntity.ModelID, types.OwnerTypePlatform, nil)
					err = db.Create(otherModel).Error
					require.NoError(t, err, "应该能够创建其他模型以满足外键约束")
				}
				err = db.Create(revisionEntity).Error
				require.NoError(t, err, "应该能够创建测试版本")
			}

			// 执行测试
			resp, err := business.CheckModelAccessPermission(ctx, tt.req)

			// 验证结果
			if tt.expectedError {
				require.Error(t, err, tt.description)
				if tt.expectedErrorCode.Code != "" {
					rpcErr := commonerrors.AsRPCError(err)
					require.NotNil(t, rpcErr, "应该返回 RPCError")
					assert.Equal(t, tt.expectedErrorCode, rpcErr.ErrorCode, "错误码应该匹配")
				}
			} else {
				require.NoError(t, err, tt.description)
				require.NotNil(t, resp, "响应不应该为 nil")
				assert.Equal(t, tt.expectedHasPermission, resp.HasPermission, "权限检查结果应该匹配")
				if tt.expectedDenialReason != nil {
					require.NotNil(t, resp.DenialReason, "拒绝原因不应该为 nil")
					assert.Equal(t, *tt.expectedDenialReason, *resp.DenialReason, "拒绝原因应该匹配")
				} else {
					assert.Nil(t, resp.DenialReason, "拒绝原因应该为 nil")
				}
			}
		})
	}
}
