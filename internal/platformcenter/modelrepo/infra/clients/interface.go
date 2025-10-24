// Package clients 定义worker服务客户端接口
package clients

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// WorkerClient 定义worker服务客户端接口
type WorkerClient interface {
	// DownloadModel 调用worker服务下载模型
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	//   - importMethod: 导入方法
	//   - sourceInfo: 源信息（包含源网站、模型ID等）
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	DownloadModel(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
		importMethod string,
		sourceInfo map[string]interface{},
	) error

	// UnmountModel 调用worker服务卸载模型挂载路径
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - revisionID: 版本ID
	//   - mountPath: 挂载路径
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	UnmountModel(ctx context.Context, header *common.Header, revisionID *types.UUID, mountPath string) error

	// DeleteSourceFiles 调用worker服务删除源文件存储路径
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - sourceID: 源ID
	//   - storagePath: 存储路径
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	DeleteSourceFiles(ctx context.Context, header *common.Header, sourceID *types.UUID, storagePath string) error
}

// ExternalClient 统一的外部服务客户端接口
//
// 该接口封装了对所有外部模块的调用，包括 ProjectManager、IAM 等。
// 通过统一的接口抽象，便于在测试时使用 Fake 实现，也便于后续扩展和维护。
type ExternalClient interface {
	// ProjectManager 相关接口
	ProjectManagerClient

	// Auth 相关接口
	AuthClient
}

// ProjectManagerClient 定义项目管理器客户端接口
//
// 提供项目管理相关的功能，包括项目信息获取和组织结构查询。
type ProjectManagerClient interface {
	// GetProjectsWithIDs 根据项目ID列表获取项目信息
	// 参数:
	//   - ctx: 上下文
	//   - projectIDs: 项目ID列表
	// 返回:
	//   - []*SimplifiedOrgUnitInfo: 项目信息列表
	//   - error: 错误信息，如果成功则为nil
	GetProjectsWithIDs(ctx context.Context, projectIDs []types.UUID) ([]*api.SimplifiedOrgUnitInfo, error)

	// CheckProjectActive 检查项目是否处于活跃状态
	// 参数:
	//   - ctx: 上下文
	//   - projectUUID: 项目UUID
	// 返回:
	//   - bool: 是否活跃
	//   - error: 错误信息，如果成功则为nil
	CheckProjectActive(ctx context.Context, projectUUID types.UUID) (bool, error)

	// CheckOrganizationActive 检查组织是否处于活跃状态
	// 参数:
	//   - ctx: 上下文
	//   - organizationUUID: 组织UUID
	// 返回:
	//   - bool: 是否活跃
	//   - error: 错误信息，如果成功则为nil
	CheckOrganizationActive(ctx context.Context, organizationUUID types.UUID) (bool, error)
}

// AuthClient Auth 服务客户端接口
//
// 提供身份认证和权限管理相关的功能，包括权限检查和组织结构获取。
type AuthClient interface {
	// CheckAuth 检查用户在当前组织单元中对指定操作的权限
	//
	// 该接口用于验证用户是否有权限在指定项目中执行特定操作。
	// 通过调用 IAM 服务的接口来验证用户权限，支持细粒度的权限控制。
	//
	// 参数：
	// - ctx context.Context：上下文，用于传递请求信息和超时控制
	// - userID int64：用户ID
	// - orgUUID types.UUID：组织UUID，不为空时检查组织级别权限
	// - projectUUID types.UUID：项目UUID，不为空时检查项目级别权限
	// - permission string：要检查的权限类型
	//
	// 返回值：
	// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
	CheckAuth(ctx context.Context, userID int64, orgUUID, projectUUID types.UUID, permission string) error

	// GetOrgUnitsUserHasPermission 获取用户有指定权限的组织单元列表
	// 参数:
	//   - ctx: 上下文
	//   - userID: 用户ID
	//   - permissionID: 权限ID
	//   - inManagementMode: 是否在管理模式
	// 返回:
	//   - []*apipm.OrgUnit: 组织单元列表
	//   - error: 错误信息，如果成功则为nil
	GetOrgUnitsUserHasPermission(
		ctx context.Context,
		userID int64,
		permissionID int64,
		inManagementMode bool,
	) ([]*apipm.OrgUnit, error)

	// IsProjectMember 检查用户是否是项目成员
	// 参数:
	//   - userID: 用户ID
	//   - projectID: 项目ID
	//   - failOnNonActive: 是否在非活跃项目时失败
	// 返回:
	//   - bool: 是否是项目成员
	//   - error: 错误信息，如果成功则为nil
	IsProjectMember(userID int64, projectID types.UUID, failOnNonActive bool) (bool, error)

	// IsOrganizationMember 检查用户是否是组织成员
	// 参数:
	//   - userID: 用户ID
	//   - organizationID: 组织ID
	//   - failOnNonActive: 是否在非活跃组织时失败
	// 返回:
	//   - bool: 是否是组织成员
	//   - error: 错误信息，如果成功则为nil
	IsOrganizationMember(userID int64, organizationID types.UUID, failOnNonActive bool) (bool, error)

	// GetUserOrganizationsWithPermission 获取用户有指定权限的组织列表
	// 参数:
	//   - ctx: 上下文
	//   - userID: 用户ID
	//   - permission: 权限类型
	// 返回:
	//   - []types.UUID: 组织UUID列表
	//   - error: 错误信息，如果成功则为nil
	GetUserOrganizationsWithPermission(
		ctx context.Context,
		userID int64,
		permission domain.ModelPermission,
	) ([]types.UUID, error)

	// GetUserProjectsWithPermission 获取用户有指定权限的项目列表
	// 参数:
	//   - ctx: 上下文
	//   - userID: 用户ID
	//   - permission: 权限类型
	// 返回:
	//   - []types.UUID: 项目UUID列表
	//   - error: 错误信息，如果成功则为nil
	GetUserProjectsWithPermission(
		ctx context.Context,
		userID int64,
		permission domain.ModelPermission,
	) ([]types.UUID, error)

	// GetUserAccessibleProjects 获取用户可访问的项目列表
	// 这是一个快速接口，固定使用 PermissionViewProjectMeta 权限
	// 参数:
	//   - ctx: 上下文
	//   - userID: 用户ID
	// 返回:
	//   - []types.UUID: 项目UUID列表
	//   - error: 错误信息，如果成功则为nil
	GetUserAccessibleProjects(ctx context.Context, userID int64) ([]types.UUID, error)

	// GetUserAccessibleOrganizations 获取用户可访问的组织列表
	// 这是一个快速接口，固定使用 PermissionViewOrganizationMeta 权限
	// 参数:
	//   - ctx: 上下文
	//   - userID: 用户ID
	// 返回:
	//   - []types.UUID: 组织UUID列表
	//   - error: 错误信息，如果成功则为nil
	GetUserAccessibleOrganizations(ctx context.Context, userID int64) ([]types.UUID, error)

	// IsPlatformAdmin 检查用户是否为平台管理员
	// 通过调用 GetUserRolesInOrgUnit 获取用户的全局角色，检查是否包含 admin 角色
	// 参数:
	//   - ctx: 上下文
	//   - userID: 用户ID
	// 返回:
	//   - bool: 是否为平台管理员
	//   - error: 错误信息，如果成功则为nil
	IsPlatformAdmin(ctx context.Context, userID int64) (bool, error)

	// CheckProjectPermissions 检查项目级别的权限
	// 参数:
	//   - ctx: 上下文
	//   - inManagementMode: 是否在管理模式
	//   - userID: 用户ID
	//   - orgID: 组织ID（可选，传了就检查组织权限，不传就不检查）
	//   - projectID: 项目ID
	//   - permission: 权限类型
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	CheckProjectPermissions(
		ctx context.Context,
		inManagementMode bool,
		userID int64,
		orgID *types.UUID,
		projectID types.UUID,
		permission domain.ModelPermission,
	) error

	// CheckOrganizationPermissions 检查组织级别的权限
	// 参数:
	//   - ctx: 上下文
	//   - inManagementMode: 是否在管理模式
	//   - userID: 用户ID
	//   - orgID: 组织ID
	//   - permission: 权限类型
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	CheckOrganizationPermissions(
		ctx context.Context,
		inManagementMode bool,
		userID int64,
		orgID types.UUID,
		permission domain.ModelPermission,
	) error

	// // CheckPlatformPermissions 检查平台级别的权限
	// // 参数:
	// //   - ctx: 上下文
	// //   - inManagementMode: 是否在管理模式
	// //   - userID: 用户ID
	// //   - permission: 权限类型
	// // 返回:
	// //   - error: 错误信息，如果成功则为nil
	// CheckPlatformPermissions(ctx context.Context, inManagementMode bool, userID int64, permission domain.ModelPermission) error
}
