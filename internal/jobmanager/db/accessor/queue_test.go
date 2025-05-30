package accessor

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/suite"
)

type QueueInfoTestSuite struct {
	*types.DatabaseSuite
}

func TestQueueInfo(t *testing.T) {
	s := types.NewDatabaseSuite(&api.QueueInfo{})
	suite.Run(t, &QueueInfoTestSuite{DatabaseSuite: s})
}

func (suite *QueueInfoTestSuite) TestQueueInfo() {
	db := suite.DB()
	accessor := New()

	queueID1 := types.NewUUID()
	queueID2 := types.NewUUID()
	queueID3 := types.NewUUID()

	info1 := &api.QueueInfo{
		BaseModel: types.BaseModel{
			ID:        queueID1,
			CreatedAt: types.Datetime(time.Now().UnixMilli()),
		},
		NativeClusterName: "test",
	}

	err := accessor.CreateQueueInfo(db, info1)
	suite.Nil(err)

	info2 := &api.QueueInfo{
		BaseModel: types.BaseModel{
			ID:        queueID2,
			CreatedAt: types.Datetime(time.Now().UnixMilli()),
		},
		NativeClusterName: "test",
	}

	err = accessor.CreateQueueInfo(db, info2)
	suite.Nil(err)

	info3 := &api.QueueInfo{
		BaseModel: types.BaseModel{
			ID:        queueID3,
			CreatedAt: types.Datetime(time.Now().UnixMilli()),
		},
		NativeClusterName: "test",
	}

	err = accessor.CreateQueueInfo(db, info3)
	suite.Nil(err)
}
