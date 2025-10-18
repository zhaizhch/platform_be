package retryhandler

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
)

func TestRetry(t *testing.T) {
	_ = GetInstance().Initialize(&framework.ControllerOption{})
	GetInstance().Run(wait.NeverStop)
	wg := sync.WaitGroup{}
	wg.Add(1)
	AddReq(Apply(func() error {
		wg.Add(1)
		zap.S().Errorf("retryableFunc error")
		return fmt.Errorf("connect failed")
	},
		Attempts(3),
		Key("test"),
		RetryIf(func(err error) bool {
			return err != nil
		}),
		OnRetry(func(attempt int, err error) {
			defer wg.Done()
			fmt.Printf("Attempt %d failed: %s\n", attempt, err)
		}),
		AfterFail(func() error {
			defer wg.Done()
			return fmt.Errorf("AfterFail: connect failed")
		}),
		Type(TestRetryType),
	))
	wg.Wait()
}

func TestDefaultRetry(t *testing.T) {
	_ = GetInstance().Initialize(&framework.ControllerOption{})
	GetInstance().Run(wait.NeverStop)
	AddReq(Apply(func() error {
		return fmt.Errorf("connect failed")
	}),
	)
	//nolint:gocritic  // keep commented code for reference
	// time.Sleep(10 * time.Minute)
}

type Calc struct {
	a int
	b int
}

func (c *Calc) Add() int {
	zap.S().Infof("calc add %d + %d, result is : %d", c.a, c.b, c.a+c.b)
	return c.a + c.b
}

type Retry struct {
	c Calc
}

func (r *Retry) GreaterThanTen() error {
	if r.c.Add() < 10 {
		return fmt.Errorf("a add b less than 10, now is %d", r.c.Add())
	}
	return nil
}

func TestStructRetry(t *testing.T) {
	_ = GetInstance().Initialize(&framework.ControllerOption{})
	GetInstance().Run(wait.NeverStop)
	r := Retry{c: Calc{a: 1, b: 2}}
	wg := sync.WaitGroup{}
	wg.Add(1)
	AddReq(Apply(r.GreaterThanTen,
		BeforeExec(func() {
			wg.Add(1)
		}),
		Attempts(3),
		Key("test"),
		RetryIf(func(err error) bool {
			return err != nil
		}),
		OnRetry(func(attempt int, err error) {
			r.c.b *= 2
			r.c.a *= 2
			wg.Done()
		}),
		AfterSucceed(func() {
			wg.Done()
			wg.Done()
		}),
		AfterFail(func() error {
			wg.Done()
			wg.Done()
			return fmt.Errorf("after fail")
		}),
	))
	wg.Wait()
}

func TestIsNotRetryErr(t *testing.T) {
	_ = GetInstance().Initialize(&framework.ControllerOption{})
	GetInstance().Run(wait.NeverStop)
	wg := sync.WaitGroup{}
	wg.Add(1)
	AddReq(Apply(func() error {
		// wg.Add(1)
		zap.S().Errorf("retryableFunc error")
		return fmt.Errorf("connect failed")
	},
		Attempts(3),
		Key("test"),
		RetryIf(func(err error) bool {
			return !strings.Contains(err.Error(), "connect")
		}),
		OnRetry(func(attempt int, err error) {
			defer wg.Done()
			fmt.Printf("Attempt %d failed: %s\n", attempt, err)
		}),
		AfterFail(func() error {
			defer wg.Done()
			return fmt.Errorf("AfterFail: connect failed")
		}),
		Type(TestRetryType),
	))
	wg.Wait()
}
