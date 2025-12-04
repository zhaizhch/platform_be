// Package internalapi provides internal APIs for modelrepo module
// These APIs are designed to be used by other modules within the platform
package internalapi

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"

	"gorm.io/gorm"
)

// BatchGetModelRevisionQuotaUsagesResponse 获取模型版本配额占用情况的响应
type BatchGetModelRevisionQuotaUsagesResponse struct {
	QuotaUsages []*domain.ModelRevisionQuotaUsage `json:"quota_usages"` // 配额占用情况列表
}

// BatchGetModelRevisionQuotaUsages 获取模型版本配额占用情况
// 直接调用 repo 层的接口
//
// 参数:
//   - ctx: 上下文
//   - db: 数据库连接实例
//
// 返回:
//   - *BatchGetModelRevisionQuotaUsagesResponse: 配额占用情况响应
//   - error: 查询失败时的错误信息
func BatchGetModelRevisionQuotaUsages(
	ctx context.Context,
	db *gorm.DB,
) (*BatchGetModelRevisionQuotaUsagesResponse, error) {
	// 创建 repo 实例
	revisionRepo := repo.NewModelRevisionRepo(db)

	// 构建查询条件
	// 只查询已分配配额的版本状态
	// 包括 AVAILABLE、IMPORTED、IMPORTING、ALLOCATED、UNAVAILABLE 和 DELETING 状态的版本
	// 注意：CREATED 状态不包含在内，因为 CREATED 状态表示刚创建但尚未分配存储配额
	// UNAVAILABLE 状态需要包含，因为是从 IMPORTING 状态转换而来，配额尚未释放
	// IMPORTED 状态需要包含，因为上传完成后配额已分配
	conditions := map[string]interface{}{
		"states": []string{
			string(types.RevisionStateAvailable),
			string(types.RevisionStateImported),
			string(types.RevisionStateImporting),
			string(types.RevisionStateAllocated),
			string(types.RevisionStateUnavailable),
			string(types.RevisionStateDeleting),
		},
	}

	// 调用 repo 层方法
	repoQuotaUsages, err := revisionRepo.BatchGetModelRevisionQuotaUsages(ctx, db, conditions)
	if err != nil {
		return nil, err
	}

	// 直接返回，无需转换（因为都是 domain.ModelRevisionQuotaUsage 类型）
	return &BatchGetModelRevisionQuotaUsagesResponse{
		QuotaUsages: repoQuotaUsages,
	}, nil
}
