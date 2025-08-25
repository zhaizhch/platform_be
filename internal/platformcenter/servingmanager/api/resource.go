package api

import (
	"context"

	"gorm.io/gorm"
)

// ReportScopedInferServices 统计指定范围(scopeType, scopeID)内的推理服务发布数量
func ReportScopedInferServices(ctx context.Context, tx *gorm.DB, scopeType int32, scopeID string) (map[string]int32, error) {
	//用于个人中心的统一资产统计，便于资源统计后台不用调用RPC来获取数据
	return nil, nil
}
