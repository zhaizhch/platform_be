// internalservice 包实现了镜像管理的业务逻辑层（internalservice），协调 repository 完成复杂操作。
package internalservice

import (
	"errors"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
)

// InternalService 定义了镜像管理对外提供的业务接口。
type InternalService interface {
	// CreateImage 创建镜像，返回 image, operationID(异步操作ID), error。
	CreateImage(req *CreateImageRequest) (*models.Image, string, error)
	// GetImage 获取镜像详情及其标签列表。
	GetImage(id types.UUID) (*models.Image, []*models.ImageLabel, error)
	// ListImages 列表查询镜像，支持过滤与分页。
	ListImages(filter repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error)
	// UpdateImageMetadata 更新镜像的描述与标签。
	UpdateImageMetadata(id types.UUID, description string, labels []*models.ImageLabel) error
	// DeleteImage 删除镜像，返回异步操作 ID 或错误。
	DeleteImage(id types.UUID) (string, error)
	// GetFQIN 返回镜像的 FQIN 字符串。
	GetFQIN(id types.UUID) (string, error)
}

// CreateImageRequest 表示创建镜像所需的请求参数。
type CreateImageRequest struct {
	Name        string               // 镜像名
	Tag         string               // 镜像 Tag
	From        string               // 来源（FQIN 或 workspace UUID）
	UsedFor     []string             // 用途列表
	Description string               // 描述
	Labels      []*models.ImageLabel // 标签列表
	SourceType  models.SourceType    // 来源类型
	CreatorID   int64                // 创建者 ID
	OwnerID     string               // 所有者 ID
	OwnerType   types.OwnerType      // 所有者类型
}

// internalService 是 InternalService 的实现，持有各个 repository 的依赖。
type internalService struct {
	imageRepo repositories.ImageRepository
	opRepo    repositories.OperationRepository
}

// NewInternalService 创建 InternalService 实例，需要传入 image/label/operation 三个仓库实现，均不能为空。
func NewInternalService(
	imageRepo repositories.ImageRepository,
	opRepo repositories.OperationRepository,
) (InternalService, error) {
	if imageRepo == nil || opRepo == nil {
		return nil, errors.New("invalid repository")
	}
	return &internalService{
		imageRepo: imageRepo,
		opRepo:    opRepo,
	}, nil
}

// CreateImage 创建镜像的业务逻辑（TODO：尚未实现）。
func (s *internalService) CreateImage(req *CreateImageRequest) (*models.Image, string, error) {
	// TODO: 实现创建镜像的业务逻辑
	return nil, "", errors.New("not implemented")
}

// GetImage 获取镜像及其标签。
func (s *internalService) GetImage(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
	if id.IsEmpty() {
		return nil, nil, errors.New("image ID is required")
	}
	image, err := s.imageRepo.GetByID(id)
	if err != nil {
		return nil, nil, err
	}

	labels, err := s.imageRepo.GetLabelsForImage(id)
	if err != nil {
		return nil, nil, err
	}

	return image, labels, nil
}

// ListImages 列表查询镜像（TODO：尚未实现）。
func (s *internalService) ListImages(filter repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
	// TODO: 实现获取镜像列表的业务逻辑
	return nil, 0, errors.New("not implemented")
}

// UpdateImageMetadata 更新镜像元数据（描述、标签）（TODO：尚未实现）。
func (s *internalService) UpdateImageMetadata(id types.UUID, description string, labels []*models.ImageLabel) error {
	// TODO: 实现更新镜像元数据（描述、标签）的逻辑
	return errors.New("not implemented")
}

// DeleteImage 删除镜像，可能是异步操作（TODO：尚未实现）。
func (s *internalService) DeleteImage(id types.UUID) (string, error) {
	// TODO: 实现删除镜像
	return "", errors.New("not implemented")
}

// GetFQIN 返回镜像的 FQIN 字符串。
func (s *internalService) GetFQIN(id types.UUID) (string, error) {
	return s.imageRepo.GetFQIN(id)
}
