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
	"gorm.io/gorm"
)

func TestInferServiceRepo_Add(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name        string
		service     *api.InferServicePO
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name: "success",
			service: &api.InferServicePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
				Name:      "test-service",
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "infer_serving_services"`)).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:        "nil service",
			service:     nil,
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "empty service ID",
			service: &api.InferServicePO{
				BaseModel: types.BaseModel{},
				Name:      "test-service",
			},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "nil tx",
			service: &api.InferServicePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
				Name:      "test-service",
			},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "constraint violation",
			service: &api.InferServicePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
				Name:      "test-service",
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "infer_serving_services"`)).
					WillReturnError(gorm.ErrDuplicatedKey)
				mock.ExpectRollback()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			err := repo.Add(context.Background(), db, tt.service)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestInferServiceRepo_Delete(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name        string
		service     *api.InferServicePO
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name: "success",
			service: &api.InferServicePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_services" SET "deleted_at"=`)).
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:        "nil service",
			service:     nil,
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "empty service ID",
			service: &api.InferServicePO{
				BaseModel: types.BaseModel{},
			},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "nil tx",
			service: &api.InferServicePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
			},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			err := repo.Delete(context.Background(), db, tt.service)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestInferServiceRepo_DeleteByServingTask(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name        string
		taskID      types.UUID
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name:        "success",
			taskID:      types.NewUUID(),
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// 第一个操作：删除主记录（软删除）
				mock.ExpectExec(`UPDATE "infer_serving_services" SET "deleted_at"=.*`).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
				// 第一个操作完成后会自动提交，第二个操作会开启新事务
				mock.ExpectBegin()
				// 第二个操作：更新关联服务状态（GORM 会自动添加 deleted_at IS NULL）
				mock.ExpectExec(`UPDATE "infer_serving_services" SET "state"=.*`).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:        "empty task ID",
			taskID:      types.UUID{},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name:        "nil tx",
			taskID:      types.NewUUID(),
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			err := repo.DeleteByServingTask(context.Background(), db, tt.taskID)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestInferServiceRepo_Update(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name        string
		service     *api.InferServicePO
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name: "success",
			service: &api.InferServicePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
				Name:      "updated-service",
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_services" SET`)).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:        "nil service",
			service:     nil,
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "empty service ID",
			service: &api.InferServicePO{
				BaseModel: types.BaseModel{},
				Name:      "updated-service",
			},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "nil tx",
			service: &api.InferServicePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
				Name:      "updated-service",
			},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "constraint violation",
			service: &api.InferServicePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
				Name:      "updated-service",
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_services" SET`)).
					WillReturnError(gorm.ErrDuplicatedKey)
				mock.ExpectRollback()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			err := repo.Update(context.Background(), db, tt.service)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestInferServiceRepo_DeleteByScope(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name           string
		scopeType      types.OwnerType
		scopeID        types.UUID
		isRemoveMember bool
		userID         int64
		expectError    bool
		setupMock      func(sqlmock.Sqlmock)
	}{
		{
			name:           "delete user all services",
			scopeType:      types.OwnerTypePlatform,
			scopeID:        types.UUID{},
			isRemoveMember: true,
			userID:         123,
			expectError:    false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// DeleteByScope 会生成包含多个 WHERE 条件的 SQL，使用正则匹配字符串
				mock.ExpectExec(`UPDATE "infer_serving_services" SET "deleted_at"=.*WHERE.*deleted_at IS NULL`).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:           "remove member from organization",
			scopeType:      types.OwnerTypeOrganization,
			scopeID:        types.NewUUID(),
			isRemoveMember: true,
			userID:         123,
			expectError:    false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// DeleteByScope 会生成包含多个 WHERE 条件的 SQL，使用正则匹配字符串
				mock.ExpectExec(`UPDATE "infer_serving_services" SET "deleted_at"=.*WHERE.*deleted_at IS NULL`).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:           "remove member from project",
			scopeType:      types.OwnerTypeProject,
			scopeID:        types.NewUUID(),
			isRemoveMember: true,
			userID:         123,
			expectError:    false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// DeleteByScope 会生成包含多个 WHERE 条件的 SQL，使用正则匹配字符串
				mock.ExpectExec(`UPDATE "infer_serving_services" SET "deleted_at"=.*WHERE.*deleted_at IS NULL`).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:           "delete organization all services",
			scopeType:      types.OwnerTypeOrganization,
			scopeID:        types.NewUUID(),
			isRemoveMember: false,
			userID:         0,
			expectError:    false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// DeleteByScope 会生成包含多个 WHERE 条件的 SQL，使用正则匹配字符串
				mock.ExpectExec(`UPDATE "infer_serving_services" SET "deleted_at"=.*WHERE.*deleted_at IS NULL`).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:           "delete project all services",
			scopeType:      types.OwnerTypeProject,
			scopeID:        types.NewUUID(),
			isRemoveMember: false,
			userID:         0,
			expectError:    false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// DeleteByScope 会生成包含多个 WHERE 条件的 SQL，使用正则匹配字符串
				mock.ExpectExec(`UPDATE "infer_serving_services" SET "deleted_at"=.*WHERE.*deleted_at IS NULL`).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:           "invalid scope type",
			scopeType:      types.OwnerTypeUser,
			scopeID:        types.NewUUID(),
			isRemoveMember: true,
			userID:         123,
			expectError:    true,
			setupMock:      func(sqlmock.Sqlmock) {},
		},
		{
			name:           "invalid condition",
			scopeType:      types.OwnerTypeUser,
			scopeID:        types.UUID{},
			isRemoveMember: false,
			userID:         0,
			expectError:    true,
			setupMock:      func(sqlmock.Sqlmock) {},
		},
		{
			name:           "nil tx",
			scopeType:      types.OwnerTypeOrganization,
			scopeID:        types.NewUUID(),
			isRemoveMember: false,
			userID:         0,
			expectError:    true,
			setupMock:      func(sqlmock.Sqlmock) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			err := repo.DeleteByScope(context.Background(), db, tt.scopeType, tt.scopeID, tt.isRemoveMember, tt.userID)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestInferServiceRepo_Get(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name        string
		id          types.UUID
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name:        "success",
			id:          types.NewUUID(),
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_services" WHERE id = $1 AND "infer_serving_services"."deleted_at" IS NULL LIMIT $2`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).
						AddRow(types.NewUUID(), "test-service"))
			},
		},
		{
			name:        "empty id",
			id:          types.UUID{},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name:        "nil tx",
			id:          types.NewUUID(),
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name:        "record not found",
			id:          types.NewUUID(),
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_services" WHERE id = $1 AND "infer_serving_services"."deleted_at" IS NULL LIMIT $2`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnError(gorm.ErrRecordNotFound)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			result, err := repo.Get(context.Background(), db, tt.id)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestInferServiceRepo_GetForUpdate(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name        string
		id          types.UUID
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name:        "success",
			id:          types.NewUUID(),
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_services" WHERE id = $1 AND "infer_serving_services"."deleted_at" IS NULL LIMIT $2 FOR UPDATE`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).
						AddRow(types.NewUUID(), "test-service"))
			},
		},
		{
			name:        "empty id",
			id:          types.UUID{},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name:        "nil tx",
			id:          types.NewUUID(),
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			result, err := repo.GetForUpdate(context.Background(), db, tt.id)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestInferServiceRepo_List(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name        string
		params      *api.InferServiceQueryParams
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name: "success with protocol filter",
			params: &api.InferServiceQueryParams{
				BaseQueryParams: api.BaseQueryParams{
					Paging: types.Paging{
						Page:     1,
						PageSize: 10,
					},
				},
				Protocol: "openai",
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				// Protocol filter uses the JSONB field in infer_serving_instances i
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM infer_serving_services s LEFT JOIN infer_serving_instances i ON s.infer_serving_id = i.infer_serving_id AND i.deleted_at IS NULL`)).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT s.id, s.name, s.infer_serving_id, s.scope_type, s.organization_id, s.project_id, s.owner_id, s.state, s.creator_id, s.model_info, s.description, s.created_at, s.updated_at, s.deleted_at, COALESCE(i.health_status, 0) as health_status, COALESCE(i.endpoint_url, '') as endpoint_url, COALESCE(i.runtime_info->>'protocol', 'openai') as protocol FROM infer_serving_services s LEFT JOIN infer_serving_instances i ON s.infer_serving_id = i.infer_serving_id AND i.deleted_at IS NULL`)).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).
						AddRow(types.NewUUID(), "test-service"))
			},
		},
		{
			name: "success with basic params",
			params: &api.InferServiceQueryParams{
				BaseQueryParams: api.BaseQueryParams{
					Paging: types.Paging{
						Page:     1,
						PageSize: 10,
					},
				},
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM infer_serving_services s LEFT JOIN infer_serving_instances i ON s.infer_serving_id = i.infer_serving_id AND i.deleted_at IS NULL`)).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT s.id, s.name, s.infer_serving_id, s.scope_type, s.organization_id, s.project_id, s.owner_id, s.state, s.creator_id, s.model_info, s.description, s.created_at, s.updated_at, s.deleted_at, COALESCE(i.health_status, 0) as health_status, COALESCE(i.endpoint_url, '') as endpoint_url, COALESCE(i.runtime_info->>'protocol', 'openai') as protocol FROM infer_serving_services s LEFT JOIN infer_serving_instances i ON s.infer_serving_id = i.infer_serving_id AND i.deleted_at IS NULL`)).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).
						AddRow(types.NewUUID(), "test-service"))
			},
		},
		{
			name:        "nil params - will panic",
			params:      nil,
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name:        "nil tx",
			params:      &api.InferServiceQueryParams{},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "database error",
			params: &api.InferServiceQueryParams{
				BaseQueryParams: api.BaseQueryParams{
					Paging: types.Paging{
						Page:     1,
						PageSize: 10,
					},
				},
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM infer_serving_services s LEFT JOIN infer_serving_instances i`)).
					WillReturnError(sql.ErrConnDone)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" && tt.name != "nil params - will panic" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			if tt.name == "nil params - will panic" {
				// params 为 nil 会导致 panic（applyBasicFilters 中访问 params.Name）
				// 但由于 tx 为 nil，会先返回错误，不会到达 panic 的地方
				// 所以我们需要先创建 db
				db, _ = setupMockDB(t)
				assert.Panics(t, func() {
					_, _, _ = repo.List(context.Background(), db, tt.params)
				})
				return
			}

			list, total, err := repo.List(context.Background(), db, tt.params)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, list)
				assert.Equal(t, int64(0), total)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, list)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestInferServiceRepo_ReportCounts(t *testing.T) {
	repo := NewInferServiceRepo()

	tests := []struct {
		name          string
		param         *api.InferServiceReportParams
		expectError   bool
		expectedOwner int64
		expectedScope int64
		setupMock     func(sqlmock.Sqlmock)
	}{
		{
			name: "success",
			param: &api.InferServiceReportParams{
				BaseReportParams: api.BaseReportParams{
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypePlatform,
			},
			expectError:   false,
			expectedOwner: 5,
			expectedScope: 10,
			setupMock: func(mock sqlmock.Sqlmock) {
				// ReportCounts 会应用可见性过滤器，SQL 会包含更多参数，使用正则匹配字符串
				mock.ExpectQuery(`SELECT COUNT\(\*\) AS scope_count, COUNT\(CASE WHEN owner_id = \$1 THEN 1 END\) AS owner_count FROM`).
					WillReturnRows(sqlmock.NewRows([]string{"scope_count", "owner_count"}).
						AddRow(10, 5))
			},
		},
		{
			name:        "nil tx",
			param:       &api.InferServiceReportParams{},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name: "database error",
			param: &api.InferServiceReportParams{
				BaseReportParams: api.BaseReportParams{
					OwnerID: 123,
				},
				ScopeType: types.OwnerTypePlatform,
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`SELECT COUNT\(\*\) AS scope_count, COUNT\(CASE WHEN owner_id = \$1 THEN 1 END\) AS owner_count FROM`).
					WillReturnError(sql.ErrConnDone)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var db *gorm.DB
			var mock sqlmock.Sqlmock

			if tt.name != "nil tx" {
				db, mock = setupMockDB(t)
				tt.setupMock(mock)
			}

			ownerCount, scopeCount, err := repo.ReportCounts(context.Background(), db, tt.param)

			if tt.expectError {
				assert.Error(t, err)
				assert.Equal(t, int64(0), ownerCount)
				assert.Equal(t, int64(0), scopeCount)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedOwner, ownerCount)
				assert.Equal(t, tt.expectedScope, scopeCount)
			}

			if mock != nil {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}
