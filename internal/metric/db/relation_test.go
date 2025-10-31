package db

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/metric/helper"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestRelation(t *testing.T) {
	ast := assert.New(t)

	ast.Greater(int64(2), From[Foo]().Take1().ID)
	ast.Greater(int64(2), From[Foo](Prime()).Take1().ID)

	ast.Greater(int64(2), From[Foo]().Where("id < 2").Take()[0].ID)

	ast.Greater(int64(2), From[Foo]().Where("id < 2").Give()[0]["id"])

	ast.Equal(int64(1), From[Foo]().Wherekv("id", 1).Select("id").Take1().ID)

	ast.Equal(int64(1), From[Foo]().Wherekv("id", 1).Select("id").Give1()["id"])

	pluckRows := From[Foo]().Wherekv("id", 1).Pluck("id", "name")
	ast.Equal(int64(1), pluckRows[0][0])
	ast.Equal("Name 1", pluckRows[0][1])

	pluck1Rows := From[Foo]().Wherekv("id", []int64{1, 2}).Pluck1("id")
	ast.Equal(int64(1), pluck1Rows[0])
	ast.Equal(int64(2), pluck1Rows[1])

	pickCols := From[Foo]().Wherekv("id", 1).Pick("id", "name")
	ast.Equal(int64(1), pickCols[0])
	ast.Equal("Name 1", pickCols[1])

	ast.Equal(int64(1), From[Foo]().Wherekv("id", []int64{1, 2}).Pick1("id"))

	ast.Equal(int64(1), From[Foo]().Wherekv("id", 0).Pick1Or("id", int64(1)))

	ast.Equal(int64(1), From[Foo]().Tap(func(db *gorm.DB) { db.Select("id") }).Take1().ID)

	ast.IsType(new(gorm.DB), From[Foo]().Then(func(db *gorm.DB) { db.Where("id < 2") }))
	ast.IsType(new(gorm.DB), From[Foo]().Then())

	From[Foo]().FindInBatches(func(foos []Foo) {
		ast.GreaterOrEqual(BATCHSIZE, len(foos))
		ast.Equal(int64(1), foos[0].ID)
	})

	From[Foo]().MapInBatches(func(ms []helper.M) {
		ast.GreaterOrEqual(BATCHSIZE, len(ms))
		ast.Equal(int64(1), ms[0]["id"])
	})

	ast.Equal(int64(1), From[Foo]().Select("1 id").Distinct().Pick1("id"))

	ast.Equal(int64(FOOTABLELEN), From[Foo]().Where().Select().Count())
}
