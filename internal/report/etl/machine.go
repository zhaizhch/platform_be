package etl

import (
	"gitlab.bjuci.io/platform-be/internal/report/db"
	"gitlab.bjuci.io/platform-be/internal/report/helper"
	"gitlab.bjuci.io/platform-be/internal/report/model"
)

// Machine ETL.
func Machine() {
	ms := db.From[_QuotaItemDime]().Select("machine_model id").Distinct().Give()
	for i := range ms {
		ms[i]["name"] = ms[i]["id"]
	}
	upsertAll(ms, func(m helper.M) *model.Machine { return &model.Machine{Basedime: *newBasedime(m)} })
}
