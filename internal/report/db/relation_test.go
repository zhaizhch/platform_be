package db

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/report/helper"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestRelation(t *testing.T) {
	ast := assert.New(t)

	ast.Equal(FOOTABLELEN, From[Foo]().Count())
	ast.Equal(FOOTABLELEN, From[Foo](Primary()).Count())

	ast.Equal(int64(1), From[Foo]().Find(1).ID)
	ast.Nil(From[Foo]().Find(0))
	ast.Nil(From[Foo]().Find(nil))
	ast.Equal(int64(1), From[Foo]().Wherekv("id", 1).Find().ID)
	ast.Nil(From[Foo]().Wherekv("id", 0).Find())
	ast.Nil(From[Foo]().Wherekv("id", nil).Find())

	ast.Equal(int64(1), From[Foo]().Order().Take()[0].ID)
	ast.Equal(int64(1), From[Foo]().Order().Take(1)[0].ID)
	ast.Equal(int64(1), From[Foo]().Order().Take(1, 0)[0].ID)
	ast.Equal(int64(2), From[Foo]().Order().Take(1, 1)[0].ID)
	ast.Equal(int64(1), From[Foo]().Order().Take(1, 0, "id")[0].ID)
	ast.Equal(int64(1), From[Foo]().Order().Take(helper.Ptr(int32(1)))[0].ID)
	var limitp *int32
	ast.Equal(int64(1), From[Foo]().Order().Take(limitp)[0].ID)
	ast.Equal(int64(1), From[Foo]().Order().Limit(1).Take()[0].ID)

	ast.Equal(int64(1), From[Foo]().Order().Give()[0]["id"])
	ast.Equal(int64(1), From[Foo]().Order().Give(1)[0]["id"])

	pluckRows := From[Foo]().Wherekv("id", 1).Pluck("id", "name")
	ast.Equal(int64(1), pluckRows[0][0])
	ast.Equal("Name 1", pluckRows[0][1])

	pluck1Rows := From[Foo]().Wherekv("id", []int64{1, 2}).Pluck1("id")
	ast.Equal(int64(1), pluck1Rows[0])
	ast.Equal(int64(2), pluck1Rows[1])

	pickCols := From[Foo]().Wherekv("id", 1).Pick("id", "name")
	ast.Equal(int64(1), pickCols[0])
	ast.Equal("Name 1", pickCols[1])
	ast.Equal(0, len(From[Foo]().Wherekv("id", 0).Pick("id", "name")))

	ast.Equal(int64(1), From[Foo]().Wherekv("id", []int64{1, 2}).Pick1("id"))

	ast.Equal(int64(1), From[Foo]().Wherekv("id", 1).Pick1Or("id", int64(0)))
	ast.Equal(int64(1), From[Foo]().Wherekv("id", 0).Pick1Or("id", int64(1)))

	ast.Equal(FOOTABLELEN, From[Foo]().Match(FOONAMEPREFIX).Count())
	ast.Equal(FOOTABLELEN, From[Foo]().Match(FOONAMEPREFIX, "name").Count())

	ast.Equal(int64(1), From[Foo]().Between(&FOONOW, FOONOW.Add(time.Second)).Count())
	ast.Equal(int64(1), From[Foo]().Between(1, 2, "id").Count())

	ast.Equal(FOOTABLELEN, From[Foo]().Tap(func(db *gorm.DB) { db.Select("id") }).Count())

	ast.IsType(new(gorm.DB), From[Foo]().Then(func(db *gorm.DB) { db.Where(nil) }))
	ast.IsType(new(gorm.DB), From[Foo]().Then())

	From[Foo]().FindInBatches(func(foos []Foo) {
		ast.GreaterOrEqual(BATCHSIZE, len(foos))
		ast.Equal(int64(1), foos[0].ID)
	})

	From[Foo]().MapInBatches(func(ms []helper.M) {
		ast.GreaterOrEqual(BATCHSIZE, len(ms))
		ast.Equal(int64(1), ms[0]["id"])
	})

	ast.Equal(int32(1), From[Foo]().Distinct().Pick1("1"))

	ast.Equal(int(FOOTABLELEN)-1, len(From[Foo]().Offset(1).Pluck("1")))

	ast.Equal(1, len(From[Foo]().Limit(1).Pluck("1")))

	ast.Less(From[Foo]().Order().Pick1("id"), From[Foo]().Order("id DESC").Pick1("id"))

	ast.Equal(From[Foo]().Group("id").Pick1("id"), From[Foo]().Tap(func(db *gorm.DB) { db.Group("id") }).Pick1("id"))

	ast.Equal(FOOTABLELEN, From[Foo]().Where().Select().Count())

	sql, _ := From[Foo]().SQLVars()
	ast.Equal(`SELECT * FROM "`+FOOTABLENAME+`"`, sql)

	ast.Equal(FOOTABLENAME+".id", From[Foo]().Col("id"))
}
