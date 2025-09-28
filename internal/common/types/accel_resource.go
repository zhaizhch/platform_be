// Package types defines the types for the common use.
package types

// AcceleratorResourceMeta is the metadata of the accelerator k8s resource.
type AcceleratorResourceMeta struct {
	// AcceleratorVendor is the vendor of the accelerator.
	AcceleratorVendor string `json:"accelerator_vendor"`

	// AcceleratorModel is the model of the accelerator.eg. H100.
	AcceleratorModel string `json:"accelerator_model"`

	// AcceleratorResourceName is the name of the accelerator resource.eg. nvidia.com/gpu.
	AcceleratorResourceName string `json:"accelerator_resource_name"`

	// RDMASharedCount is the number of the RDMA resource per accelerator.
	RDMASharedCount int32 `json:"rdma_shared_count"`

	// DeviceMemResourceName is the name of the device memory resource. used for vGPU
	DeviceMemResourceName string `json:"device_mem_resource_name"`

	// DeviceMemUnitMiB is the unit of device memory in MiB. used for vGPU
	DeviceMemUnitMiB int32 `json:"device_mem_unit_mib"`
}

// AcceleratorResourceMap is the map of the accelerator resource.
type AcceleratorResourceMap map[string]*AcceleratorResourceMeta

const (
	// AccelVendorIluvatar 天数
	AccelVendorIluvatar = "iluvatar"

	// AccelVendorNvidia 英伟达
	AccelVendorNvidia = "nvidia"

	// AccelResourceNameNvidia nvidia.com/gpu
	AccelResourceNameNvidia = "nvidia.com/gpu"

	// AccelResourceNameIluvatarVCore iluvatar.ai/vcore
	AccelResourceNameIluvatarVCore = "iluvatar.ai/vcore"

	// AccelResourceNameIluvatarVMem iluvatar.ai/vmem
	AccelResourceNameIluvatarVMem = "iluvatar.ai/vmem"
)
