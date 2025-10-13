package mlock

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLock(t *testing.T) {
	lockKey := "test:lock"
	l1, locked1 := NewLock(lockKey, time.Second*5).Lock()
	if !locked1 {
		t.Fatal("lock fail")
	}

	l2, locked2 := NewLock(lockKey, time.Second*5).Lock()
	if locked2 {
		l2.Unlock()
		t.Fatal("two key lock success")
	}
	l1.Unlock()

	var lockNum int64
	var wg sync.WaitGroup
	wg.Add(10)

	for i := 0; i < 10; i++ {
		go func() {
			_, locked1 := NewLock(lockKey, time.Second*20).Lock()
			if locked1 {
				atomic.AddInt64(&lockNum, 1)
			}
			wg.Done()
		}()
	}
	wg.Wait()

	if lockNum > 1 {
		t.Fatalf("%d key lock success", lockNum)
	}
	if lockNum == 0 {
		t.Fatal("lock fail")
	}
}
