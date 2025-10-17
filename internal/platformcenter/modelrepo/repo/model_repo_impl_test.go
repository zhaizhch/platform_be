package repo

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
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
	err = db.AutoMigrate(&domain.ModelEntity{})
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
			Type:           "EMBEDDING",
			Usage:          "TEXT_EMBEDDING",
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
	err = db.AutoMigrate(&domain.ModelEntity{})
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
			Type:           "EMBEDDING",
			Usage:          "TEXT_EMBEDDING",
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
	err = db.AutoMigrate(&domain.ModelEntity{})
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
			Type:           "EMBEDDING",
			Usage:          "TEXT_EMBEDDING",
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
	err = db.AutoMigrate(&domain.ModelEntity{})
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
			Type:           "EMBEDDING",
			Usage:          "TEXT_EMBEDDING",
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
	err = db.AutoMigrate(&domain.ModelEntity{})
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
			Type:           "EMBEDDING",
			Usage:          "TEXT_EMBEDDING",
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
			Type:           "LLM",
			Usage:          "GENERAL",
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
	err = db.AutoMigrate(&domain.ModelEntity{})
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
