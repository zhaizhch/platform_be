package repo

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	_ "github.com/ncruces/go-sqlite3/embed"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
)

// TestModelSpecsJSONScan 测试 ModelSpecs 的 JSON 扫描功能
func TestModelSpecsJSONScan(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelRevisionInfo{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建测试数据
	testSpecs := &domain.ModelSpecs{
		MaxContextLength:    4096,
		ModelFamily:         "transformer",
		SupportThinking:     true,
		EmbeddingDimensions: 768,
		EmbeddingTokens:     512,
	}

	testRevision := &domain.ModelRevisionInfo{
		RevisionID:    "test-revision-1",
		ModelID:       "test-model-1",
		FileMountPath: "/test/path",
		State:         "AVAILABLE",
		SourceName:    "test-source",
		ModelType:     "LLM",
		ModelUsage:    "GENERAL",
		ModelLanguage: "EN",
		ModelSpecs:    testSpecs,
	}

	// 插入测试数据
	result := db.Create(testRevision)
	if result.Error != nil {
		t.Fatalf("Failed to create test data: %v", result.Error)
	}

	// 查询测试数据
	var retrievedRevision domain.ModelRevisionInfo
	err = db.Where("revision_id = ?", "test-revision-1").First(&retrievedRevision).Error
	if err != nil {
		t.Fatalf("Failed to retrieve test data: %v", err)
	}

	// 验证基本字段
	if retrievedRevision.RevisionID != "test-revision-1" {
		t.Errorf("Expected RevisionID 'test-revision-1', got '%s'", retrievedRevision.RevisionID)
	}

	if retrievedRevision.ModelType != "LLM" {
		t.Errorf("Expected ModelType 'LLM', got '%s'", retrievedRevision.ModelType)
	}

	// 验证 ModelSpecs JSON 扫描
	if retrievedRevision.ModelSpecs == nil {
		t.Fatal("ModelSpecs should not be nil")
	}

	if retrievedRevision.ModelSpecs.MaxContextLength != 4096 {
		t.Errorf("Expected MaxContextLength 4096, got %d", retrievedRevision.ModelSpecs.MaxContextLength)
	}

	if retrievedRevision.ModelSpecs.ModelFamily != "transformer" {
		t.Errorf("Expected ModelFamily 'transformer', got '%s'", retrievedRevision.ModelSpecs.ModelFamily)
	}

	if retrievedRevision.ModelSpecs.SupportThinking != true {
		t.Errorf("Expected SupportThinking true, got %v", retrievedRevision.ModelSpecs.SupportThinking)
	}

	if retrievedRevision.ModelSpecs.EmbeddingDimensions != 768 {
		t.Errorf("Expected EmbeddingDimensions 768, got %d", retrievedRevision.ModelSpecs.EmbeddingDimensions)
	}

	if retrievedRevision.ModelSpecs.EmbeddingTokens != 512 {
		t.Errorf("Expected EmbeddingTokens 512, got %d", retrievedRevision.ModelSpecs.EmbeddingTokens)
	}

	t.Log("✓ ModelSpecs JSON scan test passed")
}

// TestBatchPreCheckRevisionInfoModelType 测试批量查询中的模型类型字段
func TestBatchPreCheckRevisionInfoModelType(t *testing.T) {
	// 创建内存数据库
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	// 创建测试表
	err = db.AutoMigrate(&domain.ModelRevisionInfo{})
	if err != nil {
		t.Fatalf("Failed to migrate database: %v", err)
	}

	// 创建测试数据 - LLM 模型
	llmRevision := &domain.ModelRevisionInfo{
		RevisionID:    "llm-revision-1",
		ModelID:       "llm-model-1",
		FileMountPath: "/llm/path",
		State:         "AVAILABLE",
		SourceName:    "llm-source",
		ModelType:     "LLM",
		ModelUsage:    "GENERAL",
		ModelLanguage: "EN",
		ModelSpecs: &domain.ModelSpecs{
			MaxContextLength: 4096,
			ModelFamily:      "transformer",
			SupportThinking:  true,
		},
	}

	// 创建测试数据 - Embedding 模型
	embeddingRevision := &domain.ModelRevisionInfo{
		RevisionID:    "embedding-revision-1",
		ModelID:       "embedding-model-1",
		FileMountPath: "/embedding/path",
		State:         "AVAILABLE",
		SourceName:    "embedding-source",
		ModelType:     "EMBEDDING",
		ModelUsage:    "TEXT_EMBEDDING",
		ModelLanguage: "CN_EN",
		ModelSpecs: &domain.ModelSpecs{
			EmbeddingDimensions: 768,
			EmbeddingTokens:     512,
		},
	}

	// 插入测试数据
	if err := db.Create(llmRevision).Error; err != nil {
		t.Fatalf("Failed to create LLM revision: %v", err)
	}

	if err := db.Create(embeddingRevision).Error; err != nil {
		t.Fatalf("Failed to create Embedding revision: %v", err)
	}

	// 查询测试数据
	var revisions []*domain.ModelRevisionInfo
	err = db.Where("revision_id IN ?", []string{"llm-revision-1", "embedding-revision-1"}).Find(&revisions).Error
	if err != nil {
		t.Fatalf("Failed to retrieve revisions: %v", err)
	}

	if len(revisions) != 2 {
		t.Fatalf("Expected 2 revisions, got %d", len(revisions))
	}

	// 验证模型类型
	llmFound := false
	embeddingFound := false

	for _, revision := range revisions {
		if revision.ModelType == "LLM" {
			llmFound = true
			if revision.ModelSpecs != nil && revision.ModelSpecs.MaxContextLength != 4096 {
				t.Errorf("LLM MaxContextLength should be 4096, got %d", revision.ModelSpecs.MaxContextLength)
			}
		} else if revision.ModelType == "EMBEDDING" && revision.ModelSpecs != nil {
			embeddingFound = true
			if revision.ModelSpecs != nil && revision.ModelSpecs.EmbeddingDimensions != 768 {
				t.Errorf("Embedding EmbeddingDimensions should be 768, got %d", revision.ModelSpecs.EmbeddingDimensions)
			}
		}
	}

	if !llmFound {
		t.Error("LLM revision not found")
	}

	if !embeddingFound {
		t.Error("Embedding revision not found")
	}

	t.Log("✓ BatchPreCheckRevisionInfo model type test passed")
}
