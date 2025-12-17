package model

import "gitlab.bjuci.io/platform-be/internal/common/db"

// Machine dimension.
type Machine struct {
	Basedime
}

// TableName for the model.
func (*Machine) TableName() string { return "report_machines" }

// Machines relation.
func Machines() *db.Relation[Machine] { return db.From[Machine](db.Report()) }
