package internalservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"
	"unsafe"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

//go:linkname configInstance gitlab.bjuci.io/platform-be/internal/common/config.configInstance
var configInstance config.Config

func TestMain(m *testing.M) {
	zap.ReplaceGlobals(zap.NewNop())
	initTestConfig()
	code := m.Run()
	os.Exit(code)
}

func initTestConfig() {
	cfg := config.GetConfig()
	*cfg = config.Configuration{}
	cfg.Image = config.ImageConfig{
		Common: config.ImageCommonConfig{
			Registry: config.ImageRegistryConfig{
				Address:      "registry.local",
				Project:      "custom-project",
				StockProject: "stock-project",
				Username:     "user",
				Password:     "pass",
			},
			Quota: config.ImageQuotaConfig{
				QuotaManagerEndpoint: "quota-endpoint",
			},
		},
		APIServer: config.ImageAPIServerConfig{Port: 8080},
		Worker:    config.ImageWorkerConfig{FailoverScanInterval: time.Second},
	}
}

func withTemporaryConfigPointer(t testing.TB, cfg *config.Configuration, fn func()) {
	t.Helper()
	restore := swapConfigPointer(cfg)
	defer restore()
	fn()
}

func swapConfigPointer(cfg *config.Configuration) func() {
	configInstance.Lock()
	field := reflect.ValueOf(&configInstance).Elem().FieldByName("configuration")
	original := (*config.Configuration)(unsafe.Pointer(field.Pointer()))
	var newValue reflect.Value
	if cfg == nil {
		newValue = reflect.Zero(field.Type())
	} else {
		newValue = reflect.ValueOf(cfg)
	}
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(newValue)
	configInstance.Unlock()
	return func() {
		configInstance.Lock()
		field := reflect.ValueOf(&configInstance).Elem().FieldByName("configuration")
		var restoreValue reflect.Value
		if original == nil {
			restoreValue = reflect.Zero(field.Type())
		} else {
			restoreValue = reflect.ValueOf(original)
		}
		reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(restoreValue)
		configInstance.Unlock()
	}
}

type fakeImageRepo struct {
	beginFn                func() *gorm.DB
	createFn               func(*models.Image) error
	updateFn               func(*models.Image) error
	softDeleteFn           func(types.UUID) error
	getByIDFn              func(types.UUID) (*models.Image, error)
	listFn                 func(*repositories.ImageFilter, int, int) ([]*models.Image, int, error)
	aggregateFn            func(*repositories.ImageFilter) (*repositories.ImageStatistics, error)
	existsFn               func(string) (bool, error)
	setStatusFn            func(types.UUID, models.Status) error
	upsertLabelsForImageFn func(types.UUID, []*models.ImageLabel) error
	getLabelsForImageFn    func(types.UUID) ([]*models.ImageLabel, error)
	deleteLabelsForImageFn func(types.UUID) error
}

func (f *fakeImageRepo) Begin() *gorm.DB {
	if f.beginFn != nil {
		return f.beginFn()
	}
	return nil
}

func (f *fakeImageRepo) Create(image *models.Image) error {
	if f.createFn != nil {
		return f.createFn(image)
	}
	return nil
}

func (f *fakeImageRepo) Update(image *models.Image) error {
	if f.updateFn != nil {
		return f.updateFn(image)
	}
	return nil
}

func (f *fakeImageRepo) SoftDelete(id types.UUID) error {
	if f.softDeleteFn != nil {
		return f.softDeleteFn(id)
	}
	return nil
}

func (f *fakeImageRepo) GetByID(id types.UUID) (*models.Image, error) {
	if f.getByIDFn != nil {
		return f.getByIDFn(id)
	}
	return nil, nil
}

func (f *fakeImageRepo) List(filter *repositories.ImageFilter, offset, limit int) ([]*models.Image, int, error) {
	if f.listFn != nil {
		return f.listFn(filter, offset, limit)
	}
	return nil, 0, nil
}

func (f *fakeImageRepo) AggregateStatistics(filter *repositories.ImageFilter) (*repositories.ImageStatistics, error) {
	if f.aggregateFn != nil {
		return f.aggregateFn(filter)
	}
	return &repositories.ImageStatistics{}, nil
}

func (f *fakeImageRepo) ExistsByFQIN(fqin string) (bool, error) {
	if f.existsFn != nil {
		return f.existsFn(fqin)
	}
	return false, nil
}

func (f *fakeImageRepo) SetStatus(id types.UUID, status models.Status) error {
	if f.setStatusFn != nil {
		return f.setStatusFn(id, status)
	}
	return nil
}

func (f *fakeImageRepo) UpsertLabelsForImage(imageID types.UUID, labels []*models.ImageLabel) error {
	if f.upsertLabelsForImageFn != nil {
		return f.upsertLabelsForImageFn(imageID, labels)
	}
	return nil
}

func (f *fakeImageRepo) GetLabelsForImage(imageID types.UUID) ([]*models.ImageLabel, error) {
	if f.getLabelsForImageFn != nil {
		return f.getLabelsForImageFn(imageID)
	}
	return nil, nil
}

func (f *fakeImageRepo) DeleteLabelsForImage(imageID types.UUID) error {
	if f.deleteLabelsForImageFn != nil {
		return f.deleteLabelsForImageFn(imageID)
	}
	return nil
}

type fakeOpRepo struct {
	createFn             func(*models.ImageOperation) error
	updateFn             func(*models.ImageOperation) error
	getByIDFn            func(string) (*models.ImageOperation, error)
	setStatusFn          func(string, models.OpStatus) error
	listByStatusBeforeFn func(models.OpStatus, time.Time) ([]*models.ImageOperation, error)
}

func (f *fakeOpRepo) Create(operation *models.ImageOperation) error {
	if f.createFn != nil {
		return f.createFn(operation)
	}
	return nil
}

func (f *fakeOpRepo) Update(operation *models.ImageOperation) error {
	if f.updateFn != nil {
		return f.updateFn(operation)
	}
	return nil
}

func (f *fakeOpRepo) GetByID(id string) (*models.ImageOperation, error) {
	if f.getByIDFn != nil {
		return f.getByIDFn(id)
	}
	return nil, fmt.Errorf("operation %s not found", id)
}

func (f *fakeOpRepo) SetStatus(id string, status models.OpStatus) error {
	if f.setStatusFn != nil {
		return f.setStatusFn(id, status)
	}
	return nil
}

func (f *fakeOpRepo) ListByStatusBefore(status models.OpStatus, before time.Time) ([]*models.ImageOperation, error) {
	if f.listByStatusBeforeFn != nil {
		return f.listByStatusBeforeFn(status, before)
	}
	return nil, nil
}

type fakeQuotaClient struct {
	putFn func(ctx context.Context, req *qmpb.StorageQuotaUsageRequest, opts ...grpc.CallOption) error
}

func (f *fakeQuotaClient) PutStorageQuotaUsage(ctx context.Context, req *qmpb.StorageQuotaUsageRequest, opts ...grpc.CallOption) (*qmpb.StorageQuotaResponse, error) {
	if f.putFn != nil {
		if err := f.putFn(ctx, req, opts...); err != nil {
			return nil, err
		}
	}
	return &qmpb.StorageQuotaResponse{}, nil
}

func (f *fakeQuotaClient) Close() error { return nil }

type fakeRegistry struct {
	copyFn   func(string, string) error
	deleteFn func(string) error
	sizeFn   func(string) (int64, error)
}

func (f *fakeRegistry) CopyImage(externalFQIN, internalFQIN string) error {
	if f.copyFn != nil {
		return f.copyFn(externalFQIN, internalFQIN)
	}
	return nil
}

func (f *fakeRegistry) DeleteImage(internalFQIN string) error {
	if f.deleteFn != nil {
		return f.deleteFn(internalFQIN)
	}
	return nil
}

func (f *fakeRegistry) GetImageSize(internalFQIN string) (int64, error) {
	if f.sizeFn != nil {
		return f.sizeFn(internalFQIN)
	}
	return 0, nil
}

func newOperation(status models.OpStatus, opType models.OperationType) *models.ImageOperation {
	now := time.Now().Add(-time.Minute)
	id := types.NewUUID()
	targetID := types.NewUUID()
	return &models.ImageOperation{
		ID:            id,
		TargetID:      targetID,
		TargetType:    models.ImageTarget,
		OperationType: opType,
		Status:        status,
		CreatedAt:     now,
	}
}

func newImage(ownerType types.OwnerType) *models.Image {
	imageID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	return &models.Image{
		ID:             imageID,
		Name:           "sample",
		Tag:            "latest",
		Type:           models.Custom,
		Size:           1024,
		UsedFor:        1,
		SourceType:     models.Import,
		Status:         models.Active,
		CreatorID:      777,
		OwnerID:        "123",
		OwnerType:      ownerType,
		ProjectID:      &projectID,
		OrganizationID: &orgID,
		SourceFrom:     "external/repo:tag",
		Fqin:           "namespace/sample:latest",
		CreatedAt:      time.Now().Add(-time.Hour),
		UpdatedAt:      time.Now().Add(-time.Minute),
	}
}

func TestFetchImageConfig(t *testing.T) {
	svc := &InternalService{}
	cfg, err := svc.fetchImageConfig()
	require.NoError(t, err)
	require.Equal(t, &config.GetConfig().Image, cfg)

	withTemporaryConfigPointer(t, nil, func() {
		_, err := svc.fetchImageConfig()
		require.Error(t, err)
	})
}

func TestBuildOperationPayload(t *testing.T) {
	imageID := types.NewUUID()
	originID := types.NewUUID()
	importImage := newImage(types.OwnerTypeUser)
	importImage.ID = imageID
	shareTarget := newImage(types.OwnerTypeUser)
	shareTarget.ID = imageID
	shareTarget.SourceFrom = originID.String()
	originImage := newImage(types.OwnerTypeUser)
	originImage.ID = originID

	repo := &fakeImageRepo{
		getByIDFn: func(id types.UUID) (*models.Image, error) {
			switch id {
			case imageID:
				return shareTarget, nil
			case originID:
				return originImage, nil
			default:
				return nil, fmt.Errorf("image %s not found", id.String())
			}
		},
	}
	svc := &InternalService{imageRepo: repo}

	t.Run("import success", func(t *testing.T) {
		repo.getByIDFn = func(types.UUID) (*models.Image, error) {
			return importImage, nil
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: importImage.ID, OperationType: models.ImportOp}
		payload, traceID, err := svc.buildOperationPayload(op)
		require.NoError(t, err)
		require.NotEmpty(t, traceID)
		var msg utils.ImageImportMessage
		require.NoError(t, json.Unmarshal(payload, &msg))
		require.Equal(t, op.ID.String(), msg.OperationID)
	})

	t.Run("import image load error", func(t *testing.T) {
		repo.getByIDFn = func(types.UUID) (*models.Image, error) {
			return nil, errors.New("boom")
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: importImage.ID, OperationType: models.ImportOp}
		_, _, err := svc.buildOperationPayload(op)
		require.Error(t, err)
	})

	t.Run("import missing source", func(t *testing.T) {
		img := *importImage
		img.SourceFrom = ""
		repo.getByIDFn = func(types.UUID) (*models.Image, error) {
			return &img, nil
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: img.ID, OperationType: models.ImportOp}
		_, _, err := svc.buildOperationPayload(op)
		require.Error(t, err)
	})

	t.Run("share success", func(t *testing.T) {
		shareCopy := *shareTarget
		originCopy := *originImage
		repo.getByIDFn = func(id types.UUID) (*models.Image, error) {
			switch id {
			case shareCopy.ID:
				return &shareCopy, nil
			case originCopy.ID:
				return &originCopy, nil
			default:
				return nil, fmt.Errorf("image %s not found", id.String())
			}
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: shareCopy.ID, OperationType: models.CopyOp}
		payload, traceID, err := svc.buildOperationPayload(op)
		require.NoError(t, err)
		require.NotEmpty(t, traceID)
		var msg utils.ImageShareMessage
		require.NoError(t, json.Unmarshal(payload, &msg))
		require.Equal(t, shareCopy.ID.String(), msg.NewImageID)
	})

	t.Run("share target load error", func(t *testing.T) {
		repo.getByIDFn = func(types.UUID) (*models.Image, error) {
			return nil, errors.New("target not found")
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: shareTarget.ID, OperationType: models.CopyOp}
		_, _, err := svc.buildOperationPayload(op)
		require.Error(t, err)
	})

	t.Run("share invalid origin id", func(t *testing.T) {
		img := *shareTarget
		img.SourceFrom = "bad"
		repo.getByIDFn = func(types.UUID) (*models.Image, error) {
			return &img, nil
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: img.ID, OperationType: models.CopyOp}
		_, _, err := svc.buildOperationPayload(op)
		require.Error(t, err)
	})

	t.Run("share origin load error", func(t *testing.T) {
		img := *shareTarget
		repo.getByIDFn = func(id types.UUID) (*models.Image, error) {
			if id == img.ID {
				return &img, nil
			}
			return nil, errors.New("origin missing")
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: img.ID, OperationType: models.CopyOp}
		_, _, err := svc.buildOperationPayload(op)
		require.Error(t, err)
	})

	t.Run("delete success", func(t *testing.T) {
		repo.getByIDFn = func(types.UUID) (*models.Image, error) {
			return importImage, nil
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: importImage.ID, OperationType: models.DeleteOp}
		payload, traceID, err := svc.buildOperationPayload(op)
		require.NoError(t, err)
		require.NotEmpty(t, traceID)
		var msg utils.ImageDeleteMessage
		require.NoError(t, json.Unmarshal(payload, &msg))
		require.Equal(t, op.ID.String(), msg.OperationID)
	})

	t.Run("delete load error", func(t *testing.T) {
		repo.getByIDFn = func(types.UUID) (*models.Image, error) {
			return nil, errors.New("missing")
		}
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: importImage.ID, OperationType: models.DeleteOp}
		_, _, err := svc.buildOperationPayload(op)
		require.Error(t, err)
	})

	t.Run("unsupported type", func(t *testing.T) {
		op := &models.ImageOperation{ID: types.NewUUID(), TargetID: importImage.ID, OperationType: models.BuildOp}
		_, _, err := svc.buildOperationPayload(op)
		require.Error(t, err)
	})
}

func TestTriggerOperation(t *testing.T) {
	op := newOperation(models.Pending, models.ImportOp)
	img := newImage(types.OwnerTypeUser)
	img.ID = op.TargetID
	repo := &fakeImageRepo{
		getByIDFn: func(types.UUID) (*models.Image, error) {
			return img, nil
		},
		setStatusFn: func(id types.UUID, status models.Status) error {
			require.Equal(t, op.TargetID, id)
			require.Equal(t, models.Failed, status)
			return nil
		},
		updateFn: func(*models.Image) error {
			return nil
		},
	}
	updated := false
	opRepo := &fakeOpRepo{
		updateFn: func(operation *models.ImageOperation) error {
			if operation.Status == models.FailedOp {
				updated = true
			}
			return nil
		},
	}
	svc := &InternalService{imageRepo: repo, opRepo: opRepo}

	t.Run("handler nil", func(t *testing.T) {
		err := svc.triggerOperation(op, nil)
		require.Error(t, err)
	})

	t.Run("build payload error marks failed", func(t *testing.T) {
		invokeOp := *op
		invokeOp.OperationType = models.OperationType(9999)
		err := svc.triggerOperation(&invokeOp, func([]byte) error { return nil })
		require.Error(t, err)
		require.Equal(t, models.FailedOp, invokeOp.Status)
		require.NotEmpty(t, invokeOp.Message)
		require.NotNil(t, invokeOp.CompletedAt)
		require.True(t, updated)
	})

	t.Run("handler error", func(t *testing.T) {
		invokeOp := *op
		err := svc.triggerOperation(&invokeOp, func([]byte) error { return errors.New("handler fail") })
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		invokeOp := *op
		err := svc.triggerOperation(&invokeOp, func([]byte) error { return nil })
		require.NoError(t, err)
	})
}

func TestMarkOperationFailed(t *testing.T) {
	op := newOperation(models.Pending, models.ImportOp)
	repo := &fakeImageRepo{
		setStatusFn: func(types.UUID, models.Status) error {
			return errors.New("set status error")
		},
	}
	updateCalls := 0
	opRepo := &fakeOpRepo{
		updateFn: func(_ *models.ImageOperation) error {
			updateCalls++
			return errors.New("update error")
		},
	}
	svc := &InternalService{imageRepo: repo, opRepo: opRepo}

	svc.markOperationFailed(op, nil)
	require.Equal(t, models.FailedOp, op.Status)
	require.NotEmpty(t, op.Message)
	require.NotNil(t, op.CompletedAt)
	require.Equal(t, 1, updateCalls)

	repo.setStatusFn = func(types.UUID, models.Status) error {
		t.Fatal("should not be called for non image target")
		return nil
	}
	opRepo.updateFn = func(*models.ImageOperation) error {
		return nil
	}
	op.TargetType = models.ProjectTarget
	svc.markOperationFailed(op, errors.New("failure"))
	require.Equal(t, models.FailedOp, op.Status)
}

func TestStartPendingOperation(t *testing.T) {
	op := newOperation(models.Pending, models.ImportOp)
	repo := &fakeImageRepo{
		getByIDFn: func(id types.UUID) (*models.Image, error) {
			img := newImage(types.OwnerTypeUser)
			img.ID = id
			return img, nil
		},
	}
	updateErr := errors.New("update failed")
	svc := &InternalService{
		imageRepo: repo,
		opRepo: &fakeOpRepo{
			updateFn: func(*models.ImageOperation) error { return updateErr },
		},
	}

	err := svc.startPendingOperation(op, nil)
	require.Error(t, err)

	handler := func([]byte) error { return nil }
	err = svc.startPendingOperation(op, handler)
	require.ErrorIs(t, err, updateErr)

	called := false
	svc.opRepo = &fakeOpRepo{
		updateFn: func(*models.ImageOperation) error { return nil },
	}
	err = svc.startPendingOperation(op, func([]byte) error {
		called = true
		return nil
	})
	require.NoError(t, err)
	require.True(t, called)
	require.Equal(t, models.Running, op.Status)
	require.NotNil(t, op.StartedAt)
	require.Equal(t, 0, op.Progress)

	t.Run("handler error", func(t *testing.T) {
		opCopy := newOperation(models.Pending, models.ImportOp)
		svc := &InternalService{
			imageRepo: repo,
			opRepo: &fakeOpRepo{
				updateFn: func(*models.ImageOperation) error { return nil },
			},
		}
		err := svc.startPendingOperation(opCopy, func([]byte) error { return errors.New("handler fail") })
		require.Error(t, err)
	})
}

func TestRecoverRunningOperations(t *testing.T) {
	svc := &InternalService{opRepo: &fakeOpRepo{}}
	err := svc.RecoverRunningOperations(nil)
	require.Error(t, err)

	expectedErr := errors.New("list error")
	svc.opRepo = &fakeOpRepo{
		listByStatusBeforeFn: func(models.OpStatus, time.Time) ([]*models.ImageOperation, error) {
			return nil, expectedErr
		},
	}
	err = svc.RecoverRunningOperations(func([]byte) error { return nil })
	require.Error(t, err)

	img := newImage(types.OwnerTypeUser)
	operations := []*models.ImageOperation{
		newOperation(models.Running, models.ImportOp),
		newOperation(models.Running, models.ImportOp),
	}
	svc = &InternalService{
		imageRepo: &fakeImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) {
				return img, nil
			},
		},
		opRepo: &fakeOpRepo{
			listByStatusBeforeFn: func(models.OpStatus, time.Time) ([]*models.ImageOperation, error) {
				return operations, nil
			},
		},
	}
	callCount := 0
	handler := func([]byte) error {
		callCount++
		if callCount == 2 {
			return errors.New("handler failure")
		}
		return nil
	}
	require.NoError(t, svc.RecoverRunningOperations(handler))
	require.Equal(t, 2, callCount)
}

func TestRecoverPendingOperations(t *testing.T) {
	svc := &InternalService{}
	err := svc.RecoverPendingOperations(time.Second, nil)
	require.Error(t, err)

	err = svc.RecoverPendingOperations(0, func([]byte) error { return nil })
	require.NoError(t, err)

	svc.opRepo = &fakeOpRepo{
		listByStatusBeforeFn: func(models.OpStatus, time.Time) ([]*models.ImageOperation, error) {
			return nil, errors.New("list error")
		},
	}
	err = svc.RecoverPendingOperations(time.Second, func([]byte) error { return nil })
	require.Error(t, err)

	img := newImage(types.OwnerTypeUser)
	pendingOps := []*models.ImageOperation{
		newOperation(models.Pending, models.ImportOp),
		newOperation(models.Pending, models.ImportOp),
	}
	svc.imageRepo = &fakeImageRepo{
		getByIDFn: func(types.UUID) (*models.Image, error) { return img, nil },
	}
	svc.opRepo = &fakeOpRepo{
		listByStatusBeforeFn: func(models.OpStatus, time.Time) ([]*models.ImageOperation, error) {
			return pendingOps, nil
		},
		updateFn: func(op *models.ImageOperation) error {
			if op.ID == pendingOps[1].ID {
				return errors.New("update fail")
			}
			return nil
		},
	}
	triggered := 0
	err = svc.RecoverPendingOperations(time.Second, func([]byte) error {
		triggered++
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, triggered)
}

func TestParseImportPayload(t *testing.T) {
	svc := &InternalService{}
	msg := utils.ImageImportMessage{
		ImageID:       types.NewUUID().String(),
		OperationID:   types.NewUUID().String(),
		InternalFQIN:  "registry.local/custom-project/sample:tag",
		ExternalFQIN:  "external/repo:tag",
		OperationType: "import",
		TraceID:       types.NewUUID().String(),
	}
	raw, err := json.Marshal(msg)
	require.NoError(t, err)
	parsed, logger, err := svc.parseImportPayload(raw)
	require.NoError(t, err)
	require.NotNil(t, logger)
	require.Equal(t, msg.ImageID, parsed.ImageID)

	_, _, err = svc.parseImportPayload([]byte("{"))
	require.Error(t, err)
}

func TestGetAndValidateOperation(t *testing.T) {
	id := types.NewUUID().String()
	op := newOperation(models.Pending, models.ImportOp)
	op.ID = types.MustParseUUID(id)
	repo := &fakeOpRepo{
		getByIDFn: func(string) (*models.ImageOperation, error) {
			return op, nil
		},
	}
	svc := &InternalService{opRepo: repo}
	logger := zap.NewNop().Sugar()
	result, err := svc.getAndValidateOperation(id, logger)
	require.NoError(t, err)
	require.Equal(t, op, result)

	repo.getByIDFn = func(string) (*models.ImageOperation, error) {
		return nil, errors.New("missing")
	}
	_, err = svc.getAndValidateOperation(id, logger)
	require.Error(t, err)

	repo.getByIDFn = func(string) (*models.ImageOperation, error) {
		invalid := *op
		invalid.Status = models.Success
		return &invalid, nil
	}
	_, err = svc.getAndValidateOperation(id, logger)
	require.Error(t, err)
}

func TestUpdateOperationToRunning(t *testing.T) {
	svc := &InternalService{opRepo: &fakeOpRepo{}}
	logger := zap.NewNop().Sugar()
	require.NoError(t, svc.updateOperationToRunning(nil, logger))

	op := newOperation(models.Pending, models.ImportOp)
	now := time.Now()
	svc.opRepo = &fakeOpRepo{
		updateFn: func(operation *models.ImageOperation) error {
			require.Equal(t, models.Running, operation.Status)
			require.WithinDuration(t, time.Now(), *operation.StartedAt, time.Second)
			return nil
		},
	}
	require.NoError(t, svc.updateOperationToRunning(op, logger))

	svc.opRepo = &fakeOpRepo{
		updateFn: func(*models.ImageOperation) error { return errors.New("update err") },
	}
	op.StartedAt = &now
	require.Error(t, svc.updateOperationToRunning(op, logger))
}

func TestCopyImage(t *testing.T) {
	svc := &InternalService{opRepo: &fakeOpRepo{}}
	require.NoError(t, svc.copyImage(&fakeRegistry{}, &utils.ImageImportMessage{}, nil, zap.NewNop().Sugar()))

	op := newOperation(models.Running, models.ImportOp)
	svc.opRepo = &fakeOpRepo{
		updateFn: func(*models.ImageOperation) error { return nil },
	}
	require.NoError(t, svc.copyImage(&fakeRegistry{}, &utils.ImageImportMessage{
		ExternalFQIN: "ext",
		InternalFQIN: "int",
	}, op, zap.NewNop().Sugar()))

	updateCalls := 0
	svc.opRepo = &fakeOpRepo{
		updateFn: func(*models.ImageOperation) error {
			updateCalls++
			return nil
		},
	}
	reg := &fakeRegistry{copyFn: func(string, string) error { return errors.New("copy err") }}
	err := svc.copyImage(reg, &utils.ImageImportMessage{}, op, zap.NewNop().Sugar())
	require.Error(t, err)
	require.Equal(t, models.FailedOp, op.Status)
	require.NotNil(t, op.CompletedAt)
	require.Equal(t, 1, updateCalls)
}

func TestUpdateImageStatus(t *testing.T) {
	svc := &InternalService{}
	logger := zap.NewNop().Sugar()
	op := newOperation(models.Running, models.ImportOp)
	result, err := svc.updateImageStatus(types.NewUUID(), nil, logger)
	require.NoError(t, err)
	require.Nil(t, result)

	svc.opRepo = &fakeOpRepo{
		updateFn: func(*models.ImageOperation) error { return nil },
	}
	svc.imageRepo = &fakeImageRepo{
		getByIDFn: func(types.UUID) (*models.Image, error) {
			return nil, errors.New("missing")
		},
	}
	resOp := *op
	_, err = svc.updateImageStatus(types.NewUUID(), &resOp, logger)
	require.Error(t, err)
	require.Equal(t, models.FailedOp, resOp.Status)
	require.NotNil(t, resOp.CompletedAt)

	image := newImage(types.OwnerTypeUser)
	svc.imageRepo = &fakeImageRepo{
		getByIDFn: func(types.UUID) (*models.Image, error) {
			return image, nil
		},
		updateFn: func(*models.Image) error { return errors.New("update err") },
	}
	resOp = *op
	_, err = svc.updateImageStatus(image.ID, &resOp, logger)
	require.Error(t, err)
	require.Equal(t, models.FailedOp, resOp.Status)

	svc.imageRepo = &fakeImageRepo{
		getByIDFn: func(types.UUID) (*models.Image, error) { return image, nil },
		updateFn:  func(*models.Image) error { return nil },
	}
	resOp = *op
	updated, err := svc.updateImageStatus(image.ID, &resOp, logger)
	require.NoError(t, err)
	require.Equal(t, models.Active, updated.Status)
}

func TestCompleteOperation(t *testing.T) {
	svc := &InternalService{opRepo: &fakeOpRepo{}}
	require.NoError(t, svc.completeOperation(nil, zap.NewNop().Sugar()))

	op := newOperation(models.Running, models.ImportOp)
	svc.opRepo = &fakeOpRepo{
		updateFn: func(operation *models.ImageOperation) error {
			require.Equal(t, models.Success, operation.Status)
			require.Equal(t, 100, operation.Progress)
			require.NotNil(t, operation.CompletedAt)
			return nil
		},
	}
	require.NoError(t, svc.completeOperation(op, zap.NewNop().Sugar()))

	svc.opRepo = &fakeOpRepo{
		updateFn: func(*models.ImageOperation) error { return errors.New("update err") },
	}
	require.Error(t, svc.completeOperation(op, zap.NewNop().Sugar()))
}

func TestHandleShare(t *testing.T) {
	svc := &InternalService{}
	payload := utils.ImageShareMessage{
		OriginImageID: types.NewUUID().String(),
		NewImageID:    types.NewUUID().String(),
		OriginFQIN:    "registry.local/stock-project/origin:tag",
		NewFQIN:       "registry.local/custom-project/new:tag",
		OperationID:   types.NewUUID().String(),
		OperationType: "share",
		TraceID:       types.NewUUID().String(),
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	t.Run("invalid json", func(t *testing.T) {
		require.Error(t, svc.handleShare(context.Background(), []byte("{"), &fakeRegistry{}))
	})

	operation := newOperation(models.Pending, models.CopyOp)
	operation.ID = types.MustParseUUID(payload.OperationID)
	operation.TargetID = types.MustParseUUID(payload.NewImageID)
	originImage := newImage(types.OwnerTypeUser)
	originImage.ID = types.MustParseUUID(payload.OriginImageID)
	newImage := newImage(types.OwnerTypeUser)
	newImage.ID = types.MustParseUUID(payload.NewImageID)
	newImage.SourceFrom = originImage.ID.String()

	t.Run("get operation error", func(t *testing.T) {
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return nil, errors.New("missing") },
		}
		err := svc.handleShare(context.Background(), raw, &fakeRegistry{})
		require.Error(t, err)
	})

	t.Run("update running error", func(t *testing.T) {
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) {
				opClone := *operation
				return &opClone, nil
			},
			updateFn: func(*models.ImageOperation) error { return errors.New("update err") },
		}
		err := svc.handleShare(context.Background(), raw, &fakeRegistry{})
		require.Error(t, err)
	})

	t.Run("copy error triggers failure", func(t *testing.T) {
		failedOp := *operation
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return &failedOp, nil },
			updateFn:  func(_ *models.ImageOperation) error { return nil },
		}
		statusCalled := false
		svc.imageRepo = &fakeImageRepo{
			setStatusFn: func(types.UUID, models.Status) error {
				statusCalled = true
				return nil
			},
		}
		err := svc.handleShare(context.Background(), raw, &fakeRegistry{copyFn: func(string, string) error { return errors.New("copy err") }})
		require.Error(t, err)
		require.Equal(t, models.FailedOp, failedOp.Status)
		require.True(t, statusCalled)
	})

	t.Run("success without quota", func(t *testing.T) {
		opCopy := *operation
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return &opCopy, nil },
			updateFn:  func(*models.ImageOperation) error { return nil },
		}
		svc.imageRepo = &fakeImageRepo{
			setStatusFn: func(types.UUID, models.Status) error { return errors.New("status err") },
			getByIDFn: func(id types.UUID) (*models.Image, error) {
				if id == types.MustParseUUID(payload.NewImageID) {
					return nil, errors.New("load error")
				}
				return originImage, nil
			},
		}
		err := svc.handleShare(context.Background(), raw, &fakeRegistry{})
		require.NoError(t, err)
	})

	t.Run("quota success but complete error", func(t *testing.T) {
		opCopy := *operation
		updates := 0
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return &opCopy, nil },
			updateFn: func(_ *models.ImageOperation) error {
				updates++
				if updates > 1 {
					return errors.New("complete err")
				}
				return nil
			},
		}
		svc.imageRepo = &fakeImageRepo{
			setStatusFn: func(types.UUID, models.Status) error { return nil },
			getByIDFn: func(id types.UUID) (*models.Image, error) {
				switch id {
				case types.MustParseUUID(payload.NewImageID):
					return newImage, nil
				case types.MustParseUUID(payload.OriginImageID):
					return originImage, nil
				default:
					return nil, errors.New("unexpected id")
				}
			},
		}
		quotaCalled := false
		svc.quotaClient = &fakeQuotaClient{
			putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error {
				quotaCalled = true
				return nil
			},
		}
		err := svc.handleShare(context.Background(), raw, &fakeRegistry{})
		require.Error(t, err)
		require.True(t, quotaCalled)
	})
}

func TestHandleImport(t *testing.T) {
	svc := &InternalService{}
	t.Run("parse error", func(t *testing.T) {
		require.Error(t, svc.handleImport(context.Background(), []byte("{"), &fakeRegistry{}))
	})

	payload := utils.ImageImportMessage{
		ImageID:       types.NewUUID().String(),
		OperationID:   types.NewUUID().String(),
		InternalFQIN:  "registry.local/custom-project/sample:latest",
		ExternalFQIN:  "external/repo:tag",
		OperationType: "import",
		TraceID:       types.NewUUID().String(),
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	operation := newOperation(models.Pending, models.ImportOp)
	operation.ID = types.MustParseUUID(payload.OperationID)
	operation.TargetID = types.MustParseUUID(payload.ImageID)
	img := newImage(types.OwnerTypeUser)
	img.ID = types.MustParseUUID(payload.ImageID)

	t.Run("get operation error", func(t *testing.T) {
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return nil, errors.New("missing") },
		}
		err := svc.handleImport(context.Background(), raw, &fakeRegistry{})
		require.Error(t, err)
	})

	t.Run("update running error", func(t *testing.T) {
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) {
				opClone := *operation
				return &opClone, nil
			},
			updateFn: func(*models.ImageOperation) error { return errors.New("update err") },
		}
		err := svc.handleImport(context.Background(), raw, &fakeRegistry{})
		require.Error(t, err)
	})

	t.Run("copy error", func(t *testing.T) {
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) {
				opClone := *operation
				return &opClone, nil
			},
			updateFn: func(*models.ImageOperation) error { return nil },
		}
		svc.imageRepo = &fakeImageRepo{}
		err := svc.handleImport(context.Background(), raw, &fakeRegistry{copyFn: func(string, string) error { return errors.New("copy err") }})
		require.Error(t, err)
	})

	t.Run("update image status failures", func(t *testing.T) {
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) {
				opClone := *operation
				return &opClone, nil
			},
			updateFn: func(*models.ImageOperation) error { return nil },
		}
		svc.imageRepo = &fakeImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return nil, errors.New("get err") },
		}
		err := svc.handleImport(context.Background(), raw, &fakeRegistry{})
		require.Error(t, err)

		svc.imageRepo = &fakeImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return img, nil },
			updateFn:  func(*models.Image) error { return errors.New("update err") },
		}
		err = svc.handleImport(context.Background(), raw, &fakeRegistry{})
		require.Error(t, err)
	})

	t.Run("quota error and complete error", func(t *testing.T) {
		opCopy := *operation
		updates := 0
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return &opCopy, nil },
			updateFn: func(_ *models.ImageOperation) error {
				updates++
				if updates > 1 {
					return errors.New("complete err")
				}
				return nil
			},
		}
		svc.imageRepo = &fakeImageRepo{
			getByIDFn:   func(types.UUID) (*models.Image, error) { return img, nil },
			updateFn:    func(*models.Image) error { return nil },
			setStatusFn: func(types.UUID, models.Status) error { return nil },
		}
		quotaCalled := false
		svc.quotaClient = &fakeQuotaClient{
			putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error {
				quotaCalled = true
				return errors.New("quota err")
			},
		}
		err := svc.handleImport(context.Background(), raw, &fakeRegistry{})
		require.Error(t, err)
		require.True(t, quotaCalled)
	})

	t.Run("success", func(t *testing.T) {
		opCopy := *operation
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return &opCopy, nil },
			updateFn:  func(*models.ImageOperation) error { return nil },
		}
		svc.imageRepo = &fakeImageRepo{
			getByIDFn:   func(types.UUID) (*models.Image, error) { return img, nil },
			updateFn:    func(*models.Image) error { return nil },
			setStatusFn: func(types.UUID, models.Status) error { return nil },
		}
		svc.quotaClient = &fakeQuotaClient{
			putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error { return nil },
		}
		err := svc.handleImport(context.Background(), raw, &fakeRegistry{})
		require.NoError(t, err)
	})
}

func TestHandleDelete(t *testing.T) {
	svc := &InternalService{}
	t.Run("parse error", func(t *testing.T) {
		require.Error(t, svc.handleDelete(context.Background(), []byte("{"), nil))
	})

	payload := utils.ImageDeleteMessage{
		ImageID:       types.NewUUID().String(),
		OperationID:   types.NewUUID().String(),
		InternalFQIN:  "registry.local/custom-project/sample:latest",
		OperationType: "delete",
		TraceID:       types.NewUUID().String(),
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	imageID := types.MustParseUUID(payload.ImageID)
	operation := newOperation(models.Pending, models.DeleteOp)
	operation.ID = types.MustParseUUID(payload.OperationID)
	operation.TargetID = imageID
	img := newImage(types.OwnerTypeUser)
	img.ID = imageID

	t.Run("get operation error", func(t *testing.T) {
		svc.imageRepo = &fakeImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return nil, errors.New("load err") },
		}
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return nil, errors.New("missing") },
		}
		err := svc.handleDelete(context.Background(), raw, nil)
		require.Error(t, err)
	})

	t.Run("update running error", func(t *testing.T) {
		svc.imageRepo = &fakeImageRepo{
			getByIDFn: func(types.UUID) (*models.Image, error) { return img, nil },
		}
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) {
				opClone := *operation
				return &opClone, nil
			},
			updateFn: func(*models.ImageOperation) error { return errors.New("update err") },
		}
		err := svc.handleDelete(context.Background(), raw, nil)
		require.Error(t, err)
	})

	t.Run("new registry error", func(t *testing.T) {
		badCfg := *config.GetConfig()
		badCfg.Image.Common.Registry.ProxyURL = "://bad"
		withTemporaryConfigPointer(t, &badCfg, func() {
			svc.imageRepo = &fakeImageRepo{
				getByIDFn:   func(types.UUID) (*models.Image, error) { return img, nil },
				setStatusFn: func(types.UUID, models.Status) error { return nil },
			}
			svc.opRepo = &fakeOpRepo{
				getByIDFn: func(string) (*models.ImageOperation, error) {
					opClone := *operation
					return &opClone, nil
				},
				updateFn: func(*models.ImageOperation) error { return nil },
			}
			err := svc.handleDelete(context.Background(), raw, nil)
			require.Error(t, err)
		})
	})

	t.Run("delete error", func(t *testing.T) {
		os.Unsetenv("FAKE_REGISTRY")
		badPayload := payload
		badPayload.InternalFQIN = "invalid"
		badRaw, _ := json.Marshal(badPayload)
		svc.imageRepo = &fakeImageRepo{
			getByIDFn:   func(types.UUID) (*models.Image, error) { return img, nil },
			setStatusFn: func(types.UUID, models.Status) error { return nil },
		}
		opCopy := *operation
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return &opCopy, nil },
			updateFn:  func(*models.ImageOperation) error { return nil },
		}
		err := svc.handleDelete(context.Background(), badRaw, nil)
		require.Error(t, err)
		require.Equal(t, models.FailedOp, opCopy.Status)
	})

	t.Run("complete error", func(t *testing.T) {
		t.Setenv("FAKE_REGISTRY", "true")
		opCopy := *operation
		updates := 0
		svc.imageRepo = &fakeImageRepo{
			getByIDFn:   func(types.UUID) (*models.Image, error) { return img, nil },
			setStatusFn: func(types.UUID, models.Status) error { return errors.New("set err") },
		}
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return &opCopy, nil },
			updateFn: func(_ *models.ImageOperation) error {
				updates++
				if updates > 1 {
					return errors.New("complete err")
				}
				return nil
			},
		}
		svc.quotaClient = &fakeQuotaClient{
			putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error { return nil },
		}
		err := svc.handleDelete(context.Background(), raw, nil)
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		t.Setenv("FAKE_REGISTRY", "true")
		opCopy := *operation
		svc.imageRepo = &fakeImageRepo{
			getByIDFn:   func(types.UUID) (*models.Image, error) { return img, nil },
			setStatusFn: func(types.UUID, models.Status) error { return nil },
		}
		svc.opRepo = &fakeOpRepo{
			getByIDFn: func(string) (*models.ImageOperation, error) { return &opCopy, nil },
			updateFn:  func(*models.ImageOperation) error { return nil },
		}
		quotaUsed := false
		svc.quotaClient = &fakeQuotaClient{
			putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error {
				quotaUsed = true
				return nil
			},
		}
		err := svc.handleDelete(context.Background(), raw, nil)
		require.NoError(t, err)
		require.True(t, quotaUsed)
	})
}

func TestApplyQuotaUsage(t *testing.T) {
	svc := &InternalService{}
	logger := zap.NewNop().Sugar()
	svc.applyQuotaUsage(nil, "trace", 0, true, "deduct", logger)

	img := newImage(types.OwnerTypeUser)
	svc.applyQuotaUsage(img, "trace", 0, true, "deduct", logger)

	badImage := *img
	badImage.OwnerID = "abc"
	svc.quotaClient = &fakeQuotaClient{
		putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error { return nil },
	}
	svc.applyQuotaUsage(&badImage, "trace", 0, true, "deduct", logger)

	svc.quotaClient = &fakeQuotaClient{
		putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error {
			return errors.New("quota err")
		},
	}
	svc.applyQuotaUsage(img, "trace", 0, true, "deduct", logger)

	called := false
	svc.quotaClient = &fakeQuotaClient{
		putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error {
			called = true
			return nil
		},
	}
	svc.applyQuotaUsage(img, types.NewUUID().String(), 100, true, "deduct", logger)
	require.True(t, called)

	svc.applyQuotaUsage(img, types.NewUUID().String(), 0, false, "release", logger)
}

func TestPrepareQuotaUsageRequest(t *testing.T) {
	img := newImage(types.OwnerTypeUser)
	_, _, err := prepareQuotaUsageRequest(nil, "trace", 0, true)
	require.Error(t, err)

	img.OwnerID = "invalid"
	_, _, err = prepareQuotaUsageRequest(img, "trace", 0, true)
	require.Error(t, err)

	img.OwnerID = "123"
	img.ProjectID = nil
	_, _, err = prepareQuotaUsageRequest(img, "trace", 0, true)
	require.Error(t, err)

	validUser := newImage(types.OwnerTypeUser)
	traceID := types.NewUUID().String()
	userReq, traceUser, err := prepareQuotaUsageRequest(validUser, traceID, 2048, true)
	require.NoError(t, err)
	require.Equal(t, traceID, userReq.GetHeader().GetTrace().GetId())
	require.Equal(t, validUser.ProjectID.String(), userReq.GetHeader().GetContext().GetProjectId())
	require.Equal(t, validUser.OrganizationID.String(), userReq.GetHeader().GetContext().GetOrganizationId())
	require.Equal(t, validUser.ID.String(), userReq.GetStorageQuotaUsageList()[0].GetAssetId())
	require.Equal(t, int64(123), traceUser)
	require.Equal(t, int64(123), userReq.GetHeader().GetUser().GetId())

	projImg := newImage(types.OwnerTypeProject)
	projImg.ProjectID = nil
	_, _, err = prepareQuotaUsageRequest(projImg, "", 0, false)
	require.Error(t, err)

	projImg = newImage(types.OwnerTypeProject)
	projReq, traceProj, err := prepareQuotaUsageRequest(projImg, "", 512, false)
	require.NoError(t, err)
	require.NotEmpty(t, projReq.GetHeader().GetTrace().GetId())
	require.Equal(t, projImg.ProjectID.String(), projReq.GetStorageQuotaUsageList()[0].GetEntityId())
	require.Equal(t, projImg.CreatorID, projReq.GetHeader().GetUser().GetId())
	require.Equal(t, projImg.CreatorID, traceProj)

	orgImg := newImage(types.OwnerTypeOrganization)
	orgImg.OrganizationID = nil
	_, _, err = prepareQuotaUsageRequest(orgImg, "", 0, false)
	require.Error(t, err)

	orgImg = newImage(types.OwnerTypeOrganization)
	orgReq, traceOrg, err := prepareQuotaUsageRequest(orgImg, "", 256, true)
	require.NoError(t, err)
	require.Equal(t, orgImg.OrganizationID.String(), orgReq.GetStorageQuotaUsageList()[0].GetEntityId())
	require.Equal(t, orgImg.CreatorID, orgReq.GetHeader().GetUser().GetId())
	require.Equal(t, orgImg.CreatorID, traceOrg)

	platImg := newImage(types.OwnerTypePlatform)
	platReq, tracePlat, err := prepareQuotaUsageRequest(platImg, "", 1024, false)
	require.NoError(t, err)
	require.Equal(t, api.GetPlatformID().String(), platReq.GetStorageQuotaUsageList()[0].GetEntityId())
	require.Equal(t, platImg.CreatorID, platReq.GetHeader().GetUser().GetId())
	require.Equal(t, platImg.CreatorID, tracePlat)

	unknown := newImage(types.OwnerTypeUser)
	unknown.OwnerType = types.OwnerType(999)
	_, _, err = prepareQuotaUsageRequest(unknown, "", 0, false)
	require.Error(t, err)
}

func TestUUIDToString(t *testing.T) {
	require.Equal(t, "", uuidToString(nil))
	var empty types.UUID
	require.Equal(t, "", uuidToString(&empty))
	id := types.NewUUID()
	idCopy := id
	require.Equal(t, id.String(), uuidToString(&idCopy))
}

func TestHandleOperation(t *testing.T) {
	t.Run("registry failure", func(t *testing.T) {
		t.Setenv("FAKE_REGISTRY", "")
		badCfg := *config.GetConfig()
		badCfg.Image.Common.Registry.ProxyURL = "://bad"
		withTemporaryConfigPointer(t, &badCfg, func() {
			svc := &InternalService{opRepo: &fakeOpRepo{}}
			err := svc.HandleOperation(context.Background(), OperationImport, []byte("{}"))
			require.Error(t, err)
		})
	})

	t.Run("import success", func(t *testing.T) {
		t.Setenv("FAKE_REGISTRY", "true")
		img := newImage(types.OwnerTypeUser)
		op := newOperation(models.Pending, models.ImportOp)
		op.ID = types.NewUUID()
		op.TargetID = img.ID
		payload := utils.ImageImportMessage{
			ImageID:       img.ID.String(),
			OperationID:   op.ID.String(),
			InternalFQIN:  "registry.local/custom-project/sample:latest",
			ExternalFQIN:  "external/repo:tag",
			OperationType: "import",
			TraceID:       types.NewUUID().String(),
		}
		raw, err := json.Marshal(payload)
		require.NoError(t, err)
		updates := 0
		quotaCalled := false
		svc := &InternalService{
			quotaClient: &fakeQuotaClient{
				putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error {
					quotaCalled = true
					return nil
				},
			},
			imageRepo: &fakeImageRepo{
				getByIDFn: func(id types.UUID) (*models.Image, error) {
					require.Equal(t, img.ID, id)
					return img, nil
				},
				updateFn:    func(*models.Image) error { return nil },
				setStatusFn: func(types.UUID, models.Status) error { return nil },
			},
			opRepo: &fakeOpRepo{
				getByIDFn: func(string) (*models.ImageOperation, error) {
					opClone := *op
					return &opClone, nil
				},
				updateFn: func(*models.ImageOperation) error {
					updates++
					return nil
				},
			},
		}
		require.NoError(t, svc.HandleOperation(context.Background(), OperationImport, raw))
		require.True(t, quotaCalled)
		require.Greater(t, updates, 0)
	})

	t.Run("share success", func(t *testing.T) {
		t.Setenv("FAKE_REGISTRY", "true")
		origin := newImage(types.OwnerTypeProject)
		newImg := newImage(types.OwnerTypeProject)
		newImg.SourceFrom = origin.ID.String()
		op := newOperation(models.Pending, models.CopyOp)
		op.ID = types.NewUUID()
		op.TargetID = newImg.ID
		payload := utils.ImageShareMessage{
			OriginImageID: origin.ID.String(),
			NewImageID:    newImg.ID.String(),
			OriginFQIN:    "registry.local/custom-project/origin:tag",
			NewFQIN:       "registry.local/custom-project/new:tag",
			OperationID:   op.ID.String(),
			OperationType: "share",
			TraceID:       types.NewUUID().String(),
		}
		raw, err := json.Marshal(payload)
		require.NoError(t, err)
		quotaCalled := false
		statusCalled := false
		updates := 0
		svc := &InternalService{
			quotaClient: &fakeQuotaClient{
				putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error {
					quotaCalled = true
					return nil
				},
			},
			imageRepo: &fakeImageRepo{
				getByIDFn: func(id types.UUID) (*models.Image, error) {
					switch id {
					case origin.ID:
						return origin, nil
					case newImg.ID:
						return newImg, nil
					default:
						return nil, fmt.Errorf("unexpected id %s", id.String())
					}
				},
				setStatusFn: func(id types.UUID, status models.Status) error {
					require.Equal(t, newImg.ID, id)
					require.Equal(t, models.Active, status)
					statusCalled = true
					return nil
				},
			},
			opRepo: &fakeOpRepo{
				getByIDFn: func(string) (*models.ImageOperation, error) {
					opClone := *op
					return &opClone, nil
				},
				updateFn: func(*models.ImageOperation) error {
					updates++
					return nil
				},
			},
		}
		require.NoError(t, svc.HandleOperation(context.Background(), OperationShare, raw))
		require.True(t, statusCalled)
		require.True(t, quotaCalled)
		require.Greater(t, updates, 0)
	})

	t.Run("delete success", func(t *testing.T) {
		t.Setenv("FAKE_REGISTRY", "true")
		img := newImage(types.OwnerTypeOrganization)
		op := newOperation(models.Pending, models.DeleteOp)
		op.ID = types.NewUUID()
		op.TargetID = img.ID
		payload := utils.ImageDeleteMessage{
			ImageID:       img.ID.String(),
			OperationID:   op.ID.String(),
			InternalFQIN:  "registry.local/custom-project/sample:latest",
			OperationType: "delete",
			TraceID:       types.NewUUID().String(),
		}
		raw, err := json.Marshal(payload)
		require.NoError(t, err)
		quotaCalled := false
		statusCalled := false
		updates := 0
		svc := &InternalService{
			quotaClient: &fakeQuotaClient{
				putFn: func(context.Context, *qmpb.StorageQuotaUsageRequest, ...grpc.CallOption) error {
					quotaCalled = true
					return nil
				},
			},
			imageRepo: &fakeImageRepo{
				getByIDFn: func(id types.UUID) (*models.Image, error) {
					require.Equal(t, img.ID, id)
					return img, nil
				},
				setStatusFn: func(id types.UUID, status models.Status) error {
					require.Equal(t, img.ID, id)
					require.Equal(t, models.Deleted, status)
					statusCalled = true
					return nil
				},
			},
			opRepo: &fakeOpRepo{
				getByIDFn: func(string) (*models.ImageOperation, error) {
					opClone := *op
					return &opClone, nil
				},
				updateFn: func(*models.ImageOperation) error {
					updates++
					return nil
				},
			},
		}
		require.NoError(t, svc.HandleOperation(context.Background(), OperationDelete, raw))
		require.True(t, statusCalled)
		require.True(t, quotaCalled)
		require.Greater(t, updates, 0)
	})

	t.Run("save noop", func(t *testing.T) {
		t.Setenv("FAKE_REGISTRY", "true")
		svc := &InternalService{}
		require.NoError(t, svc.HandleOperation(context.Background(), OperationSave, nil))
	})

	t.Run("unsupported operation", func(t *testing.T) {
		t.Setenv("FAKE_REGISTRY", "true")
		svc := &InternalService{}
		require.NoError(t, svc.HandleOperation(context.Background(), OperationType("unknown"), nil))
	})
}

func TestNewInternalService(t *testing.T) {
	quota := &fakeQuotaClient{}
	imageRepo := &fakeImageRepo{}
	opRepo := &fakeOpRepo{}
	svc := NewInternalService(quota, imageRepo, opRepo)
	require.Equal(t, quota, svc.quotaClient)
	require.Equal(t, imageRepo, svc.imageRepo)
	require.Equal(t, opRepo, svc.opRepo)
}
