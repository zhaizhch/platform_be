package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	labelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"

	"gorm.io/gorm"
)

// TODO: implement real DB operations

func (r *labelTaskRepo) Create(_ context.Context, _ *gorm.DB, _ *labelapi.LabelTaskPO) error {
	return nil
}

func (r *labelTaskRepo) Update(_ context.Context, _ *gorm.DB, _ *labelapi.LabelTaskPO) error {
	return nil
}

func (r *labelTaskRepo) Delete(_ context.Context, _ *gorm.DB, _ types.UUID) error {
	return nil
}

func (r *labelTaskRepo) Get(_ context.Context, _ *gorm.DB, _ types.UUID) (*labelapi.LabelTaskPO, error) {
	return &labelapi.LabelTaskPO{}, nil
}

func (r *labelTaskRepo) List(
	_ context.Context,
	_ *gorm.DB,
	_ *labelapi.LabelTaskQueryParams,
) ([]*labelapi.LabelTaskPO, int64, error) {
	return []*labelapi.LabelTaskPO{}, 0, nil
}
