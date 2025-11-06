package etl

import (
	"os"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/metric/model"

	"github.com/stretchr/testify/assert"
)

func TestRelation(t *testing.T) {
	ast := assert.New(t)

	All()
	ast.Less(int64(0), model.Scopes().Count())
	ast.Less(int64(0), model.Machines().Count())
	ast.Less(int64(0), model.Priorities().Count())
	ast.Less(int64(0), model.Usages().Count())
}

func init() {
	if os.Getenv("DB_PRESENT") != "true" {
		os.Exit(0)
	}
}
