// Package domain 网盘用户账户表
package domain

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// CloudStorageUser 网盘用户表结构
type CloudStorageUser struct {
	types.BaseModelIntID
	UID        int64          `gorm:"column:uid;unique;not null"                                   json:"uid"`         // 平台用户ID
	S3username string         `gorm:"column:s3username;unique;type:VARCHAR(255);size:255"          json:"s3username"`  // minio网盘用户名
	Bucketname string         `gorm:"column:bucketname;type:VARCHAR(255);not null;size:255"        json:"bucketname"`  // 用户默认数据桶
	Status     string         `gorm:"column:status;type:VARCHAR(50);default:'unactivated';size:50" json:"status"`      // 用户的网盘账户状态
	Version    int64          `gorm:"column:version"                                               json:"version"`     // 版本号
	BucketInfo datatypes.JSON `gorm:"column:bucket_info"                                           json:"bucket_info"` // 用户数据桶信息
	UserInfo   datatypes.JSON `gorm:"column:user_info"                                             json:"user_info"`
}

// NewCloudStorageUser creates and returns a new CloudStorageUser instance
// with default field values. The returned instance is ready for initialization
// with cloud storage provider
func NewCloudStorageUser() *CloudStorageUser {
	return &CloudStorageUser{Version: 1}
}

// TableName 表名
func (s *CloudStorageUser) TableName() string {
	return "cloudstorage_user"
}
