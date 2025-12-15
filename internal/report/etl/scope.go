package etl

import (
	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/report/db"
	"gitlab.bjuci.io/platform-be/internal/report/helper"
	"gitlab.bjuci.io/platform-be/internal/report/model"
)

// Scope ETL.
func Scope() {
	platformCode := api.GetPlatformID().String()
	platformScope := model.Scopes().Wherekv("code", platformCode, "level", model.PLATFORM).Find()
	if platformScope == nil {
		platformScope = &model.Scope{Basedime: model.Basedime{Code: platformCode}, Level: model.PLATFORM}
	}
	platformScope.Basedime.Status = model.ACTIVE
	platformScope.Basedime.Name = "PLATFORM"
	db.Report().Save(platformScope)

	etl[_Organization](model.ORGANIZATION, "name, '' parent_id", func(_ string) int32 { return platformScope.ID })

	codeIDs := helper.Mapify[int32](model.Scopes().Wherekv("level", model.ORGANIZATION).Pluck("code", "id"))
	etl[_Project](model.PROJECT, "name, organization_id parent_id", func(code string) int32 { return codeIDs[code] })

	codeIDs = helper.Mapify[int32](model.Scopes().Wherekv("level", model.PROJECT).Pluck("code", "id"))
	etl[_Queue](model.QUEUE, "name, project_id parent_id", func(code string) int32 { return codeIDs[code] })

	codeIDs = helper.Mapify[int32](model.Scopes().Wherekv("level", model.QUEUE).Pluck("code", "id"))
	etl[_Job](model.JOB, "'JOB' name, queue_id parent_id", func(code string) int32 { return codeIDs[code] })

	codeIDs = helper.Mapify[int32](model.Scopes().Wherekv("level", model.JOB).Pluck("code", "id"))
	etl[_Pod](model.POD, "name, job_id parent_id", func(code string) int32 { return codeIDs[code] })
}

func etl[T any](level model.LevelEnum, cols string, parent func(code string) int32) {
	db.From[T]().Select("id, deleted_at", cols).MapInBatches(func(ms []helper.M) {
		upsertAll(ms, func(m helper.M) *model.Scope {
			scopeID := parent(m["parent_id"].(string))
			return &model.Scope{Basedime: *newBasedime(m), Level: level, ScopeID: &scopeID}
		})
	})
}
