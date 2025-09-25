//go:build test

package types

import (
	"os"

	_ "github.com/ncruces/go-sqlite3/embed"
	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

// DatabaseSuite suite for database
type DatabaseSuite struct {
	suite.Suite
	db   *gorm.DB
	file *os.File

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
	f, err := os.CreateTemp("", "gorm.*.sqlite3")
	suite.Require().Nil(err)
	db, err := gorm.Open(sqlite.Open(f.Name()), &gorm.Config{})
	suite.Require().Nil(err)
	if suite.debug {
		db = db.Debug()
	}

	suite.file = f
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
	_ = os.Remove(suite.file.Name())
}

func (suite *DatabaseSuite) DB() *gorm.DB {
	return suite.db
}
