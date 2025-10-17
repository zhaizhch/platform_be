// Package components provides the components of the platform.
package components

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	internalConfig "gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/mq/rabbitmq"

	goRedis "github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// PlatformComponents defines methods set
type PlatformComponents interface {
	GetDB() *gorm.DB
	GetRedis() *goRedis.Client
	GetConfig() *internalConfig.Configuration
	GetMQ() mq.PlatformMQ
}

// PlatformComponents defines the components of PLATFORM
type platformComponentsImpl struct {
	Config *internalConfig.Configuration
	DB     *gorm.DB
	Redis  *goRedis.Client
	MQ     mq.PlatformMQ // 使用MQ接口
}

// Options defines component's options
type Options struct {
	ConfigPath               string
	EnablePlatformComponents bool
	EnableDB                 bool
	EnableRedis              bool
	EnableMQ                 bool
}

// NewPlatformComponents returns PlatformComponents
func NewPlatformComponents(config *internalConfig.Configuration, opts *Options) (PlatformComponents, error) {
	ac := &platformComponentsImpl{
		Config: config,
	}
	if config == nil {
		return ac, fmt.Errorf("config is nil")
	}

	if opts.EnableRedis {
		redis, err := InitRedis(&config.Redis.Master)
		if err != nil {
			return nil, fmt.Errorf("init go-redis connection failed: %w", err)
		}
		ac.Redis = redis
	}

	if opts.EnableDB {
		db, err := InitDB(&config.Databases.Master)
		if err != nil {
			return nil, fmt.Errorf("init db connection failed: %w", err)
		}
		ac.DB = db
	}

	// 初始化 MQ
	if opts.EnableMQ {
		rmq, err := rabbitmq.InitRabbitMQ(&config.RabbitMQ)
		if err != nil {
			return nil, fmt.Errorf("init mq connection failed: %w", err)
		}
		ac.MQ = rmq
	}

	return ac, nil
}

// InitDB init database
func InitDB(config *internalConfig.DBConfig) (*gorm.DB, error) {
	fetch := func(name string, fallback string) string {
		if value, found := os.LookupEnv(name); found {
			return value
		}
		return fallback
	}
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		fetch("DB_HOST", config.Host),
		fetch("DB_PORT", config.Port),
		fetch("DB_USER", config.User),
		fetch("DB_PASSWORD", config.Password),
		fetch("DB_NAME", config.DBName),
	)
	gormConfig := &gorm.Config{
		TranslateError: true, // 开启错误转换，将数据库特定错误转换为GORM内置错误
	}
	if config.LogSQL {
		gormConfig.Logger = logger.New(
			log.New(os.Stdout, "\r\n", log.LstdFlags),
			logger.Config{
				SlowThreshold:             time.Second,
				LogLevel:                  logger.Info,
				IgnoreRecordNotFoundError: true,
				Colorful:                  false,
			},
		)
	}
	db, err := gorm.Open(postgres.Open(dsn), gormConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}
	if config.Debug {
		db = db.Debug()
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("gorm get sqlDB from gorm.DB failed: %w", err)
	}
	cfg := config
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	return db, nil
}

func initRedisWithSentinel(config *internalConfig.Redis) (client *goRedis.Client, err error) {
	password := config.Password
	sentinelPassword := config.SentinelPassword
	rdb := goRedis.NewFailoverClient(&goRedis.FailoverOptions{
		DialTimeout:      config.IdleTimeout,
		MaxIdleConns:     config.MaxIdle,
		SentinelAddrs:    config.SentinelAddrs,
		MasterName:       config.MasterName,
		SentinelPassword: sentinelPassword,
		Password:         password,
		DB:               config.DB,
	})
	_, err = rdb.Ping(context.Background()).Result()
	if err != nil {
		return nil, err
	}
	return rdb, nil
}

func initRedisCommon(config *internalConfig.Redis) (client *goRedis.Client, err error) {
	password := config.Password
	rdb := goRedis.NewClient(&goRedis.Options{
		DialTimeout:    config.IdleTimeout,
		MaxIdleConns:   config.MaxIdle,
		MaxActiveConns: config.MaxActive,
		Addr:           fmt.Sprintf("%v:%v", config.ServerHost, config.ServerPort),
		Password:       password,
	})
	_, err = rdb.Ping(context.Background()).Result()
	if err != nil {
		return nil, err
	}
	return rdb, nil
}

// InitRedis go-redis, a more popular library
func InitRedis(config *internalConfig.Redis) (client *goRedis.Client, err error) {
	if len(config.SentinelAddrs) > 0 {
		return initRedisWithSentinel(config)
	}
	return initRedisCommon(config)
}

func (s *platformComponentsImpl) GetDB() *gorm.DB {
	return s.DB
}

func (s *platformComponentsImpl) GetRedis() *goRedis.Client {
	return s.Redis
}

func (s *platformComponentsImpl) GetConfig() *internalConfig.Configuration {
	return s.Config
}

// GetMQ 获取 PlatformMQ 连接
func (s *platformComponentsImpl) GetMQ() mq.PlatformMQ {
	return s.MQ
}
