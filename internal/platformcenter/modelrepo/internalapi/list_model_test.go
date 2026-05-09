//go:build test

package internalapi

import (
	"context"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	_ "github.com/ncruces/go-sqlite3/embed"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func apiUsages(u ...api.Usage) []api.Usage { return u }

// TestListModels_Success 测试成功批量查询模型
func TestListModels_Success(t *testing.T) {
	ctx := context.Background()

	// 创建内存数据库用于测试
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	assert.NoError(t, err)

	// 创建测试数据
	orgID1 := types.NewUUID()
	projectID1 := types.NewUUID()
	userID1 := int64(1)

	modelID1 := types.NewUUID()
	modelID2 := types.NewUUID()
	modelID3 := types.NewUUID()

	models := []*domain.ModelEntity{
		{
			BaseModel: types.BaseModel{
				ID:        modelID1,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			Name:           "model-1",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeLLM),
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       string(types.LanguageEN),
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      int32(types.OwnerTypeUser),
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          string(types.ModelStateAvailable),
			Readme:         "Test model 1",
		},
		{
			BaseModel: types.BaseModel{
				ID:        modelID2,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			Name:           "model-2",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeEmbedding),
			Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
			Language:       string(types.LanguageCN),
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      int32(types.OwnerTypeUser),
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          string(types.ModelStateAvailable),
			Readme:         "Test model 2",
		},
		{
			BaseModel: types.BaseModel{
				ID:        modelID3,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			Name:           "model-3",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeLLM),
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       string(types.LanguageEN),
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      int32(types.OwnerTypeUser),
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          string(types.ModelStateAvailable),
			Readme:         "Test model 3",
		},
	}

	// 插入测试数据
	for _, model := range models {
		if err := db.Create(model).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	// 调用函数，查询前两个模型
	modelIDs := []types.UUID{modelID1, modelID2}
	response, err := ListModels(ctx, db, modelIDs)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, response)
	assert.NotNil(t, response.Models)
	assert.Equal(t, 2, len(response.Models))

	// 验证返回的模型ID
	returnedIDs := make(map[string]bool)
	for _, model := range response.Models {
		returnedIDs[model.ID] = true
	}
	assert.True(t, returnedIDs[modelID1.String()], "Model 1 should be returned")
	assert.True(t, returnedIDs[modelID2.String()], "Model 2 should be returned")
	assert.False(t, returnedIDs[modelID3.String()], "Model 3 should not be returned")
}

// TestListModels_EmptyResult 测试空结果
func TestListModels_EmptyResult(t *testing.T) {
	ctx := context.Background()

	// 创建内存数据库用于测试
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	assert.NoError(t, err)

	// 查询不存在的模型ID
	nonExistentID := types.NewUUID()
	modelIDs := []types.UUID{nonExistentID}
	response, err := ListModels(ctx, db, modelIDs)

	// 验证结果 - 应该返回空列表，不报错
	assert.NoError(t, err)
	assert.NotNil(t, response)
	assert.NotNil(t, response.Models)
	assert.Equal(t, 0, len(response.Models))
}

// TestListModels_EmptyInput 测试空输入
func TestListModels_EmptyInput(t *testing.T) {
	ctx := context.Background()

	// 创建内存数据库用于测试
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	assert.NoError(t, err)

	// 调用函数，传入空的模型ID列表
	response, err := ListModels(ctx, db, []types.UUID{})

	// 验证结果 - 应该返回空列表，不报错
	assert.NoError(t, err)
	assert.NotNil(t, response)
	assert.NotNil(t, response.Models)
	assert.Equal(t, 0, len(response.Models))
}

// TestListModels_FilterSoftDeleted 测试过滤软删除的模型
func TestListModels_FilterSoftDeleted(t *testing.T) {
	ctx := context.Background()

	// 创建内存数据库用于测试
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	assert.NoError(t, err)

	// 创建测试数据
	orgID1 := types.NewUUID()
	projectID1 := types.NewUUID()
	userID1 := int64(1)

	modelID1 := types.NewUUID()
	modelID2 := types.NewUUID()

	// 创建未删除的模型
	model1 := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:           "model-1",
		Category:       string(types.ModelCategoryNLP),
		Type:           string(types.ModelTypeLLM),
		Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:       string(types.LanguageEN),
		CreatorID:      userID1,
		OwnerID:        &userID1,
		OwnerType:      int32(types.OwnerTypeUser),
		OrganizationID: &orgID1,
		ProjectID:      &projectID1,
		State:          string(types.ModelStateAvailable),
		Readme:         "Test model 1",
	}

	// 创建已软删除的模型
	now := time.Now()
	model2 := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID2,
			CreatedAt: time.Now().Add(-24 * time.Hour),
			UpdatedAt: now,
			DeletedAt: gorm.DeletedAt{
				Time:  now,
				Valid: true,
			},
		},
		Name:           "model-2",
		Category:       string(types.ModelCategoryNLP),
		Type:           string(types.ModelTypeLLM),
		Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:       string(types.LanguageEN),
		CreatorID:      userID1,
		OwnerID:        &userID1,
		OwnerType:      int32(types.OwnerTypeUser),
		OrganizationID: &orgID1,
		ProjectID:      &projectID1,
		State:          string(types.ModelStateAvailable),
		Readme:         "Test model 2",
	}

	// 插入测试数据
	if err := db.Create(model1).Error; err != nil {
		t.Fatalf("Failed to create test model 1: %v", err)
	}
	if err := db.Create(model2).Error; err != nil {
		t.Fatalf("Failed to create test model 2: %v", err)
	}

	// 查询两个模型ID
	modelIDs := []types.UUID{modelID1, modelID2}
	response, err := ListModels(ctx, db, modelIDs)

	// 验证结果 - 应该只返回未删除的模型
	assert.NoError(t, err)
	assert.NotNil(t, response)
	assert.NotNil(t, response.Models)
	assert.Equal(t, 1, len(response.Models))
	assert.Equal(t, modelID1.String(), response.Models[0].ID)
}

// TestListModels_PartialMatch 测试部分匹配
func TestListModels_PartialMatch(t *testing.T) {
	ctx := context.Background()

	// 创建内存数据库用于测试
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	assert.NoError(t, err)

	// 创建测试数据
	orgID1 := types.NewUUID()
	projectID1 := types.NewUUID()
	userID1 := int64(1)

	modelID1 := types.NewUUID()
	modelID2 := types.NewUUID()
	nonExistentID := types.NewUUID()

	models := []*domain.ModelEntity{
		{
			BaseModel: types.BaseModel{
				ID:        modelID1,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			Name:           "model-1",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeLLM),
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       string(types.LanguageEN),
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      int32(types.OwnerTypeUser),
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          string(types.ModelStateAvailable),
			Readme:         "Test model 1",
		},
		{
			BaseModel: types.BaseModel{
				ID:        modelID2,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			Name:           "model-2",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeEmbedding),
			Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
			Language:       string(types.LanguageCN),
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      int32(types.OwnerTypeUser),
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          string(types.ModelStateAvailable),
			Readme:         "Test model 2",
		},
	}

	// 插入测试数据
	for _, model := range models {
		if err := db.Create(model).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	// 查询存在的和不存在的模型ID
	modelIDs := []types.UUID{modelID1, modelID2, nonExistentID}
	response, err := ListModels(ctx, db, modelIDs)

	// 验证结果 - 应该只返回存在的模型
	assert.NoError(t, err)
	assert.NotNil(t, response)
	assert.NotNil(t, response.Models)
	assert.Equal(t, 2, len(response.Models))

	// 验证返回的模型ID
	returnedIDs := make(map[string]bool)
	for _, model := range response.Models {
		returnedIDs[model.ID] = true
	}
	assert.True(t, returnedIDs[modelID1.String()], "Model 1 should be returned")
	assert.True(t, returnedIDs[modelID2.String()], "Model 2 should be returned")
	assert.False(t, returnedIDs[nonExistentID.String()], "Non-existent model should not be returned")
}

// TestListModelsResponse_Structure 测试响应结构
func TestListModelsResponse_Structure(t *testing.T) {
	// 测试响应结构体的基本功能
	modelID1 := types.NewUUID()
	modelID2 := types.NewUUID()

	models := []*api.Model{
		{
			ID:        modelID1.String(),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
			Name:      "test-model-1",
			Type:      types.ModelTypeLLM,
			Usages:    apiUsages(types.UsageTextGeneration),
			Language:  types.LanguageEN,
			State:     types.ModelStateAvailable,
			Readme:    "Test model 1",
		},
		{
			ID:        modelID2.String(),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
			Name:      "test-model-2",
			Type:      types.ModelTypeEmbedding,
			Usages:    apiUsages(types.UsageFeatureExtraction),
			Language:  types.LanguageCN,
			State:     types.ModelStateAvailable,
			Readme:    "Test model 2",
		},
	}

	response := &ListModelsResponse{
		Models: models,
	}

	// 验证响应结构
	assert.NotNil(t, response)
	assert.Equal(t, 2, len(response.Models))
	assert.Equal(t, "test-model-1", response.Models[0].Name)
	assert.Equal(t, "test-model-2", response.Models[1].Name)
	assert.Equal(t, modelID1.String(), response.Models[0].ID)
	assert.Equal(t, modelID2.String(), response.Models[1].ID)
}

// TestListModels_SingleModel 测试查询单个模型
func TestListModels_SingleModel(t *testing.T) {
	ctx := context.Background()

	// 创建内存数据库用于测试
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	assert.NoError(t, err)

	// 创建测试数据
	orgID1 := types.NewUUID()
	projectID1 := types.NewUUID()
	userID1 := int64(1)

	modelID1 := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:           "single-model",
		Category:       string(types.ModelCategoryNLP),
		Type:           string(types.ModelTypeLLM),
		Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:       string(types.LanguageEN),
		CreatorID:      userID1,
		OwnerID:        &userID1,
		OwnerType:      int32(types.OwnerTypeUser),
		OrganizationID: &orgID1,
		ProjectID:      &projectID1,
		State:          string(types.ModelStateAvailable),
		Readme:         "Single test model",
	}

	// 插入测试数据
	if err := db.Create(model).Error; err != nil {
		t.Fatalf("Failed to create test model: %v", err)
	}

	// 调用函数
	modelIDs := []types.UUID{modelID1}
	response, err := ListModels(ctx, db, modelIDs)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, response)
	assert.NotNil(t, response.Models)
	assert.Equal(t, 1, len(response.Models))
	assert.Equal(t, modelID1.String(), response.Models[0].ID)
	assert.Equal(t, "single-model", response.Models[0].Name)
}
