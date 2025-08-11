package helper

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api"

	"github.com/stretchr/testify/suite"
)

type RuntimeQuerySuite struct {
	*types.DatabaseSuite
}

func TestRuntimeQuery(t *testing.T) {
	s := types.NewDatabaseSuite(&api.RuntimePO{})
	suite.Run(t, s)
}

func (s *RuntimeQuerySuite) Test_GetRuntimeByName_WithContext() {
	// arrange
	rt := &api.RuntimePO{Name: "rt-a", DisplayName: "Runtime-A", RuntimeType: "dl-training"}
	s.NoError(s.DB().Create(rt).Error)

	// act
	ctx := context.Background()
	got, err := GetRuntimeByName(ctx, s.DB(), "rt-a")

	// assert
	s.NoError(err)
	s.NotNil(got)
	s.Equal("rt-a", got.Name)
}
