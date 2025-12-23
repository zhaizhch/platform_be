package etl

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/report/model"
)

// Priority ETL.
func Priority() {
	ms := []util.M{
		{"id": types.High, "name": types.High},
		{"id": types.Medium, "name": types.Medium},
		{"id": types.Low, "name": types.Low},
	}
	upsertAll(ms, func(m util.M) *model.Priority { return &model.Priority{Basedime: *newBasedime(m)} })
}
