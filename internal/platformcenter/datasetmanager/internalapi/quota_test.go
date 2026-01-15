package internalapi

import (
	"regexp"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	gorm_driver "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}

	dialector := gorm_driver.New(gorm_driver.Config{
		Conn:       sqlDB,
		DriverName: "postgres",
	})

	db, err := gorm.Open(dialector, &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open gorm with sqlmock: %v", err)
	}

	return db, mock
}

func TestGetDatasetVersionQuotaUsage(t *testing.T) {
	db, mock := setupMockDB(t)
	defer func() {
		dbInstance, _ := db.DB()
		_ = dbInstance.Close()
	}()

	// Query regex matching the one in the repository
	// Note: checking for key parts of the select and joins
	expectedQuery := regexp.QuoteMeta(`SELECT dataset_version.id, 
		dataset_version.dataset_id,
		dataset_version.total_size_bytes, 
		dataset_version.input_size_bytes, 
		dataset_version.import_method, 
		dataset_version.status,
		dataset_version.extra_info,
		dataset.organization_id, 
		dataset.project_id,
		dataset.owner_id,
		dataset.owner_type FROM "dataset_version" LEFT JOIN dataset ON dataset_version.dataset_id = dataset.id WHERE dataset_version.deleted_at IS NULL`)

	// Define columns for mock rows
	columns := []string{
		"id", "dataset_id", "total_size_bytes", "input_size_bytes",
		"import_method", "status", "extra_info",
		"organization_id", "project_id", "owner_id", "owner_type",
	}

	testCases := []struct {
		name           string
		mockSetup      func()
		expectedResult DatasetVersionQuotaUsageResult
		expectError    bool
	}{
		{
			name: "Success with mixed scenarios",
			mockSetup: func() {
				rows := sqlmock.NewRows(columns).
					// Case 1: Preprocess, quota_allocated=true, TotalBytes != nil
					AddRow("v1", "d1", 1000, 500, types.DatasetImportMethodPreprocess, "AVAILABLE",
						`{"quota_allocated": true}`, "org1", "proj1", 101, 1).
					// Case 2: Preprocess, quota_allocated=true, TotalBytes = nil (use input)
					AddRow("v2", "d2", nil, 600, types.DatasetImportMethodPreprocess, "AVAILABLE",
						`{"quota_allocated": true}`, "org1", "proj1", 101, 1).
					// Case 3: Preprocess, quota_allocated=false/missing (should be ignored)
					AddRow("v3", "d3", 2000, 200, types.DatasetImportMethodPreprocess, "AVAILABLE",
						`{}`, "org1", "proj1", 101, 1).
					// Case 4: Upload, TotalBytes != nil
					AddRow("v4", "d4", 3000, 0, types.DatasetImportMethodUpload, "AVAILABLE",
						nil, "org1", "proj1", 101, 1).
					// Case 5: Upload, TotalBytes = nil (use input)
					AddRow("v5", "d5", nil, 4000, types.DatasetImportMethodUpload, "AVAILABLE",
						nil, "org1", "proj1", 101, 1)

				mock.ExpectQuery(expectedQuery).WillReturnRows(rows)
			},
			expectedResult: DatasetVersionQuotaUsageResult{
				ActiveVersions: []DatasetVersionQuotaUsageInfo{
					{
						DatasetID:      "d1",
						VersionID:      "v1",
						TotalSize:      1000,
						Status:         "AVAILABLE",
						OwnerID:        101,
						OwnerType:      "user",
						OrganizationID: "org1",
						ProjectID:      "proj1",
					},
					{
						DatasetID:      "d2",
						VersionID:      "v2",
						TotalSize:      600,
						Status:         "AVAILABLE",
						OwnerID:        101,
						OwnerType:      "user",
						OrganizationID: "org1",
						ProjectID:      "proj1",
					},
					{
						DatasetID:      "d4",
						VersionID:      "v4",
						TotalSize:      3000,
						Status:         "AVAILABLE",
						OwnerID:        101,
						OwnerType:      "user",
						OrganizationID: "org1",
						ProjectID:      "proj1",
					},
					{
						DatasetID:      "d5",
						VersionID:      "v5",
						TotalSize:      4000,
						Status:         "AVAILABLE",
						OwnerID:        101,
						OwnerType:      "user",
						OrganizationID: "org1",
						ProjectID:      "proj1",
					},
				},
				Total: 4,
			},
			expectError: false,
		},
		{
			name: "Preprocess with malformed JSON",
			mockSetup: func() {
				rows := sqlmock.NewRows(columns).
					AddRow("v1", "d1", 1000, 500, types.DatasetImportMethodPreprocess, "AVAILABLE",
						`invalid-json`, "org1", "proj1", 101, 1)
				mock.ExpectQuery(expectedQuery).WillReturnRows(rows)
			},
			expectedResult: DatasetVersionQuotaUsageResult{
				ActiveVersions: []DatasetVersionQuotaUsageInfo{},
				Total:          0,
			},
			expectError: false,
		},
		{
			name: "Database error",
			mockSetup: func() {
				mock.ExpectQuery(expectedQuery).WillReturnError(gorm.ErrInvalidDB)
			},
			expectedResult: DatasetVersionQuotaUsageResult{},
			expectError:    true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tc.mockSetup()

			result, err := GetDatasetVersionQuotaUsage(db)

			if tc.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				// Verify Total
				assert.Equal(t, tc.expectedResult.Total, result.Total)
				// Verify count of active versions
				assert.Len(t, result.ActiveVersions, len(tc.expectedResult.ActiveVersions))

				// Verify details for each item
				// We need to match potentially out of order, or just iterate since SQL mock returns in order
				for i, expected := range tc.expectedResult.ActiveVersions {
					actual := result.ActiveVersions[i]
					assert.Equal(t, expected.DatasetID, actual.DatasetID)
					assert.Equal(t, expected.VersionID, actual.VersionID)
					assert.Equal(t, expected.TotalSize, actual.TotalSize)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("there were unfulfilled expectations: %s", err)
			}
		})
	}
}
