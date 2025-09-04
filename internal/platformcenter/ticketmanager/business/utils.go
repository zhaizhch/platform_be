package business

import (
	"errors"

	"gorm.io/gorm"
)

// isUniqueConstraintError 检查是否是唯一约束冲突错误
func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}

	// 首先检查GORM的内置错误类型（最可靠的方式）
	return errors.Is(err, gorm.ErrDuplicatedKey)
}
