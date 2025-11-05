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

func TestServingInstanceRepo_Add(t *testing.T) {
	repo := NewServingInstanceRepo()

	tests := []struct {
		name        string
		instance    *api.ServingInstancePO
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name: "success",
			instance: &api.ServingInstancePO{
				BaseModel:      types.NewBaseModel(types.NewUUID()),
				InferServingID: types.NewUUID(),
				Name:           "test-instance",
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "infer_serving_instances"`)).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
		},
		{
			name: "constraint violation",
			instance: &api.ServingInstancePO{
				BaseModel:      types.NewBaseModel(types.NewUUID()),
				InferServingID: types.NewUUID(),
				Name:           "test-instance",
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "infer_serving_instances"`)).
					WillReturnError(gorm.ErrDuplicatedKey)
				mock.ExpectRollback()
			},
		},
		{
			name: "database error",
			instance: &api.ServingInstancePO{
				BaseModel:      types.NewBaseModel(types.NewUUID()),
				InferServingID: types.NewUUID(),
				Name:           "test-instance",
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "infer_serving_instances"`)).
					WillReturnError(sql.ErrConnDone)
				mock.ExpectRollback()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := setupMockDB(t)
			tt.setupMock(mock)

			err := repo.Add(context.Background(), db, tt.instance)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestServingInstanceRepo_Delete(t *testing.T) {
	repo := NewServingInstanceRepo()

	tests := []struct {
		name        string
		instance    *api.ServingInstancePO
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name: "success",
			instance: &api.ServingInstancePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_instances" SET "deleted_at"=`)).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name: "database error",
			instance: &api.ServingInstancePO{
				BaseModel: types.NewBaseModel(types.NewUUID()),
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(`UPDATE "infer_serving_instances" SET "deleted_at"=.*`).
					WillReturnError(sql.ErrConnDone)
				mock.ExpectRollback()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := setupMockDB(t)
			tt.setupMock(mock)

			err := repo.Delete(context.Background(), db, tt.instance)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestServingInstanceRepo_DeleteByServingID(t *testing.T) {
	repo := NewServingInstanceRepo()

	tests := []struct {
		name        string
		servingID   types.UUID
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name:        "success",
			servingID:   types.NewUUID(),
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_instances" SET "deleted_at"=`)).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:        "database error",
			servingID:   types.NewUUID(),
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(`UPDATE "infer_serving_instances" SET "deleted_at"=.*`).
					WillReturnError(sql.ErrConnDone)
				mock.ExpectRollback()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := setupMockDB(t)
			tt.setupMock(mock)

			err := repo.DeleteByServingID(context.Background(), db, tt.servingID)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestServingInstanceRepo_Update(t *testing.T) {
	repo := NewServingInstanceRepo()

	tests := []struct {
		name        string
		instance    *api.ServingInstancePO
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name: "success",
			instance: &api.ServingInstancePO{
				BaseModel:      types.NewBaseModel(types.NewUUID()),
				InferServingID: types.NewUUID(),
				Name:           "updated-instance",
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_instances" SET`)).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name: "database error",
			instance: &api.ServingInstancePO{
				BaseModel:      types.NewBaseModel(types.NewUUID()),
				InferServingID: types.NewUUID(),
				Name:           "updated-instance",
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_instances" SET`)).
					WillReturnError(sql.ErrConnDone)
				mock.ExpectRollback()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := setupMockDB(t)
			tt.setupMock(mock)

			err := repo.Update(context.Background(), db, tt.instance)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestServingInstanceRepo_Get(t *testing.T) {
	repo := NewServingInstanceRepo()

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
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_instances" WHERE id = $1 AND "infer_serving_instances"."deleted_at" IS NULL LIMIT $2`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "infer_serving_id"}).
						AddRow(types.NewUUID(), "test-instance", types.NewUUID()))
			},
		},
		{
			name:        "record not found",
			id:          types.NewUUID(),
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_instances" WHERE id = $1 AND "infer_serving_instances"."deleted_at" IS NULL LIMIT $2`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnError(gorm.ErrRecordNotFound)
			},
		},
		{
			name:        "database error",
			id:          types.NewUUID(),
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_instances" WHERE id = $1 AND "infer_serving_instances"."deleted_at" IS NULL LIMIT $2`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnError(sql.ErrConnDone)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := setupMockDB(t)
			tt.setupMock(mock)

			result, err := repo.Get(context.Background(), db, tt.id)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestServingInstanceRepo_GetByServingID(t *testing.T) {
	repo := NewServingInstanceRepo()

	tests := []struct {
		name        string
		servingID   types.UUID
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name:        "success",
			servingID:   types.NewUUID(),
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_instances" WHERE infer_serving_id = $1 AND "infer_serving_instances"."deleted_at" IS NULL LIMIT $2`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "infer_serving_id"}).
						AddRow(types.NewUUID(), "test-instance", types.NewUUID()))
			},
		},
		{
			name:        "record not found",
			servingID:   types.NewUUID(),
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_instances" WHERE infer_serving_id = $1 AND "infer_serving_instances"."deleted_at" IS NULL LIMIT $2`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnError(gorm.ErrRecordNotFound)
			},
		},
		{
			name:        "database error",
			servingID:   types.NewUUID(),
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_instances" WHERE infer_serving_id = $1 AND "infer_serving_instances"."deleted_at" IS NULL LIMIT $2`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnError(sql.ErrConnDone)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := setupMockDB(t)
			tt.setupMock(mock)

			result, err := repo.GetByServingID(context.Background(), db, tt.servingID)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestServingInstanceRepo_GetForUpdate(t *testing.T) {
	repo := NewServingInstanceRepo()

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
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_instances" WHERE id = $1 AND "infer_serving_instances"."deleted_at" IS NULL LIMIT $2 FOR UPDATE`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "infer_serving_id"}).
						AddRow(types.NewUUID(), "test-instance", types.NewUUID()))
			},
		},
		{
			name:        "record not found",
			id:          types.NewUUID(),
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "infer_serving_instances" WHERE id = $1 AND "infer_serving_instances"."deleted_at" IS NULL LIMIT $2 FOR UPDATE`)).
					WithArgs(sqlmock.AnyArg(), 1).
					WillReturnError(gorm.ErrRecordNotFound)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := setupMockDB(t)
			tt.setupMock(mock)

			result, err := repo.GetForUpdate(context.Background(), db, tt.id)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestServingInstanceRepo_UpdateStatus(t *testing.T) {
	repo := NewServingInstanceRepo()

	tests := []struct {
		name        string
		servingID   types.UUID
		updates     map[string]interface{}
		expectError bool
		setupMock   func(sqlmock.Sqlmock)
	}{
		{
			name:      "success",
			servingID: types.NewUUID(),
			updates: map[string]interface{}{
				"health_status": 1,
			},
			expectError: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_instances" SET`)).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:        "empty updates",
			servingID:   types.NewUUID(),
			updates:     map[string]interface{}{},
			expectError: false,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name:        "empty serving ID",
			servingID:   types.UUID{},
			updates:     map[string]interface{}{"health_status": 1},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name:        "nil tx",
			servingID:   types.NewUUID(),
			updates:     map[string]interface{}{"health_status": 1},
			expectError: true,
			setupMock:   func(sqlmock.Sqlmock) {},
		},
		{
			name:      "constraint violation",
			servingID: types.NewUUID(),
			updates: map[string]interface{}{
				"health_status": 1,
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_instances" SET`)).
					WillReturnError(gorm.ErrDuplicatedKey)
				mock.ExpectRollback()
			},
		},
		{
			name:      "database error",
			servingID: types.NewUUID(),
			updates: map[string]interface{}{
				"health_status": 1,
			},
			expectError: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(`UPDATE "infer_serving_instances" SET`)).
					WillReturnError(sql.ErrConnDone)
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

			err := repo.UpdateStatus(context.Background(), db, tt.servingID, tt.updates)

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
