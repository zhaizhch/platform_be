package internalservice

import (
	"errors"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// fakeImageRepo implements repositories.ImageRepository for tests.
type fakeImageRepo struct{}

func (f *fakeImageRepo) ExistsByFQIN(_ string) (bool, error) {
	return false, nil
}

var (
	successID   = types.MustParseUUID("00000000-0000-0000-0000-000000000001")
	dbErrID     = types.MustParseUUID("00000000-0000-0000-0000-000000000002")
	labelsErrID = types.MustParseUUID("00000000-0000-0000-0000-000000000003")
)

func (f *fakeImageRepo) Create(_ *models.Image) error { return nil }
func (f *fakeImageRepo) Update(_ *models.Image) error { return nil }
func (f *fakeImageRepo) SoftDelete(id types.UUID) error {
	if id.IsEmpty() {
		return errors.New("id is empty")
	}
	return nil
}

func (f *fakeImageRepo) GetByID(id types.UUID) (*models.Image, error) {
	if id.IsEmpty() {
		return nil, errors.New("id is empty")
	}
	if id == dbErrID {
		return nil, errors.New("db error")
	}
	// return a simple image for other ids
	return &models.Image{ID: id, OwnerID: "1", OwnerType: types.OwnerTypeUser}, nil
}

func (f *fakeImageRepo) List(_ *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
	return nil, 0, errors.New("not implemented yet")
}

func (f *fakeImageRepo) GetFQIN(id types.UUID) (string, error) {
	if id.IsEmpty() {
		return "", errors.New("id is empty")
	}
	if id == successID {
		return "registry/repo:tag", nil
	}
	return "", errors.New("not found")
}

func (f *fakeImageRepo) UpsertLabelsForImage(imageID types.UUID, _ []*models.ImageLabel) error {
	if imageID.IsEmpty() {
		return errors.New("image ID is required")
	}
	return nil
}

func (f *fakeImageRepo) GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error) {
	if imageID.IsEmpty() {
		return nil, errors.New("image ID is required")
	}
	if imageID == labelsErrID {
		return nil, errors.New("label error")
	}
	return []*models.ImageLabel{{ImageID: imageID, Key: "k", Value: "v"}}, nil
}

func (f *fakeImageRepo) DeleteLabelsForImage(imageID types.UUID) error {
	if imageID.IsEmpty() {
		return errors.New("image ID is required")
	}
	return nil
}
func (f *fakeImageRepo) Begin() *gorm.DB                               { return &gorm.DB{} }
func (f *fakeImageRepo) SetStatus(_ types.UUID, _ models.Status) error { return nil }

// fakeOpRepo implements repositories.OperationRepository for tests.
type fakeOpRepo struct{}

func (f *fakeOpRepo) Create(_ *models.ImageOperation) error { return nil }
func (f *fakeOpRepo) Update(_ *models.ImageOperation) error { return nil }
func (f *fakeOpRepo) GetByID(_ string) (*models.ImageOperation, error) {
	return nil, errors.New("not found")
}
func (f *fakeOpRepo) SetStatus(_ string, _ models.OpStatus) error { return nil }
func (f *fakeOpRepo) ListByStatusBefore(_ models.OpStatus, _ time.Time) ([]*models.ImageOperation, error) {
	return nil, nil
}

func TestInternalService_GetImage(t *testing.T) {
	imgRepo := &fakeImageRepo{}
	opRepo := &fakeOpRepo{}
	svc, err := NewInternalService(imgRepo, opRepo)
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	// empty id
	if _, _, err := svc.GetImage(types.UUID{}); err == nil {
		t.Fatalf("expected error for empty id")
	}

	// db error path
	if _, _, err := svc.GetImage(dbErrID); err == nil || err.Error() != "db error" {
		t.Fatalf("expected db error, got: %v", err)
	}

	// labels error path
	if _, _, err := svc.GetImage(labelsErrID); err == nil || err.Error() != "label error" {
		t.Fatalf("expected label error, got: %v", err)
	}

	// success path
	img, labels, err := svc.GetImage(successID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if img == nil || img.ID != successID {
		t.Fatalf("unexpected image returned: %v", img)
	}
	if len(labels) != 1 || labels[0].Key != "k" {
		t.Fatalf("unexpected labels: %v", labels)
	}
}

func TestInternalService_GetFQIN(t *testing.T) {
	imgRepo := &fakeImageRepo{}
	opRepo := &fakeOpRepo{}
	svc, err := NewInternalService(imgRepo, opRepo)
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	if _, err := svc.GetFQIN(types.UUID{}); err == nil {
		t.Fatalf("expected error for empty id")
	}

	fqin, err := svc.GetFQIN(successID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fqin != "registry/repo:tag" {
		t.Fatalf("unexpected fqin: %s", fqin)
	}
}

func TestInternalService_NotImplementedStubs(t *testing.T) {
	imgRepo := &fakeImageRepo{}
	opRepo := &fakeOpRepo{}
	svc, err := NewInternalService(imgRepo, opRepo)
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	if _, _, err := svc.ListImages(&repositories.ImageFilter{}, 0, 0); err == nil || err.Error() == "" {
		t.Fatalf("expected not implemented error for ListImages, got: %v", err)
	}
}

func TestNewInternalService_NilRepos(t *testing.T) {
	// nil imageRepo
	if _, err := NewInternalService(nil, &fakeOpRepo{}); err == nil {
		t.Fatalf("expected error when imageRepo is nil")
	}
	// nil opRepo
	if _, err := NewInternalService(&fakeImageRepo{}, nil); err == nil {
		t.Fatalf("expected error when opRepo is nil")
	}
}

func TestGetFQIN_NotFound(t *testing.T) {
	imgRepo := &fakeImageRepo{}
	opRepo := &fakeOpRepo{}
	svc, err := NewInternalService(imgRepo, opRepo)
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}

	if _, err := svc.GetFQIN(dbErrID); err == nil {
		t.Fatalf("expected not found error for GetFQIN with dbErrID")
	}
}

// ---- SQLMock-backed repo to drive CreateImage paths ----
type sqlmockImageRepo struct{ db *gorm.DB }

func (r *sqlmockImageRepo) ExistsByFQIN(_ string) (bool, error) {
	return false, nil
}

func newSQLMockImageRepo(t *testing.T) (*sqlmockImageRepo, sqlmock.Sqlmock) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	gdb, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB, PreferSimpleProtocol: true}), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open gorm with sqlmock: %v", err)
	}
	return &sqlmockImageRepo{db: gdb}, mock
}

// Implement the interface methods (unused by CreateImage except Begin)
func (r *sqlmockImageRepo) Begin() *gorm.DB               { return r.db.Begin() }
func (r *sqlmockImageRepo) Create(_ *models.Image) error  { return nil }
func (r *sqlmockImageRepo) Update(_ *models.Image) error  { return nil }
func (r *sqlmockImageRepo) SoftDelete(_ types.UUID) error { return nil }
func (r *sqlmockImageRepo) GetByID(id types.UUID) (*models.Image, error) {
	return &models.Image{ID: id}, nil
}

func (r *sqlmockImageRepo) List(_ *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
	return nil, 0, errors.New("not implemented yet")
}

func (r *sqlmockImageRepo) GetFQIN(_ types.UUID) (string, error) {
	return "", errors.New("not implemented")
}

func (r *sqlmockImageRepo) UpsertLabelsForImage(_ types.UUID, _ []*models.ImageLabel) error {
	return nil
}

func (r *sqlmockImageRepo) GetLabelsForImage(_ types.UUID) ([]*models.ImageLabel, error) {
	return nil, nil
}
func (r *sqlmockImageRepo) DeleteLabelsForImage(_ types.UUID) error       { return nil }
func (r *sqlmockImageRepo) SetStatus(_ types.UUID, _ models.Status) error { return nil }

// Helpers to build a standard CreateImage request
func stdCreateReq() *CreateImageRequest {
	return &CreateImageRequest{
		Name:           "test-image",
		Tag:            "v1.0",
		From:           "source-fqin",
		UsedFor:        []string{"common", "inference"},
		Description:    "Test image",
		Labels:         []*models.ImageLabel{{Key: "env", Value: "test"}},
		SourceType:     models.Import,
		CreatorID:      123,
		OwnerID:        "456",
		OwnerType:      types.OwnerTypeUser,
		ProjectID:      types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
		OrganizationID: types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
		ClusterID:      types.MustParseUUID("00000000-0000-0000-0000-000000000003"),
	}
}

func TestCreateImage_SQLMock_Success(t *testing.T) {
	repo, mock := newSQLMockImageRepo(t)
	opRepo := &fakeOpRepo{}
	svc, err := NewInternalService(repo, opRepo)
	if err != nil {
		t.Fatalf("NewInternalService error: %v", err)
	}

	// Expect transaction begin
	mock.ExpectBegin()
	// Image insert (RETURNING id)
	mock.ExpectQuery("(?i)^INSERT ").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("11111111-1111-1111-1111-111111111111"))
	// Label insert(s)
	mock.ExpectQuery("(?i)^INSERT ").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	// Operation insert (no RETURNING, so Exec)
	mock.ExpectExec("(?i)^INSERT ").
		WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))
	// Commit
	mock.ExpectCommit()

	img, opID, err := svc.CreateImage(stdCreateReq())
	if err != nil {
		t.Fatalf("CreateImage returned error: %v", err)
	}
	if img == nil || opID == "" {
		t.Fatalf("expected image and opID, got img=%v opID=%q", img, opID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestCreateImage_SQLMock_NoLabels(t *testing.T) {
	repo, mock := newSQLMockImageRepo(t)
	opRepo := &fakeOpRepo{}
	svc, err := NewInternalService(repo, opRepo)
	if err != nil {
		t.Fatalf("NewInternalService error: %v", err)
	}

	req := stdCreateReq()
	req.Labels = nil

	mock.ExpectBegin()
	mock.ExpectQuery("(?i)^INSERT ").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"))
	// No label insert expected
	mock.ExpectExec("(?i)^INSERT ").
		WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if _, _, err := svc.CreateImage(req); err != nil {
		t.Fatalf("CreateImage error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestCreateImage_SQLMock_ImageCreateError(t *testing.T) {
	repo, mock := newSQLMockImageRepo(t)
	opRepo := &fakeOpRepo{}
	svc, _ := NewInternalService(repo, opRepo)

	mock.ExpectBegin()
	mock.ExpectQuery("(?i)^INSERT ").WillReturnError(errors.New("image create failed"))
	mock.ExpectRollback()

	if _, _, err := svc.CreateImage(stdCreateReq()); err == nil {
		t.Fatalf("expected error for image create failure")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestCreateImage_SQLMock_LabelCreateError(t *testing.T) {
	repo, mock := newSQLMockImageRepo(t)
	opRepo := &fakeOpRepo{}
	svc, _ := NewInternalService(repo, opRepo)

	mock.ExpectBegin()
	// image ok
	mock.ExpectQuery("(?i)^INSERT ").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("11111111-1111-1111-1111-111111111111"))
	// label fails
	mock.ExpectQuery("(?i)^INSERT ").WillReturnError(errors.New("label create failed"))
	mock.ExpectRollback()

	if _, _, err := svc.CreateImage(stdCreateReq()); err == nil {
		t.Fatalf("expected error for label create failure")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestCreateImage_SQLMock_OperationCreateError(t *testing.T) {
	repo, mock := newSQLMockImageRepo(t)
	opRepo := &fakeOpRepo{}
	svc, _ := NewInternalService(repo, opRepo)

	mock.ExpectBegin()
	mock.ExpectQuery("(?i)^INSERT ").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("11111111-1111-1111-1111-111111111111"))
	mock.ExpectQuery("(?i)^INSERT ").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	// operation fails (Exec)
	mock.ExpectExec("(?i)^INSERT ").
		WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).
		WillReturnError(errors.New("operation create failed"))
	mock.ExpectRollback()

	if _, _, err := svc.CreateImage(stdCreateReq()); err == nil {
		t.Fatalf("expected error for op create failure")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestCreateImage_SQLMock_CommitError(t *testing.T) {
	repo, mock := newSQLMockImageRepo(t)
	opRepo := &fakeOpRepo{}
	svc, _ := NewInternalService(repo, opRepo)

	mock.ExpectBegin()
	mock.ExpectQuery("(?i)^INSERT ").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("11111111-1111-1111-1111-111111111111"))
	mock.ExpectQuery("(?i)^INSERT ").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec("(?i)^INSERT ").
		WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit().WillReturnError(errors.New("commit failed"))

	if _, _, err := svc.CreateImage(stdCreateReq()); err == nil {
		t.Fatalf("expected commit error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
