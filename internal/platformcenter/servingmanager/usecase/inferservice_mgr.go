package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	authz "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// inferServiceMgr 服务服务
type inferServiceMgr struct {
	db *gorm.DB // 需要保留数据库对象，用于开启复杂事务

	taskRepo repo.ServingTaskRepoInterface  // 在线推理任务管理的数据库访问层
	svcRepo  repo.InferServiceRepoInterface // 已发布的推理服务管理的数据库访问层
	client   client.ExternalClient          // 外部服务客户端（用于调用外部服务）
}

// NewInferServiceMgr 创建服务发布对象管理器
func NewInferServiceMgr(db *gorm.DB, client client.ExternalClient) InferServiceUsecase {
	return &inferServiceMgr{
		db:       db,
		taskRepo: repo.NewServingTaskRepo(),
		svcRepo:  repo.NewInferServiceRepo(),
		client:   client,
	}
}

// ListInferService 查询推理服务发布列表，支持分页和多条件过滤，返回服务列表和总数
func (s *inferServiceMgr) ListInferService(
	ctx context.Context,
	params *api.InferServiceQueryParams,
) ([]*InferService, int64, error) {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.Context == nil || params == nil {
		return nil, 0, api.NewErrInternalWithMessage("invalid parameters or invalid header in context")
	}

	logger := trace.GetLogger(ctx)

	// 1. 获取可见组织和项目列表（可用于后面补充名字信息）
	logger.Debugf("start fetching visible orgs, projects and entity names...")
	entityNames, err := getVisibleOrgAndProjects(
		ctx, header, s.client, params.ScopeType,
		params.OrganizationID, params.ProjectID,
	)
	if err != nil {
		return nil, 0, api.NewErrInternal(err)
	}
	visibleProjects := extractVisibleEntites(entityNames[types.OwnerTypeProject])
	params.VisibleProjects = visibleProjects
	params.VisibleOrgs = extractVisibleEntites(entityNames[types.OwnerTypeOrganization])
	if params.IncludeAncestorShared {
		// 向上查询共享资产，强制改为平台级别
		params.ScopeType = types.OwnerTypePlatform
	}

	// 如果管理模式下，用户又不是系统管理员，则需要删除对应的OwnerType
	if header.Context.InManagementMode {
		index := slices.Index(params.OwnerTypes, types.OwnerTypePlatform)
		if index >= 0 {
			if err := s.client.CheckPlatformAuth(ctx, header, ""); err != nil {
				params.OwnerTypes = slices.Delete(params.OwnerTypes, index, index+1)
			}
		}
	}
	// 如果OwnerTypes为空，则可以直接返回空列表
	if len(params.OwnerTypes) == 0 {
		return nil, 0, nil
	}

	// 2. 根据过滤条件从数据库获取列表
	logger.Debugf("start fetching infer service list from DB: \n%s", params.DebugString())
	_list, total, err := s.svcRepo.List(ctx, s.db, params)
	if err != nil {
		return nil, 0, api.NewErrInternal(err)
	}

	_len := len(_list)
	logger.Infow("fetched infer service list from DB", "total", total, "return", _len)
	if _len == 0 {
		return nil, 0, nil
	}

	// 3. 获取当前页内的用户ID，并调用API获取对应名称
	userIDList := extractUserIDs(_list)
	userNames, err := fetchUserNames(ctx, s.client, userIDList)
	if err != nil {
		return nil, 0, err
	}

	// 4. 构建对象并填充名字
	results := make([]*InferService, 0, _len)
	for _, po := range _list {
		item, err := inferServiceToSchema(po)
		if err != nil {
			logger.Errorw("invalid InferService from DB", "object", po)
			continue
		}

		// 填充用户、组织和项目名字
		fillInferServiceNames(item, po, userNames, entityNames)

		results = append(results, item)
	}
	logger.Debugw("filled names for infer service list", "total", total, "return", len(results))

	return results, total, nil
}

// AuthorizeInferenceService 发布推理服务权限校验，ModelID/state精确匹配，返回校验结果
func (s *inferServiceMgr) AuthorizeInferenceService(
	ctx context.Context,
	header *common.Header,
	params *api.InferServiceQueryParams,
) (bool, int32, error) {
	// 1. 参数都有保证，仅做防御性校验
	if header == nil || header.Context == nil || params == nil {
		return false, 0, api.NewErrInternalWithMessage("invalid header which is nil or contains nil object")
	}

	// 2. 根据过滤条件从数据库获取列表
	logger := trace.GetLogger(ctx)
	logger.Debugf("start GetByModel from DB: \n%s", params.DebugString())
	list, err := s.svcRepo.GetByModel(ctx, s.db, params.ModelID, api.InferServiceStateOn)
	if err != nil {
		return false, 0, api.NewErrInternal(err)
	}

	// 3. 权限校验，先校验platform和ownerid，校验不过再校验project和organization
	var deployMode int32
	permissions := make([]authz.VerifyPermissionItem, 0)
	for _, ownerInfo := range list {
		deployMode = ownerInfo.DeployMode
		if isUserHasInferServicePermission(ownerInfo, params) {
			return true, deployMode, nil
		}

		if params.ProjectID.IsEmpty() && ownerInfo.ScopeType == types.OwnerTypeProject &&
			!ownerInfo.ProjectID.IsEmpty() {
			permissions = append(permissions, authz.VerifyPermissionItem{
				OrgUnit: apipm.OrgUnit{
					Type: types.ProjectLevel,
					ID:   ownerInfo.ProjectID,
				},
				PermissionIDs: []int64{commonapi.PermissionIDMap[commonapi.PermissionViewSharedInferenceService]},
			})
		} else if params.OrganizationID.IsEmpty() && ownerInfo.ScopeType == types.OwnerTypeOrganization && !ownerInfo.OrganizationID.IsEmpty() {
			permissions = append(permissions, authz.VerifyPermissionItem{
				OrgUnit: apipm.OrgUnit{
					Type: types.OrganizationLevel,
					ID:   ownerInfo.OrganizationID,
				},
				PermissionIDs: []int64{commonapi.PermissionIDMap[commonapi.PermissionViewSharedInferenceService]},
			})
		}
	}

	// 4. 调用IAM的接口验证权限
	if len(permissions) > 0 {
		hasPermission, _, err := authz.VerifyPermissions(s.db, params.CreatorID, permissions, false, false)
		buf, _ := json.Marshal(permissions)
		logger.Debugf("VerifyPermissions from DB: \n params:[%s] "+
			"\npermissions: %s\nerr: [%v], hasPermission[%v]", params.DebugString(), string(buf), err, hasPermission)
		return hasPermission, deployMode, err
	}
	return false, deployMode, nil
}

// ListInferService2 查询在线推理服务发布列表，返回服务列表和总数（新接口，简化版）
func (s *inferServiceMgr) ListInferService2(
	ctx context.Context,
	header *common.Header,
	params *api.InferServiceQueryParams,
) ([]*InferService, error) {
	// 参数都有保证，仅做防御性校验
	if header == nil || header.Context == nil || params == nil {
		return nil, api.NewErrInternalWithMessage("invalid header which is nil or contains nil object")
	}

	// 1. 获取可见组织和项目列表（可用于后面补充名字信息）
	entityNames, err := getVisibleOrgAndProjects(
		ctx, header, s.client, params.ScopeType,
		params.OrganizationID, params.ProjectID,
	)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}
	visibleProjects := extractVisibleEntites(entityNames[types.OwnerTypeProject])
	params.VisibleProjects = visibleProjects
	params.VisibleOrgs = extractVisibleEntites(entityNames[types.OwnerTypeOrganization])
	if params.IncludeAncestorShared {
		// 向上查询共享资产，强制改为平台级别
		params.ScopeType = types.OwnerTypePlatform
	}

	// 如果管理模式下，用户又不是系统管理员，则需要删除对应的OwnerType
	if header.Context.InManagementMode {
		if index := slices.Index(params.OwnerTypes, types.OwnerTypePlatform); index >= 0 {
			if err := s.client.CheckPlatformAuth(ctx, header, ""); err != nil {
				params.OwnerTypes = slices.Delete(params.OwnerTypes, index, index+1)
			}
		}
	}

	// 2. 根据过滤条件从数据库获取列表
	_list, _, err := s.svcRepo.List(ctx, s.db, params)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	_len := len(_list)
	if _len == 0 {
		return nil, nil
	}

	logger := trace.GetLogger(ctx)
	results := make([]*InferService, 0, _len)
	for _, po := range _list {
		item, err := inferServiceToSchema(po)
		if err != nil {
			logger.Errorw("invalid InferService from DB", "object", po, "err", err)
			continue
		}

		results = append(results, item)
	}

	return results, nil
}

// checkInferServicePermission 检查推理服务权限
// validateHeader 验证并提取 header 信息
func (s *inferServiceMgr) validateHeader(
	ctx context.Context,
	requireManagementMode bool,
) (*common.Header, types.UUID, types.UUID, types.OwnerType, error) {
	logger := trace.GetLogger(ctx)
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.GetContext() == nil {
		return nil, types.UUID{}, types.UUID{}, 0,
			api.NewErrInternalWithMessage("header not found in context or invalid")
	}

	// 检查管理员模式
	if requireManagementMode {
		if !header.Context.InManagementMode {
			logger.Errorf("management mode required in header")
			return nil, types.UUID{}, types.UUID{}, 0, api.ErrPermissionDenied
		}
	} else {
		if header.Context.InManagementMode {
			logger.Errorf("management mode should not be set in header")
			return nil, types.UUID{}, types.UUID{}, 0, api.ErrPermissionDenied
		}
	}

	headerOrgID, headerProjID, headerScopeType := types.ExtractScopeTypeFromHeader(header)
	return header, headerOrgID, headerProjID, headerScopeType, nil
}

// validateProjectScope 验证项目级别的 scope 匹配
func validateProjectScope(
	logger *zap.SugaredLogger,
	svc *api.InferServicePO,
	headerProjID types.UUID,
	errorPrefix string,
) error {
	if headerProjID.IsEmpty() {
		logger.Errorf("%s: project ID is empty in header", errorPrefix)
		return api.ErrPermissionDenied
	}
	if svc.ProjectID != headerProjID {
		logger.Errorf(
			"%s: project mismatch: service projID %s, header projID %s",
			errorPrefix,
			svc.ProjectID,
			headerProjID,
		)
		return api.ErrPermissionDenied
	}
	return nil
}

// validateOrganizationScope 验证组织级别的 scope 匹配
func validateOrganizationScope(
	logger *zap.SugaredLogger,
	svc *api.InferServicePO,
	headerOrgID, headerProjID types.UUID,
	errorPrefix string,
) error {
	if headerOrgID.IsEmpty() || !headerProjID.IsEmpty() {
		logger.Errorf(
			"%s: organization-level service requires organization ID in header and no project ID",
			errorPrefix,
		)
		return api.ErrPermissionDenied
	}
	if svc.OrganizationID != headerOrgID {
		logger.Errorf(
			"%s: organization mismatch: service orgID %s, header orgID %s",
			errorPrefix,
			svc.OrganizationID,
			headerOrgID,
		)
		return api.ErrPermissionDenied
	}
	return nil
}

// checkInferServicePermission 检查推理服务查询权限
func (s *inferServiceMgr) checkInferServicePermission(
	ctx context.Context,
	svc *api.InferServicePO,
) error {
	logger := trace.GetLogger(ctx)
	header, headerOrgID, headerProjID, _, err := s.validateHeader(ctx, false)
	if err != nil {
		return err
	}

	svcOwnerType := types.OwnerType(svc.ScopeType)
	userID := header.GetUser().Id

	switch svcOwnerType {
	case types.OwnerTypeUser:
		// 用户级别：需要检查创建者
		if svc.CreatorID != userID {
			logger.Errorf(
				"you are not allowed to view inference service owned by others, userID: %d",
				userID,
			)
			return api.ErrPermissionDenied
		}
		return validateProjectScope(logger, svc, headerProjID, "user-level service")

	case types.OwnerTypeProject:
		return validateProjectScope(logger, svc, headerProjID, "project-level service")

	case types.OwnerTypeOrganization:
		return validateOrganizationScope(
			logger,
			svc,
			headerOrgID,
			headerProjID,
			"organization-level service",
		)

	case types.OwnerTypePlatform:
		// 平台级别：平台共享，都有权限
		return nil

	default:
		logger.Errorf("unsupported scope type: %d", svc.ScopeType)
		return api.ErrPermissionDenied
	}
}

// checkInferServiceAdminPermission 检查推理服务管理员权限（更新和删除共用）
// 权限规则：
// - 项目管理员只能修改有权限的项目共享推理服务
// - 组织管理员只能修改有权限的组织共享推理服务
// - 平台管理员才能修改平台共享推理服务
func (s *inferServiceMgr) checkInferServiceAdminPermission(
	ctx context.Context,
	svc *api.InferServicePO,
	viewOnly bool,
) error {
	logger := trace.GetLogger(ctx)
	header, headerOrgID, headerProjID, headerScopeType, err := s.validateHeader(ctx, true)
	if err != nil {
		return err
	}

	svcOwnerType := types.OwnerType(svc.ScopeType)

	switch svcOwnerType {
	case types.OwnerTypeUser:
		if !viewOnly {
			logger.Errorf("user-level service cannot be modified or deleted")
			return api.ErrPermissionDenied
		}
		if headerProjID.IsEmpty() {
			logger.Errorf("user-level service requires project ID in header")
			return api.ErrPermissionDenied
		}
		return validateProjectScope(logger, svc, headerProjID, "user-level service")

	case types.OwnerTypeProject:
		return validateProjectScope(logger, svc, headerProjID, "project-level service")

	case types.OwnerTypeOrganization:
		return validateOrganizationScope(
			logger,
			svc,
			headerOrgID,
			headerProjID,
			"organization-level service",
		)

	case types.OwnerTypePlatform:
		// 平台级别服务：需要是平台管理员
		if headerScopeType != types.OwnerTypePlatform {
			logger.Errorf(
				"platform-level service requires platform-level header (no org/proj ID), got scope type: %d",
				headerScopeType,
			)
			return api.ErrPermissionDenied
		}
		if err := s.client.CheckPlatformAuth(ctx, header, ""); err != nil {
			logger.Errorf("platform admin permission check failed: %v", err)
			return api.ErrPermissionDenied
		}
		return nil

	default:
		logger.Errorf("unsupported service scope type: %d", svc.ScopeType)
		return api.ErrPermissionDenied
	}
}

// isServiceDeletable 检查服务是否在可管理范围内，可删除
func (s *inferServiceMgr) isServiceDeletable(
	svc *api.InferServicePO,
	hasPlatformPermission bool,
	visibleOrgs, visibleProjects []types.UUID,
) bool {
	svcOwnerType := types.OwnerType(svc.ScopeType)

	// 平台级别服务：需要平台管理员权限
	if svcOwnerType == types.OwnerTypePlatform {
		return hasPlatformPermission
	}

	// 组织级别服务：需要在可见组织列表中
	if svcOwnerType == types.OwnerTypeOrganization {
		if len(visibleOrgs) == 0 {
			return false
		}
		return slices.Contains(visibleOrgs, svc.OrganizationID)
	}

	// 项目级别服务：需要在可见项目列表中
	if svcOwnerType == types.OwnerTypeProject {
		if len(visibleProjects) == 0 {
			return false
		}
		return slices.Contains(visibleProjects, svc.ProjectID)
	}

	// 用户级别服务：在管理模式下可以删除，否则需要检查创建者
	if svcOwnerType == types.OwnerTypeUser {
		// 个人私有服务，不能删除，仅跟随在线推理任务一起删除
		return false
	}

	return true
}

// processStaleInferService 处理过期的推理服务
func (s *inferServiceMgr) processStaleInferService(
	ctx context.Context,
	svc *api.InferServicePO,
) (*InferServiceDetail, error) {
	inferService, err := inferServiceToSchema(svc)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	// 为过期服务设置默认健康状态（未知）
	inferService.HealthStatus = int32(api.ServingHealthStatusUnknown)
	s.fillServiceDisplayNames(ctx, inferService)
	// 构建InferServiceDetail对象
	detail := &InferServiceDetail{
		InferService: *inferService,
	}

	return detail, nil
}

// processActiveInferService 处理活跃的推理服务
func (s *inferServiceMgr) processActiveInferService(
	ctx context.Context,
	svc *api.InferServicePO,
	task *api.ServingTaskPO,
) (*InferServiceDetail, error) {
	// 构建InferServiceDetail对象
	inferService, err := inferServiceToSchema(svc)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	// 填充显示名称
	s.fillServiceDisplayNames(ctx, inferService)

	detail := &InferServiceDetail{
		InferService: *inferService,
	}

	// 从运行时实例获取 RuntimeInfo 和健康状态
	if task.RuntimeInstance != nil {
		// RuntimeParams 现在是 map[string]any 类型，可以直接赋值
		if task.RuntimeInstance.RuntimeInfo != nil {
			detail.RuntimeInfo = map[string]any(*task.RuntimeInstance.RuntimeInfo)
		}

		// 从运行时实例获取健康状态和端点URL
		detail.HealthStatus = task.RuntimeInstance.HealthStatus
		detail.EndpointURL = task.RuntimeInstance.EndpointURL
	}

	return detail, nil
}

// GetInferService 获取指定ID的推理服务发布详情
func (s *inferServiceMgr) GetInferService(
	ctx context.Context,
	id types.UUID,
) (*InferServiceDetail, error) {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, api.NewErrInternalWithMessage("header not found in context or invalid")
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("get detail of inference service: %v", id)

	// 1. 查询服务发布信息
	svc, err := s.svcRepo.Get(ctx, s.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.NewErrNotFound("inference service", id.String())
		}

		return nil, api.NewErrInternal(err)
	}

	// 2. 权限检查
	if header.GetContext().InManagementMode {
		if err := s.checkInferServiceAdminPermission(ctx, svc, true); err != nil {
			return nil, err
		}
	} else {
		if err := s.checkInferServicePermission(ctx, svc); err != nil {
			return nil, err
		}
	}

	// 需要额外获取模型和版本的名称， 并放入mode_info的属性数组里
	if svc.ModelInfo != nil && !svc.ModelInfo.IsZero() {
		s.fillModelAndRevisionNames(ctx, svc)
	}

	// 3. 查询推理任务信息 （根据服务状态, 推理任务可能已经删除）
	if svc.State == int32(api.InferServiceStateStale) {
		// 如果服务状态为过期，跳过任务查询
		return s.processStaleInferService(ctx, svc)
	}

	// 使用 JOIN 查询获取任务和运行时实例信息
	task, err := s.taskRepo.GetWithInstance(ctx, s.db, svc.InferServingID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 有并发操作同时删除了任务
			logger.Warnf("serving task not found: %v", id)
			svc.State = int32(api.InferServiceStateStale)
			return s.processStaleInferService(ctx, svc)
		}

		return nil, api.NewErrInternal(err)
	}

	return s.processActiveInferService(ctx, svc, task)
}

// fillServiceDisplayNames 填充服务显示名称的辅助方法(用于查看详情检查外部接口调用)
func (s *inferServiceMgr) fillServiceDisplayNames(
	ctx context.Context,
	inferService *InferService,
) {
	header, _ := types.HeaderFromContext(ctx)
	if header != nil && header.GetContext() != nil {
		// 设置组织和项目名称
		if !inferService.OrganizationID.IsEmpty() {
			inferService.Organization = header.GetContext().OrganizationName
		}
		if !inferService.ProjectID.IsEmpty() {
			inferService.Project = header.GetContext().ProjectName
		}
	}

	// 根据OwnerID和CreatorID的关系，优化获取用户名的逻辑
	userIDs := []int64{inferService.CreatorID}
	if inferService.OwnerID > 0 && inferService.OwnerID != inferService.CreatorID {
		userIDs = append(userIDs, inferService.OwnerID)
	}

	// 获取用户名字
	names, err := s.client.GetNamesByUserIDs(ctx, userIDs)
	if err != nil {
		// 获取失败时，使用默认值（空字符串）
		return
	}

	// 检查是否获取到了名字
	if len(names) == 0 {
		return
	}

	// 设置创建者名字
	if creatorName, exists := names[inferService.CreatorID]; exists && creatorName != "" {
		inferService.Creator = creatorName
	}

	// 设置所有者名字
	if inferService.OwnerID > 0 {
		if ownerName, exists := names[inferService.OwnerID]; exists && ownerName != "" {
			inferService.Owner = ownerName
		}
	}
}

// fillModelAndRevisionNames 填充模型和版本名称到 ModelInfo 的 Attributes 中
func (s *inferServiceMgr) fillModelAndRevisionNames(
	ctx context.Context,
	svc *api.InferServicePO,
) {
	logger := trace.GetLogger(ctx)

	// 构造模型单元列表
	units := []*commonapi.ModelUnit{
		{Type: "model", ID: svc.ModelInfo.ID},
		{Type: "revision", ID: svc.ModelInfo.Revision},
	}

	// 调用 client API 获取模型和版本名称
	id2ModelUnitInfo, err := s.client.BatchGetModelUnitWithIDs(ctx, units)
	if err != nil {
		logger.Warnw("failed to get model and revision names", "error", err)
		return
	}

	// 确保 Attributes 不为 nil
	if svc.ModelInfo.Attributes == nil {
		svc.ModelInfo.Attributes = make(map[string]string)
	}

	// 添加模型名称
	modelIDStr := svc.ModelInfo.ID.String()
	if modelInfo, ok := id2ModelUnitInfo[modelIDStr]; ok && modelInfo != nil {
		svc.ModelInfo.Attributes["model_name"] = modelInfo.Name
	}

	// 添加版本名称
	revisionIDStr := svc.ModelInfo.Revision.String()
	if revisionInfo, ok := id2ModelUnitInfo[revisionIDStr]; ok && revisionInfo != nil {
		svc.ModelInfo.Attributes["revision_name"] = revisionInfo.Name
	}
}

// UpdateInferService 更新指定ID的推理服务发布属性
func (s *inferServiceMgr) UpdateInferService(
	ctx context.Context,
	id types.UUID,
	update *api.InferServiceUpdateParams,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("update inference service: %v, update: %+v", id, update)

	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.GetContext() == nil {
		return api.NewErrInternalWithMessage("header not found in context or invalid")
	}

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 1. 获取并锁定服务
		svc, err := s.svcRepo.GetForUpdate(ctx, tx, id)
		if err != nil {
			// 接口层并没有预先检测， 这里需要返回404
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return api.NewErrNotFound("inference service", id.String())
			}

			return api.NewErrInternal(err)
		}

		// 2. 权限检查：根据服务的 scope type 和 header 中的信息进行权限验证
		// 如果 header 中提供了组织或项目 ID，handler 层已经通过 CheckAuth 做了鉴权，
		// 这里只需要验证服务的 scope 是否与 header 中的 scope 匹配。
		// 只有在 header 中没有提供组织或项目 ID 时（平台级别请求），才需要检查平台管理员权限。
		if err := s.checkInferServiceAdminPermission(ctx, svc, false); err != nil {
			return err
		}

		// 4. 更新服务属性
		if update.Name != "" {
			svc.Name = update.Name
		}

		if update.Description != nil {
			svc.Description = update.Description
		}
		svc.UpdatedAt = time.Time{}

		// 5. 更新服务本身
		if err := s.svcRepo.Update(ctx, tx, svc); err != nil {
			return api.NewErrInternal(err)
		}

		logger.Infof("updated inference service: %v", id)
		return nil // 所有操作成功
	})
}

// DeleteInferService 删除指定ID的推理服务发布
func (s *inferServiceMgr) DeleteInferService(ctx context.Context, id types.UUID) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("delete inference service: %v", id)

	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.GetContext() == nil {
		return api.NewErrInternalWithMessage("header not found in context or invalid")
	}

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 1. 获取并锁定服务
		svc, err := s.svcRepo.GetForUpdate(ctx, tx, id)
		if err != nil {
			// 接口层并没有预先检测， 这里需要返回404
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return api.NewErrNotFound("inference service", id.String())
			}

			return api.NewErrInternal(err)
		}

		// 2. 权限检查：根据服务的 scope type 和 header 中的信息进行权限验证
		// 如果 header 中提供了组织或项目 ID，handler 层已经通过 CheckAuth 做了鉴权，
		// 这里只需要验证服务的 scope 是否与 header 中的 scope 匹配。
		// 只有在 header 中没有提供组织或项目 ID 时（平台级别请求），才需要检查平台管理员权限。
		if err := s.checkInferServiceAdminPermission(ctx, svc, false); err != nil {
			return err
		}

		// 4. 删除服务本身
		if err := s.svcRepo.Delete(ctx, tx, svc); err != nil {
			return api.NewErrInternal(err)
		}

		logger.Infof("deleted inference service: %v", id)
		return nil // 所有操作成功
	})
}

// BatchDeleteInferService 批量删除推理服务发布
//
//nolint:funlen // 批量删除逻辑复杂，但结构清晰，保持现状
func (s *inferServiceMgr) BatchDeleteInferService(
	ctx context.Context,
	ids []types.UUID,
) (*common.BatchResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("batch delete inference services: count=%d", len(ids))

	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return nil, api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	// 防御性检查
	if len(ids) == 0 {
		return nil, api.NewErrInternalWithMessage("empty ids list")
	}

	// 1. 批量查询所有服务
	orgID, projID, scopeType := types.ExtractScopeTypeFromHeader(header)
	services, err := s.svcRepo.GetBatchByIDs(ctx, s.db, ids, orgID, projID)
	if err != nil {
		logger.Errorf("failed to query inference services: %v", err)
		return nil, api.NewErrInternal(err)
	}

	// 构建服务ID映射
	serviceMap := make(map[types.UUID]*api.InferServicePO, len(services))
	for _, svc := range services {
		serviceMap[svc.ID] = svc
	}
	if len(serviceMap) == 0 {
		return nil, api.NewErrBatchNotFound(ids, orgID, projID)
	}

	// 2. 获取可见组织和项目列表
	entityNames, err := getVisibleOrgAndProjects(
		ctx, header, s.client, scopeType,
		orgID, projID,
	)
	if err != nil {
		logger.Errorf("failed to get visible orgs and projects: %v", err)
		return nil, api.NewErrInternal(err)
	}
	visibleProjects := extractVisibleEntites(entityNames[types.OwnerTypeProject])
	visibleOrgs := extractVisibleEntites(entityNames[types.OwnerTypeOrganization])

	// 3. 检查平台管理员权限
	hasPlatformPermission := false
	if scopeType == types.OwnerTypePlatform && header.Context.InManagementMode {
		if err := s.client.CheckPlatformAuth(ctx, header, ""); err == nil {
			hasPlatformPermission = true
		}
	}

	// 4. 业务层判断：分类处理每个ID
	allowedIDs := make([]types.UUID, 0, len(ids))
	notInScopeFailures := make([]*api.DeleteFailureItem, 0)
	conflictFailures := make([]*api.DeleteFailureItem, 0)

	for _, id := range ids {
		svc, exists := serviceMap[id]
		if !exists {
			// 不在scope内
			notInScopeFailures = append(notInScopeFailures, &api.DeleteFailureItem{
				ID:           id.String(),
				ErrorCode:    "NOT_IN_SCOPE",
				ErrorMessage: "inference service not found in the specified scope",
			})
			continue
		}

		// 检查是否在可管理范围内（权限检查）
		if !s.isServiceDeletable(svc, hasPlatformPermission, visibleOrgs, visibleProjects) {
			// 没有权限删除
			conflictFailures = append(conflictFailures, &api.DeleteFailureItem{
				ID:           id.String(),
				ErrorCode:    "NO_PERMISSION",
				ErrorMessage: "inference service has no permission to delete",
			})
			continue
		}

		allowedIDs = append(allowedIDs, id)
	}

	// 5. 执行批量删除
	var successIDs []types.UUID
	var internalFailures []*api.DeleteFailureItem

	if len(allowedIDs) > 0 {
		if err := executeInTx(ctx, s.db, func(tx *gorm.DB) error {
			var txErr error
			successIDs, internalFailures, txErr = s.svcRepo.BatchDelete(ctx, tx, allowedIDs)
			return txErr
		}); err != nil {
			logger.Errorf("failed to batch delete inference services: %v", err)
			return nil, api.NewErrInternal(err)
		}

		// repo层返回的失败项标记为内部错误
		for _, failure := range internalFailures {
			failure.ErrorCode = "INTERNAL_ERROR"
		}
	}

	// 6. 合并所有失败项
	allFailures := make([]*api.DeleteFailureItem, 0,
		len(notInScopeFailures)+len(conflictFailures)+len(internalFailures))
	allFailures = append(allFailures, notInScopeFailures...)
	allFailures = append(allFailures, conflictFailures...)
	allFailures = append(allFailures, internalFailures...)

	// 转换为字符串列表
	succeededIDs := make([]string, 0, len(successIDs))
	for _, id := range successIDs {
		succeededIDs = append(succeededIDs, id.String())
	}

	// 7. 构造响应
	var errorResp *common.ErrorResponse
	if len(allFailures) > 0 {
		errorResp = &common.ErrorResponse{
			Code:    "PARTIAL_FAILURE",
			Reason:  "Batch delete completed with failures",
			Message: "Some services failed to delete",
		}
	}

	logger.Debugw("batch delete inference services completed",
		"success_count", len(succeededIDs),
		"not_in_scope_count", len(notInScopeFailures),
		"conflict_count", len(conflictFailures),
		"internal_error_count", len(internalFailures),
		"total_failure_count", len(allFailures),
	)

	return &common.BatchResponse{
		SucceededIds: succeededIDs,
		Error:        errorResp,
	}, nil
}

// DeleteScopedInferService 批量删除指定范围(scopeType, scopeID)内的推理服务发布
// 用于处理三种清理场景：
// 1. 彻底删除用户 - 删除指定用户的所有推理服务
// 2. 从组织单元删除用户成员 - 删除用户在指定组织/项目中的推理服务
// 3. 彻底删除组织单元 - 删除指定组织/项目中的所有推理服务
func (s *inferServiceMgr) DeleteScopedInferService(
	ctx context.Context,
	scopeType types.OwnerType,
	scopeID types.UUID,
	isRemoveMember bool,
	userID int64,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"delete scoped inference services: scopeType=%d, scopeID=%s, isRemoveMember=%v, userID=%d",
		scopeType, scopeID, isRemoveMember, userID,
	)

	// 直接调用repo层进行删除，不需要事务
	if err := s.svcRepo.DeleteByScope(ctx, s.db, scopeType, scopeID, isRemoveMember, userID); err != nil {
		logger.Errorf("failed to delete scoped inference services: %v", err)
		return api.NewErrInternal(err)
	}

	logger.Infof("deleted scoped inference services successfully")
	return nil
}

// ReportScopedInferServices 统计指定范围内的推理服务发布数量
func (s *inferServiceMgr) ReportScopedInferServices(
	ctx context.Context,
	param *api.InferServiceReportParams,
) (map[string]int64, error) {
	if param == nil {
		return nil, api.NewErrInternalWithMessage("nil report params")
	}
	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return nil, api.NewErrInternalWithMessage("header not found in context")
	}

	logger := trace.GetLogger(ctx)
	// 1. 获取可见组织和项目列表（可用于后面补充名字信息）
	logger.Debugf("start fetching visible orgs, projects and entity names...")
	entityNames, err := getVisibleOrgAndProjects(
		ctx, header, s.client, param.ScopeType,
		param.OrganizationID,
		param.ProjectID,
	)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}
	param.VisibleProjects = extractVisibleEntites(entityNames[types.OwnerTypeProject])
	param.VisibleOrgs = extractVisibleEntites(entityNames[types.OwnerTypeOrganization])
	logger.Debugf("reporting inference services with params:\n%s", param.DebugString())

	ownerCount, scopeCount, err := s.svcRepo.ReportCounts(ctx, s.db, param)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	stats := map[string]int64{
		"owner": ownerCount,
		"share": scopeCount - ownerCount,
		"total": scopeCount,
	}
	return stats, nil
}

// extractUserIDs 从推理服务列表中提取唯一的用户ID（CreatorID和OwnerID）
func extractUserIDs(services []*api.InferServicePO) []int64 {
	userIDSet := make(map[int64]struct{})
	for _, po := range services {
		userIDSet[po.CreatorID] = struct{}{}
		if po.OwnerID > 0 {
			userIDSet[po.OwnerID] = struct{}{}
		}
	}
	userIDList := make([]int64, 0, len(userIDSet))
	for userID := range userIDSet {
		userIDList = append(userIDList, userID)
	}
	return userIDList
}

// fillInferServiceNames 填充推理服务的用户、组织和项目名字(用于列表展示)
func fillInferServiceNames(
	item *InferService,
	po *api.InferServicePO,
	userNames map[int64]string,
	entityNames types.EntityNameMap,
) {
	// 使用获取到的用户名填充创建者名字
	if creatorName, exists := userNames[po.CreatorID]; exists && creatorName != "" {
		item.Creator = creatorName
	}

	// 填充所有者名字
	if po.OwnerID > 0 {
		if ownerName, exists := userNames[po.OwnerID]; exists && ownerName != "" {
			item.Owner = ownerName
		}
	}

	// 使用二级map填充组织和项目名字，避免UUID冲突
	if orgName, exists := entityNames.GetEntityName(types.OwnerTypeOrganization, item.OrganizationID); exists {
		item.Organization = orgName
	}

	if projName, exists := entityNames.GetEntityName(types.OwnerTypeProject, item.ProjectID); exists {
		item.Project = projName
	}
}

// isUserHasInferServicePermission 判断用户是否有模型服务的使用权限
func isUserHasInferServicePermission(
	ownerInfo *repo.InferServiceOwnerInfo,
	params *api.InferServiceQueryParams,
) bool {
	if ownerInfo.ScopeType == types.OwnerTypePlatform || ownerInfo.OwnerID == params.GetOwnerID() {
		return true
	}

	if ownerInfo.ScopeType == types.OwnerTypeProject && !params.ProjectID.IsEmpty() &&
		!ownerInfo.ProjectID.IsEmpty() && params.ProjectID == ownerInfo.ProjectID {
		return true
	}

	if ownerInfo.ScopeType == types.OwnerTypeOrganization && params.OrganizationID.IsEmpty() &&
		!ownerInfo.OrganizationID.IsEmpty() && params.OrganizationID == ownerInfo.OrganizationID {
		return true
	}

	return false
}
