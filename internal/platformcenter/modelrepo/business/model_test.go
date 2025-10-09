package business

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
				OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440001"),
			},
			expectedType: types.OwnerTypeOrganization,
			description:  "只有组织ID时应该是组织级",
		},
		{
			name: "项目级共享模型",
			apiModel: &api.Model{
				OwnerID:        nil,
				ProjectID:      stringPtr("550e8400-e29b-41d4-a716-446655440002"),
				OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440001"),
			},
			expectedType: types.OwnerTypeProject,
			description:  "有项目和组织ID时应该是项目级",
		},
		{
			name: "个人级模型",
			apiModel: &api.Model{
				OwnerID:        int64Ptr(12345),
				ProjectID:      stringPtr("550e8400-e29b-41d4-a716-446655440002"),
				OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440001"),
			},
			expectedType: types.OwnerTypeUser,
			description:  "所有ID都有时应该是个人级",
		},
		{
			name: "只有拥有者ID",
			apiModel: &api.Model{
				OwnerID:        int64Ptr(12345),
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

// TestModelBusiness_BatchEnrichNamesWithExternalAPIs 测试批量名称补全功能
func TestModelBusiness_BatchEnrichNamesWithExternalAPIs(t *testing.T) {
	business := &modelBusiness{}
	ctx := context.Background()

	tests := []struct {
		name      string
		apiModels []*api.Model
		expected  map[string]string // modelID -> expected names
	}{
		{
			name:      "空模型列表",
			apiModels: []*api.Model{},
			expected:  map[string]string{},
		},
		{
			name: "单个模型名称补全",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440000",
					CreatorID:      12345,
					OwnerID:        int64Ptr(67890),
					OwnerType:      types.OwnerTypeUser, // 私人模型
					OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440001"),
					ProjectID:      stringPtr("550e8400-e29b-41d4-a716-446655440002"),
				},
			},
			expected: map[string]string{
				"550e8400-e29b-41d4-a716-446655440000": "User-12345", // CreatorName
			},
		},
		{
			name: "多个模型名称补全",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440000",
					CreatorID:      12345,
					OwnerID:        int64Ptr(67890),
					OwnerType:      types.OwnerTypeUser, // 私人模型
					OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440001"),
					ProjectID:      stringPtr("550e8400-e29b-41d4-a716-446655440002"),
				},
				{
					ID:             "550e8400-e29b-41d4-a716-446655440003",
					CreatorID:      11111,
					OwnerID:        int64Ptr(22222),
					OwnerType:      types.OwnerTypeUser, // 私人模型
					OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440004"),
					ProjectID:      stringPtr("550e8400-e29b-41d4-a716-446655440005"),
				},
			},
			expected: map[string]string{
				"550e8400-e29b-41d4-a716-446655440000": "User-12345",
				"550e8400-e29b-41d4-a716-446655440003": "User-11111",
			},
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
			expected: map[string]string{
				"550e8400-e29b-41d4-a716-446655440000": "User-12345",
			},
		},
		{
			name: "私人模型名称补全",
			apiModels: []*api.Model{
				{
					ID:             "550e8400-e29b-41d4-a716-446655440001",
					CreatorID:      12345,
					OwnerID:        int64Ptr(67890),
					OwnerType:      types.OwnerTypeUser, // 私人模型
					OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440001"),
					ProjectID:      stringPtr("550e8400-e29b-41d4-a716-446655440002"),
				},
			},
			expected: map[string]string{
				"550e8400-e29b-41d4-a716-446655440001": "User-12345",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 调用批量名称补全方法
			err := business.batchEnrichNamesWithExternalAPIs(ctx, tt.apiModels)

			// 验证没有错误
			require.NoError(t, err)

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
	business := &modelBusiness{}
	ctx := context.Background()

	model := &api.Model{
		ID:             "550e8400-e29b-41d4-a716-446655440000",
		CreatorID:      12345,
		OwnerID:        int64Ptr(67890),
		OwnerType:      types.OwnerTypeUser, // 设置为私人模型
		OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440001"),
		ProjectID:      stringPtr("550e8400-e29b-41d4-a716-446655440002"),
	}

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

// 辅助函数
func stringPtr(s string) *string {
	return &s
}

func int64Ptr(i int64) *int64 {
	return &i
}
