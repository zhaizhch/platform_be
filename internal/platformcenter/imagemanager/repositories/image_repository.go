// Package repositories 提供与镜像相关的数据持久化仓库实现
package repositories

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ImageRepository 定义了对镜像数据的 CRUD 操作接口
// 实现方负责与底层数据库（gorm）交互
type ImageRepository interface {
	Begin() *gorm.DB
	// Create 插入新的镜像记录，image 不能为 nil，且必须包含必要字段（name/tag）
	Create(image *models.Image) error
	// Update 更新已有镜像记录，image 不能为 nil，且必须包含 ID
	Update(image *models.Image) error
	// SoftDelete 对指定 id 的镜像执行软删除（设置 deleted_at 字段）
	SoftDelete(id types.UUID) error
	// GetByID 根据 id 查询未被软删除的镜像记录
	GetByID(id types.UUID) (*models.Image, error)
	// List 列出镜像，支持基本过滤与分页，返回列表、总数与错误
	List(filter *ImageFilter, offset, limit int) ([]*models.Image, int, error)
	// AggregateStatistics 聚合镜像统计信息
	AggregateStatistics(filter *ImageFilter) (*ImageStatistics, error)
	// ExistsByFQIN 检查指定 FQIN 的镜像是否存在（未被软删除）
	ExistsByFQIN(fqin string) (bool, error)
	// SetStatus 更新镜像状态（原 utils.SetImageStatus 的下沉实现）
	SetStatus(id types.UUID, status models.Status) error
	// Label related operations (moved from LabelRepository)
	UpsertLabelsForImage(imageID types.UUID, labels []*models.ImageLabel) error
	GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error)
	DeleteLabelsForImage(imageID types.UUID) error
}

// ImageFilter 表示 List 查询时可使用的筛选条件
type ImageFilter struct {
	Name             string              // 名称模糊匹配
	Types            []models.ImageType  // 镜像类型（多选）
	SourceTypes      []models.SourceType // 来源类型（多选）
	UsedFor          models.Bit16        // 用途位掩码
	Statuses         []models.Status     // 状态（多选）
	OwnerTypes       []types.OwnerType   // 所有者类型（多值）
	OwnerIDs         []string            // 所有者 ID（多值）
	ProjectIDs       []types.UUID        // 项目 ID（多值）
	Labels           []LabelFilter       // 标签过滤条件
	OwnerType        types.OwnerType     // 所有者类型
	OwnerID          string              // 所有者 ID
	ProjectID        types.UUID          // 项目 ID
	OrganizationID   types.UUID          // 组织 ID
	EmptyResultNoSQL bool                // 是否应直接返回空结果
	SortBy           SortField           // 排序字段
	SortOrder        SortOrder           // 排序方向
	AdminScope       *AdminScopeFilter   // 管理员模式的联合范围过滤
}

// ImageStatistics 描述镜像列表的聚合统计结果
type ImageStatistics struct {
	OwnerTypeCounts map[types.OwnerType]int32 // 不同所有者类型对应的镜像数量
	LabelCounts     map[string]int32          // 标签键对应的镜像数量
}

// AdminScopeFilter 描述管理员模式下的联合过滤范围
// 支持项目、组织和平台级别的结果集拼接
type AdminScopeFilter struct {
	ProjectIDs      []types.UUID // 管理员可管理的项目列表
	OrganizationIDs []types.UUID // 管理员可管理的组织列表
	IncludePlatform bool         // 是否包含平台级镜像
}

// SortField 定义排序字段枚举
type SortField string

const (
	// SortByCreatedAt 按创建时间排序
	SortByCreatedAt SortField = "created_at"
	// SortByUpdatedAt 按更新时间排序
	SortByUpdatedAt SortField = "updated_at"
)

// SortOrder 定义排序方向枚举
type SortOrder string

const (
	// SortOrderAsc 升序
	SortOrderAsc SortOrder = types.SortOrderAsc
	// SortOrderDesc 降序
	SortOrderDesc SortOrder = types.SortOrderDesc
)

// LabelFilter 表示基于标签的过滤器，支持 key/value 的匹配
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

// imageRepository 是 ImageRepository 的 gorm 实现
type imageRepository struct {
	db *gorm.DB // gorm DB 实例
}

// NewImageRepository 创建并返回 imageRepository 实例
// 用于初始化镜像仓库的 gorm 实现
//
// 参数:
// - db: gorm.DB 句柄，不能为空
//
// 返回值:
// - ImageRepository: 构造完成的镜像仓库实现
// - error: 入参校验失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 校验 db 是否为 nil
// 2. 返回 imageRepository 结构体实例
func NewImageRepository(db *gorm.DB) (ImageRepository, error) {
	if db == nil {
		return nil, errors.New("nil gorm.DB passed to NewImageRepository")
	}
	return &imageRepository{db: db}, nil
}

// Create 插入新的镜像记录
// 将镜像实体写入数据库
//
// 参数:
// - image: 待创建的镜像模型，不能为空且需包含必填字段
//
// 返回值:
// - error: 插入失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 校验 image 非空
// 2. 调用 gorm Create 写入数据库
func (r *imageRepository) Create(image *models.Image) error {
	if image == nil {
		return errors.New("image is nil")
	}
	return r.db.Create(image).Error
}

// Update 更新镜像记录
// 支持修改镜像元数据并刷新更新时间
//
// 参数:
// - image: 目标镜像实体，需包含有效 ID
//
// 返回值:
// - error: 更新失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 校验 image 及其 ID
// 2. 设置 UpdatedAt 并调用 Save 持久化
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

// SoftDelete 对指定镜像执行软删除
// 通过设置 deleted_at 字段标记镜像被删除
//
// 参数:
// - id: 目标镜像 ID，不能为空
//
// 返回值:
// - error: 删除失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 校验镜像 ID
// 2. 执行带条件的 Delete 更新 deleted_at
func (r *imageRepository) SoftDelete(id types.UUID) error {
	if id.IsEmpty() {
		return errors.New("id is empty")
	}
	return r.db.Where("id = ?", id.String()).Delete(&models.Image{}).Error
}

// GetByID 查询未被软删除的镜像
// 根据主键返回镜像详情
//
// 参数:
// - id: 镜像唯一标识
//
// 返回值:
// - *models.Image: 查询得到的镜像实体
// - error: 查询失败或 ID 非法时返回错误
//
// 处理流程:
// 1. 校验镜像 ID
// 2. 构造未软删除条件并查询记录
func (r *imageRepository) GetByID(id types.UUID) (*models.Image, error) {
	if id.IsEmpty() {
		return nil, errors.New("id is empty")
	}
	var image models.Image
	err := r.db.Where("id = ? AND deleted_at IS NULL", id.String()).First(&image).Error
	return &image, err
}

// UpsertLabelsForImage 批量插入或更新镜像标签
// 以幂等方式维护镜像的标签集合
//
// 参数:
// - imageID: 镜像唯一标识
// - labels: 需要写入的标签列表
//
// 返回值:
// - error: 操作失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 校验镜像 ID 并开启事务
// 2. 查询现有标签建立映射
// 3. 迭代新标签执行删除、更新或插入
// 4. 提交事务并返回结果
func (r *imageRepository) UpsertLabelsForImage(
	imageID types.UUID,
	labels []*models.ImageLabel,
) error {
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

// GetLabelsForImage 查询镜像标签列表
// 返回镜像对应的所有标签
//
// 参数:
// - imageID: 镜像唯一标识
//
// 返回值:
// - []*models.ImageLabel: 标签集合
// - error: 查询失败时返回错误
//
// 处理流程:
// 1. 校验镜像 ID
// 2. 使用 gorm 查询镜像标签
func (r *imageRepository) GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error) {
	if imageID.IsEmpty() {
		return nil, errors.New("image ID is required")
	}
	var labels []*models.ImageLabel
	err := r.db.Where("image_id = ?", imageID.String()).Find(&labels).Error
	return labels, err
}

// DeleteLabelsForImage 删除镜像的所有标签
// 清空镜像关联的标签记录
//
// 参数:
// - imageID: 镜像唯一标识
//
// 返回值:
// - error: 删除失败时返回错误
//
// 处理流程:
// 1. 校验镜像 ID
// 2. 执行按 image_id 过滤的删除操作
func (r *imageRepository) DeleteLabelsForImage(imageID types.UUID) error {
	if imageID.IsEmpty() {
		return errors.New("image ID is required")
	}
	return r.db.Where("image_id = ?", imageID.String()).Delete(&models.ImageLabel{}).Error
}

// List 列表查询镜像
// 支持多种过滤条件与分页能力
//
// 参数:
// - filter: 查询过滤条件，可为空
// - offset: 结果集偏移量
// - limit: 返回条数限制，0 表示不分页
//
// 返回值:
// - []*models.Image: 符合条件的镜像集合
// - int: 满足条件的镜像总数
// - error: 查询失败时返回错误
//
// 处理流程:
// 1. 基于基础表构建未软删除查询
// 2. 逐项应用过滤条件
// 3. 调用 listExecute 执行查询并返回结果
func (r *imageRepository) List(
	filter *ImageFilter,
	offset, limit int,
) ([]*models.Image, int, error) {
	db, empty := r.buildFilteredQuery(filter)
	if empty {
		return []*models.Image{}, 0, nil
	}
	if db == nil {
		db = r.db.Model(&models.Image{}).Where("deleted_at IS NULL")
	}
	if filter != nil {
		db = r.applyOrdering(db, filter)
	}

	return r.listExecute(db, offset, limit)
}

// buildFilteredQuery 根据过滤条件构建基础查询
// 统一应用通用过滤条件供列表与统计复用
//
// 参数:
// - filter: 镜像过滤条件，允许为 nil
//
// 返回值:
// - *gorm.DB: 已附加过滤条件的查询对象
// - bool: 为 true 时表示应返回空结果
//
// 处理流程:
// 1. 构造未被软删除的基础查询
// 2. 判断是否存在空结果或空过滤场景
// 3. 依次应用标量、集合、管理员及标签过滤
func (r *imageRepository) buildFilteredQuery(
	filter *ImageFilter,
) (*gorm.DB, bool) {
	db := r.db.Model(&models.Image{}).Where("deleted_at IS NULL")
	if filter == nil {
		return db, false
	}
	if filter.EmptyResultNoSQL {
		return nil, true
	}

	db = r.applyScalarFilters(db, filter)
	db = r.applySliceFilters(db, filter)
	db = r.applyAdminScope(db, filter)
	db = r.applyLabelFilters(db, filter)

	return db, false
}

// AggregateStatistics 聚合镜像统计信息
// 基于过滤条件统计拥有者类型与标签分布
//
// 参数:
// - filter: 镜像过滤条件，控制统计范围
//
// 返回值:
// - *ImageStatistics: 聚合后的统计结果
// - error: 数据库查询失败时返回错误
//
// 处理流程:
// 1. 复用 buildFilteredQuery 构建查询上下文
// 2. 分别统计 owner_type 与标签键数量
// 3. 将统计结果填充到 ImageStatistics 并返回
func (r *imageRepository) AggregateStatistics(
	filter *ImageFilter,
) (*ImageStatistics, error) {
	stats := &ImageStatistics{
		OwnerTypeCounts: make(map[types.OwnerType]int32),
		LabelCounts:     make(map[string]int32),
	}

	db, empty := r.buildFilteredQuery(filter)
	if empty {
		return stats, nil
	}
	if db == nil {
		db = r.db.Model(&models.Image{}).Where("deleted_at IS NULL")
	}

	ownerDB := db.Session(&gorm.Session{})
	var ownerRows []struct {
		OwnerType types.OwnerType `gorm:"column:owner_type"`
		Count     int32           `gorm:"column:count"`
	}
	if err := ownerDB.Select("owner_type, LEAST(COUNT(*), ?) AS count", math.MaxInt32).
		Group("owner_type").
		Scan(&ownerRows).Error; err != nil {
		return nil, err
	}
	for _, row := range ownerRows {
		stats.OwnerTypeCounts[row.OwnerType] = row.Count
	}

	labelDB := db.Session(&gorm.Session{}).
		Joins("JOIN image_labels ON image_labels.image_id = images.id").
		Select("image_labels.key AS key, LEAST(COUNT(DISTINCT images.id), ?) AS count", math.MaxInt32).
		Group("image_labels.key")
	var labelRows []struct {
		Key   string `gorm:"column:key"`
		Count int32  `gorm:"column:count"`
	}
	if err := labelDB.Scan(&labelRows).Error; err != nil {
		return nil, err
	}
	for _, row := range labelRows {
		stats.LabelCounts[row.Key] = row.Count
	}

	return stats, nil
}

// applyScalarFilters 应用单值过滤条件
// 根据镜像的基础字段构建查询语句
//
// 参数:
// - db: 当前构建中的 gorm 查询
// - filter: 镜像过滤条件
//
// 返回值:
// - *gorm.DB: 增加过滤条件后的查询对象
//
// 处理流程:
// 1. 逐项判断过滤字段是否生效
// 2. 添加对应的 Where 子句
func (r *imageRepository) applyScalarFilters(
	db *gorm.DB,
	filter *ImageFilter,
) *gorm.DB {
	if filter.Name != "" {
		db = db.Where("name LIKE ?", "%"+filter.Name+"%")
	}
	if filter.UsedFor != 0 {
		mask := int64(filter.UsedFor)
		db = db.Where("(used_for::int & ?) <> 0", mask)
	}
	if filter.OwnerType != 0 {
		db = db.Where("owner_type = ?", filter.OwnerType)
	}
	if filter.OwnerID != "" {
		db = db.Where("owner_id = ?", filter.OwnerID)
	}
	if !filter.ProjectID.IsEmpty() {
		db = db.Where("project_id = ?", filter.ProjectID.String())
	}
	if !filter.OrganizationID.IsEmpty() {
		db = db.Where("organization_id = ?", filter.OrganizationID.String())
	}
	return db
}

// applySliceFilters 应用数组类过滤条件
// 处理多值匹配的过滤字段
//
// 参数:
// - db: 当前构建中的 gorm 查询
// - filter: 镜像过滤条件
//
// 返回值:
// - *gorm.DB: 增加过滤条件后的查询对象
//
// 处理流程:
// 1. 对多值条件进行空值判断
// 2. 转换必要的字段并追加 Where 子句
func (r *imageRepository) applySliceFilters(
	db *gorm.DB,
	filter *ImageFilter,
) *gorm.DB {
	if len(filter.Types) > 0 {
		db = db.Where("type IN ?", filter.Types)
	}
	if len(filter.SourceTypes) > 0 {
		db = db.Where("source_type IN ?", filter.SourceTypes)
	}
	if len(filter.Statuses) > 0 {
		db = db.Where("status IN ?", filter.Statuses)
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
	return db
}

// applyAdminScope 应用管理员模式下的范围过滤
// 通过 OR 组合项目、组织及平台级条件，实现多范围拼接
//
// 参数:
// - db: 当前构建中的 gorm 查询实例
// - filter: 镜像过滤条件，包含管理员模式范围
//
// 返回值:
// - *gorm.DB: 附加管理员范围条件后的查询实例
//
// 处理流程:
// 1. 读取管理员模式下的项目、组织与平台集合
// 2. 为不同范围构造 OR 子句及参数列表
// 3. 若无有效范围则返回空结果查询
// 4. 合并子句后追加到查询条件
func (r *imageRepository) applyAdminScope(
	db *gorm.DB,
	filter *ImageFilter,
) *gorm.DB {
	if filter == nil || filter.AdminScope == nil {
		return db
	}

	scope := filter.AdminScope
	clauses := make([]string, 0, 3)
	args := make([]interface{}, 0, 3)

	if len(scope.ProjectIDs) > 0 {
		projectIDStrs := make([]string, 0, len(scope.ProjectIDs))
		for _, pid := range scope.ProjectIDs {
			projectIDStrs = append(projectIDStrs, pid.String())
		}
		ownerTypes := []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
		clauses = append(clauses, "(owner_type IN ? AND project_id IN ?)")
		args = append(args, ownerTypes, projectIDStrs)
	}

	if len(scope.OrganizationIDs) > 0 {
		organizationIDStrs := make([]string, 0, len(scope.OrganizationIDs))
		for _, oid := range scope.OrganizationIDs {
			organizationIDStrs = append(organizationIDStrs, oid.String())
		}
		clauses = append(clauses, "(owner_type = ? AND owner_id IN ?)")
		args = append(args, types.OwnerTypeOrganization, organizationIDStrs)
	}

	if scope.IncludePlatform {
		clauses = append(clauses, "(owner_type = ?)")
		args = append(args, types.OwnerTypePlatform)
	}

	if len(clauses) == 0 {
		return db.Where("1 = 0")
	}

	condition := "(" + strings.Join(clauses, " OR ") + ")"
	return db.Where(condition, args...)
}

// applyLabelFilters 应用标签过滤条件
// 将标签匹配要求转换为 EXISTS 子查询
//
// 参数:
// - db: 当前构建中的 gorm 查询
// - filter: 镜像过滤条件
//
// 返回值:
// - *gorm.DB: 增加过滤条件后的查询对象
//
// 处理流程:
// 1. 遍历标签过滤条件
// 2. 按匹配模式拼接子查询
func (r *imageRepository) applyLabelFilters(
	db *gorm.DB,
	filter *ImageFilter,
) *gorm.DB {
	for _, lf := range filter.Labels {
		switch lf.Match {
		case Exists:
			db = db.Where(
				"EXISTS (SELECT 1 FROM image_labels WHERE image_labels.image_id = images.id AND "+
					"image_labels.key = ?)",
				lf.Key,
			)
		case Exact:
			db = db.Where(
				"EXISTS (SELECT 1 FROM image_labels WHERE image_labels.image_id = images.id AND "+
					"image_labels.key = ? AND image_labels.value = ?)",
				lf.Key, lf.Value,
			)
		}
	}
	return db
}

// applyOrdering 应用排序规则
// 按照排序字段和方向对结果进行排序，默认按 updated_at 降序
//
// 参数:
// - db: 已包含过滤条件的 gorm 查询
// - filter: 镜像过滤条件，包含排序字段与方向
//
// 返回值:
// - *gorm.DB: 应用排序后的 gorm 查询对象
//
// 处理流程:
// 1. 解析排序字段，默认选择 updated_at
// 2. 解析排序方向，默认降序
// 3. 构造 OrderBy 子句并附加到查询
func (r *imageRepository) applyOrdering(db *gorm.DB, filter *ImageFilter) *gorm.DB {
	sortField := SortByUpdatedAt
	if filter.SortBy != "" {
		switch filter.SortBy {
		case SortByCreatedAt, SortByUpdatedAt:
			sortField = filter.SortBy
		}
	}
	sortOrder := SortOrderDesc
	if filter.SortOrder != "" {
		switch filter.SortOrder {
		case SortOrderAsc:
			sortOrder = SortOrderAsc
		case SortOrderDesc:
			sortOrder = SortOrderDesc
		}
	}
	orderBy := clause.OrderByColumn{
		Column: clause.Column{Name: string(sortField)},
		Desc:   sortOrder == SortOrderDesc,
	}
	return db.Order(orderBy)
}

// listExecute 执行分页查询
// 封装列表查询与总数统计的具体执行逻辑
//
// 参数:
// - db: 已包含过滤条件的 gorm 查询
// - offset: 结果集偏移
// - limit: 返回条数限制，为 0 时表示全量
//
// 返回值:
// - []*models.Image: 查询得到的镜像集合
// - int: 满足条件的镜像总数
// - error: 查询或统计失败时返回错误
//
// 处理流程:
// 1. 根据分页参数执行查询
// 2. 统计满足条件的总记录数
// 3. 返回镜像列表与总数
func (r *imageRepository) listExecute(
	db *gorm.DB,
	offset, limit int,
) ([]*models.Image, int, error) {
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

// ExistsByFQIN 检查镜像是否存在
// 根据 FQIN 判断镜像记录是否有效
//
// 参数:
// - fqin: 镜像唯一仓库名
//
// 返回值:
// - bool: true 表示存在且未软删除
// - error: 查询失败时返回错误
//
// 处理流程:
// 1. 校验 FQIN 非空
// 2. 执行原生 SQL 查询是否存在匹配记录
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

// SetStatus 更新镜像状态
// 根据 ID 查询镜像并写入新的状态值
//
// 参数:
// - id: 镜像唯一标识
// - status: 目标状态枚举
//
// 返回值:
// - error: 更新失败时返回错误
//
// 处理流程:
// 1. 校验并查询镜像
// 2. 更新状态及时间戳，必要时设置删除时间
// 3. 调用 Update 持久化变更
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

// Begin 开启数据库事务
// 返回基于当前仓库的事务句柄
//
// 参数:
// - 无
//
// 返回值:
// - *gorm.DB: 新开启的事务实例
//
// 处理流程:
// 1. 调用底层 gorm Begin 创建事务
// 2. 返回事务句柄以供调用方使用
func (r *imageRepository) Begin() *gorm.DB {
	return r.db.Begin()
}
