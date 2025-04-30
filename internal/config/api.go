package config

import "time"

// DBConfig Database configs.
type DBConfig struct {
	// please refer to database drivers in github
	// e.g. mysql driver: https://github.com/go-sql-driver/mysql#dsn-data-source-name
	DataSourceName  string        `mapstructure:"dataSourceName" validate:"required"`
	MaxOpenConns    int           `mapstructure:"maxOpenConns" validate:"required,min=1"`
	MaxIdleConns    int           `mapstructure:"maxIdleConns" validate:"required,min=1,ltefield=MaxOpenConns"`
	ConnMaxLifetime time.Duration `mapstructure:"connMaxLifetime"`
	Debug           bool          `mapstructure:"debug"`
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

// ES config
type ES struct {
	Endpoint string `mapstructure:"endpoint" validate:"required"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	Encrypt  bool   `mapstructure:"encrypt"`
	Sniff    bool   `mapstructure:"sniff"`
}

// Configuration is the global Configuration of the app. to be extended...
type Configuration struct {
	Databases Databases `mapstructure:"db" validate:"required"`
	Redis     struct {
		Master Redis `mapstructure:"master"`
	} `mapstructure:"redis" validate:"required"`
	ES struct {
		Master ES `mapstructure:"master"`
	} `mapstructure:"es" validate:"required"`
}
