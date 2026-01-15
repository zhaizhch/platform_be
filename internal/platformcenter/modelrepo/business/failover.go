// Package business 模型仓库业务逻辑层
// failover.go 实现 failover daemon 的恢复逻辑
package business

import (
	"context"
	stderrors "errors"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// failoverWorkerClient Worker 客户端接口（用于重新触发创建流程）
// 注意：SHARE 方式在 failover 中直接标记为 UNAVAILABLE，不重新调用 worker ShareModel
// 原因：
// 1. SHARE 操作失败可能已经部分完成，重新调用可能导致状态不一致
// 2. 如果 API server 或 worker 重启导致停留在 ALLOCATED，标记为 UNAVAILABLE 更安全
// 3. 用户可以后续手动重试 SHARE 操作
type failoverWorkerClient interface {
	DownloadModel(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID *types.UUID,
		sourceInfo map[string]interface{},
	) error
	CopyModel(ctx context.Context, header *common.Header, modelID, revisionID *types.UUID, sourcePath string) error
	// ShareModel 方法不在接口中，因为 SHARE 方式在 failover 中直接标记为 UNAVAILABLE
}

// failoverTicketClient Ticket 客户端接口（用于重新触发创建流程）
type failoverTicketClient interface {
	CreateModelImportTicket(
		ctx context.Context,
		header *common.Header,
		modelID, revisionID types.UUID,
		filePath string,
		modelSize int64,
		title, description, comment string,
	) (string, error)
}

// FailoverBusiness failover 业务逻辑
type FailoverBusiness struct {
	revisionRepo repo.ModelRevisionRepo
	modelRepo    repo.ModelRepo
	db           *gorm.DB
	// 需要从 revisionBusiness 获取的方法
	deleteRevisionWithRetry func(ctx context.Context, modelID, revisionID *types.UUID) error
	releaseQuotaForRevision func(ctx context.Context, revisionID types.UUID, modelEntity *domain.ModelEntity) error
	deductQuotaForRevision  func(ctx context.Context, revisionID types.UUID, size int64, modelEntity *domain.ModelEntity) error
	updateRevisionStateInTx func(ctx context.Context, tx *gorm.DB, revisionID types.UUID, newState types.RevisionState, modelID types.UUID, allowFromUnavailable bool) error
	// Worker 和 Ticket 客户端（用于重新触发创建流程）
	workerClient failoverWorkerClient
	ticketClient failoverTicketClient
}

// NewFailoverBusiness 创建 failover 业务逻辑实例
func NewFailoverBusiness(
	revisionRepo repo.ModelRevisionRepo,
	modelRepo repo.ModelRepo,
	db *gorm.DB,
	deleteRevisionWithRetry func(ctx context.Context, modelID, revisionID *types.UUID) error,
	releaseQuotaForRevision func(ctx context.Context, revisionID types.UUID, modelEntity *domain.ModelEntity) error,
	deductQuotaForRevision func(ctx context.Context, revisionID types.UUID, size int64, modelEntity *domain.ModelEntity) error,
	updateRevisionStateInTx func(ctx context.Context, tx *gorm.DB, revisionID types.UUID, newState types.RevisionState, modelID types.UUID, allowFromUnavailable bool) error,
	workerClient failoverWorkerClient,
	ticketClient failoverTicketClient,
) *FailoverBusiness {
	return &FailoverBusiness{
		revisionRepo:            revisionRepo,
		modelRepo:               modelRepo,
		db:                      db,
		deleteRevisionWithRetry: deleteRevisionWithRetry,
		releaseQuotaForRevision: releaseQuotaForRevision,
		deductQuotaForRevision:  deductQuotaForRevision,
		updateRevisionStateInTx: updateRevisionStateInTx,
		workerClient:            workerClient,
		ticketClient:            ticketClient,
	}
}

// 说明：
// - failover 调度由服务层按 FailoverScanInterval (10 分钟) 触发并通过 Redis 锁串行执行。
// - 多实例场景下，如果当前持锁实例宕机且迟迟未恢复，最坏情况是下一次定时触发时其它实例才会接管，延迟约一个扫描间隔（10 分钟）。
// - 后续若需优化，可增加实例存活心跳，低于期望副本数一定时间时提前触发 failover；目前先保留现状。

// RecoverAllocatingRevisions 处理 ALLOCATING 状态的清理 (新增)
// 处理逻辑:
// 1. 查询 stuck in ALLOCATING > 10m (AllocatedStuckTimeout) 的 revisions
// 2. 视为失败 (quota deduction state unknown, or DB update failed)
// 3. 执行补偿: Release Quota (idempotent) -> Delete Revision
func (b *FailoverBusiness) RecoverAllocatingRevisions(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Debug("Starting to recover allocating revisions")

	// 使用独立的 ALLOCATING 超时时间 (5分钟)
	timeout := constants.AllocatingStuckTimeout()
	beforeTime := time.Now().Add(-timeout)

	// 查询超时仍在 ALLOCATING 状态的 revision
	revisions, err := b.revisionRepo.ListRevisionsByStateAndTime(ctx, b.db, types.RevisionStateAllocating, beforeTime)
	if err != nil {
		return fmt.Errorf("failed to list allocating revisions: %w", err)
	}

	if len(revisions) == 0 {
		logger.Debug("No allocating revisions found")
		return nil
	}

	logger.Infof("Found %d allocating revisions to recover", len(revisions))

	for _, revision := range revisions {
		if err := b.recoverSingleAllocatingRevision(ctx, revision); err != nil {
			logger.Errorw("Failed to recover allocating revision",
				"revision_id", revision.ID.String(),
				"error", err)
			continue
		}
	}

	logger.Infow("Completed recovering allocating revisions",
		"count", len(revisions))
	return nil
}

// recoverSingleAllocatingRevision 恢复单个 ALLOCATING 状态的 revision
// 逻辑: 释放配额(补偿) -> 删除 revision
//
//nolint:gocyclo // 函数包含复杂的清理逻辑（配额释放、数据库删除），需要按顺序执行多个步骤，拆分会影响可读性和错误处理
func (b *FailoverBusiness) recoverSingleAllocatingRevision(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infow("Recovering allocating revision",
		"revision_id", revision.ID.String(),
		"model_id", revision.ModelID.String())

	// 1. 获取 model 实体 (for quota release)
	model, err := b.modelRepo.GetModelByID(ctx, b.db, &revision.ModelID)
	if err != nil {
		// 如果 model 找不到了，说明也被删了，直接尝试删除 revision
		if stderrors.Is(err, domain.ErrEntityNotFound) {
			logger.Warnw("Model not found for allocating revision, proceeding to delete revision",
				"revision_id", revision.ID.String())
		} else {
			return fmt.Errorf("failed to get model: %w", err)
		}
	}

	// 2. 释放配额 (Idempotent Compensation)
	// 在 ALLOCATING 状态下，我们不知道配额是否已经扣除。
	// 为了安全起见，尝试释放配额。QuotaManager 应该是幂等的，或者允许释放未扣除的配额(no-op)。
	if model != nil && b.releaseQuotaForRevision != nil {
		// 构建 header (needed for quota client)
		header := b.buildHeaderFromModel(model)
		ctxWithHeader := types.WithHeader(ctx, header)

		if err := b.releaseQuotaForRevision(ctxWithHeader, revision.ID, model); err != nil {
			logger.Warnw("Failed to release quota for allocating revision (will retry, or proceed if insignificant)",
				"revision_id", revision.ID.String(),
				"error", err)
			// 注意：这里我们记录警告但不中断。
			// 如果配额服务不可用，我们不应该卡住删除流程，否则这些死数据永远删不掉。
			// 风险：可能导致少量配额泄漏。但 Failover 是兜底机制，优先保证数据一致性(删除死数据)。
		} else {
			logger.Infow("Successfully released quota (compensation) for allocating revision",
				"revision_id", revision.ID.String())
		}
	}

	// 3. 删除 revision (Hard Delete via Transaction)
	// 使用 recoverSingleDeletingRevision 的逻辑?
	// 不，recoverSingleDeletingRevision 处理的是 DELETING 状态，会调用 worker delete.
	// ALLOCATING 状态下，Worker 还没介入(还没到 IMPORTING)，所以不需要调用 Worker DeleteRevision.
	// 只需要删除 DB 记录 (Source?, Revision, Model if last)

	return b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 3.1 删除 Source (如果是 ManualUpload，Tx1 可能创建了 Source)
		if revision.SourceID != nil && !revision.SourceID.IsEmpty() {
			var count int64
			err := tx.WithContext(ctx).Table("model_revision_sources").
				Where("id = ? AND deleted_at IS NULL", revision.SourceID).Count(&count).Error
			if err == nil && count > 0 {
				if err := tx.WithContext(ctx).Table("model_revision_sources").
					Where("id = ?", revision.SourceID).Update("deleted_at", time.Now()).Error; err != nil {
					logger.Warnw("Failed to delete source, continuing", "source_id", revision.SourceID, "error", err)
				}
			}
		}

		// 3.2 检查是否是最后一个 revision
		remainingRevisions, err := b.countRemainingRevisions(ctx, tx, &revision.ModelID, &revision.ID)
		if err != nil {
			return err
		}
		shouldDeleteModel := remainingRevisions == 0

		// 3.3 删除 Revision
		if err := b.revisionRepo.DeleteModelRevision(ctx, tx, &revision.ID); err != nil {
			return err
		}

		// 3.4 删除 Model (if last)
		if shouldDeleteModel && model != nil {
			// Double check：再次检查是否真的是最后一个 revision（防止竞态条件）
			remaining, recheckErr := b.countRemainingRevisions(ctx, tx, &revision.ModelID, &revision.ID)
			if recheckErr != nil {
				return fmt.Errorf("failed to recheck remaining revisions: %w", recheckErr)
			}
			if remaining == 0 && !model.Builtin {
				if err := b.modelRepo.DeleteModel(ctx, tx, &revision.ModelID); err != nil {
					return fmt.Errorf("failed to delete model: %w", err)
				}
				logger.Infow("Deleted model (last revision)", "model_id", revision.ModelID)
			}
		}

		return nil
	})
}

// RecoverDeletingRevisions 处理 DELETING 状态的清理
func (b *FailoverBusiness) RecoverDeletingRevisions(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Debug("Starting to recover deleting revisions")

	beforeTime := time.Now().Add(-constants.DeletingStuckTimeout())
	// 查询超时仍在 DELETING 状态的 revision
	revisions, err := b.revisionRepo.ListRevisionsByStateWithSource(ctx, b.db, types.RevisionStateDeleting, &beforeTime)
	if err != nil {
		return fmt.Errorf("failed to list deleting revisions: %w", err)
	}

	if len(revisions) == 0 {
		logger.Debug("No deleting revisions found")
		return nil
	}

	logger.Infof("Found %d deleting revisions to recover", len(revisions))

	// 对每个 revision 执行清理
	for _, revision := range revisions {
		if err := b.recoverSingleDeletingRevision(ctx, revision); err != nil {
			logger.Errorw("Failed to recover deleting revision",
				"revision_id", revision.ID.String(),
				"error", err)
			// 继续处理下一个，不中断整个流程
			continue
		}
	}

	logger.Infow("Completed recovering deleting revisions",
		"count", len(revisions))
	return nil
}

// recoverSingleDeletingRevision 恢复单个 DELETING 状态的 revision
//
//nolint:gocyclo,nestif,funlen // 函数包含复杂的清理逻辑（worker调用、配额释放、数据库删除），需要按顺序执行多个步骤，拆分会影响可读性和错误处理
func (b *FailoverBusiness) recoverSingleDeletingRevision(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infow("Recovering deleting revision",
		"revision_id", revision.ID.String(),
		"model_id", revision.ModelID.String())

	// 1. 先获取 model 实体（用于构建 header 和释放配额）
	model, err := b.modelRepo.GetModelByID(ctx, b.db, &revision.ModelID)
	if err != nil {
		return fmt.Errorf("failed to get model: %w", err)
	}

	// 2. 从 model 实体中提取信息构建 header（用于 worker 调用）
	// worker DeleteRevision 需要 header 中的 OrganizationID、ProjectID、UserID 等信息
	header := b.buildHeaderFromModel(model)
	ctxWithHeader := types.WithHeader(ctx, header)

	// 3. 调用 worker DeleteRevision（幂等操作）
	if b.deleteRevisionWithRetry != nil {
		if err := b.deleteRevisionWithRetry(ctxWithHeader, &revision.ModelID, &revision.ID); err != nil {
			logger.Warnw("Failed to call worker DeleteRevision (will retry next time)",
				"revision_id", revision.ID.String(),
				"error", err)
			// 不中断流程，继续执行后续步骤（因为操作是幂等的）
		} else {
			logger.Infow("Successfully called worker DeleteRevision",
				"revision_id", revision.ID.String())
		}
	}

	// 4. 释放配额（幂等操作）
	// 使用带 header 的 context，确保 quota client 调用时有正确的上下文信息
	if b.releaseQuotaForRevision != nil {
		if err := b.releaseQuotaForRevision(ctxWithHeader, revision.ID, model); err != nil {
			logger.Warnw("Failed to release quota (will retry next time)",
				"revision_id", revision.ID.String(),
				"error", err)
			// 不中断流程，继续执行后续步骤（因为操作是幂等的）
		} else {
			logger.Infow("Successfully released quota",
				"revision_id", revision.ID.String())
		}
	}

	// 5. 删除数据库记录（按照锁顺序：Source → Revision → Model）
	return b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 4.1 先删除 source（如果存在且未被删除）
		// 注意：按照锁顺序 Source → Revision → Model
		// source 的删除由 worker 的 DeleteRevision 处理，但如果 worker 调用失败，source 可能还在
		// 为了遵循锁顺序，我们先检查并删除 source（如果存在且未被软删除）
		if revision.SourceID != nil && !revision.SourceID.IsEmpty() {
			// 检查 source 是否还存在（未被软删除）
			var count int64
			err := tx.WithContext(ctx).
				Table("model_revision_sources").
				Where("id = ? AND deleted_at IS NULL", revision.SourceID).
				Count(&count).Error
			if err != nil {
				logger.Warnw("Failed to check if source exists, skipping source deletion",
					"source_id", revision.SourceID.String(),
					"error", err)
			} else if count > 0 {
				// source 还存在，先删除 source（遵循锁顺序）
				if deleteSourceErr := tx.WithContext(ctx).
					Table("model_revision_sources").
					Where("id = ?", revision.SourceID).
					Update("deleted_at", time.Now()).Error; deleteSourceErr != nil {
					logger.Warnw("Failed to delete source, continuing with revision deletion",
						"source_id", revision.SourceID.String(),
						"error", deleteSourceErr)
					// 不中断流程，继续删除 revision（因为操作是幂等的）
				} else {
					logger.Infow("Successfully deleted source",
						"source_id", revision.SourceID.String())
				}
			}
		}

		// 4.2 检查是否为最后一个 revision
		remainingRevisions, countErr := b.countRemainingRevisions(ctx, tx, &revision.ModelID, &revision.ID)
		if countErr != nil {
			return fmt.Errorf("failed to count remaining revisions: %w", countErr)
		}

		shouldDeleteModel := remainingRevisions == 0

		// 4.3 删除 revision 记录
		if deleteErr := b.revisionRepo.DeleteModelRevision(ctx, tx, &revision.ID); deleteErr != nil {
			return fmt.Errorf("failed to delete revision: %w", deleteErr)
		}

		// 4.4 如果 revision 是最后一个，删除 model 记录
		if shouldDeleteModel {
			// 再次检查是否真的是最后一个 revision（防止竞态条件）
			// 在删除 revision 后，可能有其他事务创建了新的 revision
			remainingRevisions, recheckErr := b.countRemainingRevisions(ctx, tx, &revision.ModelID, &revision.ID)
			if recheckErr != nil {
				return fmt.Errorf("failed to recheck remaining revisions: %w", recheckErr)
			}
			if remainingRevisions > 0 {
				// 在删除 revision 后，又有新的 revision 被创建，跳过 model 删除
				logger.Infow("New revision created after deletion, skipping model deletion",
					"model_id", model.ID.String(),
					"remaining_revisions", remainingRevisions)
				return nil
			}

			// 再次获取 model 实体，检查是否已被删除或状态变化
			currentModel, getModelErr := b.modelRepo.GetModelByID(ctx, tx, &revision.ModelID)
			if getModelErr != nil {
				// model 可能已被删除，跳过
				logger.Warnw("Model not found when trying to delete, may have been deleted",
					"model_id", model.ID.String(),
					"error", getModelErr)
				return nil
			}

			// 检查是否是内置模型，内置模型不允许删除
			if currentModel.Builtin {
				logger.Infow("Skipping model deletion for builtin model",
					"model_id", model.ID.String())
				return nil
			}

			if deleteModelErr := b.modelRepo.DeleteModel(ctx, tx, &revision.ModelID); deleteModelErr != nil {
				return fmt.Errorf("failed to delete model: %w", deleteModelErr)
			}
			logger.Infow("Successfully deleted model (last revision)",
				"model_id", model.ID.String())
		}

		return nil
	})
}

// countRemainingRevisions 统计剩余的 revision 数量（排除当前 revision）
func (b *FailoverBusiness) countRemainingRevisions(
	ctx context.Context,
	tx *gorm.DB,
	modelID *types.UUID,
	excludeRevisionID *types.UUID,
) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("model_id = ? AND id != ? AND deleted_at IS NULL", modelID, excludeRevisionID).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count remaining revisions: %w", err)
	}
	return count, nil
}

// buildHeaderFromModel 从 model 实体中提取信息构建 header
// 用于 failover daemon 的后台任务，需要从 DB 中读取 project、org uuid、user id 等信息
// 返回的 header 包含 OrganizationID、ProjectID、UserID（OwnerID，如果为 nil 则为 0）等信息，用于 worker 调用
//
// 注意：
// - 对于分享模型（OwnerType 为 Project/Organization/Platform），OwnerID 通常为 nil，这是正常的
// - 如果 OwnerID 为 nil，userID 为 0，这对于非 User 类型的模型是可以接受的
// - 如果分享创建失败，model 可能已经创建但某些字段可能不完整，这种情况下仍然尝试构建 header
func (b *FailoverBusiness) buildHeaderFromModel(model *domain.ModelEntity) *common.Header {
	// 提取组织ID和项目ID（转换为字符串）
	orgID := ""
	if model.OrganizationID != nil {
		orgID = model.OrganizationID.String()
	}
	projectID := ""
	if model.ProjectID != nil {
		projectID = model.ProjectID.String()
	}

	// 使用 OwnerID 作为用户ID（拥有者）
	// 如果 OwnerID 为 nil，userID 为 0（空）
	// 对于分享模型（OwnerType 为 Project/Organization/Platform），OwnerID 为 nil 是正常的
	userID := int64(0)
	if model.OwnerID != nil {
		userID = *model.OwnerID
	}

	// 使用 NewHeader 创建 header
	// 注意：即使 userID 为 0，对于非 User 类型的模型，worker 和 quota 操作主要依赖 OrganizationID/ProjectID
	return types.NewHeader(orgID, projectID, userID)
}

// RecoverStuckImportingRevisions 处理 IMPORTING 状态不一致
// 统一判断逻辑（适用于所有导入方式：ManualUpload、Download、SaveAs）：
// - 通过检查 revision 关联的 source 状态来判断 IMPORTING 是否正常
// - 优势：
//  1. 不需要查询工单（ManualUpload 人工操作状态可追溯）
//  2. 不需要时间阈值判断（Download/SaveAs 正常情况有可能很耗时）
//  3. 统一通过 source 状态判断，逻辑清晰
func (b *FailoverBusiness) RecoverStuckImportingRevisions(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Debug("Starting to recover stuck importing revisions")

	beforeTime := time.Now().Add(-constants.ImportingStuckGracePeriod())
	// 查询超时且需要恢复的 IMPORTING 状态 revision（source 为空或已终态）
	revisions, err := b.revisionRepo.ListImportingRevisionsNeedingRecovery(ctx, b.db, beforeTime)
	if err != nil {
		return fmt.Errorf("failed to list importing revisions: %w", err)
	}

	if len(revisions) == 0 {
		logger.Debug("No importing revisions found")
		return nil
	}

	logger.Infof("Found %d importing revisions to check", len(revisions))

	// 对每个 revision 检查 source 状态
	for _, revision := range revisions {
		if err := b.recoverSingleImportingRevision(ctx, revision); err != nil {
			logger.Errorw("Failed to recover importing revision",
				"revision_id", revision.ID.String(),
				"error", err)
			// 继续处理下一个，不中断整个流程
			continue
		}
	}

	logger.Infow("Completed recovering importing revisions",
		"count", len(revisions))
	return nil
}

// recoverSingleImportingRevision 恢复单个 IMPORTING 状态的 revision
func (b *FailoverBusiness) recoverSingleImportingRevision(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
) error {
	logger := trace.GetLogger(ctx)

	// 通过筛选后，这里只会拿到：
	// - source 为空，或
	// - source 处于 COMPLETED/FAILED/CANCELED
	// 因此直接按状态处理，无需再判断 RUNNING/PENDING 等分支

	if revision.SourceID == nil || revision.SourceID.IsEmpty() || revision.Source == nil {
		// 超时仍无 source，视为失败，标记 UNAVAILABLE
		logger.Infow("Importing revision has no source after timeout, marking as UNAVAILABLE",
			"revision_id", revision.ID.String())
		return b.fixRevisionState(ctx, revision, types.RevisionStateUnavailable)
	}

	switch revision.Source.State {
	case types.RevisionSourceStateCompleted:
		logger.Infow("Source COMPLETED but revision still IMPORTING, fixing to AVAILABLE",
			"revision_id", revision.ID.String())
		return b.fixRevisionState(ctx, revision, types.RevisionStateAvailable)
	case types.RevisionSourceStateFailed, types.RevisionSourceStateCanceled:
		logger.Infow("Source FAILED/CANCELED but revision still IMPORTING, fixing to UNAVAILABLE",
			"revision_id", revision.ID.String(),
			"source_state", revision.Source.State)
		return b.fixRevisionState(ctx, revision, types.RevisionStateUnavailable)
	default:
		// 理论不会出现其他状态，防御性处理
		logger.Warnw("Unexpected source state in failover filtered importing revision",
			"revision_id", revision.ID.String(),
			"source_state", revision.Source.State)
		return nil
	}
}

// fixRevisionState 修复 revision 状态
func (b *FailoverBusiness) fixRevisionState(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
	newState types.RevisionState,
) error {
	logger := trace.GetLogger(ctx)

	if b.updateRevisionStateInTx == nil {
		return fmt.Errorf("updateRevisionStateInTx function is not set")
	}

	return b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先检查 revision 当前状态，避免覆盖 DELETING 等关键状态
		currentRevision, getErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, &revision.ID)
		if getErr != nil {
			// revision 可能已被删除，跳过
			logger.Warnw("Revision not found when trying to fix state, may have been deleted",
				"revision_id", revision.ID.String(),
				"error", getErr)
			return nil
		}

		currentState := types.RevisionState(currentRevision.State)

		// 如果 revision 已经是目标状态，跳过更新（幂等）
		if currentState == newState {
			logger.Debugw("Revision already in target state, skipping update",
				"revision_id", revision.ID.String(),
				"current_state", currentState)
			return nil
		}

		// 如果 revision 已经是 DELETING 状态，不应该更新（正在删除中）
		if currentState == types.RevisionStateDeleting {
			logger.Warnw("Revision is DELETING, skipping state fix",
				"revision_id", revision.ID.String(),
				"attempted_state", newState)
			return nil
		}

		// 如果 revision 已经是 AVAILABLE，且目标状态也是 AVAILABLE，跳过（幂等）
		// 如果目标状态是 UNAVAILABLE，允许更新（可能是修复操作）

		// 使用 updateRevisionStateInTx 更新状态（它会处理模型状态更新）
		return b.updateRevisionStateInTx(ctx, tx, revision.ID, newState, revision.ModelID, false)
	})
}

// RecoverStuckAllocatedRevisions 处理长时间 ALLOCATED 状态
func (b *FailoverBusiness) RecoverStuckAllocatedRevisions(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Debug("Starting to recover stuck allocated revisions")

	timeout := constants.AllocatedStuckTimeout()

	beforeTime := time.Now().Add(-timeout)

	// 查询长时间停留在 ALLOCATED 状态的 revision
	revisions, err := b.revisionRepo.ListRevisionsByStateAndTime(ctx, b.db, types.RevisionStateAllocated, beforeTime)
	if err != nil {
		return fmt.Errorf("failed to list allocated revisions: %w", err)
	}

	if len(revisions) == 0 {
		logger.Debug("No stuck allocated revisions found")
		return nil
	}

	logger.Infof("Found %d stuck allocated revisions to recover", len(revisions))

	// 对每个 revision 处理
	for _, revision := range revisions {
		if err := b.recoverSingleAllocatedRevision(ctx, revision); err != nil {
			logger.Errorw("Failed to recover allocated revision",
				"revision_id", revision.ID.String(),
				"error", err)
			// 继续处理下一个，不中断整个流程
			continue
		}
	}

	logger.Infow("Completed recovering allocated revisions",
		"count", len(revisions))
	return nil
}

// RecoverSizeCalculatedRevisions 处理长时间 SIZE_CALCULATED 状态
// 处理逻辑:
// 1. 查询 stuck in SIZE_CALCULATED > 10m (SizeCalculatedStuckTimeout) 的 revisions
// 2. 尝试重新扣减配额（基于 revision.total_size）
// 3. 如果成功，更新状态为 IMPORTED
// 4. 如果失败（配额不足），标记为 UNAVAILABLE 或保持 SIZE_CALCULATED（等待用户处理）
func (b *FailoverBusiness) RecoverSizeCalculatedRevisions(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Debug("Starting to recover size calculated revisions")

	timeout := constants.SizeCalculatedStuckTimeout()
	beforeTime := time.Now().Add(-timeout)

	// 查询长时间停留在 SIZE_CALCULATED 状态的 revision
	revisions, err := b.revisionRepo.ListRevisionsByStateAndTime(
		ctx,
		b.db,
		types.RevisionStateSizeCalculated,
		beforeTime,
	)
	if err != nil {
		return fmt.Errorf("failed to list size calculated revisions: %w", err)
	}

	if len(revisions) == 0 {
		logger.Debug("No stuck size calculated revisions found")
		return nil
	}

	logger.Infof("Found %d stuck size calculated revisions to recover", len(revisions))

	// 对每个 revision 处理
	for _, revision := range revisions {
		if err := b.recoverSingleSizeCalculatedRevision(ctx, revision); err != nil {
			logger.Errorw("Failed to recover size calculated revision",
				"revision_id", revision.ID.String(),
				"error", err)
			// 继续处理下一个，不中断整个流程
			continue
		}
	}

	logger.Infow("Completed recovering size calculated revisions",
		"count", len(revisions))
	return nil
}

// recoverSingleSizeCalculatedRevision 恢复单个 SIZE_CALCULATED 状态的 revision
// 尝试扣减配额（幂等操作），如果成功则更新状态为 IMPORTED
// 注意：配额扣减是幂等的，如果配额已扣减则幂等返回成功，无需先检查配额是否已扣减
func (b *FailoverBusiness) recoverSingleSizeCalculatedRevision(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infow("Recovering size calculated revision",
		"revision_id", revision.ID.String(),
		"model_id", revision.ModelID.String())

	// 1. 获取 model 实体（用于配额扣减）
	model, err := b.modelRepo.GetModelByID(ctx, b.db, &revision.ModelID)
	if err != nil {
		if stderrors.Is(err, domain.ErrEntityNotFound) {
			logger.Warnw("Model not found for size calculated revision, skipping",
				"revision_id", revision.ID.String())
			return nil
		}
		return fmt.Errorf("failed to get model: %w", err)
	}

	// 2. 检查 revision 是否有 total_size
	if revision.TotalSize <= 0 {
		logger.Warnw("Revision has no valid total_size, marking as UNAVAILABLE",
			"revision_id", revision.ID.String())
		return b.fixRevisionState(ctx, revision, types.RevisionStateUnavailable)
	}

	// 3. 直接扣减配额（基于实际大小）
	// 注意：配额扣减是幂等的，如果配额已扣减则幂等返回成功，无需先检查
	// 预估配额在创建 revision 时已扣减，这里基于实际大小扣减（幂等操作）
	quotaSize := revision.TotalSize

	// 4. 扣减配额（通过传入的 deductQuotaForRevision 函数）
	if b.deductQuotaForRevision == nil {
		logger.Warnw("deductQuotaForRevision function is not set, marking as UNAVAILABLE",
			"revision_id", revision.ID.String())
		return b.fixRevisionState(ctx, revision, types.RevisionStateUnavailable)
	}

	quotaErr := b.deductQuotaForRevision(ctx, revision.ID, quotaSize, model)
	if quotaErr != nil {
		// 检查错误类型，区分配额不足和服务异常
		if errors.IsRPCError(quotaErr) {
			// 检查是否是配额不足错误
			if errors.IsError(quotaErr, codes.QuotaNotEnough) {
				logger.Warnw("Insufficient quota for size calculated revision, marking as UNAVAILABLE",
					"revision_id", revision.ID.String(),
					"quota_size", quotaSize)
				return b.fixRevisionState(ctx, revision, types.RevisionStateUnavailable)
			}
		}
		// 其他错误（服务异常、网络问题等），保持 SIZE_CALCULATED 状态，等待下次重试
		logger.Warnw("Quota deduction failed (service error), will retry later",
			"revision_id", revision.ID.String(),
			"quota_size", quotaSize,
			"error", quotaErr)
		return nil
	}

	// 5. 配额扣减成功（幂等操作，如果已扣减则返回成功），更新状态为 IMPORTED
	logger.Infow("Quota deducted successfully (idempotent operation), updating state to IMPORTED",
		"revision_id", revision.ID.String(),
		"quota_size", quotaSize)
	return b.fixRevisionState(ctx, revision, types.RevisionStateImported)
}

// recoverSingleAllocatedRevision 恢复单个 ALLOCATED 状态的 revision
// 重新触发创建流程：根据 ImportMethod 调用 worker 或工单系统
func (b *FailoverBusiness) recoverSingleAllocatedRevision(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infow("Recovering allocated revision",
		"revision_id", revision.ID.String(),
		"model_id", revision.ModelID.String(),
		"import_method", revision.ImportMethod)

	// 1. 获取 model 实体（用于构建 header 和获取源信息）
	model, err := b.modelRepo.GetModelByID(ctx, b.db, &revision.ModelID)
	if err != nil {
		return fmt.Errorf("failed to get model: %w", err)
	}

	// 2. 从 model 实体中提取信息构建 header
	header := b.buildHeaderFromModel(model)
	ctxWithHeader := types.WithHeader(ctx, header)

	// 3. 根据 ImportMethod 重新触发创建流程
	// ImportMethod 是 string 类型，需要转换为 types.ImportMethod 进行比较
	importMethod := types.ImportMethod(revision.ImportMethod)
	switch importMethod {
	case types.ImportMethodDownload:
		return b.retryDownloadRevision(ctxWithHeader, revision, model)

	case types.ImportMethodManualUpload:
		return b.retryManualUploadRevision(ctxWithHeader, revision, model)

	case types.ImportMethodSaveAs:
		return b.retrySaveAsRevision(ctxWithHeader, revision, model)

	case types.ImportMethodShare:
		// SHARE 方式停留在 ALLOCATED 状态的恢复方案
		// 场景：
		// 1. SHARE 操作在事务3中调用 worker ShareModel，是同步操作，应该立即完成
		// 2. 如果 API server 或 worker 在调用过程中重启，可能没有接收到请求
		// 3. 这种情况下 revision 会停留在 ALLOCATED 状态，需要恢复
		// 恢复方案：
		// - 直接标记为 UNAVAILABLE，因为 SHARE 操作失败意味着无法创建软链接，版本不可用
		// - 不重新调用 worker ShareModel，因为可能已经部分完成，或者需要人工介入
		// - 标记为 UNAVAILABLE 可以让用户知道版本不可用，可以后续手动重试
		logger.Warnw("Share revision stuck in ALLOCATED state, marking as UNAVAILABLE",
			"revision_id", revision.ID.String(),
			"reason", "SHARE operation may have failed due to API server or worker restart")
		return b.fixRevisionState(ctx, revision, types.RevisionStateUnavailable)

	default:
		logger.Warnw("Unknown import method for allocated revision",
			"revision_id", revision.ID.String(),
			"import_method", revision.ImportMethod)
		return nil
	}
}

// retryDownloadRevision 重新触发 Download 方式的导入
// 修复：先原子性地更新状态，再调用 worker，避免状态不一致
// 修复：添加配额释放补偿，避免配额泄漏
//
//nolint:gocyclo,funlen // 代码虽然复杂但逻辑清晰，函数长度较长但包含完整的错误处理和配额补偿逻辑
func (b *FailoverBusiness) retryDownloadRevision(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
	model *domain.ModelEntity,
) error {
	logger := trace.GetLogger(ctx)

	// 检查必要的源信息
	if model.SourceWebsite == nil || *model.SourceWebsite == "" ||
		model.SourceModelID == nil || *model.SourceModelID == "" {
		logger.Warnw("Missing source information for download revision, cannot retry",
			"revision_id", revision.ID.String())
		return fmt.Errorf("source_website and source_model_id are required for download method")
	}

	// 1. 先原子性地将状态从 ALLOCATED 更新为 IMPORTING
	// 使用条件更新：只有当前状态是 ALLOCATED 时才更新
	// 这样可以避免与正常流程的竞争，如果状态已不是 ALLOCATED，说明正常流程已处理
	updated := false
	err := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 使用条件更新，原子性地将状态从 ALLOCATED 更新为 IMPORTING
		var count int64
		updateErr := tx.WithContext(ctx).
			Model(&domain.ModelRevisionEntity{}).
			Where("id = ? AND state = ? AND deleted_at IS NULL",
				revision.ID, types.RevisionStateAllocated).
			Update("state", types.RevisionStateImporting).
			Count(&count).Error
		if updateErr != nil {
			return updateErr
		}
		updated = count > 0
		if updated {
			// 状态更新成功，同时更新模型状态
			return b.updateRevisionStateInTx(
				ctx,
				tx,
				revision.ID,
				types.RevisionStateImporting,
				revision.ModelID,
				false,
			)
		}
		return nil
	})
	if err != nil {
		logger.Errorw("Failed to update revision state to IMPORTING",
			"revision_id", revision.ID.String(),
			"error", err)
		return fmt.Errorf("failed to update state: %w", err)
	}

	if !updated {
		// 状态已不是 ALLOCATED，可能正常流程已处理，跳过
		logger.Infow("Revision state is no longer ALLOCATED, skipping retry (normal flow may have processed it)",
			"revision_id", revision.ID.String())
		return nil
	}

	logger.Infow("Successfully updated revision state to IMPORTING, proceeding with worker call",
		"revision_id", revision.ID.String())

	// 2. 状态更新成功，构建 sourceInfo 并调用 worker
	// SourceVersion 可能存储在 source 中
	sourceVersion := ""
	if revision.SourceID != nil && !revision.SourceID.IsEmpty() {
		var sourceVersionStr *string
		err := b.db.WithContext(ctx).
			Table("model_revision_sources").
			Where("id = ? AND deleted_at IS NULL", revision.SourceID).
			Select("source_version").
			Scan(&sourceVersionStr).Error
		if err == nil && sourceVersionStr != nil && *sourceVersionStr != "" {
			sourceVersion = *sourceVersionStr
		}
	}

	sourceInfo := map[string]interface{}{
		"source_website":  *model.SourceWebsite,
		"source_model_id": *model.SourceModelID,
		"source_version":  sourceVersion,
	}

	// 调用 worker DownloadModel
	if b.workerClient == nil {
		// Worker 调用失败，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after worker client check failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		}
		return fmt.Errorf("worker client is not configured")
	}

	// 从 context 中获取 header
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil {
		// Header 获取失败，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after header check failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		}
		return fmt.Errorf("header is required for download revision operation")
	}

	serviceHeader := createServiceHeaderForWorker(header)
	if err := b.workerClient.DownloadModel(
		ctx,
		serviceHeader,
		&revision.ModelID,
		&revision.ID,
		sourceInfo,
	); err != nil {
		logger.Errorw("Failed to retry download revision, releasing quota compensation",
			"revision_id", revision.ID.String(),
			"error", err)
		// Worker 调用失败，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after worker call failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		} else {
			logger.Infow("Successfully released quota after worker call failure",
				"revision_id", revision.ID.String())
		}
		return fmt.Errorf("failed to retry download: %w", err)
	}

	logger.Infow("Successfully retried download revision",
		"revision_id", revision.ID.String())
	return nil
}

// retryManualUploadRevision 重新触发 ManualUpload 方式的导入
// 修复：先原子性地更新状态，再调用 ticket，避免状态不一致
// 修复：添加配额释放补偿，避免配额泄漏
//
//nolint:gocyclo,funlen // 代码虽然复杂但逻辑清晰，函数长度较长但包含完整的错误处理和配额补偿逻辑
func (b *FailoverBusiness) retryManualUploadRevision(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
	model *domain.ModelEntity,
) error {
	logger := trace.GetLogger(ctx)

	// 检查 source 是否存在
	if revision.SourceID == nil || revision.SourceID.IsEmpty() {
		logger.Warnw("Missing source ID for manual upload revision, cannot retry",
			"revision_id", revision.ID.String())
		return fmt.Errorf("source_id is required for manual upload method")
	}

	// 1. 先原子性地将状态从 ALLOCATED 更新为 IMPORTING
	// 使用条件更新：只有当前状态是 ALLOCATED 时才更新
	updated := false
	err := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 使用条件更新，原子性地将状态从 ALLOCATED 更新为 IMPORTING
		var count int64
		updateErr := tx.WithContext(ctx).
			Model(&domain.ModelRevisionEntity{}).
			Where("id = ? AND state = ? AND deleted_at IS NULL",
				revision.ID, types.RevisionStateAllocated).
			Update("state", types.RevisionStateImporting).
			Count(&count).Error
		if updateErr != nil {
			return updateErr
		}
		updated = count > 0
		if updated {
			// 状态更新成功，同时更新模型状态
			return b.updateRevisionStateInTx(
				ctx,
				tx,
				revision.ID,
				types.RevisionStateImporting,
				revision.ModelID,
				false,
			)
		}
		return nil
	})
	if err != nil {
		logger.Errorw("Failed to update revision state to IMPORTING",
			"revision_id", revision.ID.String(),
			"error", err)
		return fmt.Errorf("failed to update state: %w", err)
	}

	if !updated {
		// 状态已不是 ALLOCATED，可能正常流程已处理，跳过
		logger.Infow("Revision state is no longer ALLOCATED, skipping retry (normal flow may have processed it)",
			"revision_id", revision.ID.String())
		return nil
	}

	logger.Infow("Successfully updated revision state to IMPORTING, proceeding with ticket creation",
		"revision_id", revision.ID.String())

	// 2. 状态更新成功，获取 source 的 FileStoragePath 并调用工单系统
	sourceFileStoragePath, err := b.revisionRepo.GetSourceFileStoragePath(ctx, b.db, *revision.SourceID)
	if err != nil {
		logger.Warnw("Failed to get source FileStoragePath for manual upload revision, releasing quota compensation",
			"revision_id", revision.ID.String(),
			"source_id", revision.SourceID.String(),
			"error", err)
		// 获取 FileStoragePath 失败，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after FileStoragePath get failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		}
		return fmt.Errorf("failed to get source FileStoragePath: %w", err)
	}

	if sourceFileStoragePath == "" {
		logger.Warnw("Source FileStoragePath is empty for manual upload revision, releasing quota compensation",
			"revision_id", revision.ID.String())
		// FileStoragePath 为空，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after FileStoragePath empty check failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		}
		return fmt.Errorf("source FileStoragePath is required for manual upload")
	}

	// 调用工单系统创建工单
	if b.ticketClient == nil {
		// Ticket client 未配置，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after ticket client check failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		}
		return fmt.Errorf("ticket client is not configured")
	}

	// 从 context 中获取 header
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil {
		// Header 获取失败，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after header check failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		}
		return fmt.Errorf("header is required for manual upload revision operation")
	}

	// 构造工单信息
	title := fmt.Sprintf("模型导入工单 - %s", model.Name)
	uploadModelID := ""
	if revision.UploadModelID != nil {
		uploadModelID = *revision.UploadModelID
	}
	description := fmt.Sprintf(
		"模型ID: %s\n版本ID: %s\n预估大小: %d bytes (%.2f MB)\n上传模型ID: %s",
		revision.ModelID.String(),
		revision.ID.String(),
		revision.TotalSize,
		float64(revision.TotalSize)/(1024*1024),
		uploadModelID,
	)
	comment := "通过手动上传方式创建模型版本（failover 重试）"

	// 使用 sourceFileStoragePath 作为文件路径（可能需要格式化，但先直接使用）
	// 注意：如果路径需要格式化，可以参考 revision_business.go 中的逻辑
	filePath := sourceFileStoragePath

	ticketID, err := b.ticketClient.CreateModelImportTicket(
		ctx,
		header,
		revision.ModelID,
		revision.ID,
		filePath,
		revision.TotalSize,
		title,
		description,
		comment,
	)
	if err != nil {
		logger.Errorw("Failed to create import ticket for manual upload revision, releasing quota compensation",
			"revision_id", revision.ID.String(),
			"error", err)
		// Ticket 创建失败，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after ticket creation failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		} else {
			logger.Infow("Successfully released quota after ticket creation failure",
				"revision_id", revision.ID.String())
		}
		return fmt.Errorf("failed to create import ticket: %w", err)
	}

	logger.Infow("Successfully created import ticket for manual upload revision",
		"revision_id", revision.ID.String(),
		"ticket_id", ticketID)
	return nil
}

// retrySaveAsRevision 重新触发 SaveAs 方式的导入
// 修复：先原子性地更新状态，再调用 worker，避免状态不一致
// 修复：添加配额释放补偿，避免配额泄漏
func (b *FailoverBusiness) retrySaveAsRevision(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
	model *domain.ModelEntity,
) error {
	logger := trace.GetLogger(ctx)

	// 检查 SaveAsStoragePath
	if revision.SaveAsStoragePath == nil || *revision.SaveAsStoragePath == "" {
		logger.Warnw("Missing SaveAsStoragePath for save as revision, cannot retry",
			"revision_id", revision.ID.String())
		return fmt.Errorf("save_as_storage_path is required for save as method")
	}

	// 1. 先原子性地将状态从 ALLOCATED 更新为 IMPORTING
	// 使用条件更新：只有当前状态是 ALLOCATED 时才更新
	updated := false
	err := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 使用条件更新，原子性地将状态从 ALLOCATED 更新为 IMPORTING
		var count int64
		updateErr := tx.WithContext(ctx).
			Model(&domain.ModelRevisionEntity{}).
			Where("id = ? AND state = ? AND deleted_at IS NULL",
				revision.ID, types.RevisionStateAllocated).
			Update("state", types.RevisionStateImporting).
			Count(&count).Error
		if updateErr != nil {
			return updateErr
		}
		updated = count > 0
		if updated {
			// 状态更新成功，同时更新模型状态
			return b.updateRevisionStateInTx(
				ctx,
				tx,
				revision.ID,
				types.RevisionStateImporting,
				revision.ModelID,
				false,
			)
		}
		return nil
	})
	if err != nil {
		logger.Errorw("Failed to update revision state to IMPORTING",
			"revision_id", revision.ID.String(),
			"error", err)
		return fmt.Errorf("failed to update state: %w", err)
	}

	if !updated {
		// 状态已不是 ALLOCATED，可能正常流程已处理，跳过
		logger.Infow("Revision state is no longer ALLOCATED, skipping retry (normal flow may have processed it)",
			"revision_id", revision.ID.String())
		return nil
	}

	logger.Infow("Successfully updated revision state to IMPORTING, proceeding with worker call",
		"revision_id", revision.ID.String())

	// 2. 状态更新成功，调用 worker CopyModel
	if b.workerClient == nil {
		// Worker client 未配置，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after worker client check failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		}
		return fmt.Errorf("worker client is not configured")
	}

	// 从 context 中获取 header
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil {
		// Header 获取失败，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after header check failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		}
		return fmt.Errorf("header is required for save as revision operation")
	}

	serviceHeader := createServiceHeaderForWorker(header)
	if err := b.workerClient.CopyModel(
		ctx,
		serviceHeader,
		&revision.ModelID,
		&revision.ID,
		*revision.SaveAsStoragePath,
	); err != nil {
		logger.Errorw("Failed to retry save as revision, releasing quota compensation",
			"revision_id", revision.ID.String(),
			"error", err)
		// Worker 调用失败，需要释放配额补偿
		if releaseErr := b.releaseQuotaForRevision(ctx, revision.ID, model); releaseErr != nil {
			logger.Errorw("Failed to release quota after worker call failure, quota may leak",
				"revision_id", revision.ID.String(),
				"error", releaseErr)
		} else {
			logger.Infow("Successfully released quota after worker call failure",
				"revision_id", revision.ID.String())
		}
		return fmt.Errorf("failed to retry save as: %w", err)
	}

	logger.Infow("Successfully retried save as revision",
		"revision_id", revision.ID.String())
	return nil
}

// RecoverModelsWithoutRevisions 处理没有 revision 的 Model
func (b *FailoverBusiness) RecoverModelsWithoutRevisions(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	logger.Debug("Starting to recover models without revisions")

	gracePeriod := constants.ModelNoRevisionGracePeriod()

	// 查询所有没有 revision 的 model
	models, err := b.modelRepo.ListModelsWithoutRevisions(ctx, b.db)
	if err != nil {
		return fmt.Errorf("failed to list models without revisions: %w", err)
	}

	if len(models) == 0 {
		logger.Debug("No models without revisions found")
		return nil
	}

	logger.Infof("Found %d models without revisions to check", len(models))

	now := time.Now()
	// 对每个 model 检查创建时间
	for _, model := range models {
		timeSinceCreation := now.Sub(model.CreatedAt)
		if timeSinceCreation < gracePeriod {
			// model 刚创建，可能还在创建 revision 过程中，跳过
			logger.Debugw("Model created recently, skipping",
				"model_id", model.ID.String(),
				"time_since_creation", timeSinceCreation)
			continue
		}

		// model 创建后超过阈值时间还没有 revision，可能是创建失败
		// 恢复方案：删除 model（因为 model 没有 revision 不符合业务逻辑）
		// 这与正常流程的处理一致：如果 revision 创建失败，会删除已创建的 model
		if err := b.recoverSingleModelWithoutRevisions(ctx, model, timeSinceCreation); err != nil {
			logger.Errorw("Failed to recover model without revisions",
				"model_id", model.ID.String(),
				"error", err)
			// 继续处理下一个，不中断整个流程
			continue
		}
	}

	logger.Infow("Completed recovering models without revisions",
		"count", len(models))
	return nil
}

// recoverSingleModelWithoutRevisions 恢复单个没有 revision 的 model
// 恢复方案：删除 model（因为 model 没有 revision 不符合业务逻辑）
// 这与正常流程的处理一致：如果 revision 创建失败，会删除已创建的 model
//
// 为什么会出现 model 没有 revision 的情况？
// 1. Model 和 Revision 不在同一个事务中创建：
//   - Model 在事务1中创建（已提交）
//   - Revision 在事务外调用 CreateModelRevision 创建
//   - 如果 revision 创建失败，会在另一个事务中删除 model
//
// 2. Model 删除可能失败：
//   - 数据库错误、服务重启、并发问题等
//
// 3. 因此，failover 恢复是必要的，用于清理遗留的 model
func (b *FailoverBusiness) recoverSingleModelWithoutRevisions(
	ctx context.Context,
	model *domain.ModelEntity,
	timeSinceCreation time.Duration,
) error {
	logger := trace.GetLogger(ctx)
	logger.Warnw("Model has no revision after grace period, deleting model",
		"model_id", model.ID.String(),
		"time_since_creation", timeSinceCreation.String(),
		"time_since_creation_seconds", timeSinceCreation.Seconds())

	// 在事务中删除 model
	// 注意：删除 model 不需要调用 worker 或释放配额，因为 model 没有 revision，没有分配配额
	// 这与正常流程的处理一致：如果 revision 创建失败，直接删除 model，不需要额外的清理操作
	return b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 再次检查 model 是否还存在（可能已被其他进程删除）
		currentModel, getErr := b.modelRepo.GetModelByID(ctx, tx, &model.ID)
		if getErr != nil {
			// model 可能已被删除，跳过
			logger.Warnw("Model not found when trying to delete, may have been deleted",
				"model_id", model.ID.String(),
				"error", getErr)
			return nil
		}

		// 再次检查是否还是没有 revision（可能已有 revision 被创建）
		var revisionCount int64
		countErr := tx.WithContext(ctx).
			Model(&domain.ModelRevisionEntity{}).
			Where("model_id = ? AND deleted_at IS NULL", model.ID).
			Count(&revisionCount).Error
		if countErr != nil {
			return fmt.Errorf("failed to count revisions: %w", countErr)
		}

		if revisionCount > 0 {
			// 在检查过程中，已有 revision 被创建，跳过删除
			logger.Infow("Revision created during recovery, skipping model deletion",
				"model_id", model.ID.String(),
				"revision_count", revisionCount)
			return nil
		}

		// 再次检查是否是内置模型（防御性编程）
		if currentModel.Builtin {
			logger.Infow("Skipping model deletion for builtin model (re-check)",
				"model_id", model.ID.String())
			return nil
		}

		// 删除 model
		if deleteErr := b.modelRepo.DeleteModel(ctx, tx, &model.ID); deleteErr != nil {
			return fmt.Errorf("failed to delete model: %w", deleteErr)
		}

		logger.Infow("Successfully deleted model without revisions",
			"model_id", model.ID.String(),
			"time_since_creation", timeSinceCreation.String(),
			"time_since_creation_seconds", timeSinceCreation.Seconds())
		return nil
	})
}
