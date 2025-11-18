// Package db for database stuffs.
package db

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/env"

	"github.com/spf13/viper"
	"gorm.io/gorm"
)

var primeDb, reportDb *gorm.DB

var once1, once2 sync.Once

// Prime database as singleton.
func Prime() *gorm.DB {
	if primeDb == nil {
		once1.Do(func() {
			primeDb = initialize(&read[_PrimeConfig]("pgsql-client.yaml").Db.Master)
		})
	}
	return primeDb
}

// Report database as singleton.
func Report() *gorm.DB {
	if reportDb == nil {
		once2.Do(func() {
			reportDb = initialize(&read[_ReportConfig]("reportdb.yaml").Reportdb.Master)
		})
	}
	return reportDb
}

func initialize(dbConfig *config.DBConfig) *gorm.DB {
	db, err := components.InitDB(dbConfig)
	if err != nil {
		panic(err)
	}
	return db
}

type _PrimeConfig struct {
	Db struct {
		Master config.DBConfig
	}
}

type _ReportConfig struct {
	Reportdb struct {
		Master config.DBConfig
	}
}

func read[T _PrimeConfig | _ReportConfig](filename string) *T {
	dir := env.GetEnvOrDefault("DB_CONFIG_DIR", filepath.Join(root(), "configs", "platform", "pgsql"))
	viperNew := viper.New()
	viperNew.SetConfigFile(filepath.Join(dir, filename))
	viperNew.AutomaticEnv()
	viperNew.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viperNew.SetEnvPrefix("CONFIG")
	if err := viperNew.ReadInConfig(); err != nil {
		panic(err)
	}
	config := new(T)
	if err := viperNew.Unmarshal(config); err != nil {
		panic(err)
	}
	return config
}

func root() string {
	dir, _ := os.Getwd()
	for {
		if files, _ := filepath.Glob(filepath.Join(dir, "go.mod")); len(files) > 0 {
			return dir
		}
		if parent := filepath.Dir(dir); parent != dir {
			dir = parent
		} else {
			break
		}
	}
	return ""
}
