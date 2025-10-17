package db

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_Prime(t *testing.T) {
	if !dbPresent() {
		return
	}

	var num int
	db1 := Prime()
	db2 := PrimeDb()
	db1.Raw("SELECT 1").Scan(&num)

	ast := assert.New(t)
	ast.NotNil(db1)
	ast.Equal(1, num)
	ast.Equal(db1, db2)
}

func Test_Metric(t *testing.T) {
	if !dbPresent() {
		return
	}

	var num int
	db1 := Metric()
	db2 := MetricDb()
	db1.Raw("SELECT 1").Scan(&num)

	ast := assert.New(t)
	ast.NotNil(db1)
	ast.Equal(1, num)
	ast.Equal(db1, db2)
}

func dbPresent() bool {
	return os.Getenv("DB_PRESENT") == "true"
}
