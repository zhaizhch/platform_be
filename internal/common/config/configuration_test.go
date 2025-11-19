package config

import (
	"bytes"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func Test_ParseConfigFromBytes(t *testing.T) {
	var content bytes.Buffer
	content.WriteString(`
db:
  master:
    host: 127.0.0.1
    port: 3306
    user: root
    password: root
    dbname: test
    maxOpenConns: 20
    maxIdleConns: 2
    connMaxLifetime: 10m
    debug: true
    logSql: true
`)

	ast := assert.New(t)

	cfg, err := parseConfigFromBytes(&content)

	ast.Nil(err)
	ast.NotNil(cfg)
	ast.NotNil(cfg.Databases)
	ast.NotNil(cfg.Databases.Master)

	ast.Equal("127.0.0.1", cfg.Databases.Master.Host)
	ast.Equal("3306", cfg.Databases.Master.Port)
	ast.Equal("root", cfg.Databases.Master.User)
	ast.Equal("root", cfg.Databases.Master.Password)
	ast.Equal("test", cfg.Databases.Master.DBName)
	ast.Equal(true, cfg.Databases.Master.Debug)
	ast.Equal(true, cfg.Databases.Master.LogSQL)
	ast.Equal(20, cfg.Databases.Master.MaxOpenConns)
	ast.Equal(2, cfg.Databases.Master.MaxIdleConns)
	ast.Equal(time.Minute*10, cfg.Databases.Master.ConnMaxLifetime)

	path := "../../../configs/*/*/*.yaml"
	ParseConfigs(path)
	ast.NotNil(GetConfig())
	stopChannel := make(chan os.Signal, 1)
	signal.Notify(stopChannel, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		WatchConfig(path, stopChannel)
	}()
	zap.S().Infof("config: %v", GetConfig().String())
}

func Test_ParseCommonFromBytes(t *testing.T) {
	var content bytes.Buffer
	content.WriteString("common:\n  sharefs_root: /public\n  sharefs_method: hostpath\n")

	ast := assert.New(t)

	cfg, err := parseConfigFromBytes(&content)
	if err != nil {
		t.Logf("parse error: %v", err)
		t.FailNow()
	}

	ast.Nil(err)
	ast.NotNil(cfg)
	ast.Equal("/public", cfg.Common.SharefsRoot)
	ast.Equal("hostpath", cfg.Common.SharefsMethod)
}

func init() {
	names := []string{
		"CONFIG_DB_MASTER_HOST",
		"CONFIG_DB_MASTER_PORT",
		"CONFIG_DB_MASTER_USER",
		"CONFIG_DB_MASTER_PASSWORD",
		"CONFIG_DB_MASTER_DBNAME",
		"CONFIG_DB_MASTER_MAXOPENCONNS",
		"CONFIG_DB_MASTER_MAXIDLECONNS",
		"CONFIG_DB_MASTER_CONNMAXLIFETIME",
		"CONFIG_DB_MASTER_DEBUG",
		"CONFIG_DB_MASTER_LOGSQL",
		"CONFIG_COMMON_SHAREFS_ROOT",
		"CONFIG_COMMON_SHAREFS_METHOD",
	}
	for _, name := range names {
		os.Unsetenv(name)
	}
}
