package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// JobBasicInfo struct
type JobBasicInfo struct {
	types.BaseModel
	// NativeClusterName is k8s cluster name
	NativeClusterName string `gorm:"column:native_cluster;" json:"native_cluster"`
}

// TableName func
func (JobBasicInfo) TableName() string {
	return "job"
}
