// Package db for database stuffs.
package db

import (
	"path/filepath"
	"runtime"
	"sync"

	commonComponents "gitlab.bjuci.io/platform-be/internal/common/components"
	commonConfig "gitlab.bjuci.io/platform-be/internal/common/config"

	"github.com/aranw/yamlcfg"
	"gorm.io/gorm"
)

var primeDb, reportDb *gorm.DB

var once1, once2 sync.Once

// Prime database as singleton.
func Prime() *gorm.DB {
	if primeDb == nil {
		once1.Do(func() {
			primeDb = initialize(&configure().Prime.Master)
		})
	}
	return primeDb
}

// Report database as singleton.
func Report() *gorm.DB {
	if reportDb == nil {
		once2.Do(func() {
			reportDb = initialize(&configure().Report.Master)
		})
	}
	return reportDb
}

func initialize(dbConfig *commonConfig.DBConfig) *gorm.DB {
	db, err := commonComponents.InitDB(dbConfig)
	if err != nil {
		panic(err)
	}
	return db
}

type config struct {
	Default commonConfig.DBConfig
	Prime   struct{ Master commonConfig.DBConfig }
	Report  struct{ Master commonConfig.DBConfig }
}

var configp *config

func configure() *config {
	if configp == nil {
		_, filename, _, _ := runtime.Caller(0)
		path := filepath.Join(filename, "..", "..", "..", "..", "configs", "platform", "database.yaml")
		c, err := yamlcfg.Parse[config](path)
		if err != nil {
			panic(err)
		}
		configp = c
	}
	return configp
}
