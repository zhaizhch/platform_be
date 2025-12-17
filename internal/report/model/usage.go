package model

import "gitlab.bjuci.io/platform-be/internal/common/db"

// Usage dimension.
type Usage struct {
	Basefact
	ScopeID        int32   `json:"scope_id,omitempty"`
	MachineID      int32   `json:"machine_id,omitempty"`
	PriorityID     int32   `json:"priority_id,omitempty"`
	CPUCoreNum     int32   `json:"cpu_core_num,omitempty"`
	MemSize        int64   `json:"mem_size,omitempty"`
	GpuNum         int32   `json:"gpu_num,omitempty"`
	GpuMemSize     int64   `json:"gpu_mem_size,omitempty"`
	UsedCPUCoreNum float64 `json:"used_cpu_core_num,omitempty"`
	UsedMemSize    float64 `json:"used_mem_size,omitempty"`
	UsedGpuNum     float64 `json:"used_gpu_num,omitempty"`
	UsedGpuMemSize float64 `json:"used_gpu_mem_size,omitempty"`
	SubCPUCoreNum  int32   `json:"sub_cpu_core_num,omitempty"`
	SubMemSize     int64   `json:"sub_mem_size,omitempty"`
	SubGpuNum      int32   `json:"sub_gpu_num,omitempty"`
	SubGpuMemSize  int64   `json:"sub_gpu_mem_size,omitempty"`
	LeafCPUCoreNum int32   `json:"leaf_cpu_core_num,omitempty"`
	LeafMemSize    int64   `json:"leaf_mem_size,omitempty"`
	LeafGpuNum     int32   `json:"leaf_gpu_num,omitempty"`
	LeafGpuMemSize int64   `json:"leaf_gpu_mem_size,omitempty"`
}

// TableName for the model.
func (*Usage) TableName() string { return "report_usages" }

// Usages relation.
func Usages() *db.Relation[Usage] { return db.From[Usage](db.Report()) }
