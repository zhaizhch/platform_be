//go:build test

package types

import (
	"fmt"
	"os"
	"path/filepath"

	"gitlab.bjuci.io/platform-be/internal/common/fs"
)

// DatabaseSuiteWithData suite for database
type DatabaseSuiteWithData struct {
	*DatabaseSuite
	filePath []string
}

// NewDatabaseWithDataSuite create suite with a sql file path
func NewDatabaseWithDataSuite(filePath []string, tables ...interface{}) *DatabaseSuiteWithData {
	baseSuite := NewDatabaseSuite(tables...)
	return &DatabaseSuiteWithData{
		DatabaseSuite: baseSuite,
		filePath:      filePath,
	}
}

// BeforeTest run the file to init data before each test
func (ts *DatabaseSuiteWithData) BeforeTest(string, string) {
	for _, file := range ts.filePath {
		absFile, err := filepath.Abs(file)
		if err != nil {
			panic(fmt.Sprintf("invalid file path %s: %v", file, err))
		}

		inAllowed, err := fs.IsSubpath(fs.GetProjectRoot(), absFile)
		if err != nil || !inAllowed {
			panic(fmt.Sprintf("file path %s is not allowed (must be in %s)", file, fs.GetProjectRoot()))
		}

		//nolint:gosec //path is safe after above check
		sqlBytes, _ := os.ReadFile(absFile)

		// execute the sql in file
		ts.db.Exec(string(sqlBytes))
	}
}
