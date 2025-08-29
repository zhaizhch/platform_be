package usecase

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// executeInTx 是一个事务辅助函数，负责处理事务的开始、提交和回滚。
// 它接收一个业务逻辑函数作为参数，该函数会在事务内执行。
// 这种模式将事务管理的模板代码与具体的业务逻辑完全分离。
func executeInTx(ctx context.Context, db *gorm.DB, fn func(tx *gorm.DB) error) (err error) {
	tx := db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return fmt.Errorf("failed to begin transaction: %w", tx.Error)
	}

	defer func() {
		if p := recover(); p != nil {
			// 如果发生 panic，回滚事务并重新 panic
			tx.Rollback()
			panic(p)
		} else if err != nil {
			// 如果业务逻辑返回错误，回滚事务
			tx.Rollback()
		} else {
			// 如果一切正常，提交事务
			err = tx.Commit().Error
			if err != nil {
				err = fmt.Errorf("failed to commit transaction: %w", err)
			}
		}
	}()

	// 执行传入的业务逻辑
	err = fn(tx)

	return err
}
