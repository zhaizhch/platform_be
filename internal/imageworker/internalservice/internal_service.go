// Package internalservice 提供内部服务实现，用于处理异步镜像操作
// 包括镜像导入、保存、删除和清理等操作
package internalservice

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
)

// OperationType 定义操作类型枚举
// 用于标识不同的异步操作类型
type OperationType string

const (
	// OperationImport 表示导入镜像操作
	OperationImport OperationType = "import"
	// OperationSave 表示保存镜像操作
	OperationSave OperationType = "save"
	// OperationDelete 表示删除镜像操作
	OperationDelete OperationType = "delete"
	// OperationCleanup 表示清理镜像操作
	OperationCleanup OperationType = "cleanup"
	// OperationShare 表示分享镜像操作
	OperationShare OperationType = "share"
)

// InternalService 内部操作服务结构体
// 负责处理各种异步镜像操作，包括导入、保存、删除和清理等
// 包含配额管理客户端、镜像仓库和操作仓库的依赖
// 注意：registry字段已移除以支持配置热更新，每次操作时动态创建
//
// 字段说明:
// - quotaClient: 配额管理服务客户端，用于配额相关操作
// - imageRepo: 镜像数据仓库接口，用于镜像CRUD操作
// - opRepo: 操作记录仓库接口，用于操作记录CRUD操作
type InternalService struct {
	quotaClient clients.QuotaClient
	imageRepo   repositories.ImageRepository
	opRepo      repositories.OperationRepository
	// registry字段已移除以支持配置热更新
}

// NewInternalService 创建并返回一个新的 InternalService 实例
// 提供处理镜像异步操作所需的所有仓库与配额管理依赖
//
// 参数:
// - quotaClient: 配额管理服务客户端实例
// - imageRepo: 镜像数据仓库实现
// - opRepo: 操作记录仓库实现
//
// 返回值:
// - *InternalService: 初始化完成的内部服务对象
//
// 处理流程:
// 1. 组装传入依赖到 InternalService 结构体
// 2. 返回构造完成的实例
func NewInternalService(
	quotaClient clients.QuotaClient,
	imageRepo repositories.ImageRepository,
	opRepo repositories.OperationRepository,
) *InternalService {
	zap.S().Info("internal service initialized")
	return &InternalService{
		quotaClient: quotaClient,
		imageRepo:   imageRepo,
		opRepo:      opRepo,
	}
}

// OperationHandler 表示用于处理消息的回调函数类型
type OperationHandler func([]byte) error

// RecoverRunningOperations 恢复处于运行中状态的操作
// 在服务启动时被调用，用于重新调度状态为 Running 的异步任务
//
// 参数:
// - handler: 处理已序列化操作负载的回调，用于复用消息处理逻辑
//
// 返回值:
// - error: 恢复过程中产生的错误，成功时返回 nil
//
// 处理流程:
// 1. 校验 handler 是否有效
// 2. 查询状态为 Running 的操作集合
// 3. 为每个操作生成负载并通过 handler 重新触发
// 4. 记录触发失败的日志并继续其他操作
func (s *InternalService) RecoverRunningOperations(handler OperationHandler) error {
	if handler == nil {
		zap.S().Error("recover running operations: operation handler is nil")
		return fmt.Errorf("operation handler is nil")
	}

	zap.S().Info("recover running operations invoked")
	deadline := time.Now().Add(time.Second)
	runningOps, err := s.opRepo.ListByStatusBefore(models.Running, deadline)
	if err != nil {
		zap.S().Errorf("startup failover: list running operations failed: %v", err)
		return fmt.Errorf("startup failover: list running operations failed: %w", err)
	}
	zap.S().Infow(
		"recover running operations fetched",
		"count", len(runningOps),
		"deadline", deadline,
	)

	for _, op := range runningOps {
		zap.S().
			Infof("startup failover: retrigger running operation %s (type=%d)", op.ID.String(), op.OperationType)
		if err := s.triggerOperation(op, handler); err != nil {
			zap.S().Errorf("startup failover: operation %s trigger failed: %v", op.ID.String(), err)
		}
	}

	return nil
}

// RecoverPendingOperations 重试长时间未启动的 Pending 操作
// 基于配置的自动触发间隔筛选目标操作并重新发送消息
//
// 参数:
// - interval: Pending 操作自动触发的等待时长
// - handler: 处理操作负载的回调
//
// 返回值:
// - error: 恢复过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 校验 handler 有效性并处理无效间隔
// 2. 计算时间阈值并查询超时 Pending 操作
// 3. 将符合条件的操作逐个标记为运行中并触发 handler
// 4. 记录触发失败的错误信息
func (s *InternalService) RecoverPendingOperations(
	interval time.Duration,
	handler OperationHandler,
) error {
	logger := zap.S()
	if handler == nil {
		logger.Error("recover pending operations: operation handler is nil")
		return fmt.Errorf("operation handler is nil")
	}
	if interval <= 0 {
		logger.Errorf("recover pending operations: invalid interval %v", interval)
		return nil
	}

	logger.Infow("recover pending operations invoked", "interval", interval)

	pendingCutoff := time.Now().Add(-interval)
	pendingOps, err := s.opRepo.ListByStatusBefore(models.Pending, pendingCutoff)
	if err != nil {
		logger.Errorf(
			"recover pending operations: list pending operations before %s failed: %v",
			pendingCutoff,
			err,
		)
		return fmt.Errorf("list pending operations before %s failed: %w", pendingCutoff, err)
	}
	logger.Infow(
		"recover pending operations fetched",
		"count",
		len(pendingOps),
		"cutoff",
		pendingCutoff,
	)

	for _, op := range pendingOps {
		if err := s.startPendingOperation(op, handler); err != nil {
			logger.Errorf("failover: operation %s trigger failed: %v", op.ID.String(), err)
		}
	}

	return nil
}

// startPendingOperation 将 Pending 操作标记为运行中并重新触发执行
// 在故障恢复阶段使用，以推进长时间未开始的任务
//
// 参数:
// - op: 需要恢复的镜像操作记录
// - handler: 负责处理消息负载的回调函数
//
// 返回值:
// - error: 状态更新或触发失败时返回错误，成功时返回 nil
//
// 处理流程:
// 1. 校验 handler 是否有效
// 2. 更新操作状态和时间戳为 Running
// 3. 持久化最新状态
// 4. 构造消息并通过 handler 重新执行
func (s *InternalService) startPendingOperation(
	op *models.ImageOperation,
	handler OperationHandler,
) error {
	if handler == nil {
		zap.S().Error("start pending operation: operation handler is nil")
		return fmt.Errorf("operation handler is nil")
	}

	zap.S().Infow(
		"failover: promoting pending operation",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	now := time.Now()
	op.Status = models.Running
	op.StartedAt = &now
	op.UpdatedAt = &now
	op.CompletedAt = nil
	op.Message = ""
	op.Progress = 0
	if err := s.opRepo.Update(op); err != nil {
		return fmt.Errorf("failover: failed to mark operation %s running: %w", op.ID.String(), err)
	}

	return s.triggerOperation(op, handler)
}

// triggerOperation 构造操作负载并调用回调执行
// 将数据库中的操作信息转换为 MQ 消息实现重放
//
// 参数:
// - op: 当前待触发的操作记录
// - handler: 消息处理回调，实现实际业务逻辑
//
// 返回值:
// - error: 序列化或执行失败时返回的错误
//
// 处理流程:
// 1. 构造符合 MQ 要求的消息负载
// 2. 失败时调用 markOperationFailed 做降级
// 3. 成功时调用 handler 执行业务处理
func (s *InternalService) triggerOperation(
	op *models.ImageOperation,
	handler OperationHandler,
) error {
	if handler == nil {
		zap.S().Error("trigger operation: operation handler is nil")
		return fmt.Errorf("operation handler is nil")
	}

	message, traceID, err := s.buildOperationPayload(op)
	if err != nil {
		s.markOperationFailed(op, err)
		return err
	}

	zap.S().Infow(
		"failover: dispatching operation",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", traceID,
	)

	if err := handler(message); err != nil {
		zap.S().Errorw(
			"failover: handler execution failed",
			"operation_id", op.ID.String(),
			"operation_type", op.OperationType,
			"trace_id", traceID,
			"error", err,
		)
		return err
	}

	return nil
}

// buildOperationPayload 根据操作类型构造 JSON 消息负载
// 动态加载配置并调用具体构造函数生成 MQ 消息
//
// 参数:
// - op: 包含目标镜像与操作类型的信息记录
//
// 返回值:
// - []byte: 序列化后的消息负载
// - string: 消息关联的 Trace ID
// - error: 构造失败时返回的错误
//
// 处理流程:
// 1. 读取配置快照获取镜像命名所需信息
// 2. 按操作类型路由至指定的负载构造函数
// 3. 返回已构造的消息、Trace ID 与错误信息
func (s *InternalService) buildOperationPayload(op *models.ImageOperation) ([]byte, string, error) {
	imageCfg, err := s.fetchImageConfig()
	if err != nil {
		return nil, "", err
	}

	switch op.OperationType {
	case models.ImportOp:
		return s.buildImportPayload(op, imageCfg)
	case models.CopyOp:
		return s.buildSharePayload(op, imageCfg)
	case models.DeleteOp:
		return s.buildDeletePayload(op, imageCfg)
	default:
		return nil, "", fmt.Errorf("unsupported operation type %d", op.OperationType)
	}
}

// fetchImageConfig 加载镜像服务配置
//
// 参数:
// - 无
//
// 返回值:
// - *config.ImageConfig: 镜像相关配置结构
// - error: 配置未初始化时返回错误
//
// 处理流程:
// 1. 调用全局配置读取方法获取最新快照
// 2. 校验配置是否初始化
// 3. 返回镜像配置引用
func (s *InternalService) fetchImageConfig() (*config.ImageConfig, error) {
	configSnapshot := config.GetConfig()
	if configSnapshot == nil {
		zap.S().Error("fetch image config: configuration not initialized")
		return nil, fmt.Errorf("configuration not initialized")
	}
	return &configSnapshot.Image, nil
}

// buildImportPayload 构造导入操作负载
//
// 参数:
// - op: 导入镜像操作记录
// - imageCfg: 镜像服务配置
//
// 返回值:
// - []byte: 序列化后的导入消息
// - string: 消息 Trace ID
// - error: 构造失败时返回错误
//
// 处理流程:
// 1. 查询目标镜像并校验来源信息
// 2. 生成内部/外部 FQIN 并组装消息体
// 3. 序列化消息并记录日志后返回
func (s *InternalService) buildImportPayload(
	op *models.ImageOperation,
	imageCfg *config.ImageConfig,
) ([]byte, string, error) {
	logger := zap.S().With(
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	image, err := s.imageRepo.GetByID(op.TargetID)
	if err != nil {
		logger.Errorf("failed to load image for import: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load image %s for import operation: %w",
			op.TargetID.String(),
			err,
		)
	}
	if image.SourceFrom == "" {
		logger.Error("import operation missing source reference")
		return nil, "", fmt.Errorf("import operation %s missing source", op.ID.String())
	}
	payload := utils.ImageImportMessage{
		ImageID:       image.ID.String(),
		OperationID:   op.ID.String(),
		InternalFQIN:  utils.GenerateFQIN(image.Type, image.Fqin, imageCfg),
		ExternalFQIN:  image.SourceFrom,
		OperationType: "import",
		TraceID:       types.NewUUID().String(),
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal import payload: %v", err)
		return nil, payload.TraceID, fmt.Errorf("failed to marshal import payload: %w", err)
	}
	zap.S().Infow(
		"failover: built import payload",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", payload.TraceID,
	)
	return message, payload.TraceID, nil
}

// buildSharePayload 构造分享操作负载
//
// 参数:
// - op: 分享镜像操作记录
// - imageCfg: 镜像服务配置
//
// 返回值:
// - []byte: 序列化后的分享消息
// - string: 消息 Trace ID
// - error: 构造失败时返回错误
//
// 处理流程:
// 1. 查询目标与原始镜像信息
// 2. 校验原镜像 ID 并生成新旧 FQIN
// 3. 序列化消息并记录日志后返回
func (s *InternalService) buildSharePayload(
	op *models.ImageOperation,
	imageCfg *config.ImageConfig,
) ([]byte, string, error) {
	logger := zap.S().With(
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	image, err := s.imageRepo.GetByID(op.TargetID)
	if err != nil {
		logger.Errorf("failed to load target image for share: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load target image %s for share operation: %w",
			op.TargetID.String(),
			err,
		)
	}
	originID, err := types.ParseUUID(image.SourceFrom)
	if err != nil {
		logger.Errorf("invalid origin image id for share: %v", err)
		return nil, "", fmt.Errorf(
			"invalid origin image id %s for operation %s: %w",
			image.SourceFrom,
			op.ID.String(),
			err,
		)
	}
	originImage, err := s.imageRepo.GetByID(originID)
	if err != nil {
		logger.Errorf("failed to load origin image for share: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load origin image %s for share operation %s: %w",
			originID.String(),
			op.ID.String(),
			err,
		)
	}
	payload := utils.ImageShareMessage{
		OriginImageID: originID.String(),
		NewImageID:    image.ID.String(),
		OriginFQIN:    utils.GenerateFQIN(originImage.Type, originImage.Fqin, imageCfg),
		NewFQIN:       utils.GenerateFQIN(image.Type, image.Fqin, imageCfg),
		OperationID:   op.ID.String(),
		OperationType: "share",
		TraceID:       types.NewUUID().String(),
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal share payload: %v", err)
		return nil, payload.TraceID, fmt.Errorf("failed to marshal share payload: %w", err)
	}
	zap.S().Infow(
		"failover: built share payload",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", payload.TraceID,
	)
	return message, payload.TraceID, nil
}

// buildDeletePayload 构造删除操作负载
//
// 参数:
// - op: 删除镜像操作记录
// - imageCfg: 镜像服务配置
//
// 返回值:
// - []byte: 序列化后的删除消息
// - string: 消息 Trace ID
// - error: 构造失败时返回错误
//
// 处理流程:
// 1. 查询目标镜像信息
// 2. 生成内部 FQIN 并组装消息体
// 3. 序列化消息并记录日志后返回
func (s *InternalService) buildDeletePayload(
	op *models.ImageOperation,
	imageCfg *config.ImageConfig,
) ([]byte, string, error) {
	logger := zap.S().With(
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	image, err := s.imageRepo.GetByID(op.TargetID)
	if err != nil {
		logger.Errorf("failed to load image for delete: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load image %s for delete operation: %w",
			op.TargetID.String(),
			err,
		)
	}
	payload := utils.ImageDeleteMessage{
		ImageID:       image.ID.String(),
		OperationID:   op.ID.String(),
		InternalFQIN:  utils.GenerateFQIN(image.Type, image.Fqin, imageCfg),
		OperationType: "delete",
		TraceID:       types.NewUUID().String(),
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal delete payload: %v", err)
		return nil, payload.TraceID, fmt.Errorf("failed to marshal delete payload: %w", err)
	}
	zap.S().Infow(
		"failover: built delete payload",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", payload.TraceID,
	)
	return message, payload.TraceID, nil
}

// markOperationFailed 将操作与目标镜像标记为失败
// 作为触发流程中的降级逻辑，防止任务无限重试
//
// 参数:
// - op: 需要更新的操作记录
// - reason: 失败原因，用于记录错误信息
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 兜底错误信息，保证 reason 非空
// 2. 更新操作状态、消息与时间戳
// 3. 持久化操作状态并根据需要更新镜像状态
func (s *InternalService) markOperationFailed(op *models.ImageOperation, reason error) {
	if reason == nil {
		reason = fmt.Errorf("unknown failover error")
	}
	zap.S().Errorw(
		"failover: marking operation failed",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"reason", reason.Error(),
	)
	now := time.Now()
	op.Status = models.FailedOp
	op.Message = reason.Error()
	op.CompletedAt = &now
	op.UpdatedAt = &now
	if err := s.opRepo.Update(op); err != nil {
		zap.S().Errorf("failover: failed to update operation %s to failed: %v", op.ID.String(), err)
	}
	if op.TargetType == models.ImageTarget {
		if err := s.imageRepo.SetStatus(op.TargetID, models.Failed); err != nil {
			zap.S().
				Errorf("failover: failed to set image %s status to failed: %v", op.TargetID.String(), err)
		}
	}
}

// HandleOperation 处理异步操作请求的主入口函数
// 根据操作类型分发到具体的处理函数
//
// 参数:
// - ctx: 上下文对象，用于传递请求上下文信息
// - opType: 操作类型枚举值，指定要执行的操作类型
// - payload: 操作负载数据，JSON格式的字节数组
//
// 返回值:
// - error: 操作执行过程中遇到的错误，成功时返回nil
//
// 处理流程:
// 1. 动态创建registry实例（支持配置热更新）
// 2. 根据操作类型调用相应的处理函数
// 3. 返回处理结果或错误
func (s *InternalService) HandleOperation(
	ctx context.Context,
	opType OperationType,
	payload []byte,
) error {
	zap.S().Infow("handle operation invoked", "operation_type", opType)
	// 创建registry实例（支持配置热更新）
	registry, err := clients.NewRegistry()
	if err != nil {
		zap.S().Errorf("failed to create registry instance: %v", err)
		return fmt.Errorf("创建registry实例失败: %w", err)
	}

	switch opType {
	case OperationImport:
		return s.handleImport(ctx, payload, registry)
	case OperationSave:
		return s.handleSave(ctx, payload, registry)
	case OperationDelete:
		return s.handleDelete(ctx, payload, registry)
	case OperationShare:
		return s.handleShare(ctx, payload, registry)
	default:
		return nil
	}
}

// handleShare 处理镜像分享（物理复制）操作
// 将源镜像复制到目标 FQIN，并更新操作与镜像状态
//
// 参数:
// - ctx: 请求上下文，当前未使用
// - payload: 分享操作的 JSON 负载
// - registry: 镜像仓库客户端，用于执行复制
//
// 返回值:
// - error: 分享过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 解析 payload 并构建日志上下文
// 2. 校验并更新操作状态为 Running
// 3. 调用 registry 复制镜像并更新目标镜像状态
// 4. 完成操作记录并返回执行结果
func (s *InternalService) handleShare(
	_ context.Context,
	payload []byte,
	registry clients.RegistryClient,
) error {
	var sharePayload utils.ImageShareMessage
	if err := json.Unmarshal(payload, &sharePayload); err != nil {
		zap.S().Errorf("failed to parse share payload: %v", err)
		return fmt.Errorf("failed to parse share payload: %w", err)
	}
	logger := zap.S().With("trace_id", sharePayload.TraceID)
	logger.Infof(
		"Handling share operation: operation_id=%s, origin_image_id=%s, new_image_id=%s",
		sharePayload.OperationID,
		sharePayload.OriginImageID,
		sharePayload.NewImageID,
	)

	operation, err := s.getAndValidateOperation(sharePayload.OperationID, logger)
	if err != nil {
		return err
	}

	if err := s.updateOperationToRunning(operation, logger); err != nil {
		return err
	}

	// 物理复制镜像
	if err := registry.CopyImage(sharePayload.OriginFQIN, sharePayload.NewFQIN); err != nil {
		logger.Errorf("failed to copy image for share: %v", err)
		_ = s.imageRepo.SetStatus(types.MustParseUUID(sharePayload.NewImageID), models.Failed)
		return fmt.Errorf("failed to copy image for share: %w", err)
	}
	// 更新新镜像状态为Active
	_ = s.imageRepo.SetStatus(types.MustParseUUID(sharePayload.NewImageID), models.Active)
	logger.Infof(
		"image shared successfully: %s -> %s",
		sharePayload.OriginFQIN,
		sharePayload.NewFQIN,
	)

	newImage, err := s.imageRepo.GetByID(types.MustParseUUID(sharePayload.NewImageID))
	if err != nil {
		logger.Warnf(
			"skip quota deduction for shared image %s: %v",
			sharePayload.NewImageID,
			err,
		)
		return nil
	}

	s.applyQuotaUsage(newImage, sharePayload.TraceID, newImage.Size, true, "deduct", logger)

	if err := s.completeOperation(operation, logger); err != nil {
		return err
	}

	return nil
}

// handleImport 处理镜像导入操作
// 将外部镜像复制到内部仓库并维护操作与镜像状态
//
// 参数:
// - ctx: 请求上下文，当前未使用
// - payload: 导入操作的 JSON 负载
// - registry: 镜像仓库客户端，用于执行复制
//
// 返回值:
// - error: 导入过程中发生的错误，成功时返回 nil
//
// 处理流程:
// 1. 解析 payload 并生成带 trace 的日志
// 2. 校验操作并更新状态为 Running
// 3. 调用 registry 复制镜像，失败时回滚状态
// 4. 刷新镜像元数据并完成操作
func (s *InternalService) handleImport(
	_ context.Context,
	payload []byte,
	registry clients.RegistryClient,
) error {
	importPayload, logger, err := s.parseImportPayload(payload)
	if err != nil {
		return err
	}

	operation, err := s.getAndValidateOperation(importPayload.OperationID, logger)
	if err != nil {
		return err
	}

	if err := s.updateOperationToRunning(operation, logger); err != nil {
		return err
	}

	if err := s.copyImage(registry, &importPayload, operation, logger); err != nil {
		// 更新镜像状态为失败
		//nolint:errcheck // 忽略更新错误，记录主要错误
		s.imageRepo.SetStatus(types.MustParseUUID(importPayload.ImageID), models.Failed)
		return err
	}

	updatedImage, err := s.updateImageStatus(types.MustParseUUID(importPayload.ImageID), operation, logger)
	if err != nil {
		return err
	}

	if updatedImage != nil {
		s.applyQuotaUsage(updatedImage, importPayload.TraceID, updatedImage.Size, true, "deduct", logger)
	}

	if err := s.completeOperation(operation, logger); err != nil {
		return err
	}

	return nil
}

// parseImportPayload 解析导入操作的 payload 并返回日志上下文
//
// 参数:
// - payload: 原始导入消息的 JSON 字节
//
// 返回值:
// - utils.ImageImportMessage: 解析后的导入参数
// - *zap.SugaredLogger: 带 trace 信息的日志对象
// - error: 解析失败时返回的错误
//
// 处理流程:
// 1. 使用 json.Unmarshal 解码 payload
// 2. 构建包含 trace_id 的日志实例
// 3. 返回解码结果与日志对象
func (s *InternalService) parseImportPayload(
	payload []byte,
) (utils.ImageImportMessage, *zap.SugaredLogger, error) {
	var importPayload utils.ImageImportMessage

	if err := json.Unmarshal(payload, &importPayload); err != nil {
		zap.S().Errorf("failed to parse import payload: %v", err)
		return importPayload, nil, fmt.Errorf("failed to parse import payload: %w", err)
	}

	logger := zap.S().With("trace_id", importPayload.TraceID)
	logger.Infof(
		"Starting import operation: image_id=%s, operation_id=%s, internal_fqin=%s, external_fqin=%s",
		importPayload.ImageID,
		importPayload.OperationID,
		importPayload.InternalFQIN,
		importPayload.ExternalFQIN,
	)

	return importPayload, logger, nil
}

// getAndValidateOperation 根据 ID 获取操作记录并验证状态
//
// 参数:
// - operationID: 目标操作的唯一标识
// - logger: 日志实例，用于输出错误信息
//
// 返回值:
// - *models.ImageOperation: 合法的操作记录
// - error: 查询失败或状态不合法时返回的错误
//
// 处理流程:
// 1. 通过仓库查询操作记录
// 2. 校验操作状态是否为 Pending 或 Running
// 3. 返回检查通过的操作
func (s *InternalService) getAndValidateOperation(
	operationID string,
	logger *zap.SugaredLogger,
) (*models.ImageOperation, error) {
	operation, err := s.opRepo.GetByID(operationID)
	if err != nil {
		logger.Errorf("failed to get operation: %v", err)
		return nil, fmt.Errorf("failed to get operation: %w", err)
	}

	if operation.Status != models.Pending && operation.Status != models.Running {
		logger.Errorf(
			"operation is not in pending or running status, current status: %s",
			operation.Status,
		)
		return nil, fmt.Errorf(
			"operation is not in pending or running status, current status: %v",
			operation.Status,
		)
	}

	logger.Infof("operation %s validated successfully", operationID)

	return operation, nil
}

// updateOperationToRunning 将操作状态更新为 Running
//
// 参数:
// - operation: 需要更新的操作记录
// - logger: 日志实例，用于记录更新结果
//
// 返回值:
// - error: 更新数据库失败时返回的错误
//
// 处理流程:
// 1. 若操作为空则直接返回
// 2. 更新状态及开始时间为当前时刻
// 3. 持久化改动并输出日志
func (s *InternalService) updateOperationToRunning(
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) error {
	if operation == nil {
		return nil
	}

	operation.Status = models.Running
	now := time.Now()
	if operation.StartedAt == nil {
		operation.StartedAt = &now
	} else {
		*operation.StartedAt = now
	}
	if err := s.opRepo.Update(operation); err != nil {
		logger.Errorf("failed to update operation to running: %v", err)
		return fmt.Errorf("failed to update operation: %w", err)
	}
	logger.Infof("operation status updated to running")
	return nil
}

// copyImage 调用 registry 将外部镜像复制到内部
//
// 参数:
// - registry: 镜像仓库客户端
// - importPayload: 导入消息体，提供 FQIN 信息
// - operation: 当前操作记录
// - logger: 日志实例
//
// 返回值:
// - error: 复制失败时返回的错误
//
// 处理流程:
// 1. 若操作为空则直接返回
// 2. 调用 registry.CopyImage 执行复制
// 3. 失败时更新操作状态并写入日志
func (s *InternalService) copyImage(
	registry clients.RegistryClient,
	importPayload *utils.ImageImportMessage,
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) error {
	if operation == nil {
		return nil
	}

	if err := registry.CopyImage(importPayload.ExternalFQIN, importPayload.InternalFQIN); err != nil {
		operation.Status = models.FailedOp
		operation.Message = err.Error()
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		s.opRepo.Update(operation) //nolint:errcheck // 忽略更新错误，记录主要错误
		logger.Errorf("failed to copy image: %v", err)
		return fmt.Errorf("failed to copy image: %w", err)
	}
	logger.Infof("image copied successfully")
	return nil
}

// updateImageStatus 在导入成功后更新镜像元数据
// 查询镜像实体、更新状态并返回最新的镜像信息。
//
// 参数:
// - imageID: 镜像唯一标识
// - operation: 当前操作记录
// - logger: 日志实例
//
// 返回值:
// - *models.Image: 更新后的镜像实体，失败时返回 nil
// - error: 查询或更新镜像失败时返回的错误
//
// 处理流程:
// 1. 若操作为空直接返回
// 2. 查询镜像元数据，失败时标记操作失败
// 3. 更新镜像状态为 Active 并持久化
// 4. 返回更新后的镜像及错误信息
func (s *InternalService) updateImageStatus(
	imageID types.UUID,
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) (*models.Image, error) {
	if operation == nil {
		return nil, nil
	}

	image, err := s.imageRepo.GetByID(imageID)
	if err != nil {
		operation.Status = models.FailedOp
		operation.Message = fmt.Sprintf(
			"copy image succeeded but get image meta data failed: %v",
			err,
		)
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		s.opRepo.Update(operation) //nolint:errcheck // 忽略更新错误，记录主要错误
		logger.Errorf("get image meta data failed: %v", err)
		return nil, fmt.Errorf("get image meta data failed: %w", err)
	}

	image.Status = models.Active
	if err := s.imageRepo.Update(image); err != nil {
		operation.Status = models.FailedOp
		operation.Message = fmt.Sprintf("failed to update image meta data: %v", err)
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		s.opRepo.Update(operation) //nolint:errcheck // 忽略更新错误，记录主要错误
		logger.Errorf("failed to update image meta data: %v", err)
		return nil, fmt.Errorf("failed to update image meta data: %w", err)
	}
	logger.Infof("image status updated to active")
	return image, nil
}

// completeOperation 将操作标记为成功完成
//
// 参数:
// - operation: 需要更新的操作记录
// - logger: 日志实例，用于记录成功信息
//
// 返回值:
// - error: 更新数据库失败时返回的错误
//
// 处理流程:
// 1. 若操作为空直接返回
// 2. 更新状态、进度和完成时间
// 3. 持久化改动并输出成功日志
func (s *InternalService) completeOperation(
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) error {
	if operation == nil {
		return nil
	}

	operation.Status = models.Success
	operation.Progress = 100
	operation.CompletedAt = &time.Time{}
	*operation.CompletedAt = time.Now()
	if err := s.opRepo.Update(operation); err != nil {
		logger.Errorf("failed to update operation when completing: %v", err)
		return fmt.Errorf("failed to update operation: %w", err)
	}
	logger.Infof("operation completed successfully")
	return nil
}

// handleSave 处理镜像保存操作
// 当前逻辑占位，后续实现镜像保存到仓库的能力
//
// 参数:
// - ctx: 请求上下文
// - payload: 保存操作的 JSON 负载
// - registry: 镜像仓库客户端实例
//
// 返回值:
// - error: 预留的错误返回，当前始终为 nil
//
// 处理流程:
// 1. 预留保存逻辑
// 2. 返回 nil 表示暂未实现
func (s *InternalService) handleSave(_ context.Context, _ []byte, _ clients.RegistryClient) error {
	// TODO: 实现镜像保存逻辑
	zap.S().Infow("handle save invoked", "operation_type", OperationSave)
	return nil
}

// handleDelete 处理镜像删除操作
// 根据 payload 调用 registry 删除镜像并同步状态
//
// 参数:
// - ctx: 请求上下文
// - payload: 删除操作的 JSON 负载
// - registry: 镜像仓库客户端实例（当前未直接使用）
//
// 返回值:
// - error: 删除过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 解析 payload 并构建日志上下文
// 2. 校验并更新操作状态为 Running
// 3. 创建 registry 客户端并执行删除
// 4. 更新镜像与操作状态，记录执行结果
func (s *InternalService) handleDelete(
	_ context.Context,
	payload []byte,
	_ clients.RegistryClient,
) error {
	// 实现镜像删除逻辑
	var deletePayload utils.ImageDeleteMessage
	if err := json.Unmarshal(payload, &deletePayload); err != nil {
		zap.S().Errorf("failed to parse delete payload: %v", err)
		return fmt.Errorf("failed to parse delete payload: %w", err)
	}
	logger := zap.S().With("trace_id", deletePayload.TraceID)
	logger.Infof("Starting delete operation: image_id=%s, operation_id=%s, internal_fqin=%s",
		deletePayload.ImageID,
		deletePayload.OperationID,
		deletePayload.InternalFQIN,
	)

	imageID := types.MustParseUUID(deletePayload.ImageID)
	imageForQuota, fetchErr := s.imageRepo.GetByID(imageID)
	if fetchErr != nil {
		logger.Warnf(
			"failed to load image %s for quota release: %v",
			deletePayload.ImageID,
			fetchErr,
		)
		imageForQuota = nil
	}

	operation, err := s.getAndValidateOperation(deletePayload.OperationID, logger)
	if err != nil {
		return err
	}
	if err := s.updateOperationToRunning(operation, logger); err != nil {
		return err
	}

	// 创建 registry 客户端
	registry, err := clients.NewRegistry()
	if err != nil {
		operation.Status = models.FailedOp
		operation.Message = err.Error()
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		if err := s.opRepo.Update(operation); err != nil {
			logger.Errorf("failed to update operation: %v", err)
		}
		logger.Errorf("failed to create registry client: %v", err)
		return err
	}

	// 删除镜像
	if err := registry.DeleteImage(deletePayload.InternalFQIN); err != nil {
		operation.Status = models.FailedOp
		operation.Message = err.Error()
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		if err := s.opRepo.Update(operation); err != nil {
			logger.Errorf("failed to update operation: %v", err)
		}
		logger.Errorf("failed to delete image: %v", err)
		return err
	}
	logger.Infof("image deleted successfully: %s", deletePayload.InternalFQIN)

	// 更新镜像状态为 Deleted
	if err := s.imageRepo.SetStatus(imageID, models.Deleted); err != nil {
		logger.Errorf("failed to set image status: %v", err)
	}

	if imageForQuota != nil {
		s.applyQuotaUsage(imageForQuota, deletePayload.TraceID, 0, true, "release", logger)
	}

	if err := s.completeOperation(operation, logger); err != nil {
		return err
	}

	return nil
}

// applyQuotaUsage 调用配额服务更新镜像使用量或归还配额
// 将镜像上下文转换为配额请求并调用配额管理服务。
//
// 参数:
// - image: 目标镜像实体
// - traceID: 链路追踪 ID，用于请求头
// - usageBytes: 需要上报的使用量（字节）
// - enforce: 是否强制更新使用量
// - action: 日志记录中的动作描述，例如 deduct 或 release
// - logger: 日志记录器
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 校验镜像实体与配额客户端是否就绪
// 2. 构造配额请求头与实体信息
// 3. 调用配额服务更新存储使用量
// 4. 根据调用结果输出日志
func (s *InternalService) applyQuotaUsage(
	image *models.Image,
	traceID string,
	usageBytes int64,
	enforce bool,
	action string,
	logger *zap.SugaredLogger,
) {
	if image == nil {
		logger.Warnf("skip storage quota %s: image is nil", action)
		return
	}
	if s.quotaClient == nil {
		logger.Debugf(
			"skip storage quota %s for image %s: quota client not initialized",
			action,
			image.ID.String(),
		)
		return
	}

	req, traceUserID, err := prepareQuotaUsageRequest(image, traceID, usageBytes, enforce)
	if err != nil {
		logger.Warnf(
			"skip storage quota %s for image %s: %v",
			action,
			image.ID.String(),
			err,
		)
		return
	}

	quotaCtx := trace.SetTraceInfo(context.Background(), req.GetHeader().GetTrace().GetId(), traceUserID)
	if _, err := s.quotaClient.PutStorageQuotaUsage(quotaCtx, req); err != nil {
		logger.Errorf(
			"failed to %s storage quota for image %s: %v",
			action,
			image.ID.String(),
			err,
		)
		return
	}

	logger.Infof("storage quota %s succeeded for image %s", action, image.ID.String())
}

// prepareQuotaUsageRequest 根据镜像信息构造配额请求
// 将镜像所有权映射为配额实体或用户信息，并生成请求头。
//
// 参数:
// - image: 目标镜像实体
// - traceID: 链路追踪 ID
// - usageBytes: 需要上报的存储使用量
// - enforce: 是否强制更新使用量
//
// 返回值:
// - *qmpb.StorageQuotaUsageRequest: 构造完成的配额请求
// - int64: 用于链路追踪的用户 ID
// - error: 构造过程中发生的错误
//
// 处理流程:
// 1. 校验镜像实体及必要字段
// 2. 初始化请求头并填充追踪信息
// 3. 根据镜像归属类型构造用户或实体信息
// 4. 返回配额请求与追踪用户 ID
func prepareQuotaUsageRequest(
	image *models.Image,
	traceID string,
	usageBytes int64,
	enforce bool,
) (*qmpb.StorageQuotaUsageRequest, int64, error) {
	if image == nil {
		return nil, 0, fmt.Errorf("image is nil")
	}

	header := &pbcommon.Header{}
	types.FillHeader(header)
	if traceID != "" {
		header.Trace.Id = traceID
	} else {
		header.Trace.Id = types.NewUUID().String()
	}

	usage := &pbcommon.StorageQuotaUsage{
		AssetType:  "image",
		AssetId:    image.ID.String(),
		UsageBytes: usageBytes,
		Enforce:    enforce,
		Precheck:   false,
	}

	var traceUserID int64

	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err != nil || ownerID <= 0 {
			return nil, 0, fmt.Errorf("invalid user owner id %q", image.OwnerID)
		}
		if image.ProjectID == nil || image.ProjectID.IsEmpty() {
			return nil, 0, fmt.Errorf(
				"project id is required for user image %s",
				image.ID.String(),
			)
		}
		usage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    ownerID,
				ProjectId: image.ProjectID.String(),
			},
		}
		header.User.Id = ownerID
		header.Context.ProjectId = image.ProjectID.String()
		header.Context.OrganizationId = uuidToString(image.OrganizationID)
		traceUserID = ownerID
	case types.OwnerTypeProject:
		if image.ProjectID == nil || image.ProjectID.IsEmpty() {
			return nil, 0, fmt.Errorf(
				"project id is required for project image %s",
				image.ID.String(),
			)
		}
		usage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: image.ProjectID.String(),
		}
		header.Context.ProjectId = image.ProjectID.String()
		header.Context.OrganizationId = uuidToString(image.OrganizationID)
		header.User.Id = image.CreatorID
		traceUserID = image.CreatorID
	case types.OwnerTypeOrganization:
		if image.OrganizationID == nil || image.OrganizationID.IsEmpty() {
			return nil, 0, fmt.Errorf(
				"organization id is required for organization image %s",
				image.ID.String(),
			)
		}
		usage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: image.OrganizationID.String(),
		}
		header.Context.OrganizationId = image.OrganizationID.String()
		header.User.Id = image.CreatorID
		traceUserID = image.CreatorID
	case types.OwnerTypePlatform:
		usage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: api.GetPlatformID().String(),
		}
		header.User.Id = image.CreatorID
		traceUserID = image.CreatorID
	default:
		return nil, 0, fmt.Errorf("unsupported owner type %v", image.OwnerType)
	}

	return &qmpb.StorageQuotaUsageRequest{
		Header:                header,
		StorageQuotaUsageList: []*pbcommon.StorageQuotaUsage{usage},
	}, traceUserID, nil
}

// uuidToString 安全地将 UUID 指针转换为字符串
// 指针为空或零值时返回空字符串。
//
// 参数:
// - id: 待转换的 UUID 指针
//
// 返回值:
// - string: UUID 的字符串表示，若为空则返回空串
//
// 处理流程:
// 1. 判断指针是否为空或零值
// 2. 非空时返回对应的字符串表示
func uuidToString(id *types.UUID) string {
	if id == nil || id.IsEmpty() {
		return ""
	}
	return id.String()
}
