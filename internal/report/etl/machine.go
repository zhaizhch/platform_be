package etl

import (
	"gitlab.bjuci.io/platform-be/internal/common/db"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/report/model"
)

// Machine ETL.
func Machine() {
	ms := db.From[_QuotaItemDime]().Select("machine_model id").Distinct().Give()
	for i := range ms {
		ms[i]["name"] = ms[i]["id"]
	}
	upsertAll(ms, func(m util.M) *model.Machine { return &model.Machine{Basedime: *newBasedime(m)} })
}
