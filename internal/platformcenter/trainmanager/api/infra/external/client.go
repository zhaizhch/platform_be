// Package external client for other services
package external

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// CheckAuth IAM 检查用户权限
func CheckAuth(_ context.Context) error {
	return nil
}

// PreCheckQuota Quota Manager 预检查资源配额
func PreCheckQuota(_ context.Context) error {
	return nil
}

// SubmitJob Job Manager 提交任务
func SubmitJob(_ context.Context) (types.UUID, error) {
	return types.NewUUID(), nil
}

// GetModelAndRevision ModelRepo 获取模型和版本信息
func GetModelAndRevision(_ context.Context) error {
	return nil
}

// GetDatasetAndRevision DatasetRepo 获取数据集和版本信息
func GetDatasetAndRevision(_ context.Context) error {
	return nil
}
