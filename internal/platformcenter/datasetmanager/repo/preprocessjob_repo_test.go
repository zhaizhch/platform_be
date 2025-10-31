//go:build test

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
		Status:          1,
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

// TestBatchGetByID_Success tests the BatchGetByID method with existing IDs
func (suite *PreprocessJobRepoSuite) TestBatchGetByID_Success() {
	ctx := context.Background()

	// Create test preprocess jobs
	testJob1 := suite.createTestPreprocessJob()
	testJob2 := suite.createTestPreprocessJob()

	// Insert the jobs directly into the database
	err1 := suite.DB().Create(testJob1).Error
	suite.NoError(err1)
	suite.NotEmpty(testJob1.ID)

	err2 := suite.DB().Create(testJob2).Error
	suite.NoError(err2)
	suite.NotEmpty(testJob2.ID)

	// Test BatchGetByID with existing IDs
	ids := []types.UUID{testJob1.ID, testJob2.ID}
	results, err := suite.repo.BatchGetByID(ctx, suite.DB(), ids)

	// Assertions
	suite.NoError(err)
	suite.NotNil(results)
	suite.Equal(2, len(results))

	// Check first job
	suite.Equal(testJob1.ID, results[0].ID)
	suite.Equal(testJob1.Name, results[0].Name)
	suite.Equal(testJob1.Status, results[0].Status)
	suite.Equal(testJob1.Category, results[0].Category)
	suite.Equal(testJob1.Format, results[0].Format)
	suite.Equal(testJob1.Purpose, results[0].Purpose)
	suite.Equal(testJob1.CreatorID, results[0].CreatorID)
	suite.Equal(testJob1.DatasetID, results[0].DatasetID)
	suite.Equal(testJob1.VersionID, results[0].VersionID)
	suite.Equal(testJob1.TargetVersionID, results[0].TargetVersionID)
	suite.Equal(testJob1.ClusterID, results[0].ClusterID)
	suite.Equal(testJob1.OrganizationID, results[0].OrganizationID)
	suite.Equal(testJob1.ProjectID, results[0].ProjectID)
	suite.Equal(testJob1.QueueID, results[0].QueueID)
	suite.Equal(testJob1.JobStatus, results[0].JobStatus)
	suite.Equal(testJob1.PreprocessMsg, results[0].PreprocessMsg)
	suite.Equal(testJob1.InputSizeBytes, results[0].InputSizeBytes)
	suite.Equal(testJob1.TotalSizeBytes, results[0].TotalSizeBytes)
	suite.Equal(string(testJob1.ComputingQuotaItem), string(results[0].ComputingQuotaItem))

	// Check second job
	suite.Equal(testJob2.ID, results[1].ID)
	suite.Equal(testJob2.Name, results[1].Name)
	suite.Equal(testJob2.Status, results[1].Status)
	suite.Equal(testJob2.Category, results[1].Category)
	suite.Equal(testJob2.Format, results[1].Format)
	suite.Equal(testJob2.Purpose, results[1].Purpose)
	suite.Equal(testJob2.CreatorID, results[1].CreatorID)
	suite.Equal(testJob2.DatasetID, results[1].DatasetID)
	suite.Equal(testJob2.VersionID, results[1].VersionID)
	suite.Equal(testJob2.TargetVersionID, results[1].TargetVersionID)
	suite.Equal(testJob2.ClusterID, results[1].ClusterID)
	suite.Equal(testJob2.OrganizationID, results[1].OrganizationID)
	suite.Equal(testJob2.ProjectID, results[1].ProjectID)
	suite.Equal(testJob2.QueueID, results[1].QueueID)
	suite.Equal(testJob2.JobStatus, results[1].JobStatus)
	suite.Equal(testJob2.PreprocessMsg, results[1].PreprocessMsg)
	suite.Equal(testJob2.InputSizeBytes, results[1].InputSizeBytes)
	suite.Equal(testJob2.TotalSizeBytes, results[1].TotalSizeBytes)
	suite.Equal(string(testJob2.ComputingQuotaItem), string(results[1].ComputingQuotaItem))
}

// TestBatchGetByID_PartialFound tests the BatchGetByID method with a mix of existing and non-existing IDs
func (suite *PreprocessJobRepoSuite) TestBatchGetByID_PartialFound() {
	ctx := context.Background()

	// Create a test preprocess job
	testJob := suite.createTestPreprocessJob()

	// Insert the job directly into the database
	err := suite.DB().Create(testJob).Error
	suite.NoError(err)
	suite.NotEmpty(testJob.ID)

	// Test BatchGetByID with one existing ID and one non-existing ID
	existingID := testJob.ID
	nonExistentID := types.NewUUID()
	ids := []types.UUID{existingID, nonExistentID}
	results, err := suite.repo.BatchGetByID(ctx, suite.DB(), ids)

	// Assertions
	suite.NoError(err)
	suite.NotNil(results)
	suite.Equal(1, len(results)) // Only one result should be returned
	suite.Equal(testJob.ID, results[0].ID)
}

// TestBatchGetByID_EmptyList tests the BatchGetByID method with an empty ID list
func (suite *PreprocessJobRepoSuite) TestBatchGetByID_EmptyList() {
	ctx := context.Background()

	// Test BatchGetByID with empty ID list
	ids := []types.UUID{}
	results, err := suite.repo.BatchGetByID(ctx, suite.DB(), ids)

	// Assertions
	suite.NoError(err)
	suite.NotNil(results)
	suite.Equal(0, len(results))
}

// TestBatchGetByID_NoneFound tests the BatchGetByID method with all non-existing IDs
func (suite *PreprocessJobRepoSuite) TestBatchGetByID_NoneFound() {
	ctx := context.Background()

	// Test BatchGetByID with non-existing IDs
	nonExistentID1 := types.NewUUID()
	nonExistentID2 := types.NewUUID()
	ids := []types.UUID{nonExistentID1, nonExistentID2}
	results, err := suite.repo.BatchGetByID(ctx, suite.DB(), ids)

	// Assertions
	suite.NoError(err)
	suite.NotNil(results)
	suite.Equal(0, len(results))
}

// TestBatchUpdateStatus_Success tests the BatchUpdateStatus method
func (suite *PreprocessJobRepoSuite) TestBatchUpdateStatus_Success() {
	ctx := context.Background()

	// Create test preprocess jobs with initial status
	testJob1 := suite.createTestPreprocessJob()
	testJob1.Status = types.Init
	testJob2 := suite.createTestPreprocessJob()
	testJob2.Status = types.Init

	// Insert the jobs directly into the database
	err1 := suite.DB().Create(testJob1).Error
	suite.NoError(err1)
	suite.NotEmpty(testJob1.ID)

	err2 := suite.DB().Create(testJob2).Error
	suite.NoError(err2)
	suite.NotEmpty(testJob2.ID)

	// Test BatchUpdateStatus to change status to Running
	ids := []types.UUID{testJob1.ID, testJob2.ID}
	result, err := suite.repo.BatchUpdateStatus(ctx, suite.DB(), ids, types.Running)

	// Assertions
	suite.NoError(err)
	suite.NotNil(result)
	suite.True(result.AllSuccess)
	suite.Equal(0, len(result.Failures))

	// Verify the statuses were updated in the database
	var updatedJob1 api.PreprocessJob
	err = suite.DB().Where("id = ?", testJob1.ID).First(&updatedJob1).Error
	suite.NoError(err)
	suite.Equal(types.Running, updatedJob1.Status)

	var updatedJob2 api.PreprocessJob
	err = suite.DB().Where("id = ?", testJob2.ID).First(&updatedJob2).Error
	suite.NoError(err)
	suite.Equal(types.Running, updatedJob2.Status)
}

// TestBatchUpdateStatus_PartialFailure tests the BatchUpdateStatus method with some invalid IDs
func (suite *PreprocessJobRepoSuite) TestBatchUpdateStatus_PartialFailure() {
	ctx := context.Background()

	// Create a test preprocess job
	testJob := suite.createTestPreprocessJob()
	testJob.Status = types.Init

	// Insert the job directly into the database
	err := suite.DB().Create(testJob).Error
	suite.NoError(err)
	suite.NotEmpty(testJob.ID)

	// Test BatchUpdateStatus with one existing ID and one non-existing ID
	existingID := testJob.ID
	nonExistentID := types.NewUUID()
	ids := []types.UUID{existingID, nonExistentID}
	result, err := suite.repo.BatchUpdateStatus(ctx, suite.DB(), ids, types.Running)

	// Assertions
	suite.NoError(err)
	suite.NotNil(result)
	suite.False(result.AllSuccess)       // Should not be all success due to one invalid ID
	suite.Equal(1, len(result.Failures)) // One failure expected
}

// TestBatchUpdateStatus_EmptyList tests the BatchUpdateStatus method with an empty ID list
func (suite *PreprocessJobRepoSuite) TestBatchUpdateStatus_EmptyList() {
	ctx := context.Background()

	// Test BatchUpdateStatus with empty ID list
	ids := []types.UUID{}
	result, err := suite.repo.BatchUpdateStatus(ctx, suite.DB(), ids, types.Running)

	// Assertions
	suite.NoError(err)
	suite.Nil(result) // Should return nil result for empty list
}
