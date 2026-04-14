package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/imageworker/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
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
	os.Exit(m.Run())
}

func initTestConfig() {
	cfg := config.GetConfig()
	*cfg = config.Configuration{}
	cfg.Image.Common.Quota.QuotaManagerEndpoint = "quota-endpoint"
	cfg.Image.Worker.FailoverScanInterval = 50 * time.Millisecond
	cfg.Image.Worker.PendingOperationAutoStartAfter = 75 * time.Millisecond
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

func withServiceFactories(
	t testing.TB,
	img func(*gorm.DB) (repositories.ImageRepository, error),
	op func(*gorm.DB) (repositories.OperationRepository, error),
	quota func(string) (clients.QuotaClient, error),
	internal func(clients.QuotaClient, repositories.ImageRepository, repositories.OperationRepository) workerInternalService,
	fn func(),
) {
	t.Helper()
	originalImg := imageRepoFactory
	originalOp := operationRepoFactory
	originalQuota := quotaClientFactory
	originalInternal := internalServiceFactory
	if img != nil {
		imageRepoFactory = img
	}
	if op != nil {
		operationRepoFactory = op
	}
	if quota != nil {
		quotaClientFactory = quota
	}
	if internal != nil {
		internalServiceFactory = internal
	}
	defer func() {
		imageRepoFactory = originalImg
		operationRepoFactory = originalOp
		quotaClientFactory = originalQuota
		internalServiceFactory = originalInternal
	}()
	fn()
}

func initServiceQueue(svc *Service, limit int) {
	if limit <= 0 {
		limit = 1
	}
	if svc.stopCh == nil {
		svc.stopCh = make(chan struct{})
	}
	svc.maxParallelTasks = limit
	svc.taskQueue = make(chan *queuedOperation, limit*2)
	svc.semaphore = make(chan struct{}, limit)
	svc.queuedOperations = make(map[string]struct{})
	svc.runningOperations = make(map[string]struct{})
	svc.waiters = make(map[string][]chan error)
}

func startSchedulerForTest(t testing.TB, svc *Service) func() {
	t.Helper()
	done := make(chan struct{})
	go func() {
		svc.startOperationScheduler()
		close(done)
	}()
	return func() {
		t.Helper()
		select {
		case <-svc.stopCh:
		default:
			close(svc.stopCh)
		}
		require.Eventually(t, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, time.Second, 10*time.Millisecond)
	}
}

type stubInternalService struct {
	pendingCalls   int32
	runningCalls   int32
	handleCount    int32
	handleErr      error
	pendingErr     error
	runningErr     error
	panicOnHandle  bool
	panicOnPending bool
	panicOnRunning bool
	pendingHandler func(internalservice.OperationHandler) error

	mu          sync.Mutex
	lastHandler internalservice.OperationHandler
	lastPayload []byte
	lastOpType  internalservice.OperationType
}

func (s *stubInternalService) RecoverPendingOperations(_ time.Duration, handler internalservice.OperationHandler) error {
	atomic.AddInt32(&s.pendingCalls, 1)
	if s.panicOnPending {
		panic("pending panic")
	}
	s.mu.Lock()
	s.lastHandler = handler
	s.mu.Unlock()
	if s.pendingHandler != nil {
		return s.pendingHandler(handler)
	}
	if s.pendingErr != nil {
		return s.pendingErr
	}
	return nil
}

func (s *stubInternalService) RecoverRunningOperations(internalservice.OperationHandler) error {
	atomic.AddInt32(&s.runningCalls, 1)
	if s.panicOnRunning {
		panic("running panic")
	}
	if s.runningErr != nil {
		return s.runningErr
	}
	return nil
}

func (s *stubInternalService) HandleOperation(_ context.Context, opType internalservice.OperationType, payload []byte) error {
	if s.panicOnHandle {
		panic("handle panic")
	}
	atomic.AddInt32(&s.handleCount, 1)
	s.mu.Lock()
	s.lastOpType = opType
	s.lastPayload = append([]byte(nil), payload...)
	s.mu.Unlock()
	if s.handleErr != nil {
		return s.handleErr
	}
	return nil
}

type stubMQ struct {
	publishFn      func(string, string, []byte, map[string]interface{}) error
	consumeFn      func(string, mq.MessageHandler, ...*mq.ConsumptionOptions) error
	consumeTopicFn func(string, string, mq.MessageHandler, ...*mq.ConsumptionOptions) error
	closeFn        func() error
	reconnectFn    func() error
	isClosedFn     func() bool
	cancelFn       func(string) error
	bindFn         func(string, string) error
	closeCalls     int32
}

func (s *stubMQ) Publish(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	if s.publishFn != nil {
		return s.publishFn(exchange, routingKey, message, headers)
	}
	return nil
}

func (s *stubMQ) PublishConfirmed(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	return s.Publish(exchange, routingKey, message, headers)
}

func (s *stubMQ) Consume(queueName string, handler mq.MessageHandler, options ...*mq.ConsumptionOptions) error {
	if s.consumeFn != nil {
		return s.consumeFn(queueName, handler, options...)
	}
	return nil
}

func (s *stubMQ) ConsumeTopic(queueName, routingKey string, handler mq.MessageHandler, options ...*mq.ConsumptionOptions) error {
	if s.consumeTopicFn != nil {
		return s.consumeTopicFn(queueName, routingKey, handler, options...)
	}
	return nil
}

func (s *stubMQ) Close() error {
	atomic.AddInt32(&s.closeCalls, 1)
	if s.closeFn != nil {
		return s.closeFn()
	}
	return nil
}

func (s *stubMQ) Reconnect() error {
	if s.reconnectFn != nil {
		return s.reconnectFn()
	}
	return nil
}

func (s *stubMQ) IsClosed() bool {
	if s.isClosedFn != nil {
		return s.isClosedFn()
	}
	return false
}

func (s *stubMQ) Cancel(consumerTag string) error {
	if s.cancelFn != nil {
		return s.cancelFn(consumerTag)
	}
	return nil
}

func (s *stubMQ) BindQueue(queueName, routingKey string) error {
	if s.bindFn != nil {
		return s.bindFn(queueName, routingKey)
	}
	return nil
}

var _ mq.PlatformMQ = (*stubMQ)(nil)

type stubQuotaClient struct {
	closeErr error
	closed   int32
}

func (s *stubQuotaClient) PutStorageQuotaUsage(
	context.Context,
	*qmpb.StorageQuotaUsageRequest,
	...grpc.CallOption,
) (*qmpb.StorageQuotaResponse, error) {
	return &qmpb.StorageQuotaResponse{}, nil
}

func (s *stubQuotaClient) Close() error {
	atomic.AddInt32(&s.closed, 1)
	return s.closeErr
}

type noopImageRepo struct{}

func (noopImageRepo) Begin() *gorm.DB                           { return nil }
func (noopImageRepo) Create(*models.Image) error                { return nil }
func (noopImageRepo) Update(*models.Image) error                { return nil }
func (noopImageRepo) SoftDelete(types.UUID) error               { return nil }
func (noopImageRepo) GetByID(types.UUID) (*models.Image, error) { return nil, nil }
func (noopImageRepo) List(*repositories.ImageFilter, int, int) ([]*models.Image, int, error) {
	return nil, 0, nil
}

func (noopImageRepo) AggregateStatistics(*repositories.ImageFilter) (*repositories.ImageStatistics, error) {
	return &repositories.ImageStatistics{}, nil
}
func (noopImageRepo) ExistsByFQIN(string) (bool, error)                           { return false, nil }
func (noopImageRepo) SetStatus(types.UUID, models.Status) error                   { return nil }
func (noopImageRepo) UpsertLabelsForImage(types.UUID, []*models.ImageLabel) error { return nil }
func (noopImageRepo) GetLabelsForImage(types.UUID) ([]*models.ImageLabel, error)  { return nil, nil }
func (noopImageRepo) DeleteLabelsForImage(types.UUID) error                       { return nil }

type noopOpRepo struct{}

func (noopOpRepo) Create(*models.ImageOperation) error            { return nil }
func (noopOpRepo) Update(*models.ImageOperation) error            { return nil }
func (noopOpRepo) GetByID(string) (*models.ImageOperation, error) { return nil, nil }
func (noopOpRepo) SetStatus(string, models.OpStatus) error        { return nil }
func (noopOpRepo) ListByStatusBefore(models.OpStatus, time.Time) ([]*models.ImageOperation, error) {
	return nil, nil
}

func TestValidateNewServiceInputs(t *testing.T) {
	t.Run("nil db", func(t *testing.T) {
		require.False(t, validateNewServiceInputs(nil, &stubMQ{}))
	})

	t.Run("nil mq", func(t *testing.T) {
		require.False(t, validateNewServiceInputs(&gorm.DB{}, nil))
	})

	t.Run("valid", func(t *testing.T) {
		require.True(t, validateNewServiceInputs(&gorm.DB{}, &stubMQ{}))
	})
}

func TestLoadImageWorkerConfig(t *testing.T) {
	cfg := config.GetConfig()
	require.NotNil(t, cfg)

	withTemporaryConfigPointer(t, nil, func() {
		value, err := loadImageWorkerConfig()
		require.Error(t, err)
		require.Nil(t, value)
	})
}

func TestResolveQuotaEndpoint(t *testing.T) {
	cfg := &config.Configuration{}
	cfg.Image.Common.Quota.QuotaManagerEndpoint = "default-endpoint"

	endpoint, err := resolveQuotaEndpoint(cfg, "")
	require.NoError(t, err)
	require.Equal(t, "default-endpoint", endpoint)

	endpoint, err = resolveQuotaEndpoint(cfg, "override-endpoint")
	require.NoError(t, err)
	require.Equal(t, "override-endpoint", endpoint)

	cfg.Image.Common.Quota.QuotaManagerEndpoint = ""
	_, err = resolveQuotaEndpoint(cfg, "")
	require.Error(t, err)
}

func TestResolveWorkerIntervals(t *testing.T) {
	cfg := &config.Configuration{}

	failover, pending, taskLimit := resolveWorkerIntervals(cfg)
	require.Equal(t, time.Minute, failover)
	require.Equal(t, 2*time.Minute, pending)
	require.Equal(t, defaultMaxParallelTasks, taskLimit)

	cfg.Image.Worker.FailoverScanInterval = 10 * time.Second
	cfg.Image.Worker.PendingOperationAutoStartAfter = 15 * time.Second

	failover, pending, taskLimit = resolveWorkerIntervals(cfg)
	require.Equal(t, 10*time.Second, failover)
	require.Equal(t, 15*time.Second, pending)
	require.Equal(t, 20, taskLimit)
}

func TestNewWorkerRepositories(t *testing.T) {
	withServiceFactories(
		t,
		func(*gorm.DB) (repositories.ImageRepository, error) { return &noopImageRepo{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return &noopOpRepo{}, nil },
		nil,
		nil,
		func() {
			img, op, err := newWorkerRepositories(&gorm.DB{})
			require.NoError(t, err)
			require.NotNil(t, img)
			require.NotNil(t, op)
		},
	)

	withServiceFactories(
		t,
		func(*gorm.DB) (repositories.ImageRepository, error) { return nil, errors.New("img") },
		nil,
		nil,
		nil,
		func() {
			_, _, err := newWorkerRepositories(&gorm.DB{})
			require.Error(t, err)
		},
	)

	withServiceFactories(
		t,
		func(*gorm.DB) (repositories.ImageRepository, error) { return &noopImageRepo{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return nil, errors.New("op") },
		nil,
		nil,
		func() {
			_, _, err := newWorkerRepositories(&gorm.DB{})
			require.Error(t, err)
		},
	)
}

func TestInternalServiceFactoryDefault(t *testing.T) {
	svc := internalServiceFactory(&stubQuotaClient{}, &noopImageRepo{}, &noopOpRepo{})
	require.NotNil(t, svc)
}

func TestNewServiceFailures(t *testing.T) {
	initTestConfig()

	t.Run("nil db", func(t *testing.T) {
		svc := NewService(nil, &stubMQ{}, "endpoint")
		require.Nil(t, svc)
	})

	t.Run("nil mq", func(t *testing.T) {
		svc := NewService(&gorm.DB{}, nil, "endpoint")
		require.Nil(t, svc)
	})

	t.Run("config missing", func(t *testing.T) {
		withTemporaryConfigPointer(t, nil, func() {
			svc := NewService(&gorm.DB{}, &stubMQ{}, "endpoint")
			require.Nil(t, svc)
		})
	})

	t.Run("quota endpoint empty", func(t *testing.T) {
		cfg := config.GetConfig()
		saved := cfg.Image.Common.Quota.QuotaManagerEndpoint
		cfg.Image.Common.Quota.QuotaManagerEndpoint = ""
		defer func() { cfg.Image.Common.Quota.QuotaManagerEndpoint = saved }()

		svc := NewService(&gorm.DB{}, &stubMQ{}, "")
		require.Nil(t, svc)
	})

	t.Run("image repo error", func(t *testing.T) {
		withServiceFactories(
			t,
			func(*gorm.DB) (repositories.ImageRepository, error) { return nil, errors.New("img") },
			nil,
			nil,
			nil,
			func() {
				svc := NewService(&gorm.DB{}, &stubMQ{}, "endpoint")
				require.Nil(t, svc)
			},
		)
	})

	t.Run("operation repo error", func(t *testing.T) {
		withServiceFactories(
			t,
			func(*gorm.DB) (repositories.ImageRepository, error) { return &noopImageRepo{}, nil },
			func(*gorm.DB) (repositories.OperationRepository, error) { return nil, errors.New("op") },
			nil,
			nil,
			func() {
				svc := NewService(&gorm.DB{}, &stubMQ{}, "endpoint")
				require.Nil(t, svc)
			},
		)
	})

	t.Run("quota client error", func(t *testing.T) {
		withServiceFactories(
			t,
			func(*gorm.DB) (repositories.ImageRepository, error) { return &noopImageRepo{}, nil },
			func(*gorm.DB) (repositories.OperationRepository, error) { return &noopOpRepo{}, nil },
			func(string) (clients.QuotaClient, error) { return nil, errors.New("quota") },
			nil,
			func() {
				svc := NewService(&gorm.DB{}, &stubMQ{}, "endpoint")
				require.Nil(t, svc)
			},
		)
	})
}

func TestNewServiceSuccess(t *testing.T) {
	initTestConfig()
	cfg := config.GetConfig()
	cfg.Image.Worker.FailoverScanInterval = time.Millisecond
	cfg.Image.Worker.PendingOperationAutoStartAfter = time.Millisecond

	var consumeCalls int32
	mq := &stubMQ{
		consumeFn: func(_ string, handler mq.MessageHandler, _ ...*mq.ConsumptionOptions) error {
			atomic.AddInt32(&consumeCalls, 1)
			return handler([]byte(`{"operation_type":"import","operation_id":"id","trace_id":"trace"}`), nil)
		},
	}

	internal := &stubInternalService{}
	quota := &stubQuotaClient{}
	var factoryCalls int32
	var receivedEndpoint string

	withServiceFactories(
		t,
		func(*gorm.DB) (repositories.ImageRepository, error) { return &noopImageRepo{}, nil },
		func(*gorm.DB) (repositories.OperationRepository, error) { return &noopOpRepo{}, nil },
		func(endpoint string) (clients.QuotaClient, error) {
			receivedEndpoint = endpoint
			return quota, nil
		},
		func(clients.QuotaClient, repositories.ImageRepository, repositories.OperationRepository) workerInternalService {
			atomic.AddInt32(&factoryCalls, 1)
			return internal
		},
		func() {
			svc := NewService(&gorm.DB{}, mq, "override-endpoint")
			require.NotNil(t, svc)
			require.Eventually(t, func() bool { return atomic.LoadInt32(&consumeCalls) > 0 }, time.Second, 10*time.Millisecond)
			require.Equal(t, "override-endpoint", receivedEndpoint)
			require.NoError(t, svc.Close())
		},
	)

	require.Equal(t, int32(1), atomic.LoadInt32(&factoryCalls))
	require.Equal(t, int32(1), atomic.LoadInt32(&quota.closed))
	require.GreaterOrEqual(t, atomic.LoadInt32(&internal.pendingCalls), int32(1))
	require.Equal(t, int32(1), atomic.LoadInt32(&internal.runningCalls))
}

func TestStartMessageQueueDaemon(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		internal := &stubInternalService{}
		var consumeCalls int32
		mq := &stubMQ{
			consumeFn: func(_ string, handler mq.MessageHandler, opts ...*mq.ConsumptionOptions) error {
				require.Len(t, opts, 1)
				require.Equal(t, mq.ParallelMode, opts[0].Mode)
				require.Equal(t, 2, opts[0].Concurrency)
				require.GreaterOrEqual(t, opts[0].PrefetchCount, 2)
				atomic.AddInt32(&consumeCalls, 1)
				return handler([]byte(`{"operation_type":"import","operation_id":"`+types.NewUUID().String()+`","trace_id":"trace"}`), nil)
			},
		}
		svc := &Service{
			internalService: internal,
			mqClient:        mq,
		}
		initServiceQueue(svc, 2)
		cleanup := startSchedulerForTest(t, svc)

		done := make(chan struct{})
		go func() {
			svc.startMessageQueueDaemon()
			close(done)
		}()

		require.Eventually(t, func() bool { return atomic.LoadInt32(&consumeCalls) > 0 }, time.Second, 10*time.Millisecond)
		require.Eventually(t, func() bool { return atomic.LoadInt32(&internal.handleCount) > 0 }, time.Second, 10*time.Millisecond)

		cleanup()
		require.Eventually(t, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("consume error", func(t *testing.T) {
		var attempts int32
		mq := &stubMQ{
			consumeFn: func(_ string, _ mq.MessageHandler, opts ...*mq.ConsumptionOptions) error {
				require.Len(t, opts, 1)
				require.Equal(t, mq.ParallelMode, opts[0].Mode)
				require.Equal(t, defaultMaxParallelTasks, opts[0].Concurrency)
				require.GreaterOrEqual(t, opts[0].PrefetchCount, opts[0].Concurrency)
				atomic.AddInt32(&attempts, 1)
				return errors.New("consume")
			},
		}
		svc := &Service{
			internalService: &stubInternalService{},
			mqClient:        mq,
			stopCh:          make(chan struct{}),
		}

		originalBackoff := mqRetryBackoff
		mqRetryBackoff = 5 * time.Millisecond
		defer func() { mqRetryBackoff = originalBackoff }()

		done := make(chan struct{})
		go func() {
			svc.startMessageQueueDaemon()
			close(done)
		}()

		require.Eventually(t, func() bool { return atomic.LoadInt32(&attempts) >= 2 }, time.Second, 10*time.Millisecond)
		close(svc.stopCh)
		require.Eventually(t, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("stop signal before consume", func(t *testing.T) {
		svc := &Service{
			internalService: &stubInternalService{},
			mqClient: &stubMQ{
				consumeFn: func(string, mq.MessageHandler, ...*mq.ConsumptionOptions) error {
					t.Fatalf("consume should not be called when stopCh is closed")
					return nil
				},
			},
			stopCh: make(chan struct{}),
		}
		close(svc.stopCh)
		require.NotPanics(t, func() { svc.startMessageQueueDaemon() })
	})

	t.Run("handler panic recovered", func(t *testing.T) {
		internal := &stubInternalService{panicOnHandle: true}
		mq := &stubMQ{
			consumeFn: func(_ string, handler mq.MessageHandler, opts ...*mq.ConsumptionOptions) error {
				require.Len(t, opts, 1)
				require.Equal(t, mq.ParallelMode, opts[0].Mode)
				require.Equal(t, 1, opts[0].Concurrency)
				return handler([]byte(`{"operation_type":"import","operation_id":"`+types.NewUUID().String()+`","trace_id":"trace"}`), nil)
			},
		}
		svc := &Service{
			internalService: internal,
			mqClient:        mq,
		}
		initServiceQueue(svc, 1)
		cleanup := startSchedulerForTest(t, svc)

		done := make(chan struct{})
		go func() {
			svc.startMessageQueueDaemon()
			close(done)
		}()

		time.Sleep(10 * time.Millisecond)
		cleanup()
		require.Eventually(t, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("consume panic recovered", func(t *testing.T) {
		svc := &Service{
			internalService: &stubInternalService{},
			mqClient: &stubMQ{
				consumeFn: func(_ string, _ mq.MessageHandler, opts ...*mq.ConsumptionOptions) error {
					require.Len(t, opts, 1)
					require.Equal(t, mq.ParallelMode, opts[0].Mode)
					require.Equal(t, defaultMaxParallelTasks, opts[0].Concurrency)
					panic("boom")
				},
			},
			stopCh: make(chan struct{}),
		}
		require.NotPanics(t, func() { svc.startMessageQueueDaemon() })
	})
}

func TestBuildMQConsumptionOptions(t *testing.T) {
	svc := &Service{}
	options := svc.buildMQConsumptionOptions()
	require.Equal(t, mq.ParallelMode, options.Mode)
	require.Equal(t, defaultMaxParallelTasks, options.Concurrency)
	require.GreaterOrEqual(t, options.PrefetchCount, options.Concurrency)

	svc.maxParallelTasks = 5
	options = svc.buildMQConsumptionOptions()
	require.Equal(t, 5, options.Concurrency)
	require.GreaterOrEqual(t, options.PrefetchCount, 5)
}

func TestStartFailoverDaemon(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		internal := &stubInternalService{}
		svc := &Service{
			internalService:          internal,
			stopCh:                   make(chan struct{}),
			failoverInterval:         10 * time.Millisecond,
			pendingAutoStartInterval: 5 * time.Millisecond,
		}
		done := make(chan struct{})
		go func() {
			svc.startFailoverDaemon()
			close(done)
		}()

		require.Eventually(t, func() bool { return atomic.LoadInt32(&internal.pendingCalls) >= 2 }, time.Second, 10*time.Millisecond)
		close(svc.stopCh)
		require.Eventually(t, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("panic recovered", func(t *testing.T) {
		internal := &stubInternalService{panicOnPending: true}
		svc := &Service{
			internalService:  internal,
			stopCh:           make(chan struct{}),
			failoverInterval: 5 * time.Millisecond,
		}
		done := make(chan struct{})
		go func() {
			svc.startFailoverDaemon()
			close(done)
		}()

		require.Eventually(t, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("zero interval uses default", func(t *testing.T) {
		internal := &stubInternalService{}
		svc := &Service{
			internalService:  internal,
			stopCh:           make(chan struct{}),
			failoverInterval: 0,
		}
		done := make(chan struct{})
		go func() {
			svc.startFailoverDaemon()
			close(done)
		}()

		time.Sleep(5 * time.Millisecond)
		close(svc.stopCh)
		require.Eventually(t, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("initial and tick error", func(t *testing.T) {
		internal := &stubInternalService{pendingErr: errors.New("pending")}
		svc := &Service{
			internalService:  internal,
			stopCh:           make(chan struct{}),
			failoverInterval: 5 * time.Millisecond,
		}
		done := make(chan struct{})
		go func() {
			svc.startFailoverDaemon()
			close(done)
		}()

		require.Eventually(t, func() bool { return atomic.LoadInt32(&internal.pendingCalls) >= 2 }, time.Second, 10*time.Millisecond)
		close(svc.stopCh)
		require.Eventually(t, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, time.Second, 10*time.Millisecond)
	})
}

func TestRecoverPendingOperations(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		internal := &stubInternalService{
			pendingHandler: func(handler internalservice.OperationHandler) error {
				return handler([]byte(`{"operation_type":"share","operation_id":"` + types.NewUUID().String() + `","trace_id":"trace"}`))
			},
		}
		svc := &Service{
			internalService:          internal,
			pendingAutoStartInterval: 5 * time.Millisecond,
		}
		initServiceQueue(svc, 1)
		cleanup := startSchedulerForTest(t, svc)

		require.NoError(t, svc.recoverPendingOperations())
		require.Eventually(t, func() bool { return atomic.LoadInt32(&internal.handleCount) == 1 }, time.Second, 10*time.Millisecond)

		cleanup()
	})

	t.Run("failure", func(t *testing.T) {
		internal := &stubInternalService{pendingErr: errors.New("pending")}
		svc := &Service{internalService: internal}
		require.Error(t, svc.recoverPendingOperations())
	})
}

func TestRunStartupFailover(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		internal := &stubInternalService{}
		svc := &Service{internalService: internal}
		require.NotPanics(t, func() { svc.runStartupFailover() })
		require.Equal(t, int32(1), atomic.LoadInt32(&internal.runningCalls))
	})

	t.Run("failure", func(t *testing.T) {
		internal := &stubInternalService{runningErr: errors.New("run")}
		svc := &Service{internalService: internal}
		require.NotPanics(t, func() { svc.runStartupFailover() })
	})

	t.Run("panic recovered", func(t *testing.T) {
		internal := &stubInternalService{panicOnRunning: true}
		svc := &Service{internalService: internal}
		require.NotPanics(t, func() { svc.runStartupFailover() })
	})
}

func TestProcessMessage(t *testing.T) {
	t.Run("invalid json", func(t *testing.T) {
		svc := &Service{internalService: &stubInternalService{}}
		require.Error(t, svc.processMessage([]byte("not-json")))
	})

	t.Run("import", func(t *testing.T) {
		internal := &stubInternalService{}
		svc := &Service{internalService: internal}
		payload := map[string]string{
			"operation_type": "import",
			"operation_id":   types.NewUUID().String(),
			"trace_id":       types.NewUUID().String(),
		}
		raw, _ := json.Marshal(payload)
		require.NoError(t, svc.processMessage(raw))
		internal.mu.Lock()
		require.Equal(t, internalservice.OperationImport, internal.lastOpType)
		internal.mu.Unlock()
	})

	t.Run("share", func(t *testing.T) {
		internal := &stubInternalService{}
		svc := &Service{internalService: internal}
		payload := map[string]string{
			"operation_type": "share",
			"operation_id":   types.NewUUID().String(),
		}
		raw, _ := json.Marshal(payload)
		require.NoError(t, svc.processMessage(raw))
		internal.mu.Lock()
		require.Equal(t, internalservice.OperationShare, internal.lastOpType)
		internal.mu.Unlock()
	})

	t.Run("delete error", func(t *testing.T) {
		internal := &stubInternalService{handleErr: errors.New("delete")}
		svc := &Service{internalService: internal}
		raw := []byte(`{"operation_type":"delete","operation_id":"` + types.NewUUID().String() + `"}`)
		require.Error(t, svc.processMessage(raw))
	})

	t.Run("delete success", func(t *testing.T) {
		internal := &stubInternalService{}
		svc := &Service{internalService: internal}
		raw := []byte(`{"operation_type":"delete","operation_id":"` + types.NewUUID().String() + `"}`)
		require.NoError(t, svc.processMessage(raw))
		internal.mu.Lock()
		require.Equal(t, internalservice.OperationDelete, internal.lastOpType)
		internal.mu.Unlock()
	})

	t.Run("import error", func(t *testing.T) {
		internal := &stubInternalService{handleErr: errors.New("import")}
		svc := &Service{internalService: internal}
		payload := map[string]string{
			"operation_type": "import",
			"operation_id":   types.NewUUID().String(),
			"trace_id":       types.NewUUID().String(),
		}
		raw, _ := json.Marshal(payload)
		require.Error(t, svc.processMessage(raw))
	})

	t.Run("share error", func(t *testing.T) {
		internal := &stubInternalService{handleErr: errors.New("share")}
		svc := &Service{internalService: internal}
		raw := []byte(`{"operation_type":"share","operation_id":"` + types.NewUUID().String() + `"}`)
		require.Error(t, svc.processMessage(raw))
	})

	t.Run("unknown", func(t *testing.T) {
		internal := &stubInternalService{}
		svc := &Service{internalService: internal}
		raw := []byte(`{"operation_type":"noop","operation_id":"` + types.NewUUID().String() + `"}`)
		require.NoError(t, svc.processMessage(raw))
		require.Equal(t, int32(0), atomic.LoadInt32(&internal.handleCount))
	})
}

func TestParseOperationEnvelope(t *testing.T) {
	t.Run("valid payload", func(t *testing.T) {
		id := types.NewUUID().String()
		payload := []byte(`{"operation_type":"IMPORT","operation_id":"` + id + `","trace_id":"trace"}`)
		envelope, err := parseOperationEnvelope(payload)
		require.NoError(t, err)
		require.Equal(t, "import", envelope.OperationType)
		require.Equal(t, id, envelope.OperationID)
		require.Equal(t, "trace", envelope.TraceID)
	})

	t.Run("missing type", func(t *testing.T) {
		_, err := parseOperationEnvelope([]byte(`{"operation_id":"id"}`))
		require.Error(t, err)
	})

	t.Run("missing id", func(t *testing.T) {
		_, err := parseOperationEnvelope([]byte(`{"operation_type":"import"}`))
		require.Error(t, err)
	})
}

func TestClose(t *testing.T) {
	quota := &stubQuotaClient{closeErr: errors.New("quota")}
	mq := &stubMQ{closeFn: func() error { return errors.New("mq") }}
	svc := &Service{
		quotaClient: quota,
		mqClient:    mq,
		stopCh:      make(chan struct{}),
	}
	svc.wg.Add(1)
	go func() {
		defer svc.wg.Done()
		<-svc.stopCh
	}()

	require.NoError(t, svc.Close())
	select {
	case <-svc.stopCh:
	default:
		t.Fatalf("stop channel not closed")
	}
	require.Equal(t, int32(1), atomic.LoadInt32(&quota.closed))
	require.Equal(t, int32(1), atomic.LoadInt32(&mq.closeCalls))
}

func TestAttachCollectName(t *testing.T) {
	svc := &Service{}
	srv := grpc.NewServer()
	require.NotPanics(t, func() { svc.AttachToServer(srv) })
	require.Empty(t, svc.CollectMetrics())
	require.Equal(t, "ImageWorkerService", svc.ServiceName())
}

func TestSpawn(t *testing.T) {
	svc := &Service{}
	var called int32
	svc.spawn("test", func() {
		atomic.AddInt32(&called, 1)
	})
	svc.wg.Wait()
	require.Equal(t, int32(1), called)
}
