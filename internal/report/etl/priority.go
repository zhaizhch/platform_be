package etl

import (
	"gitlab.bjuci.io/platform-be/internal/common/db"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/report/model"
)

// Priority ETL.
func Priority() {
	ms := db.From[_QuotaItemDime]().Select("priority id").Distinct().Give()
	for i := range ms {
		ms[i]["name"] = ms[i]["id"].(string)
	}
	upsertAll(ms, func(m util.M) *model.Priority { return &model.Priority{Basedime: *newBasedime(m)} })
}
