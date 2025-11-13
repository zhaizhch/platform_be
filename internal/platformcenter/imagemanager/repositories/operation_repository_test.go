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
	t.Helper()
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

	// Update error path - ensure record has ID so Save issues UPDATE
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE \"image_operations\" SET")).
		WillReturnError(errors.New("update failed"))
	mock.ExpectRollback()
	if err := repo.Update(&models.ImageOperation{ID: id}); err == nil {
		t.Fatalf("expected error when Update fails")
	}

	// GetByID not found
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_operations\" WHERE id = $1 ORDER BY \"image_operations\".\"id\" LIMIT $2")).
		WithArgs("not-exist", sqlmock.AnyArg()).
		WillReturnError(gorm.ErrRecordNotFound)
	if _, err := repo.GetByID("not-exist"); err == nil {
		t.Fatalf("expected error for GetByID not found")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected expectations: %v", err)
	}
}

func TestOperationRepository_SetStatus(t *testing.T) {
	db, mock := setupDBMockForOp(t)
	repoIface, err := NewOperationRepository(db)
	if err != nil {
		t.Fatalf("NewOperationRepository failed: %v", err)
	}
	repo := repoIface.(*operationRepository)

	id := types.MustParseUUID("00000000-0000-0000-0000-00000000b001")
	now := time.Now()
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
		"started_at",
		"updated_at",
		"deleted_at",
		"completed_at",
	}
	rowSuccess := sqlmock.NewRows(cols).AddRow(
		id.String(),
		id.String(),
		int(models.ImageTarget),
		int(models.ImportOp),
		int(models.Pending),
		"msg",
		10,
		100,
		now,
		nil,
		nil,
		nil,
		nil,
	)

	// Success branch sets completed_at
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_operations\" WHERE id = $1 ORDER BY \"image_operations\".\"id\" LIMIT $2")).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(rowSuccess)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE \"image_operations\" SET")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := repo.SetStatus(id.String(), models.Success); err != nil {
		t.Fatalf("SetStatus success branch failed: %v", err)
	}

	// Non-terminal branch leaves completed_at untouched
	rowRunning := sqlmock.NewRows(cols).AddRow(
		id.String(),
		id.String(),
		int(models.ImageTarget),
		int(models.BuildOp),
		int(models.Success),
		"another",
		20,
		200,
		now,
		nil,
		nil,
		nil,
		now,
	)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_operations\" WHERE id = $1 ORDER BY \"image_operations\".\"id\" LIMIT $2")).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(rowRunning)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE \"image_operations\" SET")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := repo.SetStatus(id.String(), models.Running); err != nil {
		t.Fatalf("SetStatus running branch failed: %v", err)
	}

	// Failed branch also sets completed_at
	rowFailed := sqlmock.NewRows(cols).AddRow(
		id.String(),
		id.String(),
		int(models.ImageTarget),
		int(models.CopyOp),
		int(models.Pending),
		"msg",
		30,
		300,
		now,
		nil,
		nil,
		nil,
		nil,
	)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_operations\" WHERE id = $1 ORDER BY \"image_operations\".\"id\" LIMIT $2")).
		WithArgs(id.String(), sqlmock.AnyArg()).
		WillReturnRows(rowFailed)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE \"image_operations\" SET")).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := repo.SetStatus(id.String(), models.FailedOp); err != nil {
		t.Fatalf("SetStatus failed branch failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected expectations: %v", err)
	}
}

func TestOperationRepository_SetStatus_QueryError(t *testing.T) {
	db, mock := setupDBMockForOp(t)
	repoIface, err := NewOperationRepository(db)
	if err != nil {
		t.Fatalf("NewOperationRepository failed: %v", err)
	}
	repo := repoIface.(*operationRepository)

	mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM \"image_operations\" WHERE id = $1 ORDER BY \"image_operations\".\"id\" LIMIT $2")).
		WithArgs("missing", sqlmock.AnyArg()).
		WillReturnError(gorm.ErrRecordNotFound)

	if err := repo.SetStatus("missing", models.Success); err == nil {
		t.Fatalf("expected error when underlying query fails")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected expectations: %v", err)
	}
}

func TestOperationRepository_ListByStatusBefore(t *testing.T) {
	db, mock := setupDBMockForOp(t)
	repoIface, err := NewOperationRepository(db)
	if err != nil {
		t.Fatalf("NewOperationRepository failed: %v", err)
	}
	repo := repoIface.(*operationRepository)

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
		"started_at",
		"updated_at",
		"deleted_at",
		"completed_at",
	}
	baseID := types.MustParseUUID("00000000-0000-0000-0000-00000000c001")
	created := time.Now().Add(-time.Hour)
	before := time.Now()

	// Running branch uses started_at gate
	mock.ExpectQuery(`SELECT \* FROM "image_operations" WHERE status = \$1 AND .*started_at.*< \$2`).
		WithArgs(models.Running, before).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			baseID.String(),
			baseID.String(),
			int(models.ImageTarget),
			int(models.ImportOp),
			int(models.Running),
			"run",
			0,
			1,
			created,
			created,
			nil,
			nil,
			nil,
		))

	ops, err := repo.ListByStatusBefore(models.Running, before)
	if err != nil {
		t.Fatalf("ListByStatusBefore running failed: %v", err)
	}
	if len(ops) != 1 || ops[0].Status != models.Running {
		t.Fatalf("unexpected running results: %+v", ops)
	}

	// Pending branch uses created_at gate
	mock.ExpectQuery(`SELECT \* FROM "image_operations" WHERE status = \$1 AND .*created_at < \$2`).
		WithArgs(models.Pending, before).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			baseID.String(),
			baseID.String(),
			int(models.ImageTarget),
			int(models.BuildOp),
			int(models.Pending),
			"pending",
			0,
			2,
			created,
			nil,
			nil,
			nil,
			nil,
		))

	ops, err = repo.ListByStatusBefore(models.Pending, before)
	if err != nil {
		t.Fatalf("ListByStatusBefore pending failed: %v", err)
	}
	if len(ops) != 1 || ops[0].Status != models.Pending {
		t.Fatalf("unexpected pending results: %+v", ops)
	}

	// Default branch uses updated_at gate
	mock.ExpectQuery(`SELECT \* FROM "image_operations" WHERE status = \$1 AND .*updated_at.*< \$2`).
		WithArgs(models.Success, before).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			baseID.String(),
			baseID.String(),
			int(models.ImageTarget),
			int(models.SaveOp),
			int(models.Success),
			"done",
			0,
			3,
			created,
			nil,
			nil,
			nil,
			nil,
		))

	ops, err = repo.ListByStatusBefore(models.Success, before)
	if err != nil {
		t.Fatalf("ListByStatusBefore success failed: %v", err)
	}
	if len(ops) != 1 || ops[0].Status != models.Success {
		t.Fatalf("unexpected success results: %+v", ops)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected expectations: %v", err)
	}
}

func TestOperationRepository_ListByStatusBefore_Error(t *testing.T) {
	db, mock := setupDBMockForOp(t)
	repoIface, err := NewOperationRepository(db)
	if err != nil {
		t.Fatalf("NewOperationRepository failed: %v", err)
	}
	repo := repoIface.(*operationRepository)

	before := time.Now()
	mock.ExpectQuery(`SELECT \* FROM "image_operations" WHERE status = \$1 AND .*created_at < \$2`).
		WithArgs(models.Pending, before).
		WillReturnError(errors.New("find failed"))

	if _, err := repo.ListByStatusBefore(models.Pending, before); err == nil {
		t.Fatalf("expected error when Find fails")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected expectations: %v", err)
	}
}
