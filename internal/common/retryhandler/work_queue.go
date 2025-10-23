package retryhandler

import (
	"hash"
	"hash/fnv"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/util"

	"go.uber.org/zap"
	"golang.org/x/time/rate"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/workqueue"
)

var (
	defaultWorkerCount = 8
	// DefaultWorkPeriod is the default work period
	DefaultWorkPeriod = 5 * time.Second
)

var instance *RetryHandler

func init() {
	instance = &RetryHandler{}
	err := framework.RegisterController(instance)
	if err != nil {
		panic(err)
	}
}

// RetryHandler maintain all error retry
type RetryHandler struct {
	queueList   []workqueue.TypedRateLimitingInterface[*Config]
	workerCount int
}

// Name func
func (eh *RetryHandler) Name() string {
	return "retry-handler"
}

var once sync.Once

// DoInitialize initializes the retry handler with the given controller options.
func (eh *RetryHandler) DoInitialize(_ *framework.ControllerOption) {
	eh.workerCount = defaultWorkerCount
	eh.queueList = make([]workqueue.TypedRateLimitingInterface[*Config], eh.workerCount)
	for i := 0; i < eh.workerCount; i++ {
		eh.queueList[i] = workqueue.NewTypedRateLimitingQueue[*Config](workqueue.NewTypedMaxOfRateLimiter[*Config](
			workqueue.NewTypedItemExponentialFailureRateLimiter[*Config](500*time.Millisecond, 1000*time.Second),
			// 10 qps, 100 bucket size.  This is only for retry speed and it only the overall factor (not per item)
			&workqueue.TypedBucketRateLimiter[*Config]{Limiter: rate.NewLimiter(rate.Limit(10), 100)},
		))
	}
}

// Initialize use to initialize controller
func (eh *RetryHandler) Initialize(opt *framework.ControllerOption) error {
	once.Do(func() {
		eh.DoInitialize(opt)
	})

	return nil
}

// Run start the controller
func (eh *RetryHandler) Run(stopCh <-chan struct{}) {
	for i := 0; i < eh.workerCount; i++ {
		go func(num int) {
			wait.Until(
				func() {
					eh.worker(num)
				},
				DefaultWorkPeriod,
				stopCh)
		}(i)
	}

	zap.S().Infof("retryhandler is running.....")
}

func (eh *RetryHandler) worker(i int) {
	zap.S().Infof("worker %d start ...... ", i)

	for eh.processNextReq(i) {
	}
}

func (eh *RetryHandler) processNextReq(count int) bool {
	queue := eh.queueList[count]
	c, shutdown := queue.Get()
	if shutdown {
		zap.S().Errorf("Fail to pop item from queue")
		return false
	}
	defer queue.Done(c)

	c.beforeExec()
	err := c.retryableFunc()
	if err != nil {
		eh.handleRetryError(c, queue, err)
		return true
	}

	c.afterSucceed()
	zap.S().Infof("Success handle retry item %+v(%+v)", c.retryType, c.key)

	// If no error, forget it.
	queue.Forget(c)

	return true
}

func (eh *RetryHandler) handleRetryError(
	c *Config,
	queue workqueue.TypedRateLimitingInterface[*Config],
	err error,
) {
	if !c.retryIf(err) {
		zap.S().Errorf("Fail to handle %+v(%+v), and err isn't retryable. err: %v", c.retryType, c.key, err)
		err = c.afterFail()
		if err != nil {
			zap.S().Errorf("Call back faild for %+v(%+v), err: %v", c.retryType, c.key, err)
		}
		queue.Forget(c)
		return
	}

	zap.S().Errorf("Fail to handle %+v(%+v), err: %v", c.retryType, c.key, err)
	c.onRetry(queue.NumRequeues(c), err)
	if c.attempts <= 0 || queue.NumRequeues(c) < c.attempts-1 {
		zap.S().Infof("Requeue %v(%v), attempt: %v", c.retryType, c.key, queue.NumRequeues(c))
		queue.AddRateLimited(c)
		return
	}

	zap.S().Infof("Beyond max_retry_count for %+v(%+v), start fail callback...", c.retryType, c.key)
	err = c.afterFail()
	if err != nil {
		zap.S().Errorf("Call back faild for %+v(%+v), err: %v", c.retryType, c.key, err)
	}
	queue.Forget(c)
}

func (eh *RetryHandler) getWorkerQueue(key string) workqueue.TypedRateLimitingInterface[*Config] {
	var hashVal hash.Hash32
	var val uint32

	hashVal = fnv.New32()
	_, err := hashVal.Write([]byte(key))
	if err != nil {
		zap.S().Errorf("hashVal.Write %s failed: %w", key, err)
	}

	val = hashVal.Sum32()

	queueCount := util.SafeIntToUint32(len(eh.queueList))
	queue := eh.queueList[val%queueCount]

	return queue
}

// AddReq func
func AddReq(c *Config) {
	instance.getWorkerQueue(c.key).Add(c)
}

// RemoveReq func - remove the request and do not retry anymore
func RemoveReq(c *Config) {
	instance.getWorkerQueue(c.key).Done(c)
}

// GetInstance func, just for testing
func GetInstance() *RetryHandler {
	return instance
}
