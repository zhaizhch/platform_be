package dbmodel

import (
	"strings"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"gorm.io/gorm"
)

// ListQuotaDetailByOwner list quota item and rel quota owner binding by owner_id and owner_type
func (q *quotaAccessor) ListQuotaDetailByOwner(tx *gorm.DB,
	params *QuotaQueryParams,
) (items api.QuotaDetailList, err error) {
	var conditions []string
	var args []interface{}
	if params.EntityType != "" {
		conditions = append(conditions, "b.owner_type = ?")
		args = append(args, params.EntityType)
	}
	if !params.EntityID.IsEmpty() {
		conditions = append(conditions, "b.owner_id = ?")
		args = append(args, params.EntityID)
	}
	if !params.QuotaID.IsEmpty() {
		conditions = append(conditions, "b.quota_id = ?")
		args = append(args, params.QuotaID)
	}
	if params.Priority != "" {
		conditions = append(conditions, "q.priority = ?")
		args = append(args, params.Priority)
	}
	if params.MachineModel != "" {
		conditions = append(conditions, "q.machine_model = ?")
		args = append(args, params.MachineModel)
	}
	sql := "JOIN quota_computing_item q ON b.quota_id = q.quota_id AND b.deleted_at is NULL AND q.deleted_at is NULL"
	if len(conditions) > 0 {
		sql += " AND " + strings.Join(conditions, " AND ")
	}
	err = tx.Table("quota_owner_binding b").Select("q.id as id, "+
		"q.machine_model as machine_model, "+
		"q.accelerator_count as accelerator_count,"+
		"q.cpu_cores as cpu_cores,"+
		"q.host_mem_mib as host_mem_mib,"+
		"q.priority as priority,"+
		"q.quota_id as quota_id,"+
		"b.organization_id as organization_id,"+
		"b.project_id as project_id,"+
		"b.owner_type as owner_type,"+
		"b.owner_id as owner_id").Joins(sql, args...).Find(&items).Error
	return items, err
}

// SumQuotaDetail sum quota item by owner_id and owner_type
// It aggregates the quota items based on priority and machine model, returning the total counts for each
func (q *quotaAccessor) SumQuotaDetail(
	db *gorm.DB,
	params *QuotaQueryParams,
) (items api.ComputingQuotaItemList, err error) {
	var conditions []string
	args := []interface{}{}

	if params.EntityType != "" {
		conditions = append(conditions, " b.owner_type = ?")
		args = append(args, params.EntityType)
	}

	if !params.EntityID.IsEmpty() {
		conditions = append(conditions, " b.owner_id = ?")
		args = append(args, params.EntityID)
	}

	if !params.QuotaID.IsEmpty() {
		conditions = append(conditions, " b.quota_id = ?")
		args = append(args, params.QuotaID)
	}

	if !params.OrganizationID.IsEmpty() {
		conditions = append(conditions, " b.organization_id = ?")
		args = append(args, params.OrganizationID)
	}
	if !params.ProjectID.IsEmpty() {
		conditions = append(conditions, " b.project_id = ?")
		args = append(args, params.ProjectID)
	}

	if params.Priority != "" {
		conditions = append(conditions, " t.priority = ?")
		args = append(args, params.Priority)
	}
	sql := "JOIN quota_computing_item t ON b.quota_id = t.quota_id AND t.deleted_at is NULL"
	if len(conditions) > 0 {
		sql += " AND " + strings.Join(conditions, " AND ")
	}
	err = db.Table("quota_owner_binding b").
		Select("t.priority, "+
			"t.machine_model, "+
			"SUM(t.accelerator_count)      AS accelerator_count, "+
			"SUM(t.cpu_cores)              AS cpu_cores, "+
			"SUM(t.host_mem_mib)           AS host_mem_mib ").
		Joins(sql, args...).
		Group("t.priority").Group("t.machine_model").
		Find(&items).Error
	return items, err
}
