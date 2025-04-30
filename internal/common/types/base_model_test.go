package types

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type User struct {
	BaseModel `json:",inline"`
	Name      string `json:"name"`
}

func (User) TableName() string {
	return "user"
}

type BaseModelSuite struct {
	*DatabaseSuite
}

func TestBaseModel(t *testing.T) {
	s := NewDatabaseSuite(&User{})
	suite.Run(t, &BaseModelSuite{DatabaseSuite: s})
}

func (suite *BaseModelSuite) TestBaseModel() {
	var err error
	db := suite.db
	t := suite.T()
	user := &User{
		Name: "zhangsan",
	}

	// create
	err = db.Create(user).Error
	assert.Nil(t, err)
	assert.Equal(t, "zhangsan", user.Name)
	assert.NotEqual(t, UUID{}.String(), user.ID)
	assert.Greater(t, int64(user.CreatedTime), int64(0))
	t.Logf("created: %#v", user)

	// update
	user.Name = "lisi"
	err = db.Updates(user).Error
	assert.Nil(t, err)
	assert.Equal(t, "lisi", user.Name)
	assert.Greater(t, int64(user.UpdatedTime), int64(0))
	t.Logf("updated: %#v", user)

	// soft delete
	err = db.Delete(user).Error
	assert.Nil(t, err)
	assert.Greater(t, int64(user.DeletedTime), int64(0))
	content, err := json.Marshal(user)
	assert.Nil(t, err)
	t.Logf("deleted: %s", content)
}
