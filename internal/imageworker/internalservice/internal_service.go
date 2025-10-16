// Package internalservice 提供内部服务实现，用于处理异步镜像操作
// 包括镜像导入、保存、删除和清理等操作
package internalservice

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
)

// OperationType 定义操作类型枚举
// 用于标识不同的异步操作类型
type OperationType string

// OperationImport represents an image import operation type.
const (
	OperationImport  OperationType = "import"
	OperationSave    OperationType = "save"
	OperationDelete  OperationType = "delete"
	OperationCleanup OperationType = "cleanup"
	OperationShare   OperationType = "share"
)

// InternalService 内部操作服务结构体
// 负责处理各种异步镜像操作，包括导入、保存、删除和清理等
// 包含配额管理客户端、镜像仓库和操作仓库的依赖
// 注意：registry字段已移除以支持配置热更新，每次操作时动态创建
//
// 字段说明:
// - quotaManagerClient: 配额管理服务客户端，用于配额相关操作
// - imageRepo: 镜像数据仓库接口，用于镜像CRUD操作
// - opRepo: 操作记录仓库接口，用于操作记录CRUD操作
type InternalService struct {
	quotaManagerClient quotamanager.QuotaManagerServiceClient
	imageRepo          repositories.ImageRepository
	opRepo             repositories.OperationRepository
	// registry字段已移除以支持配置热更新
}

// NewInternalService 创建并返回一个新的InternalService实例
//
// 参数:
// - quotaManagerClient: 配额管理服务客户端实例
// - imageRepo: 镜像数据仓库实例
// - opRepo: 操作记录仓库实例
//
// 返回值:
// - *InternalService: 初始化后的InternalService实例
func NewInternalService(
	quotaManagerClient quotamanager.QuotaManagerServiceClient,
	imageRepo repositories.ImageRepository,
	opRepo repositories.OperationRepository,
) *InternalService {
	return &InternalService{
		quotaManagerClient: quotaManagerClient,
		imageRepo:          imageRepo,
		opRepo:             opRepo,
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
func (s *InternalService) HandleOperation(ctx context.Context, opType OperationType, payload []byte) error {
	// 创建registry实例（支持配置热更新）
	registry, err := clients.NewRegistry()
	if err != nil {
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
func (s *InternalService) handleShare(_ context.Context, payload []byte, registry clients.RegistryClient) error {
	var sharePayload utils.ImageShareMessage
	if err := json.Unmarshal(payload, &sharePayload); err != nil {
		return fmt.Errorf("failed to parse share payload: %w", err)
	}
	logger := zap.S().With("trace_id", sharePayload.TraceID)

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
	logger.Infof("image shared successfully: %s -> %s", sharePayload.OriginFQIN, sharePayload.NewFQIN)
	return s.completeOperation(operation, logger)
}

// handleImport 处理镜像导入操作的内部函数
// 负责将外部镜像复制到内部仓库，并更新相关状态
func (s *InternalService) handleImport(_ context.Context, payload []byte, registry clients.RegistryClient) error {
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

	if err := s.updateImageStatus(types.MustParseUUID(importPayload.ImageID), operation, logger); err != nil {
		return err
	}

	return s.completeOperation(operation, logger)
}

// parseImportPayload 解析导入操作的payload
func (s *InternalService) parseImportPayload(payload []byte) (utils.ImageImportMessage, *zap.SugaredLogger, error) {
	var importPayload utils.ImageImportMessage

	if err := json.Unmarshal(payload, &importPayload); err != nil {
		return importPayload, nil, fmt.Errorf("failed to parse import payload: %w", err)
	}

	logger := zap.S().With("trace_id", importPayload.TraceID)
	logger.Infof("Starting import operation: image_id=%s, operation_id=%s, internal_fqin=%s, external_fqin=%s",
		importPayload.ImageID,
		importPayload.OperationID,
		importPayload.InternalFQIN,
		importPayload.ExternalFQIN,
	)

	return importPayload, logger, nil
}

// getAndValidateOperation 获取并验证操作记录
func (s *InternalService) getAndValidateOperation(
	operationID string,
	logger *zap.SugaredLogger,
) (*models.ImageOperation, error) {
	operation, err := s.opRepo.GetByID(operationID)
	if err != nil {
		return nil, fmt.Errorf("failed to get operation: %w", err)
	}

	if operation.Status != models.Pending {
		logger.Errorf("operation is not in pending status, current status: %s", operation.Status)
		return nil, fmt.Errorf("operation is not in pending status, current status: %v", operation.Status)
	}

	return operation, nil
}

// updateOperationToRunning 更新操作状态为运行中
func (s *InternalService) updateOperationToRunning(operation *models.ImageOperation, logger *zap.SugaredLogger) error {
	if operation == nil {
		return nil
	}

	operation.Status = models.Running
	operation.StartedAt = &time.Time{}
	*operation.StartedAt = time.Now()
	if err := s.opRepo.Update(operation); err != nil {
		logger.Errorf("failed to update operation to running: %v", err)
		return fmt.Errorf("failed to update operation: %w", err)
	}
	logger.Infof("operation status updated to running")
	return nil
}

// copyImage 复制镜像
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

// updateImageStatus 更新镜像状态
func (s *InternalService) updateImageStatus(
	imageID types.UUID,
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) error {
	if operation == nil {
		return nil
	}

	image, err := s.imageRepo.GetByID(imageID)
	if err != nil {
		operation.Status = models.FailedOp
		operation.Message = fmt.Sprintf("copy image succeeded but get image meta data failed: %v", err)
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		s.opRepo.Update(operation) //nolint:errcheck // 忽略更新错误，记录主要错误
		logger.Errorf("get image meta data failed: %v", err)
		return fmt.Errorf("get image meta data failed: %w", err)
	}

	image.Status = models.Active
	if err := s.imageRepo.Update(image); err != nil {
		operation.Status = models.FailedOp
		operation.Message = fmt.Sprintf("failed to update image meta data: %v", err)
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		s.opRepo.Update(operation) //nolint:errcheck // 忽略更新错误，记录主要错误
		logger.Errorf("failed to update image meta data: %v", err)
		return fmt.Errorf("failed to update image meta data: %w", err)
	}
	logger.Infof("image status updated to active")
	return nil
}

// completeOperation 完成操作
func (s *InternalService) completeOperation(operation *models.ImageOperation, logger *zap.SugaredLogger) error {
	if operation == nil {
		return nil
	}

	operation.Status = models.Success
	operation.Progress = 100
	operation.CompletedAt = &time.Time{}
	*operation.CompletedAt = time.Now()
	if err := s.opRepo.Update(operation); err != nil {
		return fmt.Errorf("failed to update operation: %w", err)
	}
	logger.Infof("operation completed successfully")
	return nil
}

// handleSave 处理镜像保存操作的内部函数
// TODO: 实现镜像保存逻辑
//
// 参数:
// - ctx: 上下文对象
// - payload: JSON格式的保存操作负载数据
// - registry: registry客户端实例
//
// 返回值:
// - error: 保存过程中遇到的错误，成功时返回nil
func (s *InternalService) handleSave(_ context.Context, _ []byte, _ clients.RegistryClient) error {
	// TODO: 实现镜像保存逻辑
	return nil
}

// handleDelete 处理镜像删除操作的内部函数
// TODO: 实现镜像删除逻辑
//
// 参数:
// - ctx: 上下文对象
// - payload: JSON格式的删除操作负载数据
// - registry: registry客户端实例
//
// 返回值:
// - error: 删除过程中遇到的错误，成功时返回nil
func (s *InternalService) handleDelete(_ context.Context, payload []byte, _ clients.RegistryClient) error {
	// 实现镜像删除逻辑
	var deletePayload utils.ImageDeleteMessage
	if err := json.Unmarshal(payload, &deletePayload); err != nil {
		return fmt.Errorf("failed to parse delete payload: %w", err)
	}
	logger := zap.S().With("trace_id", deletePayload.TraceID)
	logger.Infof("Starting delete operation: image_id=%s, operation_id=%s, internal_fqin=%s",
		deletePayload.ImageID,
		deletePayload.OperationID,
		deletePayload.InternalFQIN,
	)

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
	if err := s.imageRepo.SetStatus(types.MustParseUUID(deletePayload.ImageID), models.Deleted); err != nil {
		logger.Errorf("failed to set image status: %v", err)
	}

	// 完成操作
	return s.completeOperation(operation, logger)
}
