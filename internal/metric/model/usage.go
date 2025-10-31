package model

import "gitlab.bjuci.io/platform-be/internal/metric/db"

// Usage dimension.
type Usage struct {
	Basefact
	ScopeID         int32
	MachineID       int32
	PriorityID      int32
	CPUCoreNum      float64
	MemSize         float64
	GpuNum          float64
	GpuMemSize      float64
	TotalCPUCoreNum int32
	TotalMemSize    int64
	TotalGpuNum     int32
	TotalGpuMemSize int64
}

// TableName for the model.
func (*Usage) TableName() string { return "metric_usages" }

// Usages relation.
func Usages() *db.Relation[Usage] { return db.From[Usage](db.Metric()) }
