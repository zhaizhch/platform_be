package service

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
)

// TestConvertPBPagingRequestToPB_Nil 测试当 paging 为 nil 时返回 nil
func TestConvertPBPagingRequestToPB_Nil(t *testing.T) {
	result := convertPBPagingRequestToPB(nil)
	assert.Nil(t, result, "should return nil when input is nil")
}

// TestConvertPBPagingRequestToPB_WithPageSizeMinusOne 测试当 pageSize 为 -1 时原样返回
func TestConvertPBPagingRequestToPB_WithPageSizeMinusOne(t *testing.T) {
	req := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: -1,
		Sort:     string(types.APISortKeyCreatedAt),
		Order:    types.SortOrderDesc,
	}
	result := convertPBPagingRequestToPB(req)

	assert.NotNil(t, result, "should not return nil")
	assert.Equal(t, req, result, "should return the same pointer")
	assert.Equal(t, int32(-1), result.PageSize, "pageSize should be -1")
	assert.Equal(t, string(types.APISortKeyCreatedAt), result.Sort, "sort should be preserved")
	assert.Equal(t, types.SortOrderDesc, result.Order, "order should be preserved")
}

// TestConvertPBPagingRequestToPB_WithNormalPaging 测试正常分页参数时原样返回
func TestConvertPBPagingRequestToPB_WithNormalPaging(t *testing.T) {
	req := &pbcommon.PagingRequest{
		Page:     2,
		PageSize: 20,
		Sort:     string(types.APISortKeyUpdatedAt),
		Order:    types.SortOrderAsc,
	}
	result := convertPBPagingRequestToPB(req)

	assert.NotNil(t, result, "should not return nil")
	assert.Equal(t, req, result, "should return the same pointer")
	assert.Equal(t, int32(2), result.Page, "page should be preserved")
	assert.Equal(t, int32(20), result.PageSize, "pageSize should be preserved")
	assert.Equal(t, string(types.APISortKeyUpdatedAt), result.Sort, "sort should be preserved")
	assert.Equal(t, types.SortOrderAsc, result.Order, "order should be preserved")
}

// TestConvertPBPagingRequestToPB_EmptyRequest 测试空请求时原样返回
func TestConvertPBPagingRequestToPB_EmptyRequest(t *testing.T) {
	req := &pbcommon.PagingRequest{}
	result := convertPBPagingRequestToPB(req)

	assert.NotNil(t, result, "should not return nil")
	assert.Equal(t, req, result, "should return the same pointer")
}

func TestConvertAPIRecommendedModelListItemToPB_WithRecommendScore(t *testing.T) {
	now := time.Now()
	score := int32(88)
	item := &api.RecommendedModelListItem{
		Model: &api.Model{
			ID:          "550e8400-e29b-41d4-a716-446655440001",
			Name:        "rec-model",
			Category:    types.ModelCategoryNLP,
			Type:        types.ModelTypeLLM,
			Usages:      []api.Usage{types.UsageTextGeneration},
			Language:    types.LanguageCNEN,
			CreatorID:   10001,
			Builtin:     true,
			Recommended: true,
			State:       types.ModelStateAvailable,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		RecommendedAt:  &now,
		RecommendScore: &score,
	}

	out := ConvertAPIRecommendedModelListItemToPB(item)
	assert.NotNil(t, out)
	assert.NotNil(t, out.Model)
	assert.Equal(t, int32(88), out.GetRecommendScore())
}
