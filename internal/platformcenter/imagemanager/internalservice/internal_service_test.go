package internalservice

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"

	"github.com/DATA-DOG/go-sqlmock"
	"go.uber.org/zap/zaptest"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type stubImageRepo struct {
	beginFn        func() *gorm.DB
	createFn       func(*models.Image) error
	updateFn       func(*models.Image) error
	softDeleteFn   func(types.UUID) error
	getByIDFn      func(types.UUID) (*models.Image, error)
	listFn         func(*repositories.ImageFilter, int, int) ([]*models.Image, int, error)
	aggregateFn    func(*repositories.ImageFilter) (*repositories.ImageStatistics, error)
	existsFn       func(string) (bool, error)
	setStatusFn    func(types.UUID, models.Status) error
	upsertLabelsFn func(types.UUID, []*models.ImageLabel) error
	getLabelsFn    func(types.UUID) ([]*models.ImageLabel, error)
	deleteLabelsFn func(types.UUID) error
}

func (s *stubImageRepo) Begin() *gorm.DB {
	if s.beginFn != nil {
		return s.beginFn()
	}
	return nil
}

func (s *stubImageRepo) Create(img *models.Image) error {
	if s.createFn != nil {
		return s.createFn(img)
	}
	return nil
}

func (s *stubImageRepo) Update(img *models.Image) error {
	if s.updateFn != nil {
		return s.updateFn(img)
	}
	return nil
}

func (s *stubImageRepo) SoftDelete(id types.UUID) error {
	if s.softDeleteFn != nil {
		return s.softDeleteFn(id)
	}
	return nil
}

func (s *stubImageRepo) GetByID(id types.UUID) (*models.Image, error) {
	if s.getByIDFn != nil {
		return s.getByIDFn(id)
	}
	return nil, nil
}

func (s *stubImageRepo) List(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
	if s.listFn != nil {
		return s.listFn(filter, offset, limit)
	}
	return nil, 0, nil
}

func (s *stubImageRepo) AggregateStatistics(filter *repositories.ImageFilter) (*repositories.ImageStatistics, error) {
	if s.aggregateFn != nil {
		return s.aggregateFn(filter)
	}
	return nil, nil
}

func (s *stubImageRepo) ExistsByFQIN(fqin string) (bool, error) {
	if s.existsFn != nil {
		return s.existsFn(fqin)
	}
	return false, nil
}

func (s *stubImageRepo) SetStatus(id types.UUID, status models.Status) error {
	if s.setStatusFn != nil {
		return s.setStatusFn(id, status)
	}
	return nil
}

func (s *stubImageRepo) UpsertLabelsForImage(id types.UUID, labels []*models.ImageLabel) error {
	if s.upsertLabelsFn != nil {
		return s.upsertLabelsFn(id, labels)
	}
	return nil
}

func (s *stubImageRepo) GetLabelsForImage(id types.UUID) ([]*models.ImageLabel, error) {
	if s.getLabelsFn != nil {
		return s.getLabelsFn(id)
	}
	return nil, nil
}

func (s *stubImageRepo) DeleteLabelsForImage(id types.UUID) error {
	if s.deleteLabelsFn != nil {
		return s.deleteLabelsFn(id)
	}
	return nil
}

type stubOperationRepo struct {
	createFn           func(*models.ImageOperation) error
	updateFn           func(*models.ImageOperation) error
	getByIDFn          func(string) (*models.ImageOperation, error)
	setStatusFn        func(string, models.OpStatus) error
	listByStatusBefore func(models.OpStatus, time.Time) ([]*models.ImageOperation, error)
}

func (s *stubOperationRepo) Create(op *models.ImageOperation) error {
	if s.createFn != nil {
		return s.createFn(op)
	}
	return nil
}

func (s *stubOperationRepo) Update(op *models.ImageOperation) error {
	if s.updateFn != nil {
		return s.updateFn(op)
	}
	return nil
}

func (s *stubOperationRepo) GetByID(id string) (*models.ImageOperation, error) {
	if s.getByIDFn != nil {
		return s.getByIDFn(id)
	}
	return nil, nil
}

func (s *stubOperationRepo) SetStatus(id string, status models.OpStatus) error {
	if s.setStatusFn != nil {
		return s.setStatusFn(id, status)
	}
	return nil
}

func (s *stubOperationRepo) ListByStatusBefore(status models.OpStatus, before time.Time) ([]*models.ImageOperation, error) {
	if s.listByStatusBefore != nil {
		return s.listByStatusBefore(status, before)
	}
	return nil, nil
}

func mustNewService(t *testing.T, img repositories.ImageRepository, op repositories.OperationRepository) InternalService {
	t.Helper()
	svc, err := NewInternalService(img, op)
	if err != nil {
		t.Fatalf("failed to create service: %v", err)
	}
	return svc
}

func buildCreateRequest() *CreateImageRequest {
	return &CreateImageRequest{
		Name:           "demo",
		Tag:            "v1",
		From:           "source",
		UsedFor:        []string{"common", "training"},
		Description:    "desc",
		Labels:         []*models.ImageLabel{{Key: "k1", Value: "v1"}, {Key: "k2", Value: "v2"}},
		SourceType:     models.Import,
		CreatorID:      21,
		OwnerID:        "owner",
		OwnerType:      types.OwnerTypeUser,
		ProjectID:      types.NewUUID(),
		OrganizationID: types.NewUUID(),
		ClusterID:      types.NewUUID(),
		Size:           2048,
	}
}

func newSQLMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, *sql.DB) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	gdb, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	if err != nil {
		sqlDB.Close()
		t.Fatalf("failed to open gorm with sqlmock: %v", err)
	}
	return gdb, mock, sqlDB
}

func timestampRows() *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(now, now)
}

func labelRows(id int64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id"}).AddRow(id)
}

const operationExecArgCount = 13

func withAnyExecArgs(e *sqlmock.ExpectedExec) *sqlmock.ExpectedExec {
	args := make([]driver.Value, operationExecArgCount)
	for i := range args {
		args[i] = sqlmock.AnyArg()
	}
	return e.WithArgs(args...)
}

func TestNewInternalService(t *testing.T) {
	if _, err := NewInternalService(nil, &stubOperationRepo{}); err == nil {
		t.Fatalf("expected error when image repo is nil")
	}
	if _, err := NewInternalService(&stubImageRepo{}, nil); err == nil {
		t.Fatalf("expected error when operation repo is nil")
	}
	if _, err := NewInternalService(&stubImageRepo{}, &stubOperationRepo{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInternalServiceExistsByFQIN(t *testing.T) {
	hit := false
	imgRepo := &stubImageRepo{existsFn: func(f string) (bool, error) {
		hit = true
		if f == "exists" {
			return true, nil
		}
		return false, errors.New("boom")
	}}
	svc := mustNewService(t, imgRepo, &stubOperationRepo{})
	exists, err := svc.ExistsByFQIN("exists")
	if err != nil || !exists || !hit {
		t.Fatalf("unexpected result: exists=%v err=%v hit=%v", exists, err, hit)
	}
	if _, err := svc.ExistsByFQIN("missing"); err == nil {
		t.Fatalf("expected error for missing fqIN")
	}
}

func TestCreateImageFromShare(t *testing.T) {
	t.Run("success with labels", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})
		newImg := &models.Image{ID: types.NewUUID(), CreatorID: 42, OwnerID: "owner", OwnerType: types.OwnerTypeUser, Name: "n", Tag: "t"}
		labels := []*models.ImageLabel{{Key: "k", Value: "v"}}
		origin := types.NewUUID()

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(1))
		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`)).
			WithArgs(
				sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		created, opID, err := svc.CreateImageFromShare(newImg, labels, origin)
		if err != nil {
			t.Fatalf("CreateImageFromShare failed: %v", err)
		}
		if created.Type != models.Custom || created.Status != models.Copying || created.SourceType != models.Copy {
			t.Fatalf("unexpected image fields: %+v", created)
		}
		if created.SourceFrom != origin.String() {
			t.Fatalf("expected SourceFrom to be origin id")
		}
		if opID == "" {
			t.Fatalf("expected operation id")
		}
		if labels[0].ImageID != newImg.ID {
			t.Fatalf("expected label image id to be set")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("image create error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		sentinel := errors.New("create image err")
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnError(sentinel)
		mock.ExpectRollback()

		_, _, err := svc.CreateImageFromShare(&models.Image{ID: types.NewUUID(), CreatorID: 1, OwnerID: "o", OwnerType: types.OwnerTypeUser}, nil, types.NewUUID())
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("label create error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		sentinel := errors.New("label create err")
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnError(sentinel)
		mock.ExpectRollback()

		_, _, err := svc.CreateImageFromShare(&models.Image{ID: types.NewUUID(), CreatorID: 1, OwnerID: "o", OwnerType: types.OwnerTypeUser}, []*models.ImageLabel{{Key: "k", Value: "v"}}, types.NewUUID())
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("operation create error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		sentinel := errors.New("operation create err")
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnError(sentinel)
		mock.ExpectRollback()

		_, _, err := svc.CreateImageFromShare(&models.Image{ID: types.NewUUID(), CreatorID: 1, OwnerID: "o", OwnerType: types.OwnerTypeUser}, nil, types.NewUUID())
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("commit error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		sentinel := errors.New("commit err")
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit().WillReturnError(sentinel)

		_, _, err := svc.CreateImageFromShare(&models.Image{ID: types.NewUUID(), CreatorID: 1, OwnerID: "o", OwnerType: types.OwnerTypeUser}, nil, types.NewUUID())
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})
}

func TestCreateImage(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})
		req := buildCreateRequest()

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(1))
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(2))
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		img, opID, err := svc.CreateImage(req)
		if err != nil {
			t.Fatalf("CreateImage failed: %v", err)
		}
		if img == nil || img.Status != models.Importing || img.Type != models.Custom {
			t.Fatalf("unexpected image: %+v", img)
		}
		if img.Fqin == "" || img.ID.IsEmpty() {
			t.Fatalf("expected image id and fqin to be set")
		}
		for _, label := range req.Labels {
			if label.ImageID != img.ID {
				t.Fatalf("label image id not set: %+v", label)
			}
		}
		if opID == "" {
			t.Fatalf("expected operation id")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("save source uses saving status", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})
		req := buildCreateRequest()
		req.SourceType = models.Save

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(1))
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(2))
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		img, _, err := svc.CreateImage(req)
		if err != nil {
			t.Fatalf("CreateImage failed: %v", err)
		}
		if img == nil || img.Status != models.Saving {
			t.Fatalf("expected saving image status, got %+v", img)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("image insert error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		sentinel := errors.New("image insert failed")
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnError(sentinel)
		mock.ExpectRollback()

		_, _, err := svc.CreateImage(buildCreateRequest())
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("label insert error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		sentinel := errors.New("label insert failed")
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnError(sentinel)
		mock.ExpectRollback()

		_, _, err := svc.CreateImage(buildCreateRequest())
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("operation insert error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		sentinel := errors.New("operation insert failed")
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(1))
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(2))
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnError(sentinel)
		mock.ExpectRollback()

		_, _, err := svc.CreateImage(buildCreateRequest())
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("commit error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		sentinel := errors.New("commit failed")
		imgRepo := &stubImageRepo{beginFn: func() *gorm.DB { return gdb.Begin() }}
		svc := mustNewService(t, imgRepo, &stubOperationRepo{})

		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "images"`)).WillReturnRows(timestampRows())
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(1))
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "image_labels"`)).WillReturnRows(labelRows(2))
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit().WillReturnError(sentinel)

		_, _, err := svc.CreateImage(buildCreateRequest())
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected sentinel error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})
}

func TestOperationTypeForSourceType(t *testing.T) {
	tests := []struct {
		name       string
		sourceType models.SourceType
		want       models.OperationType
	}{
		{name: "import defaults to import op", sourceType: models.Import, want: models.ImportOp},
		{name: "save maps to save op", sourceType: models.Save, want: models.SaveOp},
		{name: "copy maps to copy op", sourceType: models.Copy, want: models.CopyOp},
		{name: "build maps to build op", sourceType: models.Build, want: models.BuildOp},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := operationTypeForSourceType(tt.sourceType); got != tt.want {
				t.Fatalf("operationTypeForSourceType(%v) = %v, want %v", tt.sourceType, got, tt.want)
			}
		})
	}
}

func TestOperationMessageForSourceType(t *testing.T) {
	t.Run("save stores exclude paths", func(t *testing.T) {
		message, err := operationMessageForSourceType(models.Save, []string{"/data", "/workspace"})
		if err != nil {
			t.Fatalf("operationMessageForSourceType failed: %v", err)
		}

		var metadata saveOperationMetadata
		if err := json.Unmarshal([]byte(message), &metadata); err != nil {
			t.Fatalf("failed to decode save operation metadata: %v", err)
		}
		if len(metadata.ExcludePaths) != 2 || metadata.ExcludePaths[0] != "/data" {
			t.Fatalf("unexpected save metadata: %+v", metadata)
		}
	})

	t.Run("non save leaves message empty", func(t *testing.T) {
		message, err := operationMessageForSourceType(models.Import, []string{"/data"})
		if err != nil {
			t.Fatalf("operationMessageForSourceType failed: %v", err)
		}
		if message != "" {
			t.Fatalf("expected empty message, got %q", message)
		}
	})
}

func TestGetImage(t *testing.T) {
	imgID := types.NewUUID()
	baseImage := &models.Image{ID: imgID, Status: models.Active}
	labels := []*models.ImageLabel{{Key: "a", Value: "1"}}
	repo := &stubImageRepo{
		getByIDFn: func(id types.UUID) (*models.Image, error) {
			if id == imgID {
				return baseImage, nil
			}
			return nil, errors.New("not found")
		},
		getLabelsFn: func(id types.UUID) ([]*models.ImageLabel, error) {
			if id == imgID {
				return labels, nil
			}
			return nil, errors.New("labels missing")
		},
	}
	svc := mustNewService(t, repo, &stubOperationRepo{})

	if _, _, err := svc.GetImage(types.UUID{}); err == nil {
		t.Fatalf("expected error for empty id")
	}

	if _, _, err := svc.GetImage(types.NewUUID()); err == nil {
		t.Fatalf("expected error when image lookup fails")
	}

	repo.getLabelsFn = func(types.UUID) ([]*models.ImageLabel, error) {
		return nil, errors.New("labels fail")
	}
	if _, _, err := svc.GetImage(imgID); err == nil {
		t.Fatalf("expected error when labels fetch fails")
	}

	repo.getLabelsFn = func(types.UUID) ([]*models.ImageLabel, error) { return labels, nil }
	gotImage, gotLabels, err := svc.GetImage(imgID)
	if err != nil || gotImage != baseImage || len(gotLabels) != 1 {
		t.Fatalf("unexpected success result: img=%+v labels=%+v err=%v", gotImage, gotLabels, err)
	}
}

func TestListImages(t *testing.T) {
	wantImages := []*models.Image{{Name: "one"}}
	repo := &stubImageRepo{listFn: func(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
		if filter == nil || offset != 1 || limit != 2 {
			return nil, 0, errors.New("bad args")
		}
		return wantImages, 10, nil
	}}
	svc := mustNewService(t, repo, &stubOperationRepo{})
	images, total, err := svc.ListImages(&repositories.ImageFilter{}, 1, 2)
	if err != nil || total != 10 || len(images) != 1 {
		t.Fatalf("unexpected list result: images=%v total=%d err=%v", images, total, err)
	}
}

func TestAggregateImageStatistics(t *testing.T) {
	stats := &repositories.ImageStatistics{OwnerTypeCounts: map[types.OwnerType]int32{types.OwnerTypePlatform: 3}}
	repo := &stubImageRepo{aggregateFn: func(_ *repositories.ImageFilter) (*repositories.ImageStatistics, error) {
		return stats, nil
	}}
	svc := mustNewService(t, repo, &stubOperationRepo{})
	got, err := svc.AggregateImageStatistics(&repositories.ImageFilter{})
	if err != nil || got != stats {
		t.Fatalf("unexpected stats result: %+v err=%v", got, err)
	}
}

func TestUpdateImageMetadata(t *testing.T) {
	imgID := types.NewUUID()
	target := &models.Image{ID: imgID, Description: "old"}
	repo := &stubImageRepo{
		getByIDFn: func(id types.UUID) (*models.Image, error) {
			if id == imgID {
				return target, nil
			}
			return nil, errors.New("missing")
		},
		updateFn: func(img *models.Image) error {
			if img.Description == "new" {
				return nil
			}
			return errors.New("unexpected description")
		},
		upsertLabelsFn: func(id types.UUID, labels []*models.ImageLabel) error {
			if id != imgID || len(labels) != 1 {
				return errors.New("bad labels")
			}
			return nil
		},
	}
	svc := mustNewService(t, repo, &stubOperationRepo{})
	if err := svc.UpdateImageMetadata(types.NewUUID(), nil, nil); err == nil {
		t.Fatalf("expected error when image missing")
	}
	desc := "new"
	if err := svc.UpdateImageMetadata(imgID, &desc, []*models.ImageLabel{{Key: "a", Value: "1"}}); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	repo.updateFn = func(*models.Image) error { return errors.New("update fail") }
	if err := svc.UpdateImageMetadata(imgID, &desc, nil); err == nil {
		t.Fatalf("expected update failure")
	}
	repo.updateFn = nil
	repo.upsertLabelsFn = func(types.UUID, []*models.ImageLabel) error { return errors.New("upsert fail") }
	if err := svc.UpdateImageMetadata(imgID, nil, nil); err == nil {
		t.Fatalf("expected upsert failure")
	}
}

func TestSetImageStatus(t *testing.T) {
	called := false
	repo := &stubImageRepo{setStatusFn: func(id types.UUID, status models.Status) error {
		_ = id
		called = true
		if status != models.Active {
			return errors.New("unexpected status")
		}
		return nil
	}}
	svc := mustNewService(t, repo, &stubOperationRepo{})
	if err := svc.SetImageStatus(types.NewUUID(), models.Active); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatalf("expected set status to be called")
	}
}

func TestSetOperationStatus(t *testing.T) {
	var capturedID string
	repo := &stubOperationRepo{setStatusFn: func(id string, status models.OpStatus) error {
		capturedID = id
		if status != models.Success {
			return errors.New("unexpected status")
		}
		return nil
	}}
	svc := mustNewService(t, &stubImageRepo{}, repo)
	logger := zaptest.NewLogger(t).Sugar()
	if err := svc.SetOperationStatus("op", models.Success, logger); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedID != "op" {
		t.Fatalf("expected repo to receive op id")
	}
	repo.setStatusFn = func(string, models.OpStatus) error { return errors.New("fail") }
	if err := svc.SetOperationStatus("op", models.Success, logger); err == nil {
		t.Fatalf("expected error when repo fails")
	}
}

func TestGetLabelsForImage(t *testing.T) {
	labels := []*models.ImageLabel{{Key: "k", Value: "v"}}
	repo := &stubImageRepo{getLabelsFn: func(types.UUID) ([]*models.ImageLabel, error) { return labels, nil }}
	svc := mustNewService(t, repo, &stubOperationRepo{})
	got, err := svc.GetLabelsForImage(types.NewUUID())
	if err != nil || len(got) != 1 {
		t.Fatalf("unexpected labels result: %v err=%v", got, err)
	}
}

func TestListImagesByOwner(t *testing.T) {
	t.Run("project scope", func(t *testing.T) {
		var captured *repositories.ImageFilter
		repo := &stubImageRepo{listFn: func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
			captured = filter
			return nil, 0, nil
		}}
		svc := mustNewService(t, repo, &stubOperationRepo{})
		_, err := svc.ListImagesByOwner("user", "owner", "project", types.NewUUID().String())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if captured == nil || captured.OwnerID != "owner" || captured.OwnerType != types.OwnerTypeUser {
			t.Fatalf("unexpected filter: %+v", captured)
		}
		if captured.ProjectID.IsEmpty() {
			t.Fatalf("expected project id to be set")
		}
		if len(captured.Types) != 1 || captured.Types[0] != models.Custom {
			t.Fatalf("expected custom type filter")
		}
	})

	t.Run("organization scope", func(t *testing.T) {
		orgID := types.NewUUID()
		var captured *repositories.ImageFilter
		repo := &stubImageRepo{listFn: func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
			captured = filter
			return nil, 0, nil
		}}
		svc := mustNewService(t, repo, &stubOperationRepo{})
		_, err := svc.ListImagesByOwner("platform", "root", "organization", orgID.String())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if captured == nil || captured.OrganizationID != orgID {
			t.Fatalf("expected organization id to be set: %+v", captured)
		}
		if captured.OwnerType != types.OwnerTypePlatform {
			t.Fatalf("expected owner type platform")
		}
	})

	t.Run("platform scope", func(t *testing.T) {
		var captured *repositories.ImageFilter
		repo := &stubImageRepo{listFn: func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
			captured = filter
			return []*models.Image{{Name: "x"}}, 1, nil
		}}
		svc := mustNewService(t, repo, &stubOperationRepo{})
		images, err := svc.ListImagesByOwner("platform", "root", "platform", "")
		if err != nil || len(images) != 1 {
			t.Fatalf("unexpected result: images=%v err=%v", images, err)
		}
		if captured == nil || !captured.ProjectID.IsEmpty() || !captured.OrganizationID.IsEmpty() {
			t.Fatalf("expected no scope ids: %+v", captured)
		}
	})
}

func TestListPlatformCustomImages(t *testing.T) {
	var capturedFilter *repositories.ImageFilter
	repo := &stubImageRepo{listFn: func(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
		capturedFilter = filter
		if offset != 0 || limit != 10000 {
			return nil, 0, errors.New("bad pagination")
		}
		return []*models.Image{{Name: "demo"}}, 1, nil
	}}
	svc := mustNewService(t, repo, &stubOperationRepo{})
	images, err := svc.ListPlatformCustomImages()
	if err != nil || len(images) != 1 {
		t.Fatalf("unexpected result: %v err=%v", images, err)
	}
	if capturedFilter == nil || capturedFilter.OwnerType != types.OwnerTypePlatform {
		t.Fatalf("unexpected filter: %+v", capturedFilter)
	}
	if len(capturedFilter.Types) != 1 || capturedFilter.Types[0] != models.Custom {
		t.Fatalf("expected filter types to include custom")
	}
}

func TestDeleteImage(t *testing.T) {
	imgID := types.NewUUID()
	base := &models.Image{ID: imgID, Type: models.Custom, Status: models.Active, CreatorID: 99}

	t.Run("image lookup error", func(t *testing.T) {
		repo := &stubImageRepo{getByIDFn: func(types.UUID) (*models.Image, error) { return nil, errors.New("missing") }}
		svc := mustNewService(t, repo, &stubOperationRepo{})
		_, code, err := svc.DeleteImage(imgID, false)
		if err == nil || code != codes.ImageNotFound {
			t.Fatalf("expected not found code, got code=%+v err=%v", code, err)
		}
	})

	t.Run("not custom", func(t *testing.T) {
		repo := &stubImageRepo{getByIDFn: func(types.UUID) (*models.Image, error) {
			clone := *base
			clone.Type = models.Stock
			return &clone, nil
		}}
		svc := mustNewService(t, repo, &stubOperationRepo{})
		_, code, err := svc.DeleteImage(imgID, false)
		if err == nil || code != codes.ImageNotCustom {
			t.Fatalf("expected not custom code, got code=%+v err=%v", code, err)
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		repo := &stubImageRepo{getByIDFn: func(types.UUID) (*models.Image, error) {
			clone := *base
			clone.Status = models.Copying
			return &clone, nil
		}}
		svc := mustNewService(t, repo, &stubOperationRepo{})
		_, code, err := svc.DeleteImage(imgID, false)
		if err == nil || code != codes.ImageNotInActiveOrFailedState {
			t.Fatalf("expected status code, got code=%+v err=%v", code, err)
		}
	})

	t.Run("begin nil", func(t *testing.T) {
		repo := &stubImageRepo{getByIDFn: func(types.UUID) (*models.Image, error) { return base, nil }}
		svc := mustNewService(t, repo, &stubOperationRepo{})
		_, code, err := svc.DeleteImage(imgID, true)
		if err == nil || code != codes.ImageOperationCreateFailed {
			t.Fatalf("expected begin nil failure, got code=%+v err=%v", code, err)
		}
	})

	t.Run("begin error", func(t *testing.T) {
		repo := &stubImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return base, nil },
			beginFn:   func() *gorm.DB { return &gorm.DB{Error: errors.New("begin err")} },
		}
		svc := mustNewService(t, repo, &stubOperationRepo{})
		_, code, err := svc.DeleteImage(imgID, true)
		if err == nil || code != codes.ImageOperationCreateFailed {
			t.Fatalf("expected begin error failure, got code=%+v err=%v", code, err)
		}
	})

	t.Run("operation insert error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		repo := &stubImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return base, nil },
			beginFn:   func() *gorm.DB { return gdb.Begin() },
		}
		svc := mustNewService(t, repo, &stubOperationRepo{})

		mock.ExpectBegin()
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnError(errors.New("insert"))
		mock.ExpectRollback()

		_, code, err := svc.DeleteImage(imgID, true)
		if err == nil || code != codes.ImageOperationCreateFailed {
			t.Fatalf("expected operation insert failure, got code=%+v err=%v", code, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("label delete error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		repo := &stubImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return base, nil },
			beginFn:   func() *gorm.DB { return gdb.Begin() },
		}
		svc := mustNewService(t, repo, &stubOperationRepo{})

		mock.ExpectBegin()
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM "image_labels"`)).WithArgs(imgID.String()).WillReturnError(errors.New("delete"))
		mock.ExpectRollback()

		_, code, err := svc.DeleteImage(imgID, true)
		if err == nil || code != codes.ImageLabelDeleteFailed {
			t.Fatalf("expected label delete failure, got code=%+v err=%v", code, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("status update error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		repo := &stubImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return base, nil },
			beginFn:   func() *gorm.DB { return gdb.Begin() },
		}
		svc := mustNewService(t, repo, &stubOperationRepo{})

		mock.ExpectBegin()
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM "image_labels"`)).WithArgs(imgID.String()).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(regexp.QuoteMeta(`UPDATE "images"`)).WillReturnError(errors.New("update"))
		mock.ExpectRollback()

		_, code, err := svc.DeleteImage(imgID, true)
		if err == nil || code != codes.ImageStatusUpdateFailed {
			t.Fatalf("expected status update failure, got code=%+v err=%v", code, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("commit error", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		repo := &stubImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return base, nil },
			beginFn:   func() *gorm.DB { return gdb.Begin() },
		}
		svc := mustNewService(t, repo, &stubOperationRepo{})

		mock.ExpectBegin()
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM "image_labels"`)).WithArgs(imgID.String()).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(regexp.QuoteMeta(`UPDATE "images"`)).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit().WillReturnError(errors.New("commit"))

		_, code, err := svc.DeleteImage(imgID, true)
		if err == nil || code != codes.ImageStatusUpdateFailed {
			t.Fatalf("expected commit failure, got code=%+v err=%v", code, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("success", func(t *testing.T) {
		gdb, mock, sqlDB := newSQLMockDB(t)
		defer sqlDB.Close()
		repo := &stubImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return base, nil },
			beginFn:   func() *gorm.DB { return gdb.Begin() },
		}
		svc := mustNewService(t, repo, &stubOperationRepo{})

		mock.ExpectBegin()
		withAnyExecArgs(mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "image_operations"`))).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM "image_labels"`)).WithArgs(imgID.String()).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(regexp.QuoteMeta(`UPDATE "images"`)).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		opID, code, err := svc.DeleteImage(imgID, true)
		if err != nil || code != (codes.ErrorCode{}) || opID == "" {
			t.Fatalf("unexpected success result: op=%s code=%+v err=%v", opID, code, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})
}
