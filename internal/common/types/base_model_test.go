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
	assert.NotNil(t, user.CreatedAt)
	assert.NotNil(t, user.UpdatedAt)
	uodated_at := user.UpdatedAt
	assert.Equal(t, false, user.DeletedAt.Valid)
	t.Logf("created: %#v", user)

	// update
	user.Name = "lisi"
	err = db.Updates(user).Error
	assert.Nil(t, err)
	assert.Equal(t, "lisi", user.Name)
	assert.NotNil(t, user.UpdatedAt)
	assert.NotEqual(t, uodated_at, user.UpdatedAt)
	assert.Equal(t, false, user.DeletedAt.Valid)
	t.Logf("updated: %#v", user)

	// soft delete
	err = db.Delete(user).Error
	assert.Nil(t, err)
	assert.Equal(t, true, user.DeletedAt.Valid)
	content, err := json.Marshal(user)
	assert.Nil(t, err)
	t.Logf("deleted: %s", content)

	var user2 User
	db.Where("name = lisi").Find(&user2)
	assert.Equal(t, int64(0), db.RowsAffected)
}
