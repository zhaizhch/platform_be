package repositories

import (
	"errors"
	"math"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func newMockRepo(t *testing.T) (*imageRepository, sqlmock.Sqlmock) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}

	gdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open gorm with sqlmock: %v", err)
	}

	repoIface, err := NewImageRepository(gdb)
	if err != nil {
		t.Fatalf("NewImageRepository failed: %v", err)
	}

	repo := repoIface.(*imageRepository)

	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %v", err)
		}
	})

	return repo, mock
}

func TestNewImageRepository(t *testing.T) {
	if _, err := NewImageRepository(nil); err == nil {
		t.Fatalf("expected error when db is nil")
	}

	repo, _ := newMockRepo(t)
	if repo == nil {
		t.Fatalf("expected repository instance")
	}
}

func TestImageRepository_CreateUpdateAndGet(t *testing.T) {
	repo, mock := newMockRepo(t)
	id := types.MustParseUUID("00000000-0000-0000-0000-000000000111")

	if err := repo.Create(nil); err == nil {
		t.Fatalf("expected error when image is nil")
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "images"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(id.String()))
	mock.ExpectCommit()

	baseImage := &models.Image{
		ID:         id,
		Name:       "image-one",
		Tag:        "v1",
		Type:       models.Custom,
		UsedFor:    models.Bit16(1),
		SourceType: models.Import,
		Status:     models.Active,
		CreatorID:  100,
		OwnerID:    "owner-1",
		OwnerType:  types.OwnerTypeUser,
		Fqin:       "repo/image-one:v1",
	}

	if err := repo.Create(baseImage); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if err := repo.Update(nil); err == nil {
		t.Fatalf("expected error when updating nil image")
	}
	if err := repo.Update(&models.Image{}); err == nil {
		t.Fatalf("expected error when updating image without ID")
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "images"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := repo.Update(&models.Image{ID: id, Name: "image-one", Tag: "v2"}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	if _, err := repo.GetByID(types.UUID{}); err == nil {
		t.Fatalf("expected error when GetByID called with empty id")
	}

	now := time.Now()
	row := sqlmock.NewRows([]string{
		"id", "name", "tag", "type", "size", "used_for", "source_type", "status", "creator_id",
		"owner_id", "owner_type", "project_id", "organization_id", "cluster_id", "source_from",
		"fqin", "created_at", "updated_at", "deleted_at",
	}).AddRow(
		id.String(), "image-one", "v2", int(models.Custom), int64(0), []byte{0, 1}, int(models.Import),
		int(models.Active), int64(100), "owner-1", int(types.OwnerTypeUser), id.String(), id.String(),
		nil, "", "repo/image-one:v1", now, now, nil,
	)

	mock.ExpectQuery(`SELECT .* FROM "images" WHERE id = \$1 AND deleted_at IS NULL`).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(row)
	fetched, err := repo.GetByID(id)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if fetched.ID != id {
		t.Fatalf("unexpected id: %s", fetched.ID)
	}

	if err := repo.SoftDelete(types.UUID{}); err == nil {
		t.Fatalf("expected error when SoftDelete called with empty id")
	}

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "images"`).
		WithArgs(id.String()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := repo.SoftDelete(id); err != nil {
		t.Fatalf("SoftDelete failed: %v", err)
	}

	mock.ExpectQuery(`SELECT .* FROM "images" WHERE id = \$1 AND deleted_at IS NULL`).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnError(gorm.ErrRecordNotFound)
	if _, err := repo.GetByID(id); err == nil {
		t.Fatalf("expected GetByID to fail after soft delete")
	}
}

func TestImageRepository_UpsertLabelsFlow(t *testing.T) {
	repo, mock := newMockRepo(t)
	imageID := types.MustParseUUID("00000000-0000-0000-0000-000000000211")

	labels := []*models.ImageLabel{
		{Key: "keep", Value: "same"},
		{Key: "change", Value: "new"},
		{Key: "remove", Value: ""},
		{Key: "add", Value: "fresh"},
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
		WithArgs(imageID.String()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}).
			AddRow(1, imageID.String(), "keep", "same").
			AddRow(2, imageID.String(), "change", "old").
			AddRow(3, imageID.String(), "remove", "gone"))
	mock.ExpectExec(`UPDATE "image_labels" SET "value"=\$1 WHERE image_id = \$2 AND key = \$3`).
		WithArgs("new", sqlmock.AnyArg(), "change").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "image_labels" WHERE image_id = \$1 AND key = \$2`).
		WithArgs(sqlmock.AnyArg(), "remove").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`INSERT INTO "image_labels"`).
		WithArgs(sqlmock.AnyArg(), "add", "fresh").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(4))
	mock.ExpectCommit()

	if err := repo.UpsertLabelsForImage(imageID, labels); err != nil {
		t.Fatalf("UpsertLabelsForImage failed: %v", err)
	}
	for _, lbl := range labels {
		if lbl.ImageID != imageID {
			t.Fatalf("expected image id to be set for label %s", lbl.Key)
		}
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
		WithArgs(imageID.String()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}))
	mock.ExpectCommit()
	if err := repo.UpsertLabelsForImage(imageID, []*models.ImageLabel{}); err != nil {
		t.Fatalf("Upsert with empty slice failed: %v", err)
	}
}

func TestImageRepository_UpsertLabelsErrors(t *testing.T) {
	imageID := types.MustParseUUID("00000000-0000-0000-0000-000000000212")

	t.Run("empty image id", func(t *testing.T) {
		repo, _ := newMockRepo(t)
		if err := repo.UpsertLabelsForImage(types.UUID{}, []*models.ImageLabel{{Key: "k"}}); err == nil {
			t.Fatalf("expected error for empty image id")
		}
	})

	t.Run("begin fails", func(t *testing.T) {
		repo, mock := newMockRepo(t)
		mock.ExpectBegin().WillReturnError(errors.New("begin failed"))
		if err := repo.UpsertLabelsForImage(imageID, []*models.ImageLabel{{Key: "k", Value: "v"}}); err == nil {
			t.Fatalf("expected error when begin fails")
		}
	})

	t.Run("select existing labels fails", func(t *testing.T) {
		repo, mock := newMockRepo(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
			WithArgs(imageID.String()).
			WillReturnError(errors.New("select failed"))
		mock.ExpectRollback()
		if err := repo.UpsertLabelsForImage(imageID, []*models.ImageLabel{{Key: "k", Value: "v"}}); err == nil {
			t.Fatalf("expected error when selecting labels fails")
		}
	})

	t.Run("delete fails", func(t *testing.T) {
		repo, mock := newMockRepo(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
			WithArgs(imageID.String()).
			WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}).
				AddRow(1, imageID.String(), "remove", "value"))
		mock.ExpectExec(`DELETE FROM "image_labels" WHERE image_id = \$1 AND key = \$2`).
			WithArgs(sqlmock.AnyArg(), "remove").
			WillReturnError(errors.New("delete failed"))
		mock.ExpectRollback()
		if err := repo.UpsertLabelsForImage(imageID, []*models.ImageLabel{{Key: "remove", Value: ""}}); err == nil {
			t.Fatalf("expected error when delete fails")
		}
	})

	t.Run("update fails", func(t *testing.T) {
		repo, mock := newMockRepo(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
			WithArgs(imageID.String()).
			WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}).
				AddRow(1, imageID.String(), "change", "old"))
		mock.ExpectExec(`UPDATE "image_labels" SET "value"=\$1 WHERE image_id = \$2 AND key = \$3`).
			WithArgs("new", sqlmock.AnyArg(), "change").
			WillReturnError(errors.New("update failed"))
		mock.ExpectRollback()
		if err := repo.UpsertLabelsForImage(imageID, []*models.ImageLabel{{Key: "change", Value: "new"}}); err == nil {
			t.Fatalf("expected error when update fails")
		}
	})

	t.Run("insert fails", func(t *testing.T) {
		repo, mock := newMockRepo(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
			WithArgs(imageID.String()).
			WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}))
		mock.ExpectQuery(`INSERT INTO "image_labels"`).
			WithArgs(sqlmock.AnyArg(), "add", "fresh").
			WillReturnError(errors.New("insert failed"))
		mock.ExpectRollback()
		if err := repo.UpsertLabelsForImage(imageID, []*models.ImageLabel{{Key: "add", Value: "fresh"}}); err == nil {
			t.Fatalf("expected error when insert fails")
		}
	})

	t.Run("commit fails", func(t *testing.T) {
		repo, mock := newMockRepo(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
			WithArgs(imageID.String()).
			WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}).
				AddRow(1, imageID.String(), "keep", "same"))
		mock.ExpectCommit().WillReturnError(errors.New("commit failed"))
		if err := repo.UpsertLabelsForImage(imageID, []*models.ImageLabel{{Key: "keep", Value: "same"}}); err == nil {
			t.Fatalf("expected error when commit fails")
		}
	})
}

func TestImageRepository_GetAndDeleteLabels(t *testing.T) {
	repo, mock := newMockRepo(t)
	imageID := types.MustParseUUID("00000000-0000-0000-0000-000000000213")

	mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
		WithArgs(imageID.String()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}).
			AddRow(1, imageID.String(), "k", "v"))
	labels, err := repo.GetLabelsForImage(imageID)
	if err != nil {
		t.Fatalf("GetLabelsForImage failed: %v", err)
	}
	if len(labels) != 1 || labels[0].Key != "k" {
		t.Fatalf("unexpected labels: %+v", labels)
	}

	if _, err := repo.GetLabelsForImage(types.UUID{}); err == nil {
		t.Fatalf("expected error for empty image id")
	}

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "image_labels" WHERE image_id = \$1`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := repo.DeleteLabelsForImage(imageID); err != nil {
		t.Fatalf("DeleteLabelsForImage failed: %v", err)
	}

	if err := repo.DeleteLabelsForImage(types.UUID{}); err == nil {
		t.Fatalf("expected error for empty image id on delete")
	}
}

func TestImageRepository_GetLabelsError(t *testing.T) {
	repo, mock := newMockRepo(t)
	imageID := types.MustParseUUID("00000000-0000-0000-0000-000000000214")

	mock.ExpectQuery(`SELECT .* FROM "image_labels" WHERE image_id = \$1`).
		WithArgs(imageID.String()).
		WillReturnError(errors.New("query failed"))
	if _, err := repo.GetLabelsForImage(imageID); err == nil {
		t.Fatalf("expected error from GetLabelsForImage")
	}
}

func TestImageRepository_DeleteLabelsFailure(t *testing.T) {
	repo, mock := newMockRepo(t)
	imageID := types.MustParseUUID("00000000-0000-0000-0000-000000000215")

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "image_labels" WHERE image_id = \$1`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnError(errors.New("delete failed"))
	mock.ExpectRollback()
	if err := repo.DeleteLabelsForImage(imageID); err == nil {
		t.Fatalf("expected delete error")
	}
}

func TestImageRepository_List(t *testing.T) {
	repo, mock := newMockRepo(t)

	projectID := types.MustParseUUID("00000000-0000-0000-0000-000000000301")
	orgID := types.MustParseUUID("00000000-0000-0000-0000-000000000302")

	makeRow := func() *sqlmock.Rows {
		now := time.Now()
		return sqlmock.NewRows([]string{
			"id", "name", "tag", "type", "size", "used_for", "source_type", "status", "creator_id",
			"owner_id", "owner_type", "project_id", "organization_id", "cluster_id", "source_from",
			"fqin", "created_at", "updated_at", "deleted_at",
		}).AddRow(
			types.MustParseUUID("00000000-0000-0000-0000-000000000303").String(),
			"image-filtered",
			"v1",
			int(models.Custom),
			int64(0),
			[]byte{0, 1},
			int(models.Import),
			int(models.Active),
			int64(123),
			"owner-1",
			int(types.OwnerTypeUser),
			projectID.String(),
			orgID.String(),
			nil,
			"",
			"repo/image-filtered:v1",
			now,
			now,
			nil,
		)
	}

	mock.ExpectQuery(`^SELECT \* FROM "images" WHERE deleted_at IS NULL$`).
		WillReturnRows(makeRow())
	mock.ExpectQuery(`^SELECT count\(\*\) FROM "images" WHERE deleted_at IS NULL$`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	images, total, err := repo.List(nil, 0, 0)
	if err != nil {
		t.Fatalf("List nil filter failed: %v", err)
	}
	if len(images) != 1 || total != 1 {
		t.Fatalf("unexpected result: len=%d total=%d", len(images), total)
	}

	filter := &ImageFilter{
		Name:           "image",
		From:           "origin-image-id",
		UsedFor:        models.Bit16(1),
		OwnerType:      types.OwnerTypeUser,
		OwnerID:        "owner-1",
		ProjectID:      projectID,
		OrganizationID: orgID,
		Types:          []models.ImageType{models.Custom},
		SourceTypes:    []models.SourceType{models.Import},
		Statuses:       []models.Status{models.Active},
		OwnerTypes:     []types.OwnerType{types.OwnerTypeUser},
		OwnerIDs:       []string{"owner-1"},
		ProjectIDs:     []types.UUID{projectID},
		LabelKeys:      []string{"owner", ""},
		LabelExact:     map[string]string{"env": "prod", "": "skip"},
		SortBy:         SortByCreatedAt,
		SortOrder:      SortOrderAsc,
		AdminScope: &AdminScopeFilter{
			ProjectIDs:      []types.UUID{projectID},
			OrganizationIDs: []types.UUID{orgID},
			IncludePlatform: true,
		},
	}

	mock.ExpectQuery(`^SELECT \* FROM "images" WHERE .* LIMIT .*`).
		WillReturnRows(makeRow())
	mock.ExpectQuery(`^SELECT count\(\*\) FROM "images" WHERE .*`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	filtered, totalFiltered, err := repo.List(filter, 0, 1)
	if err != nil {
		t.Fatalf("List with filters failed: %v", err)
	}
	if len(filtered) != 1 || totalFiltered != 2 {
		t.Fatalf("unexpected filtered result len=%d total=%d", len(filtered), totalFiltered)
	}

	mock.ExpectQuery(`^SELECT \* FROM "images" WHERE .*1 = 0.* ORDER BY "updated_at" DESC$`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "tag", "type", "size", "used_for", "source_type", "status", "creator_id",
			"owner_id", "owner_type", "project_id", "organization_id", "cluster_id", "source_from",
			"fqin", "created_at", "updated_at", "deleted_at",
		}))
	mock.ExpectQuery(`^SELECT count\(\*\) FROM "images" WHERE .*1 = 0$`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	emptyScope, emptyTotal, err := repo.List(&ImageFilter{AdminScope: &AdminScopeFilter{}}, 0, 0)
	if err != nil {
		t.Fatalf("List with empty admin scope failed: %v", err)
	}
	if len(emptyScope) != 0 || emptyTotal != 0 {
		t.Fatalf("expected empty result for admin scope, got len=%d total=%d", len(emptyScope), emptyTotal)
	}

	result, totalCount, err := repo.List(&ImageFilter{EmptyResultNoSQL: true}, 5, 5)
	if err != nil {
		t.Fatalf("List with EmptyResultNoSQL failed: %v", err)
	}
	if len(result) != 0 || totalCount != 0 {
		t.Fatalf("expected empty result for EmptyResultNoSQL, got len=%d total=%d", len(result), totalCount)
	}
}

func TestImageRepository_AggregateStatistics(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectQuery(`^SELECT owner_type, LEAST\(COUNT\(\*\), \$1\) AS count FROM "images" WHERE deleted_at IS NULL GROUP BY "owner_type"$`).
		WillReturnRows(sqlmock.NewRows([]string{"owner_type", "count"}).
			AddRow(int(types.OwnerTypeUser), int32(3)).
			AddRow(int(types.OwnerTypeProject), int32(1)))
	mock.ExpectQuery(`^SELECT image_labels\.key AS key, LEAST\(COUNT\(DISTINCT images\.id\), \$1\) AS count FROM "images" JOIN image_labels ON image_labels\.image_id = images\.id WHERE deleted_at IS NULL GROUP BY "image_labels"\."key"$`).
		WillReturnRows(sqlmock.NewRows([]string{"key", "count"}).
			AddRow("owner", int32(2)).
			AddRow("env", int32(1)))

	stats, err := repo.AggregateStatistics(nil)
	if err != nil {
		t.Fatalf("AggregateStatistics failed: %v", err)
	}
	if stats.OwnerTypeCounts[types.OwnerTypeUser] != 3 {
		t.Fatalf("unexpected owner count: %+v", stats.OwnerTypeCounts)
	}
	if stats.OwnerTypeCounts[types.OwnerTypeUser] >= int32(math.MaxInt32) {
		t.Fatalf("owner count should be below clamp threshold")
	}
	if stats.LabelCounts["owner"] != 2 {
		t.Fatalf("unexpected label counts: %+v", stats.LabelCounts)
	}

	emptyStats, err := repo.AggregateStatistics(&ImageFilter{EmptyResultNoSQL: true})
	if err != nil {
		t.Fatalf("AggregateStatistics with EmptyResultNoSQL failed: %v", err)
	}
	if len(emptyStats.OwnerTypeCounts) != 0 || len(emptyStats.LabelCounts) != 0 {
		t.Fatalf("expected zero counts for empty scope: %+v %+v", emptyStats.OwnerTypeCounts, emptyStats.LabelCounts)
	}
}

func TestImageRepository_ExistsByFQIN(t *testing.T) {
	repo, mock := newMockRepo(t)

	if _, err := repo.ExistsByFQIN(""); err == nil {
		t.Fatalf("expected error for empty fqin")
	}

	mock.ExpectQuery(`SELECT 1 FROM images WHERE fqin = \$1 AND deleted_at IS NULL LIMIT 1`).
		WithArgs("repo/image:v1").
		WillReturnRows(sqlmock.NewRows([]string{"1"}).AddRow(1))
	exists, err := repo.ExistsByFQIN("repo/image:v1")
	if err != nil || !exists {
		t.Fatalf("expected existence true, got %v err=%v", exists, err)
	}

	mock.ExpectQuery(`SELECT 1 FROM images WHERE fqin = \$1 AND deleted_at IS NULL LIMIT 1`).
		WithArgs("missing").
		WillReturnRows(sqlmock.NewRows([]string{"1"}))
	exists, err = repo.ExistsByFQIN("missing")
	if err != nil || exists {
		t.Fatalf("expected existence false, got %v err=%v", exists, err)
	}
}

func TestImageRepository_SetStatus(t *testing.T) {
	repo, mock := newMockRepo(t)
	id := types.MustParseUUID("00000000-0000-0000-0000-000000000401")

	if err := repo.SetStatus(types.UUID{}, models.Active); err == nil {
		t.Fatalf("expected error for empty id")
	}

	mock.ExpectQuery(`SELECT .* FROM "images" WHERE id = \$1 AND deleted_at IS NULL`).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnError(errors.New("select failed"))
	if err := repo.SetStatus(id, models.Active); err == nil {
		t.Fatalf("expected error when GetByID fails")
	}

	now := time.Now()
	baseRow := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{
			"id", "name", "tag", "type", "size", "used_for", "source_type", "status", "creator_id",
			"owner_id", "owner_type", "project_id", "organization_id", "cluster_id", "source_from",
			"fqin", "created_at", "updated_at", "deleted_at",
		}).AddRow(
			id.String(), "status-image", "v1", int(models.Custom), int64(0), []byte{0, 1}, int(models.Import),
			int(models.Active), int64(42), "owner", int(types.OwnerTypeUser), id.String(), id.String(),
			nil, "", "repo/status-image:v1", now, now, nil,
		)
	}

	mock.ExpectQuery(`SELECT .* FROM "images" WHERE id = \$1 AND deleted_at IS NULL`).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(baseRow())
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "images"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := repo.SetStatus(id, models.Deprecated); err != nil {
		t.Fatalf("SetStatus deprecated failed: %v", err)
	}

	mock.ExpectQuery(`SELECT .* FROM "images" WHERE id = \$1 AND deleted_at IS NULL`).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(baseRow())
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "images"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := repo.SetStatus(id, models.Deleted); err != nil {
		t.Fatalf("SetStatus deleted failed: %v", err)
	}
}

func TestImageRepository_Begin(t *testing.T) {
	repo, mock := newMockRepo(t)

	mock.ExpectBegin()
	mock.ExpectRollback()
	tx := repo.Begin()
	if tx == nil {
		t.Fatalf("expected transaction")
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
}
