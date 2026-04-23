// Package domain defines the domain layer entities and business logic for model repository.
package domain

// ModelSpecs 模型规格信息 - Domain层定义
// 直接包含LLM或Embedding的字段，而不是嵌套对象
type ModelSpecs struct {
	// LLM相关字段
	MaxContextLength int32  `json:"max_context_length,omitempty" gorm:"column:max_context_length"` // 上下文窗口大小
	ModelFamily      string `json:"model_family,omitempty"       gorm:"column:model_family"`       // 模型架构系列
	SupportThinking  bool   `json:"support_thinking,omitempty"   gorm:"column:support_thinking"`   // 是否支持思维链推理

	// Embedding相关字段
	EmbeddingDimensions int32 `json:"embedding_dimensions,omitempty" gorm:"column:embedding_dimensions"` // 嵌入向量维度
	EmbeddingTokens     int32 `json:"embedding_tokens,omitempty"     gorm:"column:embedding_tokens"`     // 支持的最大token数量

	// CV/Audio specs schema version（CV 默认 1.0）
	SchemaVersion string `json:"schema_version,omitempty" gorm:"column:schema_version"`
}
