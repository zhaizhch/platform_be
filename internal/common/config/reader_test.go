package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfig(t *testing.T) {
	ast := assert.New(t)

	os.Unsetenv("CONFIG_REPORTDB_MASTER_HOST")
	test(ast, "127.0.0.1")

	host := "localhost"
	os.Setenv("CONFIG_REPORTDB_MASTER_HOST", host)
	test(ast, host)
}

func test(ast *assert.Assertions, host string) {
	configer := Reader("pgsql/reportdb.yaml")
	ast.Equal(host, configer.GetString("reportdb.master.host"))

	cfg := Read[DBConfig]("pgsql/reportdb.yaml", "reportdb.master")
	ast.Equal(host, cfg.Host)

	fullconfig := Read[_Fullconfig]("pgsql/reportdb.yaml")
	ast.Equal(host, fullconfig.Reportdb.Master.Host)
}

type _Fullconfig struct {
	Reportdb Databases
}
