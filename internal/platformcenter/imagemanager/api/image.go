// Package api 定义了镜像管理模块提供给其他模块访问的 函数 API 接口
package api

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"

	"gorm.io/gorm"
)

// ImageInfo 表示镜像的基本信息
type ImageInfo struct {
	ID             string `json:"id"`
	Size           int64  `json:"size"`
	OwnerID        string `json:"owner_id"`
	OwnerType      string `json:"owner_type"`
	ProjectID      string `json:"project_id"`
	OrganizationID string `json:"organization_id"`
}

// ImageQuotaUsage 表示所有状态为 Active 的自定义镜像列表
type ImageQuotaUsage struct {
	ActiveImages []ImageInfo `json:"active_images"`
	Total        int         `json:"total"`
}

// GetImageQuotaUsage 获取所有状态为 Active 的自定义镜像列表
func GetImageQuotaUsage(db *gorm.DB) (ImageQuotaUsage, error) {
	repo, err := repositories.NewImageRepository(db)
	if err != nil {
		return ImageQuotaUsage{}, err
	}

	filter := &repositories.ImageFilter{
		Type:   models.Custom,
		Status: models.Active,
	}
	images, total, err := repo.List(filter, 0, 0) // limit和offset都为0表示不分页
	if err != nil {
		return ImageQuotaUsage{}, err
	}
	result := ImageQuotaUsage{
		ActiveImages: make([]ImageInfo, 0, total),
		Total:        total,
	}
	for _, img := range images {
		result.ActiveImages = append(result.ActiveImages, ImageInfo{
			ID:        img.ID.String(),
			Size:      img.Size,
			OwnerID:   img.OwnerID,
			OwnerType: img.OwnerType.String(),
			ProjectID: func() string {
				if img.ProjectID != nil {
					return img.ProjectID.String()
				}
				return ""
			}(),
			OrganizationID: func() string {
				if img.OrganizationID != nil {
					return img.OrganizationID.String()
				}
				return ""
			}(),
		})
	}
	return result, nil
}
