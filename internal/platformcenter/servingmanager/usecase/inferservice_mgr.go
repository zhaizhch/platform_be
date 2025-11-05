package usecase

import (
	"context"
	"errors"
	"slices"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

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

func (s *inferServiceMgr) ListInferService(
	ctx context.Context,
	header *common.Header,
	params *api.InferServiceQueryParams,
) ([]*InferService, int64, error) {
	// 参数都有保证，仅做防御性校验
	if header == nil || header.Context == nil || params == nil {
		return nil, 0, api.NewErrInternalWithMessage("invalid header which is nil or contains nil object")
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
	visibleProjects := extractVisibleEntites(entityNames[commonapi.EntityIntProject])
	params.VisibleProjects = visibleProjects
	params.VisibleOrgs = extractVisibleEntites(entityNames[commonapi.EntityIntOrganization])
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

// checkInferServicePermission 检查推理服务权限
func (s *inferServiceMgr) checkInferServicePermission(
	ctx context.Context,
	header *common.Header,
	svc *api.InferServicePO,
) error {
	logger := trace.GetLogger(ctx)
	// 权限检查：如果非管理员并且推理服务非共享，则需要检查属主
	if svc.ScopeType == int32(types.OwnerTypeUser) {
		mgmtMode := header.GetContext().InManagementMode
		if !mgmtMode && svc.CreatorID != header.GetUser().Id {
			logger.Errorf("you are not allowed to get inference service owned by others, management mode: %v", mgmtMode)
			return api.ErrPermissionDenied
		}
	}

	return nil
}

// processStaleInferService 处理过期的推理服务
func (s *inferServiceMgr) processStaleInferService(
	ctx context.Context,
	header *common.Header,
	svc *api.InferServicePO,
) (*InferServiceDetail, error) {
	inferService, err := inferServiceToSchema(svc)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	// 为过期服务设置默认健康状态（未知）
	inferService.HealthStatus = int32(api.ServingHealthStatusUnknown)

	// 构建InferServiceDetail对象
	detail := &InferServiceDetail{
		InferService: *inferService,
	}
	// 填充显示名称
	s.fillServiceDisplayNames(ctx, header, inferService)

	return detail, nil
}

// processActiveInferService 处理活跃的推理服务
func (s *inferServiceMgr) processActiveInferService(
	ctx context.Context,
	header *common.Header,
	svc *api.InferServicePO,
	task *api.ServingTaskPO,
) (*InferServiceDetail, error) {
	// 构建InferServiceDetail对象
	inferService, err := inferServiceToSchema(svc)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}
	// 填充显示名称
	s.fillServiceDisplayNames(ctx, header, inferService)

	detail := &InferServiceDetail{
		InferService: *inferService,
	}

	// 从运行时实例获取 RuntimeInfo 和健康状态
	if task.RuntimeInstance != nil {
		// RuntimeParams 现在是 map[string]any 类型，可以直接赋值
		if task.RuntimeInstance.RuntimeInfo != nil {
			detail.RuntimeInfo = map[string]any(*task.RuntimeInstance.RuntimeInfo)
		}

		// 从运行时实例获取健康状态
		inferService.HealthStatus = task.RuntimeInstance.HealthStatus
	}

	return detail, nil
}

// GetInferService 获取指定ID的推理服务发布详情
func (s *inferServiceMgr) GetInferService(
	ctx context.Context,
	header *common.Header,
	id types.UUID,
) (*InferServiceDetail, error) {
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, api.NewErrInternalWithMessage("invalid header which is nil or contains nil object")
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("get inference service: %v", id)

	// 1. 查询服务发布信息
	svc, err := s.svcRepo.Get(ctx, s.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.NewErrNotFound("inference service", id.String())
		}

		return nil, api.NewErrInternal(err)
	}

	// 2. 权限检查
	if err := s.checkInferServicePermission(ctx, header, svc); err != nil {
		return nil, err
	}

	// 3. 查询推理任务信息 （根据服务状态, 推理任务可能已经删除）
	if svc.State == int32(api.InferServiceStateStale) {
		// 如果服务状态为过期，跳过任务查询
		return s.processStaleInferService(ctx, header, svc)
	}

	// 使用 JOIN 查询获取任务和运行时实例信息
	task, err := s.taskRepo.GetWithInstance(ctx, s.db, svc.InferServingID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 有并发操作同时删除了任务
			logger.Warnf("serving task not found: %v", id)
			svc.State = int32(api.InferServiceStateStale)
			return s.processStaleInferService(ctx, header, svc)
		}

		return nil, api.NewErrInternal(err)
	}

	return s.processActiveInferService(ctx, header, svc, task)
}

// fillServiceDisplayNames 填充服务显示名称的辅助方法(用于查看详情检查外部接口调用)
func (s *inferServiceMgr) fillServiceDisplayNames(
	ctx context.Context,
	header *common.Header,
	inferService *InferService,
) {
	// 设置组织和项目名称
	if !inferService.OrganizationID.IsEmpty() {
		inferService.Organization = header.GetContext().OrganizationName
	}
	if !inferService.ProjectID.IsEmpty() {
		inferService.Project = header.GetContext().ProjectName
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

// UpdateInferService 更新指定ID的推理服务发布属性
func (s *inferServiceMgr) UpdateInferService(
	ctx context.Context,
	id types.UUID,
	update *api.InferServiceUpdateParams,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("update inference service: %v, update: %+v", id, update)

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 1. 获取并锁定任务
		svc, err := s.svcRepo.GetForUpdate(ctx, tx, id)
		if err != nil {
			// 接口层并没有预先检测， 这里需要返回404
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return api.NewErrNotFound("inference service", id.String())
			}

			return api.NewErrInternal(err)
		}

		// 2. 检查服务是否可编辑
		if svc.ScopeType == int32(types.OwnerTypeUser) {
			// 非共享服务不能编辑
			return api.ErrConflict
		}

		if update.Name != "" {
			svc.Name = update.Name
		}

		if update.Description != nil {
			svc.Description = update.Description
		}
		svc.UpdatedAt = time.Time{}

		// 3. 更新服务本身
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

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 1. 获取并锁定任务
		svc, err := s.svcRepo.GetForUpdate(ctx, tx, id)
		if err != nil {
			// 接口层并没有预先检测， 这里需要返回404
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return api.NewErrNotFound("inference service", id.String())
			}

			return api.NewErrInternal(err)
		}

		// 2. 检查任务状态是否可删除
		if svc.ScopeType == int32(types.OwnerTypeUser) {
			return api.ErrConflict
		}

		// 3. 删除任务本身
		if err := s.svcRepo.Delete(ctx, tx, svc); err != nil {
			return api.NewErrInternal(err)
		}

		logger.Infof("deleted inference service: %v", id)
		return nil // 所有操作成功
	})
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
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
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
	param.VisibleProjects = extractVisibleEntites(entityNames[commonapi.EntityIntProject])
	param.VisibleOrgs = extractVisibleEntites(entityNames[commonapi.EntityIntOrganization])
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
	entityNames commonapi.EntityNameMap,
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
	if orgName, exists := entityNames.GetEntityName(commonapi.EntityIntOrganization, item.OrganizationID); exists {
		item.Organization = orgName
	}

	if projName, exists := entityNames.GetEntityName(commonapi.EntityIntProject, item.ProjectID); exists {
		item.Project = projName
	}
}
