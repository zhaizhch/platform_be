package repo

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type TrainServiceRepoSuite struct {
	*types.DatabaseSuite
	repo TrainServiceRepoInterface
}

func TestTrainServiceRepo(t *testing.T) {
	s := &TrainServiceRepoSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&entity.TrainDetailEntity{},
		),
	}
	suite.Run(t, s)
}

func (suite *TrainServiceRepoSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.repo = NewTrainServiceRepo()
}

func (suite *TrainServiceRepoSuite) TestTrainServiceCRUD() {
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	organizationID := types.NewUUID()

	trainTask := &entity.TrainDetailEntity{
		TrainID:        trainID,
		Name:           "test_train_task",
		FineTuneType:   "sft",
		TrainFramework: "pytorch",
		ProjectID:      projectID,
		OrganizationID: organizationID,
		UserID:         1,
		TrainStatus:    1,
		Version:        1, // 添加版本字段
	}

	// Create train task
	err := suite.repo.Add(context.Background(), suite.DB(), trainTask)
	suite.Nil(err)

	// Get train task
	retrievedTask, err := suite.repo.Get(context.Background(), suite.DB(), trainID)
	suite.Nil(err)
	suite.NotNil(retrievedTask)
	suite.Equal(trainID, retrievedTask.TrainID)
	suite.Equal("test_train_task", retrievedTask.Name)

	// Update train task
	trainTask.Name = "updated_train_task"
	trainTask.TrainFramework = "tensorflow"
	trainTask.Version = 2 // 更新版本号
	err = suite.repo.Update(context.Background(), suite.DB(), trainTask)
	suite.Nil(err)

	// Get updated train task
	updatedTask, err := suite.repo.Get(context.Background(), suite.DB(), trainID)
	suite.Nil(err)
	suite.Equal("updated_train_task", updatedTask.Name)
	suite.Equal("tensorflow", updatedTask.TrainFramework)

	// List train tasks
	tasks, total, err := suite.repo.List(context.Background(), suite.DB(), &common.TrainServiceQueryParams{})
	suite.Nil(err)
	suite.Equal(int64(1), total)
	suite.Equal(1, len(tasks))
	suite.Equal("updated_train_task", tasks[0].Name)

	// Count train tasks
	count, err := suite.repo.Count(context.Background(), suite.DB(), &common.TrainServiceQueryParams{})
	suite.Nil(err)
	suite.Equal(int64(1), count)

	// Delete train task
	trainTask.Version = 3 // 更新版本号
	err = suite.repo.Delete(context.Background(), suite.DB(), trainTask)
	suite.Nil(err)

	// Verify deletion
	_, err = suite.repo.Get(context.Background(), suite.DB(), trainID)
	suite.NotNil(err)
	suite.True(errors.Is(err, gorm.ErrRecordNotFound))
}

func (suite *TrainServiceRepoSuite) TestTrainServiceQueryWithFilters() {
	trainID1 := types.NewUUID()
	trainID2 := types.NewUUID()
	projectID := types.NewUUID()
	organizationID := types.NewUUID()

	trainTask1 := &entity.TrainDetailEntity{
		TrainID:        trainID1,
		Name:           "train_task_1",
		FineTuneType:   "sft",
		TrainFramework: "pytorch",
		ProjectID:      projectID,
		OrganizationID: organizationID,
		UserID:         1,
		TrainStatus:    1,
		Version:        1, // 添加版本字段
	}

	trainTask2 := &entity.TrainDetailEntity{
		TrainID:        trainID2,
		Name:           "train_task_2",
		FineTuneType:   "pretrain",
		TrainFramework: "tensorflow",
		ProjectID:      projectID,
		OrganizationID: organizationID,
		UserID:         2,
		TrainStatus:    2,
		Version:        1, // 添加版本字段
	}

	// Create train tasks
	err := suite.repo.Add(context.Background(), suite.DB(), trainTask1)
	suite.Nil(err)
	err = suite.repo.Add(context.Background(), suite.DB(), trainTask2)
	suite.Nil(err)

	// Test name fuzzy query
	tasks, total, err := suite.repo.List(context.Background(), suite.DB(), &common.TrainServiceQueryParams{
		BaseQueryParams: common.BaseQueryParams{
			Name: "train_task",
		},
	})
	suite.Nil(err)
	suite.Equal(int64(2), total)
	suite.Equal(2, len(tasks))

	// Test exact name query
	tasks, total, err = suite.repo.List(context.Background(), suite.DB(), &common.TrainServiceQueryParams{
		BaseQueryParams: common.BaseQueryParams{
			Name: "train_task_1",
		},
	})
	suite.Nil(err)
	suite.Equal(int64(1), total)
	suite.Equal(1, len(tasks))
	suite.Equal("train_task_1", tasks[0].Name)

	// Test fine tune type filter
	tasks, total, err = suite.repo.List(context.Background(), suite.DB(), &common.TrainServiceQueryParams{
		FineTuneType: "sft",
	})
	suite.Nil(err)
	suite.Equal(int64(1), total)
	suite.Equal(1, len(tasks))
	suite.Equal("train_task_1", tasks[0].Name)

	// Test train framework filter
	tasks, total, err = suite.repo.List(context.Background(), suite.DB(), &common.TrainServiceQueryParams{
		TrainFramework: "tensorflow",
	})
	suite.Nil(err)
	suite.Equal(int64(1), total)
	suite.Equal(1, len(tasks))
	suite.Equal("train_task_2", tasks[0].Name)

	// Test state filter
	tasks, total, err = suite.repo.List(context.Background(), suite.DB(), &common.TrainServiceQueryParams{
		BaseQueryParams: common.BaseQueryParams{
			States: []int{1},
		},
	})
	suite.Nil(err)
	suite.Equal(int64(1), total)
	suite.Equal(1, len(tasks))
	suite.Equal("train_task_1", tasks[0].Name)

	// Test multiple states filter
	tasks, total, err = suite.repo.List(context.Background(), suite.DB(), &common.TrainServiceQueryParams{
		BaseQueryParams: common.BaseQueryParams{
			States: []int{1, 2},
		},
	})
	suite.Nil(err)
	suite.Equal(int64(2), total)
	suite.Equal(2, len(tasks))

	// Test combined filters
	tasks, total, err = suite.repo.List(context.Background(), suite.DB(), &common.TrainServiceQueryParams{
		FineTuneType:   "sft",
		TrainFramework: "pytorch",
		BaseQueryParams: common.BaseQueryParams{
			States: []int{1},
			Name:   "train_task_1",
		},
	})
	suite.Nil(err)
	suite.Equal(int64(1), total)
	suite.Equal(1, len(tasks))
	suite.Equal("train_task_1", tasks[0].Name)
}

func (suite *TrainServiceRepoSuite) TestGetLite() {
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	organizationID := types.NewUUID()

	trainTask := &entity.TrainDetailEntity{
		TrainID:        trainID,
		Name:           "test_train_task",
		Description:    "test description",
		FineTuneType:   "sft",
		TrainFramework: "pytorch",
		ProjectID:      projectID,
		OrganizationID: organizationID,
		UserID:         1,
		TrainStatus:    1,
		Version:        1,
	}

	// Create train task
	err := suite.repo.Add(context.Background(), suite.DB(), trainTask)
	suite.Nil(err)

	// GetLite train task
	retrievedTask, err := suite.repo.GetLite(context.Background(), suite.DB(), trainID)
	suite.Nil(err)
	suite.NotNil(retrievedTask)
	suite.Equal(trainID, retrievedTask.TrainID)
	suite.Equal(int64(1), retrievedTask.UserID)
	suite.Equal(int32(1), retrievedTask.TrainStatus)
	suite.Equal(1, retrievedTask.Version)
	// 确保只有指定字段被查询出来
	suite.Empty(retrievedTask.Name)
	suite.Empty(retrievedTask.Description)
}

func (suite *TrainServiceRepoSuite) TestGetLiteNotFound() {
	trainID := types.NewUUID()

	// Try to get a non-existent train task with GetLite
	_, err := suite.repo.GetLite(context.Background(), suite.DB(), trainID)
	suite.NotNil(err)
	suite.True(errors.Is(err, gorm.ErrRecordNotFound))
}
