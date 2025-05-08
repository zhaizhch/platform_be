package components

import (
	"context"
	"fmt"

	internalConfig "compass/internal/config"

	goRedis "github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// CompassComponents defines methods set
type CompassComponents interface {
	GetDB() *gorm.DB
	GetRedis() *goRedis.Client
	GetConfig() *internalConfig.Configuration
}

// CompassComponents defines the components of COMPASS
type compassComponentsImpl struct {
	Config *internalConfig.Configuration
	DB     *gorm.DB
	Redis  *goRedis.Client
}

// Options defines component's options
type Options struct {
	ConfigPath              string
	EnableCompassComponents bool
	EnableDB                bool
	EnableRedis             bool
}

// NewCompassComponents returns CompassComponents
func NewCompassComponents(config *internalConfig.Configuration, opts *Options) (CompassComponents, error) {
	ac := &compassComponentsImpl{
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

func (s *compassComponentsImpl) GetDB() *gorm.DB {
	return s.DB
}

func (s *compassComponentsImpl) GetRedis() *goRedis.Client {
	return s.Redis
}

func (s *compassComponentsImpl) GetConfig() *internalConfig.Configuration {
	return s.Config
}
