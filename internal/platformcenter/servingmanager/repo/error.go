package repo

import (
	"errors"

	"gorm.io/gorm"
)

var (
	// ErrInvalidTask 无效的任务对象
	ErrInvalidTask = errors.New("invalid task object provided")
	// ErrInvalidService 无效的服务对象
	ErrInvalidService = errors.New("invalid service object provided")
	// ErrConstraintViolation 约束冲突错误
	ErrConstraintViolation = errors.New("constraint violation: duplicate key or unique constraint failed")
	// ErrInvalidCondition 无效的条件对象
	ErrInvalidCondition = errors.New("invalid SQL condition provided")
)

// IsConstraintViolation 检测是否为数据库约束冲突错误
// 统一处理所有GORM内置的约束相关错误类型
func IsConstraintViolation(err error) bool {
	if err == nil {
		return false
	}

	// 检测GORM的所有约束相关错误
	return errors.Is(err, gorm.ErrDuplicatedKey) ||
		errors.Is(err, gorm.ErrForeignKeyViolated) ||
		errors.Is(err, gorm.ErrCheckConstraintViolated)
}
