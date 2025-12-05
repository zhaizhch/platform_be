package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/key"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UserRepo cloud-storage user repository
type UserRepo struct {
	DbUser     *CloudStorageUser
	BucketInfo struct {
		Quota uint64 `json:"quota"`
	} `json:"bucket_info"`
	UserInfo struct {
		EncryptPassword string `json:"encrypt_password"`
		PasswordNonce   string `json:"password_nonce"`
	} `json:"user_info"`
}

// NewUserRepo return *UserRepo
func NewUserRepo() *UserRepo {
	return &UserRepo{
		DbUser: NewCloudStorageUser(),
	}
}

// List 用户列表
func (t *UserRepo) List(ctx context.Context, db *gorm.DB, params *UserQueryParams) ([]*UserRepo, int64, error) {
	var users []*CloudStorageUser
	db = db.WithContext(ctx).Model(t.DbUser)
	if params.Status != "" {
		db = db.Where("status = ?", params.Status)
	}

	if params.IDs != nil {
		db = db.Where("uid IN (?)", params.IDs)
	}

	// 统计总数
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 排序和分页
	db = db.Order(clause.OrderByColumn{
		Column: clause.Column{Name: types.CreatedAt},
		Desc:   !strings.EqualFold(params.Paging.Order, "ASC"),
	}).Order("id DESC").
		Offset(params.Paging.Offset()).
		Limit(params.Paging.Limit())

	if err := db.Find(&users).Error; err != nil {
		return nil, 0, err
	}

	list := make([]*UserRepo, len(users))
	for i, user := range users {
		list[i] = (&UserRepo{DbUser: user}).UnmarshalUserInfo().UnmarshalBucketInfo()
	}
	return list, total, nil
}

// GetUserByUID 根据平台uid查询网盘user信息
func (t *UserRepo) GetUserByUID(db *gorm.DB, uid int64) (*UserRepo, error) {
	if uid == 0 {
		return nil, errors.New("uid is required")
	}

	err := db.WithContext(context.Background()).Where("uid = ?", uid).First(t.DbUser).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	_ = json.Unmarshal(t.DbUser.UserInfo, &t.UserInfo)
	_ = json.Unmarshal(t.DbUser.BucketInfo, &t.BucketInfo)

	return t, nil
}

// UpdateWithOptimisticLock update user table with where option
func (t *UserRepo) UpdateWithOptimisticLock(db *gorm.DB, values map[string]interface{}) error {
	if t.DbUser == nil {
		return errors.New("dbUser is nil")
	}

	values[key.Version] = t.DbUser.Version + 1
	db = db.Table(t.DbUser.TableName()).
		Where("id = ?", t.DbUser.ID).
		Where("version = ?", t.DbUser.Version).Updates(values)
	if db.Error != nil {
		return db.Error
	}

	if db.RowsAffected == 0 {
		bu1, _ := json.Marshal(&values)
		buf2, _ := json.Marshal(t.DbUser)
		return fmt.Errorf("rows affected is zero, data already updated [%d][%d][%s][%s]",
			t.DbUser.ID, t.DbUser.Version, string(bu1), string(buf2))
	}

	t.DbUser.Version = values[key.Version].(int64)
	return nil
}

// Create a record in database
func (t *UserRepo) Create(db *gorm.DB) (*UserRepo, error) {
	if t.DbUser != nil {
		return t, db.Model(t.DbUser).Create(t.DbUser).Error
	}
	return t, nil
}

// SetUID store uid
func (t *UserRepo) SetUID(uid int64) *UserRepo {
	if t.DbUser != nil {
		t.DbUser.UID = uid
	}
	return t
}

// SetS3username 设置用户网盘账户名称
func (t *UserRepo) SetS3username(s3username string) *UserRepo {
	if t.DbUser != nil {
		t.DbUser.S3username = s3username
	}
	return t
}

// SetBucketname 设置用户默认数据桶名称
func (t *UserRepo) SetBucketname(bucketname string) *UserRepo {
	if t.DbUser != nil {
		t.DbUser.Bucketname = bucketname
	}
	return t
}

// SetStatus 设置用户的状态
func (t *UserRepo) SetStatus(status string) *UserRepo {
	if t.DbUser != nil {
		t.DbUser.Status = status
	}
	return t
}

// SetBucketQuota 设置用户数据桶配额
func (t *UserRepo) SetBucketQuota(q uint64) *UserRepo {
	t.BucketInfo.Quota = q
	return t
}

// SetUserPassword 设置用户密码
func (t *UserRepo) SetUserPassword(p string) *UserRepo {
	t.UserInfo.EncryptPassword = p
	return t
}

// SetUserPasswordNonce 设置用户密码随机串
func (t *UserRepo) SetUserPasswordNonce(p string) *UserRepo {
	t.UserInfo.PasswordNonce = p
	return t
}

// UnmarshalUserInfo decode UserInfo to userInfoMap
func (t *UserRepo) UnmarshalUserInfo() *UserRepo {
	if t.DbUser != nil {
		_ = json.Unmarshal(t.DbUser.UserInfo, &t.UserInfo)
	}
	return t
}

// UnmarshalBucketInfo decode BucketInfo to bucketInfoMap
func (t *UserRepo) UnmarshalBucketInfo() *UserRepo {
	if t.DbUser != nil {
		_ = json.Unmarshal(t.DbUser.BucketInfo, &t.BucketInfo)
	}
	return t
}

// MarshalUserInfo encode userInfoMap to UserInfo
func (t *UserRepo) MarshalUserInfo() *UserRepo {
	if t.DbUser != nil {
		t.DbUser.UserInfo, _ = json.Marshal(&t.UserInfo)
	}
	return t
}

// MarshalBucketInfo encode bucketInfoMap to BucketInfo
func (t *UserRepo) MarshalBucketInfo() *UserRepo {
	if t.DbUser != nil {
		t.DbUser.BucketInfo, _ = json.Marshal(&t.BucketInfo)
	}
	return t
}
