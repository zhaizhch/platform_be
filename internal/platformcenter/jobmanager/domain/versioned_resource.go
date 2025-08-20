package domain

import "gitlab.bjuci.io/platform-be/internal/common/types"

type (
	// 有版本的资源
	VersionedResource struct {
		types.BaseModel
		// 资源ID
		ResourceID types.UUID
		// 版本ID
		VersionID types.UUID
		// 任务ID
		JobID types.UUID
		// 资源类型
		ResourceType ResourceType
	}

	ResourceType string
)

const (
	ResourceTypeModel   = "MODEL"
	ResourceTypeDataset = "DATASET"
)

func (VersionedResource) TableName() string {
	return "job_resource_relations"
}
