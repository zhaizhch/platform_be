package controller

import (
	"hash"
	"hash/fnv"
	"time"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/workqueue"
)

type (
	// WorkQueueManager manages work queues
	WorkQueueManager[T comparable] struct {
		keyF    func(item T) string
		handleF func(ctx *WorkContext[T], item T)

		workerNum uint32
		// queue that need to sync up
		queueList []workqueue.TypedRateLimitingInterface[T]
	}
	// WorkContext defines the context for handling work item
	WorkContext[T comparable] struct {
		Queue workqueue.TypedRateLimitingInterface[T]
	}
)

// NewWorkQueueManager 创建一个WorkQueueManager
func NewWorkQueueManager[T comparable](
	workerNum uint32,
	keyF func(item T) string,
	handleF func(ctx *WorkContext[T], item T),
) *WorkQueueManager[T] {
	w := &WorkQueueManager[T]{
		workerNum: workerNum,
		keyF:      keyF,
		handleF:   handleF,
	}
	w.queueList = make([]workqueue.TypedRateLimitingInterface[T], workerNum)
	var i uint32
	for i = 0; i < workerNum; i++ {
		w.queueList[i] = workqueue.NewTypedRateLimitingQueue[T](
			workqueue.DefaultTypedControllerRateLimiter[T](),
		)
	}

	return w
}

// Handle handles a work item
func (w *WorkQueueManager[T]) Handle(item T) {
	key := w.keyF(item)
	queue := w.getWorkerQueue(key)
	queue.Add(item)
}

// Run start the queues
func (w *WorkQueueManager[T]) Run(stopCh <-chan struct{}) {
	var i uint32
	for i = 0; i < w.workerNum; i++ {
		go func(num uint32) {
			wait.Until(
				func() {
					w.worker(num)
				},
				time.Second,
				stopCh)
		}(i)
	}
}

func (w *WorkQueueManager[T]) getWorkerQueue(key string) workqueue.TypedRateLimitingInterface[T] {
	var hashVal hash.Hash32
	var val uint32

	hashVal = fnv.New32()
	_, err := hashVal.Write([]byte(key))
	if err != nil {
		zap.S().Errorf("hashVal.Write %s failed: %v", key, err)
	}

	val = hashVal.Sum32()

	queue := w.queueList[val%w.workerNum]

	return queue
}

func (w *WorkQueueManager[T]) worker(i uint32) {
	zap.S().Infof("worker %d start ...... ", i)

	for w.processNextReq(i) {
	}
}

func (w *WorkQueueManager[T]) processNextReq(count uint32) bool {
	queue := w.queueList[count]
	item, shutdown := queue.Get()
	if shutdown {
		zap.S().Errorf("Fail to pop item from queue")
		return false
	}

	defer queue.Done(item)

	zap.S().Infof("Try to handle item %s", item)

	w.handleF(&WorkContext[T]{Queue: queue}, item)

	// If no error, forget it.
	queue.Forget(item)
	return true
}
