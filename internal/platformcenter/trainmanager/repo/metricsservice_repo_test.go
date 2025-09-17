package repo

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"github.com/stretchr/testify/suite"
	"gorm.io/datatypes"
)

type MetricsServiceRepoSuite struct {
	*types.DatabaseSuite
	repo MetricsServiceInterface
}

func TestMetricsServiceRepo(t *testing.T) {
	s := &MetricsServiceRepoSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&entity.TrainMetricsDetailEntity{},
		),
	}
	suite.Run(t, s)
}

func (suite *MetricsServiceRepoSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.repo = NewMetricsServiceRepo()
}

func (suite *MetricsServiceRepoSuite) TestMetricsServiceCRUD() {
	trainID := types.NewUUID()

	metrics1 := entity.TrainMetricsDetailEntity{
		TrainID:       trainID,
		Step:          1,
		MetricsDetail: datatypes.JSON("{\"loss\": 0.5, \"accuracy\": 0.8}"),
	}

	metrics2 := entity.TrainMetricsDetailEntity{
		TrainID:       trainID,
		Step:          2,
		MetricsDetail: datatypes.JSON("{\"loss\": 0.3, \"accuracy\": 0.85}"),
	}

	// Create batch metrics
	err := suite.repo.CreateBatch(
		context.Background(),
		suite.DB(),
		&[]entity.TrainMetricsDetailEntity{metrics2, metrics1},
	)
	suite.Nil(err)

	// List metrics by train ID using new ListMetrics method
	retrievedMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
	})
	suite.Nil(err)
	suite.Equal(2, len(retrievedMetrics))

	// Check if metrics are sorted by step
	suite.Equal(int32(1), retrievedMetrics[0].Step)
	suite.Equal(int32(2), retrievedMetrics[1].Step)

	// List metrics by train ID with limit using new ListMetrics method
	limitMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
		Count:   2,
	})
	suite.Nil(err)
	suite.Equal(2, len(limitMetrics))
	suite.Equal(int32(1), limitMetrics[0].Step)
	suite.Equal(int32(2), limitMetrics[1].Step)

	// List metrics by train ID and step range using new ListMetrics method
	minStep := float32(2)
	maxStep := float32(3)
	rangeMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
		MinStep: &minStep,
		MaxStep: &maxStep,
	})
	suite.Nil(err)
	suite.Equal(1, len(rangeMetrics)) // 只有step=2的记录在范围内
	suite.Equal(int32(2), rangeMetrics[0].Step)

	// Verify metrics data
	suite.Equal(datatypes.JSON("{\"loss\": 0.5, \"accuracy\": 0.8}"), retrievedMetrics[0].MetricsDetail)
	suite.Equal(datatypes.JSON("{\"loss\": 0.3, \"accuracy\": 0.85}"), retrievedMetrics[1].MetricsDetail)
}
