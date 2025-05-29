package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// QueueInfo struct
type QueueInfo struct {
	types.BaseModel
	// NativeClusterName is k8s cluster name
	NativeClusterName string `gorm:"column:native_cluster;" json:"native_cluster"`
}

// TableName func
func (QueueInfo) TableName() string {
	return "queue"
}
