// Package models 包定义了平台镜像管理相关的数据结构
package models

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// TargetType 操作目标类型：镜像、项目、组织或平台。
type TargetType int

const (
	// ImageTarget represents a target image.
	ImageTarget TargetType = iota + 1
	// ProjectTarget represents a target project scope.
	ProjectTarget
	// OrganizationTarget represents a target organization scope.
	OrganizationTarget
	// PlatformTarget represents the platform scope.
	PlatformTarget
)

// OperationType 操作类型：导入/构建/保存/复制/删除/清理等。
type OperationType int

const (
	// ImportOp represents an import operation.
	ImportOp OperationType = iota + 1
	// BuildOp represents a build operation.
	BuildOp
	// SaveOp represents a save operation.
	SaveOp
	// CopyOp represents a copy operation.
	CopyOp
	// DeleteOp represents a delete operation.
	DeleteOp
	// CleanOp represents a cleanup operation.
	CleanOp
)

// OpStatus 操作状态：初始化、等待、运行、成功、失败。
type OpStatus int

const (
	// Initialized marks a newly created operation.
	Initialized OpStatus = iota
	// Pending marks an operation waiting to run.
	Pending
	// Running marks an operation in progress.
	Running
	// Success marks a completed and successful operation.
	Success
	// FailedOp marks an operation that terminated with errors.
	FailedOp
)

// ImageOperation 表示对镜像/范围执行的异步操作记录。
type ImageOperation struct {
	ID            types.UUID    `gorm:"type:uuid;primary_key"`     // 操作ID
	TargetID      types.UUID    `gorm:"type:uuid;not null"`        // 目标ID（镜像/项目/组织/平台）
	TargetType    TargetType    `gorm:"type:smallint;not null"`    // 目标类型
	OperationType OperationType `gorm:"type:smallint;not null"`    // 操作类型
	Status        OpStatus      `gorm:"type:smallint;not null"`    // 操作状态
	Message       string        `gorm:"type:text"`                 // 错误或状态消息
	Progress      int           `gorm:"type:smallint"`             // 进度百分比（0-100）
	CreatorID     int64         `gorm:"type:bigint;not null"`      // 发起者用户ID
	CreatedAt     time.Time     `gorm:"type:timestamptz;not null"` // 创建时间
	StartedAt     *time.Time    `gorm:"type:timestamptz"`          // 开始时间
	UpdatedAt     *time.Time    `gorm:"type:timestamptz"`          // 最近更新时间
	DeletedAt     *time.Time    `gorm:"type:timestamptz"`          // 删除时间（软删除）
	CompletedAt   *time.Time    `gorm:"type:timestamptz"`          // 完成时间
}
