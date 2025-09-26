// Package repo 实现了任务相关的仓库
package repo

import (
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

var instance *gorm.DB

// InitDB init db instance
func InitDB(db *gorm.DB) {
	instance = db
}

// DB return db instance
func DB() *gorm.DB {
	return instance
}

func doPaging(tx *gorm.DB, paging *commonpb.PagingRequest) *gorm.DB {
	if paging == nil {
		return tx
	}
	if paging.Sort != "" {
		order := "asc"
		if paging.Order != "" {
			order = paging.Order
		}
		tx = tx.Order(paging.Sort + " " + order)
	}
	if paging.Page > 0 && paging.PageSize > 0 {
		tx = tx.Limit(int(paging.PageSize)).Offset((int(paging.Page) - 1) * int(paging.PageSize))
	}
	return tx
}
