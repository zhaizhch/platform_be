// Package domain defines the domain layer entities and business logic for model repository.
package domain

// ModelPermission 定义模型权限类型
type ModelPermission string

// 模型权限常量定义
// 使用 iam_vars.go 中的权限常量
const (
	// PermissionViewProjectMeta 查看项目元数据权限
	PermissionViewProjectMeta ModelPermission = "PermissionViewProjectMeta"
	// PermissionViewOrganizationMeta 查看组织元数据权限
	PermissionViewOrganizationMeta ModelPermission = "PermissionViewOrganizationMeta"
	// PermissionViewSharedModel 查看共享模型权限
	PermissionViewSharedModel ModelPermission = "PermissionViewSharedModel"
	// PermissionCreateSharedModel 创建共享模型权限
	PermissionCreateSharedModel ModelPermission = "PermissionCreateSharedModel"
	// PermissionModifySharedModelMeta 修改共享模型元数据权限
	PermissionModifySharedModelMeta ModelPermission = "PermissionModifySharedModelMeta"
	// PermissionDeleteSharedModel 删除共享模型权限
	PermissionDeleteSharedModel ModelPermission = "PermissionDeleteSharedModel"
	// PermissionViewUserModel 查看其他用户模型权限
	PermissionViewUserModel ModelPermission = "PermissionViewUserModel"
	// PermissionDeleteUserModel 删除其他用户模型权限
	PermissionDeleteUserModel ModelPermission = "PermissionDeleteUserModel"
)

// GetAllPermissions 获取所有权限类型
// 返回:
//   - []ModelPermission: 所有权限类型的切片
func GetAllPermissions() []ModelPermission {
	return []ModelPermission{
		PermissionViewSharedModel,
		PermissionCreateSharedModel,
		PermissionModifySharedModelMeta,
		PermissionDeleteSharedModel,
		PermissionViewUserModel,
		PermissionDeleteUserModel,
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

// ConvertLegacyPermission 将旧的权限常量转换为新的权限常量
// 参数:
//   - legacyPermission: 旧的权限常量
//
// 返回:
//   - ModelPermission: 新的权限常量
func ConvertLegacyPermission(legacyPermission string) ModelPermission {
	switch legacyPermission {
	case "viewModel":
		return PermissionViewSharedModel
	case "createModel":
		return PermissionCreateSharedModel
	case "modifyModel":
		return PermissionModifySharedModelMeta
	case "deleteModel":
		return PermissionDeleteSharedModel
	case "shareModel":
		return PermissionCreateSharedModel // 分享模型需要创建权限
	case "useModel":
		return PermissionViewSharedModel // 使用模型需要查看权限
	default:
		return PermissionViewSharedModel // 默认返回查看权限
	}
}
