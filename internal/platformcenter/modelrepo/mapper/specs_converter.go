// Package mapper provides data conversion between different layers.
package mapper

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
)

// SpecsConverter 规格信息转换器
// 负责在不同层之间转换规格信息的格式
type SpecsConverter struct{}

// NewSpecsConverter 创建规格信息转换器
func NewSpecsConverter() *SpecsConverter {
	return &SpecsConverter{}
}

// DomainToAPI 将Domain层规格转换为API层规格
func (c *SpecsConverter) DomainToAPI(domainSpecs *domain.ModelSpecs) *api.ModelSpecs {
	if domainSpecs == nil {
		return nil
	}

	// 直接复制字段，因为结构已经统一
	apiSpecs := &api.ModelSpecs{
		MaxContextLength:    domainSpecs.MaxContextLength,
		ModelFamily:         domainSpecs.ModelFamily,
		SupportThinking:     domainSpecs.SupportThinking,
		EmbeddingDimensions: domainSpecs.EmbeddingDimensions,
		EmbeddingTokens:     domainSpecs.EmbeddingTokens,
	}

	return apiSpecs
}

// DomainToAPIWithContext 将Domain层规格转换为API层规格（带上下文日志）
func (c *SpecsConverter) DomainToAPIWithContext(ctx context.Context, domainSpecs *domain.ModelSpecs) *api.ModelSpecs {
	logger := trace.GetLogger(ctx)

	if domainSpecs == nil {
		logger.Debug("Domain specs is nil, returning nil")
		return nil
	}

	logger.Debugw("Converting domain specs to API specs",
		"MaxContextLength", domainSpecs.MaxContextLength,
		"ModelFamily", domainSpecs.ModelFamily,
		"SupportThinking", domainSpecs.SupportThinking,
		"EmbeddingDimensions", domainSpecs.EmbeddingDimensions,
		"EmbeddingTokens", domainSpecs.EmbeddingTokens)

	// 直接复制字段，因为结构已经统一
	apiSpecs := &api.ModelSpecs{
		MaxContextLength:    domainSpecs.MaxContextLength,
		ModelFamily:         domainSpecs.ModelFamily,
		SupportThinking:     domainSpecs.SupportThinking,
		EmbeddingDimensions: domainSpecs.EmbeddingDimensions,
		EmbeddingTokens:     domainSpecs.EmbeddingTokens,
	}

	logger.Debugw("Final API specs result",
		"MaxContextLength", apiSpecs.MaxContextLength,
		"ModelFamily", apiSpecs.ModelFamily,
		"SupportThinking", apiSpecs.SupportThinking,
		"EmbeddingDimensions", apiSpecs.EmbeddingDimensions,
		"EmbeddingTokens", apiSpecs.EmbeddingTokens)

	return apiSpecs
}

// APIToDomain 将API层规格转换为Domain层规格
func (c *SpecsConverter) APIToDomain(apiSpecs *api.ModelSpecs) *domain.ModelSpecs {
	if apiSpecs == nil {
		return nil
	}

	// 直接复制字段，因为结构已经统一
	domainSpecs := &domain.ModelSpecs{
		MaxContextLength:    apiSpecs.MaxContextLength,
		ModelFamily:         apiSpecs.ModelFamily,
		SupportThinking:     apiSpecs.SupportThinking,
		EmbeddingDimensions: apiSpecs.EmbeddingDimensions,
		EmbeddingTokens:     apiSpecs.EmbeddingTokens,
	}

	return domainSpecs
}
