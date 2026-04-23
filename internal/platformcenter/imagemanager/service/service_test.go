//go:build test

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	localerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	projectInternalAPI "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
	"gotest.tools/v3/assert"
)

func TestMain(m *testing.M) {
	cfg := config.GetConfig()
	cfg.Image.Common.Quota.QuotaManagerEndpoint = "http://quota.local"
	cfg.Image.Common.Registry.Address = "registry.local"
	cfg.Image.Common.Registry.Project = "proj"
	cfg.Image.Common.Registry.StockProject = "stock"
	retryhandler.GetInstance().DoInitialize(nil)
	os.Exit(m.Run())
}

type iamStub struct {
	orgUnits                       map[string]string
	orgUnitErr                     error
	userNames                      map[int64]string
	userNameErr                    error
	projectOrgID                   types.UUID
	projectOrgErr                  error
	isGlobalAdminFn                func(int64) bool
	resolveAdminScopeFn            func(int64) (projectInternalAPI.AdminScope, error)
	canCreateImageInProjectFn      func(int64, types.UUID, bool, bool) (bool, error)
	canCreateImageInOrganizationFn func(int64, types.UUID, bool, bool) (bool, error)
	canManageImageFn               func(int64, types.UUID, string) (bool, error)
	canShareImageFn                func(int64, types.UUID, string, bool, bool) (bool, error)
	canDeleteSharedImageFn         func(int64, types.UUID, string, bool, bool) (bool, error)
	canDeleteUserImageFn           func(int64, types.UUID, string, bool, bool) (bool, error)
	canViewUserImageFn             func(int64, types.UUID, bool, bool) (bool, error)
	canViewSharedImageFn           func(int64, types.UUID, string, bool, bool) (bool, error)
	canModifySharedImageMetaFn     func(int64, types.UUID, string, bool, bool) (bool, error)
}

func (s *iamStub) IsGlobalAdmin(id int64) bool {
	if s.isGlobalAdminFn != nil {
		return s.isGlobalAdminFn(id)
	}
	return false
}

func (s *iamStub) ResolveAdminScope(id int64) (projectInternalAPI.AdminScope, error) {
	if s.resolveAdminScopeFn != nil {
		return s.resolveAdminScopeFn(id)
	}
	return nil, nil
}

func (s *iamStub) CanCreateImageInProject(
	userID int64,
	projectID types.UUID,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	if s.canCreateImageInProjectFn != nil {
		return s.canCreateImageInProjectFn(userID, projectID, inManagementMode, failOnNonActive)
	}
	return true, nil
}

func (s *iamStub) CanCreateImageInOrganization(
	userID int64,
	orgID types.UUID,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	if s.canCreateImageInOrganizationFn != nil {
		return s.canCreateImageInOrganizationFn(userID, orgID, inManagementMode, failOnNonActive)
	}
	return true, nil
}

func (s *iamStub) CanManageImage(userID int64, targetID types.UUID, scope string) (bool, error) {
	if s.canManageImageFn != nil {
		return s.canManageImageFn(userID, targetID, scope)
	}
	return true, nil
}

func (s *iamStub) CanShareImage(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	if s.canShareImageFn != nil {
		return s.canShareImageFn(userID, ownerID, ownerType, inManagementMode, failOnNonActive)
	}
	return true, nil
}

func (s *iamStub) CanDeleteSharedImage(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	if s.canDeleteSharedImageFn != nil {
		return s.canDeleteSharedImageFn(userID, ownerID, ownerType, inManagementMode, failOnNonActive)
	}
	return true, nil
}

func (s *iamStub) CanDeleteUserImage(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	if s.canDeleteUserImageFn != nil {
		return s.canDeleteUserImageFn(userID, ownerID, ownerType, inManagementMode, failOnNonActive)
	}
	return true, nil
}

func (s *iamStub) CanViewUserImage(
	userID int64,
	projectID types.UUID,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	if s.canViewUserImageFn != nil {
		return s.canViewUserImageFn(userID, projectID, inManagementMode, failOnNonActive)
	}
	return true, nil
}

func (s *iamStub) CanViewSharedImage(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	if s.canViewSharedImageFn != nil {
		return s.canViewSharedImageFn(userID, ownerID, ownerType, inManagementMode, failOnNonActive)
	}
	return true, nil
}

func (s *iamStub) GetOrgUnitIDNameMap(int64, bool) (map[string]string, error) {
	return s.orgUnits, s.orgUnitErr
}

func (s *iamStub) GetUserDisplayNameMap([]int64) (map[int64]string, error) {
	return s.userNames, s.userNameErr
}

func (s *iamStub) GetOrgIDForProject(types.UUID) (types.UUID, error) {
	return s.projectOrgID, s.projectOrgErr
}

func (s *iamStub) CanModifySharedImageMeta(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	if s.canModifySharedImageMetaFn != nil {
		return s.canModifySharedImageMetaFn(userID, ownerID, ownerType, inManagementMode, failOnNonActive)
	}
	return true, nil
}

type fakeInternalService struct {
	createImageFn          func(*internalservice.CreateImageRequest) (*models.Image, string, error)
	getImageFn             func(types.UUID) (*models.Image, []*models.ImageLabel, error)
	listImagesFn           func(*repositories.ImageFilter, int, int) ([]*models.Image, int, error)
	aggregateFn            func(*repositories.ImageFilter) (*repositories.ImageStatistics, error)
	updateMetadataFn       func(types.UUID, *string, []*models.ImageLabel) error
	deleteImageFn          func(types.UUID, bool) (string, codes.ErrorCode, error)
	setImageStatusFn       func(types.UUID, models.Status) error
	setOperationStatusFn   func(string, models.OpStatus, *zap.SugaredLogger) error
	getLabelsFn            func(types.UUID) ([]*models.ImageLabel, error)
	listByOwnerFn          func(string, string, string, string) ([]*models.Image, error)
	listPlatformCustomFn   func() ([]*models.Image, error)
	existsByFQINFn         func(string) (bool, error)
	createImageFromShareFn func(*models.Image, []*models.ImageLabel, types.UUID) (*models.Image, string, error)
}

func (f *fakeInternalService) CreateImage(req *internalservice.CreateImageRequest) (*models.Image, string, error) {
	if f.createImageFn != nil {
		return f.createImageFn(req)
	}
	return &models.Image{ID: types.NewUUID()}, "op", nil
}

func (f *fakeInternalService) GetImage(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
	if f.getImageFn != nil {
		return f.getImageFn(id)
	}
	return &models.Image{ID: id}, nil, nil
}

func (f *fakeInternalService) ListImages(
	filter *repositories.ImageFilter,
	offset, limit int,
) ([]*models.Image, int, error) {
	if f.listImagesFn != nil {
		return f.listImagesFn(filter, offset, limit)
	}
	return []*models.Image{}, 0, nil
}

func (f *fakeInternalService) AggregateImageStatistics(
	filter *repositories.ImageFilter,
) (*repositories.ImageStatistics, error) {
	if f.aggregateFn != nil {
		return f.aggregateFn(filter)
	}
	return &repositories.ImageStatistics{}, nil
}

func (f *fakeInternalService) UpdateImageMetadata(
	id types.UUID,
	description *string,
	labels []*models.ImageLabel,
) error {
	if f.updateMetadataFn != nil {
		return f.updateMetadataFn(id, description, labels)
	}
	return nil
}

func (f *fakeInternalService) DeleteImage(id types.UUID, force bool) (string, codes.ErrorCode, error) {
	if f.deleteImageFn != nil {
		return f.deleteImageFn(id, force)
	}
	return "delete-op", codes.ErrorCode{}, nil
}

func (f *fakeInternalService) SetImageStatus(id types.UUID, status models.Status) error {
	if f.setImageStatusFn != nil {
		return f.setImageStatusFn(id, status)
	}
	return nil
}

func (f *fakeInternalService) SetOperationStatus(
	operationID string,
	status models.OpStatus,
	logger *zap.SugaredLogger,
) error {
	if f.setOperationStatusFn != nil {
		return f.setOperationStatusFn(operationID, status, logger)
	}
	return nil
}

func (f *fakeInternalService) GetLabelsForImage(id types.UUID) ([]*models.ImageLabel, error) {
	if f.getLabelsFn != nil {
		return f.getLabelsFn(id)
	}
	return []*models.ImageLabel{}, nil
}

func (f *fakeInternalService) ListImagesByOwner(
	ownerTypeStr, ownerID, scopeTypeStr, scopeID string,
) ([]*models.Image, error) {
	if f.listByOwnerFn != nil {
		return f.listByOwnerFn(ownerTypeStr, ownerID, scopeTypeStr, scopeID)
	}
	return []*models.Image{}, nil
}

func (f *fakeInternalService) ListPlatformCustomImages() ([]*models.Image, error) {
	if f.listPlatformCustomFn != nil {
		return f.listPlatformCustomFn()
	}
	return []*models.Image{}, nil
}

func (f *fakeInternalService) ExistsByFQIN(fqin string) (bool, error) {
	if f.existsByFQINFn != nil {
		return f.existsByFQINFn(fqin)
	}
	return false, nil
}

func (f *fakeInternalService) CreateImageFromShare(
	newImage *models.Image,
	labels []*models.ImageLabel,
	originID types.UUID,
) (*models.Image, string, error) {
	if f.createImageFromShareFn != nil {
		return f.createImageFromShareFn(newImage, labels, originID)
	}
	return newImage, "share-op", nil
}

type fakeMQ struct {
	mu          sync.Mutex
	messages    [][]byte
	lastHeaders map[string]interface{}
	publishErr  error
	isClosed    bool
}

func (f *fakeMQ) Publish(_, _ string, message []byte, headers map[string]interface{}) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages = append(f.messages, append([]byte(nil), message...))
	f.lastHeaders = headers
	return f.publishErr
}

func (f *fakeMQ) PublishConfirmed(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	return f.Publish(exchange, routingKey, message, headers)
}

func (f *fakeMQ) Consume(string, mq.MessageHandler, ...*mq.ConsumptionOptions) error { return nil }

func (f *fakeMQ) ConsumeTopic(string, string, mq.MessageHandler, ...*mq.ConsumptionOptions) error {
	return nil
}

func (f *fakeMQ) Close() error {
	f.isClosed = true
	return nil
}

func (f *fakeMQ) Reconnect() error { return nil }

func (f *fakeMQ) IsClosed() bool { return f.isClosed }

func (f *fakeMQ) Cancel(string) error { return nil }

func (f *fakeMQ) BindQueue(string, string) error { return nil }

var _ mq.PlatformMQ = (*fakeMQ)(nil)

type fakeQuotaClient struct {
	mu        sync.Mutex
	requests  []*qmpb.StorageQuotaUsageRequest
	responses []*qmpb.StorageQuotaResponse
	err       error
	closeErr  error
}

func (f *fakeQuotaClient) PutStorageQuotaUsage(
	ctx context.Context,
	req *qmpb.StorageQuotaUsageRequest,
	_ ...grpc.CallOption,
) (*qmpb.StorageQuotaResponse, error) {
	_ = ctx
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, req)
	if f.err != nil {
		return nil, f.err
	}
	if len(f.responses) > 0 {
		resp := f.responses[0]
		f.responses = f.responses[1:]
		return resp, nil
	}
	return &qmpb.StorageQuotaResponse{}, nil
}

func (f *fakeQuotaClient) Close() error { return f.closeErr }

type stubImageRepository struct{}

func (stubImageRepository) Begin() *gorm.DB { return nil }

func (stubImageRepository) Create(*models.Image) error { return nil }

func (stubImageRepository) Update(*models.Image) error { return nil }

func (stubImageRepository) SoftDelete(types.UUID) error { return nil }

func (stubImageRepository) GetByID(types.UUID) (*models.Image, error) { return &models.Image{}, nil }

func (stubImageRepository) List(*repositories.ImageFilter, int, int) ([]*models.Image, int, error) {
	return []*models.Image{}, 0, nil
}

func (stubImageRepository) AggregateStatistics(*repositories.ImageFilter) (*repositories.ImageStatistics, error) {
	return &repositories.ImageStatistics{}, nil
}

func (stubImageRepository) ExistsByFQIN(string) (bool, error) { return false, nil }

func (stubImageRepository) SetStatus(types.UUID, models.Status) error { return nil }

func (stubImageRepository) UpsertLabelsForImage(types.UUID, []*models.ImageLabel) error { return nil }

func (stubImageRepository) GetLabelsForImage(types.UUID) ([]*models.ImageLabel, error) {
	return []*models.ImageLabel{}, nil
}

func (stubImageRepository) DeleteLabelsForImage(types.UUID) error { return nil }

func TestListImagesErrors(t *testing.T) {
	t.Run("missingContext", func(t *testing.T) {
		setup := newTestSetup()
		req := &proto.ListImagesRequest{
			Header: &pbcommon.Header{
				User:    &pbcommon.User{Id: 1001},
				Context: &pbcommon.Context{OrganizationId: "", ProjectId: ""},
			},
		}
		if _, err := setup.svc.ListImages(context.Background(), req); !localerrors.IsError(
			err,
			codes.GetImageListFailed,
		) ||
			!strings.Contains(err.Error(), i18n.T("en", i18n.ImageProjectOrgRequired.ID)) {
			t.Fatalf("expected invalid arguments wrapped as list failure, got %v", err)
		}
	})

	t.Run("orgScopeIAMFailure", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.orgUnitErr = errors.New("lookup failed")
		req := &proto.ListImagesRequest{Header: buildHeader(2002, types.NewUUID(), types.NewUUID(), "trace-org-scope")}
		if _, err := setup.svc.ListImages(context.Background(), req); !localerrors.IsError(
			err,
			codes.GetImageListFailed,
		) ||
			!strings.Contains(err.Error(), "fetch accessible org units") {
			t.Fatalf("expected org scope failure, got %v", err)
		}
	})

	t.Run("adminScopeFailure", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.resolveAdminScopeFn = func(int64) (projectInternalAPI.AdminScope, error) {
			return nil, errors.New("scope error")
		}
		req := &proto.ListImagesRequest{
			Header: &pbcommon.Header{User: &pbcommon.User{Id: 3003}, Context: &pbcommon.Context{}},
			Mode:   types.ListModeAdmin,
		}
		if _, err := setup.svc.ListImages(context.Background(), req); !localerrors.IsError(
			err,
			codes.GetImageListFailed,
		) ||
			!strings.Contains(err.Error(), "resolve admin scope") {
			t.Fatalf("expected admin scope failure, got %v", err)
		}
	})

	t.Run("projectPermissionIAMError", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
			return false, errors.New("iam failure")
		}
		req := &proto.ListImagesRequest{Header: buildHeader(4004, orgID, projectID, "trace-permission")}
		if _, err := setup.svc.ListImages(context.Background(), req); !localerrors.IsError(
			err,
			codes.GetImageListFailed,
		) {
			t.Fatalf("expected permission denial propagated, got %v", err)
		}
	})

	t.Run("databaseFailure", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		setup.internal.listImagesFn = func(*repositories.ImageFilter, int, int) ([]*models.Image, int, error) {
			return nil, 0, errors.New("db down")
		}
		req := &proto.ListImagesRequest{Header: buildHeader(5005, orgID, projectID, "trace-db-fail")}
		if _, err := setup.svc.ListImages(context.Background(), req); !localerrors.IsError(
			err,
			codes.GetImageListFailed,
		) ||
			!strings.Contains(err.Error(), "db down") {
			t.Fatalf("expected database failure, got %v", err)
		}
	})

	t.Run("userDisplayNameFailure", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		creatorID := int64(6006)
		setup.internal.listImagesFn = func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
			if filter == nil || len(filter.ProjectIDs) != 1 {
				t.Fatalf("expected project filter, got %+v", filter)
			}
			return []*models.Image{{
				ID:        types.NewUUID(),
				OwnerType: types.OwnerTypeUser,
				OwnerID:   strconv.FormatInt(creatorID, 10),
				ProjectID: &projectID,
				CreatorID: creatorID,
			}}, 1, nil
		}
		setup.iam.userNameErr = errors.New("name lookup failed")
		req := &proto.ListImagesRequest{Header: buildHeader(creatorID, orgID, projectID, "trace-user-name")}
		if _, err := setup.svc.ListImages(context.Background(), req); !localerrors.IsError(
			err,
			codes.GetImageListFailed,
		) ||
			!strings.Contains(err.Error(), "fetch user names") {
			t.Fatalf("expected user name fetch failure, got %v", err)
		}
	})

	t.Run("statisticsFailure", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		creatorID := int64(7007)
		imageID := types.NewUUID()
		setup.internal.listImagesFn = func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
			if filter == nil || len(filter.ProjectIDs) != 1 || filter.ProjectIDs[0] != projectID {
				t.Fatalf("unexpected filter in statistics path: %+v", filter)
			}
			return []*models.Image{{
				ID:        imageID,
				OwnerType: types.OwnerTypeUser,
				OwnerID:   strconv.FormatInt(creatorID, 10),
				ProjectID: &projectID,
				CreatorID: creatorID,
			}}, 1, nil
		}
		setup.internal.aggregateFn = func(*repositories.ImageFilter) (*repositories.ImageStatistics, error) {
			return nil, errors.New("aggregate failed")
		}
		setup.iam.userNames = map[int64]string{creatorID: "creator"}
		req := &proto.ListImagesRequest{
			Header:     buildHeader(creatorID, orgID, projectID, "trace-agg"),
			Statistics: true,
		}
		if _, err := setup.svc.ListImages(context.Background(), req); !localerrors.IsError(
			err,
			codes.GetImageListFailed,
		) ||
			!strings.Contains(err.Error(), "aggregate failed") {
			t.Fatalf("expected statistics aggregation failure, got %v", err)
		}
	})

	t.Run("ownerTypeMismatch", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		var called bool
		setup.internal.listImagesFn = func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
			called = true
			if !filter.EmptyResultNoSQL {
				t.Fatal("expected EmptyResultNoSQL flag when owner types mismatch")
			}
			return []*models.Image{}, 0, nil
		}
		req := &proto.ListImagesRequest{
			Header:    buildHeader(8008, orgID, projectID, "trace-owner-mismatch"),
			Mode:      types.ListModeConsole,
			OwnerType: []string{"platform"},
		}
		resp, err := setup.svc.ListImages(context.Background(), req)
		if err != nil {
			t.Fatalf("expected success despite mismatch, got %v", err)
		}
		if !called {
			t.Fatal("expected list images to be invoked")
		}
		if resp.Paging == nil || resp.Paging.Total != 0 || len(resp.Images) != 0 {
			t.Fatalf("expected empty response, got %+v", resp)
		}
	})

	t.Run("labelLookupError", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		creatorID := int64(9009)
		imageID := types.NewUUID()
		setup.internal.listImagesFn = func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
			if filter == nil || len(filter.ProjectIDs) != 1 || filter.ProjectIDs[0] != projectID {
				t.Fatalf("expected label lookup filter for project, got %+v", filter)
			}
			return []*models.Image{{
				ID:        imageID,
				OwnerType: types.OwnerTypeProject,
				OwnerID:   projectID.String(),
				ProjectID: &projectID,
				CreatorID: creatorID,
			}}, 1, nil
		}
		setup.internal.getLabelsFn = func(types.UUID) ([]*models.ImageLabel, error) {
			return nil, errors.New("label lookup failed")
		}
		setup.iam.userNames = map[int64]string{creatorID: "creator"}
		setup.iam.orgUnits = map[string]string{projectID.String(): "project"}
		req := &proto.ListImagesRequest{Header: buildHeader(creatorID, orgID, projectID, "trace-label")}
		resp, err := setup.svc.ListImages(context.Background(), req)
		if err != nil {
			t.Fatalf("expected graceful handling of label errors, got %v", err)
		}
		if len(resp.Images) != 1 {
			t.Fatalf("expected single image, got %d", len(resp.Images))
		}
		if len(resp.Images[0].Labels) != 0 {
			t.Fatalf("expected labels to be empty on lookup error, got %+v", resp.Images[0].Labels)
		}
	})
}

type stubOperationRepository struct{}

func (stubOperationRepository) Create(*models.ImageOperation) error { return nil }

func (stubOperationRepository) Update(*models.ImageOperation) error { return nil }

func (stubOperationRepository) GetByID(string) (*models.ImageOperation, error) {
	return &models.ImageOperation{}, nil
}

func (stubOperationRepository) SetStatus(string, models.OpStatus) error { return nil }

func (stubOperationRepository) ListByStatusBefore(models.OpStatus, time.Time) ([]*models.ImageOperation, error) {
	return []*models.ImageOperation{}, nil
}

func overrideConstructors(
	imageFn func(*gorm.DB) (repositories.ImageRepository, error),
	operationFn func(*gorm.DB) (repositories.OperationRepository, error),
	internalFn func(repositories.ImageRepository, repositories.OperationRepository) (internalservice.InternalService, error),
	quotaFn func(string) (clients.QuotaClient, error),
	registryFn func() (clients.RegistryClient, error),
) func() {
	oldImage := newImageRepository
	oldOperation := newOperationRepository
	oldInternal := newInternalService
	oldQuota := newQuotaClient
	oldRegistry := newRegistryClient

	if imageFn != nil {
		newImageRepository = imageFn
	}
	if operationFn != nil {
		newOperationRepository = operationFn
	}
	if internalFn != nil {
		newInternalService = internalFn
	}
	if quotaFn != nil {
		newQuotaClient = quotaFn
	}
	if registryFn != nil {
		newRegistryClient = registryFn
	}

	return func() {
		newImageRepository = oldImage
		newOperationRepository = oldOperation
		newInternalService = oldInternal
		newQuotaClient = oldQuota
		newRegistryClient = oldRegistry
	}
}

func TestNewServiceSuccess(t *testing.T) {
	quotaStub := &fakeQuotaClient{}
	internalStub := &fakeInternalService{}
	registryStub := &fakeRegistryClient{}
	var receivedEndpoint string
	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return stubImageRepository{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return stubOperationRepository{}, nil },
		func(_ repositories.ImageRepository, _ repositories.OperationRepository) (internalservice.InternalService, error) {
			return internalStub, nil
		},
		func(endpoint string) (clients.QuotaClient, error) {
			receivedEndpoint = endpoint
			return quotaStub, nil
		},
		func() (clients.RegistryClient, error) { return registryStub, nil },
	)
	defer restoreConstructors()

	cfg := config.GetConfig()
	if cfg == nil {
		restoreCfg := config.SetConfigForTest(&config.Configuration{})
		defer restoreCfg()
	}

	mqStub := &fakeMQ{}
	svc, err := NewService(&gorm.DB{}, mqStub, "http://quota.local")
	if err != nil {
		t.Fatalf("NewService returned error: %v", err)
	}
	if svc == nil {
		t.Fatal("expected service instance, got nil")
	}
	gotMQ, ok := svc.mqClient.(*fakeMQ)
	if !ok || gotMQ != mqStub {
		t.Fatal("expected mq client to match input stub")
	}
	if svc.quotaClient != quotaStub {
		t.Fatal("expected quota client stub to be used")
	}
	if svc.registryClient != registryStub {
		t.Fatal("expected registry client stub to be used")
	}
	internalInstance, ok := svc.internalService.(*fakeInternalService)
	if !ok {
		t.Fatalf("expected internal service to be fakeInternalService, got %T", svc.internalService)
	}
	if internalInstance != internalStub {
		t.Fatal("internal service instance mismatch")
	}
	if receivedEndpoint != "http://quota.local" {
		t.Fatalf("expected endpoint 'http://quota.local', got %q", receivedEndpoint)
	}
	if svc.iamClient == nil {
		t.Fatal("expected IAM client to be initialized")
	}
}

func TestNewServiceUsesConfigEndpoint(t *testing.T) {
	cfg := &config.Configuration{}
	cfg.Image.Common.Quota.QuotaManagerEndpoint = "http://cfg-endpoint"
	restoreCfg := config.SetConfigForTest(cfg)
	defer restoreCfg()

	quotaStub := &fakeQuotaClient{}
	var receivedEndpoint string
	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return stubImageRepository{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return stubOperationRepository{}, nil },
		func(_ repositories.ImageRepository, _ repositories.OperationRepository) (internalservice.InternalService, error) {
			return &fakeInternalService{}, nil
		},
		func(endpoint string) (clients.QuotaClient, error) {
			receivedEndpoint = endpoint
			return quotaStub, nil
		},
		func() (clients.RegistryClient, error) { return &fakeRegistryClient{}, nil },
	)
	defer restoreConstructors()

	_, err := NewService(&gorm.DB{}, &fakeMQ{}, "   ")
	if err != nil {
		t.Fatalf("NewService returned error: %v", err)
	}
	if receivedEndpoint != "http://cfg-endpoint" {
		t.Fatalf("expected endpoint from config, got %q", receivedEndpoint)
	}
}

func TestNewServiceConfigMissing(t *testing.T) {
	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return stubImageRepository{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return stubOperationRepository{}, nil },
		func(_ repositories.ImageRepository, _ repositories.OperationRepository) (internalservice.InternalService, error) {
			return &fakeInternalService{}, nil
		},
		func(endpoint string) (clients.QuotaClient, error) {
			_ = endpoint
			return &fakeQuotaClient{}, nil
		},
		func() (clients.RegistryClient, error) { return &fakeRegistryClient{}, nil },
	)
	defer restoreConstructors()

	restoreCfg := config.SetConfigForTest(nil)
	defer restoreCfg()

	_, err := NewService(&gorm.DB{}, &fakeMQ{}, "http://quota")
	if err == nil {
		t.Fatal("expected error when configuration is nil")
	}
	if !strings.Contains(err.Error(), "configuration not initialized") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestNewServiceImageRepositoryError(t *testing.T) {
	restoreCfg := config.SetConfigForTest(&config.Configuration{})
	defer restoreCfg()

	expectedErr := errors.New("img repo error")
	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return nil, expectedErr },
		nil,
		nil,
		nil,
		nil,
	)
	defer restoreConstructors()

	_, err := NewService(&gorm.DB{}, &fakeMQ{}, "http://quota")
	if err == nil {
		t.Fatal("expected error from image repository constructor")
	}
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestNewServiceOperationRepositoryError(t *testing.T) {
	restoreCfg := config.SetConfigForTest(&config.Configuration{})
	defer restoreCfg()

	operationErr := errors.New("operation repo error")
	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return stubImageRepository{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return nil, operationErr },
		nil,
		nil,
		nil,
	)
	defer restoreConstructors()

	_, err := NewService(&gorm.DB{}, &fakeMQ{}, "http://quota")
	if err == nil {
		t.Fatal("expected error from operation repository constructor")
	}
	if !errors.Is(err, operationErr) {
		t.Fatalf("expected %v, got %v", operationErr, err)
	}
}

func TestNewServiceInternalServiceError(t *testing.T) {
	restoreCfg := config.SetConfigForTest(&config.Configuration{})
	defer restoreCfg()

	internalErr := errors.New("internal service error")
	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return stubImageRepository{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return stubOperationRepository{}, nil },
		func(_ repositories.ImageRepository, _ repositories.OperationRepository) (internalservice.InternalService, error) {
			return nil, internalErr
		},
		nil,
		nil,
	)
	defer restoreConstructors()

	_, err := NewService(&gorm.DB{}, &fakeMQ{}, "http://quota")
	if err == nil {
		t.Fatal("expected error from internal service constructor")
	}
	if !errors.Is(err, internalErr) {
		t.Fatalf("expected %v, got %v", internalErr, err)
	}
}

func TestNewServiceRegistryError(t *testing.T) {
	restoreCfg := config.SetConfigForTest(&config.Configuration{})
	defer restoreCfg()

	registryErr := errors.New("registry error")
	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return stubImageRepository{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return stubOperationRepository{}, nil },
		func(_ repositories.ImageRepository, _ repositories.OperationRepository) (internalservice.InternalService, error) {
			return &fakeInternalService{}, nil
		},
		nil,
		func() (clients.RegistryClient, error) { return nil, registryErr },
	)
	defer restoreConstructors()

	_, err := NewService(&gorm.DB{}, &fakeMQ{}, "http://quota")
	if err == nil {
		t.Fatal("expected error from registry constructor")
	}
	if !errors.Is(err, registryErr) {
		t.Fatalf("expected %v, got %v", registryErr, err)
	}
}

func TestNewServiceQuotaEndpointMissing(t *testing.T) {
	cfg := &config.Configuration{}
	cfg.Image.Common.Quota.QuotaManagerEndpoint = ""
	restoreCfg := config.SetConfigForTest(cfg)
	defer restoreCfg()

	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return stubImageRepository{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return stubOperationRepository{}, nil },
		func(_ repositories.ImageRepository, _ repositories.OperationRepository) (internalservice.InternalService, error) {
			return &fakeInternalService{}, nil
		},
		nil,
		func() (clients.RegistryClient, error) { return &fakeRegistryClient{}, nil },
	)
	defer restoreConstructors()

	_, err := NewService(&gorm.DB{}, &fakeMQ{}, "  ")
	if err == nil {
		t.Fatal("expected error when quota endpoint missing")
	}
	if !strings.Contains(err.Error(), "quota manager endpoint is not configured") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestNewServiceQuotaClientError(t *testing.T) {
	cfg := &config.Configuration{}
	cfg.Image.Common.Quota.QuotaManagerEndpoint = "http://cfg"
	restoreCfg := config.SetConfigForTest(cfg)
	defer restoreCfg()

	quotaErr := errors.New("quota error")
	restoreConstructors := overrideConstructors(
		func(*gorm.DB) (repositories.ImageRepository, error) { return stubImageRepository{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return stubOperationRepository{}, nil },
		func(_ repositories.ImageRepository, _ repositories.OperationRepository) (internalservice.InternalService, error) {
			return &fakeInternalService{}, nil
		},
		func(endpoint string) (clients.QuotaClient, error) {
			_ = endpoint
			return nil, quotaErr
		},
		func() (clients.RegistryClient, error) { return &fakeRegistryClient{}, nil },
	)
	defer restoreConstructors()

	_, err := NewService(&gorm.DB{}, &fakeMQ{}, "")
	if err == nil {
		t.Fatal("expected error when quota client creation fails")
	}
	if !errors.Is(err, quotaErr) {
		t.Fatalf("expected %v, got %v", quotaErr, err)
	}
}

func TestPrepareSourceImage(t *testing.T) {
	logger := newTestLogger()

	t.Run("invalid source type", func(t *testing.T) {
		setup := newTestSetup()
		req := &proto.CreateImageRequest{SourceType: "upload", From: "registry.local/repo:tag"}
		if _, err := setup.svc.prepareSourceImage(req, logger, "en"); err == nil ||
			!localerrors.IsError(err, codes.InvalidArguments) {
			t.Fatalf("expected invalid arguments, got %v", err)
		}
	})

	t.Run("missing source fq", func(t *testing.T) {
		setup := newTestSetup()
		req := &proto.CreateImageRequest{SourceType: "import", From: "  "}
		if _, err := setup.svc.prepareSourceImage(req, logger, "en"); err == nil ||
			!localerrors.IsError(err, codes.InvalidArguments) {
			t.Fatalf("expected invalid arguments for empty FQIN, got %v", err)
		}
	})

	t.Run("registry client missing", func(t *testing.T) {
		setup := newTestSetup()
		setup.svc.registryClient = nil
		req := &proto.CreateImageRequest{SourceType: "import", From: "registry.local/repo:tag"}
		if _, err := setup.svc.prepareSourceImage(req, logger, "en"); err == nil ||
			!localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed when registry missing, got %v", err)
		}
	})

	t.Run("registry error", func(t *testing.T) {
		setup := newTestSetup()
		setup.registry.sizeErr = errors.New("boom")
		req := &proto.CreateImageRequest{SourceType: "import", From: "registry.local/repo:tag"}
		if _, err := setup.svc.prepareSourceImage(req, logger, "en"); err == nil ||
			!localerrors.IsError(err, codes.InvalidArguments) {
			t.Fatalf("expected invalid arguments when registry fails, got %v", err)
		}
	})

	t.Run("negative size", func(t *testing.T) {
		setup := newTestSetup()
		setup.registry.size = -1
		req := &proto.CreateImageRequest{SourceType: "import", From: "registry.local/repo:tag"}
		if _, err := setup.svc.prepareSourceImage(req, logger, "en"); err == nil ||
			!localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed for negative size, got %v", err)
		}
	})

	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		setup.registry.size = 4096
		req := &proto.CreateImageRequest{SourceType: "import", From: "registry.local/repo:tag"}
		size, err := setup.svc.prepareSourceImage(req, logger, "en")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if size != setup.registry.size {
			t.Fatalf("unexpected size: got %d want %d", size, setup.registry.size)
		}
	})
}

type fakeRegistryClient struct {
	copyErr   error
	deleteErr error
	sizeErr   error
	size      int64
	sizes     map[string]int64
}

func (f *fakeRegistryClient) CopyImage(_, _ string) error {
	return f.copyErr
}

func (f *fakeRegistryClient) DeleteImage(_ string) error {
	return f.deleteErr
}

func (f *fakeRegistryClient) GetImageSize(internalFQIN string) (int64, error) {
	if f.sizeErr != nil {
		return 0, f.sizeErr
	}
	if f.sizes != nil {
		if size, ok := f.sizes[internalFQIN]; ok {
			return size, nil
		}
	}
	return f.size, nil
}

type testSetup struct {
	svc      *Service
	internal *fakeInternalService
	mq       *fakeMQ
	quota    *fakeQuotaClient
	registry *fakeRegistryClient
	iam      *iamStub
}

type adminScopeStub struct {
	projectIDs        map[types.UUID]struct{}
	organizationIDs   map[types.UUID]struct{}
	projectsByOrg     map[types.UUID][]types.UUID
	projectNames      map[types.UUID]string
	organizationNames map[types.UUID]string
}

func newAdminScopeStub() *adminScopeStub {
	return &adminScopeStub{
		projectIDs:        make(map[types.UUID]struct{}),
		organizationIDs:   make(map[types.UUID]struct{}),
		projectsByOrg:     make(map[types.UUID][]types.UUID),
		projectNames:      make(map[types.UUID]string),
		organizationNames: make(map[types.UUID]string),
	}
}

func (a *adminScopeStub) HasProject(id types.UUID) bool {
	if a == nil {
		return false
	}
	_, ok := a.projectIDs[id]
	return ok
}

func (a *adminScopeStub) HasOrganization(id types.UUID) bool {
	if a == nil {
		return false
	}
	_, ok := a.organizationIDs[id]
	return ok
}

func (a *adminScopeStub) ProjectsForOrg(id types.UUID) []types.UUID {
	if a == nil {
		return nil
	}
	projects := a.projectsByOrg[id]
	if len(projects) == 0 {
		return nil
	}
	out := make([]types.UUID, len(projects))
	copy(out, projects)
	return out
}

func (a *adminScopeStub) ProjectIDs() []types.UUID {
	if a == nil || len(a.projectIDs) == 0 {
		return nil
	}
	out := make([]types.UUID, 0, len(a.projectIDs))
	for id := range a.projectIDs {
		out = append(out, id)
	}
	return out
}

func (a *adminScopeStub) OrganizationIDs() []types.UUID {
	if a == nil || len(a.organizationIDs) == 0 {
		return nil
	}
	out := make([]types.UUID, 0, len(a.organizationIDs))
	for id := range a.organizationIDs {
		out = append(out, id)
	}
	return out
}

func (a *adminScopeStub) OrganizationNames() map[types.UUID]string {
	if a == nil || len(a.organizationNames) == 0 {
		return nil
	}
	out := make(map[types.UUID]string, len(a.organizationNames))
	for id, name := range a.organizationNames {
		out[id] = name
	}
	return out
}

func (a *adminScopeStub) ProjectNames() map[types.UUID]string {
	if a == nil || len(a.projectNames) == 0 {
		return nil
	}
	out := make(map[types.UUID]string, len(a.projectNames))
	for id, name := range a.projectNames {
		out[id] = name
	}
	return out
}

func newTestSetup() *testSetup {
	internal := &fakeInternalService{}
	mq := &fakeMQ{}
	quota := &fakeQuotaClient{}
	registry := &fakeRegistryClient{}
	iam := &iamStub{}
	svc := &Service{
		internalService: internal,
		mqClient:        mq,
		quotaClient:     quota,
		registryClient:  registry,
		iamClient:       iam,
	}
	return &testSetup{svc: svc, internal: internal, mq: mq, quota: quota, registry: registry, iam: iam}
}

func runRetryWorker() func() {
	stopCh := make(chan struct{})
	oldPeriod := retryhandler.DefaultWorkPeriod
	retryhandler.DefaultWorkPeriod = time.Millisecond
	go retryhandler.GetInstance().Run(stopCh)
	return func() {
		close(stopCh)
		time.Sleep(5 * time.Millisecond)
		retryhandler.DefaultWorkPeriod = oldPeriod
	}
}

func buildHeader(userID int64, orgID, projectID types.UUID, traceID string) *pbcommon.Header {
	return &pbcommon.Header{
		User: &pbcommon.User{Id: userID},
		Context: &pbcommon.Context{
			OrganizationId: orgID.String(),
			ProjectId:      projectID.String(),
		},
		Trace:          &pbcommon.Trace{Id: traceID},
		AcceptLanguage: "en",
	}
}

func waitForCondition(timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return cond()
}

func TestServiceCreateImageSuccess(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	orgID := types.NewUUID()
	projectID := types.NewUUID()
	traceID := "trace-success"
	header := buildHeader(101, orgID, projectID, traceID)
	req := &proto.CreateImageRequest{
		Header:     header,
		Name:       "sample",
		Tag:        "v1",
		From:       "registry.local/library/sample:latest",
		SourceType: "import",
		UsedFor:    []string{"training"},
	}

	setup.registry.size = 2048
	setup.quota.responses = []*qmpb.StorageQuotaResponse{
		{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}},
	}

	var capturedID types.UUID
	setup.internal.createImageFn = func(in *internalservice.CreateImageRequest) (*models.Image, string, error) {
		capturedID = in.ImageID
		return &models.Image{
			ID:         in.ImageID,
			Name:       in.Name,
			Tag:        in.Tag,
			Type:       models.Custom,
			OwnerType:  types.OwnerTypeUser,
			OwnerID:    in.OwnerID,
			SourceFrom: in.From,
		}, "op-create", nil
	}

	ctx := trace.SetTraceInfo(context.Background(), traceID, 101)
	resp, err := setup.svc.CreateImage(ctx, req)
	if err != nil {
		t.Fatalf("create image failed: %v", err)
	}
	if resp.Id == "" || resp.OperationId != "op-create" {
		t.Fatalf("unexpected response: %#v", resp)
	}
	if capturedID.String() != resp.Id {
		t.Fatalf("response ID mismatch: got %s want %s", resp.Id, capturedID)
	}

	if !waitForCondition(100*time.Millisecond, func() bool {
		setup.mq.mu.Lock()
		defer setup.mq.mu.Unlock()
		return len(setup.mq.messages) > 0
	}) {
		t.Fatal("expected import message to be published")
	}

	setup.mq.mu.Lock()
	message := append([]byte(nil), setup.mq.messages[0]...)
	setup.mq.mu.Unlock()

	var payload map[string]interface{}
	if err := json.Unmarshal(message, &payload); err != nil {
		t.Fatalf("invalid message payload: %v", err)
	}
	if fmt.Sprint(payload["trace_id"]) != traceID {
		t.Fatalf("unexpected trace id: %v", payload["trace_id"])
	}
	if fmt.Sprint(payload["operation_type"]) != "import" {
		t.Fatalf("unexpected operation type: %v", payload["operation_type"])
	}

	if !waitForCondition(100*time.Millisecond, func() bool {
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		return len(setup.quota.requests) == 1
	}) {
		t.Fatal("expected single quota reservation request")
	}

	setup.quota.mu.Lock()
	defer setup.quota.mu.Unlock()
	reqBytes := setup.quota.requests[0].GetStorageQuotaUsageList()[0].GetUsageBytes()
	if reqBytes != setup.registry.size {
		t.Fatalf("quota request size mismatch: got %d want %d", reqBytes, setup.registry.size)
	}
}

func TestServiceCreateImageUniqueConstraint(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	orgID := types.NewUUID()
	projectID := types.NewUUID()
	req := &proto.CreateImageRequest{
		Header:     buildHeader(202, orgID, projectID, "trace-duplicate"),
		Name:       "dup",
		Tag:        "v1",
		From:       "registry.local/dup:latest",
		SourceType: "import",
		UsedFor:    []string{"inference"},
	}

	setup.registry.size = 1024
	setup.quota.responses = []*qmpb.StorageQuotaResponse{
		{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}},
	}
	setup.internal.createImageFn = func(*internalservice.CreateImageRequest) (*models.Image, string, error) {
		return nil, "", &pgconn.PgError{Code: "23505"}
	}

	_, err := setup.svc.CreateImage(context.Background(), req)
	if err == nil {
		t.Fatal("expected duplicate error")
	}
	if !localerrors.IsError(err, codes.ImageAlreadyExists) {
		t.Fatalf("expected image already exists error, got %v", err)
	}

	if !waitForCondition(200*time.Millisecond, func() bool {
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		return len(setup.quota.requests) >= 2
	}) {
		t.Fatal("expected quota release request to be issued")
	}
}

func TestServiceCreateImageErrors(t *testing.T) {
	t.Run("invalid header", func(t *testing.T) {
		setup := newTestSetup()
		if _, err := setup.svc.CreateImage(context.Background(), &proto.CreateImageRequest{}); err == nil {
			t.Fatal("expected error for missing header")
		}
	})

	t.Run("membership denied", func(t *testing.T) {
		setup := newTestSetup()
		userID := int64(303)
		orgID := types.NewUUID()
		projectID := types.NewUUID()
		req := &proto.CreateImageRequest{
			Header:     buildHeader(userID, orgID, projectID, "trace-create-membership"),
			Name:       "sample",
			Tag:        "v1",
			From:       "registry.local/sample:latest",
			SourceType: "import",
		}
		setup.registry.size = 256
		setup.iam.canCreateImageInProjectFn = func(int64, types.UUID, bool, bool) (bool, error) { return false, nil }
		if _, err := setup.svc.CreateImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("prepare source failure", func(t *testing.T) {
		setup := newTestSetup()
		req := &proto.CreateImageRequest{
			Header:     buildHeader(401, types.NewUUID(), types.NewUUID(), "trace-create-source"),
			Name:       "bad",
			Tag:        "latest",
			SourceType: "build",
		}
		if _, err := setup.svc.CreateImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.InvalidArguments) {
			t.Fatalf("expected invalid arguments, got %v", err)
		}
	})

	t.Run("save requires source image id", func(t *testing.T) {
		setup := newTestSetup()
		req := &proto.CreateImageRequest{
			Header:     buildHeader(402, types.NewUUID(), types.NewUUID(), "trace-create-save-source-image-id"),
			Name:       "save-img",
			Tag:        "latest",
			From:       types.NewUUID().String(),
			SourceType: "save",
			UsedFor:    []string{"training"},
		}
		if _, err := setup.svc.CreateImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.InvalidArguments) ||
			!strings.Contains(err.Error(), i18n.T("en", i18n.ImageSourceImageIDRequiredForSave.ID)) {
			t.Fatalf("expected source_image_id required error, got %v", err)
		}
	})

	t.Run("quota reservation error", func(t *testing.T) {
		setup := newTestSetup()
		setup.registry.size = 512
		setup.quota.err = errors.New("quota backend down")
		req := &proto.CreateImageRequest{
			Header:     buildHeader(505, types.NewUUID(), types.NewUUID(), "trace-create-quota"),
			Name:       "quota",
			Tag:        "v1",
			From:       "registry.local/quota:v1",
			SourceType: "import",
		}
		if _, err := setup.svc.CreateImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed, got %v", err)
		}
	})

	t.Run("ensure image already exists", func(t *testing.T) {
		setup := newTestSetup()
		userID := int64(606)
		orgID := types.NewUUID()
		projectID := types.NewUUID()
		setup.registry.size = 1024
		setup.quota.responses = []*qmpb.StorageQuotaResponse{
			{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}},
		}
		setup.internal.existsByFQINFn = func(string) (bool, error) { return true, nil }
		req := &proto.CreateImageRequest{
			Header:     buildHeader(userID, orgID, projectID, "trace-create-exist"),
			Name:       "exists",
			Tag:        "v1",
			From:       "registry.local/exists:v1",
			SourceType: "import",
		}
		if _, err := setup.svc.CreateImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.ImageAlreadyExists) {
			t.Fatalf("expected already exists, got %v", err)
		}
	})

	t.Run("ensure image check error", func(t *testing.T) {
		setup := newTestSetup()
		setup.registry.size = 2048
		setup.quota.responses = []*qmpb.StorageQuotaResponse{
			{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}},
		}
		setup.internal.existsByFQINFn = func(string) (bool, error) { return false, errors.New("db failure") }
		req := &proto.CreateImageRequest{
			Header:     buildHeader(707, types.NewUUID(), types.NewUUID(), "trace-create-check"),
			Name:       "check",
			Tag:        "latest",
			From:       "registry.local/check:latest",
			SourceType: "import",
		}
		if _, err := setup.svc.CreateImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed, got %v", err)
		}
	})
}

func TestReserveImageQuota(t *testing.T) {
	orgID := types.NewUUID()
	projectID := types.NewUUID()
	headerSnap := headerSnapshot{
		userID:    303,
		projectID: projectID,
		traceID:   "trace-quota",
	}
	req := &proto.CreateImageRequest{Header: buildHeader(303, orgID, projectID, headerSnap.traceID)}
	logger := newTestLogger()

	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		imageID := types.NewUUID()
		setup.quota.responses = []*qmpb.StorageQuotaResponse{
			{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}},
		}
		if err := setup.svc.reserveImageQuota(context.Background(), req, headerSnap, imageID, 42, logger); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		if len(setup.quota.requests) != 1 {
			t.Fatalf("expected single request, got %d", len(setup.quota.requests))
		}
		payload := setup.quota.requests[0].GetStorageQuotaUsageList()
		if len(payload) != 1 {
			t.Fatalf("unexpected usage list length: %d", len(payload))
		}
		if payload[0].GetUsageBytes() != 42 {
			t.Fatalf("unexpected usage bytes: %d", payload[0].GetUsageBytes())
		}
		if payload[0].GetAssetId() != imageID.String() {
			t.Fatalf("unexpected asset id: %s", payload[0].GetAssetId())
		}
	})

	t.Run("missing client", func(t *testing.T) {
		setup := newTestSetup()
		setup.svc.quotaClient = nil
		err := setup.svc.reserveImageQuota(context.Background(), req, headerSnap, types.NewUUID(), 10, logger)
		if err == nil {
			t.Fatal("expected error when quota client is nil")
		}
	})

	t.Run("call error", func(t *testing.T) {
		setup := newTestSetup()
		setup.quota.err = errors.New("backend failure")
		err := setup.svc.reserveImageQuota(context.Background(), req, headerSnap, types.NewUUID(), 10, logger)
		if err == nil || !localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed error, got %v", err)
		}
	})

	t.Run("empty response", func(t *testing.T) {
		setup := newTestSetup()
		setup.quota.responses = []*qmpb.StorageQuotaResponse{{}}
		err := setup.svc.reserveImageQuota(context.Background(), req, headerSnap, types.NewUUID(), 10, logger)
		if err == nil || !localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed error, got %v", err)
		}
	})

	t.Run("not pass", func(t *testing.T) {
		setup := newTestSetup()
		setup.quota.responses = []*qmpb.StorageQuotaResponse{
			{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: false, Message: "deny"}}},
		}
		err := setup.svc.reserveImageQuota(context.Background(), req, headerSnap, types.NewUUID(), 10, logger)
		if err == nil || !localerrors.IsError(err, codes.QuotaNotEnough) {
			t.Fatalf("expected quota not enough error, got %v", err)
		}
	})
}

func TestReserveSharedImageQuota(t *testing.T) {
	setup := newTestSetup()
	logger := newTestLogger()
	orgID := types.NewUUID()
	projectID := types.NewUUID()
	header := buildHeader(404, orgID, projectID, "trace-shared")
	imageID := types.NewUUID()
	image := &models.Image{
		ID:        imageID,
		OwnerType: types.OwnerTypeProject,
		OwnerID:   projectID.String(),
		ProjectID: &projectID,
		Name:      "shared",
		Tag:       "v1",
	}

	setup.quota.responses = []*qmpb.StorageQuotaResponse{
		{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}},
	}

	if err := setup.svc.reserveSharedImageQuota(context.Background(), header, image, logger); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	setup.quota.responses = []*qmpb.StorageQuotaResponse{
		{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: false, Message: "deny"}}},
	}
	if err := setup.svc.reserveSharedImageQuota(context.Background(), header, image, logger); err == nil ||
		!localerrors.IsError(err, codes.QuotaNotEnough) {
		t.Fatalf("expected quota not enough error, got %v", err)
	}

	setup.quota.err = errors.New("backend failure")
	if err := setup.svc.reserveSharedImageQuota(context.Background(), header, image, logger); err == nil ||
		!localerrors.IsError(err, codes.ImageOperationFailed) {
		t.Fatalf("expected operation failed error, got %v", err)
	}

	invalidImage := &models.Image{ID: types.NewUUID(), OwnerType: types.OwnerTypeUser}
	if err := setup.svc.reserveSharedImageQuota(context.Background(), header, invalidImage, logger); err == nil {
		t.Fatal("expected error for unsupported owner type")
	}
}

func TestShareImageSuccess(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	userID := int64(505)
	projectID := types.NewUUID()
	originID := types.NewUUID()
	originImage := &models.Image{
		ID:        originID,
		OwnerType: types.OwnerTypeUser,
		OwnerID:   strconv.FormatInt(userID, 10),
		Type:      models.Custom,
		Fqin:      "user/origin:tag",
		Size:      8192,
	}
	originLabels := []*models.ImageLabel{{Key: "k1", Value: "v1"}}
	setup.internal.getImageFn = func(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
		if id != originID {
			t.Fatalf("unexpected origin id: %s", id)
		}
		return originImage, originLabels, nil
	}

	var seenFQIN string
	setup.internal.existsByFQINFn = func(fqin string) (bool, error) {
		seenFQIN = fqin
		return false, nil
	}

	newImageID := types.NewUUID()
	setup.internal.createImageFromShareFn = func(img *models.Image, labels []*models.ImageLabel, origin types.UUID) (*models.Image, string, error) {
		if origin != originID {
			t.Fatalf("unexpected origin argument: %s", origin)
		}
		if len(labels) != 1 || labels[0].Key != "k1" || labels[0].Value != "v1" {
			t.Fatalf("labels not merged: %+v", labels)
		}
		img.ID = newImageID
		return img, "share-op", nil
	}

	setup.quota.responses = []*qmpb.StorageQuotaResponse{
		{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}},
	}

	traceID := "trace-share-success"
	ctx := trace.SetTraceInfo(context.Background(), traceID, userID)
	req := &proto.ShareImageRequest{
		Header:    buildHeader(userID, types.UUID{}, projectID, traceID),
		Id:        originID.String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
		OwnerId:   projectID.String(),
	}

	resp, err := setup.svc.ShareImage(ctx, req)
	if err != nil {
		t.Fatalf("share image failed: %v", err)
	}
	if resp.Id != newImageID.String() {
		t.Fatalf("unexpected response id: %s", resp.Id)
	}

	generatedRepo := utils.GenerateRepoName(types.OwnerTypeProject, req.OwnerId, originImage.Name, originImage.Tag)
	if seenFQIN != generatedRepo {
		t.Fatalf("exists check mismatch: got %s want %s", seenFQIN, generatedRepo)
	}

	if !waitForCondition(200*time.Millisecond, func() bool {
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		return len(setup.quota.requests) > 0
	}) {
		t.Fatal("expected quota reservation to occur")
	}

	if !waitForCondition(200*time.Millisecond, func() bool {
		setup.mq.mu.Lock()
		defer setup.mq.mu.Unlock()
		return len(setup.mq.messages) > 0
	}) {
		t.Fatal("expected share message to be published")
	}

	setup.mq.mu.Lock()
	message := append([]byte(nil), setup.mq.messages[0]...)
	setup.mq.mu.Unlock()
	var payload utils.ImageShareMessage
	if err := json.Unmarshal(message, &payload); err != nil {
		t.Fatalf("invalid share message: %v", err)
	}
	if payload.OperationType != "share" || payload.NewImageID != newImageID.String() {
		t.Fatalf("unexpected share payload: %+v", payload)
	}
}

func TestShareImageQuotaOrExistenceFailures(t *testing.T) {
	t.Run("existing image", func(t *testing.T) {
		setup := newTestSetup()
		originID := types.NewUUID()
		setup.internal.getImageFn = func(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
			if id != originID {
				t.Fatalf("unexpected id: %s", id)
			}
			return &models.Image{ID: originID, OwnerType: types.OwnerTypeUser, OwnerID: "1"}, nil, nil
		}
		setup.internal.existsByFQINFn = func(string) (bool, error) { return true, nil }
		setup.quota.responses = []*qmpb.StorageQuotaResponse{{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}}}
		_, err := setup.svc.ShareImage(context.Background(), &proto.ShareImageRequest{
			Header:    buildHeader(1, types.UUID{}, types.UUID{}, ""),
			Id:        originID.String(),
			OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
			OwnerId:   types.NewUUID().String(),
		})
		if !localerrors.IsError(err, codes.ImageAlreadyExists) {
			t.Fatalf("expected image already exists, got %v", err)
		}
	})

	t.Run("quota denied", func(t *testing.T) {
		setup := newTestSetup()
		originID := types.NewUUID()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return &models.Image{ID: originID, OwnerType: types.OwnerTypeUser, OwnerID: "1"}, nil, nil
		}
		setup.internal.existsByFQINFn = func(string) (bool, error) { return false, nil }
		setup.quota.responses = []*qmpb.StorageQuotaResponse{{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: false}}}}
		_, err := setup.svc.ShareImage(context.Background(), &proto.ShareImageRequest{
			Header:    buildHeader(1, types.UUID{}, types.UUID{}, ""),
			Id:        originID.String(),
			OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
			OwnerId:   types.NewUUID().String(),
		})
		if !localerrors.IsError(err, codes.QuotaNotEnough) {
			t.Fatalf("expected quota not enough, got %v", err)
		}
	})

	t.Run("exists check error", func(t *testing.T) {
		setup := newTestSetup()
		originID := types.NewUUID()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return &models.Image{ID: originID, OwnerType: types.OwnerTypeUser, OwnerID: "1"}, nil, nil
		}
		expectedErr := errors.New("db down")
		setup.internal.existsByFQINFn = func(string) (bool, error) { return false, expectedErr }
		setup.quota.responses = []*qmpb.StorageQuotaResponse{{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}}}
		_, err := setup.svc.ShareImage(context.Background(), &proto.ShareImageRequest{
			Header:    buildHeader(1, types.UUID{}, types.UUID{}, ""),
			Id:        originID.String(),
			OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
			OwnerId:   types.NewUUID().String(),
		})
		if !localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed, got %v", err)
		}
	})
}

func TestShareImageCreateFailures(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	userID := int64(66)
	originID := types.NewUUID()
	projectID := types.NewUUID()
	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return &models.Image{
			ID:        originID,
			OwnerType: types.OwnerTypeUser,
			OwnerID:   strconv.FormatInt(userID, 10),
			Type:      models.Custom,
		}, nil, nil
	}
	setup.internal.existsByFQINFn = func(string) (bool, error) { return false, nil }
	setup.quota.responses = []*qmpb.StorageQuotaResponse{{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}}}

	setup.internal.createImageFromShareFn = func(*models.Image, []*models.ImageLabel, types.UUID) (*models.Image, string, error) {
		return nil, "", &pgconn.PgError{Code: "23505"}
	}
	_, err := setup.svc.ShareImage(context.Background(), &proto.ShareImageRequest{
		Header:    buildHeader(userID, types.UUID{}, projectID, "share-unique"),
		Id:        originID.String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
		OwnerId:   projectID.String(),
	})
	if !localerrors.IsError(err, codes.ImageAlreadyExists) {
		t.Fatalf("expected image already exists, got %v", err)
	}
	if !waitForCondition(200*time.Millisecond, func() bool {
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		return len(setup.quota.requests) >= 2
	}) {
		t.Fatal("expected quota release to be scheduled")
	}

	setup.internal.createImageFromShareFn = func(*models.Image, []*models.ImageLabel, types.UUID) (*models.Image, string, error) {
		return nil, "", errors.New("insert failure")
	}
	_, err = setup.svc.ShareImage(context.Background(), &proto.ShareImageRequest{
		Header:    buildHeader(userID, types.UUID{}, projectID, "share-general"),
		Id:        originID.String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
		OwnerId:   projectID.String(),
	})
	if !localerrors.IsError(err, codes.ImageOperationFailed) {
		t.Fatalf("expected operation failed, got %v", err)
	}
}

func TestShareImagePermissionFailures(t *testing.T) {
	setup := newTestSetup()
	originID := types.NewUUID()
	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return &models.Image{ID: originID, OwnerType: types.OwnerTypeUser, OwnerID: "99"}, nil, nil
	}
	setup.internal.existsByFQINFn = func(string) (bool, error) { return false, nil }
	setup.quota.responses = []*qmpb.StorageQuotaResponse{{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}}}

	_, err := setup.svc.ShareImage(context.Background(), &proto.ShareImageRequest{
		Header:    buildHeader(1, types.UUID{}, types.UUID{}, "share-owner"),
		Id:        originID.String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
		OwnerId:   types.NewUUID().String(),
	})
	if !localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected ownership failure, got %v", err)
	}

	setup = newTestSetup()
	originOwner := strconv.FormatInt(77, 10)
	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return &models.Image{ID: originID, OwnerType: types.OwnerTypeUser, OwnerID: originOwner}, nil, nil
	}
	setup.internal.existsByFQINFn = func(string) (bool, error) { return false, nil }
	setup.quota.responses = []*qmpb.StorageQuotaResponse{{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}}}
	setup.iam.canShareImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) { return false, nil }
	_, err = setup.svc.ShareImage(context.Background(), &proto.ShareImageRequest{
		Header:    buildHeader(77, types.UUID{}, types.UUID{}, "share-permission"),
		Id:        originID.String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
		OwnerId:   types.NewUUID().String(),
	})
	if !localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected share permission denial, got %v", err)
	}

	setup = newTestSetup()
	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return &models.Image{ID: originID, OwnerType: types.OwnerTypeUser, OwnerID: originOwner}, nil, nil
	}
	setup.internal.existsByFQINFn = func(string) (bool, error) { return false, nil }
	setup.quota.responses = []*qmpb.StorageQuotaResponse{{Items: []*qmpb.StorageQuotaResponseDetail{{Pass: true}}}}
	_, err = setup.svc.ShareImage(context.Background(), &proto.ShareImageRequest{
		Header:    buildHeader(77, types.UUID{}, types.UUID{}, "share-invalid-owner"),
		Id:        originID.String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeUser),
		OwnerId:   "some-user",
	})
	if !localerrors.IsError(err, codes.InvalidArguments) {
		t.Fatalf("expected invalid arguments for user owner, got %v", err)
	}
}

func TestLoadShareOrigin(t *testing.T) {
	setup := newTestSetup()
	originID := types.NewUUID()
	projectID := types.NewUUID()

	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return &models.Image{
				ID:        originID,
				OwnerType: types.OwnerTypeUser,
				OwnerID:   "1",
			}, []*models.ImageLabel{
				{Key: "k", Value: "v"},
			}, nil
	}
	img, labels, err := setup.svc.loadShareOrigin(context.Background(), originID, originID.String(), "en")
	if err != nil || img.ID != originID || len(labels) != 1 {
		t.Fatalf("unexpected success result: %+v %+v %v", img, labels, err)
	}

	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return nil, nil, gorm.ErrRecordNotFound
	}
	_, _, err = setup.svc.loadShareOrigin(context.Background(), originID, originID.String(), "en")
	if !localerrors.IsError(err, codes.ImageNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return nil, nil, errors.New("failure")
	}
	_, _, err = setup.svc.loadShareOrigin(context.Background(), originID, originID.String(), "en")
	if !localerrors.IsError(err, codes.ImageShareFailed) {
		t.Fatalf("expected share failed, got %v", err)
	}

	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return &models.Image{ID: originID, OwnerType: types.OwnerTypePlatform, OwnerID: projectID.String()}, nil, nil
	}
	_, _, err = setup.svc.loadShareOrigin(context.Background(), originID, originID.String(), "en")
	if !localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied, got %v", err)
	}
}

func TestValidateShareTarget(t *testing.T) {
	origin := &models.Image{OwnerType: types.OwnerTypeProject, OwnerID: types.NewUUID().String()}
	req := &proto.ShareImageRequest{OwnerId: origin.OwnerID, OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject)}
	if _, err := validateShareTarget(origin, req, "en"); !localerrors.IsError(err, codes.InvalidArguments) {
		t.Fatalf("expected same owner failure, got %v", err)
	}

	req = &proto.ShareImageRequest{OwnerId: origin.OwnerID, OwnerType: "invalid"}
	if _, err := validateShareTarget(origin, req, "en"); !localerrors.IsError(err, codes.InvalidArguments) {
		t.Fatalf("expected invalid owner type, got %v", err)
	}

	req = &proto.ShareImageRequest{
		OwnerId:   types.NewUUID().String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeUser),
	}
	if _, err := validateShareTarget(origin, req, "en"); !localerrors.IsError(err, codes.InvalidArguments) {
		t.Fatalf("expected project-to-user rejection, got %v", err)
	}

	origin.OwnerType = types.OwnerTypeOrganization
	req = &proto.ShareImageRequest{
		OwnerId:   types.NewUUID().String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeProject),
	}
	if _, err := validateShareTarget(origin, req, "en"); !localerrors.IsError(err, codes.InvalidArguments) {
		t.Fatalf("expected organization-to-project rejection, got %v", err)
	}

	req = &proto.ShareImageRequest{
		OwnerId:   types.NewUUID().String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeUser),
	}
	if _, err := validateShareTarget(origin, req, "en"); !localerrors.IsError(err, codes.InvalidArguments) {
		t.Fatalf("expected organization-to-user rejection, got %v", err)
	}

	origin.OwnerType = types.OwnerTypeUser
	req = &proto.ShareImageRequest{
		OwnerId:   types.NewUUID().String(),
		OwnerType: utils.ToProtoOwnerType(types.OwnerTypeOrganization),
	}
	ownerType, err := validateShareTarget(origin, req, "en")
	if err != nil || ownerType != types.OwnerTypeOrganization {
		t.Fatalf("unexpected success: %v %v", ownerType, err)
	}
}

func TestListImagesUserModeSuccess(t *testing.T) {
	setup := newTestSetup()
	userID := int64(707)
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	header := buildHeader(userID, orgID, projectID, "trace-list-user")
	header.Context.ProjectName = "header-project"
	header.Context.OrganizationName = "header-org"

	image1ID := types.NewUUID()
	image2ID := types.NewUUID()
	image1 := &models.Image{
		ID:         image1ID,
		Name:       "alpha",
		Tag:        "v1",
		Type:       models.Custom,
		OwnerType:  types.OwnerTypeUser,
		OwnerID:    strconv.FormatInt(userID, 10),
		ProjectID:  &projectID,
		CreatorID:  userID,
		Status:     models.Active,
		UsedFor:    utils.ToModelUsedFor([]string{"training"}),
		SourceType: models.Import,
		Size:       1234,
	}
	image2 := &models.Image{
		ID:             image2ID,
		Name:           "beta",
		Tag:            "v2",
		Type:           models.Custom,
		OwnerType:      types.OwnerTypeProject,
		OwnerID:        projectID.String(),
		ProjectID:      &projectID,
		CreatorID:      808,
		Status:         models.Active,
		OrganizationID: &orgID,
	}

	labelMap := map[types.UUID][]*models.ImageLabel{
		image1ID: {{Key: "env", Value: "test"}},
		image2ID: {{Key: "team", Value: "ml"}},
	}

	setup.internal.listImagesFn = func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
		if filter.Name != "search" {
			t.Fatalf("unexpected filter name: %s", filter.Name)
		}
		if len(filter.Types) != 1 || filter.Types[0] != models.Custom {
			t.Fatalf("unexpected filter types: %+v", filter.Types)
		}
		if len(filter.SourceTypes) != 1 || filter.SourceTypes[0] != models.Import {
			t.Fatalf("unexpected source types: %+v", filter.SourceTypes)
		}
		if filter.From != "origin-image-id" {
			t.Fatalf("unexpected from filter: %q", filter.From)
		}
		if filter.UsedFor == 0 {
			t.Fatal("expected usedFor to be set")
		}
		if len(filter.Statuses) != 1 || filter.Statuses[0] != models.Active {
			t.Fatalf("unexpected statuses: %+v", filter.Statuses)
		}
		if len(filter.LabelKeys) != 1 || filter.LabelKeys[0] != "env" {
			t.Fatalf("unexpected label keys: %+v", filter.LabelKeys)
		}
		if len(filter.LabelExact) != 1 || filter.LabelExact["team"] != "ml" {
			t.Fatalf("unexpected label exact: %+v", filter.LabelExact)
		}
		if len(filter.OwnerTypes) != 2 {
			t.Fatalf("unexpected owner types: %+v", filter.OwnerTypes)
		}
		if len(filter.ProjectIDs) != 1 || filter.ProjectIDs[0] != projectID {
			t.Fatalf("project filter mismatch: %+v", filter.ProjectIDs)
		}
		if len(filter.OwnerIDs) != 4 {
			t.Fatalf("expected four owner IDs, got %d", len(filter.OwnerIDs))
		}
		if filter.SortBy != repositories.SortField("created_at") {
			t.Fatalf("unexpected sort field: %s", filter.SortBy)
		}
		if filter.SortOrder != repositories.SortOrder("asc") {
			t.Fatalf("unexpected sort order: %s", filter.SortOrder)
		}
		return []*models.Image{image1, image2}, 2, nil
	}

	setup.internal.getLabelsFn = func(id types.UUID) ([]*models.ImageLabel, error) {
		if labels, ok := labelMap[id]; ok {
			return labels, nil
		}
		return nil, nil
	}
	setup.internal.aggregateFn = func(filter *repositories.ImageFilter) (*repositories.ImageStatistics, error) {
		_ = filter
		return &repositories.ImageStatistics{
			OwnerTypeCounts: map[types.OwnerType]int32{
				types.OwnerTypeUser:    1,
				types.OwnerTypeProject: 1,
			},
			LabelCounts: map[string]int32{"env": 1, "team": 1},
		}, nil
	}

	setup.iam.canViewSharedImageFn = func(_ int64, _ types.UUID, ownerType string, _ bool, _ bool) (bool, error) {
		if ownerType == types.ProjectLevel {
			return true, nil
		}
		return true, nil
	}
	setup.iam.userNames = map[int64]string{userID: "owner", 808: "creator"}
	setup.iam.orgUnits = map[string]string{projectID.String(): "project-from-iam", orgID.String(): "org-from-iam"}

	req := &proto.ListImagesRequest{
		Header: header,
		Paging: &pbcommon.PagingRequest{
			Page:     1,
			PageSize: 10,
			Sort:     "created_at",
			Order:    "asc",
		},
		Name:       "search",
		From:       "origin-image-id",
		Type:       []string{"custom"},
		SourceType: []string{"import"},
		UsedFor:    []string{"training"},
		Status:     []string{"active"},
		LabelKeys:  []string{"env", ""},
		LabelExact: map[string]string{"team": "ml", "": "ignored"},
		Statistics: true,
		OwnerType:  []string{"user", "project"},
	}

	resp, err := setup.svc.ListImages(context.Background(), req)
	if err != nil {
		t.Fatalf("list images returned error: %v", err)
	}
	if resp.Paging == nil || resp.Paging.Total != 2 {
		t.Fatalf("unexpected paging info: %+v", resp.Paging)
	}
	if len(resp.Images) != 2 {
		t.Fatalf("expected 2 images, got %d", len(resp.Images))
	}
	if resp.Images[0].OwnerName == "" || resp.Images[1].ProjectName == "" {
		t.Fatalf("expected owner/project names to be populated: %#v %#v", resp.Images[0], resp.Images[1])
	}
	if resp.Statistics == nil || resp.Statistics.OwnerTypes[utils.ToProtoOwnerType(types.OwnerTypeUser)] != 1 {
		t.Fatalf("unexpected statistics: %+v", resp.Statistics)
	}
}

func TestListImagesAdminModeProjectScope(t *testing.T) {
	setup := newTestSetup()
	userID := int64(808)
	projectID := types.NewUUID()
	header := buildHeader(userID, types.NewUUID(), projectID, "trace-list-admin")
	header.Context.InManagementMode = true

	scope := newAdminScopeStub()
	scope.projectIDs[projectID] = struct{}{}
	scope.projectNames[projectID] = "admin-project"

	setup.iam.resolveAdminScopeFn = func(int64) (projectInternalAPI.AdminScope, error) {
		return scope, nil
	}

	setup.internal.listImagesFn = func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
		if filter.AdminScope == nil || len(filter.AdminScope.ProjectIDs) != 1 {
			t.Fatalf("unexpected admin scope filter: %+v", filter.AdminScope)
		}
		if filter.AdminScope.ProjectIDs[0] != projectID {
			t.Fatalf("project scope mismatch: %s", filter.AdminScope.ProjectIDs[0])
		}
		return []*models.Image{{
			ID:        types.NewUUID(),
			Name:      "admin-image",
			Tag:       "latest",
			OwnerType: types.OwnerTypeProject,
			OwnerID:   projectID.String(),
			ProjectID: &projectID,
		}}, 1, nil
	}
	setup.internal.getLabelsFn = func(types.UUID) ([]*models.ImageLabel, error) { return nil, nil }

	setup.iam.userNames = map[int64]string{userID: "admin"}
	setup.iam.orgUnits = map[string]string{}

	req := &proto.ListImagesRequest{Header: header, Paging: &pbcommon.PagingRequest{PageSize: 5}}
	resp, err := setup.svc.ListImages(context.Background(), req)
	if err != nil {
		t.Fatalf("list images admin mode failed: %v", err)
	}
	if len(resp.Images) != 1 {
		t.Fatalf("expected 1 image, got %d", len(resp.Images))
	}
	if resp.Images[0].ProjectId != projectID.String() {
		t.Fatalf("project ID not propagated: %+v", resp.Images[0])
	}
}

func TestListImagesConsoleModeProjectPermissionDenied(t *testing.T) {
	setup := newTestSetup()
	userID := int64(909)
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	header := buildHeader(userID, orgID, projectID, "trace-list-console")

	setup.iam.canViewSharedImageFn = func(_ int64, _ types.UUID, ownerType string, _ bool, _ bool) (bool, error) {
		if ownerType == types.ProjectLevel {
			return false, nil
		}
		return true, nil
	}

	setup.internal.listImagesFn = func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
		if !filter.EmptyResultNoSQL {
			t.Fatal("expected EmptyResultNoSQL to be true when permission denied")
		}
		return []*models.Image{}, 0, nil
	}
	setup.internal.getLabelsFn = func(types.UUID) ([]*models.ImageLabel, error) { return nil, nil }

	req := &proto.ListImagesRequest{
		Header: header,
		Mode:   types.ListModeConsole,
		Paging: &pbcommon.PagingRequest{PageSize: 3},
	}
	resp, err := setup.svc.ListImages(context.Background(), req)
	if err != nil {
		t.Fatalf("list images console mode failed: %v", err)
	}
	if resp.Paging.Total != 0 || len(resp.Images) != 0 {
		t.Fatalf("expected empty result due to permission denial, got: %+v", resp)
	}
}

func TestGetImage(t *testing.T) {
	setup := newTestSetup()
	imageID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	setup.internal.getImageFn = func(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
		if id != imageID {
			t.Fatalf("unexpected id: %s", id)
		}
		labels := []*models.ImageLabel{{Key: "k", Value: "v"}}
		return &models.Image{
			ID:        imageID,
			OwnerType: types.OwnerTypeUser,
			OwnerID:   "123",
			ProjectID: &projectID,
		}, labels, nil
	}
	resp, err := setup.svc.GetImage(context.Background(), &proto.GetImageRequest{
		Header: buildHeader(123, orgID, projectID, "trace-get"),
		Id:     imageID.String(),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Image == nil || resp.Image.Id != imageID.String() {
		t.Fatalf("unexpected response: %+v", resp)
	}

	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return nil, nil, gorm.ErrRecordNotFound
	}
	_, err = setup.svc.GetImage(context.Background(), &proto.GetImageRequest{
		Header: buildHeader(1, orgID, projectID, "trace-get-nf"),
		Id:     imageID.String(),
	})
	if !localerrors.IsError(err, codes.ImageNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return nil, nil, errors.New("db error")
	}
	_, err = setup.svc.GetImage(context.Background(), &proto.GetImageRequest{
		Header: buildHeader(1, orgID, projectID, "trace-get-fail"),
		Id:     imageID.String(),
	})
	if !localerrors.IsError(err, codes.GetImageFailed) {
		t.Fatalf("expected get image failed, got %v", err)
	}

	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return &models.Image{
			ID:        imageID,
			OwnerType: types.OwnerTypeProject,
			OwnerID:   projectID.String(),
			ProjectID: &projectID,
		}, nil, nil
	}
	setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
		return false, nil
	}
	_, err = setup.svc.GetImage(context.Background(), &proto.GetImageRequest{
		Header: buildHeader(2, orgID, projectID, "trace-get-deny"),
		Id:     imageID.String(),
	})
	if !localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied, got %v", err)
	}

	setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
		return false, errors.New("iam failure")
	}
	_, err = setup.svc.GetImage(context.Background(), &proto.GetImageRequest{
		Header: buildHeader(2, orgID, projectID, "trace-get-error"),
		Id:     imageID.String(),
	})
	if !localerrors.IsError(err, codes.ImageOperationFailed) {
		t.Fatalf("expected operation failed, got %v", err)
	}

	setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
		return &models.Image{
			ID:        imageID,
			OwnerType: types.OwnerTypeUser,
			OwnerID:   "456",
			ProjectID: &projectID,
		}, nil, nil
	}
	setup.iam.canViewUserImageFn = func(int64, types.UUID, bool, bool) (bool, error) {
		return false, nil
	}
	_, err = setup.svc.GetImage(context.Background(), &proto.GetImageRequest{
		Header: buildHeader(1, orgID, projectID, "trace-get-user-deny"),
		Id:     imageID.String(),
	})
	if !localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied for user image, got %v", err)
	}

	setup.iam.canViewUserImageFn = func(int64, types.UUID, bool, bool) (bool, error) {
		return false, errors.New("iam error")
	}
	_, err = setup.svc.GetImage(context.Background(), &proto.GetImageRequest{
		Header: buildHeader(1, orgID, projectID, "trace-get-user-error"),
		Id:     imageID.String(),
	})
	if !localerrors.IsError(err, codes.ImageOperationFailed) {
		t.Fatalf("expected operation failed for user image visibility, got %v", err)
	}

	if _, err := setup.svc.GetImage(context.Background(), &proto.GetImageRequest{Header: nil, Id: imageID.String()}); err == nil {
		t.Fatal("expected validation error for nil header")
	}
}

func TestPublishImportMessageFailure(t *testing.T) {
	setup := newTestSetup()
	setup.mq.publishErr = errors.New("mq down")
	setup.registry.size = 1
	image := &models.Image{
		ID:         types.NewUUID(),
		Name:       "n",
		Tag:        "t",
		Type:       models.Custom,
		OwnerType:  types.OwnerTypeUser,
		OwnerID:    "1",
		SourceFrom: "src",
	}
	ctx := trace.SetTraceInfo(context.Background(), "trace-publish", 1)
	if err := setup.svc.publishImportMessage(ctx, image, "op", "trace-publish"); err == nil {
		t.Fatal("expected publish failure")
	}
}

func TestServiceMetadataMethods(t *testing.T) {
	setup := newTestSetup()
	grpcServer := grpc.NewServer()
	setup.svc.AttachToServer(grpcServer)
	if setup.svc.ServiceName() != "ImageService" {
		t.Fatalf("unexpected service name: %s", setup.svc.ServiceName())
	}
	if metrics := setup.svc.CollectMetrics(); metrics == nil || len(metrics) != 0 {
		t.Fatalf("expected no collectors, got %#v", metrics)
	}
	if setup.svc.GetServiceHandlerRegisterFn() == nil {
		t.Fatal("expected non-nil handler register function")
	}
}

func TestResolveNameTag(t *testing.T) {
	origin := &models.Image{Name: "base", Tag: "v1"}
	req := &proto.ShareImageRequest{Name: "override", Tag: "latest"}
	name, tag := resolveNameTag(req, origin)
	if name != "override" || tag != "latest" {
		t.Fatalf("unexpected result: %s %s", name, tag)
	}

	req = &proto.ShareImageRequest{}
	name, tag = resolveNameTag(req, origin)
	if name != "base" || tag != "v1" {
		t.Fatalf("fallback result mismatch: %s %s", name, tag)
	}
}

func TestLabelConversionHelpers(t *testing.T) {
	if toLabelKeys(nil) != nil {
		t.Fatal("expected nil for nil input")
	}
	if keys := toLabelKeys([]string{"", "key"}); len(keys) != 1 || keys[0] != "key" {
		t.Fatalf("unexpected keys: %+v", keys)
	}
	if toLabelKeys([]string{""}) != nil {
		t.Fatal("expected nil result when no valid keys")
	}

	if toLabelExact(nil) != nil {
		t.Fatal("expected nil map for nil input")
	}
	if exact := toLabelExact(map[string]string{"": "drop", "keep": "value"}); len(exact) != 1 ||
		exact["keep"] != "value" {
		t.Fatalf("unexpected exact map: %+v", exact)
	}
	if toLabelExact(map[string]string{"": ""}) != nil {
		t.Fatal("expected nil when all keys empty")
	}
}

func TestModelConversionHelpers(t *testing.T) {
	if toModelOwnerTypes(nil) != nil {
		t.Fatal("expected nil owner types for nil input")
	}
	owners := toModelOwnerTypes([]string{utils.ToProtoOwnerType(types.OwnerTypeUser)})
	if len(owners) != 1 || owners[0] != types.OwnerTypeUser {
		t.Fatalf("unexpected owner types: %+v", owners)
	}

	if toModelImageTypes(nil) != nil {
		t.Fatal("expected nil image types for nil input")
	}
	imageTypes := toModelImageTypes([]string{utils.ToProtoImageType(models.Custom)})
	if len(imageTypes) != 1 || imageTypes[0] != models.Custom {
		t.Fatalf("unexpected image types: %+v", imageTypes)
	}

	if toModelSourceTypes(nil) != nil {
		t.Fatal("expected nil source types for nil input")
	}
	sourceTypes := toModelSourceTypes([]string{"import"})
	if len(sourceTypes) != 1 || sourceTypes[0] != models.Import {
		t.Fatalf("unexpected source types: %+v", sourceTypes)
	}

	if usedForMask, ok := toModelUsedFor(nil); ok || usedForMask != 0 {
		t.Fatalf("expected zero mask when input nil, got %d %v", usedForMask, ok)
	}
	if usedForMask, ok := toModelUsedFor([]string{"training"}); !ok || usedForMask == 0 {
		t.Fatalf("expected non-zero mask for training, got %d %v", usedForMask, ok)
	}

	if toModelStatuses(nil) != nil {
		t.Fatal("expected nil statuses for nil input")
	}
	statuses := toModelStatuses([]string{"active"})
	if len(statuses) != 1 || statuses[0] != models.Active {
		t.Fatalf("unexpected statuses: %+v", statuses)
	}
}

func TestIsManagementMode(t *testing.T) {
	if isManagementMode(nil) {
		t.Fatal("nil header should not be management mode")
	}
	if isManagementMode(&pbcommon.Header{}) {
		t.Fatal("missing context should not be management mode")
	}
	if !isManagementMode(&pbcommon.Header{Context: &pbcommon.Context{InManagementMode: true}}) {
		t.Fatal("expected management mode when flag set")
	}
	if isManagementMode(&pbcommon.Header{Context: &pbcommon.Context{InManagementMode: false}}) {
		t.Fatal("expected false when flag not set")
	}
}

func TestEnsureVisibility(t *testing.T) {
	ctx := trace.SetTraceInfo(context.Background(), "trace-visibility", 101)
	projectID := types.NewUUID()
	setup := newTestSetup()
	userOwned := &models.Image{
		ID:        types.NewUUID(),
		OwnerType: types.OwnerTypeUser,
		OwnerID:   "101",
		ProjectID: &projectID,
	}
	if err := setup.svc.ensureVisibility(ctx, userOwned, 101, false, "en"); err != nil {
		t.Fatalf("unexpected error for owner match: %v", err)
	}

	setup = newTestSetup()
	setup.iam.canViewUserImageFn = func(int64, types.UUID, bool, bool) (bool, error) {
		return false, errors.New("iam failure")
	}
	otherUser := &models.Image{
		ID:        types.NewUUID(),
		OwnerType: types.OwnerTypeUser,
		OwnerID:   "202",
		ProjectID: &projectID,
	}
	if err := setup.svc.ensureVisibility(ctx, otherUser, 101, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImageOperationFailed) {
		t.Fatalf("expected operation failed, got %v", err)
	}

	setup = newTestSetup()
	setup.iam.canViewUserImageFn = func(int64, types.UUID, bool, bool) (bool, error) {
		return false, nil
	}
	if err := setup.svc.ensureVisibility(ctx, otherUser, 101, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied, got %v", err)
	}

	shared := &models.Image{
		ID:        types.NewUUID(),
		OwnerType: types.OwnerTypeProject,
		OwnerID:   projectID.String(),
		ProjectID: &projectID,
	}
	setup = newTestSetup()
	setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
		return false, errors.New("view failed")
	}
	if err := setup.svc.ensureVisibility(ctx, shared, 101, true, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImageOperationFailed) {
		t.Fatalf("expected operation failed, got %v", err)
	}

	setup = newTestSetup()
	setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
		return false, nil
	}
	if err := setup.svc.ensureVisibility(ctx, shared, 101, true, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied, got %v", err)
	}

	setup = newTestSetup()
	setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
		return true, nil
	}
	if err := setup.svc.ensureVisibility(ctx, shared, 101, true, "en"); err != nil {
		t.Fatalf("unexpected error for shared visibility: %v", err)
	}
}

func TestEnsureOwnership(t *testing.T) {
	ctx := trace.SetTraceInfo(context.Background(), "trace-ownership", 303)
	setup := newTestSetup()
	userImage := &models.Image{OwnerType: types.OwnerTypeUser, OwnerID: "303"}
	if err := setup.svc.ensureOwnership(ctx, 303, userImage, "en"); err != nil {
		t.Fatalf("unexpected error for owner match: %v", err)
	}

	if err := setup.svc.ensureOwnership(ctx, 101, userImage, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied, got %v", err)
	}

	projectID := types.NewUUID()
	projectImage := &models.Image{OwnerType: types.OwnerTypeProject, OwnerID: projectID.String()}
	setup = newTestSetup()
	setup.iam.canManageImageFn = func(int64, types.UUID, string) (bool, error) {
		return false, nil
	}
	if err := setup.svc.ensureOwnership(ctx, 404, projectImage, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied when not admin, got %v", err)
	}

	setup = newTestSetup()
	setup.iam.canManageImageFn = func(int64, types.UUID, string) (bool, error) {
		return true, nil
	}
	if err := setup.svc.ensureOwnership(ctx, 404, projectImage, "en"); err != nil {
		t.Fatalf("unexpected error for project admin: %v", err)
	}

	orgID := types.NewUUID()
	orgImage := &models.Image{OwnerType: types.OwnerTypeOrganization, OwnerID: orgID.String()}
	if err := setup.svc.ensureOwnership(ctx, 505, orgImage, "en"); err != nil {
		t.Fatalf("unexpected error for organization admin: %v", err)
	}
}

func TestEnsureMembership(t *testing.T) {
	ctx := trace.SetTraceInfo(context.Background(), "trace-membership", 606)
	target := types.NewUUID()
	setup := newTestSetup()
	setup.iam.canCreateImageInProjectFn = func(int64, types.UUID, bool, bool) (bool, error) {
		return true, nil
	}
	if err := setup.svc.ensureMembership(ctx, 606, target, types.OwnerTypeProject, false, "en"); err != nil {
		t.Fatalf("unexpected error for project member: %v", err)
	}

	setup = newTestSetup()
	setup.iam.canCreateImageInProjectFn = func(int64, types.UUID, bool, bool) (bool, error) {
		return false, errors.New("membership error")
	}
	if err := setup.svc.ensureMembership(ctx, 606, target, types.OwnerTypeProject, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied, got %v", err)
	}

	setup = newTestSetup()
	if err := setup.svc.ensureMembership(ctx, 606, types.NewUUID(), types.OwnerTypePlatform, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied for unsupported scope, got %v", err)
	}
}

func TestEnsureSharePermission(t *testing.T) {
	ctx := trace.SetTraceInfo(context.Background(), "trace-share", 707)
	setup := newTestSetup()
	if err := setup.svc.ensureSharePermission(ctx, 707, "", "", false, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied for unsupported owner type, got %v", err)
	}

	if err := setup.svc.ensureSharePermission(ctx, 707, "", utils.ToProtoOwnerType(types.OwnerTypeUser), false, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.InvalidArguments) {
		t.Fatalf("expected invalid arguments for user owner type, got %v", err)
	}

	if err := setup.svc.ensureSharePermission(ctx, 707, "bad", utils.ToProtoOwnerType(types.OwnerTypeProject), false, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.InvalidArguments) {
		t.Fatalf("expected invalid arguments for bad owner id, got %v", err)
	}

	setup.iam.canShareImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
		return false, errors.New("share error")
	}
	ownerID := types.NewUUID().String()
	if err := setup.svc.ensureSharePermission(ctx, 707, ownerID, utils.ToProtoOwnerType(types.OwnerTypeProject), true, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied when IAM fails, got %v", err)
	}

	setup.iam.canShareImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
		return true, nil
	}
	if err := setup.svc.ensureSharePermission(ctx, 707, ownerID, utils.ToProtoOwnerType(types.OwnerTypeProject), true, false, "en"); err != nil {
		t.Fatalf("unexpected error for successful share permission: %v", err)
	}

	nilIAM := &Service{}
	if err := nilIAM.ensureSharePermission(ctx, 1, ownerID, utils.ToProtoOwnerType(types.OwnerTypeProject), false, false, "en"); err != nil {
		t.Fatalf("expected nil error when IAM client absent, got %v", err)
	}
}

func TestEnsureDeletePermission(t *testing.T) {
	ctx := trace.SetTraceInfo(context.Background(), "trace-delete", 808)
	setup := newTestSetup()
	userImage := &models.Image{ID: types.NewUUID(), OwnerType: types.OwnerTypeUser, OwnerID: "808"}
	if err := setup.svc.ensureDeletePermission(ctx, 808, userImage, false, "en"); err != nil {
		t.Fatalf("unexpected error for owner deletion: %v", err)
	}

	if err := setup.svc.ensureDeletePermission(ctx, 999, userImage, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied for non-owner, got %v", err)
	}

	// Test case: Admin can delete user image in management mode
	projectID := types.NewUUID()
	userImageInProject := &models.Image{
		ID:        types.NewUUID(),
		OwnerType: types.OwnerTypeUser,
		OwnerID:   "999", // Not 808
		ProjectID: &projectID,
	}

	setup.iam.canManageImageFn = func(userID int64, targetID types.UUID, scope string) (bool, error) {
		if userID == 808 && targetID == projectID && scope == utils.ToProtoOwnerType(types.OwnerTypeProject) {
			return true, nil
		}
		return false, nil
	}

	if err := setup.svc.ensureDeletePermission(ctx, 808, userImageInProject, true, "en"); err != nil {
		t.Fatalf("unexpected error for admin deletion of user image: %v", err)
	}

	// Test case: Admin cannot delete user image if NOT in management mode
	if err := setup.svc.ensureDeletePermission(ctx, 808, userImageInProject, false, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied for admin deletion of user image when not in management mode, got %v", err)
	}

	shared := &models.Image{ID: types.NewUUID(), OwnerType: types.OwnerTypeProject, OwnerID: projectID.String()}
	setup.iam.canDeleteSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
		return true, nil
	}
	if err := setup.svc.ensureDeletePermission(ctx, 808, shared, true, "en"); err != nil {
		t.Fatalf("unexpected error for shared delete: %v", err)
	}

	invalidShared := &models.Image{ID: types.NewUUID(), OwnerType: types.OwnerTypeOrganization, OwnerID: "bad"}
	if err := setup.svc.ensureDeletePermission(ctx, 808, invalidShared, true, "en"); err == nil ||
		!localerrors.IsError(err, codes.ImagePermissionDenied) {
		t.Fatalf("expected permission denied for bad owner id, got %v", err)
	}
}

func TestMergeLabels(t *testing.T) {
	origin := []*models.ImageLabel{
		{Key: "k1", Value: "v1"},
		{Key: "k2", Value: "v2"},
	}
	override := []*proto.ImageLabel{
		{Key: "k2", Value: "v2-new"},
		{Key: "k3", Value: ""},
		{Key: "k4", Value: "v4"},
	}
	merged := mergeLabels(origin, override)
	got := make(map[string]string, len(merged))
	for _, label := range merged {
		got[label.Key] = label.Value
	}
	want := map[string]string{
		"k1": "v1",
		"k2": "v2-new",
		"k4": "v4",
	}
	if len(got) != len(want) {
		t.Fatalf("label count mismatch: %d != %d", len(got), len(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("label mismatch for %s: got %s want %s", k, got[k], v)
		}
	}
}

func TestResolveSharedQuotaEntity(t *testing.T) {
	if _, _, err := resolveSharedQuotaEntity(nil, "en"); err == nil {
		t.Fatal("expected error for nil image")
	}

	projectID := types.NewUUID()
	img := &models.Image{OwnerType: types.OwnerTypeProject}
	if _, _, err := resolveSharedQuotaEntity(img, "en"); err == nil {
		t.Fatal("expected error for missing project ID")
	}

	img.ProjectID = &projectID
	entityID, ownerType, err := resolveSharedQuotaEntity(img, "en")
	if err != nil || entityID != projectID.String() || ownerType != types.OwnerTypeProject {
		t.Fatalf("unexpected project entity: id=%s ownerType=%v err=%v", entityID, ownerType, err)
	}

	orgID := types.NewUUID()
	img.OwnerType = types.OwnerTypeOrganization
	img.ProjectID = nil
	img.OrganizationID = &orgID
	entityID, ownerType, err = resolveSharedQuotaEntity(img, "en")
	if err != nil || entityID != orgID.String() || ownerType != types.OwnerTypeOrganization {
		t.Fatalf("unexpected org entity: id=%s ownerType=%v err=%v", entityID, ownerType, err)
	}

	img.OwnerType = types.OwnerTypePlatform
	entityID, ownerType, err = resolveSharedQuotaEntity(img, "en")
	platformID := api.GetPlatformID().String()
	if err != nil || entityID != platformID || ownerType != types.OwnerTypePlatform {
		t.Fatalf("unexpected platform entity: id=%s ownerType=%v err=%v", entityID, ownerType, err)
	}

	img.OwnerType = types.OwnerType(999)
	if _, _, err := resolveSharedQuotaEntity(img, "en"); err == nil {
		t.Fatal("expected error for unsupported owner type")
	}
}

func TestBuildSharedImageForPlatform(t *testing.T) {
	origin := &models.Image{
		ID:          types.NewUUID(),
		Name:        "origin",
		Tag:         "v1",
		Description: "desc",
		OwnerType:   types.OwnerTypeUser,
		OwnerID:     "1",
	}
	ctx := context.Background()
	req := &proto.ShareImageRequest{
		OwnerId:     api.GetPlatformID().String(),
		Description: "new desc",
	}
	result := buildSharedImage(ctx, origin, "new", "latest", "repo", req, types.OwnerTypePlatform, nil)
	if result.OwnerType != types.OwnerTypePlatform {
		t.Fatalf("unexpected owner type: %v", result.OwnerType)
	}
	if result.OwnerID != api.GetPlatformID().String() {
		t.Fatalf("unexpected owner id: %s", result.OwnerID)
	}
	if result.Description != "new desc" {
		t.Fatalf("unexpected description: %s", result.Description)
	}
	if result.ProjectID != nil || result.OrganizationID != nil {
		t.Fatal("platform share should clear project and organization IDs")
	}
	if result.Name != "new" || result.Tag != "latest" || result.Fqin != "repo" {
		t.Fatalf("unexpected base fields: %#v", result)
	}
	if result.ID == origin.ID {
		t.Fatal("clone should allocate a new ID")
	}
}

func TestPopulateProjectOwnership(t *testing.T) {
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	req := &proto.ShareImageRequest{OwnerId: projectID.String()}
	iam := &iamStub{projectOrgID: orgID}
	image := &models.Image{}
	populateProjectOwnership(newTestLogger(), image, req, iam)
	if image.ProjectID == nil || image.ProjectID.String() != projectID.String() {
		t.Fatalf("project ID not set: %+v", image.ProjectID)
	}
	if image.OrganizationID == nil || image.OrganizationID.String() != orgID.String() {
		t.Fatalf("organization ID not set: %+v", image.OrganizationID)
	}

	failingIAM := &iamStub{projectOrgErr: errors.New("lookup failed")}
	image = &models.Image{}
	populateProjectOwnership(newTestLogger(), image, req, failingIAM)
	if image.OrganizationID == nil {
		t.Fatal("organization ID pointer should be initialized")
	}
	if !image.OrganizationID.IsEmpty() {
		t.Fatalf("organization ID should be empty on error: %#v", image.OrganizationID)
	}
}

func TestValidateGetStatisticsRequest(t *testing.T) {
	if err := validateGetStatisticsRequest("", "", "en"); err == nil {
		t.Fatal("expected error for empty target type")
	}
	ownerType := utils.ToProtoOwnerType(types.OwnerTypeProject)
	if err := validateGetStatisticsRequest(ownerType, "", "en"); err == nil {
		t.Fatal("expected error for missing target ID")
	}
	ownerType = utils.ToProtoOwnerType(types.OwnerTypePlatform)
	if err := validateGetStatisticsRequest(ownerType, "", "en"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRequiresTargetID(t *testing.T) {
	project := utils.ToProtoOwnerType(types.OwnerTypeProject)
	if !requiresTargetID(project) {
		t.Fatal("project scope should require ID")
	}
	platform := utils.ToProtoOwnerType(types.OwnerTypePlatform)
	if requiresTargetID(platform) {
		t.Fatal("platform scope should not require ID")
	}
}

func TestOwnerIDHelpers(t *testing.T) {
	ownerIDs := newOwnerIDSet(42)
	if _, ok := ownerIDs["42"]; !ok {
		t.Fatal("initial owner ID missing")
	}
	addOwnerID(ownerIDs, "")
	addOwnerID(ownerIDs, "other")
	addOwnerIDsFromMap(ownerIDs, map[string]string{"extra": "name"})
	slice := ownerIDSlice(ownerIDs)
	sort.Strings(slice)
	expected := []string{"42", "extra", "other"}
	sort.Strings(expected)
	if len(slice) != len(expected) {
		t.Fatalf("unexpected slice length: %d", len(slice))
	}
	for i, v := range expected {
		if slice[i] != v {
			t.Fatalf("ownerIDSlice mismatch at %d: got %s want %s", i, slice[i], v)
		}
	}
}

func TestApplyStatisticsTargetFilter(t *testing.T) {
	svc := &Service{}
	ownerIDs := newOwnerIDSet(1)
	filter := &repositories.ImageFilter{}
	projectID := types.NewUUID()
	err := svc.applyStatisticsTargetFilter(
		utils.ToProtoOwnerType(types.OwnerTypeProject),
		projectID.String(),
		filter,
		nil,
		ownerIDs,
		"en",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(filter.ProjectIDs) != 1 || filter.ProjectIDs[0].String() != projectID.String() {
		t.Fatalf("project filter mismatch: %+v", filter.ProjectIDs)
	}
	if _, ok := ownerIDs[projectID.String()]; !ok {
		t.Fatal("project ID not recorded in owner IDs")
	}

	ownerIDs = newOwnerIDSet(1)
	filter = &repositories.ImageFilter{}
	orgID := types.NewUUID()
	orgUnits := map[string]string{"org-extra": "org"}
	err = svc.applyStatisticsTargetFilter(
		utils.ToProtoOwnerType(types.OwnerTypeOrganization),
		orgID.String(),
		filter,
		orgUnits,
		ownerIDs,
		"en",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if filter.OrganizationID.String() != orgID.String() {
		t.Fatalf("organization filter mismatch: %s", filter.OrganizationID.String())
	}
	if _, ok := ownerIDs[orgID.String()]; !ok {
		t.Fatal("organization ID not recorded in owner IDs")
	}
	if _, ok := ownerIDs["org-extra"]; !ok {
		t.Fatal("related org IDs not propagated")
	}

	ownerIDs = newOwnerIDSet(1)
	filter = &repositories.ImageFilter{}
	err = svc.applyStatisticsTargetFilter(
		utils.ToProtoOwnerType(types.OwnerTypePlatform),
		"",
		filter,
		map[string]string{"k": "v"},
		ownerIDs,
		"en",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	platformID := api.GetPlatformID().String()
	if _, ok := ownerIDs[platformID]; !ok {
		t.Fatal("platform ID not recorded in owner IDs")
	}

	if err := svc.applyStatisticsTargetFilter("unknown", "", &repositories.ImageFilter{}, nil, newOwnerIDSet(1), "en"); err == nil {
		t.Fatal("expected error for invalid target type")
	}
}

func TestFetchAccessibleOrgUnits(t *testing.T) {
	svc := &Service{iamClient: &iamStub{orgUnits: map[string]string{"org": "name"}}}
	result, err := svc.fetchAccessibleOrgUnits(utils.ToProtoOwnerType(types.OwnerTypeOrganization), 1, false, "en")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 || result["org"] != "name" {
		t.Fatalf("unexpected result: %+v", result)
	}

	result, err = svc.fetchAccessibleOrgUnits(utils.ToProtoOwnerType(types.OwnerTypeUser), 1, false, "en")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Fatalf("unexpected non-nil result: %+v", result)
	}

	failingSvc := &Service{iamClient: &iamStub{orgUnitErr: errors.New("boom")}}
	if _, err := failingSvc.fetchAccessibleOrgUnits(utils.ToProtoOwnerType(types.OwnerTypeOrganization), 1, false, "en"); err == nil {
		t.Fatal("expected error from IAM failure")
	}
}

func TestResolveOwnerDisplayName(t *testing.T) {
	logger := newTestLogger()
	image := &models.Image{OwnerType: types.OwnerTypeUser, OwnerID: "123"}
	userNames := map[int64]string{123: "alice"}
	if name := (&Service{}).resolveOwnerDisplayName(logger, image, userNames, nil); name != "alice" {
		t.Fatalf("unexpected name: %s", name)
	}

	image.OwnerID = "bad"
	if name := (&Service{}).resolveOwnerDisplayName(logger, image, userNames, nil); name != "" {
		t.Fatalf("expected empty name, got %s", name)
	}

	image.OwnerType = types.OwnerTypeProject
	image.OwnerID = "project"
	if name := (&Service{}).resolveOwnerDisplayName(logger, image, userNames, map[string]string{"project": "proj"}); name != "proj" {
		t.Fatalf("unexpected project name: %s", name)
	}

	image.OwnerType = types.OwnerTypePlatform
	if name := (&Service{}).resolveOwnerDisplayName(logger, image, userNames, map[string]string{"project": "proj"}); name != "" {
		t.Fatalf("expected empty name for platform owner, got %s", name)
	}
}

func TestPopulateOwnerName(t *testing.T) {
	pb := &proto.Img{}
	img := &models.Image{OwnerType: types.OwnerTypeProject, OwnerID: "p"}
	populateOwnerName(pb, img, map[string]string{"p": "project"}, nil)
	if pb.OwnerName != "project" {
		t.Fatalf("unexpected owner name: %s", pb.OwnerName)
	}

	pb = &proto.Img{}
	img = &models.Image{OwnerType: types.OwnerTypeUser, OwnerID: "123"}
	populateOwnerName(pb, img, nil, map[int64]string{123: "alice"})
	if pb.OwnerName != "alice" {
		t.Fatalf("unexpected user owner name: %s", pb.OwnerName)
	}

	pb = &proto.Img{}
	img = &models.Image{OwnerType: types.OwnerTypeUser, OwnerID: "bad"}
	populateOwnerName(pb, img, nil, map[int64]string{1: "bob"})
	if pb.OwnerName != "" {
		t.Fatalf("expected empty name on parse failure, got %s", pb.OwnerName)
	}

	pb = &proto.Img{}
	img = &models.Image{OwnerType: types.OwnerTypePlatform, OwnerID: "platform"}
	populateOwnerName(pb, img, map[string]string{"platform": "ignored"}, nil)
	if pb.OwnerName != "" {
		t.Fatalf("expected empty name for unsupported owner type, got %s", pb.OwnerName)
	}
}

func TestCollectImageUserIDs(t *testing.T) {
	userID := types.NewUUID()
	images := []*models.Image{
		{CreatorID: 10, OwnerType: types.OwnerTypeUser, OwnerID: "10"},
		nil,
		{CreatorID: 20, OwnerType: types.OwnerTypeProject, OwnerID: userID.String()},
		{CreatorID: 10, OwnerType: types.OwnerTypeUser, OwnerID: "not-int"},
	}
	ids := collectImageUserIDs(images)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) != 2 {
		t.Fatalf("unexpected id count: %d", len(ids))
	}
	if ids[0] != 10 || ids[1] != 20 {
		t.Fatalf("unexpected ids: %+v", ids)
	}

	if collectImageUserIDs([]*models.Image{}) != nil {
		t.Fatal("expected nil result for empty slice")
	}
}

func TestIntersectOwnerTypes(t *testing.T) {
	req := []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
	if res := intersectOwnerTypes(nil, req); res != nil {
		t.Fatalf("expected nil for empty requested, got %+v", res)
	}

	res := intersectOwnerTypes(req, nil)
	if len(res) != len(req) {
		t.Fatalf("expected full copy, got %+v", res)
	}
	res[0] = types.OwnerTypeOrganization
	if req[0] != types.OwnerTypeUser {
		t.Fatal("requested slice mutated")
	}

	allowed := []types.OwnerType{types.OwnerTypeProject}
	res = intersectOwnerTypes(req, allowed)
	if len(res) != 1 || res[0] != types.OwnerTypeProject {
		t.Fatalf("unexpected intersection: %+v", res)
	}
}

func TestBuildOrgUnitNameMapForImage(t *testing.T) {
	svc := &Service{iamClient: &iamStub{orgUnits: map[string]string{"iam-org": "IAM"}}}
	header := headerSnapshot{
		projectID:      types.NewUUID(),
		organizationID: types.NewUUID(),
	}
	reqHeader := &pbcommon.Header{
		Context: &pbcommon.Context{
			ProjectName:      "project-from-header",
			OrganizationName: "org-from-header",
		},
	}

	names := svc.buildOrgUnitNameMapForImage(newTestLogger(), header, reqHeader, false)
	if names[header.projectID.String()] != "project-from-header" {
		t.Fatalf("project name missing: %+v", names)
	}
	if names[header.organizationID.String()] != "org-from-header" {
		t.Fatalf("organization name missing: %+v", names)
	}
	if names["iam-org"] != "IAM" {
		t.Fatalf("IAM names missing: %+v", names)
	}
}

func TestFillProjectOrgNames(t *testing.T) {
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	pb := &proto.Image{
		ProjectId:      projectID.String(),
		OrganizationId: orgID.String(),
	}
	svc := &Service{}
	svc.fillProjectOrgNames(pb, map[string]string{
		projectID.String(): "project",
		orgID.String():     "organization",
	})
	if pb.ProjectName != "project" || pb.OrganizationName != "organization" {
		t.Fatalf("unexpected names: %+v", pb)
	}

	clearImage := &proto.Image{}
	svc.fillProjectOrgNames(clearImage, nil)
	if clearImage.ProjectName != "" || clearImage.OrganizationName != "" {
		t.Fatalf("expected no changes for empty map: %+v", clearImage)
	}
}

func TestFetchUserNamesForImage(t *testing.T) {
	svc := &Service{iamClient: &iamStub{userNames: map[int64]string{11: "alice"}}}
	img := &models.Image{CreatorID: 11, OwnerType: types.OwnerTypeUser, OwnerID: "11"}
	names := svc.fetchUserNamesForImage(newTestLogger(), img)
	if names[11] != "alice" {
		t.Fatalf("unexpected names: %+v", names)
	}

	failing := &Service{iamClient: &iamStub{userNameErr: errors.New("fail"), userNames: map[int64]string{11: "alice"}}}
	if names := failing.fetchUserNamesForImage(newTestLogger(), img); len(names) != 0 {
		t.Fatalf("expected empty map on error, got %+v", names)
	}
}

func TestFetchOrgUnitNameMap(t *testing.T) {
	logger := newTestLogger()

	svc := &Service{}
	names, err := svc.fetchOrgUnitNameMap(logger, 1, false, "en")
	if err != nil {
		t.Fatalf("unexpected error for nil IAM: %v", err)
	}
	if len(names) != 0 {
		t.Fatalf("expected empty map for nil IAM, got %+v", names)
	}

	svc = &Service{iamClient: &iamStub{orgUnitErr: errors.New("boom")}}
	if _, err := svc.fetchOrgUnitNameMap(logger, 1, true, "en"); err == nil {
		t.Fatal("expected error when IAM fetch fails")
	}

	svc = &Service{iamClient: &iamStub{orgUnits: map[string]string{"org": "name"}}}
	if names, err := svc.fetchOrgUnitNameMap(logger, 2, false, "en"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	} else if names["org"] != "name" {
		t.Fatalf("unexpected names: %+v", names)
	}
}

func TestEnrichOrgUnitNamesFromContext(t *testing.T) {
	svc := &Service{}
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	header := headerSnapshot{projectID: projectID, organizationID: orgID}
	reqHeader := &pbcommon.Header{Context: &pbcommon.Context{ProjectName: "proj", OrganizationName: "org"}}
	nameMap := map[string]string{}
	svc.enrichOrgUnitNamesFromContext(nameMap, header, reqHeader)
	if nameMap[projectID.String()] != "proj" {
		t.Fatalf("expected project name enrichment, got %+v", nameMap)
	}
	if nameMap[orgID.String()] != "org" {
		t.Fatalf("expected organization name enrichment, got %+v", nameMap)
	}

	noContext := map[string]string{}
	svc.enrichOrgUnitNamesFromContext(noContext, headerSnapshot{}, nil)
	if len(noContext) != 0 {
		t.Fatalf("expected no changes when header missing, got %+v", noContext)
	}

	blankNames := map[string]string{}
	blankReq := &pbcommon.Header{Context: &pbcommon.Context{ProjectName: "  ", OrganizationName: ""}}
	svc.enrichOrgUnitNamesFromContext(blankNames, header, blankReq)
	if len(blankNames) != 0 {
		t.Fatalf("expected blank names to be ignored, got %+v", blankNames)
	}
}

func TestPopulateImageDetailNames(t *testing.T) {
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	svc := &Service{
		iamClient: &iamStub{orgUnits: map[string]string{"extra": "value"}, userNames: map[int64]string{99: "creator"}},
	}
	header := headerSnapshot{projectID: projectID, organizationID: orgID}
	reqHeader := &pbcommon.Header{
		Context: &pbcommon.Context{
			ProjectName:      "project",
			OrganizationName: "org",
		},
	}
	image := &models.Image{
		ID:             types.NewUUID(),
		OwnerType:      types.OwnerTypeProject,
		OwnerID:        projectID.String(),
		ProjectID:      &projectID,
		OrganizationID: &orgID,
		CreatorID:      99,
	}
	pb := &proto.Image{ProjectId: projectID.String(), OrganizationId: orgID.String()}
	svc.populateImageDetailNames(newTestLogger(), header, reqHeader, image, pb, false)
	if pb.ProjectName != "project" {
		t.Fatalf("project name not propagated: %s", pb.ProjectName)
	}
	if pb.OrganizationName != "org" {
		t.Fatalf("organization name not propagated: %s", pb.OrganizationName)
	}
	if pb.CreatorName != "creator" {
		t.Fatalf("creator name not filled: %s", pb.CreatorName)
	}
	if pb.OwnerName == "" {
		t.Fatal("owner name should be filled")
	}
}

func newTestLogger() *zap.SugaredLogger {
	return zap.NewNop().Sugar()
}

func TestResolveOrgScope(t *testing.T) {
	t.Run("org fetch error", func(t *testing.T) {
		svc := &Service{iamClient: &iamStub{orgUnitErr: errors.New("fetch failed")}}
		if _, _, err := svc.resolveOrgScope(newTestLogger(), types.ListModeUser, 1, false, "en"); err == nil {
			t.Fatal("expected error when org unit lookup fails")
		}
	})

	t.Run("admin scope error", func(t *testing.T) {
		svc := &Service{iamClient: &iamStub{resolveAdminScopeFn: func(int64) (projectInternalAPI.AdminScope, error) {
			return nil, errors.New("scope failed")
		}}}
		if _, _, err := svc.resolveOrgScope(newTestLogger(), types.ListModeAdmin, 1, false, "en"); err == nil {
			t.Fatal("expected error when admin scope resolution fails")
		}
	})

	t.Run("success", func(t *testing.T) {
		orgID := types.NewUUID()
		projectID := types.NewUUID()
		stub := newAdminScopeStub()
		stub.organizationIDs[orgID] = struct{}{}
		stub.projectIDs[projectID] = struct{}{}
		stub.organizationNames[orgID] = "org-name"
		stub.projectNames[projectID] = "project-name"

		orgUnits := map[string]string{"existing": "name"}
		svc := &Service{iamClient: &iamStub{
			orgUnits: orgUnits,
			resolveAdminScopeFn: func(int64) (projectInternalAPI.AdminScope, error) {
				return stub, nil
			},
		}}

		resolved, adminScope, err := svc.resolveOrgScope(newTestLogger(), types.ListModeAdmin, 1, false, "en")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if adminScope == nil {
			t.Fatal("expected admin scope")
		}
		if resolved[orgID.String()] != "org-name" {
			t.Fatalf("missing organization name: %+v", resolved)
		}
		if resolved[projectID.String()] != "project-name" {
			t.Fatalf("missing project name: %+v", resolved)
		}
		if resolved["existing"] != "name" {
			t.Fatalf("existing map entry lost: %+v", resolved)
		}
	})
}

func TestApplyConsoleModeFilters(t *testing.T) {
	ctx := context.Background()

	t.Run("projectScope", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		setup.iam.canViewSharedImageFn = func(_ int64, _ types.UUID, ownerType string, _ bool, _ bool) (bool, error) {
			if ownerType == types.ProjectLevel {
				return true, nil
			}
			return true, nil
		}
		filter := &repositories.ImageFilter{}
		var allowed []types.OwnerType
		ownerTypes := func(in []types.OwnerType) { allowed = append([]types.OwnerType(nil), in...) }
		err := setup.svc.applyConsoleModeFilters(
			ctx,
			filter,
			101,
			projectID,
			types.UUID{},
			false,
			map[string]string{},
			ownerTypes,
			"en",
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(filter.ProjectIDs) != 1 || filter.ProjectIDs[0] != projectID {
			t.Fatalf("unexpected project filter: %+v", filter.ProjectIDs)
		}
		if len(filter.OwnerIDs) != 2 {
			t.Fatalf("unexpected owner ids: %+v", filter.OwnerIDs)
		}
		if len(allowed) != 2 || allowed[0] != types.OwnerTypeUser || allowed[1] != types.OwnerTypeProject {
			t.Fatalf("unexpected allowed owner types: %+v", allowed)
		}
	})

	t.Run("projectPermissionDenied", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		setup.iam.canViewSharedImageFn = func(_ int64, _ types.UUID, ownerType string, _ bool, _ bool) (bool, error) {
			if ownerType == types.ProjectLevel {
				return false, nil
			}
			return true, nil
		}
		filter := &repositories.ImageFilter{}
		err := setup.svc.applyConsoleModeFilters(
			ctx,
			filter,
			202,
			projectID,
			types.UUID{},
			false,
			nil,
			func([]types.OwnerType) {},
			"en",
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !filter.EmptyResultNoSQL {
			t.Fatal("expected EmptyResultNoSQL when permission denied")
		}
	})

	t.Run("organizationScope", func(t *testing.T) {
		setup := newTestSetup()
		orgID := types.NewUUID()
		calls := 0
		setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
			calls++
			return true, nil
		}
		filter := &repositories.ImageFilter{}
		var allowed []types.OwnerType
		ownerTypes := func(in []types.OwnerType) { allowed = append([]types.OwnerType(nil), in...) }
		err := setup.svc.applyConsoleModeFilters(
			ctx,
			filter,
			303,
			types.UUID{},
			orgID,
			true,
			map[string]string{"shared": "org"},
			ownerTypes,
			"en",
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if calls != 1 {
			t.Fatalf("expected permission check to be called once, got %d", calls)
		}
		if len(filter.OwnerIDs) != 3 { // user, orgUnit map entry, organization itself
			t.Fatalf("unexpected owner ids: %+v", filter.OwnerIDs)
		}
		if len(allowed) != 3 || allowed[0] != types.OwnerTypeUser || allowed[1] != types.OwnerTypeProject ||
			allowed[2] != types.OwnerTypeOrganization {
			t.Fatalf("unexpected allowed set: %+v", allowed)
		}
	})

	t.Run("organizationPermissionDenied", func(t *testing.T) {
		setup := newTestSetup()
		orgID := types.NewUUID()
		setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) { return false, nil }
		filter := &repositories.ImageFilter{}
		err := setup.svc.applyConsoleModeFilters(
			ctx,
			filter,
			707,
			types.UUID{},
			orgID,
			false,
			map[string]string{},
			func([]types.OwnerType) {},
			"en",
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !filter.EmptyResultNoSQL {
			t.Fatal("expected EmptyResultNoSQL when organization permission denied")
		}
	})

	t.Run("organizationPermissionError", func(t *testing.T) {
		setup := newTestSetup()
		orgID := types.NewUUID()
		setup.iam.canViewSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
			return false, errors.New("iam failure")
		}
		filter := &repositories.ImageFilter{}
		err := setup.svc.applyConsoleModeFilters(
			ctx,
			filter,
			808,
			types.UUID{},
			orgID,
			false,
			map[string]string{},
			func([]types.OwnerType) {},
			"en",
		)
		if err == nil || !localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected ImageOperationFailed error, got %v", err)
		}
	})

	t.Run("platformScope", func(t *testing.T) {
		setup := newTestSetup()
		filter := &repositories.ImageFilter{}
		err := setup.svc.applyConsoleModeFilters(
			ctx,
			filter,
			404,
			types.UUID{},
			types.UUID{},
			false,
			map[string]string{"org": "org"},
			func([]types.OwnerType) {},
			"en",
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		platformID := api.GetPlatformID().String()
		found := false
		for _, id := range filter.OwnerIDs {
			if id == platformID {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected platform owner id in filter: %+v", filter.OwnerIDs)
		}
	})
}

func TestApplyUserModeFilters(t *testing.T) {
	ctx := context.Background()
	userID := int64(777)
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	reqTypes := []types.OwnerType{types.OwnerTypeProject, types.OwnerTypeOrganization}

	t.Run("missing context", func(t *testing.T) {
		setup := newTestSetup()
		if err := setup.svc.applyUserModeFilters(ctx, &repositories.ImageFilter{}, userID, types.UUID{}, orgID, false, nil, "en"); err == nil {
			t.Fatal("expected error when project id missing")
		}
	})

	t.Run("iam error", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canViewSharedImageFn = func(_ int64, _ types.UUID, ownerType string, _ bool, _ bool) (bool, error) {
			if ownerType == types.ProjectLevel {
				return false, errors.New("iam failure")
			}
			return true, nil
		}
		filter := &repositories.ImageFilter{}
		err := setup.svc.applyUserModeFilters(ctx, filter, userID, projectID, orgID, false, nil, "en")
		if err == nil || !localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed, got %v", err)
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canViewSharedImageFn = func(_ int64, _ types.UUID, ownerType string, _ bool, _ bool) (bool, error) {
			if ownerType == types.ProjectLevel {
				return false, nil
			}
			return true, nil
		}
		filter := &repositories.ImageFilter{}
		if err := setup.svc.applyUserModeFilters(ctx, filter, userID, projectID, orgID, false, nil, "en"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !filter.EmptyResultNoSQL {
			t.Fatal("expected EmptyResultNoSQL when permission denied")
		}
	})

	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		filter := &repositories.ImageFilter{}
		if err := setup.svc.applyUserModeFilters(ctx, filter, userID, projectID, orgID, true, reqTypes, "en"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(filter.ProjectIDs) != 1 || filter.ProjectIDs[0] != projectID {
			t.Fatalf("unexpected project IDs: %+v", filter.ProjectIDs)
		}
		if len(filter.OwnerIDs) != 4 {
			t.Fatalf("unexpected owner ids: %+v", filter.OwnerIDs)
		}
		expectedOwners := map[string]struct{}{
			strconv.FormatInt(userID, 10): {},
			projectID.String():            {},
			orgID.String():                {},
			api.GetPlatformID().String():  {},
		}
		for _, id := range filter.OwnerIDs {
			if _, ok := expectedOwners[id]; !ok {
				t.Fatalf("unexpected owner id %s", id)
			}
		}
		if len(filter.OwnerTypes) != len(reqTypes) {
			t.Fatalf("unexpected owner types: %+v", filter.OwnerTypes)
		}
		for i, ot := range reqTypes {
			if filter.OwnerTypes[i] != ot {
				t.Fatalf("owner type mismatch at %d: got %v want %v", i, filter.OwnerTypes[i], ot)
			}
		}
	})
}

func TestApplyAdminModeFilters(t *testing.T) {
	ctx := context.Background()

	t.Run("projectAllowed", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		scope := newAdminScopeStub()
		scope.projectIDs[projectID] = struct{}{}
		filter := &repositories.ImageFilter{}
		var allowed []types.OwnerType
		err := setup.svc.applyAdminModeFilters(
			ctx,
			filter,
			projectID,
			types.UUID{},
			1,
			scope,
			func(in []types.OwnerType) { allowed = append([]types.OwnerType(nil), in...) },
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if filter.AdminScope == nil || len(filter.AdminScope.ProjectIDs) != 1 ||
			filter.AdminScope.ProjectIDs[0] != projectID {
			t.Fatalf("unexpected admin scope: %+v", filter.AdminScope)
		}
		if len(allowed) != 2 || allowed[0] != types.OwnerTypeUser || allowed[1] != types.OwnerTypeProject {
			t.Fatalf("unexpected allowed owner types: %+v", allowed)
		}
	})

	t.Run("projectDenied", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		filter := &repositories.ImageFilter{}
		if err := setup.svc.applyAdminModeFilters(ctx, filter, projectID, types.UUID{}, 1, nil, func([]types.OwnerType) {}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !filter.EmptyResultNoSQL {
			t.Fatal("expected EmptyResultNoSQL when admin scope missing")
		}
	})

	t.Run("organizationScope", func(t *testing.T) {
		setup := newTestSetup()
		orgID := types.NewUUID()
		scope := newAdminScopeStub()
		scope.organizationIDs[orgID] = struct{}{}
		relatedProject := types.NewUUID()
		scope.projectsByOrg[orgID] = []types.UUID{relatedProject}
		filter := &repositories.ImageFilter{}
		err := setup.svc.applyAdminModeFilters(ctx, filter, types.UUID{}, orgID, 1, scope, func([]types.OwnerType) {})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if filter.AdminScope == nil || len(filter.AdminScope.OrganizationIDs) != 1 ||
			filter.AdminScope.OrganizationIDs[0] != orgID {
			t.Fatalf("unexpected organization scope: %+v", filter.AdminScope)
		}
		if len(filter.AdminScope.ProjectIDs) != 1 || filter.AdminScope.ProjectIDs[0] != relatedProject {
			t.Fatalf("related projects missing: %+v", filter.AdminScope.ProjectIDs)
		}
	})

	t.Run("organizationDenied", func(t *testing.T) {
		setup := newTestSetup()
		orgID := types.NewUUID()
		filter := &repositories.ImageFilter{}
		if err := setup.svc.applyAdminModeFilters(ctx, filter, types.UUID{}, orgID, 1, nil, func([]types.OwnerType) {}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !filter.EmptyResultNoSQL {
			t.Fatal("expected EmptyResultNoSQL when admin scope missing for org")
		}
	})

	t.Run("platformNonAdmin", func(t *testing.T) {
		setup := newTestSetup()
		filter := &repositories.ImageFilter{}
		var allowed []types.OwnerType
		setup.iam.isGlobalAdminFn = func(int64) bool { return false }
		if err := setup.svc.applyAdminModeFilters(ctx, filter, types.UUID{}, types.UUID{}, 10, newAdminScopeStub(), func(in []types.OwnerType) { allowed = append([]types.OwnerType(nil), in...) }); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, ot := range allowed {
			if ot == types.OwnerTypePlatform {
				t.Fatalf("platform owner type should not be allowed for non-admin: %+v", allowed)
			}
		}
	})

	t.Run("platformAdmin", func(t *testing.T) {
		setup := newTestSetup()
		filter := &repositories.ImageFilter{}
		var allowed []types.OwnerType
		setup.iam.isGlobalAdminFn = func(int64) bool { return true }
		scope := newAdminScopeStub()
		scope.projectIDs[types.NewUUID()] = struct{}{}
		if err := setup.svc.applyAdminModeFilters(ctx, filter, types.UUID{}, types.UUID{}, 10, scope, func(in []types.OwnerType) { allowed = append([]types.OwnerType(nil), in...) }); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		foundPlatform := false
		for _, ot := range allowed {
			if ot == types.OwnerTypePlatform {
				foundPlatform = true
			}
		}
		if !foundPlatform {
			t.Fatalf("expected platform owner type for global admin: %+v", allowed)
		}
		if filter.AdminScope == nil || !filter.AdminScope.IncludePlatform {
			t.Fatalf("expected platform inclusion in admin scope: %+v", filter.AdminScope)
		}
	})
}

func TestServiceGetStatistics(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		userID := int64(333)
		req := &proto.GetStatisticsRequest{Header: buildHeader(userID, orgID, projectID, "trace-stat")}

		setup.internal.listImagesFn = func(filter *repositories.ImageFilter, _, _ int) ([]*models.Image, int, error) {
			if len(filter.ProjectIDs) != 1 || filter.ProjectIDs[0] != projectID {
				t.Fatalf("unexpected filter project IDs: %+v", filter.ProjectIDs)
			}
			if got := filter.OwnerIDs; len(got) == 0 || got[0] == "" {
				t.Fatalf("owner IDs not populated: %+v", got)
			}
			return []*models.Image{
				{OwnerType: types.OwnerTypeUser, OwnerID: strconv.FormatInt(userID, 10)},
				{OwnerType: types.OwnerTypeProject, OwnerID: projectID.String()},
			}, 0, nil
		}

		resp, err := setup.svc.GetStatistics(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.MyImages != 1 || resp.SharedImages != 1 {
			t.Fatalf("unexpected statistics: %+v", resp)
		}
	})

	t.Run("org unit fetch error", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.orgUnitErr = errors.New("iam failed")
		orgID := types.NewUUID()
		emptyProject := types.UUID{}
		req := &proto.GetStatisticsRequest{Header: buildHeader(1, orgID, emptyProject, "trace")}
		if _, err := setup.svc.GetStatistics(context.Background(), req); err == nil {
			t.Fatal("expected error when org unit lookup fails")
		}
	})

	t.Run("list images error", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.listImagesFn = func(*repositories.ImageFilter, int, int) ([]*models.Image, int, error) {
			return nil, 0, errors.New("db down")
		}
		req := &proto.GetStatisticsRequest{Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace")}
		if _, err := setup.svc.GetStatistics(context.Background(), req); err == nil {
			t.Fatal("expected error when list images fails")
		}
	})
}

func TestServiceUpdateImageMetadata(t *testing.T) {
	imageID := types.NewUUID()
	description := "updated"
	labels := []*proto.ImageLabel{{Key: "k", Value: "v"}}

	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		userID := int64(777)
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		image := &models.Image{
			ID:        imageID,
			OwnerType: types.OwnerTypeUser,
			OwnerID:   strconv.FormatInt(userID, 10),
			Type:      models.Custom,
		}
		setup.internal.getImageFn = func(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
			if id != imageID {
				t.Fatalf("unexpected image id: %s", id)
			}
			return image, nil, nil
		}
		var seenDesc *string
		var seenLabels []*models.ImageLabel
		setup.internal.updateMetadataFn = func(id types.UUID, desc *string, lbs []*models.ImageLabel) error {
			_ = id
			seenDesc = desc
			seenLabels = lbs
			return nil
		}
		req := &proto.UpdateImageMetadataRequest{
			Header:      buildHeader(userID, orgID, projectID, "trace-update"),
			Id:          imageID.String(),
			Description: &description,
			Labels:      labels,
		}

		resp, err := setup.svc.UpdateImageMetadata(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.GetId() != imageID.String() {
			t.Fatalf("unexpected response id: %s", resp.GetId())
		}
		if seenDesc == nil || *seenDesc != description {
			t.Fatalf("description not forwarded: %v", seenDesc)
		}
		if len(seenLabels) != 1 || seenLabels[0].Key != "k" || seenLabels[0].Value != "v" {
			t.Fatalf("labels not forwarded: %+v", seenLabels)
		}
	})

	t.Run("stock image", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return &models.Image{ID: imageID, Type: models.Stock}, nil, nil
		}
		req := &proto.UpdateImageMetadataRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     imageID.String(),
		}
		if _, err := setup.svc.UpdateImageMetadata(context.Background(), req); err == nil {
			t.Fatal("expected error for stock image")
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return &models.Image{
				ID:        imageID,
				Type:      models.Custom,
				OwnerType: types.OwnerTypeUser,
				OwnerID:   "999",
			}, nil, nil
		}
		req := &proto.UpdateImageMetadataRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     imageID.String(),
		}
		if _, err := setup.svc.UpdateImageMetadata(context.Background(), req); err == nil {
			t.Fatal("expected permission error")
		}
	})

	t.Run("get image not found", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return nil, nil, gorm.ErrRecordNotFound
		}
		req := &proto.UpdateImageMetadataRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     imageID.String(),
		}
		if _, err := setup.svc.UpdateImageMetadata(context.Background(), req); err == nil {
			t.Fatal("expected not found error")
		}
	})

	t.Run("update failure", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return &models.Image{
				ID:        imageID,
				Type:      models.Custom,
				OwnerType: types.OwnerTypeUser,
				OwnerID:   "1",
			}, nil, nil
		}
		setup.internal.updateMetadataFn = func(types.UUID, *string, []*models.ImageLabel) error {
			return gorm.ErrRecordNotFound
		}
		req := &proto.UpdateImageMetadataRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     imageID.String(),
		}
		if _, err := setup.svc.UpdateImageMetadata(context.Background(), req); err == nil {
			t.Fatal("expected update failure")
		}
	})
}

func TestServiceDeleteImage(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		stopWorker := runRetryWorker()
		defer stopWorker()

		userID := int64(555)
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		imageID := types.NewUUID()
		image := &models.Image{
			ID:             imageID,
			OwnerType:      types.OwnerTypeUser,
			OwnerID:        strconv.FormatInt(userID, 10),
			ProjectID:      &projectID,
			OrganizationID: &orgID,
			Type:           models.Custom,
			Fqin:           "repo/image:tag",
		}
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return image, nil, nil
		}
		var forceArg bool
		setup.internal.deleteImageFn = func(id types.UUID, force bool) (string, codes.ErrorCode, error) {
			_ = id
			_ = id
			forceArg = force
			if id != imageID {
				t.Fatalf("unexpected delete id: %s", id)
			}
			return "op-delete", codes.ErrorCode{}, nil
		}
		req := &proto.DeleteImageRequest{
			Header: buildHeader(userID, orgID, projectID, "trace-delete"),
			Id:     imageID.String(),
		}

		resp, err := setup.svc.DeleteImage(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.GetOperationId() != "op-delete" {
			t.Fatalf("unexpected operation id: %s", resp.GetOperationId())
		}
		if forceArg {
			t.Fatal("expected force=false for API deletion")
		}

		if !waitForCondition(200*time.Millisecond, func() bool { return len(setup.mq.messages) > 0 }) {
			t.Fatal("expected delete message to be enqueued")
		}
		if !waitForCondition(200*time.Millisecond, func() bool {
			setup.quota.mu.Lock()
			defer setup.quota.mu.Unlock()
			return len(setup.quota.requests) > 0
		}) {
			t.Fatal("expected quota release request")
		}
	})

	t.Run("get image not found", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return nil, nil, gorm.ErrRecordNotFound
		}
		req := &proto.DeleteImageRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     types.NewUUID().String(),
		}
		if _, err := setup.svc.DeleteImage(context.Background(), req); err == nil {
			t.Fatal("expected not found error")
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return &models.Image{
				ID:        types.NewUUID(),
				OwnerType: types.OwnerTypeUser,
				OwnerID:   "999",
				ProjectID: &types.UUID{},
			}, nil, nil
		}
		req := &proto.DeleteImageRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     types.NewUUID().String(),
		}
		if _, err := setup.svc.DeleteImage(context.Background(), req); err == nil {
			t.Fatal("expected permission error")
		}
	})

	t.Run("delete failure", func(t *testing.T) {
		setup := newTestSetup()
		image := &models.Image{
			ID:        types.NewUUID(),
			OwnerType: types.OwnerTypeUser,
			OwnerID:   "1",
			ProjectID: &types.UUID{},
		}
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return image, nil, nil
		}
		setup.internal.deleteImageFn = func(types.UUID, bool) (string, codes.ErrorCode, error) {
			return "", codes.ErrorCode{}, errors.New("failure")
		}
		req := &proto.DeleteImageRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     image.ID.String(),
		}
		if _, err := setup.svc.DeleteImage(context.Background(), req); err == nil {
			t.Fatal("expected delete failure")
		}
	})
}

func TestServiceGetImage(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		userID := int64(919)
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		imageID := types.NewUUID()
		labels := []*models.ImageLabel{{Key: "env", Value: "dev"}}
		setup.internal.getImageFn = func(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
			if id != imageID {
				t.Fatalf("unexpected image id: %s", id)
			}
			return &models.Image{
				ID:        imageID,
				OwnerType: types.OwnerTypeUser,
				OwnerID:   strconv.FormatInt(userID, 10),
				ProjectID: &projectID,
				Type:      models.Custom,
				Status:    models.Active,
			}, labels, nil
		}
		req := &proto.GetImageRequest{
			Header: buildHeader(userID, orgID, projectID, "trace-get-image"),
			Id:     imageID.String(),
		}
		resp, err := setup.svc.GetImage(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.GetImage() == nil || resp.GetImage().GetId() != imageID.String() {
			t.Fatalf("unexpected response: %+v", resp)
		}
		if len(resp.GetImage().GetLabels()) != 1 || resp.GetImage().GetLabels()[0].GetKey() != "env" {
			t.Fatalf("labels not preserved: %+v", resp.GetImage().GetLabels())
		}
	})

	t.Run("invalid header", func(t *testing.T) {
		setup := newTestSetup()
		if _, err := setup.svc.GetImage(context.Background(), &proto.GetImageRequest{}); err == nil {
			t.Fatal("expected error for invalid header")
		}
	})

	t.Run("not found", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return nil, nil, gorm.ErrRecordNotFound
		}
		req := &proto.GetImageRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     types.NewUUID().String(),
		}
		if _, err := setup.svc.GetImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.ImageNotFound) {
			t.Fatalf("expected not found, got %v", err)
		}
	})

	t.Run("visibility denied", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		image := &models.Image{
			ID:        types.NewUUID(),
			OwnerType: types.OwnerTypeUser,
			OwnerID:   "999",
			ProjectID: &projectID,
			Type:      models.Custom,
		}
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return image, nil, nil
		}
		setup.iam.canViewUserImageFn = func(int64, types.UUID, bool, bool) (bool, error) { return false, nil }
		req := &proto.GetImageRequest{
			Header: buildHeader(777, types.NewUUID(), projectID, "trace-visibility"),
			Id:     image.ID.String(),
		}
		if _, err := setup.svc.GetImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("visibility check error", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		image := &models.Image{
			ID:        types.NewUUID(),
			OwnerType: types.OwnerTypeUser,
			OwnerID:   "888",
			ProjectID: &projectID,
			Type:      models.Custom,
		}
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return image, nil, nil
		}
		setup.iam.canViewUserImageFn = func(int64, types.UUID, bool, bool) (bool, error) {
			return false, errors.New("iam failure")
		}
		req := &proto.GetImageRequest{
			Header: buildHeader(889, types.NewUUID(), projectID, "trace-visibility-error"),
			Id:     image.ID.String(),
		}
		if _, err := setup.svc.GetImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.ImageOperationFailed) {
			t.Fatalf("expected operation failed, got %v", err)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return nil, nil, errors.New("db failure")
		}
		req := &proto.GetImageRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     types.NewUUID().String(),
		}
		if _, err := setup.svc.GetImage(context.Background(), req); err == nil ||
			!localerrors.IsError(err, codes.GetImageFailed) {
			t.Fatalf("expected get image failed, got %v", err)
		}
	})
}

func TestServiceGetImageFQIN(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		userID := int64(818)
		projectID := types.NewUUID()
		orgID := types.NewUUID()
		imageID := types.NewUUID()
		image := &models.Image{
			ID:        imageID,
			OwnerType: types.OwnerTypeUser,
			OwnerID:   strconv.FormatInt(userID, 10),
			Type:      models.Custom,
			Fqin:      "repo/image:tag",
			Status:    models.Active,
		}
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return image, nil, nil
		}
		req := &proto.GetImageFQINRequest{
			Header: buildHeader(userID, orgID, projectID, "trace-fqin"),
			Id:     imageID.String(),
		}

		resp, err := setup.svc.GetImageFQIN(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.GetFqin() == "" {
			t.Fatal("expected non-empty FQIN")
		}
		if resp.GetType() != types.ImageTypeCustom {
			t.Errorf("expected type %s, got %s", types.ImageTypeCustom, resp.GetType())
		}
	})

	t.Run("not found", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return nil, nil, gorm.ErrRecordNotFound
		}
		req := &proto.GetImageFQINRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     types.NewUUID().String(),
		}
		if _, err := setup.svc.GetImageFQIN(context.Background(), req); err == nil {
			t.Fatal("expected not found error")
		}
	})

	t.Run("project mismatch", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		image := &models.Image{
			ID:        types.NewUUID(),
			OwnerType: types.OwnerTypeProject,
			OwnerID:   projectID.String(),
			ProjectID: &projectID,
			Status:    models.Active,
		}
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return image, nil, nil
		}
		req := &proto.GetImageFQINRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     image.ID.String(),
		}
		if _, err := setup.svc.GetImageFQIN(context.Background(), req); err == nil {
			t.Fatal("expected project scope error")
		}
	})

	t.Run("visibility denied", func(t *testing.T) {
		setup := newTestSetup()
		projectID := types.NewUUID()
		image := &models.Image{
			ID:        types.NewUUID(),
			OwnerType: types.OwnerTypeUser,
			OwnerID:   "999",
			ProjectID: &projectID,
			Status:    models.Active,
		}
		setup.iam.canViewUserImageFn = func(int64, types.UUID, bool, bool) (bool, error) { return false, nil }
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return image, nil, nil
		}
		req := &proto.GetImageFQINRequest{
			Header: buildHeader(1, types.NewUUID(), projectID, "trace"),
			Id:     image.ID.String(),
		}
		if _, err := setup.svc.GetImageFQIN(context.Background(), req); err == nil {
			t.Fatal("expected visibility error")
		}
	})

	t.Run("inactive status", func(t *testing.T) {
		setup := newTestSetup()
		image := &models.Image{
			ID:        types.NewUUID(),
			OwnerType: types.OwnerTypeUser,
			OwnerID:   "1",
			Status:    models.Importing,
		}
		setup.internal.getImageFn = func(types.UUID) (*models.Image, []*models.ImageLabel, error) {
			return image, nil, nil
		}
		req := &proto.GetImageFQINRequest{
			Header: buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			Id:     image.ID.String(),
		}
		if _, err := setup.svc.GetImageFQIN(context.Background(), req); err == nil {
			t.Fatal("expected inactive status error")
		}
	})
}

func TestEnsureAdmin(t *testing.T) {
	ctx := context.Background()
	t.Run("skipWhenIAMMissingOrTargetEmpty", func(t *testing.T) {
		svc := &Service{}
		if err := svc.ensureAdmin(ctx, 1, types.UUID{}, types.OwnerTypeProject, "en"); err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
	})

	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		targetID := types.NewUUID()
		setup.iam.canManageImageFn = func(userID int64, id types.UUID, scope string) (bool, error) {
			if userID != 101 || id != targetID || scope != utils.ToProtoOwnerType(types.OwnerTypeProject) {
				t.Fatalf("unexpected IAM inputs: %d %s %s", userID, id, scope)
			}
			return true, nil
		}
		if err := setup.svc.ensureAdmin(ctx, 101, targetID, types.OwnerTypeProject, "en"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("iamDenied", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canManageImageFn = func(int64, types.UUID, string) (bool, error) {
			return false, nil
		}
		err := setup.svc.ensureAdmin(ctx, 202, types.NewUUID(), types.OwnerTypeOrganization, "en")
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("iamError", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canManageImageFn = func(int64, types.UUID, string) (bool, error) {
			return false, errors.New("iam failure")
		}
		err := setup.svc.ensureAdmin(ctx, 303, types.NewUUID(), types.OwnerTypePlatform, "en")
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("unsupportedScope", func(t *testing.T) {
		setup := newTestSetup()
		err := setup.svc.ensureAdmin(ctx, 404, types.NewUUID(), types.OwnerTypeUser, "en")
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected unsupported scope failure, got %v", err)
		}
	})
}

func TestCheckSharedImageMetaPermission(t *testing.T) {
	logger := zap.NewNop().Sugar()
	ownerID := types.NewUUID()

	t.Run("iamMissing", func(t *testing.T) {
		svc := &Service{}
		err := svc.checkSharedImageMetaPermission(1, ownerID, "project", false, logger, "project", "en")
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("iamDenied", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canModifySharedImageMetaFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
			return false, nil
		}
		err := setup.svc.checkSharedImageMetaPermission(2, ownerID, "project", true, logger, "project", "en")
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canModifySharedImageMetaFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
			return true, nil
		}
		if err := setup.svc.checkSharedImageMetaPermission(3, ownerID, "project", false, logger, "project", "en"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestEnsureDeleteSharedImagePermission(t *testing.T) {
	ctx := context.Background()
	projectID := types.NewUUID()

	t.Run("iamMissing", func(t *testing.T) {
		svc := &Service{}
		err := svc.ensureDeleteSharedImagePermission(ctx, 1, projectID.String(), types.OwnerTypeProject, false, "en")
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("invalidOwnerID", func(t *testing.T) {
		setup := newTestSetup()
		err := setup.svc.ensureDeleteSharedImagePermission(ctx, 2, "not-a-uuid", types.OwnerTypeProject, false, "en")
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected invalid owner id failure, got %v", err)
		}
	})

	t.Run("iamDenied", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canDeleteSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
			return false, nil
		}
		err := setup.svc.ensureDeleteSharedImagePermission(
			ctx,
			3,
			projectID.String(),
			types.OwnerTypeProject,
			true,
			"en",
		)
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("iamError", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canDeleteSharedImageFn = func(int64, types.UUID, string, bool, bool) (bool, error) {
			return false, errors.New("iam failure")
		}
		err := setup.svc.ensureDeleteSharedImagePermission(
			ctx,
			4,
			projectID.String(),
			types.OwnerTypeProject,
			false,
			"en",
		)
		if !localerrors.IsError(err, codes.ImagePermissionDenied) {
			t.Fatalf("expected permission denied, got %v", err)
		}
	})

	t.Run("platformOwner", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canDeleteSharedImageFn = func(userID int64, ownerID types.UUID, ownerType string, inManagementMode bool, failOnNonActive bool) (bool, error) {
			_ = userID
			_ = inManagementMode
			_ = failOnNonActive
			if ownerID != api.GetPlatformID() || ownerType != utils.ToProtoOwnerType(types.OwnerTypePlatform) {
				t.Fatalf("unexpected owner info: %s %s", ownerID, ownerType)
			}
			return true, nil
		}
		if err := setup.svc.ensureDeleteSharedImagePermission(ctx, 5, "ignored", types.OwnerTypePlatform, false, "en"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		setup.iam.canDeleteSharedImageFn = func(userID int64, ownerID types.UUID, ownerType string, inManagementMode bool, failOnNonActive bool) (bool, error) {
			_ = userID
			_ = inManagementMode
			_ = failOnNonActive
			if ownerID != projectID || ownerType != utils.ToProtoOwnerType(types.OwnerTypeProject) {
				t.Fatalf("unexpected IAM inputs: %s %s", ownerID, ownerType)
			}
			return true, nil
		}
		if err := setup.svc.ensureDeleteSharedImagePermission(ctx, 6, projectID.String(), types.OwnerTypeProject, true, "en"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestConvertProtoLabels(t *testing.T) {
	if convertProtoLabels(nil) != nil {
		t.Fatal("expected nil for empty input")
	}

	labels := []*proto.ImageLabel{
		{Key: "k1", Value: "v1"},
		nil,
		{Key: "k2", Value: "v2"},
	}
	converted := convertProtoLabels(labels)
	if len(converted) != 2 {
		t.Fatalf("expected 2 labels, got %d", len(converted))
	}
	if converted[0].Key != "k1" || converted[1].Value != "v2" {
		t.Fatalf("unexpected labels: %+v", converted)
	}
}

func TestCleanupImages(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		setup := newTestSetup()
		stopWorker := runRetryWorker()
		defer stopWorker()

		images := []*models.Image{
			{ID: types.NewUUID(), CreatorID: 11, Type: models.Custom, Fqin: "one"},
			{ID: types.NewUUID(), CreatorID: 22, Type: models.Custom, Fqin: "two"},
		}
		var deleteCalls int
		setup.internal.listPlatformCustomFn = func() ([]*models.Image, error) { return images, nil }
		setup.internal.deleteImageFn = func(_ types.UUID, force bool) (string, codes.ErrorCode, error) {
			deleteCalls++
			if !force {
				t.Fatal("cleanup should force delete")
			}
			return "cleanup-op", codes.ErrorCode{}, nil
		}

		req := &pbcommon.DeleteWithScopeRequest{
			Header:         buildHeader(1001, types.NewUUID(), types.NewUUID(), "trace-clean"),
			ScopeType:      pbcommon.ScopeType_SCOPE_PLATFORM,
			ScopeId:        "platform",
			UserId:         1001,
			IsRemoveMember: false,
		}

		if _, err := setup.svc.CleanupImages(context.Background(), req); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if deleteCalls != len(images) {
			t.Fatalf("expected %d deletes, got %d", len(images), deleteCalls)
		}
		if !waitForCondition(200*time.Millisecond, func() bool { return len(setup.mq.messages) >= len(images) }) {
			t.Fatal("expected delete messages to be published")
		}
	})

	t.Run("missing header", func(t *testing.T) {
		setup := newTestSetup()
		if _, err := setup.svc.CleanupImages(context.Background(), &pbcommon.DeleteWithScopeRequest{}); err == nil {
			t.Fatal("expected error for missing header")
		}
	})

	t.Run("invalid user", func(t *testing.T) {
		setup := newTestSetup()
		req := &pbcommon.DeleteWithScopeRequest{
			Header:    buildHeader(0, types.NewUUID(), types.NewUUID(), "trace"),
			ScopeType: pbcommon.ScopeType_SCOPE_PLATFORM,
		}
		if _, err := setup.svc.CleanupImages(context.Background(), req); err == nil {
			t.Fatal("expected permission error")
		}
	})

	t.Run("list error", func(t *testing.T) {
		setup := newTestSetup()
		setup.internal.listPlatformCustomFn = func() ([]*models.Image, error) {
			return nil, errors.New("list failed")
		}
		req := &pbcommon.DeleteWithScopeRequest{
			Header:    buildHeader(1, types.NewUUID(), types.NewUUID(), "trace"),
			ScopeType: pbcommon.ScopeType_SCOPE_PLATFORM,
			UserId:    1,
		}
		if _, err := setup.svc.CleanupImages(context.Background(), req); err == nil {
			t.Fatal("expected list error")
		}
	})
}

func TestListImagesForCleanup(t *testing.T) {
	svc := &Service{internalService: &fakeInternalService{}}

	platformOwner := strconv.FormatInt(42, 10)

	internal := svc.internalService.(*fakeInternalService)

	internal.listPlatformCustomFn = func() ([]*models.Image, error) {
		return []*models.Image{}, nil
	}
	if _, err := svc.listImagesForCleanup(pbcommon.ScopeType_SCOPE_PLATFORM, "", 0, false, "en"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var lastArgs [4]string
	internal.listByOwnerFn = func(ownerTypeStr, ownerID, scopeTypeStr, scopeID string) ([]*models.Image, error) {
		lastArgs = [4]string{ownerTypeStr, ownerID, scopeTypeStr, scopeID}
		return []*models.Image{}, nil
	}
	if _, err := svc.listImagesForCleanup(pbcommon.ScopeType_SCOPE_PLATFORM, "platform", 42, true, "en"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lastArgs != [4]string{
		utils.ToProtoOwnerType(types.OwnerTypeUser),
		platformOwner,
		utils.ToProtoOwnerType(types.OwnerTypePlatform),
		"platform",
	} {
		t.Fatalf("unexpected args: %+v", lastArgs)
	}

	orgID := types.NewUUID().String()
	if _, err := svc.listImagesForCleanup(pbcommon.ScopeType_SCOPE_ORGANIZATION, orgID, 1, false, "en"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lastArgs[0] != utils.ToProtoOwnerType(types.OwnerTypeOrganization) || lastArgs[1] != orgID {
		t.Fatalf("unexpected org args: %+v", lastArgs)
	}

	projectID := types.NewUUID().String()
	if _, err := svc.listImagesForCleanup(pbcommon.ScopeType_SCOPE_PROJECT, projectID, 7, true, "en"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lastArgs[2] != utils.ToProtoOwnerType(types.OwnerTypeProject) || lastArgs[3] != projectID {
		t.Fatalf("unexpected project args: %+v", lastArgs)
	}

	if _, err := svc.listImagesForCleanup(pbcommon.ScopeType(999), "", 0, false, "en"); err == nil {
		t.Fatal("expected error for unsupported scope")
	}
}

func TestDeleteImageAndNotify(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	image := &models.Image{ID: types.NewUUID(), Type: models.Custom, Fqin: "repo/image:tag", CreatorID: 9}
	setup.internal.deleteImageFn = func(id types.UUID, force bool) (string, codes.ErrorCode, error) {
		if !force {
			t.Fatal("expected force delete for cleanup")
		}
		if id != image.ID {
			t.Fatalf("unexpected delete id: %s", id)
		}
		return "op-clean", codes.ErrorCode{}, nil
	}

	if err := setup.svc.deleteImageAndNotify(context.Background(), image, "trace-clean", "en"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !waitForCondition(200*time.Millisecond, func() bool { return len(setup.mq.messages) == 1 }) {
		t.Fatal("expected delete message to be published")
	}
	var decoded utils.ImageDeleteMessage
	if err := json.Unmarshal(setup.mq.messages[0], &decoded); err != nil {
		t.Fatalf("failed to decode message: %v", err)
	}
	if decoded.TraceID != "trace-clean" {
		t.Fatalf("expected trace-clean trace id, got %s", decoded.TraceID)
	}

	setup.internal.deleteImageFn = func(types.UUID, bool) (string, codes.ErrorCode, error) {
		return "", codes.ImageOperationFailed, errors.New("delete failed")
	}
	if err := setup.svc.deleteImageAndNotify(context.Background(), image, "trace-clean", "en"); err == nil {
		t.Fatal("expected delete failure")
	} else if !localerrors.IsError(err, codes.ImageOperationFailed) {
		t.Fatalf("unexpected error code: %v", err)
	}

	if err := setup.svc.deleteImageAndNotify(context.Background(), nil, "trace", "en"); err != nil {
		t.Fatalf("nil image should be ignored: %v", err)
	}

	setup.internal.deleteImageFn = func(_ types.UUID, _ bool) (string, codes.ErrorCode, error) {
		return "op-clean", codes.ErrorCode{}, nil
	}
	if err := setup.svc.deleteImageAndNotify(context.Background(), image, "", "en"); err != nil {
		t.Fatalf("unexpected error with empty trace: %v", err)
	}
	if !waitForCondition(200*time.Millisecond, func() bool { return len(setup.mq.messages) >= 2 }) {
		t.Fatal("expected second delete message")
	}
	if err := json.Unmarshal(setup.mq.messages[len(setup.mq.messages)-1], &decoded); err != nil {
		t.Fatalf("failed to decode second message: %v", err)
	}
	if decoded.TraceID == "" {
		t.Fatal("expected generated trace id when input empty")
	}
}

func TestReleaseImageQuotaAsync(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	projectID := types.NewUUID()
	reqHeader := buildHeader(1, types.NewUUID(), projectID, "trace-release")
	header := headerSnapshot{userID: 1, projectID: projectID, traceID: "trace-release"}

	setup.svc.releaseImageQuotaAsync(reqHeader, header, types.NewUUID(), newTestLogger())
	if !waitForCondition(200*time.Millisecond, func() bool {
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		return len(setup.quota.requests) == 1
	}) {
		t.Fatal("expected quota release request to be sent")
	}

	setup = newTestSetup()
	setup.svc.quotaClient = nil
	setup.svc.releaseImageQuotaAsync(reqHeader, header, types.NewUUID(), newTestLogger())
	setup.quota.mu.Lock()
	if len(setup.quota.requests) != 0 {
		t.Fatal("quota requests should remain empty when client nil")
	}
	setup.quota.mu.Unlock()

	setup = newTestSetup()
	setup.svc.releaseImageQuotaAsync(nil, header, types.NewUUID(), newTestLogger())
	setup.quota.mu.Lock()
	if len(setup.quota.requests) != 0 {
		setup.quota.mu.Unlock()
		t.Fatal("expected no requests when req header nil")
	}
	setup.quota.mu.Unlock()

	setup = newTestSetup()
	emptyHeader := headerSnapshot{}
	setup.svc.releaseImageQuotaAsync(reqHeader, emptyHeader, types.NewUUID(), newTestLogger())
	setup.quota.mu.Lock()
	if len(setup.quota.requests) != 0 {
		setup.quota.mu.Unlock()
		t.Fatal("expected no requests when header snapshot incomplete")
	}
	setup.quota.mu.Unlock()
}

func TestReleaseSharedImageQuotaAsync(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	reqHeader := buildHeader(1, types.NewUUID(), types.NewUUID(), "trace-shared-release")
	header := headerSnapshot{userID: 1, traceID: "trace-shared-release"}
	orgID := types.NewUUID()
	image := &models.Image{
		ID:             types.NewUUID(),
		OwnerType:      types.OwnerTypeOrganization,
		OwnerID:        orgID.String(),
		OrganizationID: &orgID,
	}

	setup.svc.releaseSharedImageQuotaAsync(reqHeader, header, image, newTestLogger())
	if !waitForCondition(200*time.Millisecond, func() bool {
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		return len(setup.quota.requests) == 1
	}) {
		t.Fatal("expected shared quota release request")
	}

	invalid := &models.Image{ID: types.NewUUID(), OwnerType: types.OwnerTypeUser, OwnerID: "bad"}
	setup.svc.releaseSharedImageQuotaAsync(reqHeader, header, invalid, newTestLogger())
	setup.quota.mu.Lock()
	if len(setup.quota.requests) != 1 {
		t.Fatal("invalid owner should not enqueue additional requests")
	}
	setup.quota.mu.Unlock()
}

func TestRefundQuotaAfterImageDeletion(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	projectID := types.NewUUID()
	orgID := types.NewUUID()
	image := &models.Image{
		ID:             types.NewUUID(),
		OwnerType:      types.OwnerTypeUser,
		OwnerID:        "321",
		ProjectID:      &projectID,
		OrganizationID: &orgID,
	}
	reqHeader := buildHeader(999, orgID, projectID, "trace-refund")
	header := headerSnapshot{traceID: "trace-refund"}

	setup.svc.refundQuotaAfterImageDeletion(reqHeader, header, image, newTestLogger())
	if !waitForCondition(200*time.Millisecond, func() bool {
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		return len(setup.quota.requests) == 1
	}) {
		t.Fatal("expected user quota release")
	}

	setup.quota.mu.Lock()
	setup.quota.requests = nil
	setup.quota.mu.Unlock()

	shared := &models.Image{
		ID:        types.NewUUID(),
		OwnerType: types.OwnerTypeProject,
		OwnerID:   projectID.String(),
		ProjectID: &projectID,
	}
	setup.svc.refundQuotaAfterImageDeletion(reqHeader, header, shared, newTestLogger())
	if !waitForCondition(200*time.Millisecond, func() bool {
		setup.quota.mu.Lock()
		defer setup.quota.mu.Unlock()
		return len(setup.quota.requests) == 1
	}) {
		t.Fatal("expected shared quota release")
	}

	invalid := &models.Image{ID: types.NewUUID(), OwnerType: types.OwnerTypeUser, OwnerID: "bad"}
	setup.svc.refundQuotaAfterImageDeletion(reqHeader, header, invalid, newTestLogger())
	setup.quota.mu.Lock()
	if len(setup.quota.requests) != 1 {
		t.Fatal("invalid owner should not change requests")
	}
	setup.quota.mu.Unlock()
}

func TestPublishDeleteMessage(t *testing.T) {
	setup := newTestSetup()
	ctx := trace.SetTraceInfo(context.Background(), "trace-delete", 808)
	msg := &utils.ImageDeleteMessage{ImageID: "img", OperationID: "op", TraceID: "trace"}

	if err := setup.svc.publishDeleteMessage(ctx, msg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	setup.mq.mu.Lock()
	if len(setup.mq.messages) != 1 {
		setup.mq.mu.Unlock()
		t.Fatalf("expected message to be published, got %d", len(setup.mq.messages))
	}
	payload := setup.mq.messages[0]
	setup.mq.mu.Unlock()
	var decoded utils.ImageDeleteMessage
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("failed to decode payload: %v", err)
	}
	if decoded.ImageID != "img" || decoded.OperationID != "op" || decoded.TraceID != "trace" {
		t.Fatalf("unexpected payload: %+v", decoded)
	}

	setup.mq.publishErr = errors.New("mq down")
	if err := setup.svc.publishDeleteMessage(ctx, msg); err == nil {
		t.Fatal("expected mq error")
	}
}

func TestServiceCreateImageSave(t *testing.T) {
	setup := newTestSetup()
	stopWorker := runRetryWorker()
	defer stopWorker()

	orgID := types.NewUUID()
	projectID := types.NewUUID()
	sourceImageID := types.NewUUID()
	traceID := "trace-save"
	header := buildHeader(101, orgID, projectID, traceID)
	req := &proto.CreateImageRequest{
		Header:        header,
		Name:          "sample-save",
		Tag:           "v2",
		From:          types.NewUUID().String(),
		SourceImageId: sourceImageID.String(),
		SourceType:    "save",
		UsedFor:       []string{"training"},
		ExcludePaths:  []string{"/tmp", "/data"},
	}

	setup.registry.size = 2048
	setup.internal.getImageFn = func(id types.UUID) (*models.Image, []*models.ImageLabel, error) {
		if id != sourceImageID {
			t.Fatalf("expected source image id %s, got %s", sourceImageID, id)
		}
		return &models.Image{ID: id, Size: 2048}, nil, nil
	}
	setup.quota.responses = []*qmpb.StorageQuotaResponse{
		{
			Items: []*qmpb.StorageQuotaResponseDetail{
				{Pass: true},
			},
		},
	}
	expectedImgID := types.NewUUID()
	expectedOpID := "op-" + types.NewUUID().String()

	setup.internal.createImageFn = func(req *internalservice.CreateImageRequest) (*models.Image, string, error) {
		if req.SourceType != models.Save {
			t.Errorf("expected source_type save, got %v", req.SourceType)
		}
		if len(req.ExcludePaths) != 2 || req.ExcludePaths[0] != "/tmp" {
			t.Errorf("expected exclude paths to be populated, got %v", req.ExcludePaths)
		}
		return &models.Image{
			ID:         expectedImgID,
			Name:       req.Name,
			Tag:        req.Tag,
			Type:       models.Custom,
			SourceType: models.Save,
			Status:     models.Saving,
		}, expectedOpID, nil
	}

	resp, err := setup.svc.CreateImage(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Id != expectedImgID.String() {
		t.Errorf("expected id %v, got %v", expectedImgID, resp.Id)
	}
	if resp.OperationId != expectedOpID {
		t.Errorf("expected operation_id %v, got %v", expectedOpID, resp.OperationId)
	}

	time.Sleep(100 * time.Millisecond) // 等待 enqueue 消息执行

	// Check MQ interactions length
	assert.Equal(t, 1, len(setup.mq.messages))
}
