package etl

import (
	"gitlab.bjuci.io/platform-be/internal/metric/db"
	"gitlab.bjuci.io/platform-be/internal/metric/helper"
	"gitlab.bjuci.io/platform-be/internal/metric/model"
)

// Priority ETL.
func Priority() {
	ms := db.From[_QuotaItemDime]().Select("priority id").Distinct().Give()
	for i := range ms {
		ms[i]["name"] = ms[i]["id"].(string)
	}
	upsertAll(ms, func(m helper.M) *model.Priority { return &model.Priority{Basedime: *newBasedime(m)} })
}
