// Package repositories 提供与镜像相关的数据持久化仓库实现。
package repositories

import (
	"errors"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"

	"gorm.io/gorm"
)

// ImageRepository 定义了对镜像数据的 CRUD 操作接口。
// 实现方负责与底层数据库（gorm）交互。
type ImageRepository interface {
	Begin() *gorm.DB
	// Create 插入新的镜像记录，image 不能为 nil，且必须包含必要字段（name/tag）。
	Create(image *models.Image) error
	// Update 更新已有镜像记录，image 不能为 nil，且必须包含 ID。
	Update(image *models.Image) error
	// SoftDelete 对指定 id 的镜像执行软删除（设置 deleted_at 字段）。
	SoftDelete(id types.UUID) error
	// GetByID 根据 id 查询未被软删除的镜像记录。
	GetByID(id types.UUID) (*models.Image, error)
	// List 列出镜像，支持基本过滤与分页，返回列表、总数与错误。
	List(filter *ImageFilter, offset, limit int) ([]*models.Image, int, error)
	// GetFQIN 仅返回镜像的 FQIN 字段。
	GetFQIN(id types.UUID) (string, error)
	// ExistsByFQIN 检查指定 FQIN 的镜像是否存在（未被软删除）。
	ExistsByFQIN(fqin string) (bool, error)
	// SetStatus 更新镜像状态（原 utils.SetImageStatus 的下沉实现）
	SetStatus(id types.UUID, status models.Status) error
	// Label related operations (moved from LabelRepository)
	UpsertLabelsForImage(imageID types.UUID, labels []*models.ImageLabel) error
	GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error)
	DeleteLabelsForImage(imageID types.UUID) error
}

// ImageFilter 表示 List 查询时可使用的筛选条件。
type ImageFilter struct {
	Name           string            // 名称模糊匹配
	Type           models.ImageType  // 镜像类型
	SourceType     models.SourceType // 来源类型
	UsedFor        models.Bit16      // 用途位掩码
	Status         models.Status     // 状态
	OwnerTypes     []types.OwnerType // 所有者类型（多值）
	OwnerIDs       []string          // 所有者 ID（多值）
	ProjectIDs     []types.UUID      // 项目 ID（多值）
	Labels         []LabelFilter     // 标签过滤条件
	OwnerType      types.OwnerType   // 所有者类型
	OwnerID        string            // 所有者 ID
	ProjectID      types.UUID        // 项目 ID
	OrganizationID types.UUID        // 组织 ID
}

// LabelFilter 表示基于标签的过滤器，支持 key/value 的匹配。
type LabelFilter struct {
	Key   string         // 标签键，必填
	Value string         // 标签值（在 Exact 模式下生效）
	Match LabelMatchType // 匹配类型：Exists/Exact
}

// LabelMatchType 标签匹配模式枚举
type LabelMatchType int

const (
	// Exists 仅检查 Key 是否存在
	Exists LabelMatchType = iota + 1
	// Exact 精确匹配 Key 和 Value
	Exact
)

// imageRepository 是 ImageRepository 的 gorm 实现。
type imageRepository struct {
	db *gorm.DB // gorm DB 实例
}

// NewImageRepository 创建并返回一个 imageRepository 实例。db 不能为空。
func NewImageRepository(db *gorm.DB) (ImageRepository, error) {
	if db == nil {
		return nil, errors.New("nil gorm.DB passed to NewImageRepository")
	}
	return &imageRepository{db: db}, nil
}

// Create 实现 ImageRepository 接口，插入一条镜像记录。
// 入参校验：image 不能为空，name/tag 不能为空。
func (r *imageRepository) Create(image *models.Image) error {
	if image == nil {
		return errors.New("image is nil")
	}
	return r.db.Create(image).Error
}

// Update 更新镜像记录，要求 image 和 image.ID 有效。
func (r *imageRepository) Update(image *models.Image) error {
	if image == nil {
		return errors.New("image is nil")
	}
	if image.ID.IsEmpty() {
		return errors.New("image ID is empty")
	}
	image.UpdatedAt = time.Now()
	return r.db.Save(image).Error
}

// SoftDelete 对指定 id 的镜像执行软删除（设置 deleted_at）。
func (r *imageRepository) SoftDelete(id types.UUID) error {
	if id.IsEmpty() {
		return errors.New("id is empty")
	}
	return r.db.Where("id = ?", id.String()).Delete(&models.Image{}).Error
}

// GetByID 查询未被软删除的镜像记录。
func (r *imageRepository) GetByID(id types.UUID) (*models.Image, error) {
	if id.IsEmpty() {
		return nil, errors.New("id is empty")
	}
	var image models.Image
	err := r.db.Where("id = ? AND deleted_at IS NULL", id.String()).First(&image).Error
	return &image, err
}

// UpsertLabelsForImage 为指定镜像批量插入或更新标签（patch方式）。
func (r *imageRepository) UpsertLabelsForImage(imageID types.UUID, labels []*models.ImageLabel) error {
	if imageID.IsEmpty() {
		return errors.New("image ID is required")
	}

	tx := r.db.Begin()
	if tx.Error != nil {
		return tx.Error
	}

	// 1. 查询现有的标签
	existingLabels, err := r.GetLabelsForImage(imageID)
	if err != nil {
		tx.Rollback()
		return err
	}

	// 2. 创建映射以便快速查找
	existingLabelMap := make(map[string]*models.ImageLabel)
	for _, label := range existingLabels {
		existingLabelMap[label.Key] = label
	}

	// 3. 处理传入的标签
	for _, newLabel := range labels {
		newLabel.ImageID = imageID // 兼容新标签的创建

		// 如果标签值为空，删除该标签
		if newLabel.Value == "" {
			if err := tx.Where("image_id = ? AND key = ?", imageID.String(), newLabel.Key).
				Delete(&models.ImageLabel{}).Error; err != nil {
				tx.Rollback()
				return err
			}
			// 从映射中移除，表示这个标签已经处理
			delete(existingLabelMap, newLabel.Key)
			continue
		}

		// 如果标签已存在，更新值
		if existingLabel, exists := existingLabelMap[newLabel.Key]; exists {
			if existingLabel.Value != newLabel.Value {
				// 只更新值字段
				if err := tx.Model(&models.ImageLabel{}).
					Where("image_id = ? AND key = ?", imageID.String(), newLabel.Key).
					Update("value", newLabel.Value).Error; err != nil {
					tx.Rollback()
					return err
				}
			}
			// 从映射中移除，表示这个标签已经处理
			delete(existingLabelMap, newLabel.Key)
			continue
		}

		// 新标签，插入
		if err := tx.Create(newLabel).Error; err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit().Error
}

// GetLabelsForImage 查询指定镜像的所有标签。
func (r *imageRepository) GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error) {
	if imageID.IsEmpty() {
		return nil, errors.New("image ID is required")
	}
	var labels []*models.ImageLabel
	err := r.db.Where("image_id = ?", imageID.String()).Find(&labels).Error
	return labels, err
}

// DeleteLabelsForImage 删除指定镜像的所有标签。
func (r *imageRepository) DeleteLabelsForImage(imageID types.UUID) error {
	if imageID.IsEmpty() {
		return errors.New("image ID is required")
	}
	return r.db.Where("image_id = ?", imageID.String()).Delete(&models.ImageLabel{}).Error
}

// List 列表查询，支持基本过滤与分页。会返回匹配记录列表和总数。
func (r *imageRepository) List(filter *ImageFilter, offset, limit int) ([]*models.Image, int, error) { //nolint // TODO item
	db := r.db.Model(&models.Image{})

	// 只查未软删除的镜像
	db = db.Where("deleted_at IS NULL")

	if filter == nil {
		return r.listExecute(db, offset, limit)
	}

	if filter.Name != "" {
		db = db.Where("name LIKE ?", "%"+filter.Name+"%")
	}
	if filter.Type != 0 {
		db = db.Where("type = ?", filter.Type)
	}
	if filter.SourceType != 0 {
		db = db.Where("source_type = ?", filter.SourceType)
	}
	if filter.UsedFor != 0 {
		db = db.Where("used_for & ? <> 0", filter.UsedFor)
	}
	if filter.Status != 0 {
		db = db.Where("status = ?", filter.Status)
	}
	if len(filter.OwnerTypes) > 0 {
		db = db.Where("owner_type IN ?", filter.OwnerTypes)
	}
	if len(filter.OwnerIDs) > 0 {
		db = db.Where("owner_id IN ?", filter.OwnerIDs)
	}
	if len(filter.ProjectIDs) > 0 {
		var projectIDStrs []string
		for _, pid := range filter.ProjectIDs {
			projectIDStrs = append(projectIDStrs, pid.String())
		}
		db = db.Where("project_id IN ? OR project_id IS NULL", projectIDStrs)
	}
	// 标签过滤
	for _, lf := range filter.Labels {
		if lf.Match == Exists {
			db = db.Where(
				"EXISTS (SELECT 1 FROM image_labels WHERE image_labels.image_id = images.id AND "+
					"image_labels.key = ?)",
				lf.Key,
			)
		} else if lf.Match == Exact {
			db = db.Where(
				"EXISTS (SELECT 1 FROM image_labels WHERE image_labels.image_id = images.id AND "+
					"image_labels.key = ? AND image_labels.value = ?)",
				lf.Key, lf.Value,
			)
		}
	}

	return r.listExecute(db, offset, limit)
}

// listExecute runs the query with pagination and returns images and total count.
func (r *imageRepository) listExecute(db *gorm.DB, offset, limit int) ([]*models.Image, int, error) {
	var images []*models.Image
	if offset == 0 && limit == 0 { // 如果offset和limit都为0，表示不分页
		if err := db.Find(&images).Error; err != nil {
			return nil, 0, err
		}
	} else {
		if err := db.Offset(offset).Limit(limit).Find(&images).Error; err != nil {
			return nil, 0, err
		}
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	return images, int(total), nil
}

// GetFQIN 仅返回镜像的 FQIN 字段。
func (r *imageRepository) GetFQIN(id types.UUID) (string, error) {
	if id.IsEmpty() {
		return "", errors.New("id is empty")
	}
	var image models.Image
	if err := r.db.Select("fqin").Where("id = ?", id.String()).First(&image).Error; err != nil {
		return "", err
	}
	fqin := utils.GenerateFQIN(image.Type, image.Fqin, &config.GetConfig().Image)
	return fqin, nil
}

// ExistsByFQIN 检查指定 FQIN 的镜像是否存在且未被软删除。
func (r *imageRepository) ExistsByFQIN(fqin string) (bool, error) {
	if fqin == "" {
		return false, errors.New("fqin is empty")
	}
	var tmp int
	err := r.db.Raw(`
		SELECT 1
		FROM images
		WHERE fqin = ? AND deleted_at IS NULL
		LIMIT 1
	`, fqin).Scan(&tmp).Error
	return err == nil && tmp == 1, err
}

// SetStatus 更新镜像状态，查找镜像并保存新的状态。
func (r *imageRepository) SetStatus(id types.UUID, status models.Status) error {
	if id.IsEmpty() {
		return errors.New("id is empty")
	}
	image, err := r.GetByID(id)
	if err != nil {
		return fmt.Errorf("failed to find image: %w", err)
	}
	image.Status = status
	// 更新状态时也更新 UpdatedAt 字段
	image.UpdatedAt = time.Now()
	// 如果状态变为 deleted，则设置 DeletedAt 字段
	if status == models.Deleted {
		now := time.Now()
		image.DeletedAt = &now
	}
	if err := r.Update(image); err != nil {
		return fmt.Errorf("failed to update image status: %w", err)
	}
	return nil
}

func (r *imageRepository) Begin() *gorm.DB {
	return r.db.Begin()
}
