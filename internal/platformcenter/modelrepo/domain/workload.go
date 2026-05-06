// Package domain defines the domain layer entities and business logic for model repository.
package domain

// ModelRevisionQuotaUsage 模型版本配额占用情况
// Domain层统一定义，用于各层之间的数据传递
//
// 用途:
// - Repository层: 数据库查询结果映射
// - Business层: 业务逻辑处理
// - API层: 接口响应数据
// - Service层: gRPC服务响应
//
// 字段说明:
// - RevisionID: 版本ID，必填
// - ModelID: 模型ID，必填
// - OrganizationID: 组织ID，可选（使用指针类型处理NULL值）
// - ProjectID: 项目ID，可选（使用指针类型处理NULL值）
// - OwnerID: 拥有者ID，可选（使用指针类型处理NULL值）
// - OwnerType: 拥有者类型，必填
// - TotalSize: 总大小（字节），必填
type ModelRevisionQuotaUsage struct {
	RevisionID     string  `json:"revision_id"     gorm:"column:revision_id"`     // 版本ID
	ModelID        string  `json:"model_id"        gorm:"column:model_id"`        // 模型ID
	OrganizationID *string `json:"organization_id" gorm:"column:organization_id"` // 组织ID（如果有）
	ProjectID      *string `json:"project_id"      gorm:"column:project_id"`      // 项目ID（如果有）
	OwnerID        *string `json:"owner_id"        gorm:"column:owner_id"`        // 拥有者ID（如果有）
	OwnerType      int32   `json:"owner_type"      gorm:"column:owner_type"`      // 拥有者类型
	TotalSize      int64   `json:"total_size"      gorm:"column:total_size"`      // 总大小（字节）
}

// ModelRevisionInfo 模型版本信息（批量查询返回的简化信息）
// Domain层统一定义，用于各层之间的数据传递
//
// 用途:
// - Repository层: 数据库查询结果映射
// - Business层: 业务逻辑处理
// - API层: 接口响应数据
// - Service层: gRPC服务响应
//
// 字段说明:
// - RevisionID: 版本ID，必填
// - ModelID: 模型ID，必填
// - FileMountPath: 文件挂载路径，可选
// - State: 版本状态，必填
// - SourceName: 源名称（source_model_id 或 upload_model_id），可选
type ModelRevisionInfo struct {
	RevisionID    string `json:"revision_id"              gorm:"column:revision_id"`     // 版本ID
	ModelID       string `json:"model_id"                 gorm:"column:model_id"`        // 模型ID
	FileMountPath string `json:"file_mount_path"          gorm:"column:file_mount_path"` // 文件挂载路径
	State         string `json:"state"                    gorm:"column:state"`           // 版本状态
	SourceName    string `json:"source_name"              gorm:"column:source_name"`     // 源名称（source_model_id 或 upload_model_id）
	// 以下字段仅在 include_model=true 时返回
	ModelType     string      `json:"model_type,omitempty"     gorm:"column:model_type"`                             // 模型类型
	ModelUsages   UsagesJSONB `json:"model_usages,omitempty"   gorm:"column:model_usages;type:jsonb"`                // 模型用途列表（JSONB数组字符串）
	ModelLanguage string      `json:"model_language,omitempty" gorm:"column:model_language"`                         // 模型语言
	ModelSpecs    *ModelSpecs `json:"model_specs,omitempty"    gorm:"column:model_specs;type:jsonb;serializer:json"` // 模型规格信息
}
