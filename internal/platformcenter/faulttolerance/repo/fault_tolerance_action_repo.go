// Package repo implements persistence for fault tolerance module.
package repo

import (
	"context"
	"errors"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/model"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// FaultToleranceActionQueryParams defines filters for listing actions.
type FaultToleranceActionQueryParams struct {
	JobID string

	NodeName string
	Statuses []model.FaultToleranceActionStatus

	// FaultType / FaultLevel 来自关联表 node_fault_records；非 nil 时 List 会 INNER JOIN nfr 再过滤。
	FaultType  *string
	FaultLevel *string

	// AlertTimestampStart / AlertTimestampEnd 按关联 node_fault_records.alert_timestamp（纳秒）闭区间过滤，0 表示不限。
	AlertTimestampStart int64
	AlertTimestampEnd   int64

	// Paging
	Page     int32
	PageSize int32

	// WithTotal indicates whether to return total count.
	WithTotal bool

	// WithFaultRecordSnapshot 为 true 时 List 会 LEFT JOIN node_fault_records，并在一次查询中填充
	// FaultToleranceAction 的 RecordFaultType / RecordFaultLevel 等快照字段。
	WithFaultRecordSnapshot bool
}

// FaultToleranceActionRepoInterface defines persistence for fault tolerance actions.
type FaultToleranceActionRepoInterface interface {
	Create(ctx context.Context, action *model.FaultToleranceAction) error
	UpdateByID(ctx context.Context, id types.UUID, fields map[string]interface{}) (int64, error)

	// FindLatestByRecordAndPod 返回该故障记录下针对某 Pod 名称的最新一条动作（按 created_at 降序），无则 (nil, nil)。
	FindLatestByRecordAndPod(
		ctx context.Context,
		recordID types.UUID,
		podName string,
	) (*model.FaultToleranceAction, error)

	// ListByRecordID 返回某条 node 故障记录下全部动作行（按 created_at 升序）。
	ListByRecordID(ctx context.Context, recordID types.UUID) ([]model.FaultToleranceAction, error)

	// List returns actions for a job with filters/pagination.
	List(ctx context.Context, q *FaultToleranceActionQueryParams) ([]model.FaultToleranceAction, int64, error)

	// CountDistinctRecordIDsForJob returns COUNT(DISTINCT record_id) for rows with the given job_id.
	// When excludeRecordID is non-nil, rows with that record_id are excluded (so the current fault record
	// does not consume the retry budget while it is still being processed).
	CountDistinctRecordIDsForJob(ctx context.Context, jobID string, excludeRecordID *types.UUID) (int64, error)
}

// FaultToleranceActionRepo implements FaultToleranceActionRepoInterface using GORM.
type FaultToleranceActionRepo struct {
	db *gorm.DB
}

// NewFaultToleranceActionRepo constructs a FaultToleranceActionRepo.
func NewFaultToleranceActionRepo(db *gorm.DB) *FaultToleranceActionRepo {
	return &FaultToleranceActionRepo{db: db}
}

func (r *FaultToleranceActionRepo) modelQuery(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Model(&model.FaultToleranceAction{})
}

// Create inserts a new fault tolerance action row.
func (r *FaultToleranceActionRepo) Create(ctx context.Context, action *model.FaultToleranceAction) error {
	if err := r.db.WithContext(ctx).Create(action).Error; err != nil {
		zap.S().Errorf("FaultToleranceActionRepo.Create: insert failed: %v", err)
		return err
	}
	return nil
}

// UpdateByID updates columns for the action row identified by id.
func (r *FaultToleranceActionRepo) UpdateByID(
	ctx context.Context,
	id types.UUID,
	fields map[string]interface{},
) (int64, error) {
	if len(fields) == 0 {
		return 0, nil
	}
	res := r.modelQuery(ctx).Where("id = ?", id).Updates(fields)
	if res.Error != nil {
		zap.S().Errorf("FaultToleranceActionRepo.UpdateByID: update failed: %v", res.Error)
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// FindLatestByRecordAndPod returns the newest action for the given record and pod name.
func (r *FaultToleranceActionRepo) FindLatestByRecordAndPod(
	ctx context.Context,
	recordID types.UUID,
	podName string,
) (*model.FaultToleranceAction, error) {
	var out model.FaultToleranceAction
	err := r.modelQuery(ctx).
		Where("record_id = ? AND pod_name = ?", recordID, podName).
		Order("created_at DESC").
		Limit(1).
		Take(&out).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		zap.S().Errorf("FaultToleranceActionRepo.FindLatestByRecordAndPod: query failed: %v", err)
		return nil, err
	}
	return &out, nil
}

// ListByRecordID returns all fault tolerance actions for a node fault record.
func (r *FaultToleranceActionRepo) ListByRecordID(
	ctx context.Context,
	recordID types.UUID,
) ([]model.FaultToleranceAction, error) {
	var out []model.FaultToleranceAction
	if err := r.modelQuery(ctx).
		Where("record_id = ?", recordID).
		Order("created_at ASC").
		Find(&out).Error; err != nil {
		zap.S().Errorf("FaultToleranceActionRepo.ListByRecordID: query failed: %v", err)
		return nil, err
	}
	return out, nil
}

const (
	ftActionTable     = "fault_tolerance_actions"
	joinNodeFaultBase = `node_fault_records AS nfr ON nfr.id = ` + ftActionTable + `.record_id AND nfr.deleted_at IS NULL`
)

func (r *FaultToleranceActionRepo) applyFilters(q *gorm.DB, p *FaultToleranceActionQueryParams) *gorm.DB {
	if p == nil {
		return q
	}
	filterByRecord := p.FaultType != nil || p.FaultLevel != nil
	filterByAlert := p.AlertTimestampStart != 0 || p.AlertTimestampEnd != 0
	switch {
	case filterByRecord || filterByAlert:
		q = q.Joins(`INNER JOIN ` + joinNodeFaultBase)
	case p.WithFaultRecordSnapshot:
		q = q.Joins(`LEFT JOIN ` + joinNodeFaultBase)
	}
	if p.JobID != "" {
		q = q.Where(ftActionTable+".job_id = ?", p.JobID)
	}
	if p.NodeName != "" {
		q = q.Where(ftActionTable+".node_name = ?", p.NodeName)
	}
	if len(p.Statuses) > 0 {
		q = q.Where(ftActionTable+".status IN ?", p.Statuses)
	}
	if p.AlertTimestampStart != 0 {
		q = q.Where("nfr.alert_timestamp >= ?", p.AlertTimestampStart)
	}
	if p.AlertTimestampEnd != 0 {
		q = q.Where("nfr.alert_timestamp <= ?", p.AlertTimestampEnd)
	}
	if p.FaultType != nil {
		q = q.Where("nfr.fault_type = ?", *p.FaultType)
	}
	if p.FaultLevel != nil {
		q = q.Where("nfr.fault_level = ?", *p.FaultLevel)
	}
	return q
}

// faultActionListRow 用于联表扫描：嵌入 action 行，关联表字段用别名避免与 action 列冲突。
type faultActionListRow struct {
	model.FaultToleranceAction
	SnapshotFaultType        string `gorm:"column:record_fault_type"`
	SnapshotFaultLevel       string `gorm:"column:record_fault_level"`
	SnapshotDetailMessage    string `gorm:"column:record_detail_message"`
	SnapshotRemediationScope string `gorm:"column:record_remediation_scope"`
	SnapshotAlertTimestamp   int64  `gorm:"column:record_alert_timestamp"`
}

// List queries fault tolerance actions matching the given params.
func (r *FaultToleranceActionRepo) List(
	ctx context.Context,
	p *FaultToleranceActionQueryParams,
) ([]model.FaultToleranceAction, int64, error) {
	base := r.applyFilters(r.modelQuery(ctx), p)

	var total int64
	if p != nil && p.WithTotal {
		if err := base.Count(&total).Error; err != nil {
			zap.S().Errorf("FaultToleranceActionRepo.List: count failed: %v", err)
			return nil, 0, err
		}
	}

	var qp QueryParams
	if p != nil {
		qp.Page = p.Page
		qp.PageSize = p.PageSize
	}
	limit, offset := resolveLimitOffset(&qp)
	if limit <= 0 {
		limit = 20
	}
	query := base.Order(ftActionTable + ".created_at DESC").Limit(limit).Offset(offset)

	needSnapshot := p != nil && p.WithFaultRecordSnapshot
	if needSnapshot {
		query = query.Select(
			ftActionTable+".*",
			"nfr.fault_type AS record_fault_type",
			"nfr.fault_level AS record_fault_level",
			"nfr.detail_message AS record_detail_message",
			"nfr.remediation_scope AS record_remediation_scope",
			"nfr.alert_timestamp AS record_alert_timestamp",
		)
		var rows []faultActionListRow
		if err := query.Find(&rows).Error; err != nil {
			zap.S().Errorf("FaultToleranceActionRepo.List: query failed: %v", err)
			return nil, 0, err
		}
		out := make([]model.FaultToleranceAction, len(rows))
		for i := range rows {
			out[i] = rows[i].FaultToleranceAction
			out[i].RecordFaultType = rows[i].SnapshotFaultType
			out[i].RecordFaultLevel = rows[i].SnapshotFaultLevel
			out[i].RecordDetailMessage = rows[i].SnapshotDetailMessage
			out[i].RecordRemediationScope = rows[i].SnapshotRemediationScope
			out[i].RecordAlertTimestamp = rows[i].SnapshotAlertTimestamp
		}
		return out, total, nil
	}

	var out []model.FaultToleranceAction
	if err := query.Find(&out).Error; err != nil {
		zap.S().Errorf("FaultToleranceActionRepo.List: query failed: %v", err)
		return nil, 0, err
	}
	return out, total, nil
}

// CountDistinctRecordIDsForJob implements FaultToleranceActionRepoInterface.
func (r *FaultToleranceActionRepo) CountDistinctRecordIDsForJob(
	ctx context.Context,
	jobID string,
	excludeRecordID *types.UUID,
) (int64, error) {
	if jobID == "" {
		return 0, nil
	}
	q := r.modelQuery(ctx).Where("job_id = ?", jobID)
	if excludeRecordID != nil {
		q = q.Where("record_id != ?", *excludeRecordID)
	}
	var n int64
	if err := q.Distinct("record_id").Count(&n).Error; err != nil {
		zap.S().Errorf("FaultToleranceActionRepo.CountDistinctRecordIDsForJob: query failed: %v", err)
		return 0, err
	}
	return n, nil
}
