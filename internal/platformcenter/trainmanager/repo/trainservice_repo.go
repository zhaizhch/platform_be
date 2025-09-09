package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"gorm.io/gorm"
)

// TrainServiceRepo 实现 TrainServiceRepoInterface 接口
type TrainServiceRepo struct{}

// NewTrainServiceRepo 创建 TrainServiceRepo 实例
func NewTrainServiceRepo() TrainServiceRepoInterface {
	return &TrainServiceRepo{}
}

// Add 新增一条训练微调任务记录。
func (r *TrainServiceRepo) Add(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	return tx.WithContext(ctx).Create(task).Error
}

// Delete 删除一条训练微调任务记录。
func (r *TrainServiceRepo) Delete(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	result := tx.WithContext(ctx).Where("version = ?", task.Version-1).Delete(task)
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// Update 更新一条训练微调任务记录。
func (r *TrainServiceRepo) Update(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	result := tx.WithContext(ctx).Where("version = ?", task.Version-1).Updates(task)
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// Get 根据主键ID查询任务。
func (r *TrainServiceRepo) Get(
	ctx context.Context,
	tx *gorm.DB,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	var task entity.TrainDetailEntity
	if err := tx.WithContext(ctx).Where("train_id = ?", trainID).First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

// List 按过滤条件、分页与排序查询任务列表。
func (r *TrainServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	param *common.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	var tasks []*entity.TrainDetailEntity
	var total int64

	query := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{})

	// 应用过滤条件
	query = r.applyFilters(query, param)

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 应用分页
	if param.BaseQueryParams.PageSize > 0 && param.BaseQueryParams.Page > 0 {
		query = query.Limit(int(param.BaseQueryParams.Paging.PageSize)).
			Offset(int((param.BaseQueryParams.Paging.Page - 1) * param.BaseQueryParams.Paging.PageSize))
	}

	// 应用排序
	if param.BaseQueryParams.Sort != "" {
		order := param.BaseQueryParams.Sort
		if param.BaseQueryParams.Order != "" {
			order += " " + param.BaseQueryParams.Order
		}
		query = query.Order(order)
	} else {
		// 默认排序
		query = query.Order("created_at DESC")
	}

	// 执行查询
	if err := query.Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

// Count 按过滤条件查询训练微调任务的数量。
func (r *TrainServiceRepo) Count(
	ctx context.Context,
	tx *gorm.DB,
	param *common.TrainServiceQueryParams,
) (int64, error) {
	var count int64

	query := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{})

	// 应用过滤条件
	query = r.applyFilters(query, param)

	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}

	return count, nil
}

// applyFilters 应用查询过滤条件
func (r *TrainServiceRepo) applyFilters(query *gorm.DB, param *common.TrainServiceQueryParams) *gorm.DB {
	// 应用过滤条件
	query = query.Where("job_type = ?", param.JobType)
	if param.FineTuneType != "" {
		query = query.Where("fine_tune_type = ?", param.FineTuneType)
	}
	if param.FineTuneParameterStrategy != "" {
		query = query.Where("fine_tune_parameter_strategy = ?", param.FineTuneParameterStrategy)
	}
	if param.TrainFramework != "" {
		query = query.Where("train_framework = ?", param.TrainFramework)
	}
	if !param.QueueID.IsEmpty() {
		// queue_id 存储在 runtime_config JSON 字段中，需要使用 JSON 查询
		query = query.Where("JSON_EXTRACT(runtime_config, '$.queue_id') = ?", param.QueueID)
	}
	if param.Priority != "" {
		query = query.Where("JSON_EXTRACT(runtime_config, '$.priority') = ?", param.QueueID)
	}

	// Name模糊查询
	if param.BaseQueryParams.Name != "" {
		query = query.Where("name LIKE ?", "%"+param.BaseQueryParams.Name+"%")
	}

	// States组合查询
	if len(param.BaseQueryParams.States) > 0 {
		query = query.Where("train_status IN ?", param.BaseQueryParams.States)
	}

	return query
}
