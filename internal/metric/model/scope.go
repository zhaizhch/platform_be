package model

import (
	"gitlab.bjuci.io/platform-be/internal/metric/db"
)

// Scope dimension.
type Scope struct {
	Basedime
	Level   LevelEnum
	ScopeID *int32
	Scope   *Scope
}

// LevelEnum for level.
type LevelEnum = int16

// Level enums.
const (
	PLATFORM     LevelEnum = 1
	ORGANIZATION LevelEnum = 2
	PROJECT      LevelEnum = 3
	QUEUE        LevelEnum = 4
	JOB          LevelEnum = 5
	POD          LevelEnum = 6
)

// TableName for the model.
func (*Scope) TableName() string { return "metric_scopes" }

// Scopes relation.
func Scopes() *db.Relation[Scope] { return db.From[Scope](db.Metric()) }
