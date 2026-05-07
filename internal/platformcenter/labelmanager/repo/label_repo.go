package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	labelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"

	"gorm.io/gorm"
)

// Create inserts a new label task record into the database.
func (r *labelTaskRepo) Create(ctx context.Context, db *gorm.DB, task *labelapi.LabelTaskPO) error {
	return db.WithContext(ctx).Create(task).Error
}

func (r *labelTaskRepo) Update(_ context.Context, _ *gorm.DB, _ *labelapi.LabelTaskPO) error {
	return nil
}

func (r *labelTaskRepo) Delete(_ context.Context, _ *gorm.DB, _ types.UUID) error {
	return nil
}

// Get retrieves a label task by its ID.
func (r *labelTaskRepo) Get(ctx context.Context, db *gorm.DB, id types.UUID) (*labelapi.LabelTaskPO, error) {
	var task labelapi.LabelTaskPO
	if err := db.WithContext(ctx).Where("id = ?", id).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("label task not found: %w", err)
		}
		return nil, fmt.Errorf("failed to get label task by id %s: %w", id.String(), err)
	}

	return &task, nil
}

// List queries label tasks with filter conditions and pagination.
func (r *labelTaskRepo) List(
	ctx context.Context,
	db *gorm.DB,
	params *labelapi.LabelTaskQueryParams,
) ([]*labelapi.LabelTaskPO, int64, error) {
	// Build base query
	query := db.WithContext(ctx).Model(&labelapi.LabelTaskPO{})

	// Apply filters
	if len(params.ProjectIDs) > 0 {
		query = query.Where("project_id IN ?", params.ProjectIDs)
	}

	if !params.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", params.OrganizationID)
	}

	if !params.DatasetID.IsEmpty() {
		query = query.Where("dataset_id = ?", params.DatasetID)
	}

	if !params.DatasetVersionID.IsEmpty() {
		query = query.Where("dataset_version_id = ?", params.DatasetVersionID)
	}

	if len(params.QueueNames) > 0 {
		queueSubQuery := db.Model(&struct {
			ID types.UUID `gorm:"column:id"`
		}{}).
			Table("queues").
			Select("id").
			Where("name IN ?", params.QueueNames)
		query = query.Where("queue_id IN (?)", queueSubQuery)
	}

	if params.UserID != 0 {
		query = query.Where("user_id = ?", params.UserID)
	}

	if params.Name != "" {
		query = query.Where("name LIKE ?", "%"+params.Name+"%")
	}

	if len(params.LabelModes) > 0 {
		query = query.Where("label_mode IN ?", params.LabelModes)
	}

	if len(params.Priorities) > 0 {
		var priorityConditions []string
		var priorityValues []interface{}
		for _, priority := range params.Priorities {
			priorityConditions = append(priorityConditions, "compute_quota_config->>'priority' = ?")
			priorityValues = append(priorityValues, priority)
		}
		if len(priorityConditions) > 0 {
			query = query.Where(fmt.Sprintf("(%s)", strings.Join(priorityConditions, " OR ")), priorityValues...)
		}
	}

	if len(params.Statuses) > 0 {
		query = query.Where("status IN ?", params.Statuses)
	}

	// Count total records
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count label tasks: %w", err)
	}

	// Apply pagination
	offset := params.Offset()
	limit := params.LimitOrDefault(20)
	query = query.Offset(offset).Limit(limit)

	// Apply sorting
	sortField := params.SortOrDefault("created_at")
	orderDir := params.OrderOrDefault("desc")
	query = query.Order(fmt.Sprintf("%s %s", sortField, orderDir))

	// Execute query
	var tasks []*labelapi.LabelTaskPO
	if err := query.Find(&tasks).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list label tasks: %w", err)
	}

	return tasks, total, nil
}
