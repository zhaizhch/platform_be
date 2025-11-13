package api

import (
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type stubImageRepository struct {
	listFn func(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error)
}

func (s *stubImageRepository) Begin() *gorm.DB                           { return nil }
func (s *stubImageRepository) Create(*models.Image) error                { return nil }
func (s *stubImageRepository) Update(*models.Image) error                { return nil }
func (s *stubImageRepository) SoftDelete(types.UUID) error               { return nil }
func (s *stubImageRepository) GetByID(types.UUID) (*models.Image, error) { return nil, nil }
func (s *stubImageRepository) List(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
	if s.listFn != nil {
		return s.listFn(filter, offset, limit)
	}
	return nil, 0, nil
}

func (s *stubImageRepository) AggregateStatistics(*repositories.ImageFilter) (*repositories.ImageStatistics, error) {
	return nil, nil
}
func (s *stubImageRepository) ExistsByFQIN(string) (bool, error)         { return false, nil }
func (s *stubImageRepository) SetStatus(types.UUID, models.Status) error { return nil }
func (s *stubImageRepository) UpsertLabelsForImage(types.UUID, []*models.ImageLabel) error {
	return nil
}

func (s *stubImageRepository) GetLabelsForImage(types.UUID) ([]*models.ImageLabel, error) {
	return nil, nil
}
func (s *stubImageRepository) DeleteLabelsForImage(types.UUID) error { return nil }

func resetImageAPIStubs() func() {
	original := newImageRepositoryFn
	return func() {
		newImageRepositoryFn = original
	}
}

func TestGetImageQuotaUsageSuccess(t *testing.T) {
	restore := resetImageAPIStubs()
	defer restore()

	db := &gorm.DB{}
	projectID := types.MustParseUUID("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	orgID := types.MustParseUUID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")

	stub := &stubImageRepository{
		listFn: func(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
			require.NotNil(t, filter)
			require.Equal(t, []models.ImageType{models.Custom}, filter.Types)
			require.Equal(t, []models.Status{models.Active}, filter.Statuses)
			require.Equal(t, 0, offset)
			require.Equal(t, 0, limit)

			return []*models.Image{
				{
					ID:             types.MustParseUUID("11111111-1111-1111-1111-111111111111"),
					Size:           128,
					OwnerID:        "owner-1",
					OwnerType:      types.OwnerTypeUser,
					ProjectID:      &projectID,
					OrganizationID: &orgID,
				},
				{
					ID:        types.MustParseUUID("22222222-2222-2222-2222-222222222222"),
					Size:      256,
					OwnerID:   "owner-2",
					OwnerType: types.OwnerTypeOrganization,
				},
			}, 2, nil
		},
	}

	newImageRepositoryFn = func(got *gorm.DB) (repositories.ImageRepository, error) {
		require.Equal(t, db, got)
		return stub, nil
	}

	usage, err := GetImageQuotaUsage(db)
	require.NoError(t, err)
	require.Equal(t, 2, usage.Total)
	require.Len(t, usage.ActiveImages, 2)

	first := usage.ActiveImages[0]
	require.Equal(t, "11111111-1111-1111-1111-111111111111", first.ID)
	require.Equal(t, int64(128), first.Size)
	require.Equal(t, "owner-1", first.OwnerID)
	require.Equal(t, types.OwnerTypeUser.String(), first.OwnerType)
	require.Equal(t, projectID.String(), first.ProjectID)
	require.Equal(t, orgID.String(), first.OrganizationID)

	second := usage.ActiveImages[1]
	require.Equal(t, "", second.ProjectID)
	require.Equal(t, "", second.OrganizationID)
	require.Equal(t, types.OwnerTypeOrganization.String(), second.OwnerType)
}

func TestGetImageQuotaUsage_NewRepoError(t *testing.T) {
	restore := resetImageAPIStubs()
	defer restore()

	newImageRepositoryFn = func(*gorm.DB) (repositories.ImageRepository, error) {
		return nil, errors.New("boom")
	}

	usage, err := GetImageQuotaUsage(&gorm.DB{})
	require.Error(t, err)
	require.Equal(t, ImageQuotaUsage{}, usage)
}

func TestGetImageQuotaUsage_ListError(t *testing.T) {
	restore := resetImageAPIStubs()
	defer restore()

	stub := &stubImageRepository{
		listFn: func(*repositories.ImageFilter, int, int) ([]*models.Image, int, error) {
			return nil, 0, errors.New("list error")
		},
	}

	newImageRepositoryFn = func(*gorm.DB) (repositories.ImageRepository, error) {
		return stub, nil
	}

	usage, err := GetImageQuotaUsage(&gorm.DB{})
	require.Error(t, err)
	require.Equal(t, ImageQuotaUsage{}, usage)
}
