// Package external client for other services
package external

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

/*************************************  权限相关接口 **/

// CheckAuth IAM 检查用户权限
func CheckAuth(_ context.Context) ([]string, error) {
	return []string{}, nil
}

// GetAdminUserInfo IAM 获取管理员涉及的管理范围
func GetAdminUserInfo(_ context.Context) (types.UUIDList, error) {
	return types.NewUUIDList(0), nil
}

// CheckProjectStatus ProjectManager 预检查项目状态
func CheckProjectStatus(_ context.Context) error {
	return nil
}

// GenerateSecret SecretManager 生成密钥
func GenerateSecret(_ context.Context) error {
	return nil
}

/*************************************  配额相关接口 **/

// PreCheckQuota Quota Manager 预检查资源配额
func PreCheckQuota(_ context.Context) error {
	return nil
}

/*************************************  jm 相关接口 **/

// SubmitJob Job Manager 提交任务
func SubmitJob(_ context.Context) (types.UUID, error) {
	return types.NewUUID(), nil
}

// CancelJob Job Manager 取消任务
func CancelJob(_ context.Context, _ []types.UUID) error {
	// 转换 UUID 列表为字符串列表
	return nil
}
