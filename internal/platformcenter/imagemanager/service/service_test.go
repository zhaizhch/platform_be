package service

import (
	"context"
	"errors"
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
	getImageReturnImg    *models.Image
	getImageReturnLabels []*models.ImageLabel
	getImageReturnErr    error

	createImageFunc func(req *internalservice.CreateImageRequest) (*models.Image, string, error)
}

func (f *fakeInternalService) CreateImage(req *internalservice.CreateImageRequest) (*models.Image, string, error) {
	if f.createImageFunc != nil {
		return f.createImageFunc(req)
	}
	return nil, "", nil
}
func (f *fakeInternalService) GetImage(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
	return f.getImageReturnImg, f.getImageReturnLabels, f.getImageReturnErr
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
	svc = &Service{internalService: &fakeInternalService{getImageReturnErr: nf}}
	_, err = svc.GetImage(context.Background(), &proto.GetImageRequest{Header: hdr, Id: types.NewUUID().String()})
	if err == nil || !comerrors.IsError(err, codes.ImageNotFound) {
		t.Fatalf("expected ImageNotFound RPC error, got: %v", err)
	}

	// internal returns other error -> GetImageFailed
	svc = &Service{internalService: &fakeInternalService{getImageReturnErr: errGeneric("boom")}}
	_, err = svc.GetImage(context.Background(), &proto.GetImageRequest{Header: hdr, Id: types.NewUUID().String()})
	if err == nil || !comerrors.IsError(err, codes.GetImageFailed) {
		t.Fatalf("expected GetImageFailed RPC error, got: %v", err)
	}

	// permission denied: owner mismatch
	uuid := types.MustParseUUID("00000000-0000-0000-0000-000000000200")
	img := &models.Image{ID: uuid, OwnerType: types.OwnerTypeUser, OwnerID: "999"}
	svc = &Service{internalService: &fakeInternalService{getImageReturnImg: img, getImageReturnLabels: nil, getImageReturnErr: nil}}
	_, err = svc.GetImage(context.Background(), &proto.GetImageRequest{Header: hdr, Id: uuid.String()})
	if err == nil || !comerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected ImagePermissionDenied, got: %v", err)
	}

	// success path
	img2 := &models.Image{ID: uuid, OwnerType: types.OwnerTypeUser, OwnerID: "11", Name: "n", Tag: "t", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	lbl := []*models.ImageLabel{{Key: "k", Value: "v"}}
	svc = &Service{internalService: &fakeInternalService{getImageReturnImg: img2, getImageReturnLabels: lbl, getImageReturnErr: nil}}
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

func TestCreateImage_ValidationAndFlows(t *testing.T) {
	// 测试空header
	svc := &Service{internalService: &fakeInternalService{}}
	_, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{Header: nil})
	if err == nil {
		t.Fatalf("expected error for nil header")
	}

	// 测试无效的source type
	hdr := types.NewHeader("", "", 11)
	_, err = svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:     hdr,
		SourceType: "invalid",
	})
	if err == nil {
		t.Fatalf("expected error for invalid source type")
	}

	// 测试build source type（应该返回错误，因为只支持import）
	_, err = svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:     hdr,
		SourceType: "build",
	})
	if err == nil {
		t.Fatalf("expected error for build source type")
	}

	// 测试internal service返回错误
	svc = &Service{internalService: &fakeInternalService{
		createImageFunc: func(_ *internalservice.CreateImageRequest) (*models.Image, string, error) {
			return nil, "", errors.New("create failed")
		},
	}}
	_, err = svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:     hdr,
		SourceType: "import",
		Name:       "test",
		Tag:        "v1",
	})
	if err == nil {
		t.Fatalf("expected error when internal service fails")
	}

	// 测试成功路径，包含标签
	expectedImage := &models.Image{ID: types.NewUUID()}
	expectedOperationID := "test-operation-id"
	svc = &Service{internalService: &fakeInternalService{
		createImageFunc: func(_ *internalservice.CreateImageRequest) (*models.Image, string, error) {
			return expectedImage, expectedOperationID, nil
		},
	}}
	resp, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:     types.NewHeader("00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", 11),
		SourceType: "import",
		Name:       "test",
		Tag:        "v1",
		Labels:     []*proto.ImageLabel{{Key: "env", Value: "prod"}},
	})
	if err != nil {
		t.Fatalf("unexpected error on success path: %v", err)
	}
	if resp == nil || resp.Id != expectedImage.ID.String() || resp.OperationId != expectedOperationID {
		t.Fatalf("unexpected response: %+v, expected id: %s, expected operation id: %s", resp, expectedImage.ID.String(), expectedOperationID)
	}
}

func TestCreateImage_WithoutLabels(t *testing.T) {
	// 测试成功路径，不包含标签
	expectedImage := &models.Image{ID: types.NewUUID()}
	expectedOperationID := "test-operation-id-2"
	svc := &Service{internalService: &fakeInternalService{
		createImageFunc: func(req *internalservice.CreateImageRequest) (*models.Image, string, error) {
			// 验证标签为空
			if len(req.Labels) != 0 {
				t.Fatalf("expected no labels, got %d", len(req.Labels))
			}
			return expectedImage, expectedOperationID, nil
		},
	}}
	resp, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:     types.NewHeader("00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", 11),
		SourceType: "import",
		Name:       "test",
		Tag:        "v1",
		// 没有标签
	})
	if err != nil {
		t.Fatalf("unexpected error on success path: %v", err)
	}
	if resp == nil || resp.Id != expectedImage.ID.String() || resp.OperationId != expectedOperationID {
		t.Fatalf("unexpected response: %+v, expected id: %s, expected operation id: %s", resp, expectedImage.ID.String(), expectedOperationID)
	}
}

func TestCreateImage_InternalServiceError(t *testing.T) {
	// Test CreateImage when internal service returns error - this should cover the missing error path
	svc := &Service{internalService: &fakeInternalService{
		createImageFunc: func(_ *internalservice.CreateImageRequest) (*models.Image, string, error) {
			return nil, "", errors.New("database connection failed")
		},
	}}

	_, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:     types.NewHeader("00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", 11),
		SourceType: "import",
		Name:       "test",
		Tag:        "v1",
	})
	if err == nil {
		t.Fatalf("expected error when internal service fails")
	}

	// Verify it's the correct error type
	if !comerrors.IsError(err, codes.ImageOperationFailed) {
		t.Fatalf("expected ImageOperationFailed error, got: %v", err)
	}
}

// Additional comprehensive tests to ensure 100% coverage
func TestCreateImage_HeaderValidation(t *testing.T) {
	svc := &Service{internalService: &fakeInternalService{}}

	// Test with various header validation scenarios
	_, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header: nil,
	})
	if err == nil {
		t.Fatalf("expected error for nil header")
	}
}

func TestCreateImage_AllSourceTypeVariants(t *testing.T) {
	svc := &Service{internalService: &fakeInternalService{}}
	hdr := types.NewHeader("00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", 11)

	// Test all non-import source types to ensure the branch is fully covered
	testCases := []string{"build", "save", "copy", "unknown", "export", ""}

	for _, sourceType := range testCases {
		_, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{
			Header:     hdr,
			SourceType: sourceType,
			Name:       "test",
			Tag:        "v1",
		})
		if err == nil {
			t.Fatalf("expected error for source type %s", sourceType)
		}

		// Verify it's the correct error type
		if !comerrors.IsError(err, codes.InvalidArguments) {
			t.Fatalf("expected InvalidArguments error for source type %s, got: %v", sourceType, err)
		}
	}
}

func TestCreateImage_LabelProcessing(t *testing.T) {
	// Test CreateImage with various label configurations
	expectedImage := &models.Image{ID: types.NewUUID()}
	expectedOperationID := "test-operation-id"

	// Test with multiple labels
	svc := &Service{internalService: &fakeInternalService{
		createImageFunc: func(req *internalservice.CreateImageRequest) (*models.Image, string, error) {
			// Verify all labels are processed
			if len(req.Labels) != 3 {
				t.Fatalf("expected 3 labels, got %d", len(req.Labels))
			}
			return expectedImage, expectedOperationID, nil
		},
	}}

	_, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:     types.NewHeader("00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", 11),
		SourceType: "import",
		Name:       "test",
		Tag:        "v1",
		Labels: []*proto.ImageLabel{
			{Key: "env", Value: "prod"},
			{Key: "version", Value: "1.0"},
			{Key: "app", Value: "test"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCreateImage_EmptyStringFields(t *testing.T) {
	// Test CreateImage with empty string fields to ensure all code paths are covered
	expectedImage := &models.Image{ID: types.NewUUID()}
	expectedOperationID := "test-operation-id"

	svc := &Service{internalService: &fakeInternalService{
		createImageFunc: func(_ *internalservice.CreateImageRequest) (*models.Image, string, error) {
			return expectedImage, expectedOperationID, nil
		},
	}}

	_, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:      types.NewHeader("00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", 11),
		SourceType:  "import",
		Name:        "test",
		Tag:         "v1",
		From:        "",         // Empty from field
		Description: "",         // Empty description
		UsedFor:     []string{}, // Empty usedFor array
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCreateImage_DetailedSuccessPath(t *testing.T) {
	// Test with all fields populated to ensure full coverage
	expectedImage := &models.Image{ID: types.NewUUID()}
	expectedOperationID := "detailed-operation-id"

	svc := &Service{internalService: &fakeInternalService{
		createImageFunc: func(req *internalservice.CreateImageRequest) (*models.Image, string, error) {
			// Verify all request fields are properly set
			if req.Name != "detailed-test" {
				t.Fatalf("expected name 'detailed-test', got %s", req.Name)
			}
			if req.Tag != "v2.0" {
				t.Fatalf("expected tag 'v2.0', got %s", req.Tag)
			}
			if req.From != "source-registry/image:tag" {
				t.Fatalf("expected from 'source-registry/image:tag', got %s", req.From)
			}
			if req.Description != "Detailed test image" {
				t.Fatalf("expected description 'Detailed test image', got %s", req.Description)
			}
			if len(req.UsedFor) != 2 {
				t.Fatalf("expected 2 usedFor items, got %d", len(req.UsedFor))
			}
			return expectedImage, expectedOperationID, nil
		},
	}}

	resp, err := svc.CreateImage(context.Background(), &proto.CreateImageRequest{
		Header:      types.NewHeader("00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", 42),
		SourceType:  "import",
		Name:        "detailed-test",
		Tag:         "v2.0",
		From:        "source-registry/image:tag",
		Description: "Detailed test image",
		UsedFor:     []string{"training", "inference"},
		Labels: []*proto.ImageLabel{
			{Key: "component", Value: "ml-model"},
			{Key: "stage", Value: "production"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatalf("expected non-nil response")
	}
	if resp.Id != expectedImage.ID.String() {
		t.Fatalf("expected id %s, got %s", expectedImage.ID.String(), resp.Id)
	}
	if resp.OperationId != expectedOperationID {
		t.Fatalf("expected operation id %s, got %s", expectedOperationID, resp.OperationId)
	}
}
