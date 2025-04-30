package types

// ConsumerIDType :module + consume uuid string
type ConsumerIDType = string

// AcceleratorModelType defines type for AcceleratorModel
type AcceleratorModelType = string

// ResourceMetric 资源度量值，不含卡型信息
type ResourceMetric struct {
	// AcceleratorCount is accelerator count, unit: card
	AcceleratorCount int32
	// CpuCores is cpu in cores
	CpuCores int32
	// MemGib is memory in GiB
	MemGib int32
}
