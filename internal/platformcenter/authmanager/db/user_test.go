package db

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"github.com/stretchr/testify/suite"
)

type AddAdminTestSuite struct {
	*types.DatabaseSuite
}

func TestUser(t *testing.T) {
	s := types.NewDatabaseSuite(&api.TbUser{})
	suite.Run(t, &AddAdminTestSuite{DatabaseSuite: s})
}

func (suite *AddAdminTestSuite) TestUser() {
	db := suite.DB()
	iamdb := New()

	userAdmin := iamapi.TbUser{
		Username: "admin",
		Password: "admin",
	}

	err := iamdb.CreateUser(db, &userAdmin)
	suite.Nil(err)

	_, err = iamdb.GetUser(db, "admin")
	suite.Nil(err)
}
