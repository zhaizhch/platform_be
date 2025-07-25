package config

import (
	"sync"
	"time"
)

// DBConfig Database configs.
type DBConfig struct {
	Host            string        `mapstructure:"host" validate:"required"`
	Port            string        `mapstructure:"port" validate:"required"`
	DBName          string        `mapstructure:"dbName" validate:"required"`
	User            string        `mapstructure:"user" validate:"required"`
	Password        string        `mapstructure:"password" validate:"required"`
	MaxOpenConns    int           `mapstructure:"maxOpenConns" validate:"required,min=1"`
	MaxIdleConns    int           `mapstructure:"maxIdleConns" validate:"required,min=1,ltefield=MaxOpenConns"`
	ConnMaxLifetime time.Duration `mapstructure:"connMaxLifetime"`
	Debug           bool          `mapstructure:"debug"`
	LogSQL          bool          `mapstructure:"logSQL"`
}

// Databases configs for all databases
type Databases struct {
	Master DBConfig `mapstructure:"master"`
}

// Redis config
type Redis struct {
	ServerHost       string        `mapstructure:"serverHost" validate:"required"`
	ServerPort       int           `mapstructure:"serverPort" validate:"required"`
	MaxIdle          int           `mapstructure:"maxIdle" validate:"required,min=1"`
	MaxActive        int           `mapstructure:"maxActive" validate:"required,min=10,ltefield=maxActive"`
	IdleTimeout      time.Duration `mapstructure:"idleTimeout"`
	Password         string        `mapstructure:"password"`
	Encrypt          bool          `mapstructure:"encrypt"`
	SentinelAddrs    []string      `mapstructure:"sentinelAddrs"`
	MasterName       string        `mapstructure:"masterName"`
	SentinelPassword string        `mapstructure:"sentinelPassword"`
	DB               int           `mapstructure:"db"`
}

// RabbitMQ config
type RabbitMQ struct {
	Uri        string `mapstructure:"uri" validate:"required"`
	RetryTimes int    `mapstructure:"retry_times" validate:"required"`
	WorkerNum  int    `mapstructure:"worker_num" validate:"required"`
}

// configuration related to token/key
type AuthConf struct {
	//require jwt valid time period to >=10 minutes and <=24 hours
	JWTDefaultExpire    int64  `mapstructure:"jwtDefaultExpire" validate:"min=600,max=86400"`
	JWTSignKey          string `mapstructure:"jwtSignKey"`
	APIKeyDefaultExpire int64  `mapstructure:"apikeyDefaultExpire"`
}

// Configuration is the global Configuration of the app. to be extended...
type Configuration struct {
	Databases Databases `mapstructure:"db" validate:"required"`
	Redis     struct {
		Master Redis `mapstructure:"master"`
	} `mapstructure:"redis" validate:"required"`
	Token    AuthConf `mapstructure:"auth"`
	RabbitMQ RabbitMQ `mapstructure:"rabbitmq" validate:"required"`
}

type Config struct {
	sync.Mutex
	configuration *Configuration
}
