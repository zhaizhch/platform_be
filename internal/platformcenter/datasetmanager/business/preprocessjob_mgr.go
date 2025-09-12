package business

import (
	"context"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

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
	header *common.Header,
	preprocessID types.UUID,
) (*PreprocessJobWithNames, error) {
	logger := trace.GetLogger(ctx)
	// 从数据库中获取预处理任务详情
	preprocessJob, err := pm.preprocessRepo.GetByID(ctx, pm.db, preprocessID)
	if err != nil {
		return nil, err
	}

	// 如果非管理员，需要检查属主
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode && preprocessJob.CreatorID != header.GetUser().Id {
		// 返回无权限
		logger.Errorf("you are not allowed to get preprocess job owned by others, management mode: %v", mgmtMode)

		return nil, api2.ErrPermissionDenied
	}

	// TODO: wy 获取对应的名称，并替换
	result := &PreprocessJobWithNames{
		PreprocessJob:     preprocessJob,
		CreatorName:       "real_creator_name",
		OrganizationName:  "real_organization_name",
		ProjectName:       "real_project_name",
		DatasetName:       "real_dataset_name",
		VersionName:       "real_version_name",
		TargetVersionName: "real_target_version_name",
	}

	return result, nil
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
