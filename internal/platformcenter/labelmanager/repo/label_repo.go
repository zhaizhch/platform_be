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

func (r *labelTaskRepo) Update(ctx context.Context, db *gorm.DB, task *labelapi.LabelTaskPO) error {
	// Build update fields dynamically
	updates := r.buildUpdateFields(task)

	// If no fields to update, return directly
	if len(updates) == 0 {
		return nil
	}

	// Use optimistic locking: only update if revision matches
	result := db.WithContext(ctx).
		Model(&labelapi.LabelTaskPO{}).
		Where("id = ? AND revision = ?", task.ID, task.Revision-1).
		Where("deleted_at IS NULL").
		Updates(updates)

	if result.Error != nil {
		return fmt.Errorf("failed to update label task: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("optimistic lock failed: task %s was modified by another transaction", task.ID)
	}
	return nil
}

// buildUpdateFields builds the update fields map for label task.
func (r *labelTaskRepo) buildUpdateFields(task *labelapi.LabelTaskPO) map[string]interface{} {
	updates := make(map[string]interface{})

	// Basic fields
	r.addBasicFieldsToUpdate(updates, task)

	// Relation fields
	r.addRelationFieldsToUpdate(updates, task)

	// Config fields
	r.addConfigFieldsToUpdate(updates, task)

	// Version and status fields
	r.addVersionAndStatusFieldsToUpdate(updates, task)

	// Statistics fields
	r.addStatisticsFieldsToUpdate(updates, task)

	// Error fields
	r.addErrorFieldsToUpdate(updates, task)

	// Resource fields
	r.addResourceFieldsToUpdate(updates, task)

	// Timestamp fields
	r.addTimestampFieldsToUpdate(updates, task)

	return updates
}

// addBasicFieldsToUpdate adds basic fields to update map.
func (r *labelTaskRepo) addBasicFieldsToUpdate(updates map[string]interface{}, task *labelapi.LabelTaskPO) {
	if task.Name != "" {
		updates["name"] = task.Name
	}
	if task.Description != "" {
		updates["description"] = task.Description
	}
	if task.LabelMode != "" {
		updates["label_mode"] = task.LabelMode
	}
}

// addRelationFieldsToUpdate adds relation fields to update map.
func (r *labelTaskRepo) addRelationFieldsToUpdate(updates map[string]interface{}, task *labelapi.LabelTaskPO) {
	if task.DatasetID != (types.UUID{}) {
		updates["dataset_id"] = task.DatasetID
	}
	if task.DatasetVersionID != (types.UUID{}) {
		updates["dataset_version_id"] = task.DatasetVersionID
	}
	if task.ServingTaskID != (types.UUID{}) {
		updates["serving_task_id"] = task.ServingTaskID
	}
}

// addConfigFieldsToUpdate adds config fields to update map.
func (r *labelTaskRepo) addConfigFieldsToUpdate(updates map[string]interface{}, task *labelapi.LabelTaskPO) {
	// LabelServiceConfig (JSONB)
	if task.LabelServiceConfig.LSInternalID != 0 || task.LabelServiceConfig.EndpointURL != "" {
		updates["label_service_config"] = task.LabelServiceConfig
	}
	// ProcessContext (JSONB)
	if task.ProcessContext != nil {
		updates["process_context"] = task.ProcessContext
	}
	// ComputeQuota (JSONB)
	if task.ComputeQuota.MachineModel != "" || task.ComputeQuota.AcceleratorCount != 0 {
		updates["compute_quota_config"] = task.ComputeQuota
	}
}

// addVersionAndStatusFieldsToUpdate adds version and status fields to update map.
func (r *labelTaskRepo) addVersionAndStatusFieldsToUpdate(updates map[string]interface{}, task *labelapi.LabelTaskPO) {
	if task.Status != 0 {
		updates["status"] = task.Status
	}
	if task.AgentHeartbeatAt != nil && !task.AgentHeartbeatAt.IsZero() {
		updates["agent_heartbeat_at"] = task.AgentHeartbeatAt
	}
	// Revision always update for optimistic locking
	updates["revision"] = task.Revision
}

// addStatisticsFieldsToUpdate adds statistics fields to update map.
func (r *labelTaskRepo) addStatisticsFieldsToUpdate(updates map[string]interface{}, task *labelapi.LabelTaskPO) {
	// Always update statistics if they are set (including 0)
	updates["total_data_count"] = task.TotalDataCount
	updates["labeled_data_count"] = task.LabeledDataCount
}

// addErrorFieldsToUpdate adds error fields to update map.
func (r *labelTaskRepo) addErrorFieldsToUpdate(updates map[string]interface{}, task *labelapi.LabelTaskPO) {
	if task.ErrorMessage != "" {
		updates["error_message"] = task.ErrorMessage
	}
	if task.ErrorStep != "" {
		updates["error_step"] = task.ErrorStep
	}
}

// addResourceFieldsToUpdate adds resource fields to update map.
func (r *labelTaskRepo) addResourceFieldsToUpdate(updates map[string]interface{}, task *labelapi.LabelTaskPO) {
	if task.UserID != 0 {
		updates["user_id"] = task.UserID
	}
	if task.ProjectID != (types.UUID{}) {
		updates["project_id"] = task.ProjectID
	}
	if task.OrganizationID != (types.UUID{}) {
		updates["organization_id"] = task.OrganizationID
	}
	if task.QueueID != (types.UUID{}) {
		updates["queue_id"] = task.QueueID
	}
	if task.EphemeralStorageLimitGiB != 0 {
		updates["ephemeral_storage_limit_gib"] = task.EphemeralStorageLimitGiB
	}
}

// addTimestampFieldsToUpdate adds timestamp fields to update map.
func (r *labelTaskRepo) addTimestampFieldsToUpdate(updates map[string]interface{}, task *labelapi.LabelTaskPO) {
	if task.StartedAt != nil && !task.StartedAt.IsZero() {
		updates["started_at"] = task.StartedAt
	}
	if task.StoppedAt != nil && !task.StoppedAt.IsZero() {
		updates["stopped_at"] = task.StoppedAt
	}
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

// GetTaskBasicInfo retrieves only essential fields for validation.
// Returns *LabelTaskPO but only populates basic fields needed for state checks.
func (r *labelTaskRepo) GetTaskBasicInfo(
	ctx context.Context,
	db *gorm.DB,
	id types.UUID,
) (*labelapi.LabelTaskPO, error) {
	var task labelapi.LabelTaskPO
	if err := db.WithContext(ctx).
		Select("id", "status", "user_id", "project_id", "organization_id", "serving_task_id", "started_at", "revision").
		Where("id = ?", id).
		First(&task).Error; err != nil {
		return nil, err // 直接返回原始错误，包括 gorm.ErrRecordNotFound
	}
	return &task, nil
}
