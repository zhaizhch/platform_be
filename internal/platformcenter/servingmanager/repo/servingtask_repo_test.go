package repo

import (
	"context"
	"database/sql"
	"regexp"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// setupMockDB creates a GORM DB instance with sqlmock
func setupMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	require.NotNil(t, mock)
	require.NotNil(t, db)

	dialector := postgres.New(postgres.Config{
		Conn: db,
	})
	gormDB, err := gorm.Open(dialector, &gorm.Config{})
	require.NoError(t, err)

	return gormDB, mock
}

func TestServingTaskRepo_buildVisibilityQuery(t *testing.T) {
	repo := NewServingTaskRepo()

	tests := []struct {
		name  string
		param *api.ServingTaskReportParams
	}{
		{
			name: "platform scope",
			param: &api.ServingTaskReportParams{
				ScopeType: types.OwnerTypePlatform,
			},
		},
		{
			name: "organization scope with all orgs",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypeOrganization,
			},
		},
		{
			name: "organization scope with specific org IDs",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:      false,
					VisibleOrgs: []types.UUID{types.NewUUID(), types.NewUUID()},
					ProjAll:     true,
					OwnerID:     123,
				},
				ScopeType: types.OwnerTypeOrganization,
			},
		},
		{
			name: "project scope with all projects",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypeProject,
			},
		},
		{
			name: "project scope with specific project IDs",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:          true,
					ProjAll:         false,
					VisibleProjects: []types.UUID{types.NewUUID()},
					OwnerID:         123,
				},
				ScopeType: types.OwnerTypeProject,
			},
		},
		{
			name: "with state filter",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypePlatform,
				States:    []api.ServingTaskState{api.ServingTaskStateDeployed},
			},
		},
		{
			name: "with empty owner ID",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 0,
				},
				ScopeType: types.OwnerTypePlatform,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, _ := setupMockDB(t)

			// Create a base query similar to what ReportCount does
			base := db.Table((&api.ServingTaskPO{}).TableName()).
				Where("deleted_at IS NULL")

			query := repo.buildVisibilityQuery(base, tt.param)
			assert.NotNil(t, query)
		})
	}
}

func TestServingTaskRepo_ReportCountsByState(t *testing.T) {
	repo := NewServingTaskRepo()

	tests := []struct {
		name          string
		param         *api.ServingTaskReportParams
		expectError   bool
		expectedStats map[string]int64
		setupMock     func(sqlmock.Sqlmock)
	}{
		{
			name: "platform level statistics with owner filter",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypePlatform,
			},
			expectError: false,
			expectedStats: map[string]int64{
				"total":         10,
				"undeployed":    3,
				"deploy_failed": 1,
				"deploying":     2,
				"deployed":      4,
				"scaling":       0,
				"stopping":      0,
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				expectedSQL := `SELECT COUNT(*) AS total, COUNT(CASE WHEN state = 1 THEN 1 END) AS undeployed, COUNT(CASE WHEN state = 2 THEN 1 END) AS deploy_failed, COUNT(CASE WHEN state = 3 THEN 1 END) AS deploying, COUNT(CASE WHEN state = 4 THEN 1 END) AS deployed, COUNT(CASE WHEN state = 5 THEN 1 END) AS scaling, COUNT(CASE WHEN state = 6 THEN 1 END) AS stopping FROM "infer_serving" WHERE deleted_at IS NULL AND creator_id = $1`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs(int64(123)).
					WillReturnRows(sqlmock.NewRows([]string{"total", "undeployed", "deploy_failed", "deploying", "deployed", "scaling", "stopping"}).
						AddRow(10, 3, 1, 2, 4, 0, 0))
			},
		},
		{
			name: "organization level statistics with specific org IDs",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:      false,
					VisibleOrgs: []types.UUID{types.NewUUID(), types.NewUUID()},
					ProjAll:     true,
					OwnerID:     456,
				},
				ScopeType: types.OwnerTypeOrganization,
			},
			expectError: false,
			expectedStats: map[string]int64{
				"total":         5,
				"undeployed":    2,
				"deploy_failed": 0,
				"deploying":     1,
				"deployed":      2,
				"scaling":       0,
				"stopping":      0,
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				expectedSQL := `SELECT COUNT(*) AS total, COUNT(CASE WHEN state = 1 THEN 1 END) AS undeployed, COUNT(CASE WHEN state = 2 THEN 1 END) AS deploy_failed, COUNT(CASE WHEN state = 3 THEN 1 END) AS deploying, COUNT(CASE WHEN state = 4 THEN 1 END) AS deployed, COUNT(CASE WHEN state = 5 THEN 1 END) AS scaling, COUNT(CASE WHEN state = 6 THEN 1 END) AS stopping FROM "infer_serving" WHERE deleted_at IS NULL AND organization_id IN ($1,$2) AND creator_id = $3`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), int64(456)).
					WillReturnRows(sqlmock.NewRows([]string{"total", "undeployed", "deploy_failed", "deploying", "deployed", "scaling", "stopping"}).
						AddRow(5, 2, 0, 1, 2, 0, 0))
			},
		},
		{
			name: "project level statistics with specific project IDs",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:          true,
					ProjAll:         false,
					VisibleProjects: []types.UUID{types.NewUUID()},
					OwnerID:         789,
				},
				ScopeType: types.OwnerTypeProject,
			},
			expectError: false,
			expectedStats: map[string]int64{
				"total":         3,
				"undeployed":    1,
				"deploy_failed": 0,
				"deploying":     0,
				"deployed":      2,
				"scaling":       0,
				"stopping":      0,
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				expectedSQL := `SELECT COUNT(*) AS total, COUNT(CASE WHEN state = 1 THEN 1 END) AS undeployed, COUNT(CASE WHEN state = 2 THEN 1 END) AS deploy_failed, COUNT(CASE WHEN state = 3 THEN 1 END) AS deploying, COUNT(CASE WHEN state = 4 THEN 1 END) AS deployed, COUNT(CASE WHEN state = 5 THEN 1 END) AS scaling, COUNT(CASE WHEN state = 6 THEN 1 END) AS stopping FROM "infer_serving" WHERE deleted_at IS NULL AND project_id IN ($1) AND creator_id = $2`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs(sqlmock.AnyArg(), int64(789)).
					WillReturnRows(sqlmock.NewRows([]string{"total", "undeployed", "deploy_failed", "deploying", "deployed", "scaling", "stopping"}).
						AddRow(3, 1, 0, 0, 2, 0, 0))
			},
		},
		{
			name: "complex filters with org, project, owner",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:          false,
					VisibleOrgs:     []types.UUID{types.NewUUID()},
					ProjAll:         false,
					VisibleProjects: []types.UUID{types.NewUUID()},
					OwnerID:         999,
				},
				ScopeType: types.OwnerTypeProject,
			},
			expectError: false,
			expectedStats: map[string]int64{
				"total":         1,
				"undeployed":    0,
				"deploy_failed": 0,
				"deploying":     0,
				"deployed":      1,
				"scaling":       0,
				"stopping":      0,
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				expectedSQL := `SELECT COUNT(*) AS total, COUNT(CASE WHEN state = 1 THEN 1 END) AS undeployed, COUNT(CASE WHEN state = 2 THEN 1 END) AS deploy_failed, COUNT(CASE WHEN state = 3 THEN 1 END) AS deploying, COUNT(CASE WHEN state = 4 THEN 1 END) AS deployed, COUNT(CASE WHEN state = 5 THEN 1 END) AS scaling, COUNT(CASE WHEN state = 6 THEN 1 END) AS stopping FROM "infer_serving" WHERE deleted_at IS NULL AND organization_id IN ($1) AND project_id IN ($2) AND creator_id = $3`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), int64(999)).
					WillReturnRows(sqlmock.NewRows([]string{"total", "undeployed", "deploy_failed", "deploying", "deployed", "scaling", "stopping"}).
						AddRow(1, 0, 0, 0, 1, 0, 0))
			},
		},
		{
			name: "database error",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypePlatform,
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				expectedSQL := `SELECT COUNT(*) AS total, COUNT(CASE WHEN state = 1 THEN 1 END) AS undeployed, COUNT(CASE WHEN state = 2 THEN 1 END) AS deploy_failed, COUNT(CASE WHEN state = 3 THEN 1 END) AS deploying, COUNT(CASE WHEN state = 4 THEN 1 END) AS deployed, COUNT(CASE WHEN state = 5 THEN 1 END) AS scaling, COUNT(CASE WHEN state = 6 THEN 1 END) AS stopping FROM "infer_serving" WHERE deleted_at IS NULL AND creator_id = $1`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs(int64(123)).
					WillReturnError(sql.ErrConnDone)
			},
		},
		{
			name: "only unspecified state - return total only",
			param: &api.ServingTaskReportParams{
				BaseReportParams: api.BaseReportParams{
					OrgAll:  true,
					ProjAll: true,
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypePlatform,
				States:    []api.ServingTaskState{api.ServingTaskStateUnspecified},
			},
			expectError: false,
			expectedStats: map[string]int64{
				"total": 5,
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				expectedSQL := `SELECT COUNT(*) AS total FROM "infer_serving" WHERE deleted_at IS NULL AND creator_id = $1`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs(int64(123)).
					WillReturnRows(sqlmock.NewRows([]string{"total"}).
						AddRow(5))
			},
		},
		{
			name:        "nil database",
			param:       &api.ServingTaskReportParams{},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil database" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			stats, err := repo.ReportCountsByState(context.Background(), db, tt.param)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, stats)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedStats, stats)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestServingTaskRepo_FindTaskIDByCustomHostname(t *testing.T) {
	repo := NewServingTaskRepo()
	db, mock := setupMockDB(t)
	ctx := context.Background()
	host := "my-app.example.com"
	excl := types.MustParseUUID("11111111-1111-1111-1111-111111111111")
	found := types.MustParseUUID("22222222-2222-2222-2222-222222222222")

	mock.ExpectQuery(`"infer_serving".*custom_backend,custom_hostname.*LIMIT`).
		WithArgs(host, excl, 1).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(found.UUID()))

	id, err := repo.FindTaskIDByCustomHostname(ctx, db, host, excl)
	require.NoError(t, err)
	assert.Equal(t, found, id)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestServingTaskRepo_FindTaskIDByCustomHostname_emptyHostname(t *testing.T) {
	repo := NewServingTaskRepo()
	db, mock := setupMockDB(t)
	id, err := repo.FindTaskIDByCustomHostname(context.Background(), db, "", types.NewUUID())
	require.NoError(t, err)
	assert.True(t, id.IsEmpty())
	require.NoError(t, mock.ExpectationsWereMet())
}
