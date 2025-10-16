// Package internalservice 包实现了镜像管理的业务逻辑层（internalservice），协调 repository 完成复杂操作。
package internalservice

import (
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"

	"go.uber.org/zap"
)

// InternalService 定义了镜像管理对外提供的业务接口。
type InternalService interface {
	// CreateImage 创建镜像，返回 image, operationID(异步操作ID), error。
	CreateImage(req *CreateImageRequest) (*models.Image, string, error)
	// GetImage 获取镜像详情及其标签列表。
	GetImage(id types.UUID) (*models.Image, []*models.ImageLabel, error)
	// ListImages 列表查询镜像，支持过滤与分页。
	ListImages(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error)
	// UpdateImageMetadata 更新镜像的描述与标签。
	UpdateImageMetadata(id types.UUID, description *string, labels []*models.ImageLabel) error
	// DeleteImage 删除镜像，force 为 true 时跳过状态检查，返回异步操作 ID 或错误。
	DeleteImage(id types.UUID, force bool) (string, codes.ErrorCode, error)
	// GetFQIN 返回镜像的 FQIN 字符串。
	GetFQIN(id types.UUID) (string, error)
	// SetImageStatus 设置镜像状态
	SetImageStatus(imageID types.UUID, status models.Status) error
	// SetOperationStatus 设置操作状态
	SetOperationStatus(operationID string, status models.OpStatus, logger *zap.SugaredLogger) error
	// GetLabelsForImage 查询指定镜像的所有标签
	GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error)
	// 按 ownerType/ownerId/scopeType/scopeId 查询镜像
	ListImagesByOwner(ownerTypeStr, ownerID, scopeTypeStr, scopeID string) ([]*models.Image, error)
	// 查询 type=custom, owner_type=platform 的所有镜像
	ListPlatformCustomImages() ([]*models.Image, error)
	// ExistsByFQIN 检查指定FQIN是否存在
	ExistsByFQIN(fqin string) (bool, error)
	// CreateImageFromShare 复制镜像并创建操作
	CreateImageFromShare(
		newImage *models.Image,
		labels []*models.ImageLabel,
		originID types.UUID,
	) (*models.Image, string, error)
}

// CreateImageRequest 表示创建镜像所需的请求参数。
type CreateImageRequest struct {
	Name           string               // 镜像名
	Tag            string               // 镜像 Tag
	From           string               // 来源（FQIN 或 workspace UUID）
	UsedFor        []string             // 用途列表
	Description    string               // 描述
	Labels         []*models.ImageLabel // 标签列表
	SourceType     models.SourceType    // 来源类型
	CreatorID      int64                // 创建者 ID
	OwnerID        string               // 所有者 ID
	OwnerType      types.OwnerType      // 所有者类型
	ProjectID      types.UUID           // 项目 ID
	OrganizationID types.UUID           // 组织 ID
	ClusterID      types.UUID           // 集群 ID
}

// internalService 是 InternalService 的实现，持有各个 repository 的依赖。
type internalService struct {
	imageRepo repositories.ImageRepository
	opRepo    repositories.OperationRepository
}

// ExistsByFQIN 检查指定 FQIN 是否已存在镜像。
func (s *internalService) ExistsByFQIN(fqin string) (bool, error) {
	return s.imageRepo.ExistsByFQIN(fqin)
}

// CreateImageFromShare 复制镜像元数据并创建新镜像及操作记录。
func (s *internalService) CreateImageFromShare(
	newImage *models.Image,
	labels []*models.ImageLabel,
	originID types.UUID,
) (*models.Image, string, error) {
	newImage.Type = models.Custom
	newImage.Status = models.Copying
	newImage.SourceType = models.Copy
	newImage.SourceFrom = originID.String()

	// 创建操作记录
	operation := &models.ImageOperation{
		ID:            types.NewUUID(),
		TargetID:      newImage.ID,
		TargetType:    models.ImageTarget,
		OperationType: models.CopyOp,
		Status:        models.Pending,
		CreatorID:     newImage.CreatorID,
		CreatedAt:     time.Now(),
	}

	tx := s.imageRepo.Begin()
	if err := tx.Create(newImage).Error; err != nil {
		tx.Rollback()
		return nil, "", err
	}
	for _, label := range labels {
		label.ImageID = newImage.ID
	}
	if len(labels) > 0 {
		if err := tx.Create(&labels).Error; err != nil {
			tx.Rollback()
			return nil, "", err
		}
	}
	if err := tx.Create(operation).Error; err != nil {
		tx.Rollback()
		return nil, "", err
	}
	if err := tx.Commit().Error; err != nil {
		return nil, "", err
	}
	return newImage, operation.ID.String(), nil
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

// GetLabelsForImage 查询指定镜像的所有标签
func (s *internalService) GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error) {
	return s.imageRepo.GetLabelsForImage(imageID)
}

// CreateImage 创建镜像的业务逻辑。
func (s *internalService) CreateImage(req *CreateImageRequest) (*models.Image, string, error) {
	usedFor := utils.ToModelUsedFor(req.UsedFor)

	repoName := utils.GenerateRepoName(req.OwnerType, req.OwnerID, req.Name, req.Tag)

	image := &models.Image{
		ID:             types.NewUUID(),
		Name:           req.Name,
		Tag:            req.Tag,
		Description:    req.Description,
		Type:           models.Custom,
		UsedFor:        usedFor,
		SourceType:     req.SourceType,
		Status:         models.Importing,
		CreatorID:      req.CreatorID,
		OwnerID:        req.OwnerID,
		OwnerType:      req.OwnerType,
		SourceFrom:     req.From,
		ProjectID:      &req.ProjectID,
		OrganizationID: &req.OrganizationID,
		ClusterID:      &req.ClusterID,
		Fqin:           repoName,
	}

	// 创建操作记录
	operation := &models.ImageOperation{
		ID:            types.NewUUID(),
		TargetID:      image.ID,
		TargetType:    models.ImageTarget,
		OperationType: models.ImportOp,
		Status:        models.Pending,
		CreatorID:     req.CreatorID,
		CreatedAt:     time.Now(),
	}

	// 开始事务
	tx := s.imageRepo.Begin()

	// 创建镜像
	if err := tx.Create(image).Error; err != nil {
		tx.Rollback()
		return nil, "", err
	}

	// 创建标签
	for _, label := range req.Labels {
		label.ImageID = image.ID
		if err := tx.Create(label).Error; err != nil {
			tx.Rollback()
			return nil, "", err
		}
	}

	// 创建操作
	if err := tx.Create(operation).Error; err != nil {
		tx.Rollback()
		return nil, "", err
	}

	// 提交事务
	if err := tx.Commit().Error; err != nil {
		return nil, "", err
	}

	return image, operation.ID.String(), nil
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

// ListImages 列表查询镜像
func (s *internalService) ListImages(
	filter *repositories.ImageFilter,
	offset, limit int,
) ([]*models.Image, int, error) {
	return s.imageRepo.List(filter, offset, limit)
}

// UpdateImageMetadata 更新镜像元数据（描述、标签）。
func (s *internalService) UpdateImageMetadata(id types.UUID, description *string, labels []*models.ImageLabel) error {
	image, err := s.imageRepo.GetByID(id)
	if err != nil {
		return err
	}
	if description != nil { // 允许空字符串更新描述
		image.Description = *description
		if err := s.imageRepo.Update(image); err != nil {
			return err
		}
	}
	return s.imageRepo.UpsertLabelsForImage(id, labels)
}

// DeleteImage 删除镜像
func (s *internalService) DeleteImage(id types.UUID, force bool) (string, codes.ErrorCode, error) {
	image, err := s.imageRepo.GetByID(id)
	if err != nil {
		return "", codes.ImageNotFound, err
	}

	if image.Type != models.Custom {
		return "", codes.ImageNotCustom, errors.New("only custom images can be deleted")
	}

	if !force && image.Status != models.Active && image.Status != models.Failed {
		return "", codes.ImageNotInActiveOrFailedState, errors.New("image not in active or failed state")
	}

	// 创建删除操作
	operation := &models.ImageOperation{
		ID:            types.NewUUID(),
		TargetID:      id,
		TargetType:    models.ImageTarget,
		OperationType: models.DeleteOp,
		Status:        models.Pending,
		CreatorID:     image.CreatorID,
		CreatedAt:     time.Now(),
	}

	// 将创建操作、删除标签、更新镜像状态放入同一个事务中
	tx := s.imageRepo.Begin()
	if tx == nil {
		return "", codes.ImageOperationCreateFailed, errors.New("failed to begin image delete transaction")
	}
	if tx.Error != nil {
		return "", codes.ImageOperationCreateFailed, tx.Error
	}

	// 在事务中创建操作记录
	if err := tx.Create(operation).Error; err != nil {
		tx.Rollback()
		return "", codes.ImageOperationCreateFailed, err
	}

	// 在事务中删除该镜像的所有标签
	if err := tx.Where("image_id = ?", id.String()).Delete(&models.ImageLabel{}).Error; err != nil {
		tx.Rollback()
		return "", codes.ImageLabelDeleteFailed, err
	}

	// 在事务中更新镜像状态为删除中
	image.Status = models.Deleting
	if err := tx.Save(image).Error; err != nil {
		tx.Rollback()
		return "", codes.ImageStatusUpdateFailed, err
	}

	// 提交事务
	if err := tx.Commit().Error; err != nil {
		tx.Rollback()
		return "", codes.ImageStatusUpdateFailed, err
	}

	return operation.ID.String(), codes.ErrorCode{}, nil
}

// GetFQIN 返回镜像的 FQIN 字符串。
func (s *internalService) GetFQIN(id types.UUID) (string, error) {
	fqin, err := s.imageRepo.GetFQIN(id)
	if err != nil {
		return "", err
	}
	return fqin, nil
}

// SetImageStatus 设置镜像状态
func (s *internalService) SetImageStatus(imageID types.UUID, status models.Status) error {
	return s.imageRepo.SetStatus(imageID, status)
}

// SetOperationStatus 设置操作状态
func (s *internalService) SetOperationStatus(
	operationID string,
	status models.OpStatus,
	logger *zap.SugaredLogger,
) error {
	// delegate to operation repository implementation
	if err := s.opRepo.SetStatus(operationID, status); err != nil {
		logger.Errorf("failed to set operation status: %v", err)
		return err
	}
	return nil
}

// 按 ownerType/ownerId/scopeType/scopeId 查询镜像
func (s *internalService) ListImagesByOwner(
	ownerTypeStr, ownerID, scopeTypeStr, scopeID string,
) ([]*models.Image, error) {
	filter := &repositories.ImageFilter{}
	filter.OwnerType = utils.ToModelOwnerType(ownerTypeStr)
	filter.OwnerID = ownerID
	filter.Type = models.Custom // 只清理自定义镜像
	// scopeTypeStr: "platform"/"organization"/"project"
	switch scopeTypeStr {
	case "platform":
		// 平台镜像无需额外字段
	case "organization":
		filter.OrganizationID, _ = types.ParseUUID(scopeID)
	case "project":
		filter.ProjectID, _ = types.ParseUUID(scopeID)
	}
	images, _, err := s.ListImages(filter, 0, 0)
	return images, err
}

// 查询 type=custom, owner_type=platform 的所有镜像
func (s *internalService) ListPlatformCustomImages() ([]*models.Image, error) {
	filter := &repositories.ImageFilter{}
	filter.Type = models.Custom
	filter.OwnerType = utils.ToModelOwnerType("platform")
	images, _, err := s.ListImages(filter, 0, 10000)
	return images, err
}
