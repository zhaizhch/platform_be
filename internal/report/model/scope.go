package model

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/report/db"
)

// Scope dimension.
type Scope struct {
	Basedime
	Level   LevelEnum `json:"level,omitempty"`
	ScopeID *int32    `json:"scope_id,omitempty"`
}

// LevelEnum for level. Note it is an alias for consistency, but use int16 in the database.
type LevelEnum = types.OwnerType

// Level enums.
const (
	PLATFORM     LevelEnum = types.OwnerTypePlatform
	ORGANIZATION LevelEnum = types.OwnerTypeOrganization
	PROJECT      LevelEnum = types.OwnerTypeProject
	QUEUE        LevelEnum = types.OwnerTypeQueue
	JOB          LevelEnum = types.OwnerTypeJob
	POD          LevelEnum = types.OwnerTypePod
)

// TableName for the model.
func (*Scope) TableName() string { return "report_scopes" }

// Scopes relation.
func Scopes() *db.Relation[Scope] { return db.From[Scope](db.Report()) }

// OrgUnit converts from the scope.
func (scope *Scope) OrgUnit() *internalapi.OrgUnit {
	uuid, err := types.ParseUUID(scope.Code)
	if err != nil {
		return nil
	}
	return &internalapi.OrgUnit{Type: scope.Level.String(), ID: uuid}
}
