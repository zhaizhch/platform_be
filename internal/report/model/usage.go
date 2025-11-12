package model

import "gitlab.bjuci.io/platform-be/internal/report/db"

// Usage dimension.
type Usage struct {
	Basefact
	ScopeID        int32
	MachineID      int32
	PriorityID     int32
	CPUCoreNum     int32
	MemSize        int64
	GpuNum         int32
	GpuMemSize     int64
	UsedCPUCoreNum float64
	UsedMemSize    float64
	UsedGpuNum     float64
	UsedGpuMemSize float64
	SubCPUCoreNum  int32
	SubMemSize     int64
	SubGpuNum      int32
	SubGpuMemSize  int64
	LeafCPUCoreNum int32
	LeafMemSize    int64
	LeafGpuNum     int32
	LeafGpuMemSize int64
}

// TableName for the model.
func (*Usage) TableName() string { return "report_usages" }

// Usages relation.
func Usages() *db.Relation[Usage] { return db.From[Usage](db.Report()) }
