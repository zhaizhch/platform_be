package domain

import (
	"errors"
)

// Repository层错误定义
// 这些错误专门用于Repository层，不依赖上层的API错误
// Service层负责将这些错误转换为适当的API错误

var (
	// ErrEntityNotFound 表示实体未找到
	// 当数据库查询没有找到对应记录时返回此错误
	ErrEntityNotFound = errors.New("entity not found")

	// ErrInvalidParameter 表示参数无效
	// 当传入的参数为nil、空值或格式不正确时返回此错误
	ErrInvalidParameter = errors.New("invalid parameter")

	// ErrEntityNil 表示实体对象为空
	// 当传入的实体对象为nil时返回此错误
	ErrEntityNil = errors.New("entity is nil")

	// ErrDatabaseOperation 表示数据库操作失败
	// 当数据库操作（增删改查）失败时返回此错误
	ErrDatabaseOperation = errors.New("database operation failed")

	// ErrConstraintViolation 表示约束违反
	// 当数据库约束（如外键、唯一性等）被违反时返回此错误
	ErrConstraintViolation = errors.New("constraint violation")

	// ErrRecordExists 表示记录已存在
	// 当尝试创建已存在的记录时返回此错误
	ErrRecordExists = errors.New("record already exists")
)

// IsNotFoundError 检查错误是否为"未找到"类型的错误
func IsNotFoundError(err error) bool {
	return errors.Is(err, ErrEntityNotFound)
}

// IsConstraintError 检查错误是否为约束违反类型的错误
func IsConstraintError(err error) bool {
	return errors.Is(err, ErrConstraintViolation) || errors.Is(err, ErrRecordExists)
}
