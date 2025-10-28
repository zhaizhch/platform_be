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

func TestNewOperationRepository_NilDB(t *testing.T) {
	if _, err := NewOperationRepository(nil); err == nil {
		t.Fatalf("expected error when db is nil")
	}
}

func setupDBMockForOp(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	// reuse sqlmock setup pattern from other tests
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	gdb, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed open gorm with sqlmock: %v", err)
	}
	return gdb, mock
}

func TestOperationRepository_CRUD_and_Errors(t *testing.T) {
	db, mock := setupDBMockForOp(t)
	repoIface, err := NewOperationRepository(db)
	if err != nil {
		t.Fatalf("NewOperationRepository failed: %v", err)
	}
	repo := repoIface.(*operationRepository)

	id := types.MustParseUUID("00000000-0000-0000-0000-00000000a001")
	now := time.Now()
	op := &models.ImageOperation{ID: id, Message: "ok", CreatorID: 10, CreatedAt: now}

	// Create success
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO \"image_operations\"")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := repo.Create(op); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// Update success - GORM Save will do UPDATE when record has ID
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE \"image_operations\" SET")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := repo.Update(op); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	// GetByID success
	cols := []string{
		"id",
		"target_id",
		"target_type",
		"operation_type",
		"status",
		"message",
		"progress",
		"creator_id",
		"created_at",
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_operations\" WHERE id = $1 ORDER BY \"image_operations\".\"id\" LIMIT $2")).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(id.String(), id.String(), 1, 1, 1, "ok", 0, 10, now))

	got, err := repo.GetByID(id.String())
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if got.ID.String() != id.String() {
		t.Fatalf("unexpected id: %s", got.ID.String())
	}

	// Create error path
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO \"image_operations\"")).
		WillReturnError(errors.New("insert failed"))
	mock.ExpectRollback()
	if err := repo.Create(&models.ImageOperation{}); err == nil {
		t.Fatalf("expected error when Create fails")
	}

	// Update error path - GORM Save will UPDATE when record has ID
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE \"image_operations\" SET")).
		WillReturnError(errors.New("update failed"))
	mock.ExpectRollback()
	if err := repo.Update(&models.ImageOperation{}); err == nil {
		t.Fatalf("expected error when Update fails")
	}

	// GetByID not found
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_operations\" WHERE id = $1 ORDER BY \"image_operations\".\"id\" LIMIT $2")).
		WithArgs("not-exist", sqlmock.AnyArg()).
		WillReturnError(gorm.ErrRecordNotFound)
	if _, err := repo.GetByID("not-exist"); err == nil {
		t.Fatalf("expected error for GetByID not found")
	}
}
