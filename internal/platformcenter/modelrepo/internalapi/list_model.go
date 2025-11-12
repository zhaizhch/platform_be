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

// ListModelsResponse 批量查询模型的响应
type ListModelsResponse struct {
	Models []*domain.ModelEntity `json:"models"` // 模型列表
}

// ListModels 批量查询模型
// 通过模型ID列表批量查询模型信息，仅返回未软删除的模型
// 直接调用 repo 层的 ListModels 接口，复用现有查询逻辑
//
// 参数:
//   - ctx: 上下文
//   - db: 数据库连接实例
//   - modelIDs: 模型ID列表（UUID格式）
//
// 返回:
//   - *ListModelsResponse: 模型列表响应
//   - error: 查询失败时的错误信息
func ListModels(
	ctx context.Context,
	db *gorm.DB,
	modelIDs []types.UUID,
) (*ListModelsResponse, error) {
	// 创建 repo 实例
	modelRepo := repo.NewModelRepo(db)

	// 构建查询条件，通过 ids 条件过滤
	filterConditions := map[string]interface{}{
		"ids": modelIDs,
	}

	// 调用 repo 层的 ListModels 方法
	// pageSize 设为 -1 表示不分页，返回全部数据
	// scopeConditions 设为 nil，因为这是内部接口，不需要权限范围过滤
	models, _, err := modelRepo.ListModels(ctx, db, nil, filterConditions, 1, -1, "", "")
	if err != nil {
		return nil, err
	}

	// 直接返回，无需转换（因为都是 domain.ModelEntity 类型）
	return &ListModelsResponse{
		Models: models,
	}, nil
}
