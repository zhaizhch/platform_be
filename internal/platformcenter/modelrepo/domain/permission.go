// Package domain defines the domain layer entities and business logic for model repository.
package domain

import "gitlab.bjuci.io/platform-be/internal/common/types"

// ModelPermission 定义模型权限类型
type ModelPermission string

// 模型权限常量定义
// 直接使用与外部系统一致的权限名称
const (
	// PermissionView 查看权限
	PermissionView ModelPermission = types.ModelPermissionView
	// PermissionCreate 创建权限
	PermissionCreate ModelPermission = types.ModelPermissionCreate
	// PermissionModify 修改权限
	PermissionModify ModelPermission = types.ModelPermissionModify
	// PermissionDelete 删除权限
	PermissionDelete ModelPermission = types.ModelPermissionDelete
	// PermissionShare 分享权限
	PermissionShare ModelPermission = types.ModelPermissionShare
	// PermissionUse 使用权限
	PermissionUse ModelPermission = types.ModelPermissionUse
)

// GetAllPermissions 获取所有权限类型
// 返回:
//   - []ModelPermission: 所有权限类型的切片
func GetAllPermissions() []ModelPermission {
	return []ModelPermission{
		PermissionView,
		PermissionCreate,
		PermissionModify,
		PermissionDelete,
		PermissionShare,
		PermissionUse,
	}
}

// IsValidPermission 检查是否为有效的权限
// 参数:
//   - permission: 要检查的权限
//
// 返回:
//   - bool: 是否为有效的权限
func IsValidPermission(permission ModelPermission) bool {
	allPermissions := GetAllPermissions()
	for _, p := range allPermissions {
		if p == permission {
			return true
		}
	}
	return false
}
