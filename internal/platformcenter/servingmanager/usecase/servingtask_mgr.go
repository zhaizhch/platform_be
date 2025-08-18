package usecase

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/repo"

	"gorm.io/gorm"
)

// ServingTaskMgr 服务服务
type servingTaskMgr struct {
	db       *gorm.DB                       //需要保留数据库对象，用于开启复杂事务
	taskRepo repo.ServingTaskRepoInterface  //在线推理任务管理的数据库访问层
	svcRepo  repo.InferServiceRepoInterface //已发布的推理服务管理的数据库访问层
}

// NewServingTaskMgr 创建在线推理任务管理器
func NewServingTaskMgr(db *gorm.DB) *servingTaskMgr {
	return &servingTaskMgr{
		db:       db,
		taskRepo: repo.NewServingTaskRepo(),
		svcRepo:  repo.NewInferServiceRepo(),
	}
}

// executeInTx 是一个事务辅助函数，负责处理事务的开始、提交和回滚。
// 它接收一个业务逻辑函数作为参数，该函数会在事务内执行。
// 这种模式将事务管理的模板代码与具体的业务逻辑完全分离。
func (s *servingTaskMgr) executeInTx(ctx context.Context, fn func(tx *gorm.DB) error) (err error) {
	tx := s.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return fmt.Errorf("failed to begin transaction: %w", tx.Error)
	}

	defer func() {
		if p := recover(); p != nil {
			// 如果发生 panic，回滚事务并重新 panic
			tx.Rollback()
			panic(p)
		} else if err != nil {
			// 如果业务逻辑返回错误，回滚事务
			tx.Rollback()
		} else {
			// 如果一切正常，提交事务
			err = tx.Commit().Error
			if err != nil {
				err = fmt.Errorf("failed to commit transaction: %w", err)
			}
		}
	}()

	// 执行传入的业务逻辑
	err = fn(tx)
	return err
}

// CreateServingTask 新建在线推理任务
func (s *servingTaskMgr) CreateServingTask(ctx context.Context, task *ServingTask) (id types.UUID, err error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("create serving task: %v", task)
	return types.NewUUID(), nil
}

// ListServingTask 查询推理任务列表，支持分页和多条件过滤，返回任务列表和总数
func (s *servingTaskMgr) ListServingTask(ctx context.Context, params *api.ServingTaskQueryParams) ([]*ServingTask, int, error) {
	return []*ServingTask{}, 0, nil
}

// GetServingTask 获取指定ID的推理任务详情
func (s *servingTaskMgr) GetServingTask(ctx context.Context, id types.UUID) (*ServingTask, error) {
	// TODO： 后续实现缓存
	po, err := s.taskRepo.Get(ctx, s.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("serving task", id.String())
		}

		return nil, NewErrInternal(err)
	}
	return &ServingTask{ServingTaskPO: *po}, nil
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
	return s.executeInTx(ctx, func(tx *gorm.DB) error {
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
		taskState := ServingTaskState(task.State)
		if taskState != ServingTaskStateNotDeployed && taskState != ServingTaskStateDeployFailed {
			return NewErrNotDeletable("ServingTask", id.String(), taskState.String())
		}

		// 3. 删除关联的资产记录
		logger.Infof("delete associated service asset for serving task: %v", id)
		if err := s.svcRepo.DeleteByServingTask(ctx, tx, id); err != nil {
			return NewErrInternal(err)
		}

		// 4. 删除任务本身
		if err := s.taskRepo.Delete(ctx, tx, task); err != nil {
			return NewErrInternal(err)
		}
		logger.Infof("deleted serving task: %v", id)
		return nil // 所有操作成功
	})
}

// DeleteScopedServingTask 批量删除指定范围(scopeType, scopeID)内的推理任务
func (s *servingTaskMgr) DeleteScopedServingTask(ctx context.Context, scopeType int, scopeID string) error {
	return nil
}

// UpdateServingTask 更新指定ID的推理任务
func (s *servingTaskMgr) UpdateServingTask(ctx context.Context, id types.UUID, update *ServingTask) error {
	return nil
}

// ScaleServingTask 对指定ID的推理任务进行扩缩容
func (s *servingTaskMgr) ScaleServingTask(ctx context.Context, id types.UUID, scaleInfo *ServingScaleInfo) error {
	return nil
}

// CancelScaleServingTask 取消指定ID推理任务的扩缩容操作
func (s *servingTaskMgr) CancelScaleServingTask(ctx context.Context, id types.UUID) error {
	return nil
}

// StartServingTask 启动指定ID的推理任务
func (s *servingTaskMgr) StartServingTask(ctx context.Context, id types.UUID) error {
	return nil
}

// StopServingTask 停止指定ID的推理任务
func (s *servingTaskMgr) StopServingTask(ctx context.Context, id types.UUID) error {
	return nil
}

// ReportScopedServingTaskByState 按状态统计指定范围(scopeType, scopeID)内的推理任务数量
func (s *servingTaskMgr) ReportScopedServingTaskByState(ctx context.Context, scopeType int, scopeID string) (map[string]int, error) {
	return nil, nil
}

// PublishServingTask 发布指定ID的推理任务为服务
func (s *servingTaskMgr) PublishServingTask(ctx context.Context, id types.UUID, publishParams map[string]interface{}) error {
	return nil
}
