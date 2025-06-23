package types

import (
	"os"
)

// DatabaseSuiteWithData suite for database
type DatabaseSuiteWithData struct {
	*DatabaseSuite
	filePath string
}

// NewDatabaseWithDataSuite create suite with a sql file path
func NewDatabaseWithDataSuite(filePath string, tables ...interface{}) *DatabaseSuiteWithData {
	baseSuite := NewDatabaseSuite(tables...)
	return &DatabaseSuiteWithData{
		DatabaseSuite: baseSuite,
		filePath:      filePath,
	}
}

// BeforeTest run the file to init data before each test
func (ts *DatabaseSuiteWithData) BeforeTest(suiteName, testName string) {
	sqlBytes, _ := os.ReadFile(ts.filePath)

	// execute the sql in file
	ts.db.Exec(string(sqlBytes))
}
