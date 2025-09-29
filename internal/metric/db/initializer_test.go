package db

import (
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPrime(t *testing.T) {
	var num int
	db1 := Prime()
	db2 := Prime()
	db1.Raw("SELECT 1").Scan(&num)

	ast := assert.New(t)
	ast.NotNil(db1)
	ast.Equal(1, num)
	ast.Equal(db1, db2)
}

func TestMetric(t *testing.T) {
	var num int
	db1 := Metric()
	db2 := Metric()
	db1.Raw("SELECT 1").Scan(&num)

	ast := assert.New(t)
	ast.NotNil(db1)
	ast.Equal(1, num)
	ast.Equal(db1, db2)
}

func TestMain(m *testing.M) {
	setup()
	code := m.Run()
	teardown()
	os.Exit(code)
}

func setup() {
	Prime().Exec("CREATE TABLE IF NOT EXISTS " + FOOTABLENAME + " (id BIGSERIAL PRIMARY KEY, name VARCHAR(255))")
	Prime().Exec("TRUNCATE TABLE " + FOOTABLENAME)
	foos := []Foo{}
	for i := range FOOTABLELEN {
		foos = append(foos, Foo{Name: fmt.Sprintf("Name %d", i+1)})
	}
	Prime().Create(&foos)
}

func teardown() {
	Prime().Exec("DROP TABLE IF EXISTS " + FOOTABLENAME)
}

func init() {
	if !present() {
		os.Exit(0)
	}
}

func present() bool {
	return os.Getenv("DB_PRESENT") == "true"
}

const FOOTABLENAME = "_foos"

const FOOTABLELEN = 10

type Foo struct {
	ID   int64
	Name string
}

func (*Foo) TableName() string { return FOOTABLENAME }
