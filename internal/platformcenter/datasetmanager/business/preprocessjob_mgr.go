package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"

	"gorm.io/gorm"
)

// preprocessJobManager 预处理任务管理业务实现
type preprocessJobManager struct {
	db             *gorm.DB
	preprocessRepo repo.PreprocessJobRepoInterface
}

// NewPreprocessJobManager 创建预处理任务管理业务实例
func NewPreprocessJobManager(db *gorm.DB) PreprocessJobManager {
	return &preprocessJobManager{
		db:             db,
		preprocessRepo: repo.NewPreprocessJobRepository(),
	}
}

// CreatePreprocessJob 创建预处理任务
func (pm *preprocessJobManager) CreatePreprocessJob(
	ctx context.Context,
	req *api.PreprocessJob,
) (*JobCreationResult, error) {
	_, _ = ctx, req
	return nil, nil
}

// GetPreprocessJob 获取预处理任务详情
func (pm *preprocessJobManager) GetPreprocessJob(
	ctx context.Context,
	preprocessID types.UUID,
) (*api.PreprocessJob, error) {
	_, _ = ctx, preprocessID
	return nil, nil
}

// ListPreprocessJobs 获取预处理任务列表
func (pm *preprocessJobManager) ListPreprocessJobs(
	ctx context.Context,
	req *api.PreprocessJobQueryParams,
) ([]*PreprocessJobListItem, int64, error) {
	_, _ = ctx, req
	return nil, 0, nil
}

// BatchCancelPreprocess 批量取消预处理任务
func (pm *preprocessJobManager) BatchCancelPreprocess(
	ctx context.Context,
	ids []types.UUID,
) (*api.BatchOperationResult, error) {
	_, _, _ = ctx, ids, pm
	return nil, nil
}

// BatchDeletePreprocess 批量删除预处理任务
func (pm *preprocessJobManager) BatchDeletePreprocess(
	ctx context.Context,
	ids []types.UUID,
) (*api.BatchOperationResult, error) {
	_, _, _ = ctx, ids, pm
	return nil, nil
}

// CountPreprocessJobs 按数量统计scope内的预处理任务
func (pm *preprocessJobManager) CountPreprocessJobs(
	ctx context.Context,
	scopeType string,
	scopeID string,
) (map[string]int32, error) {
	_, _, _, _ = ctx, scopeType, scopeID, pm
	return map[string]int32{}, nil
}
