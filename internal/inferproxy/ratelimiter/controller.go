// Package ratelimiter goroutines
package ratelimiter

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/cache"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/common"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// Controller control ratelimiter keeper
type Controller struct {
	RedisClient     *redis.Client
	EnableRateLimit bool
	RPM, TPM        int
	Cache           cache.Cache
}

const (
	// UserRateLimiterQueue redis ratelimiter queue key
	UserRateLimiterQueue = "inferproxy:ratelimiter:user:queue"
	// RedisReloadTagKey the key whether redis reload or not
	RedisReloadTagKey = "inferproxy:ratelimiter:user:reload"
	// RedisReloadTagValue the value whether redis reload or not
	RedisReloadTagValue = "ready"
)

var controller *Controller

// init 初始化限流controller，用户请求来时异步设置用户的限流阀值
func init() {
	controller = &Controller{}
	if err := framework.RegisterController(controller); err != nil {
		zap.S().Panicw("failed to register rate limiter controller", zap.Error(err))
	}
}

// Name is controller name
func (t *Controller) Name() string {
	return "rate-limiter-controller"
}

// Initialize use to setup controller
func (t *Controller) Initialize(_ *framework.ControllerOption) error {
	zap.S().Infof("%s initializing...", t.Name())
	c, err := cache.Get()
	if err != nil {
		return err
	}

	controller.Cache = c

	rpmStr := env.GetEnvOrDefault("RATE_LIMITER_RPM", "100")
	tpmStr := env.GetEnvOrDefault("RATE_LIMITER_TPM", "100")
	enableStr := env.GetEnvOrDefault("RATE_LIMITER_ENABLE", "false")

	if controller.RPM, err = strconv.Atoi(rpmStr); err != nil {
		return fmt.Errorf("invalid rate limiter rpm: %s", rpmStr)
	}

	if controller.TPM, err = strconv.Atoi(tpmStr); err != nil {
		return fmt.Errorf("invalid rate limiter tpm: %s", tpmStr)
	}

	if controller.EnableRateLimit, err = strconv.ParseBool(enableStr); err != nil {
		return fmt.Errorf("invalid rate limiter enable: %s", enableStr)
	}

	if controller.EnableRateLimit {
		controller.RedisClient = common.GetRedisClient()
	}

	return nil
}

// Run start the controller
func (t *Controller) Run(stopCh <-chan struct{}) {
	if !t.EnableRateLimit {
		zap.S().Infof("Rate limiter controller is disabled")
		return
	}

	zap.S().Infof("%s starting...", t.Name())
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		<-stopCh
		cancel()
		if err := t.RedisClient.Close(); err != nil {
			zap.S().Errorf("failed to close redis:%s", err.Error())
		}
	}()

	wg := &sync.WaitGroup{}
	wg.Add(2)
	go func() {
		t.setUserRateLimiterKeeper(ctx)
		wg.Done()
	}()
	go func() {
		t.reloadUserRateLimiterKeeper(ctx)
		wg.Done()
	}()
	wg.Wait()
	zap.S().Infof("%s done", t.Name())
}

func genKey(s string) string {
	return fmt.Sprintf("aibrix-users/%s", s)
}

func (t *Controller) reloadUserRateLimiterKeeper(ctx context.Context) {
	ticker := time.NewTicker(time.Second * 2)
	zap.S().Infof("%s start reloading user rate limiter", t.Name())
	for {
		select {
		case <-ctx.Done():
			zap.S().Infof("%s stopping reloadUserRateLimiterKeeper", t.Name())
			return

		case <-ticker.C:
			tag, err := t.RedisClient.Get(ctx, RedisReloadTagKey).Result()
			switch {
			case errors.Is(err, redis.Nil):
				// Redis 存活，刚重启
				zap.S().Warn("redis reload tag missing, start reload")
				t.Cache.TruncateRateLimiter()
				t.RedisClient.Set(ctx, RedisReloadTagKey, RedisReloadTagValue, 0)

			case err != nil:
				// Redis 不可达 / 超时 / 网络错误
				zap.S().Warnf("redis reload tag check failed: %v", err)

			case tag != RedisReloadTagValue:
				// tag 存在但值异常
				zap.S().Warnf("redis reload tag invalid value: %s", tag)
				t.Cache.TruncateRateLimiter()
				t.RedisClient.Set(ctx, RedisReloadTagKey, RedisReloadTagValue, 0)

			default:
				// tag == RedisReloadTagValue，一切正常
			}
		}
	}
}

func (t *Controller) setUserRateLimiterKeeper(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			zap.S().Infof("%s stopping setUserRateLimiterKeeper", t.Name())
			return
		default:
			// redis无数据，连接挂起，线程睡眠，redis有数据，立刻唤醒，返回结果
			zap.S().Info("// redis无数据，连接挂起，线程睡眠，redis有数据，立刻唤醒，返回结果")
			res, err := t.RedisClient.BLPop(ctx, 0, UserRateLimiterQueue).Result()
			if err != nil {
				if errors.Is(err, context.Canceled) {
					zap.S().Infof("%s stopping setUserRateLimiterKeeper", t.Name())
					return
				}
				zap.S().Warnf("%s get resource error: %v", t.Name(), err)
				time.Sleep(500 * time.Millisecond)
				continue
			}
			zap.S().Info(res)

			if len(res) != 2 {
				continue
			}

			user := res[1]
			if t.Cache.EnableRateLimiter(user) {
				continue
			}

			//nolint // user="1", %q会导致aibrix的redis缓存解析失败，因此要用%s
			value := fmt.Sprintf(`{"name":"%s","rpm":%d,"tpm":%d}`, user, t.RPM, t.TPM)
			if err := t.RedisClient.Set(ctx, genKey(user), value, 0).Err(); err != nil {
				zap.S().Warnf("%s set resource error: %v, %s", t.Name(), err, value)
				_ = t.RedisClient.RPush(ctx, UserRateLimiterQueue, user).Err()
				time.Sleep(500 * time.Millisecond)
				continue
			}

			zap.S().Infof("%s set resource success, %s", t.Name(), value)
			// 内存打个tag，Process会根据tag加上限流的header，触发aibrix的限流功能
			t.Cache.SetRateLimiter(user)
		}
	}
}

// EnableRateLimiter enable ratelimiter or not
func EnableRateLimiter(user interface{}) bool {
	if !controller.EnableRateLimit {
		return false
	}
	return controller.Cache.EnableRateLimiter(user)
}

// SetUserRateLimiter set user ratelimiter config
func SetUserRateLimiter(user interface{}) {
	if !controller.EnableRateLimit {
		return
	}

	err := controller.RedisClient.RPush(context.Background(), UserRateLimiterQueue, user).Err()
	if err != nil {
		zap.S().Warnf("user [%s RPush ratelimiter queue error: %v]", user, err)
	}
}
