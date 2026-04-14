package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"

	"gorm.io/gorm"
)

// TODO: implement real DB queries

func (r *labelTaskRepo) Get(_ context.Context, _ *gorm.DB, _ types.UUID) (*api.LabelTaskPO, error) {
	return &api.LabelTaskPO{}, nil
}

func (r *labelTaskRepo) List(
	_ context.Context,
	_ *gorm.DB,
	_ *api.LabelTaskQueryParams,
) ([]*api.LabelTaskPO, int64, error) {
	return []*api.LabelTaskPO{}, 0, nil
}
