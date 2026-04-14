package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	labelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"

	"gorm.io/gorm"
)

// TODO: implement real DB operations

func (r *labelTaskControllerRepo) Create(_ context.Context, _ *gorm.DB, _ *labelapi.LabelTaskPO) error {
	return nil
}

func (r *labelTaskControllerRepo) Update(_ context.Context, _ *gorm.DB, _ *labelapi.LabelTaskPO) error {
	return nil
}

func (r *labelTaskControllerRepo) Delete(_ context.Context, _ *gorm.DB, _ types.UUID) error {
	return nil
}
