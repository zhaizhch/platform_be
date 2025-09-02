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

// ServingTaskMgr 服务服务
type servingTaskMgr struct {
	db *gorm.DB // 需要保留数据库对象，用于开启复杂事务

	taskRepo     repo.ServingTaskRepoInterface     // 在线推理任务管理的数据库访问层
	svcRepo      repo.InferServiceRepoInterface    // 已发布的推理服务管理的数据库访问层
	instanceRepo repo.ServingInstanceRepoInterface // 推理服务实例管理的数据库访问层
	client       client.ExternalClient             // 外部服务客户端（用于调用外部服务）
}

// NewServingTaskMgr 创建在线推理任务管理器
func NewServingTaskMgr(db *gorm.DB, client client.ExternalClient) ServingTaskUsecase {
	return &servingTaskMgr{
		db:           db,
		taskRepo:     repo.NewServingTaskRepo(),
		svcRepo:      repo.NewInferServiceRepo(),
		instanceRepo: repo.NewServingInstanceRepo(),
		client:       client,
	}
}

// validateAndComplete 新建或更新在线推理任务时，检查和完善配置
func (s *servingTaskMgr) validateAndComplete(ctx context.Context, task *api.ServingTaskPO) error {
	// 必须先获得模型类型,并填充到task中
	if err := s.preCheckModel(ctx, task); err != nil {
		return err
	}
	// 校验计算资源
	if err := s.preCheckQuota(ctx, task); err != nil {
		return err
	}
	// 适配运行时 (TODO - 待实现启动推理服务接口时实现)
	if err := s.preCheckRuntime(ctx, task); err != nil {
		return err
	}

	return nil
}

// preCheckModel 校验modelID,modelRevision
func (s *servingTaskMgr) preCheckModel(ctx context.Context, task *api.ServingTaskPO) error {
	if task == nil || task.ModelInfo == nil {
		return NewErrInternalWithMessage("contains nil object: task or model info")
	}

	// 检查外部服务客户端是否已正确初始化
	if s.client == nil {
		return NewErrInternalWithMessage("external client not initialized, this indicates a configuration error")
	}

	// 查询模型信息和版本信息，并填充task.ModelInfo (source_name, type, attributes)
	modelID := task.ModelInfo.ID
	revisionID := task.ModelInfo.Revision
	header := types.MustHeaderFromContext(ctx)
	mi, err := s.client.GetModelAndRevision(ctx, header, &modelID, &revisionID)
	if err != nil {
		return fmt.Errorf("%w: failed to get model info: %w", api.ErrValidation, err)
	}
	task.ModelInfo = mi

	return nil
}

// validateSingleCPUMode 校验单节点CPU模式的资源配置
func (s *servingTaskMgr) validateSingleCPUMode(task *api.ServingTaskPO) error {
	if task.Resources.Resource == nil {
		return fmt.Errorf("%w: computing resource not configured", api.ErrValidation)
	}

	if task.Resources.Resource.ResourcePerNode.AcceleratorCount > 0 {
		return fmt.Errorf("%w: accelerator configured in CPU mode", api.ErrValidation)
	}

	if task.Resources.Resource.Nodes != 1 {
		return fmt.Errorf(
			"%w: wrong replica(%v) configured in single-node mode",
			api.ErrValidation,
			task.Resources.Resource.Nodes,
		)
	}

	return nil
}

// validateSingleMode 校验单节点GPU模式的资源配置
func (s *servingTaskMgr) validateSingleMode(task *api.ServingTaskPO) error {
	if task.Resources.Resource == nil {
		return fmt.Errorf("%w: computing resource not configured", api.ErrValidation)
	}

	if task.Resources.Resource.ResourcePerNode.AcceleratorCount == 0 {
		return fmt.Errorf("%w: accelerator not configured in GPU mode", api.ErrValidation)
	}

	if task.Resources.Resource.Nodes != 1 {
		return fmt.Errorf(
			"%w: wrong replica(%v) configured in single-node mode",
			api.ErrValidation,
			task.Resources.Resource.Nodes,
		)
	}

	return nil
}

// validateMultiMode 校验多节点模式的资源配置
func (s *servingTaskMgr) validateMultiMode(task *api.ServingTaskPO) error {
	if task.Resources.Resource == nil {
		return fmt.Errorf("%w: computing resource not configured", api.ErrValidation)
	}

	if task.Resources.Resource.Nodes < 2 {
		return fmt.Errorf(
			"%w: less replicas(%v) configured in multi-nodes mode",
			api.ErrValidation,
			task.Resources.Resource.Nodes,
		)
	}

	return nil
}

// validateXpYdPoolMode 校验XpYdPool模式的资源配置
func (s *servingTaskMgr) validateXpYdPoolMode(task *api.ServingTaskPO) error {
	if task.Resources.Roleset == nil {
		return fmt.Errorf("%w: computing resource not configured", api.ErrValidation)
	}

	return nil
}

// validateDeployMode 校验部署模式与资源配置的匹配性
func (s *servingTaskMgr) validateDeployMode(task *api.ServingTaskPO) error {
	switch api.ServingDeployMode(task.DeployMode) {
	case api.ServingDeployModeSingleCPU:
		return s.validateSingleCPUMode(task)
	case api.ServingDeployModeSingle:
		return s.validateSingleMode(task)
	case api.ServingDeployModeMulti:
		return s.validateMultiMode(task)
	case api.ServingDeployModeXpYdPool:
		return s.validateXpYdPoolMode(task)
	case api.ServingDeployModeXpYd:
		return fmt.Errorf("unsupported deploy mode: %v", task.DeployMode)
	default:
		return fmt.Errorf("%w: unknown deploy mode: %v", api.ErrValidation, task.DeployMode)
	}
}

// preCheckQuota 校验资源（队列+单节点上限）
func (s *servingTaskMgr) preCheckQuota(ctx context.Context, task *api.ServingTaskPO) error {
	if task == nil || task.Resources == nil {
		return NewErrInternalWithMessage("contains nil object: task or model info")
	}
	// 检查外部服务客户端是否已正确初始化
	if s.client == nil {
		return NewErrInternalWithMessage("external client not initialized, this indicates a configuration error")
	}

	// 校验部署模式与资源配置的匹配性
	if err := s.validateDeployMode(task); err != nil {
		return err
	}

	// 调用QM校验用户资源配置是否满足，并且需要根据机型获得加速卡型号
	header := types.MustHeaderFromContext(ctx)
	err := s.client.PreCheckQuota(ctx, header, task.Resources)
	if err != nil {
		return fmt.Errorf("%w: quota check failed: %w", api.ErrValidation, err)
	}

	if task.ServingConfig == nil {
		task.ServingConfig = &api.ServingConfig{}
	}
	// FIXME: fallback to default when using fake client
	if task.ServingConfig.RuntimeName == "" {
		task.ServingConfig.RuntimeName = "rt25.1-py3.12-cuda"
	}

	return nil
}

// preCheckRuntime 适配运行时定义
func (s *servingTaskMgr) preCheckRuntime(ctx context.Context, task *api.ServingTaskPO) error {
	// TODO - 调用RTM的API接口校验, 等实现启动的时候再来处理
	_, _ = ctx, task // satisfy linter, reserved for future use
	return nil
}

// CreateServingTask 新建在线推理任务
//
// 该函数的主要逻辑如下：
// 1. 执行预校验步骤
//   - 检查模型的有效性。
//   - 检查部署模式的有效性。
//   - 检查资源的有效性。
//   - 检查运行时的有效性。
//
// 2. 调用数据库层插入任务 (包括serving_task表和inference_service表)
//
// 参数：
// - ctx context.Context：上下文，用于传递请求的上下文信息（如TraceID）。
// - task *api.ServingTaskPO：待新建的推理任务。
//
// 返回值：
//   - *types.UUID: 新建记录的ID
//   - error：如果操作成功，返回nil；如果发生错误，返回相应的错误
//     ErrValidation/ErrConflict/ErrInternal
func (s *servingTaskMgr) CreateServingTask(ctx context.Context, task *api.ServingTaskPO) (*types.UUID, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("create serving task: %+v", task)

	// 1. 执行预校验步骤
	err := s.validateAndComplete(ctx, task)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	// 2. 在事务中插入 serving_task 表和 inference_service 表
	err = executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 2.1 插入 serving_task 表
		if err := s.taskRepo.Add(ctx, tx, task); err != nil {
			return NewErrInternal(err)
		}
		logger.Infof("inserted serving task: %v", task.ID)

		// 2.2 创建对应的 inference_service 记录，主键使用 serving_task 的 ID
		service := &api.InferServicePO{
			BaseModel: types.BaseModel{
				ID: task.ID, // 直接使用 serving_task 的 ID 作为主键
			},
			Name:           task.Name,                         // 使用相同的名称
			InferServingID: task.ID,                           // 关联的推理服务ID
			ScopeType:      4,                                 // 4: 个人级别
			ScopeID:        fmt.Sprintf("%d", task.CreatorID), // 创建者ID作为范围ID
			State:          1,                                 // 1: 初始状态
			CreatorID:      task.CreatorID,                    // 创建者ID
			Description:    task.Description,                  // 描述信息
		}

		// 2.3 插入 inference_service 表
		if err := s.svcRepo.Add(ctx, tx, service); err != nil {
			return NewErrInternal(err)
		}
		logger.Infof("inserted inference service: %v", service.ID)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &task.ID, nil
}

// ListServingTask 查询推理任务列表，支持分页和多条件过滤，返回任务列表和总数
func (s *servingTaskMgr) ListServingTask(
	ctx context.Context,
	header *common.Header,
	params *api.ServingTaskQueryParams,
) ([]*ServingTaskListItem, int64, error) {
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, 0, NewErrInternalWithMessage("invalid header which is nil or contains nil object")
	}

	logger := trace.GetLogger(ctx)
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode && params.CreatorID != header.GetUser().Id {
		// 返回无权限
		return nil, 0, api.ErrPermissionDenied
	}
	// 1, 根据过滤条件从数据库获取列表
	_list, total, err := s.taskRepo.List(ctx, s.db, params)
	if err != nil {
		return nil, 0, NewErrInternal(err)
	}

	_len := len(_list)
	logger.Infow("query result from DB", "total", total, "return", _len)
	if _len == 0 {
		return nil, 0, nil
	}
	// 2, TODO - 获取当前页内所有的用户ID/组织ID/项目ID (扣除header已经提供的)
	// 3, TODO - 调用API获取对应的名字
	// 4, 构建对象并返回
	results := make([]*ServingTaskListItem, 0, _len)
	for _, st := range _list {
		item, err := servingTaskInfoToSchema(st)
		if err != nil {
			logger.Errorw("invalid ServingTaskInfo from DB", "object", st)
			continue
		}
		// FIXME - 为了演示，临时使用header中的名称做填充
		item.Creator = header.GetUser().Username
		item.Organization = header.GetContext().OrganizationName
		item.Project = header.GetContext().ProjectName
		results = append(results, item)
	}

	return results, total, nil
}

// GetServingTask 获取指定ID的推理任务详情
func (s *servingTaskMgr) GetServingTaskPO(
	ctx context.Context,
	header *common.Header,
	id types.UUID,
) (*api.ServingTaskPO, error) {
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, NewErrInternalWithMessage("invalid header which is nil or contains nil object")
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("get serving task: %v", id)
	// TODO： 后续实现缓存
	po, err := s.taskRepo.GetWithInstance(ctx, s.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("serving task", id.String())
		}

		return nil, NewErrInternal(err)
	}
	// 如果非管理员，需要检查属主
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode && po.CreatorID != header.GetUser().Id {
		// 返回无权限
		logger.Errorf("you are not allowed to get serving task owned by others, management mode: %v", mgmtMode)

		return nil, api.ErrPermissionDenied
	}

	return po, nil
}

// GetServingTask 获取指定ID的推理任务详情
func (s *servingTaskMgr) GetServingTask(
	ctx context.Context,
	header *common.Header,
	id types.UUID,
) (*ServingTask, error) {
	po, err := s.GetServingTaskPO(ctx, header, id)
	if err != nil {
		return nil, err
	}

	task, err := servingTaskToSchema(po)
	if err != nil {
		return nil, NewErrInternal(err)
	}

	if err = s.fillNames(ctx, header, []*ServingTask{task}); err != nil {
		return nil, NewErrInternal(err)
	}

	return task, nil
}

// fillNames 填充task中对应ID的名字(用户/组织/项目/队列)
func (s *servingTaskMgr) fillNames(ctx context.Context, header *common.Header, task []*ServingTask) error {
	_, _, _ = ctx, header, task // satisfy linter, reserved for future use
	return nil
}

// DeleteServingTask 删除指定ID的推理任务。
//
// 该函数的主要逻辑如下：
// 1. 在事务中执行以下步骤：
//   - 获取并锁定指定ID的任务记录。
//   - 检查任务状态是否允许删除（仅允许未部署或部署失败的任务被删除）。
//   - 删除与任务关联的资产记录。
//   - 删除任务本身。
//
// 2. 如果任务记录未找到，视为任务已被删除，直接返回成功（幂等性）。
// 3. 如果任务状态不允许删除，返回错误。
// 4. 如果在删除过程中发生任何错误，返回内部错误。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求的上下文信息（如TraceID）。
// - id types.UUID：要删除的推理任务的ID。
//
// 返回值：
// - error：如果操作成功，返回nil；如果发生错误，返回相应的错误(ErrInternal/ErrConflict)。
//
// 注意：
// - 该函数假设上下文中已经包含了TraceID，用于日志记录。
// - 该函数是幂等的，即多次调用删除同一个任务的结果相同。
func (s *servingTaskMgr) DeleteServingTask(ctx context.Context, id types.UUID) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("delete serving task: %v", id)

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 1. 获取并锁定任务
		task, err := s.taskRepo.GetForUpdate(ctx, tx, id)
		if err != nil {
			// 接口层已经做过预先检查, 如果记录未找到，说明任务已经被删除，这是一个成功的状态（幂等性）
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil // 视为成功，直接返回
			}

			return NewErrInternal(err)
		}

		// 2. 检查任务状态是否可删除
		taskState := api.ServingTaskState(task.State)
		if taskState != api.ServingTaskStateNotDeployed && taskState != api.ServingTaskStateDeployFailed {
			return NewErrNotDeletable("ServingTask", id.String(), taskState.String())
		}

		// 3. 删除关联的资产记录
		logger.Infof("delete associated service asset for serving task: %v", id)
		if err := s.svcRepo.DeleteByServingTask(ctx, tx, id); err != nil {
			return NewErrInternal(err)
		}

		// 4. 删除关联的实例记录（如果存在）
		logger.Infof("delete associated runtime instance for serving task: %v", id)

		if err := s.instanceRepo.DeleteByServingID(ctx, tx, id); err != nil {
			return NewErrInternal(err)
		}

		// 5. 删除任务本身
		if err := s.taskRepo.Delete(ctx, tx, task); err != nil {
			return NewErrInternal(err)
		}

		logger.Infof("deleted serving task: %v", id)

		return nil // 所有操作成功
	})
}

// DeleteScopedServingTask 批量删除指定范围(scopeType, scopeID)内的推理任务
func (s *servingTaskMgr) DeleteScopedServingTask(ctx context.Context, scopeType int32, scopeID string) error {
	_, _, _ = ctx, scopeType, scopeID // satisfy linter, reserved for future use
	return nil
}

// UpdateServingTask 更新指定ID的推理任务
//
// 该函数的主要逻辑如下：
// 1. 在事务前执行预校验
// 2. 在事务中执行以下步骤：
//   - 获取并锁定指定ID的任务记录。
//   - 检查任务状态是否允许更新（仅允许未部署或部署失败的任务）。
//   - 调用数据库层更新任务。
//
// 3. 如果任务记录未找到，视为任务已被删除，返回失败（404）。
// 4. 如果任务状态不允许，返回错误。
// 5. 如果在编辑过程中发生任何错误，返回内部错误。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求的上下文信息（如TraceID）。
// - id types.UUID：要编辑的推理任务的ID。
// - update *api.ServingTaskPO：要编辑的推理任务。
//
// 返回值：
//   - error：如果操作成功，返回nil；如果发生错误，返回相应的错误
//     ErrValidation/ErrConflict/ErrNotFound/ErrInternal
func (s *servingTaskMgr) UpdateServingTask(ctx context.Context, id types.UUID, update *api.ServingTaskPO) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("update serving task: %v", id)

	err := s.validateAndComplete(ctx, update)
	if err != nil {
		logger.Error(err)

		return err
	}

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 1. 获取并锁定任务
		task, err := s.taskRepo.GetForUpdate(ctx, tx, id)
		if err != nil {
			// 接口层已经做过预先检查, 如果记录未找到，说明任务已经被并发的客户端删除
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return api.ErrNotFound
			}

			return NewErrInternal(err)
		}

		// 2. 检查Epoch， 如果变化说明有并发的编辑操作
		if update.Epoch != task.Epoch {
			return NewErrEpochChanged("ServingTask", id.String(), task.Epoch)
		}

		update.Epoch++

		// 3. 检查任务状态是否可编辑
		taskState := api.ServingTaskState(task.State)
		if taskState != api.ServingTaskStateNotDeployed && taskState != api.ServingTaskStateDeployFailed {
			return NewErrNotUpdatable("ServingTask", id.String(), taskState.String())
		}

		// 4. 执行数据库更新
		if err := s.taskRepo.Update(ctx, tx, task); err != nil {
			// TODO - 检查唯一性约束错误
			return NewErrInternal(err)
		}

		logger.Infof("updated serving task: %v", id)

		return nil
	})
}

// ScaleServingTask 对指定ID的推理任务进行扩缩容
func (s *servingTaskMgr) ScaleServingTask(ctx context.Context, id types.UUID, scaleInfo *api.ServingScaleInfo) error {
	_, _, _ = ctx, id, scaleInfo // satisfy linter, reserved for future use
	return nil
}

// CancelScaleServingTask 取消指定ID推理任务的扩缩容操作
func (s *servingTaskMgr) CancelScaleServingTask(ctx context.Context, id types.UUID) error {
	_, _ = ctx, id // satisfy linter, reserved for future use
	return nil
}

// StartServingTask 启动指定ID的推理任务
func (s *servingTaskMgr) StartServingTask(ctx context.Context, id types.UUID) error {
	_, _ = ctx, id // satisfy linter, reserved for future use
	return nil
}

// StopServingTask 停止指定ID的推理任务
func (s *servingTaskMgr) StopServingTask(ctx context.Context, id types.UUID) error {
	_, _ = ctx, id // satisfy linter, reserved for future use
	return nil
}

// ReportScopedServingTaskByState 按状态统计指定范围(scopeType, scopeID)内的推理任务数量
func (s *servingTaskMgr) ReportScopedServingTaskByState(
	ctx context.Context,
	scopeType int32,
	scopeID string,
) (map[string]int64, error) {
	_, _, _ = ctx, scopeType, scopeID // satisfy linter, reserved for future use
	return nil, nil
}

// setInferServiceScope 根据作用域类型设置组织和项目信息
func (s *servingTaskMgr) setInferServiceScope(
	inferService *InferService,
	scopeType int32,
	scopeID string,
	task *api.ServingTaskPO,
) error {
	// 根据作用域类型设置组织和项目信息
	switch types.OwnerType(scopeType) {
	case types.OwnerTypeProject:
		// 项目范围：设置目标项目和其组织
		id, err := types.ParseUUID(scopeID)
		if err != nil {
			return NewErrValidation("scope_id", "invalid project ID format")
		}

		inferService.ProjectID = id
		inferService.OrganizationID = task.OrganizationID // 从原任务获取组织ID
	case types.OwnerTypeOrganization:
		// 组织范围：设置目标组织
		id, err := types.ParseUUID(scopeID)
		if err != nil {
			return NewErrValidation("scope_id", "invalid organization ID format")
		}

		inferService.OrganizationID = id
	case types.OwnerTypePlatform:
		// 平台范围：不设置特定组织或项目
	case types.OwnerTypeUser:
		// 个人范围：使用原任务的组织和项目
		inferService.OrganizationID = task.OrganizationID
		inferService.ProjectID = task.ProjectID
	default:
		return NewErrValidation("scope_type", "unsupported scope type")
	}

	return nil
}

// PublishServingTask 发布指定ID的推理任务为服务
func (s *servingTaskMgr) PublishServingTask(
	ctx context.Context,
	id types.UUID,
	publishParams map[string]interface{},
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("publish serving task: %v with params: %+v", id, publishParams)

	// 1. 参数验证
	name, ok := publishParams["name"].(string)
	if !ok || name == "" {
		return NewErrValidation("name", "service name is required")
	}

	scopeType, ok := publishParams["scope_type"].(int32)
	if !ok {
		return NewErrValidation("scope_type", "scope type is required")
	}

	scopeID, ok := publishParams["scope_id"].(string)
	if !ok || scopeID == "" {
		return NewErrValidation("scope_id", "scope ID is required")
	}

	// 2. 获取推理任务详情（带实例信息）
	task, err := s.taskRepo.GetWithInstance(ctx, s.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}

		return NewErrInternal(err)
	}

	// 3. 检查任务状态是否可发布
	taskState := api.ServingTaskState(task.State)
	if taskState != api.ServingTaskStateDeployed {
		return fmt.Errorf(
			"serving task must be in deployed state, current state: %s: %w",
			taskState.String(),
			api.ErrConflict,
		)
	}

	// 4. 检查是否有运行时实例信息
	if task.RuntimeInstance == nil {
		return fmt.Errorf("serving task must have runtime instance information: %w", api.ErrConflict)
	}

	// 5. 构建 InferService 对象
	inferService := &InferService{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		Name:           name,
		InferServingID: id,
		ScopeType:      types.OwnerType(scopeType),
		State:          int32(api.InferServiceStateOn),
		CreatorID:      task.CreatorID,
	}

	// 6. 根据作用域类型设置组织和项目信息
	if err := s.setInferServiceScope(inferService, scopeType, scopeID, task); err != nil {
		return err
	}

	// 7. 设置模型信息
	if task.ModelInfo != nil {
		inferService.ModelInfo = task.ModelInfo
	}

	// 8. 创建 InferService 服务发布
	// 这里需要使用 InferServiceUsecase，但是 servingTaskMgr 没有直接引用
	// 我们直接使用 svcRepo 创建记录
	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 8.1 创建数据库对象
		servicePO := &api.InferServicePO{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			Name:           name,
			InferServingID: id,
			ScopeType:      scopeType,
			ScopeID:        scopeID,
			State:          int32(api.InferServiceStateOn),
			CreatorID:      task.CreatorID,
		}

		// 8.2 添加描述信息
		if desc, ok := publishParams["description"].(string); ok {
			servicePO.Description = desc
		}

		// 8.3 直接插入数据库，依靠repo层检测约束冲突
		if err := s.svcRepo.Add(ctx, tx, servicePO); err != nil {
			// 检测repo层返回的约束冲突错误
			if errors.Is(err, repo.ErrConstraintViolation) {
				return NewErrConflict(
					"publishing failed due to constraint violation: task already published to this scope or service name already exists",
				)
			}

			return NewErrInternal(err)
		}

		logger.Infof("published serving task %v as service %v", id, servicePO.ID)

		return nil
	})
}

// CreateServingInstance 创建推理任务运行时实例记录（任务启动时调用）
// 该方法在推理任务实际启动后调用，记录运行时实例信息
func (s *servingTaskMgr) CreateServingInstance(
	ctx context.Context,
	servingID types.UUID,
	instance *api.ServingInstancePO,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("create serving instance for task: %v", servingID)

	// 设置实例的关联信息
	instance.InferServingID = servingID
	if instance.ID.IsEmpty() {
		instance.ID = types.NewUUID()
	}

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := s.instanceRepo.Add(ctx, tx, instance); err != nil {
			return NewErrInternal(err)
		}

		logger.Infof("created serving instance: %v", instance.ID)

		return nil
	})
}

// UpdateServingInstance 更新推理任务运行时实例信息（监控数据更新）
// 该方法用于更新实例的运行时状态、性能指标等动态信息
func (s *servingTaskMgr) UpdateServingInstance(
	ctx context.Context,
	servingID types.UUID,
	instance *api.ServingInstancePO,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("update serving instance for task: %v", servingID)

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 首先获取现有实例记录
		existingInstance, err := s.instanceRepo.GetByServingID(ctx, tx, servingID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return NewErrNotFound("serving instance", servingID.String())
			}

			return NewErrInternal(err)
		}

		// 更新实例信息
		instance.ID = existingInstance.ID
		instance.InferServingID = servingID

		if err := s.instanceRepo.Update(ctx, tx, instance); err != nil {
			return NewErrInternal(err)
		}

		logger.Infof("updated serving instance: %v", instance.ID)

		return nil
	})
}

// DeleteServingInstance 删除推理任务运行时实例记录（任务停止时调用）
// 该方法在推理任务停止时调用，清理运行时实例信息
func (s *servingTaskMgr) DeleteServingInstance(ctx context.Context, servingID types.UUID) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("delete serving instance for task: %v", servingID)

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := s.instanceRepo.DeleteByServingID(ctx, tx, servingID); err != nil {
			return NewErrInternal(err)
		}

		logger.Infof("deleted serving instance for task: %v", servingID)

		return nil
	})
}
