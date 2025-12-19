package domain

import "gitlab.bjuci.io/platform-be/internal/common/types"

type (
	// VersionedResource 有版本的资源
	VersionedResource struct {
		types.BaseModel
		// ResourceID 资源ID
		ResourceID types.UUID
		// VersionID 版本ID
		VersionID types.UUID
		// JobID 任务ID
		JobID types.UUID
		// ResourceType 资源类型
		ResourceType ResourceType
		// ModelType 模型类型，仅当资源类型为MODEL时有效
		ModelType string
		// OwnerType 属主类型，仅当资源类型为MODEL时有效
		OwnerType int32
	}

	// ResourceType 资源类型
	ResourceType string
)

// ResourceTypes 资源类型常量
const (
	ResourceTypeModel   = "MODEL"
	ResourceTypeDataset = "DATASET"
)

// TableName returns table name
func (VersionedResource) TableName() string {
	return "job_resource_relations"
}
