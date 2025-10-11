//go:build test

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

// TestListMetricsWithoutLimit 测试不带限制的查询所有记录
func (suite *MetricsServiceRepoSuite) TestListMetricsWithoutLimit() {
	trainID := types.NewUUID()

	// 创建测试数据
	metrics := make([]entity.TrainMetricsDetailEntity, 5)
	for i := 0; i < 5; i++ {
		metrics[i] = entity.TrainMetricsDetailEntity{
			TrainID:       trainID,
			Step:          int32(i + 1),
			MetricsDetail: []byte("{\"loss\": 0." + string(rune(5-i+'0')) + "}"),
		}
	}

	// 批量创建
	err := suite.repo.CreateBatch(context.Background(), suite.DB(), &metrics)
	suite.Nil(err)

	// 查询所有记录
	retrievedMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
	})
	suite.Nil(err)
	suite.Equal(5, len(retrievedMetrics))

	// 验证按step排序
	for i := 0; i < 5; i++ {
		suite.Equal(int32(i+1), retrievedMetrics[i].Step)
	}
}

// TestListMetricsWithZeroCount 测试Count为0的情况
func (suite *MetricsServiceRepoSuite) TestListMetricsWithZeroCount() {
	trainID := types.NewUUID()

	// 创建测试数据
	metrics := entity.TrainMetricsDetailEntity{
		TrainID:       trainID,
		Step:          1,
		MetricsDetail: []byte("{\"loss\": 0.5}"),
	}

	// 创建记录
	err := suite.repo.CreateBatch(context.Background(), suite.DB(), &[]entity.TrainMetricsDetailEntity{metrics})
	suite.Nil(err)

	// 查询Count为0的记录（应该返回所有记录）
	retrievedMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
		Count:   0,
	})
	suite.Nil(err)
	suite.Equal(1, len(retrievedMetrics))
	suite.Equal(int32(1), retrievedMetrics[0].Step)
}

// TestListMetricsWithStepRange 测试步骤范围查询的各种情况
func (suite *MetricsServiceRepoSuite) TestListMetricsWithStepRange() {
	trainID := types.NewUUID()

	// 创建测试数据
	metrics := make([]entity.TrainMetricsDetailEntity, 5)
	for i := 0; i < 5; i++ {
		metrics[i] = entity.TrainMetricsDetailEntity{
			TrainID:       trainID,
			Step:          int32(i + 1),
			MetricsDetail: []byte("{\"loss\": 0." + string(rune(5-i+'0')) + "}"),
		}
	}

	// 批量创建
	err := suite.repo.CreateBatch(context.Background(), suite.DB(), &metrics)
	suite.Nil(err)

	// 测试范围查询 - 包含所有记录
	minStep := float32(1)
	maxStep := float32(5)
	rangeMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
		MinStep: &minStep,
		MaxStep: &maxStep,
	})
	suite.Nil(err)
	suite.Equal(5, len(rangeMetrics))

	// 测试范围查询 - 部分记录
	minStep = 2
	maxStep = 4
	rangeMetrics, err = suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
		MinStep: &minStep,
		MaxStep: &maxStep,
	})
	suite.Nil(err)
	suite.Equal(3, len(rangeMetrics))
	suite.Equal(int32(2), rangeMetrics[0].Step)
	suite.Equal(int32(3), rangeMetrics[1].Step)
	suite.Equal(int32(4), rangeMetrics[2].Step)

	// 测试范围查询 - 无匹配记录
	minStep = 10
	maxStep = 20
	rangeMetrics, err = suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
		MinStep: &minStep,
		MaxStep: &maxStep,
	})
	suite.Nil(err)
	suite.Equal(0, len(rangeMetrics))
}

// TestCreateBatchEmpty 测试创建空批次
func (suite *MetricsServiceRepoSuite) TestCreateBatchEmpty() {
	// 创建空批次
	err := suite.repo.CreateBatch(context.Background(), suite.DB(), &[]entity.TrainMetricsDetailEntity{})
	suite.Nil(err)
}

// TestListMetricsNonExistentTrainID 测试查询不存在的TrainID
func (suite *MetricsServiceRepoSuite) TestListMetricsNonExistentTrainID() {
	trainID := types.NewUUID()

	// 查询不存在的TrainID
	retrievedMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
	})
	suite.Nil(err)
	suite.Equal(0, len(retrievedMetrics))
}

// TestListMetricsWithNegativeCount 测试Count为负数的情况
func (suite *MetricsServiceRepoSuite) TestListMetricsWithNegativeCount() {
	trainID := types.NewUUID()

	// 创建测试数据
	metrics := make([]entity.TrainMetricsDetailEntity, 5)
	for i := 0; i < 5; i++ {
		metrics[i] = entity.TrainMetricsDetailEntity{
			TrainID:       trainID,
			Step:          int32(i + 1),
			MetricsDetail: []byte("{\"loss\": 0." + string(rune(5-i+'0')) + "}"),
		}
	}

	// 批量创建
	err := suite.repo.CreateBatch(context.Background(), suite.DB(), &metrics)
	suite.Nil(err)

	// 查询Count为负数的记录（应该返回所有记录）
	retrievedMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
		Count:   -1,
	})
	suite.Nil(err)
	suite.Equal(5, len(retrievedMetrics))
}

// TestListMetricsWithMinStepGreaterThanMaxStep 测试MinStep大于MaxStep的情况
func (suite *MetricsServiceRepoSuite) TestListMetricsWithMinStepGreaterThanMaxStep() {
	trainID := types.NewUUID()

	// 创建测试数据
	metrics := entity.TrainMetricsDetailEntity{
		TrainID:       trainID,
		Step:          5,
		MetricsDetail: []byte("{\"loss\": 0.5}"),
	}

	// 创建记录
	err := suite.repo.CreateBatch(context.Background(), suite.DB(), &[]entity.TrainMetricsDetailEntity{metrics})
	suite.Nil(err)

	// 查询MinStep大于MaxStep的记录（应该返回空结果）
	minStep := float32(10)
	maxStep := float32(5)
	rangeMetrics, err := suite.repo.ListMetrics(context.Background(), suite.DB(), common.TrainMetricsQueryParams{
		TrainID: trainID,
		MinStep: &minStep,
		MaxStep: &maxStep,
	})
	suite.Nil(err)
	suite.Equal(0, len(rangeMetrics))
}

// TestCreateBatchNilSlice 测试创建nil切片
func (suite *MetricsServiceRepoSuite) TestCreateBatchNilSlice() {
	// 创建nil切片
	err := suite.repo.CreateBatch(context.Background(), suite.DB(), nil)
	suite.NotNil(err) // gorm会返回错误
}
