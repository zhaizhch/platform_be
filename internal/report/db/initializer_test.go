package db

import (
	"fmt"
	"os"
	"testing"
	"time"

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

func TestReport(t *testing.T) {
	var num int
	db1 := Report()
	db2 := Report()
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
	Prime().Exec("DROP TABLE IF EXISTS " + FOOTABLENAME)
	Prime().Exec("CREATE TABLE " + FOOTABLENAME + " (id bigserial PRIMARY KEY, name varchar(255), created_at timestamptz)")
	foos := []Foo{}
	for i := range FOOTABLELEN {
		at := FOONOW.Add(time.Duration(i) * time.Second)
		foos = append(foos, Foo{Name: fmt.Sprintf("%s %d", FOONAMEPREFIX, i+1), CreatedAt: at})
	}
	Prime().Create(&foos)
}

func teardown() {
	Prime().Exec("DROP TABLE IF EXISTS " + FOOTABLENAME)
}

func init() {
	if os.Getenv("DB_PRESENT") != "true" {
		os.Exit(0)
	}
}

const FOOTABLENAME = "_foos"

const FOOTABLELEN = int64(10)

const FOONAMEPREFIX = "Name"

var FOONOW = time.Now()

type Foo struct {
	ID        int64
	Name      string
	CreatedAt time.Time
}

func (*Foo) TableName() string { return FOOTABLENAME }
