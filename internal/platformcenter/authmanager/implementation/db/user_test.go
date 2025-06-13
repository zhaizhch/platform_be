package db

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/implementation/api"

	"github.com/stretchr/testify/suite"
)

type AddAdminTestSuite struct {
	*types.DatabaseSuite
}

func TestUser(t *testing.T) {
	s := types.NewDatabaseSuite(&TbUser{})
	suite.Run(t, &AddAdminTestSuite{DatabaseSuite: s})
}

func (suite *AddAdminTestSuite) TestUser() {
	db := suite.DB()
	iamdb := New()

	userAdmin := iamapi.User{
		Username: "admin",
		Password: "admin",
	}

	_, err := iamdb.CreateUser(db, &userAdmin)
	suite.Nil(err)

	_, err = iamdb.GetUser(db, "admin")
	suite.Nil(err)
}
