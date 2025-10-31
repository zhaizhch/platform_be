package model

import "gitlab.bjuci.io/platform-be/internal/metric/db"

// Priority dimension.
type Priority struct {
	Basedime
}

// TableName for the model.
func (*Priority) TableName() string { return "metric_priorities" }

// Priorities relation.
func Priorities() *db.Relation[Priority] { return db.From[Priority](db.Metric()) }
