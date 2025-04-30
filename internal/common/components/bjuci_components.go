package components

import (
	"context"
	"fmt"
	"time"

	internalConfig "bjuci/internal/config"

	"github.com/olivere/elastic/v7"
	goRedis "github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// BjuciComponents defines methods set
type BjuciComponents interface {
	GetDB() *gorm.DB
	GetRedis() *goRedis.Client
	GetES() *elastic.Client
	GetConfig() *internalConfig.Configuration
	GetDebug() bool
}

// BjuciComponents defines the components of BJUCI
type bjuciComponentsImpl struct {
	Config   *internalConfig.Configuration
	DB       *gorm.DB
	Redis    *goRedis.Client
	ESClient *elastic.Client
	Debug    bool
}

// Options defines component's options
type Options struct {
	ConfigPath            string
	EnableBjuciComponents bool
	EnableDB              bool
	EnableRedis           bool
	EnableES              bool
	Debug                 bool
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

	if opts.EnableES {
		var err error
		es, err := InitES(&config.ES.Master)
		if err != nil {
			logrus.Errorf("init es connection failed: %v", err)
			return nil, fmt.Errorf("init es connection failed: %v", err)
		}
		ac.ESClient = es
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

// InitES init elasticsearch
func InitES(config *internalConfig.ES) (client *elastic.Client, err error) {
	endpoint := config.Endpoint
	sniff := config.Sniff
	user := config.User
	password := config.Password
	client, err = elastic.NewClient(
		elastic.SetURL(endpoint),
		elastic.SetSniff(sniff),
		elastic.SetBasicAuth(user, password),
		elastic.SetHealthcheckInterval(10*time.Second),
	)
	if err != nil {
		logrus.Errorf("Elasticsearch conn error, failed: %v\n", err)
		return nil, fmt.Errorf("elasticsearch conn error, failed: %w", err)
	}
	info, code, err := client.Ping(endpoint).Do(context.Background())
	if err != nil {
		logrus.Errorf("es ping error, failed: %v", err)
		return nil, fmt.Errorf("es ping error, failed: %v", err)
	}
	logrus.Infof("Elasticsearch returned with code %d and version %s\n", code, info.Version.Number)

	esVersion, err := client.ElasticsearchVersion(endpoint)
	if err != nil {
		logrus.Errorf("Elasticsearch get version error, failed: %v\n", err)
		return nil, fmt.Errorf("elasticsearch get version error, failed: %w", err)
	}
	logrus.Infof("Elasticsearch version %s\n", esVersion)
	return client, nil
}

func (s *bjuciComponentsImpl) GetDB() *gorm.DB {
	return s.DB
}

func (s *bjuciComponentsImpl) GetRedis() *goRedis.Client {
	return s.Redis
}

func (s *bjuciComponentsImpl) GetES() *elastic.Client {
	return s.ESClient
}

func (s *bjuciComponentsImpl) GetConfig() *internalConfig.Configuration {
	return s.Config
}

func (s *bjuciComponentsImpl) GetDebug() bool {
	return s.Debug
}
