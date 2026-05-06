package client

import (
	"context"
	"encoding/json"
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	localerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	grpcCodes "google.golang.org/grpc/codes"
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
		return nil, api.NewErrInternalWithMessage("platform connection is not available")
	}

	mrClient := pbcenter.NewModelServiceClient(c.platformConn)

	req := &pbcenter.BatchPreCheckRevisionInfoRequest{
		Header:       h,
		RevisionIds:  []string{revision.String()},
		IncludeModel: true,
	}
	logger := trace.GetLogger(ctx)
	logger.Debugw("[ModelRepo] precheck model revision", "model", model, "revision", revision)
	resp, err := mrClient.BatchPreCheckRevisionInfo(ctx, req)
	if err != nil {
		logger.Errorw("[ModelRepo] failed to precheck model revision", "error", err)
		if rpcErr := localerrors.AsRPCError(err); rpcErr != nil {
			switch rpcErr.RPCCode {
			case grpcCodes.PermissionDenied, grpcCodes.Unauthenticated:
				return nil, fmt.Errorf("%w: %s", api.ErrPermissionDenied, rpcErr.Message)
			case grpcCodes.InvalidArgument, grpcCodes.NotFound, grpcCodes.FailedPrecondition:
				return nil, api.NewErrValidation("revision", rpcErr.Message)
			}
		}
		return nil, api.NewErrInternal(err)
	}

	if !resp.Success {
		// 没有权限或者版本不可用， 对应4xx错误
		logger.Errorw("[ModelRepo] failed to precheck model revision", "error", "no available or no permission")
		return nil, api.NewErrValidation("revision", "no available or no permission")
	}

	// 查找指定的版本
	var targetRevision *pbcenter.ModelRevisionInfo
	for _, rev := range resp.RevisionInfos {
		logger.Debugw("[ModelRepo] revision", "revision", rev)
		if rev.RevisionId == revision.String() && rev.ModelId == model.String() {
			targetRevision = rev
			break
		}
	}

	if targetRevision == nil {
		err = fmt.Errorf("revision not found for model: %s, revision: %s", model.String(), revision.String())
		logger.Errorw("[ModelRepo] failed to get model revision", "error", err)
		return nil, api.NewErrValidation("revision", "not found for model")
	}

	// 添加模型的基本属性
	attributes := make(map[string]string)
	mergeModelSpecsToAttributes(attributes, targetRevision)
	logger.Debugw("[ModelRepo] get model revision success", "modelInfo", attributes)

	return &api.ModelInfo{
		ID:         *model,
		Revision:   *revision,
		ServedName: targetRevision.SourceName,
		Type:       targetRevision.ModelType,
		Attributes: attributes,
	}, nil
}

// mergeModelSpecsToAttributes 将ModelSpecs中的属性合并到Attributes map中
func mergeModelSpecsToAttributes(attributes map[string]string, revision *pbcenter.ModelRevisionInfo) {
	if revision == nil {
		return
	}
	// modelrepo 已将 model_usage 升级为 model_usages，这里按 list 写入 Attributes。
	// Attributes 是 map[string]string，因此使用 JSON 数组字符串承载。
	if b, err := json.Marshal(revision.ModelUsages); err == nil {
		attributes["usages"] = string(b)
	} else {
		attributes["usages"] = "[]"
	}
	attributes["language"] = revision.ModelLanguage
	attributes["storage_path"] = revision.FileMountPath

	if revision.ModelSpecs == nil {
		return
	}

	// LLM相关字段
	if revision.ModelType == string(types.ModelTypeLLM) {
		if revision.ModelSpecs.GetSupportThinking() {
			attributes["support_thinking"] = fmt.Sprintf("%t", revision.ModelSpecs.GetSupportThinking())
		}
	}

	if revision.ModelSpecs.GetMaxContextLength() > 0 {
		attributes["max_context_length"] = fmt.Sprintf("%d", revision.ModelSpecs.GetMaxContextLength())
	}
	if revision.ModelSpecs.GetModelFamily() != "" {
		attributes["model_family"] = revision.ModelSpecs.GetModelFamily()
	}

	// Embedding相关字段
	if revision.ModelSpecs.GetEmbeddingDimensions() > 0 {
		attributes["embedding_dimensions"] = fmt.Sprintf("%d", revision.ModelSpecs.GetEmbeddingDimensions())
	}
	if revision.ModelSpecs.GetEmbeddingTokens() > 0 {
		attributes["embedding_tokens"] = fmt.Sprintf("%d", revision.ModelSpecs.GetEmbeddingTokens())
	}
}

// BatchGetModelUnitWithIDs 批量获取模型单元信息
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - units []*commonapi.ModelUnit：模型单元列表，1-100个
//
// 返回值：
// - map[string]*commonapi.ModelUnitInfo: 成功查询到的模型单元信息映射，key为ID字符串
// - error: 查询成功返回nil；如果无权限或获取失败则返回相应错误
func (c *realExternalClient) BatchGetModelUnitWithIDs(
	ctx context.Context,
	units []*commonapi.ModelUnit,
) (map[string]*commonapi.ModelUnitInfo, error) {
	if c.platformConn == nil {
		return nil, api.NewErrInternalWithMessage("platform connection is not available")
	}

	if len(units) == 0 {
		return nil, nil
	}

	logger := trace.GetLogger(ctx)

	// 将 api.ModelUnit 转换为 pbcenter.ModelUnit
	pbUnits := make([]*pbcenter.ModelUnit, len(units))
	for i, unit := range units {
		pbUnits[i] = &pbcenter.ModelUnit{
			Type: unit.Type,
			Id:   unit.ID.String(),
		}
	}

	req := &pbcenter.BatchGetModelUnitWithIDsRequest{
		Header:     util.CreateServiceHeader(),
		ModelUnits: pbUnits,
	}

	response, err := pbcenter.NewModelServiceClient(c.platformConn).BatchGetModelUnitWithIDs(ctx, req)
	if err != nil {
		logger.Errorw("[ModelRepo] failed to BatchGetModelUnitWithIDs", "error", err)
		return nil, err
	}

	if len(response.BadIds) > 0 {
		logger.Errorw("[ModelRepo] failed to BatchGetModelUnitWithIDs", "bad_ids", response.BadIds)
		return nil, fmt.Errorf("failed to BatchGetModelUnitWithIDs: bad_ids: %v", response.BadIds)
	}

	// 将 pbcenter.ModelUnitInfo 转换为 commonapi.ModelUnitInfo
	result := make(map[string]*commonapi.ModelUnitInfo, len(response.ModelUnits))
	for id, pbInfo := range response.ModelUnits {
		unitID, err := types.ParseUUID(pbInfo.Id)
		if err != nil {
			logger.Warnw("[ModelRepo] failed to parse unit ID", "id", pbInfo.Id, "error", err)
			continue
		}
		result[id] = &commonapi.ModelUnitInfo{
			Type: pbInfo.Type,
			ID:   unitID,
			Name: pbInfo.Name,
		}
	}

	return result, nil
}
