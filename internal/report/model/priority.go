package model

import "gitlab.bjuci.io/platform-be/internal/report/db"

// Priority dimension.
type Priority struct {
	Basedime
}

// TableName for the model.
func (*Priority) TableName() string { return "report_priorities" }

// Priorities relation.
func Priorities() *db.Relation[Priority] { return db.From[Priority](db.Report()) }
