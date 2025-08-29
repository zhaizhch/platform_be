package internalservice

import (
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
)

// fakeImageRepo implements repositories.ImageRepository for tests.
type fakeImageRepo struct{}

var (
	successID   = types.MustParseUUID("00000000-0000-0000-0000-000000000001")
	dbErrID     = types.MustParseUUID("00000000-0000-0000-0000-000000000002")
	labelsErrID = types.MustParseUUID("00000000-0000-0000-0000-000000000003")
)

func (f *fakeImageRepo) Create(image *models.Image) error { return nil }
func (f *fakeImageRepo) Update(image *models.Image) error { return nil }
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
func (f *fakeImageRepo) List(filter repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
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
func (f *fakeImageRepo) UpsertLabelsForImage(imageID types.UUID, labels []*models.ImageLabel) error {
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

// fakeOpRepo implements repositories.OperationRepository for tests.
type fakeOpRepo struct{}

func (f *fakeOpRepo) Create(op *models.ImageOperation) error { return nil }
func (f *fakeOpRepo) Update(op *models.ImageOperation) error { return nil }
func (f *fakeOpRepo) GetByID(id string) (*models.ImageOperation, error) {
	return nil, errors.New("not found")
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

	if _, _, err := svc.CreateImage(nil); err == nil || err.Error() == "" {
		t.Fatalf("expected not implemented error for CreateImage, got: %v", err)
	}
	if _, _, err := svc.ListImages(repositories.ImageFilter{}, 0, 0); err == nil || err.Error() == "" {
		t.Fatalf("expected not implemented error for ListImages, got: %v", err)
	}
	if err := svc.UpdateImageMetadata(successID, "", nil); err == nil || err.Error() == "" {
		t.Fatalf("expected not implemented error for UpdateImageMetadata, got: %v", err)
	}
	if _, err := svc.DeleteImage(successID); err == nil || err.Error() == "" {
		t.Fatalf("expected not implemented error for DeleteImage, got: %v", err)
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
