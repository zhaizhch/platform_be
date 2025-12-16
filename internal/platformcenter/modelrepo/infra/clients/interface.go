// Package clients 定义worker服务客户端接口
package clients

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbticket "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"
)

// WorkerClient 定义worker服务客户端接口
type WorkerClient interface {
	// DownloadModel 调用worker服务下载模型
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	//   - sourceInfo: 源信息（包含源网站、模型ID等）
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	DownloadModel(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
		sourceInfo map[string]interface{},
	) error

	// GetDownloadModelSize 获取下载模型的大小
	// 用于download模式，worker端会通过外部源网站的接口计算模型文件的真实总大小
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - sourceInfo: 源信息（包含源网站、模型ID等）
	// 返回:
	//   - int64: 模型文件总大小（字节）
	//   - error: 错误信息，如果成功则为nil
	GetDownloadModelSize(
		ctx context.Context,
		header *common.Header,
		sourceInfo map[string]interface{},
	) (int64, error)

	// GetDownloadProgress 获取模型版本下载进度
	// 用于download模式，调用worker服务获取指定模型版本的下载进度
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	// 返回:
	//   - progress: 下载进度，范围 0.0-1.0
	//   - currentSize: 当前已下载大小（字节）
	//   - totalSize: 总大小（字节）
	//   - error: 错误信息，如果成功则为nil
	GetDownloadProgress(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
	) (progress float64, currentSize, totalSize int64, err error)

	// CopyModel 复制模型文件
	// 用于save as模式，调用worker的copy作业接口异步复制模型版本文件
	// 注意：targetPath由worker服务根据revisionID自动计算，无需传入
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	//   - sourcePath: 源文件路径
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	CopyModel(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
		sourcePath string,
	) error

	// GetLocalModelSize 获取本地模型的大小
	// 用于save as模式，worker端通过内部文件系统的统计接口计算模型文件的真实大小
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - sourcePath: 源文件路径
	// 返回:
	//   - int64: 模型文件总大小（字节）
	//   - error: 错误信息，如果成功则为nil
	GetLocalModelSize(
		ctx context.Context,
		header *common.Header,
		sourcePath string,
	) (int64, error)

	// ShareModel 分享模型版本
	// 用于share模式，调用worker创建软链接，将源版本的source id关联到新版本
	// Worker 会：
	// - 创建 file_mount_path 的软链接指向源版本 source id 对应的 file_storage_path
	// - 将 source id 填入 revision 表的 source_id 字段
	// - 根据 source 的状态更新版本和模型的状态
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 新模型ID
	//   - revisionID: 新版本ID
	//   - sourceID: 源版本的 SourceID（用于创建软链接和关联）
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	ShareModel(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
		sourceID *types.UUID,
	) error

	// DeleteRevision 调用worker服务删除模型版本
	// Worker 负责文件系统清理，包括：
	// - 停止作业（如果有）：如果 revision 有正在运行的下载/复制任务，必须停止
	// - 删除软链接：删除文件挂载路径（unmount）
	// - 清理 source（如果唯一关联）：如果 revision 是 source 的唯一关联，删除 source 文件和 source 的 db 记录
	//
	// 注意：
	// - Worker 不删除数据库中的 revision 记录，由 Platform Center 负责删除（软删除）
	// - 必须是幂等操作：重复调用必须返回成功，即使文件/revision 已经删除
	//   - DELETING 状态无法区分文件是否已清理
	//   - 如果第一次调用成功但后续步骤失败，错误处理机制会重试
	//   - 检查文件/软链接是否存在，不存在则视为成功
	// - 不区分导入方式（MANUAL_UPLOAD/DOWNLOAD/SAVE_AS），统一处理 source 清理
	//
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	DeleteRevision(ctx context.Context, header *common.Header, modelID, revisionID *types.UUID) error

	// DeleteSourceFiles 调用worker服务删除源文件存储路径
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - sourceID: 源ID
	//   - storagePath: 存储路径
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	DeleteSourceFiles(ctx context.Context, header *common.Header, sourceID *types.UUID, storagePath string) error

	// RedownloadModel 重新下载已存在的模型版本
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID（必须已存在）
	//   - sourceInfo: 源信息（包含源网站、模型ID等）
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	RedownloadModel(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
		sourceInfo map[string]interface{},
	) error

	// StopModel 终止模型的下载或复制任务
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	StopModel(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
	) error

	// CompleteUpload 完成手动上传，更新源文件统计信息并更新版本/模型状态
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	//   - readmeFilename: README文件名（可选，默认为"README.md"）
	// 返回:
	//   - []byte: 响应体内容（JSON格式）
	//   - error: 错误信息，如果成功则为nil
	CompleteUpload(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
		readmeFilename string,
	) ([]byte, error)

	// ManualUploadModel 创建手动上传模型版本的目录结构
	// 用于 manual upload 模式，worker 负责创建：
	// - file_storage_path: 存储 source 文件的目录（根据 sourceID 生成）
	// - file_mount_path: 软连接到 source 的目录（从数据库读取 revision.file_mount_path）
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	//   - sourceID: 源ID（用于生成 storage_path）
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	// 注意：
	//   - Worker 需要从数据库读取 revision.file_mount_path 和 source.file_storage_path
	//   - 路径格式由 Platform Center 和 Worker 约定，Worker 不需要返回路径
	ManualUploadModel(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID, sourceID *types.UUID,
	) error
}

// ExternalClient 统一的外部服务客户端接口
//
// 该接口封装了对所有外部模块的调用，包括 ProjectManager、IAM 等。
// 通过统一的接口抽象，便于在测试时使用 Fake 实现，也便于后续扩展和维护。
// 注意：QuotaManagerClient 和 JobClient 作为独立的客户端，不包含在此接口中。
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

	// BatchGetOrgUnitNames 批量获取组织和项目名称
	// 通过ProjectManager的GetOrgUnitsWithIDs接口批量获取组织和项目名称
	// 参数:
	//   - ctx: 上下文
	//   - orgIDs: 组织ID集合
	//   - projectIDs: 项目ID集合
	// 返回:
	//   - map[string]string: 组织ID到组织名称的映射
	//   - map[string]string: 项目ID到项目名称的映射
	//   - error: 批量查询过程中的错误
	BatchGetOrgUnitNames(
		ctx context.Context,
		orgIDs, projectIDs map[string]bool,
	) (orgNames map[string]string, projectNames map[string]string, err error)
}

// AuthClient Auth 服务客户端接口
//
// 提供身份认证和权限管理相关的功能，包括权限检查和组织结构获取。
type AuthClient interface {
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
	//   - inManagementMode: 是否在管理模式
	// 返回:
	//   - bool: 是否是项目成员
	//   - error: 错误信息，如果成功则为nil
	IsProjectMember(userID int64, projectID types.UUID, failOnNonActive bool, inManagementMode bool) (bool, error)

	// IsOrganizationMember 检查用户是否是组织成员
	// 参数:
	//   - userID: 用户ID
	//   - organizationID: 组织ID
	//   - failOnNonActive: 是否在非活跃组织时失败
	//   - inManagementMode: 是否在管理模式
	// 返回:
	//   - bool: 是否是组织成员
	//   - error: 错误信息，如果成功则为nil
	IsOrganizationMember(
		userID int64,
		organizationID types.UUID,
		failOnNonActive bool,
		inManagementMode bool,
	) (bool, error)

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

	// IsProjectAdmin 检查用户是否为项目管理员
	// 通过调用 GetUserRolesInOrgUnit 获取用户在项目中的角色，检查是否包含项目管理员角色
	// 参数:
	//   - ctx: 上下文
	//   - userID: 用户ID
	//   - projectID: 项目ID
	// 返回:
	//   - bool: 是否为项目管理员
	//   - error: 错误信息，如果成功则为nil
	IsProjectAdmin(ctx context.Context, userID int64, projectID types.UUID) (bool, error)

	// IsOrganizationAdmin 检查用户是否为组织管理员
	// 通过调用 GetUserRolesInOrgUnit 获取用户在组织中的角色，检查是否包含组织管理员角色
	// 参数:
	//   - ctx: 上下文
	//   - userID: 用户ID
	//   - orgID: 组织ID
	// 返回:
	//   - bool: 是否为组织管理员
	//   - error: 错误信息，如果成功则为nil
	IsOrganizationAdmin(ctx context.Context, userID int64, orgID types.UUID) (bool, error)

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

	// ResolveAdminScope 汇总管理员模式可访问的组织与项目范围
	// 参数:
	//   - userID: 管理员用户 ID
	// 返回:
	//   - apipm.AdminScope: 管理员范围信息，若 userID 无效则返回空范围
	//   - error: 查询范围失败时返回的错误
	ResolveAdminScope(userID int64) (apipm.AdminScope, error)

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

// QuotaManagerClient 定义配额管理器客户端接口
//
// 提供配额管理相关的功能，包括存储配额的扣除和释放。
// 根据模型的OwnerType来决定使用哪种实体信息，不依赖header。
type QuotaManagerClient interface {
	// DeductStorageQuota 扣除存储配额
	// 参数:
	//   - ctx: 上下文
	//   - ownerType: 拥有者类型（USER, PROJECT, ORGANIZATION, PLATFORM）
	//   - ownerID: 拥有者ID（用户ID、项目ID、组织ID或平台ID）
	//   - projectID: 项目ID（用于用户级模型）
	//   - assetType: 资产类型（model, image, data）
	//   - assetID: 资产ID
	//   - size: 扣除的配额大小（字节）
	//   - force: 是否强制扣除
	// 返回:
	//   - bool: 是否扣除成功
	//   - error: 错误信息，如果成功则为nil
	DeductStorageQuota(
		ctx context.Context,
		ownerType types.OwnerType,
		ownerID string,
		projectID string,
		assetType string,
		assetID types.UUID,
		size int64,
		force bool,
	) (bool, error)

	// ReleaseStorageQuota 释放存储配额
	// 参数:
	//   - ctx: 上下文
	//   - ownerType: 拥有者类型（USER, PROJECT, ORGANIZATION, PLATFORM）
	//   - ownerID: 拥有者ID（用户ID、项目ID、组织ID或平台ID）
	//   - projectID: 项目ID（用于用户级模型）
	//   - assetType: 资产类型（model, image, data）
	//   - assetID: 资产ID
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	ReleaseStorageQuota(
		ctx context.Context,
		ownerType types.OwnerType,
		ownerID string,
		projectID string,
		assetType string,
		assetID types.UUID,
	) error

	// CheckStorageQuota 检查存储配额是否足够
	// 参数:
	//   - ctx: 上下文
	//   - ownerType: 拥有者类型（USER, PROJECT, ORGANIZATION, PLATFORM）
	//   - ownerID: 拥有者ID（用户ID、项目ID、组织ID或平台ID）
	//   - projectID: 项目ID（用于用户级模型）
	//   - assetType: 资产类型（model, image, data）
	//   - assetID: 资产ID
	//   - size: 需要检查的配额大小（字节）
	// 返回:
	//   - bool: 配额是否足够
	//   - error: 错误信息，如果成功则为nil
	CheckStorageQuota(
		ctx context.Context,
		ownerType types.OwnerType,
		ownerID string,
		projectID string,
		assetType string,
		assetID types.UUID,
		size int64,
	) (bool, error)
}

// TicketManagerClient 定义工单管理器客户端接口
//
// 提供工单管理相关的功能，专门用于模型导入工单的创建和管理。
type TicketManagerClient interface {
	// CreateModelImportTicket 创建模型导入工单
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	//   - path: 文件路径
	//   - size: 文件大小（字节）
	//   - title: 工单标题
	//   - description: 工单描述
	//   - comment: 工单备注
	// 返回:
	//   - string: 创建的工单ID
	//   - error: 错误信息，如果成功则为nil
	CreateModelImportTicket(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID types.UUID,
		path string,
		size int64,
		title, description, comment string,
	) (string, error)

	// GetTicketByID 根据工单ID获取工单详情
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - ticketID: 工单ID
	// 返回:
	//   - *pbticket.GetTicketByIdResponse: 工单详情
	//   - error: 错误信息，如果成功则为nil
	GetTicketByID(
		ctx context.Context,
		header *common.Header,
		ticketID string,
	) (*pbticket.GetTicketByIdResponse, error)

	// UpdateTicket 更新工单状态
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - ticketID: 工单ID
	//   - action: 工单操作
	//   - comment: 操作备注
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	UpdateTicket(
		ctx context.Context,
		header *common.Header,
		ticketID string,
		action pbticket.TicketAction,
		comment string,
	) error
}
