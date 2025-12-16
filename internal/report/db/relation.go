package db

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/report/helper"

	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Relation for database executions.
type Relation[T any] struct {
	db    *gorm.DB
	Table string
}

// From returns a relation with specified db and type.
func From[T any](dbs ...*gorm.DB) *Relation[T] {
	var db *gorm.DB
	if len(dbs) > 0 {
		db = dbs[0]
	} else {
		db = Primary()
	}
	var table string
	statement := (&gorm.Statement{DB: db})
	if err := statement.Parse(new(T)); err == nil {
		table = statement.Table
	}
	return &Relation[T]{db: db.Model(new(T)), Table: table}
}

// Where filters the relation with conditions.
func (relation *Relation[T]) Where(conditions ...any) *Relation[T] {
	if len(conditions) > 0 {
		relation.db.Where(conditions[0], conditions[1:]...)
	}
	return relation
}

// Wherekv filters the relation with the key and value.
func (relation *Relation[T]) Wherekv(kv ...any) *Relation[T] {
	m := helper.M{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return relation.Where(m)
}

// Match filters the relation with cols containing the q string.
func (relation *Relation[T]) Match(q any, cols ...string) *Relation[T] {
	s := strings.TrimSpace(helper.Val[string](q))
	if s != "" {
		if len(cols) == 0 {
			cols = append(cols, relation.Col("name"))
		}
		for i := range cols {
			relation.db.Where(cols[i]+" ILIKE ?", "%"+regexp.MustCompile(`(%_)`).ReplaceAllString(s, "\\\\\\0")+"%")
		}
	}
	return relation
}

// Between filters the relation with a range.
func (relation *Relation[T]) Between(from any, to any, col ...string) *Relation[T] {
	sqls := []string{}
	conditions := []any{nil}
	var at time.Time
	format := func(x any) any {
		switch v := x.(type) {
		case *timestamppb.Timestamp:
			at = (*v).AsTime()
		case timestamppb.Timestamp:
			at = v.AsTime()
		case *time.Time:
			at = *v
		case time.Time:
			at = v
		default:
			return x
		}
		return at.Format(time.RFC3339)
	}
	if len(col) == 0 {
		col = append(col, relation.Col("created_at"))
	}
	if !helper.Nil(from) {
		sqls = append(sqls, col[0]+" >= ?")
		conditions = append(conditions, format(from))
	}
	if !helper.Nil(to) {
		sqls = append(sqls, col[0]+" < ?")
		conditions = append(conditions, format(to))
	}
	conditions[0] = strings.Join(sqls, " AND ")
	relation.Where(conditions...)
	return relation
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

// Offset specifies the number of rows to skip before returning rows.
func (relation *Relation[T]) Offset(offset int) *Relation[T] {
	relation.db.Offset(offset)
	return relation
}

// Limit specifies a limit for the number of records to retrieve.
func (relation *Relation[T]) Limit(limit int) *Relation[T] {
	relation.db.Limit(limit)
	return relation
}

// Order applies an order-by cluase.
func (relation *Relation[T]) Order(order ...any) *Relation[T] {
	if len(order) == 0 {
		order = append(order, relation.Col("id"))
	}
	relation.db.Order(order[0])
	return relation
}

// Group applies a group-by cluase.
func (relation *Relation[T]) Group(group string) *Relation[T] {
	relation.db.Group(group)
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

// MapInBatches finds records in batches as slice of maps from the relation. [DEPRECATED]
func (relation *Relation[T]) MapInBatches(fn func(ms []helper.M)) *Relation[T] {
	for offset := 0; offset < int(relation.Count()); offset += BATCHSIZE {
		fn(relation.Order("id").Offset(offset).Limit(BATCHSIZE).Give())
	}
	return relation
}

// Find finds a record by id.
func (relation *Relation[T]) Find(id ...any) *T {
	record, _ := relation.Finds(id...)
	return record
}

// Finds behaves like Find with an additional error if occurred.
func (relation *Relation[T]) Finds(id ...any) (*T, error) {
	if len(id) > 0 {
		if id[0] == nil {
			return nil, fmt.Errorf("id is required")
		}
		relation.Wherekv("id", id[0])
	} else {
		relation.Limit(1)
	}
	if records, err := relation.Takes(); err == nil && len(records) > 0 {
		return &records[0], nil
	}
	return nil, fmt.Errorf("record is not found")
}

// Take finds records as slice of structs from the relation.
func (relation *Relation[T]) Take(args ...any) []T {
	result, _ := relation.Takes(args...)
	return result
}

// Takes behaves like Take with an additional error if occurred.
func (relation *Relation[T]) Takes(args ...any) ([]T, error) {
	return take[[]T](relation, args...)
}

// Give finds records as slice of maps from the relation.
func (relation *Relation[T]) Give(args ...any) []helper.M {
	result, _ := relation.Gives(args...)
	return result
}

// Gives behaves like Give with an additional error if occurred.
func (relation *Relation[T]) Gives(args ...any) ([]helper.M, error) {
	return take[[]helper.M](relation, args...)
}

// Pluck finds records as slice of rows of query values from the relation.
func (relation *Relation[T]) Pluck(queries ...any) [][]any {
	rows, _ := relation.Select(queries...).db.Rows()
	defer func() { _ = rows.Close() }()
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

// SQLVars return the SQL statement and vars.
func (relation *Relation[T]) SQLVars() (string, []any) {
	statement := relation.db.Session(&gorm.Session{DryRun: true}).Find(nil).Statement
	return statement.SQL.String(), statement.Vars
}

// Col returns the column prefixed with table name.
func (relation *Relation[T]) Col(col string) string {
	return relation.Table + "." + col
}

// TAKELIMIT for limited retrieval.
const TAKELIMIT = 1000

// Optional args: 0 limit (default to TAKELIMIT), 1 offset.
func take[R any, T any](relation *Relation[T], args ...any) (R, error) {
	intVal := func(arg any, fallback int) int {
		if v, ok := arg.(*int32); ok {
			if v == nil {
				return fallback
			}
			return int(*v)
		}
		return arg.(int)
	}
	if len(args) > 0 {
		limit := intVal(args[0], TAKELIMIT)
		relation.Limit(helper.Ternary(limit > TAKELIMIT, TAKELIMIT, limit))
	} else if _, limited := relation.db.Statement.Clauses[clause.Limit{}.Name()]; !limited {
		relation.Limit(TAKELIMIT)
	}
	if len(args) > 1 {
		relation.Offset(intVal(args[1], 0))
	}
	result := new(R)
	err := relation.db.Find(result).Error
	return *result, err
}
