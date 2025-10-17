// Package db initialize databases.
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

var primeDb, metricDb *gorm.DB

var once1, once2 sync.Once

var (
	// PrimeDb alias for Prime.
	PrimeDb = Prime
	// MetricDb alias for Metric.
	MetricDb = Metric
)

// Prime database as singleton.
func Prime() *gorm.DB {
	if primeDb == nil {
		once1.Do(func() {
			primeDb = initialize(&configure().Prime.Master)
		})
	}
	return primeDb
}

// Metric database as singleton.
func Metric() *gorm.DB {
	if metricDb == nil {
		once2.Do(func() {
			metricDb = initialize(&configure().Metric.Master)
		})
	}
	return metricDb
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
	Metric  struct{ Master commonConfig.DBConfig }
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
