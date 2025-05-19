package config

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func Test_ParseConfigFromBytes(t *testing.T) {

	var content bytes.Buffer
	content.WriteString(`
db:
  master:
    dataSourceName: user:password@tcp(localhost:3306)/platform?parseTime=true&charset=utf8&loc=Local
    maxOpenConns: 20
    maxIdleConns: 2
    connMaxLifetime: 10m
`)

	ast := assert.New(t)
	cfg := &Configuration{}

	err := cfg.parseConfigFromBytes(&content)

	ast.Nil(err)
	ast.NotNil(cfg)
	ast.NotNil(cfg.Databases)
	ast.NotNil(cfg.Databases.Master)

	ast.Equal("user:password@tcp(localhost:3306)/platform?parseTime=true&charset=utf8&loc=Local", cfg.Databases.Master.DataSourceName)
	ast.Equal(20, cfg.Databases.Master.MaxOpenConns)
	ast.Equal(2, cfg.Databases.Master.MaxIdleConns)
	ast.Equal(time.Duration(time.Minute*10), cfg.Databases.Master.ConnMaxLifetime)
}
