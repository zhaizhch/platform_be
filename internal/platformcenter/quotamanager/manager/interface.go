package manager

import (
	"context"

	"gorm.io/gorm"

	pbcenter "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/quotamanager"
)

// QuotaManagerInterface 配额管理器接口,对外提供配额相关服务，供quota-manager grpc服务调用
type QuotaManagerInterface interface {
	// GetQuota 获取某个entity的配额详情
	GetQuota(ctx context.Context, request *pbcenter.GetQuotaRequest) (reply *pbcenter.QuotaDetail, err error)
}

// NewQuotaManagerInterface 创建配额管理器接口实例 供quota-manager grpc服务调用
func NewQuotaManagerInterface(db *gorm.DB) QuotaManagerInterface {
	return NewQuotaManager(db)
}
