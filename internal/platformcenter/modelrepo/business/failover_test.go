//go:build test

package business

import (
	"context"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// newTestFailoverBusiness 使用内存数据库和真实 repo 构造一个用于测试的 FailoverBusiness。
// 只针对当前 UT 需要的最小字段做初始化。
func newTestFailoverBusiness(t *testing.T) (*FailoverBusiness, *gorm.DB) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err, "should create in-memory sqlite db")

	// 迁移模型 / 版本 / 源表结构
	err = db.AutoMigrate(
		&domain.ModelEntity{},
		&domain.ModelRevisionEntity{},
		&domain.ModelRevisionSourceEntity{},
	)
	require.NoError(t, err, "should migrate schema")

	modelRepo := repo.NewModelRepo(db)
	revisionRepo := repo.NewModelRevisionRepo(db)

	biz := NewFailoverBusiness(
		revisionRepo,
		modelRepo,
		db,
		nil, // deleteRevisionWithRetry
		nil, // releaseQuotaForRevision
		nil, // deductQuotaForRevision
		nil, // updateRevisionStateInTx
		nil, // workerClient
		nil, // ticketClient
	)

	return biz, db
}

// TestRecoverDeletingRevisions_NoRevisions 确认没有 DELETING 版本时直接返回且不报错。
func TestRecoverDeletingRevisions_NoRevisions(t *testing.T) {
	biz, _ := newTestFailoverBusiness(t)

	ctx := context.Background()
	err := biz.RecoverDeletingRevisions(ctx)

	assert.NoError(t, err, "RecoverDeletingRevisions should succeed when no deleting revisions")
}

// TestRecoverDeletingRevisions_DeleteSingleRevisionAndModel
// 场景：
//   - 一个非内置模型，只有一个 DELETING 状态的 revision
//   - 该 revision 的 updated_at 早于 DeletingStuckTimeout
//
// 期望：
//   - 执行 RecoverDeletingRevisions 后，revision 被软删除
//   - 因为是最后一个版本，对应的 model 也会被软删除
func TestRecoverDeletingRevisions_DeleteSingleRevisionAndModel(t *testing.T) {
	biz, db := newTestFailoverBusiness(t)
	ctx := context.Background()

	// 构造测试 model
	modelID := types.NewUUID()
	model := &domain.ModelEntity{
		// BaseModel: 在创建前设置 ID，避免 BeforeCreate 重新生成
	}
	model.ID = modelID
	model.Name = "test-model"
	model.Category = string(types.ModelCategoryNLP)
	model.Type = "LLM"
	model.Usage = util.StringPtr("test")
	model.Language = "CN"
	model.CreatorID = 1
	model.OwnerType = 1
	model.Readme = "test"

	require.NoError(t, db.WithContext(ctx).Create(model).Error, "create model should succeed")

	// 构造一个 DELETING 状态的 revision，且 updated_at 足够早以命中超时条件
	revisionID := types.NewUUID()
	oldTime := time.Now().Add(-2 * time.Hour) // 远早于默认 10 分钟的超时

	revision := &domain.ModelRevisionEntity{
		ModelID:      modelID,
		Name:         "v1",
		State:        string(types.RevisionStateDeleting),
		ImportMethod: "DOWNLOAD", // 有效的导入方式，满足 CHECK 约束
		Readme:       "test revision",
	}
	revision.ID = revisionID
	revision.CreatedAt = oldTime
	revision.UpdatedAt = oldTime

	require.NoError(t, db.WithContext(ctx).Create(revision).Error, "create revision should succeed")

	// 断言前置条件：revision 存在且未软删除
	var count int64
	require.NoError(t, db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("id = ? AND deleted_at IS NULL", revisionID).
		Count(&count).Error)
	require.Equal(t, int64(1), count, "revision should exist before failover")

	// 执行待测逻辑
	err := biz.RecoverDeletingRevisions(ctx)
	assert.NoError(t, err, "RecoverDeletingRevisions should succeed")

	// revision 应该被软删除
	count = 0
	require.NoError(t, db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("id = ? AND deleted_at IS NULL", revisionID).
		Count(&count).Error)
	assert.Equal(t, int64(0), count, "revision should be soft-deleted after failover")

	// model 作为最后一个 revision 所属模型，也应该被软删除
	count = 0
	require.NoError(t, db.WithContext(ctx).
		Model(&domain.ModelEntity{}).
		Where("id = ? AND deleted_at IS NULL", modelID).
		Count(&count).Error)
	assert.Equal(t, int64(0), count, "model should be soft-deleted after last revision is recovered")
}

// TestRecoverStuckImportingRevisions_NoCandidates 确认没有需要恢复的 IMPORTING 版本时直接返回。
func TestRecoverStuckImportingRevisions_NoCandidates(t *testing.T) {
	biz, _ := newTestFailoverBusiness(t)

	ctx := context.Background()
	err := biz.RecoverStuckImportingRevisions(ctx)

	assert.NoError(t, err, "RecoverStuckImportingRevisions should succeed when no importing revisions")
}

// TestRecoverStuckAllocatedRevisions_NoCandidates 确认没有 ALLOCATED 版本时直接返回。
func TestRecoverStuckAllocatedRevisions_NoCandidates(t *testing.T) {
	biz, _ := newTestFailoverBusiness(t)

	ctx := context.Background()
	err := biz.RecoverStuckAllocatedRevisions(ctx)

	assert.NoError(t, err, "RecoverStuckAllocatedRevisions should succeed when no allocated revisions")
}

// TestRecoverModelsWithoutRevisions_DeleteExpiredModel
// 场景：
//   - 一个非内置模型，创建时间早于宽限期，且没有任何 revision
//
// 期望：
//   - RecoverModelsWithoutRevisions 执行后，该模型被软删除。
func TestRecoverModelsWithoutRevisions_DeleteExpiredModel(t *testing.T) {
	biz, db := newTestFailoverBusiness(t)
	ctx := context.Background()

	// 构造一个早于宽限期的 model
	modelID := types.NewUUID()
	oldTime := time.Now().Add(-2 * time.Hour)

	model := &domain.ModelEntity{}
	model.ID = modelID
	model.Name = "no-revision-model"
	model.Category = string(types.ModelCategoryNLP)
	model.Type = "LLM"
	model.Usage = util.StringPtr("test")
	model.Language = "CN"
	model.CreatorID = 1
	model.OwnerType = 1
	model.Readme = "test"
	model.CreatedAt = oldTime
	model.UpdatedAt = oldTime

	require.NoError(t, db.WithContext(ctx).Create(model).Error, "create model without revision should succeed")

	// 断言前置条件：model 存在且未软删除，且没有 revision
	var count int64
	require.NoError(t, db.WithContext(ctx).
		Model(&domain.ModelEntity{}).
		Where("id = ? AND deleted_at IS NULL", modelID).
		Count(&count).Error)
	require.Equal(t, int64(1), count, "model should exist before recovery")

	require.NoError(t, db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("model_id = ? AND deleted_at IS NULL", modelID).
		Count(&count).Error)
	require.Equal(t, int64(0), count, "model should have no revisions before recovery")

	// 执行待测逻辑
	err := biz.RecoverModelsWithoutRevisions(ctx)
	assert.NoError(t, err, "RecoverModelsWithoutRevisions should succeed")

	// model 应该被软删除
	count = 0
	require.NoError(t, db.WithContext(ctx).
		Model(&domain.ModelEntity{}).
		Where("id = ? AND deleted_at IS NULL", modelID).
		Count(&count).Error)
	assert.Equal(t, int64(0), count, "model should be soft-deleted after recovery")
}
