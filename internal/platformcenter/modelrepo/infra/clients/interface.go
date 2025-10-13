// Package clients 定义worker服务客户端接口
package clients

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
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

	// IAM 相关接口
	IAMClient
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
}

// IAMClient IAM 服务客户端接口
//
// 提供身份认证和权限管理相关的功能，包括权限检查和组织结构获取。
type IAMClient interface {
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
}
