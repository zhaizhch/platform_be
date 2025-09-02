package usecase

import (
	"context"
	"errors"
	"fmt"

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

// CreateInferService 新发布推理服务
func (s *inferServiceMgr) CreateInferService(ctx context.Context, service *InferService) (*types.UUID, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("create infer service: %+v", service)

	// 1. 参数验证
	if service == nil || service.InferServingID.IsEmpty() {
		return nil, NewErrValidation("service", "invalid service or missing serving task ID")
	}

	if service.Name == "" {
		return nil, NewErrValidation("name", "service name is required")
	}

	// 2. 构建数据库对象
	servicePO := &api.InferServicePO{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		Name:           service.Name,
		InferServingID: service.InferServingID,
		ScopeType:      int32(service.ScopeType),       // 安全转换，因为OwnerType是int类型的别名
		State:          int32(api.InferServiceStateOn), // 默认为在用状态，api.InferServiceStateOn是int32常量
		CreatorID:      service.CreatorID,
		Description:    "", // 从参数中获取描述信息，这里暂时为空
	}

	// 3. 根据作用域类型设置ScopeID
	switch service.ScopeType {
	case types.OwnerTypeUser:
		servicePO.ScopeID = fmt.Sprintf("%d", service.CreatorID)
	case types.OwnerTypeProject:
		servicePO.ScopeID = service.ProjectID.String()
	case types.OwnerTypeOrganization:
		servicePO.ScopeID = service.OrganizationID.String()
	case types.OwnerTypePlatform:
		servicePO.ScopeID = "platform"
	default:
		return nil, NewErrValidation("scope_type", "unsupported scope type")
	}

	// 4. 在事务中创建推理服务发布记录
	err := executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 4.1 直接插入数据库，依靠repo层检测约束冲突
		if err := s.svcRepo.Add(ctx, tx, servicePO); err != nil {
			// 检测repo层返回的约束冲突错误
			if errors.Is(err, repo.ErrConstraintViolation) {
				return NewErrConflict(
					"creating infer service failed due to constraint violation: task already published to this scope or service name already exists",
				)
			}

			return NewErrInternal(err)
		}

		logger.Infof("created infer service: %v", servicePO.ID)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &servicePO.ID, nil
}

func (s *inferServiceMgr) ListInferService(
	ctx context.Context,
	header *common.Header,
	params *api.InferServiceQueryParams,
) ([]*InferService, int64, error) {
	_, _, _ = ctx, header, params // satisfy linter, reserved for future use
	return []*InferService{}, 0, nil
}

// checkInferServicePermission 检查推理服务权限
func (s *inferServiceMgr) checkInferServicePermission(
	ctx context.Context,
	header *common.Header,
	svc *api.InferServicePO,
) error {
	logger := trace.GetLogger(ctx)
	// 权限检查：如果非管理员并且推理服务非共享，则需要检查属主
	if types.OwnerType(svc.ScopeType) == types.OwnerTypeUser {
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
	inferService *InferService,
) (*InferServiceDetail, error) {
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
	inferService *InferService,
	task *api.ServingTaskPO,
) (*InferServiceDetail, error) {
	// 构建InferServiceDetail对象
	detail := &InferServiceDetail{
		InferService: *inferService,
	}

	// 设置Description（安全处理指针）
	if svc.Description != "" {
		detail.Description = &svc.Description
	}

	if task.ModelInfo != nil {
		detail.ModelInfo = task.ModelInfo
	}

	// 从运行时实例获取 RuntimeInfo
	if task.RuntimeInstance != nil && task.RuntimeInstance.RuntimeInfo != nil {
		// RuntimeParams 现在是 map[string]any 类型，可以直接赋值
		detail.RuntimeInfo = map[string]any(*task.RuntimeInstance.RuntimeInfo)
	}

	// 填充显示名称
	s.fillServiceDisplayNames(ctx, header, inferService)

	return detail, nil
}

// GetInferService 获取指定ID的推理服务发布详情
func (s *inferServiceMgr) GetInferService(
	ctx context.Context,
	header *common.Header,
	id types.UUID,
) (*InferServiceDetail, error) {
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, NewErrInternalWithMessage("invalid header which is nil or contains nil object")
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("get inference service: %v", id)

	// 1. 查询服务发布信息
	svc, err := s.svcRepo.Get(ctx, s.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("inference service", id.String())
		}

		return nil, NewErrInternal(err)
	}

	// 2. 权限检查
	if err := s.checkInferServicePermission(ctx, header, svc); err != nil {
		return nil, err
	}

	inferService, err := inferServiceToSchema(svc)
	if err != nil {
		return nil, NewErrInternal(err)
	}

	// 3. 查询推理任务信息 （根据服务状态, 推理任务可能已经删除）
	if svc.State == int32(api.InferServiceStateStale) {
		// 如果服务状态为过期，跳过任务查询
		return s.processStaleInferService(ctx, header, inferService)
	}

	// 使用 JOIN 查询获取任务和运行时实例信息
	task, err := s.taskRepo.GetWithInstance(ctx, s.db, svc.InferServingID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 有并发操作同时删除了任务
			logger.Warnf("serving task not found: %v", id)
		}

		return nil, NewErrInternal(err)
	}

	return s.processActiveInferService(ctx, header, svc, inferService, task)
}

// fillServiceDisplayNames 填充服务显示名称的辅助方法
func (s *inferServiceMgr) fillServiceDisplayNames(
	ctx context.Context,
	header *common.Header,
	inferService *InferService,
) {
	mgmtMode := header.GetContext().InManagementMode
	if mgmtMode {
		// TODO - 管理员模式下通过API获取名称
		trace.GetLogger(ctx).Warnf("fetch names are not implemented in management mode")
	} else {
		// 非管理员模式直接使用header中的信息
		inferService.Creator = header.GetUser().Username
		inferService.Organization = header.GetContext().OrganizationName
		inferService.Project = header.GetContext().ProjectName
	}
}

// UpdateInferService 更新指定ID的推理服务发布属性
func (s *inferServiceMgr) UpdateInferService(ctx context.Context, id types.UUID, update *InferService) error {
	_, _, _ = ctx, id, update // satisfy linter, reserved for future use
	return nil
}

// DeleteInferService 删除指定ID的推理服务发布
func (s *inferServiceMgr) DeleteInferService(ctx context.Context, id types.UUID) error {
	_, _ = ctx, id // satisfy linter, reserved for future use
	return nil
}

// DeleteScopedInferService 批量删除指定范围(scopeType, scopeID)内的推理服务发布
func (s *inferServiceMgr) DeleteScopedInferService(ctx context.Context, scopeType int32, scopeID string) error {
	_, _, _ = ctx, scopeType, scopeID // satisfy linter, reserved for future use
	return nil
}

// ReportScopedInferServices 统计指定范围(scopeType, scopeID)内的推理服务发布数量
func (s *inferServiceMgr) ReportScopedInferServices(
	ctx context.Context,
	scopeType int32,
	scopeID string,
) (map[string]int64, error) {
	_, _, _ = ctx, scopeType, scopeID // satisfy linter, reserved for future use
	return nil, nil
}
