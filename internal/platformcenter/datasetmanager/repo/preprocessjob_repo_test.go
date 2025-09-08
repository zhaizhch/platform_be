package repo

import (
	"context"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"github.com/stretchr/testify/suite"
	"gorm.io/datatypes"
)

type PreprocessJobRepoSuite struct {
	*types.DatabaseSuite
	repo PreprocessJobRepoInterface
}

func TestPreprocessJobRepo(t *testing.T) {
	s := &PreprocessJobRepoSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.PreprocessJob{},
		),
	}
	suite.Run(t, s)
}

func (suite *PreprocessJobRepoSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.repo = NewPreprocessJobRepository()
}

func (suite *PreprocessJobRepoSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

// createTestPreprocessJob creates a test preprocess job for testing
func (suite *PreprocessJobRepoSuite) createTestPreprocessJob() *api.PreprocessJob {
	now := time.Now()
	totalSize := int64(4294967296)

	return &api.PreprocessJob{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		Name:            "test-preprocess-job",
		StartedAt:       &now,
		CompletedAt:     &now,
		CreatorID:       1001,
		ClusterID:       types.NewUUID(),
		OrganizationID:  types.NewUUID(),
		ProjectID:       types.NewUUID(),
		DatasetID:       types.NewUUID(),
		VersionID:       types.NewUUID(),
		TargetVersionID: types.NewUUID(),
		Status:          api.PreprocessStatusSuccess,
		Category:        api.DatasetCategoryLLMFT,
		Format:          api.DatasetFormatAlpacaFT,
		Purpose:         "TRAINING",
		ComputingQuotaItem: datatypes.JSON(
			`{"computing_resource_spec": {"machine_model": "A100", "accelerator_count": 8}}`,
		),
		QueueID:        types.NewUUID(),
		JobStatus:      "COMPLETED",
		PreprocessMsg:  "Preprocessing completed successfully",
		InputSizeBytes: 2147483648,
		TotalSizeBytes: &totalSize,
	}
}

func (suite *PreprocessJobRepoSuite) TestGetByID_Success() {
	ctx := context.Background()

	// Create a test preprocess job
	testJob := suite.createTestPreprocessJob()

	// Insert the job directly into the database
	err := suite.DB().Create(testJob).Error
	suite.NoError(err)
	suite.NotEmpty(testJob.ID)

	// Test GetByID
	result, err := suite.repo.GetByID(ctx, suite.DB(), testJob.ID)

	// Assertions
	suite.NoError(err)
	suite.NotNil(result)
	suite.Equal(testJob.ID, result.ID)
	suite.Equal(testJob.Name, result.Name)
	suite.Equal(testJob.Status, result.Status)
	suite.Equal(testJob.Category, result.Category)
	suite.Equal(testJob.Format, result.Format)
	suite.Equal(testJob.Purpose, result.Purpose)
	suite.Equal(testJob.CreatorID, result.CreatorID)
	suite.Equal(testJob.DatasetID, result.DatasetID)
	suite.Equal(testJob.VersionID, result.VersionID)
	suite.Equal(testJob.TargetVersionID, result.TargetVersionID)
	suite.Equal(testJob.ClusterID, result.ClusterID)
	suite.Equal(testJob.OrganizationID, result.OrganizationID)
	suite.Equal(testJob.ProjectID, result.ProjectID)
	suite.Equal(testJob.QueueID, result.QueueID)
	suite.Equal(testJob.JobStatus, result.JobStatus)
	suite.Equal(testJob.PreprocessMsg, result.PreprocessMsg)
	suite.Equal(testJob.InputSizeBytes, result.InputSizeBytes)
	suite.Equal(testJob.TotalSizeBytes, result.TotalSizeBytes)
	suite.Equal(string(testJob.ComputingQuotaItem), string(result.ComputingQuotaItem))

	// Verify timestamp fields
	suite.NotZero(result.CreatedAt)
	suite.NotZero(result.UpdatedAt)
	suite.Equal(testJob.StartedAt.Unix(), result.StartedAt.Unix())
	suite.Equal(testJob.CompletedAt.Unix(), result.CompletedAt.Unix())
}

func (suite *PreprocessJobRepoSuite) TestGetByID_NotFound() {
	ctx := context.Background()

	// Use a non-existent UUID
	nonExistentID := types.NewUUID()

	// Test GetByID with non-existent ID
	result, err := suite.repo.GetByID(ctx, suite.DB(), nonExistentID)

	// Assertions
	suite.Error(err)
	suite.Nil(result)
	suite.Contains(err.Error(), "record not found")
}
