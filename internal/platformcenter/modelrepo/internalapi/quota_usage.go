// Package internalapi provides internal APIs for modelrepo module
// These APIs are designed to be used by other modules within the platform
package internalapi

import (
	"context"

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
	quotaOccupyingStates := domain.GetQuotaOccupyingStates()
	stateStrings := make([]string, len(quotaOccupyingStates))
	for i, state := range quotaOccupyingStates {
		stateStrings[i] = string(state)
	}
	conditions := map[string]interface{}{
		"states": stateStrings,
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
