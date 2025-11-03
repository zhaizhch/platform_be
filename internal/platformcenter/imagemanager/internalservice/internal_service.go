// Package internalservice 包实现了镜像管理的业务逻辑层（internalservice），协调 repository 完成复杂操作
package internalservice

import (
	"errors"
	"time"

	api "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"

	"go.uber.org/zap"
)

// InternalService 定义了镜像管理对外提供的业务接口
type InternalService interface {
	// CreateImage 创建镜像，返回 image, operationID(异步操作ID), error
	CreateImage(req *CreateImageRequest) (*models.Image, string, error)
	// GetImage 获取镜像详情及其标签列表
	GetImage(id types.UUID) (*models.Image, []*models.ImageLabel, error)
	// ListImages 列表查询镜像，支持过滤与分页
	ListImages(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error)
	// UpdateImageMetadata 更新镜像的描述与标签
	UpdateImageMetadata(id types.UUID, description *string, labels []*models.ImageLabel) error
	// DeleteImage 删除镜像，force 为 true 时跳过状态检查，返回异步操作 ID 或错误
	DeleteImage(id types.UUID, force bool) (string, codes.ErrorCode, error)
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
	// ResolveAdminScope 解析管理员模式下的组织与项目范围
	ResolveAdminScope(userID int64) (*AdminScopeInfo, error)
	// CreateImageFromShare 复制镜像并创建操作
	CreateImageFromShare(
		newImage *models.Image,
		labels []*models.ImageLabel,
		originID types.UUID,
	) (*models.Image, string, error)
}

// IAMScopeProvider 提供管理员范围所需的 IAM 能力抽象
type IAMScopeProvider interface {
	GetUserOrgTreeForManagement(userID int64) ([]*clients.OrgUnitTreeNode, error)
	IsGlobalAdmin(userID int64) bool
}

// CreateImageRequest 表示创建镜像所需的请求参数
type CreateImageRequest struct {
	ImageID        types.UUID           // 镜像ID，如为空则由内部生成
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
	Size           int64                // 镜像大小（字节）
}

// internalService 是 InternalService 的实现，持有各个 repository 的依赖
type internalService struct {
	imageRepo repositories.ImageRepository
	opRepo    repositories.OperationRepository
	iamScope  IAMScopeProvider
}

// ExistsByFQIN 检查指定 FQIN 是否已存在镜像
// 在创建或分享镜像时用于判重
//
// 参数:
// - fqin: 仓库内镜像的唯一识别名
//
// 返回值:
// - bool: true 表示已存在，false 表示不存在
// - error: 查询过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 调用镜像仓库的存在性查询接口
// 2. 返回仓库查询结果
func (s *internalService) ExistsByFQIN(fqin string) (bool, error) {
	return s.imageRepo.ExistsByFQIN(fqin)
}

// ResolveAdminScope 汇总管理员模式下可见的组织与项目范围
// 调用 IAM 范围提供者构建管理员可访问的组织与项目清单
//
// 参数:
// - userID: 管理员用户 ID
//
// 返回值:
// - *AdminScopeInfo: 管理员范围信息对象，若 userID 无效则返回空范围
// - error: 查询 IAM 范围失败时返回的错误
//
// 处理流程:
// 1. 校验 userID 及 IAMScopeProvider 是否有效
// 2. 获取用户在管理模式下的组织树
// 3. 深度遍历组织树，填充组织与项目范围
// 4. 标记平台管理员权限并返回结果
func (s *internalService) ResolveAdminScope(userID int64) (*AdminScopeInfo, error) {
	scope := newAdminScopeInfo()
	if userID <= 0 {
		return scope, nil
	}
	if s.iamScope == nil {
		return scope, nil
	}

	tree, err := s.iamScope.GetUserOrgTreeForManagement(userID)
	if err != nil {
		return nil, err
	}

	var walk func(node *clients.OrgUnitTreeNode, parentOrg types.UUID, parentOrgName string)
	walk = func(node *clients.OrgUnitTreeNode, parentOrg types.UUID, parentOrgName string) {
		if node == nil {
			return
		}
		switch node.Type {
		case api.Organization:
			currentOrg := node.ID
			scope.addOrganization(currentOrg, node.Name)
			for _, child := range node.Children {
				walk(child, currentOrg, node.Name)
			}
		case api.Project:
			orgID := parentOrg
			orgName := parentOrgName
			if orgID.IsEmpty() && node.ParentType == api.Organization {
				orgID = node.ParentID
				orgName = node.ParentName
			}
			if !orgID.IsEmpty() && orgName != "" {
				scope.addOrganization(orgID, orgName)
			}
			scope.addProject(node.ID, node.Name, orgID)
			for _, child := range node.Children {
				walk(child, orgID, orgName)
			}
		default:
			for _, child := range node.Children {
				walk(child, parentOrg, parentOrgName)
			}
		}
	}

	for _, root := range tree {
		walk(root, types.UUID{}, "")
	}

	scope.setPlatformAdmin(s.iamScope.IsGlobalAdmin(userID))
	return scope, nil
}

// CreateImageFromShare 复制镜像元数据并创建新镜像及操作记录
// 用于镜像分享场景，生成新的镜像记录与复制操作
//
// 参数:
// - newImage: 目标镜像模型，包含复制后的基础属性
// - labels: 目标镜像的标签列表
// - originID: 源镜像的唯一标识
//
// 返回值:
// - *models.Image: 创建成功后的镜像实体
// - string: 生成的异步操作 ID
// - error: 创建过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 初始化镜像类型、状态及来源信息
// 2. 构建复制操作记录并开启事务
// 3. 写入镜像、标签及操作记录后提交事务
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

// NewInternalService 创建 InternalService 实例
// 组装镜像与操作仓库以供业务逻辑调用
//
// 参数:
// - imageRepo: 镜像仓库实现，负责镜像及标签的持久化
// - opRepo: 操作仓库实现，负责镜像操作的持久化
//
// 返回值:
// - InternalService: 构造完成的业务服务实例
// - error: 仓库参数为空时返回错误，成功时为 nil
//
// 处理流程:
// 1. 校验传入仓库是否为空
// 2. 返回 internalService 的具体实现
func NewInternalService(
	imageRepo repositories.ImageRepository,
	opRepo repositories.OperationRepository,
	iamScope IAMScopeProvider,
) (InternalService, error) {
	if imageRepo == nil || opRepo == nil {
		return nil, errors.New("invalid repository")
	}
	return &internalService{
		imageRepo: imageRepo,
		opRepo:    opRepo,
		iamScope:  iamScope,
	}, nil
}

// GetLabelsForImage 查询指定镜像的所有标签
//
// 参数:
// - imageID: 镜像唯一标识
//
// 返回值:
// - []*models.ImageLabel: 镜像标签列表
// - error: 查询过程中产生的错误，成功时返回 nil
//
// 处理流程:
// 1. 直接调用镜像仓库的标签查询接口
func (s *internalService) GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error) {
	return s.imageRepo.GetLabelsForImage(imageID)
}

// CreateImage 创建镜像及对应的导入操作
//
// 参数:
// - req: 创建镜像所需的字段集合
//
// 返回值:
// - *models.Image: 新建的镜像实体
// - string: 创建的导入操作 ID
// - error: 创建过程中产生的错误，成功时返回 nil
//
// 处理流程:
// 1. 构建镜像与导入操作实体
// 2. 开启数据库事务写入镜像、标签与操作
// 3. 提交事务并返回结果
func (s *internalService) CreateImage(req *CreateImageRequest) (*models.Image, string, error) {
	usedFor := utils.ToModelUsedFor(req.UsedFor)

	repoName := utils.GenerateRepoName(req.OwnerType, req.OwnerID, req.Name, req.Tag)

	imageID := req.ImageID
	if imageID.IsEmpty() {
		imageID = types.NewUUID()
	}

	image := &models.Image{
		ID:             imageID,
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
		Size:           req.Size,
	}

	// 创建操作记录
	operation := &models.ImageOperation{
		ID:            types.NewUUID(),
		TargetID:      imageID,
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

// GetImage 获取镜像及其标签
//
// 参数:
// - id: 镜像唯一标识
//
// 返回值:
// - *models.Image: 镜像详情
// - []*models.ImageLabel: 镜像标签列表
// - error: 查询或校验错误，成功时返回 nil
//
// 处理流程:
// 1. 校验镜像 ID 非空
// 2. 查询镜像实体与标签列表
// 3. 返回组合结果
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
//
// 参数:
// - filter: 镜像过滤条件
// - offset: 查询偏移量
// - limit: 返回数量上限
//
// 返回值:
// - []*models.Image: 镜像集合
// - int: 满足条件的镜像总数
// - error: 查询过程中产生的错误，成功时返回 nil
//
// 处理流程:
// 1. 调用镜像仓库的列表查询
func (s *internalService) ListImages(
	filter *repositories.ImageFilter,
	offset, limit int,
) ([]*models.Image, int, error) {
	return s.imageRepo.List(filter, offset, limit)
}

// UpdateImageMetadata 更新镜像元数据（描述、标签）
//
// 参数:
// - id: 镜像唯一标识
// - description: 可选的新描述，为 nil 时保持原值
// - labels: 需要覆盖写入的标签列表
//
// 返回值:
// - error: 更新过程中产生的错误，成功时返回 nil
//
// 处理流程:
// 1. 查询镜像实体并在必要时更新描述
// 2. 调用仓库 Upsert 标签集合
func (s *internalService) UpdateImageMetadata(
	id types.UUID,
	description *string,
	labels []*models.ImageLabel,
) error {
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

// DeleteImage 删除镜像并创建异步删除操作
//
// 参数:
// - id: 目标镜像 ID
// - force: true 时跳过状态校验直接删除
//
// 返回值:
// - string: 创建的删除操作 ID
// - codes.ErrorCode: 业务错误码，成功时为空
// - error: 操作失败时的错误，成功时返回 nil
//
// 处理流程:
// 1. 校验镜像类型与状态是否允许删除
// 2. 构建删除操作并开启事务
// 3. 在事务内写入操作、清理标签、更新状态并提交
func (s *internalService) DeleteImage(id types.UUID, force bool) (string, codes.ErrorCode, error) {
	image, err := s.imageRepo.GetByID(id)
	if err != nil {
		return "", codes.ImageNotFound, err
	}

	if image.Type != models.Custom {
		return "", codes.ImageNotCustom, errors.New("only custom images can be deleted")
	}

	if !force && image.Status != models.Active && image.Status != models.Failed {
		return "", codes.ImageNotInActiveOrFailedState, errors.New(
			"image not in active or failed state",
		)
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
		return "", codes.ImageOperationCreateFailed, errors.New(
			"failed to begin image delete transaction",
		)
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

// SetImageStatus 设置镜像状态
//
// 参数:
// - imageID: 镜像唯一标识
// - status: 目标状态枚举
//
// 返回值:
// - error: 更新失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 调用镜像仓库的状态更新接口
func (s *internalService) SetImageStatus(imageID types.UUID, status models.Status) error {
	return s.imageRepo.SetStatus(imageID, status)
}

// SetOperationStatus 设置镜像操作状态
//
// 参数:
// - operationID: 操作唯一标识
// - status: 目标操作状态
// - logger: 日志器，用于记录失败信息
//
// 返回值:
// - error: 更新失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 调用操作仓库更新状态
// 2. 如失败则记录错误日志并返回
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

// ListImagesByOwner 按 ownerType/ownerID/scope 查询镜像
//
// 参数:
// - ownerTypeStr: 镜像拥有者类型字符串
// - ownerID: 镜像拥有者唯一标识
// - scopeTypeStr: 额外范围限定类型（platform/organization/project）
// - scopeID: 范围标识，用于组织或项目镜像
//
// 返回值:
// - []*models.Image: 满足条件的镜像集合
// - error: 查询失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 构造过滤条件，限定自定义镜像
// 2. 根据范围类型补充组织或项目过滤
// 3. 调用 ListImages 返回结果
func (s *internalService) ListImagesByOwner(
	ownerTypeStr, ownerID, scopeTypeStr, scopeID string,
) ([]*models.Image, error) {
	filter := &repositories.ImageFilter{}
	filter.OwnerType = utils.ToModelOwnerType(ownerTypeStr)
	filter.OwnerID = ownerID
	filter.Types = []models.ImageType{models.Custom} // 只清理自定义镜像
	// scopeTypeStr: platform/organization/project
	scopeType, _ := utils.ParseProtoOwnerType(scopeTypeStr)
	switch scopeType {
	case types.OwnerTypePlatform:
		// 平台镜像无需额外字段
	case types.OwnerTypeOrganization:
		filter.OrganizationID, _ = types.ParseUUID(scopeID)
	case types.OwnerTypeProject:
		filter.ProjectID, _ = types.ParseUUID(scopeID)
	}
	images, _, err := s.ListImages(filter, 0, 0)
	return images, err
}

// ListPlatformCustomImages 查询平台范围的自定义镜像
//
// 参数:
// - 无
//
// 返回值:
// - []*models.Image: 平台自定义镜像集合
// - error: 查询过程中产生的错误，成功时为 nil
//
// 处理流程:
// 1. 构造平台范围的过滤条件
// 2. 调用 ListImages 获取结果
func (s *internalService) ListPlatformCustomImages() ([]*models.Image, error) {
	filter := &repositories.ImageFilter{}
	filter.Types = []models.ImageType{models.Custom}
	filter.OwnerType = types.OwnerTypePlatform
	images, _, err := s.ListImages(filter, 0, 10000)
	return images, err
}
