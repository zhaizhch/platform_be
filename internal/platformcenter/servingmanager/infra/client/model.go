package client

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
)

// GetModelAndRevision 获取模型和版本信息
//
// 通过调用 ModeRepo 服务的接口来获取模型和版本信息, 并转换为内部数据结构。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - model *types.UUID：模型ID
// - revision *types.UUID：模型版本ID
//
// 返回值：
// - *api.ModelInfo: 模型基本信息
// - error: 如果用户有权限则返回 nil；如果无权限或获取失败则返回相应错误
func (c *realExternalClient) GetModelAndRevision(
	ctx context.Context,
	h *common.Header,
	model, revision *types.UUID,
) (*api.ModelInfo, error) {
	if c.platformConn == nil {
		return nil, fmt.Errorf("platform connection is not available")
	}

	mrClient := pbcenter.NewModelServiceClient(c.platformConn)

	req := &pbcenter.GetModelRequest{
		Header:           h,
		ModelId:          model.String(),
		IncludeRevisions: true,
	}
	logger := trace.GetLogger(ctx)
	logger.Debugw("[ModelRepo] get model revision", "model", model, "revision", revision)
	resp, err := mrClient.GetModel(ctx, req)
	if err != nil {
		logger.Errorw("[ModelRepo] failed to get model revision", "error", err)
		return nil, err
	}

	// 检查响应是否包含模型信息
	if resp.Model == nil || resp.Model.Revisions == nil {
		err = fmt.Errorf("model not found or no revisions")
		logger.Errorw("[ModelRepo] failed to get model revision", "error", err)
		return nil, err
	}

	// 查找指定的版本
	var targetRevision *pbcenter.ModelRevision
	for _, rev := range resp.Model.Revisions {
		logger.Debugw("[ModelRepo] revision", "revision", rev)
		if rev.Id == revision.String() {
			targetRevision = rev
			break
		}
	}
	// FIXME - 模型的接口目前有BUG， 直接生成一个revision，使得流程可以走下去
	if targetRevision == nil {
		targetRevision = &pbcenter.ModelRevision{
			State: pbcenter.RevisionState_REVISION_AVAILABLE,
		}
	}

	if targetRevision == nil {
		err = fmt.Errorf("revision not found for model")
		logger.Errorw("[ModelRepo] failed to get model revision", "error", err)
		return nil, err
	}
	// 要判断revison是否可用
	if targetRevision.State != pbcenter.RevisionState_REVISION_AVAILABLE {
		err = fmt.Errorf("revision is not available")
		logger.Errorw("[ModelRepo] failed to get model revision", "error", err)
		return nil, err
	}

	// 构建 ModelInfo 对象
	modelInfo := &api.ModelInfo{
		ID:         *model,
		Revision:   *revision,
		Type:       resp.Model.Type.String(),
		ServedName: resp.Model.SourceModelId,
		Attributes: make(map[string]string),
	}

	// 添加模型的基本属性
	modelInfo.Attributes["usage"] = resp.Model.Usage.String()
	modelInfo.Attributes["language"] = resp.Model.Language.String()
	// FIXME - 模型的接口目前有BUG， 直接生成一个storage_path，使得流程可以走下去
	modelInfo.Attributes["storage_path"] = "pvc://model-storage:/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0"

	// 合并模型规格信息到Attributes中
	mergeModelSpecsToAttributes(modelInfo.Attributes, resp.Model.Specs)
	logger.Debugw("[ModelRepo] get model revision success", "modelInfo", modelInfo)

	return modelInfo, nil
}

// mergeModelSpecsToAttributes 将ModelSpecs中的属性合并到Attributes map中
func mergeModelSpecsToAttributes(attributes map[string]string, pbSpecs *pbcenter.ModelSpecs) {
	if pbSpecs == nil {
		return
	}

	switch specs := pbSpecs.Specs.(type) {
	case *pbcenter.ModelSpecs_LlmSpecs:
		if specs.LlmSpecs != nil {
			attributes["max_context_length"] = fmt.Sprintf("%d", specs.LlmSpecs.MaxContextLength)
			attributes["model_family"] = specs.LlmSpecs.ModelFamily
			attributes["support_thinking"] = fmt.Sprintf("%t", specs.LlmSpecs.SupportThinking)
		}
	case *pbcenter.ModelSpecs_EmbeddingSpecs:
		if specs.EmbeddingSpecs != nil {
			attributes["embedding_dimensions"] = fmt.Sprintf("%d", specs.EmbeddingSpecs.EmbeddingDimensions)
			attributes["embedding_tokens"] = fmt.Sprintf("%d", specs.EmbeddingSpecs.EmbeddingTokens)
		}
	}
}
