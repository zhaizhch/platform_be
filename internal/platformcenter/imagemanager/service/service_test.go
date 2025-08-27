package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	comerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"

	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// fakeInternalService implements internalservice.InternalService for testing GetImage flows.
type fakeInternalService struct {
	img    *models.Image
	labels []*models.ImageLabel
	err    error
}

func (f *fakeInternalService) CreateImage(req *internalservice.CreateImageRequest) (*models.Image, string, error) {
	return nil, "", nil
}
func (f *fakeInternalService) GetImage(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
	return f.img, f.labels, f.err
}
func (f *fakeInternalService) ListImages(filter repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
	return nil, 0, nil
}
func (f *fakeInternalService) UpdateImageMetadata(id types.UUID, description string, labels []*models.ImageLabel) error {
	return nil
}
func (f *fakeInternalService) DeleteImage(id types.UUID) (string, error) {
	return "", nil
}
func (f *fakeInternalService) GetFQIN(id types.UUID) (string, error) {
	return "", nil
}

type errGeneric string

func (e errGeneric) Error() string { return string(e) }

// Test NewService with a sqlmock-backed Postgres gorm DB.
func TestNewService_ConstructorsAreCalled(t *testing.T) {
	// Override constructors to ensure NewService composes them without touching a DB.
	origImg := newImageRepository
	origOp := newOperationRepository
	origInt := newInternalService
	defer func() {
		newImageRepository = origImg
		newOperationRepository = origOp
		newInternalService = origInt
	}()

	newImageRepository = func(db *gorm.DB) (repositories.ImageRepository, error) {
		return nil, nil
	}
	newOperationRepository = func(db *gorm.DB) (repositories.OperationRepository, error) {
		return nil, nil
	}
	newInternalService = func(ir repositories.ImageRepository, or repositories.OperationRepository) (internalservice.InternalService, error) {
		return &fakeInternalService{}, nil
	}

	// Use a dummy DB pointer; constructors we overrode ignore it.
	s, err := NewService(&gorm.DB{})
	if err != nil {
		t.Fatalf("NewService returned error: %v", err)
	}
	if s == nil {
		t.Fatalf("expected non-nil service from NewService")
	}
}

func TestNewService_NilDB_Error(t *testing.T) {
	if _, err := NewService(nil); err == nil {
		t.Fatalf("expected error when NewService(nil) is called")
	}
}

func TestService_MetadataAndHelpers(t *testing.T) {
	svc := &Service{}

	// AttachToServer should not panic and accept a grpc server
	grpcSrv := grpc.NewServer()
	svc.AttachToServer(grpcSrv)

	// CollectMetrics returns empty slice
	if len(svc.CollectMetrics()) != 0 {
		t.Fatalf("expected no metrics")
	}

	// ServiceName
	if svc.ServiceName() != "ImageService" {
		t.Fatalf("unexpected service name: %s", svc.ServiceName())
	}

	// Handler register fn should be non-nil
	if svc.GetServiceHandlerRegisterFn() == nil {
		t.Fatalf("expected non-nil handler register fn")
	}
}

func TestGetImage_HeaderValidationAndFlows(t *testing.T) {
	// missing header -> error
	svc := &Service{internalService: &fakeInternalService{}}
	_, err := svc.GetImage(context.Background(), &proto.GetImageRequest{Header: nil, Id: ""})
	if err == nil {
		t.Fatalf("expected error for nil header")
	}

	// valid header but internal returns ImageNotFound
	hdr := types.NewHeader("", "", 11)
	nf := comerrors.NewRPCError(codes.ImageNotFound, "nf")
	svc = &Service{internalService: &fakeInternalService{err: nf}}
	_, err = svc.GetImage(context.Background(), &proto.GetImageRequest{Header: hdr, Id: types.NewUUID().String()})
	if err == nil || !comerrors.IsError(err, codes.ImageNotFound) {
		t.Fatalf("expected ImageNotFound RPC error, got: %v", err)
	}

	// internal returns other error -> GetImageFailed
	svc = &Service{internalService: &fakeInternalService{err: errGeneric("boom")}}
	_, err = svc.GetImage(context.Background(), &proto.GetImageRequest{Header: hdr, Id: types.NewUUID().String()})
	if err == nil || !comerrors.IsError(err, codes.GetImageFailed) {
		t.Fatalf("expected GetImageFailed RPC error, got: %v", err)
	}

	// permission denied: owner mismatch
	uuid := types.MustParseUUID("00000000-0000-0000-0000-000000000200")
	img := &models.Image{ID: uuid, OwnerType: types.OwnerTypeUser, OwnerID: "999"}
	svc = &Service{internalService: &fakeInternalService{img: img, labels: nil, err: nil}}
	_, err = svc.GetImage(context.Background(), &proto.GetImageRequest{Header: hdr, Id: uuid.String()})
	if err == nil || !comerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected ImagePermissionDenied, got: %v", err)
	}

	// success path
	img2 := &models.Image{ID: uuid, OwnerType: types.OwnerTypeUser, OwnerID: "11", Name: "n", Tag: "t", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	lbl := []*models.ImageLabel{{Key: "k", Value: "v"}}
	svc = &Service{internalService: &fakeInternalService{img: img2, labels: lbl, err: nil}}
	resp, err := svc.GetImage(context.Background(), &proto.GetImageRequest{Header: hdr, Id: uuid.String()})
	if err != nil {
		t.Fatalf("unexpected error on success path: %v", err)
	}
	if resp == nil || resp.Image == nil || resp.Image.Id != uuid.String() {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestService_UnimplementedRPCs_NoPanic_Coverage(t *testing.T) {
	svc := &Service{}

	// CreateImage
	if resp, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{}); resp != nil || err != nil {
		t.Fatalf("CreateImage should return (nil, nil) for unimplemented: resp=%v err=%v", resp, err)
	}

	// ListImages
	if resp, err := svc.ListImages(context.Background(), &proto.ListImagesRequest{}); resp != nil || err != nil {
		t.Fatalf("ListImages should return (nil, nil) for unimplemented: resp=%v err=%v", resp, err)
	}

	// UpdateImageMetadata
	if resp, err := svc.UpdateImageMetadata(context.Background(), &proto.UpdateImageMetadataRequest{}); resp != nil || err != nil {
		t.Fatalf("UpdateImageMetadata should return (nil, nil) for unimplemented: resp=%v err=%v", resp, err)
	}

	// DeleteImage
	if resp, err := svc.DeleteImage(context.Background(), &proto.DeleteImageRequest{}); resp != nil || err != nil {
		t.Fatalf("DeleteImage should return (nil, nil) for unimplemented: resp=%v err=%v", resp, err)
	}

	// GetImageFQIN
	if resp, err := svc.GetImageFQIN(context.Background(), &proto.GetImageFQINRequest{}); resp != nil || err != nil {
		t.Fatalf("GetImageFQIN should return (nil, nil) for unimplemented: resp=%v err=%v", resp, err)
	}

	// CleanupImages
	if resp, err := svc.CleanupImages(context.Background(), &proto.CleanupImagesRequest{}); resp != nil || err != nil {
		t.Fatalf("CleanupImages should return (nil, nil) for unimplemented: resp=%v err=%v", resp, err)
	}

	// GetStatistics
	if resp, err := svc.GetStatistics(context.Background(), &proto.GetStatisticsRequest{}); resp != nil || err != nil {
		t.Fatalf("GetStatistics should return (nil, nil) for unimplemented: resp=%v err=%v", resp, err)
	}
}

func TestNewService_ErrorBranches(t *testing.T) {
	// restore originals after test
	origNewImageRepo := newImageRepository
	origNewOpRepo := newOperationRepository
	origNewInternal := newInternalService
	defer func() {
		newImageRepository = origNewImageRepo
		newOperationRepository = origNewOpRepo
		newInternalService = origNewInternal
	}()

	// Case 1: image repo constructor returns error
	newImageRepository = func(db *gorm.DB) (repositories.ImageRepository, error) {
		return nil, fmt.Errorf("img repo fail")
	}
	if _, err := NewService(&gorm.DB{}); err == nil {
		t.Fatalf("expected error when image repo constructor fails")
	}

	// Case 2: op repo constructor returns error (image repo succeeds)
	newImageRepository = origNewImageRepo
	newOperationRepository = func(db *gorm.DB) (repositories.OperationRepository, error) {
		return nil, fmt.Errorf("op repo fail")
	}
	// Use a valid dummy DB pointer; constructors only check nil in current impls
	if _, err := NewService(&gorm.DB{}); err == nil {
		t.Fatalf("expected error when op repo constructor fails")
	}

	// Case 3: internal service constructor returns error (both repos succeed)
	newOperationRepository = origNewOpRepo
	newInternalService = func(ir repositories.ImageRepository, or repositories.OperationRepository) (internalservice.InternalService, error) {
		return nil, fmt.Errorf("internal fail")
	}
	if _, err := NewService(&gorm.DB{}); err == nil {
		t.Fatalf("expected error when internal service constructor fails")
	}
}
