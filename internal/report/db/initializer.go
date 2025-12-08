// Package db for database stuffs.
package db

import (
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/report/helper"

	"gorm.io/gorm"
)

var primaryDb, reportDb *gorm.DB

var once1, once2 sync.Once

// Primary database as singleton.
func Primary() *gorm.DB {
	if primaryDb == nil {
		once1.Do(func() {
			primaryDb = initialize(&helper.ConfigAs[_PrimaryConfig]("pgsql/pgsql-client.yaml").Db.Master)
		})
	}
	return primaryDb
}

// Report database as singleton.
func Report() *gorm.DB {
	if reportDb == nil {
		once2.Do(func() {
			reportDb = initialize(&helper.ConfigAs[_ReportConfig]("pgsql/reportdb.yaml").Reportdb.Master)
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

type _PrimaryConfig struct {
	Db struct {
		Master config.DBConfig
	}
}

type _ReportConfig struct {
	Reportdb struct {
		Master config.DBConfig
	}
}
