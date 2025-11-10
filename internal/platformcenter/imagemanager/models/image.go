// Package models 包定义了平台镜像管理相关的数据结构
package models

import (
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// ImageType 镜像类型：平台内置(stock)或自定义(custom)
type ImageType int

const (
	// Stock 表示平台内置镜像
	Stock ImageType = iota + 1
	// Custom 表示用户自定义镜像
	Custom
)

// SourceType 镜像来源类型：导入、构建、保存、复制、内置
type SourceType int

const (
	// Import 表示从外部或内部 Registry 导入的镜像
	Import SourceType = iota + 1
	// Build 表示在平台内部构建的镜像
	Build
	// Save 表示从运行中的工作负载保存的镜像
	Save
	// Copy 表示分享而来的镜像
	Copy
	// StockSource 表示系统内置镜像
	StockSource
)

// Status 镜像状态
type Status int

const (
	// Active 可用
	Active Status = iota + 1
	// Importing 导入中
	Importing
	// Building 构建中
	Building
	// Saving 保存中
	Saving
	// Copying 复制中
	Copying
	// Deleting 删除中
	Deleting
	// Deleted 已删除
	Deleted
	// Failed 失败
	Failed
	// Deprecated 已弃用
	Deprecated
	// Obsolete 已废弃
	Obsolete
)

// Bit16 表示 16 位的用途位掩码
type Bit16 uint16

// Scan 实现 Bit16 的 sql.Scanner 接口
// 将数据库读取的字段转换为 Bit16 用途位图
//
// 参数:
// - value: 数据库返回的原始值，支持 []byte/string/int64
//
// 返回值:
// - error: 转换失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 按类型分支解析字节、字符串或整数
// 2. 完成转换后写入 Bit16
// 3. 返回处理结果
func (b *Bit16) Scan(value interface{}) error {
	if value == nil {
		return errors.New("cannot scan nil into Bit16")
	}

	switch v := value.(type) {
	case []byte:
		// 处理字节数组格式
		if len(v) != 2 {
			return errors.New("invalid length for Bit16")
		}
		*b = Bit16(binary.BigEndian.Uint16(v))
		return nil
	case string:
		// 处理字符串格式（例如 "0000000000001011"）
		// 移除可能的前缀和后缀
		cleaned := strings.TrimSpace(v)
		cleaned = strings.TrimPrefix(cleaned, "b'")
		cleaned = strings.TrimSuffix(cleaned, "'")

		// 确保长度正确
		if len(cleaned) != 16 {
			return fmt.Errorf("invalid bit string length: got %d, expected 16", len(cleaned))
		}

		// 将二进制字符串转换为 uint16
		num, err := strconv.ParseUint(cleaned, 2, 16)
		if err != nil {
			return fmt.Errorf("failed to parse bit string: %w", err)
		}

		*b = Bit16(num)
		return nil
	case int64:
		*b = Bit16(v) //nolint // assuming the int64 value fits into 16 bits
		return nil
	default:
		return fmt.Errorf("unsupported type for Bit16: %T", value)
	}
}

// Value 实现 Bit16 的 driver.Valuer 接口
// 将 Bit16 编码为数据库可接受的格式
//
// 参数:
// - 无
//
// 返回值:
// - driver.Value: 表示用途位图的二进制字符串
// - error: 转换失败时返回错误
//
// 处理流程:
// 1. 将 Bit16 转为 uint16
// 2. 格式化为 16 位二进制字符串
// 3. 返回结果供数据库写入
func (b Bit16) Value() (driver.Value, error) {
	// 返回格式化的二进制字符串，符合 PostgreSQL BIT 格式
	return fmt.Sprintf("%016b", uint16(b)), nil
}

// String 返回 Bit16 的可读表示
// 用于日志打印或调试输出
//
// 参数:
// - 无
//
// 返回值:
// - string: 16 位二进制字符串表示
//
// 处理流程:
// 1. 将 Bit16 转换为 uint16
// 2. 使用 fmt.Sprintf 输出二进制格式
func (b Bit16) String() string {
	return fmt.Sprintf("%016b", uint16(b))
}

// ImageLabel 表示镜像的键值标签
type ImageLabel struct {
	ID      uint       `gorm:"primary_key;auto_increment"` // 自增主键
	ImageID types.UUID `gorm:"type:uuid;not null"`         // 所属镜像 ID (UUID)
	Key     string     `gorm:"type:varchar(128);not null"` // 标签键
	Value   string     `gorm:"type:varchar(128);not null"` // 标签值
}

// Image 镜像表结构体，包含平台镜像的所有元数据字段
type Image struct {
	ID             types.UUID      `gorm:"type:uuid;primary_key"`                      // 镜像唯一标识 UUID
	Name           string          `gorm:"type:varchar(255);not null"`                 // 镜像名称（小写字母/数字/分隔符）
	Tag            string          `gorm:"type:varchar(128);not null"`                 // 镜像标签
	Description    string          `gorm:"type:text"`                                  // 镜像描述
	Type           ImageType       `gorm:"type:smallint;not null"`                     // 镜像类型
	Size           int64           `gorm:"type:bigint"`                                // 镜像大小（单位：字节）
	UsedFor        Bit16           `gorm:"type:bit(16);not null"`                      // 用途位图（BIT(16)）
	SourceType     SourceType      `gorm:"type:smallint;not null"`                     // 来源类型
	Status         Status          `gorm:"type:smallint;not null"`                     // 镜像状态
	CreatorID      int64           `gorm:"type:bigint;not null"`                       // 创建者ID
	OwnerID        string          `gorm:"type:varchar(36);not null"`                  // 所有者ID（用户/项目/组织/平台）
	OwnerType      types.OwnerType `gorm:"type:smallint;not null"`                     // 所有者类型
	ProjectID      *types.UUID     `gorm:"type:uuid"`                                  // 项目ID（可为空）
	OrganizationID *types.UUID     `gorm:"type:uuid"`                                  // 组织ID（可为空）
	ClusterID      *types.UUID     `gorm:"type:uuid"`                                  // 集群ID（可为空）
	SourceFrom     string          `gorm:"type:varchar(512)"`                          // 来源路径
	Fqin           string          `gorm:"type:varchar(512);unique"`                   // 镜像FQIN（全限定名）
	CreatedAt      time.Time       `gorm:"type:timestamptz;default:current_timestamp"` // 创建时间
	UpdatedAt      time.Time       `gorm:"type:timestamptz;default:current_timestamp"` // 更新时间
	DeletedAt      *time.Time      `gorm:"type:timestamptz"`                           // 删除时间（软删除）
}

// Clone 复制镜像元数据
// 用于创建新镜像时复制现有配置
//
// 参数:
// - img: 目标镜像指针，允许为 nil
//
// 返回值:
// - *Image: 克隆后的镜像指针，img 为 nil 时返回 nil
//
// 处理流程:
// 1. 判空后执行浅拷贝
// 2. 重新生成 ID 并刷新时间字段
// 3. 清空 DeletedAt，返回克隆结果
func (img *Image) Clone() *Image {
	if img == nil {
		return nil
	}
	clone := *img
	clone.ID = types.NewUUID()
	clone.CreatedAt = time.Now()
	clone.UpdatedAt = time.Now()
	clone.DeletedAt = nil
	// 其他字段按需重置
	return &clone
}
