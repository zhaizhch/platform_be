package model

import (
	"gitlab.bjuci.io/platform-be/internal/common/db"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// Priority dimension.
type Priority struct {
	Basedime
}

// TableName for the model.
func (*Priority) TableName() string { return "report_priorities" }

// Priorities relation.
func Priorities() *db.Relation[Priority] { return db.From[Priority](db.Report()) }

// PriorityID returns an id of a given priority.
func PriorityID(code types.JobPriority) int32 {
	if priorityIDs == nil {
		priorityIDs = map[types.JobPriority]int32{}
		priorities := Priorities().Select("id", "code").Take()
		for i := range priorities {
			priorityIDs[priorities[i].Code] = priorities[i].ID
		}
	}
	return priorityIDs[code]
}

var priorityIDs map[types.JobPriority]int32
