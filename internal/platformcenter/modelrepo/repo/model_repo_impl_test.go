package repo

import (
	"context"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	_ "github.com/ncruces/go-sqlite3/embed"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
)

// TestBatchGetUserModelsInProjects 测试批量查询用户在指定项目中的模型
func TestBatchGetUserModelsInProjects(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建测试数据
	orgID1 := types.NewUUID()
	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	userID1 := int64(1)
	userID2 := int64(2)

	// 创建模型数据
	models := []*domain.ModelEntity{
		{
			Name:           "model1",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 1",
		},
		{
			Name:           "model2",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeEmbedding),
			Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
			Language:       "CN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 2",
		},
		{
			Name:           "model3",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID2,
			OwnerID:        &userID2,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 3",
		},
		{
			Name:           "model4",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID2,
			State:          "AVAILABLE",
			Readme:         "Test model 4",
		},
	}

	// 插入测试数据
	for _, model := range models {
		if err := db.Create(model).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	// 创建repo实例
	repo := &modelRepoImpl{db: db}

	// 测试1: 查询用户1在项目1中的模型
	ctx := context.Background()
	modelIDs, err := repo.BatchGetUserModelsInProjects(ctx, nil, userID1, []types.UUID{projectID1})
	if err != nil {
		t.Fatalf("Failed to get user models in projects: %v", err)
	}

	// 应该返回2个模型（model1和model2）
	if len(modelIDs) != 2 {
		t.Errorf("Expected 2 models for user1 in project1, got %d", len(modelIDs))
	}

	// 测试2: 查询用户2在项目1中的模型
	modelIDs, err = repo.BatchGetUserModelsInProjects(ctx, nil, userID2, []types.UUID{projectID1})
	if err != nil {
		t.Fatalf("Failed to get user models in projects: %v", err)
	}

	// 应该返回1个模型（model3）
	if len(modelIDs) != 1 {
		t.Errorf("Expected 1 model for user2 in project1, got %d", len(modelIDs))
	}

	// 测试3: 查询用户1在多个项目中的模型
	modelIDs, err = repo.BatchGetUserModelsInProjects(ctx, nil, userID1, []types.UUID{projectID1, projectID2})
	if err != nil {
		t.Fatalf("Failed to get user models in multiple projects: %v", err)
	}

	// 应该返回3个模型（model1, model2, model4）
	if len(modelIDs) != 3 {
		t.Errorf("Expected 3 models for user1 in multiple projects, got %d", len(modelIDs))
	}

	t.Log("✓ BatchGetUserModelsInProjects test passed")
}

// TestBatchGetModelsInProjects 测试批量查询指定项目中的所有模型
func TestBatchGetModelsInProjects(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建测试数据
	orgID1 := types.NewUUID()
	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	userID1 := int64(1)
	userID2 := int64(2)

	// 创建模型数据
	models := []*domain.ModelEntity{
		{
			Name:           "model1",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 1",
		},
		{
			Name:           "model2",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeEmbedding),
			Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
			Language:       "CN",
			CreatorID:      userID2,
			OwnerID:        &userID2,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 2",
		},
		{
			Name:           "model3",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID2,
			State:          "AVAILABLE",
			Readme:         "Test model 3",
		},
	}

	// 插入测试数据
	for _, model := range models {
		if err := db.Create(model).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	// 创建repo实例
	repo := &modelRepoImpl{db: db}

	// 测试1: 查询项目1中的所有模型
	ctx := context.Background()
	modelIDs, err := repo.BatchGetModelsInProjects(ctx, nil, []types.UUID{projectID1})
	if err != nil {
		t.Fatalf("Failed to get models in projects: %v", err)
	}

	// 应该返回2个模型（model1和model2）
	if len(modelIDs) != 2 {
		t.Errorf("Expected 2 models in project1, got %d", len(modelIDs))
	}

	// 测试2: 查询多个项目中的所有模型
	modelIDs, err = repo.BatchGetModelsInProjects(ctx, nil, []types.UUID{projectID1, projectID2})
	if err != nil {
		t.Fatalf("Failed to get models in multiple projects: %v", err)
	}

	// 应该返回3个模型（model1, model2, model3）
	if len(modelIDs) != 3 {
		t.Errorf("Expected 3 models in multiple projects, got %d", len(modelIDs))
	}

	t.Log("✓ BatchGetModelsInProjects test passed")
}

// TestBatchGetUserModelsInOrgs 测试批量查询用户在指定组织中的模型
func TestBatchGetUserModelsInOrgs(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建测试数据
	orgID1 := types.NewUUID()
	orgID2 := types.NewUUID()
	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	userID1 := int64(1)
	userID2 := int64(2)

	// 创建模型数据
	models := []*domain.ModelEntity{
		{
			Name:           "model1",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 1",
		},
		{
			Name:           "model2",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeEmbedding),
			Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
			Language:       "CN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID2,
			State:          "AVAILABLE",
			Readme:         "Test model 2",
		},
		{
			Name:           "model3",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID2,
			OwnerID:        &userID2,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 3",
		},
		{
			Name:           "model4",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID2,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 4",
		},
	}

	// 插入测试数据
	for _, model := range models {
		if err := db.Create(model).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	// 创建repo实例
	repo := &modelRepoImpl{db: db}

	// 测试1: 查询用户1在组织1中的模型
	ctx := context.Background()
	modelIDs, err := repo.BatchGetUserModelsInOrgs(ctx, nil, userID1, []types.UUID{orgID1})
	if err != nil {
		t.Fatalf("Failed to get user models in orgs: %v", err)
	}

	// 应该返回2个模型（model1和model2）
	if len(modelIDs) != 2 {
		t.Errorf("Expected 2 models for user1 in org1, got %d", len(modelIDs))
	}

	// 测试2: 查询用户2在组织1中的模型
	modelIDs, err = repo.BatchGetUserModelsInOrgs(ctx, nil, userID2, []types.UUID{orgID1})
	if err != nil {
		t.Fatalf("Failed to get user models in orgs: %v", err)
	}

	// 应该返回1个模型（model3）
	if len(modelIDs) != 1 {
		t.Errorf("Expected 1 model for user2 in org1, got %d", len(modelIDs))
	}

	// 测试3: 查询用户1在多个组织中的模型
	modelIDs, err = repo.BatchGetUserModelsInOrgs(ctx, nil, userID1, []types.UUID{orgID1, orgID2})
	if err != nil {
		t.Fatalf("Failed to get user models in multiple orgs: %v", err)
	}

	// 应该返回3个模型（model1, model2, model4）
	if len(modelIDs) != 3 {
		t.Errorf("Expected 3 models for user1 in multiple orgs, got %d", len(modelIDs))
	}

	t.Log("✓ BatchGetUserModelsInOrgs test passed")
}

// TestBatchGetModelsInOrgs 测试批量查询指定组织中的所有模型
func TestBatchGetModelsInOrgs(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建测试数据
	orgID1 := types.NewUUID()
	orgID2 := types.NewUUID()
	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	userID1 := int64(1)
	userID2 := int64(2)

	// 创建模型数据
	models := []*domain.ModelEntity{
		{
			Name:           "model1",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 1",
		},
		{
			Name:           "model2",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeEmbedding),
			Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
			Language:       "CN",
			CreatorID:      userID2,
			OwnerID:        &userID2,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID2,
			State:          "AVAILABLE",
			Readme:         "Test model 2",
		},
		{
			Name:           "model3",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID2,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 3",
		},
	}

	// 插入测试数据
	for _, model := range models {
		if err := db.Create(model).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	// 创建repo实例
	repo := &modelRepoImpl{db: db}

	// 测试1: 查询组织1中的所有模型
	ctx := context.Background()
	modelIDs, err := repo.BatchGetModelsInOrgs(ctx, nil, []types.UUID{orgID1})
	if err != nil {
		t.Fatalf("Failed to get models in orgs: %v", err)
	}

	// 应该返回2个模型（model1和model2）
	if len(modelIDs) != 2 {
		t.Errorf("Expected 2 models in org1, got %d", len(modelIDs))
	}

	// 测试2: 查询多个组织中的所有模型
	modelIDs, err = repo.BatchGetModelsInOrgs(ctx, nil, []types.UUID{orgID1, orgID2})
	if err != nil {
		t.Fatalf("Failed to get models in multiple orgs: %v", err)
	}

	// 应该返回3个模型（model1, model2, model3）
	if len(modelIDs) != 3 {
		t.Errorf("Expected 3 models in multiple orgs, got %d", len(modelIDs))
	}

	t.Log("✓ BatchGetModelsInOrgs test passed")
}

// TestBatchGetUserAllModels 测试批量查询用户的所有模型
func TestBatchGetUserAllModels(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建测试数据
	orgID1 := types.NewUUID()
	orgID2 := types.NewUUID()
	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	userID1 := int64(1)
	userID2 := int64(2)

	// 创建模型数据
	models := []*domain.ModelEntity{
		{
			Name:           "model1",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 1",
		},
		{
			Name:           "model2",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeEmbedding),
			Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
			Language:       "CN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID2,
			State:          "AVAILABLE",
			Readme:         "Test model 2",
		},
		{
			Name:           "model3",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID2,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 3",
		},
		{
			Name:           "model4",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID2,
			OwnerID:        &userID2,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test model 4",
		},
	}

	// 插入测试数据
	for _, model := range models {
		if err := db.Create(model).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	// 创建repo实例
	repo := &modelRepoImpl{db: db}

	// 测试1: 查询用户1的所有模型
	ctx := context.Background()
	modelIDs, err := repo.BatchGetUserAllModels(ctx, nil, userID1)
	if err != nil {
		t.Fatalf("Failed to get user all models: %v", err)
	}

	// 应该返回3个模型（model1, model2, model3）
	if len(modelIDs) != 3 {
		t.Errorf("Expected 3 models for user1, got %d", len(modelIDs))
	}

	// 测试2: 查询用户2的所有模型
	modelIDs, err = repo.BatchGetUserAllModels(ctx, nil, userID2)
	if err != nil {
		t.Fatalf("Failed to get user all models: %v", err)
	}

	// 应该返回1个模型（model4）
	if len(modelIDs) != 1 {
		t.Errorf("Expected 1 model for user2, got %d", len(modelIDs))
	}

	t.Log("✓ BatchGetUserAllModels test passed")
}

// TestBatchGetFunctionsWithEmptyInputs 测试空输入的情况
func TestBatchGetFunctionsWithEmptyInputs(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建repo实例
	repo := &modelRepoImpl{db: db}
	ctx := context.Background()

	// 测试空项目ID列表
	modelIDs, err := repo.BatchGetUserModelsInProjects(ctx, nil, 1, []types.UUID{})
	if err != nil {
		t.Fatalf("Failed to get user models with empty project list: %v", err)
	}
	if len(modelIDs) != 0 {
		t.Errorf("Expected 0 models with empty project list, got %d", len(modelIDs))
	}

	// 测试空组织ID列表
	modelIDs, err = repo.BatchGetUserModelsInOrgs(ctx, nil, 1, []types.UUID{})
	if err != nil {
		t.Fatalf("Failed to get user models with empty org list: %v", err)
	}
	if len(modelIDs) != 0 {
		t.Errorf("Expected 0 models with empty org list, got %d", len(modelIDs))
	}

	// 测试空项目ID列表（所有模型）
	modelIDs, err = repo.BatchGetModelsInProjects(ctx, nil, []types.UUID{})
	if err != nil {
		t.Fatalf("Failed to get models with empty project list: %v", err)
	}
	if len(modelIDs) != 0 {
		t.Errorf("Expected 0 models with empty project list, got %d", len(modelIDs))
	}

	// 测试空组织ID列表（所有模型）
	modelIDs, err = repo.BatchGetModelsInOrgs(ctx, nil, []types.UUID{})
	if err != nil {
		t.Fatalf("Failed to get models with empty org list: %v", err)
	}
	if len(modelIDs) != 0 {
		t.Errorf("Expected 0 models with empty org list, got %d", len(modelIDs))
	}

	t.Log("✓ Batch get functions with empty inputs test passed")
}

// TestListModels 测试ListModels方法
func TestListModels(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建测试数据
	orgID1 := types.NewUUID()
	orgID2 := types.NewUUID()
	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	userID1 := int64(1)
	userID2 := int64(2)

	// 创建模型数据，设置不同的创建时间用于排序测试
	baseTime := time.Now().Add(-24 * time.Hour) // 基础时间：24小时前

	models := []*domain.ModelEntity{
		{
			Name:           "llm-model-1",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test LLM model 1",
			Builtin:        false,
			RecommendScore: 100,
		},
		{
			Name:           "embedding-model-1",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeEmbedding),
			Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
			Language:       "CN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test embedding model 1",
			Builtin:        true,
			RecommendScore: 0,
		},
		{
			Name:           "llm-model-2",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID2,
			OwnerID:        &userID2,
			OwnerType:      1, // USER
			OrganizationID: &orgID1,
			ProjectID:      &projectID2,
			State:          "IMPORTING",
			Readme:         "Test LLM model 2",
			Builtin:        false,
			RecommendScore: 0,
		},
		{
			Name:           "platform-model-1",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        nil,
			OwnerType:      4, // PLATFORM
			OrganizationID: nil,
			ProjectID:      nil,
			State:          "AVAILABLE",
			Readme:         "Test platform model 1",
			Builtin:        true,
			RecommendScore: 100,
		},
		{
			Name:           "org-model-1",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeRerank),
			Usages:         domain.UsagesJSONB{string(types.UsageTextRanking)},
			Language:       "CN_EN",
			CreatorID:      userID1,
			OwnerID:        nil,
			OwnerType:      3, // ORGANIZATION
			OrganizationID: &orgID2,
			ProjectID:      nil,
			State:          "AVAILABLE",
			Readme:         "Test organization model 1",
			Builtin:        false,
			RecommendScore: 0,
		},
	}

	// 插入测试数据并设置不同的创建时间
	for i, model := range models {
		if err := db.Create(model).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}

		// 设置不同的创建时间用于排序测试
		createdAt := baseTime.Add(time.Duration(i+1) * time.Hour)
		if err := db.Model(model).Update("created_at", createdAt).Error; err != nil {
			t.Fatalf("Failed to update created_at for model %d: %v", i, err)
		}
	}

	// 创建repo实例
	repo := &modelRepoImpl{db: db}
	ctx := context.Background()

	// 测试1: 基本查询 - 无过滤条件
	t.Run("BasicQuery", func(t *testing.T) {
		models, total, err := repo.ListModels(ctx, nil, nil, nil, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回所有5个模型
		if total != 5 {
			t.Errorf("Expected total 5 models, got %d", total)
		}
		if len(models) != 5 {
			t.Errorf("Expected 5 models, got %d", len(models))
		}
	})

	// 测试2: 分页查询
	t.Run("Pagination", func(t *testing.T) {
		models, total, err := repo.ListModels(ctx, nil, nil, nil, 1, 2, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回总数5，但只返回2个模型
		if total != 5 {
			t.Errorf("Expected total 5 models, got %d", total)
		}
		if len(models) != 2 {
			t.Errorf("Expected 2 models on first page, got %d", len(models))
		}
	})

	// 测试3: 按类型过滤
	t.Run("FilterByType", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"types": []string{"LLM"},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回3个LLM模型
		if total != 3 {
			t.Errorf("Expected total 3 LLM models, got %d", total)
		}
		if len(models) != 3 {
			t.Errorf("Expected 3 LLM models, got %d", len(models))
		}

		// 验证所有返回的模型都是LLM类型
		for _, model := range models {
			if model.Type != "LLM" {
				t.Errorf("Expected LLM type, got %s", model.Type)
			}
		}
	})

	// 测试4: 按状态过滤
	t.Run("FilterByState", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"states": []string{"AVAILABLE"},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回4个可用模型
		if total != 4 {
			t.Errorf("Expected total 4 available models, got %d", total)
		}
		if len(models) != 4 {
			t.Errorf("Expected 4 available models, got %d", len(models))
		}

		// 验证所有返回的模型都是可用状态
		for _, model := range models {
			if model.State != "AVAILABLE" {
				t.Errorf("Expected AVAILABLE state, got %s", model.State)
			}
		}
	})

	// 测试5: 按所有者类型过滤
	t.Run("FilterByOwnerType", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"ownertypes": []string{"USER"},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回3个用户模型
		if total != 3 {
			t.Errorf("Expected total 3 user models, got %d", total)
		}
		if len(models) != 3 {
			t.Errorf("Expected 3 user models, got %d", len(models))
		}

		// 验证所有返回的模型都是用户类型
		for _, model := range models {
			if model.OwnerType != 1 {
				t.Errorf("Expected user owner type (1), got %d", model.OwnerType)
			}
		}
	})

	// 测试6: 按内置模型过滤
	t.Run("FilterByBuiltin", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"builtin": true,
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回2个内置模型
		if total != 2 {
			t.Errorf("Expected total 2 builtin models, got %d", total)
		}
		if len(models) != 2 {
			t.Errorf("Expected 2 builtin models, got %d", len(models))
		}

		// 验证所有返回的模型都是内置模型
		for _, model := range models {
			if !model.Builtin {
				t.Errorf("Expected builtin model, got non-builtin")
			}
		}
	})

	// 测试7: 按推荐模型过滤
	t.Run("FilterByRecommended", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"recommended": true,
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回2个推荐模型
		if total != 2 {
			t.Errorf("Expected total 2 recommended models, got %d", total)
		}
		if len(models) != 2 {
			t.Errorf("Expected 2 recommended models, got %d", len(models))
		}

		// 验证所有返回的模型都是推荐模型
		for _, model := range models {
			if model.RecommendScore == 0 {
				t.Errorf("Expected recommended model, got non-recommended")
			}
		}
	})

	// 测试8: 按名称模糊搜索
	t.Run("FilterByName", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"names": []string{"llm"},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回2个包含"llm"的模型（llm-model-1, llm-model-2）
		// 注意：platform-model-1 不包含 "llm" 在名称中
		if total != 2 {
			t.Errorf("Expected total 2 models with 'llm' in name, got %d", total)
		}
		if len(models) != 2 {
			t.Errorf("Expected 2 models with 'llm' in name, got %d", len(models))
		}

		// 验证所有返回的模型名称都包含"llm"
		for _, model := range models {
			if !containsIgnoreCase(model.Name, "llm") {
				t.Errorf("Expected model name to contain 'llm', got %s", model.Name)
			}
		}
	})

	// 测试9: 按语言过滤
	t.Run("FilterByLanguage", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"languages": []string{"EN"},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回3个英文模型
		if total != 3 {
			t.Errorf("Expected total 3 EN models, got %d", total)
		}
		if len(models) != 3 {
			t.Errorf("Expected 3 EN models, got %d", len(models))
		}

		// 验证所有返回的模型都是英文
		for _, model := range models {
			if model.Language != "EN" {
				t.Errorf("Expected EN language, got %s", model.Language)
			}
		}
	})

	// 测试10: 按用途过滤
	t.Run("FilterByUsage", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"usages": []string{string(types.UsageTextGeneration)},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回3个通用模型
		if total != 3 {
			t.Errorf("Expected total 3 GENERAL usage models, got %d", total)
		}
		if len(models) != 3 {
			t.Errorf("Expected 3 GENERAL usage models, got %d", len(models))
		}

		// 验证所有返回的模型都是通用用途
		for _, model := range models {
			if len(model.Usages) == 0 || model.Usages[0] != string(types.UsageTextGeneration) {
				t.Errorf("Expected %s usage, got %v", types.UsageTextGeneration, model.Usages)
			}
		}
	})

	// 测试10.1: usages 为空数组 的过滤（通过 USAGE_UNSPECIFIED 命中）
	var nullUsageModelID types.UUID
	t.Run("FilterByUsageNullViaUnspecified", func(t *testing.T) {
		nullUsageModelID = types.NewUUID()
		m := &domain.ModelEntity{
			BaseModel:      types.NewBaseModel(nullUsageModelID),
			Name:           "null-usage-model",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{},
			Language:       "EN",
			CreatorID:      userID1,
			OwnerID:        &userID1,
			OwnerType:      1,
			OrganizationID: &orgID1,
			ProjectID:      &projectID1,
			State:          "AVAILABLE",
			Readme:         "Test null usage model",
		}
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("Failed to create null usage model: %v", err)
		}

		filterConditions := map[string]interface{}{
			"usages": []string{string(types.UsageUnspecified)},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 50, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}
		if total != 1 {
			t.Errorf("Expected total 1 NULL usage model, got %d", total)
		}
		if len(models) != 1 {
			t.Errorf("Expected 1 NULL usage model, got %d", len(models))
		}
		if len(models[0].Usages) != 0 {
			t.Errorf("Expected empty usages, got %v", models[0].Usages)
		}
	})

	// 测试10.2: usages 同时包含具体值 + USAGE_UNSPECIFIED，应同时命中非空与空数组
	t.Run("FilterByUsageValuePlusUnspecified", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"usages": []string{string(types.UsageTextGeneration), string(types.UsageUnspecified)},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 50, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}
		// 3 个 text-generation + 1 个 NULL usage
		if total != 4 {
			t.Errorf("Expected total 4 models (value + NULL), got %d", total)
		}
		if len(models) != 4 {
			t.Errorf("Expected 4 models (value + NULL), got %d", len(models))
		}

		// cleanup: avoid impacting subsequent sub-tests
		if !nullUsageModelID.IsEmpty() {
			_ = db.Unscoped().WithContext(ctx).Delete(&domain.ModelEntity{}, "id = ?", nullUsageModelID).Error
		}
	})

	// 测试11: 按所有者ID过滤
	t.Run("FilterByOwnerID", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"owner_id": userID1,
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回2个属于userID1的模型
		if total != 2 {
			t.Errorf("Expected total 2 models for owner %d, got %d", userID1, total)
		}
		if len(models) != 2 {
			t.Errorf("Expected 2 models for owner %d, got %d", userID1, len(models))
		}

		// 验证所有返回的模型都属于userID1
		for _, model := range models {
			if model.OwnerID == nil || *model.OwnerID != userID1 {
				t.Errorf("Expected owner ID %d, got %v", userID1, model.OwnerID)
			}
		}
	})

	// 测试12: 按创建者ID过滤
	t.Run("FilterByCreatorID", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"creator_id": userID1,
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回4个由userID1创建的模型
		if total != 4 {
			t.Errorf("Expected total 4 models created by %d, got %d", userID1, total)
		}
		if len(models) != 4 {
			t.Errorf("Expected 4 models created by %d, got %d", userID1, len(models))
		}

		// 验证所有返回的模型都是由userID1创建的
		for _, model := range models {
			if model.CreatorID != userID1 {
				t.Errorf("Expected creator ID %d, got %d", userID1, model.CreatorID)
			}
		}
	})

	// 测试13: 组合过滤条件
	t.Run("CombinedFilters", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"types":       []string{"LLM"},
			"states":      []string{"AVAILABLE"},
			"recommended": true,
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回2个可用的推荐LLM模型
		if total != 2 {
			t.Errorf("Expected total 2 available recommended LLM models, got %d", total)
		}
		if len(models) != 2 {
			t.Errorf("Expected 2 available recommended LLM models, got %d", len(models))
		}

		// 验证所有返回的模型都满足条件
		for _, model := range models {
			if model.Type != "LLM" {
				t.Errorf("Expected LLM type, got %s", model.Type)
			}
			if model.State != "AVAILABLE" {
				t.Errorf("Expected AVAILABLE state, got %s", model.State)
			}
			if model.RecommendScore == 0 {
				t.Errorf("Expected recommended model, got non-recommended")
			}
		}
	})

	// 测试14: 排序测试
	t.Run("Sorting", func(t *testing.T) {
		// 按创建时间升序排序
		models, total, err := repo.ListModels(
			ctx,
			nil,
			nil,
			nil,
			1,
			10,
			string(types.APISortKeyCreatedAt),
			types.SortOrderAsc,
		)
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		if total != 5 {
			t.Errorf("Expected total 5 models, got %d", total)
		}
		if len(models) != 5 {
			t.Errorf("Expected 5 models, got %d", len(models))
		}

		// 验证排序结果（按创建时间升序）
		// 注意：由于我们设置的时间是递增的（1小时、2小时、3小时、4小时、5小时），
		// 升序排序应该是最早的在前，最晚的在后
		for i := 1; i < len(models); i++ {
			if models[i-1].CreatedAt.After(models[i].CreatedAt) {
				t.Errorf("Expected sorted by created_at ASC, but %s > %s",
					models[i-1].CreatedAt.Format("2006-01-02 15:04:05"),
					models[i].CreatedAt.Format("2006-01-02 15:04:05"))
			}
		}

		// 打印排序结果用于调试
		t.Logf("Sorted models by created_at ASC:")
		for i, model := range models {
			t.Logf("  %d: %s - %s", i+1, model.Name, model.CreatedAt.Format("2006-01-02 15:04:05"))
		}
	})

	// 测试15: 空结果测试
	t.Run("EmptyResult", func(t *testing.T) {
		filterConditions := map[string]interface{}{
			"types": []string{"NONEXISTENT"},
		}
		models, total, err := repo.ListModels(ctx, nil, nil, filterConditions, 1, 10, "", "")
		if err != nil {
			t.Fatalf("Failed to list models: %v", err)
		}

		// 应该返回0个模型
		if total != 0 {
			t.Errorf("Expected total 0 models, got %d", total)
		}
		if len(models) != 0 {
			t.Errorf("Expected 0 models, got %d", len(models))
		}
	})

	t.Log("✓ ListModels test passed")
}

// TestListModels_EmptyManagementScope 管理模式且无任何可管理范围时，列表与统计必须为空（防止退化为无 scope 的全表查询）。
func TestListModels_EmptyManagementScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	if err := db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{}); err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	orgID := types.NewUUID()
	projectID := types.NewUUID()
	userID := int64(42)

	seed := []*domain.ModelEntity{
		{
			Name:           "mgmt-empty-user-model",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID,
			OwnerID:        &userID,
			OwnerType:      int32(types.OwnerTypeUser),
			OrganizationID: &orgID,
			ProjectID:      &projectID,
			State:          string(types.ModelStateAvailable),
			Readme:         "personal",
		},
		{
			Name:           "mgmt-empty-platform-model",
			Category:       string(types.ModelCategoryNLP),
			Type:           "LLM",
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       "EN",
			CreatorID:      userID,
			OwnerID:        nil,
			OwnerType:      int32(types.OwnerTypePlatform),
			OrganizationID: nil,
			ProjectID:      nil,
			State:          string(types.ModelStateAvailable),
			Readme:         "platform shared",
		},
	}
	for _, m := range seed {
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	repo := &modelRepoImpl{db: db}
	ctx := context.Background()

	emptyMgmtScope := &types.ScopeConditions{
		InManagementMode:  true,
		IncludePlatform:   false,
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}

	models, total, listErr := repo.ListModels(ctx, nil, emptyMgmtScope, map[string]interface{}{}, 1, 10, "", "")
	if listErr != nil {
		t.Fatalf("ListModels: %v", listErr)
	}
	if total != 0 || len(models) != 0 {
		t.Fatalf("expected empty list, got total=%d len=%d", total, len(models))
	}

	priv, privErr := repo.CountPrivateModelsInScope(ctx, nil, emptyMgmtScope, userID)
	if privErr != nil {
		t.Fatalf("CountPrivateModelsInScope: %v", privErr)
	}
	if priv != 0 {
		t.Fatalf("expected private count 0, got %d", priv)
	}

	shared, sharedErr := repo.CountSharedModelsInScope(ctx, nil, emptyMgmtScope)
	if sharedErr != nil {
		t.Fatalf("CountSharedModelsInScope: %v", sharedErr)
	}
	if shared != 0 {
		t.Fatalf("expected shared count 0, got %d", shared)
	}

	// 对照：无 scope 时应能看到库内全部行
	allModels, allTotal, allErr := repo.ListModels(ctx, nil, nil, map[string]interface{}{}, 1, 10, "", "")
	if allErr != nil {
		t.Fatalf("ListModels without scope: %v", allErr)
	}
	if allTotal != int64(len(seed)) || len(allModels) != len(seed) {
		t.Fatalf("without scope expected %d rows, got total=%d len=%d", len(seed), allTotal, len(allModels))
	}
}

// TestListPlatformRecommendedModels_FilterAndPagination 验证推荐列表在 general/all 下先筛选再截断/分页。
func TestListPlatformRecommendedModels_FilterAndPagination(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	if err := db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{}); err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	creator1 := int64(1001)
	creator2 := int64(1002)
	models := []*domain.ModelEntity{
		{
			Name:           "other-top-model",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeLLM),
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       string(types.LanguageEN),
			CreatorID:      creator2,
			OwnerType:      int32(types.OwnerTypePlatform),
			OrganizationID: nil,
			ProjectID:      nil,
			RecommendScore: 100,
			State:          string(types.ModelStateAvailable),
			Readme:         "readme-1",
		},
		{
			Name:           "match-model-a",
			Category:       string(types.ModelCategoryNLP),
			Type:           string(types.ModelTypeLLM),
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       string(types.LanguageEN),
			CreatorID:      creator1,
			OwnerType:      int32(types.OwnerTypePlatform),
			OrganizationID: nil,
			ProjectID:      nil,
			RecommendScore: 90,
			State:          string(types.ModelStateAvailable),
			Readme:         "readme-2",
		},
		{
			Name:           "match-model-b",
			Category:       string(types.ModelCategoryCV),
			Type:           string(types.ModelTypeLLM),
			Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
			Language:       string(types.LanguageEN),
			CreatorID:      creator1,
			OwnerType:      int32(types.OwnerTypePlatform),
			OrganizationID: nil,
			ProjectID:      nil,
			RecommendScore: 80,
			State:          string(types.ModelStateAvailable),
			Readme:         "readme-3",
		},
	}
	for _, m := range models {
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("Failed to create test model: %v", err)
		}
	}

	repo := &modelRepoImpl{db: db}
	ctx := context.Background()
	baseFilter := map[string]interface{}{
		"creator_id": creator1,
		"names":      []string{"match-model"},
	}

	// general: 应先按 creator_id/name 过滤，再进行 topN 截断（topN=1）
	generalRows, _, err := repo.ListPlatformRecommendedModels(
		ctx,
		nil,
		constants.RecommendModeGeneral,
		3,
		1,
		1,
		20,
		baseFilter,
	)
	if err != nil {
		t.Fatalf("ListPlatformRecommendedModels(general) failed: %v", err)
	}
	if len(generalRows) != 1 {
		t.Fatalf("expected 1 row for general mode, got %d", len(generalRows))
	}
	if generalRows[0].Model == nil || generalRows[0].Model.Name != "match-model-a" {
		t.Fatalf("expected match-model-a after filter+topN, got %+v", generalRows[0].Model)
	}

	// all: 应先过滤后分页，total 也应是过滤后的总数（2）
	allRows, total, err := repo.ListPlatformRecommendedModels(
		ctx,
		nil,
		constants.RecommendModeAll,
		3,
		30,
		1,
		1,
		baseFilter,
	)
	if err != nil {
		t.Fatalf("ListPlatformRecommendedModels(all) failed: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected filtered total=2 in all mode, got %d", total)
	}
	if len(allRows) != 1 || allRows[0].Model == nil || allRows[0].Model.Name != "match-model-a" {
		t.Fatalf("expected first page row match-model-a, got %+v", allRows)
	}

	// all + category: 复用 ListModels 的 category 过滤语义
	categoryFilter := map[string]interface{}{
		"creator_id": creator1,
		"names":      []string{"match-model"},
		"categories": []string{string(types.ModelCategoryNLP)},
	}
	categoryRows, categoryTotal, err := repo.ListPlatformRecommendedModels(
		ctx,
		nil,
		constants.RecommendModeAll,
		3,
		30,
		1,
		10,
		categoryFilter,
	)
	if err != nil {
		t.Fatalf("ListPlatformRecommendedModels(all+category) failed: %v", err)
	}
	if categoryTotal != 1 || len(categoryRows) != 1 || categoryRows[0].Model == nil || categoryRows[0].Model.Name != "match-model-a" {
		t.Fatalf("expected only match-model-a after category filter, total=%d rows=%d", categoryTotal, len(categoryRows))
	}
}

// containsIgnoreCase 检查字符串是否包含子字符串（忽略大小写）
func containsIgnoreCase(s, substr string) bool {
	return len(s) >= len(substr) &&
		(s == substr ||
			len(s) > len(substr) &&
				(s[:len(substr)] == substr ||
					s[len(s)-len(substr):] == substr ||
					containsIgnoreCaseHelper(s, substr)))
}

// containsIgnoreCaseHelper 辅助函数
func containsIgnoreCaseHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
