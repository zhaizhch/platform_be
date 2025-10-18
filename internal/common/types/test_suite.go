//go:build test

package types

import (
	_ "github.com/ncruces/go-sqlite3/embed" // import sqlite3 driver

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

// DatabaseSuite suite for database
type DatabaseSuite struct {
	suite.Suite
	db *gorm.DB

	debug  bool
	tables []interface{}
}

// NewDatabaseSuite create suite
func NewDatabaseSuite(tables ...interface{}) *DatabaseSuite {
	return &DatabaseSuite{
		debug:  true,
		tables: tables,
	}
}

// DisableDebug disable debug mode
func (suite *DatabaseSuite) DisableDebug() {
	suite.debug = false
}

// SetupSuite suite the whole suite
func (suite *DatabaseSuite) SetupSuite() {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	suite.Require().Nil(err)
	if suite.debug {
		db = db.Debug()
	}

	suite.db = db
}

// SetupTest setup each test
func (suite *DatabaseSuite) SetupTest() {
	db := suite.db
	err := db.Migrator().DropTable(suite.tables...)
	suite.Require().Nil(err)
	err = db.AutoMigrate(suite.tables...)
	suite.Require().Nil(err)
}

// TearDownSuite tear down the whole suite
func (suite *DatabaseSuite) TearDownSuite() {
}

// DB returns the database instance
func (suite *DatabaseSuite) DB() *gorm.DB {
	return suite.db
}
