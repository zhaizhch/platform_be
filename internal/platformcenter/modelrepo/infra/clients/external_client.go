// Package clients 实现统一的外部服务客户端
package clients

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"

	"gorm.io/gorm"
)

// realExternalClient 统一外部服务客户端的实际实现
//
// 该结构体组合了各个子模块的客户端，提供统一的接口访问。
// 遵循组合优于继承的设计原则，通过组合实现接口的统一。
type realExternalClient struct {
	db *gorm.DB
}

// 确保 realExternalClient 实现了所有子接口
var (
	_ ProjectManagerClient = (*realExternalClient)(nil)
	_ IAMClient            = (*realExternalClient)(nil)
)

// NewExternalClient 创建新的外部服务客户端实例
//
// 参数：
// - db: 数据库连接，用于需要数据库访问的外部接口
//
// 返回值：
// - ExternalClient：外部服务客户端接口的实现
func NewExternalClient(db *gorm.DB) ExternalClient {
	return &realExternalClient{
		db: db,
	}
}

// ===========================================
// ProjectManagerClient 接口实现
// ===========================================

// GetProjectsWithIDs 根据项目ID列表获取项目信息
func (c *realExternalClient) GetProjectsWithIDs(
	ctx context.Context,
	projectIDs []types.UUID,
) ([]*api.SimplifiedOrgUnitInfo, error) {
	_ = ctx
	if len(projectIDs) == 0 {
		return nil, nil
	}

	// 使用ProjectManagementDBModel获取项目信息
	pmDBModel := dbmodel.NewDBModel(c.db)
	projects, err := pmDBModel.GetProjectsWithIDs(projectIDs)
	if err != nil {
		return nil, err
	}

	// 转换为客户端接口格式
	result := make([]*api.SimplifiedOrgUnitInfo, 0, len(projects))
	for _, project := range projects {
		result = append(result, &api.SimplifiedOrgUnitInfo{
			ID:       project.ID,
			Name:     project.Name,
			Status:   project.Status,
			ParentID: project.ParentID,
			OwnerID:  project.OwnerID,
		})
	}

	return result, nil
}

// ===========================================
// IAMClient 接口实现
// ===========================================

// CheckAuth 检查用户权限
func (c *realExternalClient) CheckAuth(
	ctx context.Context,
	userID int64,
	orgUUID, projectUUID types.UUID,
	permission string,
) error {
	_ = ctx
	_ = userID
	_ = orgUUID
	_ = projectUUID
	_ = permission
	// TODO: 实现IAM权限检查
	// 这里应该调用IAM服务来检查用户权限
	// 暂时返回nil，表示权限检查通过
	return nil
}
