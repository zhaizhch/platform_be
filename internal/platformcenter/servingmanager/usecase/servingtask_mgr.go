package usecase

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ServingTaskMgr 服务服务
type servingTaskMgr struct {
	db *gorm.DB //需要保留数据库对象，用于开启复杂事务
}

// NewServingTaskMgr 创建在线推理任务管理器
func NewServingTaskMgr(db *gorm.DB) *servingTaskMgr {
	return &servingTaskMgr{db: db}
}

// CreateServingTask 新建在线推理任务
func (s *servingTaskMgr) CreateServingTask(ctx context.Context, task *ServingTask) (id types.UUID, err error) {
	zap.S().Infoln("Create ServingTask")
	return types.NewUUID(), nil
}

// ListServingTask 查询推理任务列表，支持分页和多条件过滤，返回任务列表和总数
func (s *servingTaskMgr) ListServingTask(ctx context.Context, params *api.ServingTaskQueryParams) ([]*ServingTask, int, error) {
	return []*ServingTask{}, 0, nil
}

// GetServingTask 获取指定ID的推理任务详情
func (s *servingTaskMgr) GetServingTask(ctx context.Context, id types.UUID) (*ServingTask, error) {
	return nil, nil
}

// DeleteServingTask 删除指定ID的推理任务
func (s *servingTaskMgr) DeleteServingTask(ctx context.Context, id types.UUID) error {
	return nil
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
