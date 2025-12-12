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
			primaryDb = initialize(helper.Configure[config.DBConfig]("pgsql/pgsql-client.yaml", "db.master"))
		})
	}
	return primaryDb
}

// Report database as singleton.
func Report() *gorm.DB {
	if reportDb == nil {
		once2.Do(func() {
			reportDb = initialize(helper.Configure[config.DBConfig]("pgsql/reportdb.yaml", "reportdb.master"))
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
