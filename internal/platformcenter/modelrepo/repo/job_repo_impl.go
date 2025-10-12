// Package repo 模型仓库数据访问层实现
// 实现模型版本任务相关的数据访问接口，提供数据库操作的具体实现
// 该层负责与数据库的直接交互，实现数据的持久化操作
package repo

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"

	"gorm.io/gorm"
)

// modelRevisionJobRepoImpl 模型版本任务数据访问实现
// 实现 ModelRevisionJobRepo 接口，提供模型版本任务相关的数据库操作
type modelRevisionJobRepoImpl struct {
	db *gorm.DB
}

// NewModelRevisionJobRepo 创建模型版本任务数据访问实例
// 参数:
//   - db: 数据库连接实例
//
// 返回:
//   - ModelRevisionJobRepo: 模型版本任务数据访问接口实例
func NewModelRevisionJobRepo(db *gorm.DB) ModelRevisionJobRepo {
	return &modelRevisionJobRepoImpl{
		db: db,
	}
}

// BatchDeleteJobsBySourceIDs 根据 source ID 列表批量删除任务
func (r *modelRevisionJobRepoImpl) BatchDeleteJobsBySourceIDs(
	ctx context.Context,
	tx *gorm.DB,
	sourceIDs []string,
) ([]*api.DeleteFailureItem, error) {
	if len(sourceIDs) == 0 {
		return []*api.DeleteFailureItem{}, nil
	}

	var failures []*api.DeleteFailureItem
	db := tx
	if db == nil {
		db = r.db
	}

	// 在给定事务中批量删除任务（不创建新事务）
	for _, sourceID := range sourceIDs {
		// 解析 source ID
		sourceUUID, parseErr := types.ParseUUID(sourceID)
		if parseErr != nil {
			failures = append(failures, &api.DeleteFailureItem{
				ID:           sourceID,
				ErrorMessage: fmt.Sprintf("invalid source ID: %v", parseErr),
			})
			continue
		}

		// 删除相关的任务记录
		if deleteErr := db.WithContext(ctx).
			Table("model_revision_jobs").
			Where("source_id = ?", sourceUUID).
			Delete(&struct{}{}).Error; deleteErr != nil {
			failures = append(failures, &api.DeleteFailureItem{
				ID:           sourceID,
				ErrorMessage: fmt.Sprintf("failed to delete jobs for source: %v", deleteErr),
			})
		}
	}

	return failures, nil
}

// BatchDeleteJobsByRevisionIDs 根据 revision ID 列表批量删除任务
func (r *modelRevisionJobRepoImpl) BatchDeleteJobsByRevisionIDs(
	ctx context.Context,
	tx *gorm.DB,
	revisionIDs []string,
) ([]*api.DeleteFailureItem, error) {
	if len(revisionIDs) == 0 {
		return []*api.DeleteFailureItem{}, nil
	}

	// 首先获取这些 revision 对应的 source ID
	sourceIDs, err := r.GetSourceIDsByRevisionIDs(ctx, tx, revisionIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get source IDs for revisions: %w", err)
	}

	// 然后删除这些 source ID 对应的任务
	return r.BatchDeleteJobsBySourceIDs(ctx, tx, sourceIDs)
}

// GetSourceIDsByRevisionIDs 根据 revision ID 列表获取对应的 source ID 列表
func (r *modelRevisionJobRepoImpl) GetSourceIDsByRevisionIDs(
	ctx context.Context,
	tx *gorm.DB,
	revisionIDs []string,
) ([]string, error) {
	if len(revisionIDs) == 0 {
		return []string{}, nil
	}

	var sourceIDs []string
	db := tx
	if db == nil {
		db = r.db
	}

	// 查询这些 revision 对应的 source_id
	err := db.WithContext(ctx).
		Table("model_revisions").
		Select("DISTINCT source_id").
		Where("id IN ?", revisionIDs).
		Pluck("source_id", &sourceIDs).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get source IDs by revision IDs: %w", err)
	}

	return sourceIDs, nil
}
