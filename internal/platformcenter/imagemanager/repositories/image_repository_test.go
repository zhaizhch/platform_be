package repositories

import (
	"errors"
	"regexp"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestNewImageRepository_NilDB(t *testing.T) {
	if _, err := NewImageRepository(nil); err == nil {
		t.Fatalf("expected error when db is nil")
	}
}

func setupDBMock(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	// Wrap sql.DB with gorm mysql dialector (use SkipInitializeWithVersion to avoid version probe)
	gdb, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed open gorm with sqlmock: %v", err)
	}
	return gdb, mock
}

func TestImageRepository_CRUD_and_Labels(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, err := NewImageRepository(db)
	if err != nil {
		t.Fatalf("NewImageRepository failed: %v", err)
	}
	repo := repoIface.(*imageRepository)

	// call Create and Update (currently TODO no-op) to cover those lines
	_ = repo.Create(nil)
	_ = repo.Update(nil)

	// prepare an image result row for GetByID
	id := types.MustParseUUID("00000000-0000-0000-0000-000000000100")
	now := time.Now()
	columns := []string{"id", "name", "tag", "creator_id", "owner_id", "owner_type", "created_at", "updated_at", "fqin"}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"images\" WHERE id = $1 AND deleted_at IS NULL ORDER BY \"images\".\"id\" LIMIT $2")).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(id.String(), "n", "t", 1, "1", int(types.OwnerTypeUser), now, now, "r/v:tag"))

	// GetByID success
	got, err := repo.GetByID(id)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if got.ID != id {
		t.Fatalf("unexpected id: %v", got.ID)
	}

	// GetFQIN success: Expect select fqin
	mock.ExpectQuery(regexp.QuoteMeta("SELECT \"fqin\" FROM \"images\" WHERE id = $1 ORDER BY \"images\".\"id\" LIMIT $2")).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"fqin"}).AddRow("r/v:tag"))

	fqin, err := repo.GetFQIN(id)
	if err != nil {
		t.Fatalf("GetFQIN failed: %v", err)
	}
	if fqin != "r/v:tag" {
		t.Fatalf("unexpected fqin: %s", fqin)
	}

	// SoftDelete then GetByID should fail: expect a transaction and delete exec
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM \"images\" WHERE id = $1")).
		WithArgs(id.String()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if err := repo.SoftDelete(id); err != nil {
		t.Fatalf("SoftDelete failed: %v", err)
	}
	// simulate GetByID returning not found
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"images\" WHERE id = $1 AND deleted_at IS NULL ORDER BY \"images\".\"id\" LIMIT $2")).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnError(gorm.ErrRecordNotFound)
	if _, err := repo.GetByID(id); err == nil {
		t.Fatalf("expected error after delete")
	}

	// Labels operations
	img2ID := types.MustParseUUID("00000000-0000-0000-0000-000000000101")
	_ = img2ID

	labels := []*models.ImageLabel{{Key: "k", Value: "v"}}
	// Expect Begin, SELECT existing labels, INSERT, Commit for UpsertLabelsForImage
	mock.ExpectBegin()
	// repository calls GetLabelsForImage first which issues a SELECT
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_labels\" WHERE image_id = $1")).
		WithArgs(img2ID.String()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}))
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO \"image_labels\"")).
		WithArgs(sqlmock.AnyArg(), "k", "v").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	// Upsert labels (should create entries)
	if err := repo.UpsertLabelsForImage(img2ID, labels); err != nil {
		t.Fatalf("UpsertLabelsForImage failed: %v", err)
	}

	// GetLabelsForImage: expect select
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_labels\" WHERE image_id = $1")).
		WithArgs(img2ID.String()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}).AddRow(1, img2ID.String(), "k", "v"))
	gotLabels, err := repo.GetLabelsForImage(img2ID)
	if err != nil {
		t.Fatalf("GetLabelsForImage failed: %v", err)
	}
	if len(gotLabels) != 1 || gotLabels[0].Key != "k" || gotLabels[0].Value != "v" {
		t.Fatalf("unexpected labels: %+v", gotLabels)
	}

	// DeleteLabelsForImage
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM \"image_labels\" WHERE image_id = $1")).
		WithArgs(img2ID.String()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if err := repo.DeleteLabelsForImage(img2ID); err != nil {
		t.Fatalf("DeleteLabelsForImage failed: %v", err)
	}

	// error cases for empty ids
	if err := repo.UpsertLabelsForImage(types.UUID{}, labels); err == nil {
		t.Fatalf("expected error for UpsertLabelsForImage with empty id")
	}
	if _, err := repo.GetLabelsForImage(types.UUID{}); err == nil {
		t.Fatalf("expected error for GetLabelsForImage with empty id")
	}
	if err := repo.DeleteLabelsForImage(types.UUID{}); err == nil {
		t.Fatalf("expected error for DeleteLabelsForImage with empty id")
	}
	if _, err := repo.GetFQIN(types.UUID{}); err == nil {
		t.Fatalf("expected error for GetFQIN with empty id")
	}

	// List is not implemented in this repository; ensure it returns the sentinel error
	if _, _, err := repo.List(&ImageFilter{}, 0, 10); err == nil {
		t.Fatalf("expected not implemented error for List")
	}
}

func TestUpsertLabels_BeginFail(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	imgID := types.MustParseUUID("00000000-0000-0000-0000-000000000201")
	labels := []*models.ImageLabel{{Key: "k", Value: "v"}}

	mock.ExpectBegin().WillReturnError(errors.New("begin failed"))

	if err := repo.UpsertLabelsForImage(imgID, labels); err == nil {
		t.Fatalf("expected error when Begin fails")
	}
}

func TestUpsertLabels_DeleteFail(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	imgID := types.MustParseUUID("00000000-0000-0000-0000-000000000202")
	// To exercise per-label delete path in the implementation, provide a label with empty Value
	// and simulate existing label present so the repository will attempt a delete of that key.
	labels := []*models.ImageLabel{{Key: "k", Value: ""}}

	mock.ExpectBegin()
	// GetLabelsForImage will be called first
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_labels\" WHERE image_id = $1")).
		WithArgs(imgID.String()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}).AddRow(1, imgID.String(), "k", "v"))
	// Then repository will attempt to delete the specific key
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM \"image_labels\" WHERE image_id = $1 AND key = $2")).
		WithArgs(imgID.String(), "k").
		WillReturnError(errors.New("delete failed"))
	mock.ExpectRollback()

	if err := repo.UpsertLabelsForImage(imgID, labels); err == nil {
		t.Fatalf("expected error when delete fails")
	}
}

func TestUpsertLabels_CreateFail(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	imgID := types.MustParseUUID("00000000-0000-0000-0000-000000000203")
	labels := []*models.ImageLabel{{Key: "k", Value: "v"}}

	mock.ExpectBegin()
	// GetLabelsForImage will return no existing labels
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_labels\" WHERE image_id = $1")).
		WithArgs(imgID.String()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}))
	// GORM uses INSERT ... RETURNING "id" on Postgres, which is a Query; simulate insert failure
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO \"image_labels\"")).
		WithArgs(sqlmock.AnyArg(), "k", "v").
		WillReturnError(errors.New("insert failed"))
	mock.ExpectRollback()

	if err := repo.UpsertLabelsForImage(imgID, labels); err == nil {
		t.Fatalf("expected error when insert fails")
	}
}

func TestGetLabelsForImage_Error(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	imgID := types.MustParseUUID("00000000-0000-0000-0000-000000000204")

	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_labels\" WHERE image_id = $1")).
		WithArgs(imgID.String()).
		WillReturnError(errors.New("select failed"))

	if _, err := repo.GetLabelsForImage(imgID); err == nil {
		t.Fatalf("expected error from GetLabelsForImage")
	}
}

func TestUpsertLabels_EmptyLabels_Commits(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	imgID := types.MustParseUUID("00000000-0000-0000-0000-000000000150")

	mock.ExpectBegin()
	// repository will call GetLabelsForImage first; return empty set
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_labels\" WHERE image_id = $1")).
		WithArgs(imgID.String()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "image_id", "key", "value"}))
	mock.ExpectCommit()

	// empty slice should not attempt INSERT, only select then commit
	if err := repo.UpsertLabelsForImage(imgID, []*models.ImageLabel{}); err != nil {
		t.Fatalf("UpsertLabelsForImage with empty labels failed: %v", err)
	}
}

func TestGetFQIN_DBError(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	id := types.MustParseUUID("00000000-0000-0000-0000-000000000160")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT \"fqin\" FROM \"images\" WHERE id = $1 ORDER BY \"images\".\"id\" LIMIT $2")).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnError(errors.New("select failed"))

	if _, err := repo.GetFQIN(id); err == nil {
		t.Fatalf("expected error from GetFQIN when DB returns error")
	}
}

func TestCreateUpdateList_NotImplemented(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	// Create expects database transaction for actual implementation
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO \"images\"")).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("00000000-0000-0000-0000-000000000001"))
	mock.ExpectCommit()
	if err := repo.Create(&models.Image{}); err != nil {
		t.Fatalf("Create should not error: %v", err)
	}

	// Update requires a valid ID and should return error for empty ID
	if err := repo.Update(&models.Image{}); err == nil {
		t.Fatalf("Update should error for image with empty ID")
	}

	// List remains unimplemented
	if _, _, err := repo.List(&ImageFilter{}, 0, 10); err == nil {
		t.Fatalf("expected not implemented error for List")
	}
}

func TestCreate_NilAndUpdate_Invalid(t *testing.T) {
	db, _ := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	// Create with nil should return error
	if err := repo.Create(nil); err == nil {
		t.Fatalf("Create nil should return error")
	}
	// Update requires a valid ID and should error for empty ID
	if err := repo.Update(&models.Image{}); err == nil {
		t.Fatalf("Update stub should error for image with empty ID")
	}
}

func TestSoftDelete_GetByID_EmptyID(t *testing.T) {
	db, _ := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	if err := repo.SoftDelete(types.UUID{}); err == nil {
		t.Fatalf("expected error for SoftDelete with empty id")
	}
	if _, err := repo.GetByID(types.UUID{}); err == nil {
		t.Fatalf("expected error for GetByID with empty id")
	}
}

func TestList_WithNameFilter_NotImplemented(t *testing.T) {
	db, _ := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	if _, _, err := repo.List(&ImageFilter{Name: "abc"}, 0, 10); err == nil {
		t.Fatalf("expected not implemented error for List with name filter")
	}
}

func TestBegin(t *testing.T) {
	db, mock := setupDBMock(t)
	repoIface, _ := NewImageRepository(db)
	repo := repoIface.(*imageRepository)

	// Mock the Begin transaction
	mock.ExpectBegin()

	// Call Begin method
	tx := repo.Begin()
	if tx == nil {
		t.Fatalf("expected non-nil transaction from Begin")
	}

	// Verify that tx.Error is nil (successful begin)
	if tx.Error != nil {
		t.Fatalf("expected no error from Begin, got: %v", tx.Error)
	}
}
