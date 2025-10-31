package db

import (
	"gitlab.bjuci.io/platform-be/internal/metric/helper"

	"gorm.io/gorm"
)

// Relation for database executions.
type Relation[T any] struct {
	db *gorm.DB
}

// From returns a relation with specified db and type.
func From[T any](dbs ...*gorm.DB) *Relation[T] {
	var db *gorm.DB
	if len(dbs) > 0 {
		db = dbs[0]
	} else {
		db = Prime()
	}
	return &Relation[T]{db: db.Model(new(T))}
}

// Where filters the relation with conditions.
func (relation *Relation[T]) Where(conditions ...any) *Relation[T] {
	if len(conditions) == 0 {
		conditions = append(conditions, nil)
	}
	relation.db.Where(conditions[0], conditions[1:]...)
	return relation
}

// Wherekv filters the relation with the key and value.
func (relation *Relation[T]) Wherekv(key string, value any) *Relation[T] {
	return relation.Where(helper.M{key: value})
}

// Select specifies the relation with queries.
func (relation *Relation[T]) Select(queries ...any) *Relation[T] {
	if len(queries) == 0 {
		queries = append(queries, "*")
	}
	relation.db.Select(queries[0], queries[1:]...)
	return relation
}

// Distinct specifies whether the records should be unique or not.
func (relation *Relation[T]) Distinct() *Relation[T] {
	relation.db.Distinct()
	return relation
}

// Tap calls the function with db argument and returns itself.
func (relation *Relation[T]) Tap(fn func(db *gorm.DB)) *Relation[T] {
	fn(relation.db)
	return relation
}

// Then calls the function with db argument and returns the db.
func (relation *Relation[T]) Then(fn ...func(db *gorm.DB)) *gorm.DB {
	if len(fn) > 0 {
		fn[0](relation.db)
	}
	return relation.db
}

// BATCHSIZE for batch queries.
const BATCHSIZE = 1000

// FindInBatches finds records in batches as slice of maps from the relation.
func (relation *Relation[T]) FindInBatches(fn func(slice []T)) *Relation[T] {
	ts := []T{}
	relation.db.FindInBatches(&ts, BATCHSIZE, func(_ *gorm.DB, _ int) error {
		fn(ts)
		return nil
	})
	return relation
}

// MapInBatches finds records in batches as slice of maps from the relation.
func (relation *Relation[T]) MapInBatches(fn func(ms []helper.M)) *Relation[T] {
	ms := []helper.M{}
	relation.db.FindInBatches(&ms, BATCHSIZE, func(_ *gorm.DB, _ int) error {
		fn(ms)
		return nil
	})
	return relation
}

// Take finds records as slice of structs from the relation.
func (relation *Relation[T]) Take() []T {
	records := []T{}
	relation.db.Find(&records)
	return records
}

// Take1 finds a record as struct from the relation.
func (relation *Relation[T]) Take1() *T {
	record := new(T)
	result := relation.db.Limit(1).Find(record)
	return helper.Ternary(result.RowsAffected > 0, record, nil)
}

// Give finds records as slice of maps from the relation.
func (relation *Relation[T]) Give() []helper.M {
	ms := []helper.M{}
	relation.db.Find(&ms)
	return ms
}

// Give1 finds a record as map from the relation.
func (relation *Relation[T]) Give1() helper.M {
	m := helper.M{}
	result := relation.db.Limit(1).Find(&m)
	return helper.Ternary(result.RowsAffected > 0, m, nil)
}

// Pluck finds records as slice of rows of query values from the relation.
func (relation *Relation[T]) Pluck(queries ...any) [][]any {
	rows, _ := relation.Select(queries...).db.Rows()
	defer func() {
		if err := rows.Close(); err != nil {
			return
		}
	}()
	columns, _ := rows.Columns()
	matrix := [][]any{}
	for rows.Next() {
		m := helper.M{}
		if err := relation.db.ScanRows(rows, &m); err == nil {
			matrix = append(matrix, helper.Map(columns, func(i int) any { return m[columns[i]] }))
		}
	}
	return matrix
}

// Pluck1 finds records as slice of query values from the relation.
func (relation *Relation[T]) Pluck1(query any) []any {
	slice := relation.Pluck(query)
	return helper.Map(slice, func(i int) any { return slice[i][0] })
}

// Pick finds record as slice of query values from the relation.
func (relation *Relation[T]) Pick(queries ...any) []any {
	relation.db.Limit(1)
	if a := relation.Pluck(queries...); len(a) > 0 {
		return a[0]
	}
	return []any{}
}

// Pick1 finds record as a value with a default value nil from the relation.
func (relation *Relation[T]) Pick1(query any) any {
	return relation.Pick1Or(query, nil)
}

// Pick1Or finds record as a value with a default value returned by the function from the relation.
func (relation *Relation[T]) Pick1Or(query any, fallback any) any {
	if a := relation.Pick(query); len(a) > 0 {
		return helper.Ternary(a[0] == nil, fallback, a[0])
	}
	return fallback
}

// Count the records.
func (relation *Relation[T]) Count() int64 {
	var count int64
	relation.db.Count(&count)
	return count
}
