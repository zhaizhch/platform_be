// Package etl stuffs.
package etl

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/metric/db"
	"gitlab.bjuci.io/platform-be/internal/metric/helper"
	"gitlab.bjuci.io/platform-be/internal/metric/model"
	model2 "gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	model1 "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	model3 "gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/google/uuid"
)

// All runs all ETLs.
func All() {
	period, err := time.ParseDuration(env.GetEnv("METRIC_ETL_PERIOD"))
	if err != nil {
		period = 60 * time.Second
	}
	helper.WithGracefulShutdown(period, func() {
		Scope()
		Machine()
		Priority()
		Usage()
	})
}

func upsertAll[T any](ms []helper.M, fn func(m helper.M) *T) {
	codes := helper.Map(ms, func(i int) string { return ms[i]["id"].(string) })
	codeIDs := helper.Mapify[int32](db.From[T](db.Metric()).Wherekv("code", codes).Pluck("code", "id"))
	maxID := db.From[T](db.Metric()).Pick1Or("MAX(id)", int32(0)).(int32)
	records := helper.Map(ms, func(i int) *T {
		id, ok := codeIDs[ms[i]["id"].(string)]
		if !ok {
			maxID++
			id = maxID
		}
		ms[i]["code"] = ms[i]["id"]
		ms[i]["id"] = id
		return fn(ms[i])
	})
	db.Metric().Save(&records)
}

func newBasedime(m helper.M) *model.Basedime {
	return &model.Basedime{
		ID:     m["id"].(int32),
		Status: helper.Ternary(m["deleted_at"] == nil, model.ACTIVE, model.INACTIVE),
		Code:   m["code"].(string),
		Name:   m["name"].(string),
	}
}

type _Organization struct{ ID uuid.UUID }

func (*_Organization) TableName() string { return (&model1.Organization{}).TableName() }

type _Project struct{ ID uuid.UUID }

func (*_Project) TableName() string { return (&model1.Project{}).TableName() }

type _Queue struct{ ID uuid.UUID }

func (*_Queue) TableName() string { return (&model1.Queue{}).TableName() }

type _Job struct {
	ID                    uuid.UUID
	JobQuotaRequestDetail _JobDetail
}

func (*_Job) TableName() string { return (&model2.Job{}).TableName() }

func (job *_Job) machineCodes() []string {
	items := job.JobQuotaRequestDetail.QuotaItems
	return helper.Map(items, func(i int) string { return items[i].MachineModel })
}

func (job *_Job) priorityCodes() []string {
	items := job.JobQuotaRequestDetail.QuotaItems
	return helper.Map(items, func(i int) string { return items[i].Priority })
}

type _JobDetail struct {
	JobID      string
	QueueID    string
	Priority   string
	QuotaItems []struct {
		QuotaID          string
		Replica          int32
		Priority         string
		MachineModel     string
		AcceleratorCount int32
		CPUCores         int32
		HostMemMiB       int64
	}
}

func (d *_JobDetail) Value() (driver.Value, error) { return json.Marshal(d) }

func (d *_JobDetail) Scan(value any) error { return json.Unmarshal(value.([]byte), d) }

type _Pod struct {
	ID    uuid.UUID
	JobID uuid.UUID
	Name  string
}

func (*_Pod) TableName() string { return (&model2.Pod{}).TableName() }

type _QuotaItem struct {
	ID               uuid.UUID
	QuotaID          uuid.UUID
	Priority         string
	MachineModel     string
	AcceleratorCount int32
	CPUCores         int32
	HostMemMiB       int64
}

func (*_QuotaItem) TableName() string { return (&model3.QuotaComputingItem{}).TableName() }

type _QuotaItemDime struct{ ID string }

func (*_QuotaItemDime) TableName() string { return (&model3.QuotaComputingItem{}).TableName() }

type _QuotaOwner struct{ ID string }

func (*_QuotaOwner) TableName() string { return (&model3.QuotaOwnerBinding{}).TableName() }

type _Machine struct{ ID string }

func (*_Machine) TableName() string { return (&model3.PhysicalMachine{}).TableName() }
