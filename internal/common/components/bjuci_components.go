package components

import (
	"context"
	"fmt"

	internalConfig "bjuci/internal/config"

	goRedis "github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// BjuciComponents defines methods set
type BjuciComponents interface {
	GetDB() *gorm.DB
	GetRedis() *goRedis.Client
	GetConfig() *internalConfig.Configuration
}

// BjuciComponents defines the components of BJUCI
type bjuciComponentsImpl struct {
	Config *internalConfig.Configuration
	DB     *gorm.DB
	Redis  *goRedis.Client
}

// Options defines component's options
type Options struct {
	ConfigPath            string
	EnableBjuciComponents bool
	EnableDB              bool
	EnableRedis           bool
}

// NewBjuciComponents returns BjuciComponents
func NewBjuciComponents(config *internalConfig.Configuration, opts *Options) (BjuciComponents, error) {
	ac := &bjuciComponentsImpl{
		Config: config,
	}
	if config == nil {
		return ac, fmt.Errorf("config is nil")
	}

	if opts.EnableRedis {
		redis, err := InitRedis(&config.Redis.Master)
		if err != nil {
			return nil, fmt.Errorf("init go-redis connection failed: %v", err)
		}
		ac.Redis = redis
	}

	if opts.EnableDB {
		db, err := InitDB(&config.Databases.Master)
		if err != nil {
			return nil, fmt.Errorf("init db connection failed: %v", err)
		}
		ac.DB = db
	}

	return ac, nil
}

// InitDB init database
func InitDB(config *internalConfig.DBConfig) (*gorm.DB, error) {
	dsn := config.DataSourceName
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to open mysql connection: %w", err)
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

func (s *bjuciComponentsImpl) GetDB() *gorm.DB {
	return s.DB
}

func (s *bjuciComponentsImpl) GetRedis() *goRedis.Client {
	return s.Redis
}

func (s *bjuciComponentsImpl) GetConfig() *internalConfig.Configuration {
	return s.Config
}
