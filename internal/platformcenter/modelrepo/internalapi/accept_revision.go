// Package internalapi provides internal APIs for modelrepo module
// These APIs are designed to be used by other modules within the platform
package internalapi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"

	interapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"

	"gorm.io/gorm"
)

// AcceptRevisionRequest 验收通过版本并扣减配额的请求
// 此接口专门用于用户验收通过场景，处理 imported -> available 的状态转换并扣减配额
// 目标状态固定为 AVAILABLE，使用实际的模型大小（TotalSize）扣减配额
type AcceptRevisionRequest struct {
	RevisionID types.UUID `json:"revision_id"` // 版本ID
}

// AcceptRevisionResponse 验收通过版本并扣减配额的响应
type AcceptRevisionResponse struct {
	RevisionID types.UUID          `json:"revision_id"` // 版本ID
	ModelID    types.UUID          `json:"model_id"`    // 模型ID
	OldState   types.RevisionState `json:"old_state"`   // 更新前的状态
	NewState   types.RevisionState `json:"new_state"`   // 更新后的状态（固定为 AVAILABLE）
	QuotaSize  int64               `json:"quota_size"`  // 扣减的配额大小（字节）
}

// AcceptRevision 验收通过版本并修正存储配额
// 这是一个内部接口，专门用于用户验收通过场景
// 处理 imported -> available 的状态转换，在状态转换前先使用实际大小修正存储配额
//
// 业务场景：
//   - 用户手动上传模型时，填写了预估大小，系统基于预估大小扣减了配额
//   - 模型导入后，实际大小（TotalSize）可能与预估大小不一致
//   - 此接口在验收通过时，使用实际大小重新扣减配额，修正之前的预估大小差异
//   - 这是对预估大小的修正，配额原本就应该是扣减状态（基于实际大小）
//
// 配额处理说明：
//   - 如果状态更新失败，配额释放失败不需要特殊处理
//   - 因为配额本来就应该被扣减（基于实际大小），即使释放失败也不会造成问题
//   - 不会进行配额释放的回滚操作
//
// 注意：
//   - 此接口只接受 IMPORTED -> AVAILABLE 的状态转换
//   - 如果revision状态已经是 AVAILABLE，返回错误（不应该调用此接口）
//   - 如果revision状态不是 IMPORTED，返回错误
//
// 参数:
//   - ctx: 上下文
//   - db: 数据库连接实例
//   - req: 验收请求，包含revision_id
//
// 返回:
//   - *AcceptRevisionResponse: 验收响应，包含更新前后的状态信息和扣减的配额大小
//   - error: 验收失败时的错误信息
//
//nolint:gocyclo,funlen // 函数包含复杂的业务逻辑，复杂度较高但逻辑清晰
func AcceptRevision(
	ctx context.Context,
	db *gorm.DB,
	req *AcceptRevisionRequest,
) (*AcceptRevisionResponse, error) {
	logger := trace.GetLogger(ctx)

	// 参数验证
	if req == nil {
		return nil, fmt.Errorf("request cannot be nil")
	}

	if req.RevisionID.IsEmpty() {
		return nil, fmt.Errorf("revision_id cannot be empty")
	}

	// 创建 quotaClient（内部创建，不需要调用方提供）
	quotaClient, err := createQuotaClientFunc(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create quota client: %w", err)
	}

	// 目标状态固定为 AVAILABLE
	targetState := types.RevisionStateAvailable

	logger.Infof("AcceptRevision: revisionID=%s, targetState=%s",
		req.RevisionID.String(), targetState)

	// ========================================================================
	// 第一步：在事务外查询revision和model信息，准备配额扣减
	// ========================================================================
	// 创建repo实例用于查询（不在事务内）
	revisionRepo := repo.NewModelRevisionRepo(db)
	modelRepo := repo.NewModelRepo(db)

	// 1. 查询revision信息（不加锁，只读操作）
	revisionEntity, err := revisionRepo.GetModelRevisionByID(ctx, db, &req.RevisionID)
	if err != nil {
		if errors.Is(err, domain.ErrEntityNotFound) {
			return nil, fmt.Errorf("revision not found: %s", req.RevisionID.String())
		}
		return nil, fmt.Errorf("failed to get revision: %w", err)
	}
	if revisionEntity == nil {
		return nil, fmt.Errorf("revision not found: %s (entity is nil)", req.RevisionID.String())
	}

	// 2. 验证当前状态
	oldState := types.RevisionState(revisionEntity.State)
	if !domain.ValidateRevisionState(oldState) {
		return nil, fmt.Errorf(
			"revision has invalid current state: %s (revisionID=%s)",
			oldState,
			req.RevisionID.String(),
		)
	}

	// 验证当前状态必须是 IMPORTED
	// 如果状态已经是 AVAILABLE，说明不应该调用此接口（可能已经通过其他路径处理过）
	if oldState == types.RevisionStateAvailable {
		return nil, fmt.Errorf(
			"revision state is already AVAILABLE, this interface should not be called: revisionID=%s",
			req.RevisionID.String(),
		)
	}

	if oldState != types.RevisionStateImported {
		return nil, fmt.Errorf(
			"revision state must be IMPORTED to transition to AVAILABLE, current state: %s (revisionID=%s)",
			oldState,
			req.RevisionID.String(),
		)
	}

	// 3. 使用状态机验证状态转换是否合法
	if err := domain.ValidateRevisionStateTransition(oldState, targetState); err != nil {
		allowedTransitions, getAllowedErr := domain.GetDefaultStateMachine().GetAllowedTransitions(oldState)
		if getAllowedErr == nil && len(allowedTransitions) > 0 {
			allowedStatesStr := make([]string, len(allowedTransitions))
			for i, state := range allowedTransitions {
				allowedStatesStr[i] = string(state)
			}
			return nil, fmt.Errorf("invalid state transition from %s to %s: %w (allowed transitions from %s: %v)",
				oldState, targetState, err, oldState, allowedStatesStr)
		}
		return nil, fmt.Errorf("invalid state transition from %s to %s: %w", oldState, targetState, err)
	}

	// 4. 获取模型实体，用于确定配额拥有者信息
	modelEntity, err := modelRepo.GetModelByID(ctx, db, &revisionEntity.ModelID)
	if err != nil {
		if errors.Is(err, domain.ErrEntityNotFound) {
			return nil, fmt.Errorf("model not found: %s", revisionEntity.ModelID.String())
		}
		return nil, fmt.Errorf("failed to get model: %w", err)
	}
	if modelEntity == nil {
		return nil, fmt.Errorf("model not found: %s (entity is nil)", revisionEntity.ModelID.String())
	}

	// 5. 获取实际的模型大小（TotalSize），用于配额扣减
	quotaSize := revisionEntity.TotalSize
	if quotaSize <= 0 {
		return nil, fmt.Errorf(
			"revision total_size must be greater than 0, got: %d (revisionID=%s)",
			quotaSize,
			req.RevisionID.String(),
		)
	}

	// 6. 根据模型实体确定配额管理的拥有者信息
	ownerType, ownerID, projectID, err := getQuotaOwnerInfoFromModelEntity(modelEntity)
	if err != nil {
		return nil, fmt.Errorf("failed to get quota owner info: %w", err)
	}

	logger.Infof(
		"Preparing to deduct quota: revisionID=%s, modelID=%s, size=%d bytes (%.2f MB), ownerType=%v, ownerID=%s, projectID=%s",
		req.RevisionID.String(),
		revisionEntity.ModelID.String(),
		quotaSize,
		float64(quotaSize)/(1024*1024),
		ownerType,
		ownerID,
		projectID,
	)

	// ========================================================================
	// 第二步：在事务外扣减存储配额
	// ========================================================================
	// 注意：配额扣减是外部服务调用，在事务外执行，避免长时间持有数据库锁
	// 如果配额扣减失败，直接返回错误，不开始事务
	success, err := quotaClient.DeductStorageQuota(
		ctx,
		ownerType,
		ownerID,
		projectID,
		"model",
		req.RevisionID,
		quotaSize,
		false, // 不强制扣除
	)
	if err != nil {
		// 检查context是否被取消
		if ctx.Err() != nil {
			logger.Warnf("Context cancelled during quota deduction: revisionID=%s, error=%v",
				req.RevisionID.String(), ctx.Err())
		}
		logger.Errorf("Failed to deduct storage quota: revisionID=%s, size=%d bytes (%.2f MB), error=%v",
			req.RevisionID.String(), quotaSize, float64(quotaSize)/(1024*1024), err)
		return nil, fmt.Errorf("failed to deduct storage quota: %w", err)
	}
	if !success {
		// 配额不足，返回明确的错误信息，使用 QuotaNotEnough 错误码
		logger.Errorf(
			"Insufficient storage quota: revisionID=%s, required=%d bytes (%.2f MB), ownerType=%v, ownerID=%s, projectID=%s",
			req.RevisionID.String(),
			quotaSize,
			float64(quotaSize)/(1024*1024),
			ownerType,
			ownerID,
			projectID,
		)
		return nil, commonerrors.NewRPCErrorf(
			codes.QuotaNotEnough,
			"insufficient storage quota for revision %s, required: %d bytes (%.2f MB)",
			req.RevisionID.String(),
			quotaSize,
			float64(quotaSize)/(1024*1024),
		)
	}

	logger.Infof("Successfully deducted storage quota: revisionID=%s, size=%d bytes (%.2f MB)",
		req.RevisionID.String(), quotaSize, float64(quotaSize)/(1024*1024))

	// ========================================================================
	// 第三步：配额扣减成功后，在事务内更新状态
	// ========================================================================
	var response *AcceptRevisionResponse
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 在事务内创建 repo 实例，确保使用事务内的 tx
		txRevisionRepo := repo.NewModelRevisionRepo(tx)
		txModelRepo := repo.NewModelRepo(tx)

		// 在事务内创建 business 实例（用于调用UpdateModelStateBasedOnRevisions）
		// 注意：我们需要一个business实例来调用UpdateModelStateBasedOnRevisions方法
		// 由于该方法只需要repo和db，其他参数可以为nil
		revisionBusiness := business.NewModelRevisionBusiness(
			txRevisionRepo,
			txModelRepo,
			nil, // revisionMapper，这里不需要
			nil, // modelMapper，这里不需要
			tx,  // 使用事务内的 tx
			nil, // workerClient，这里不需要
			nil, // externalClient，这里不需要
			nil, // quotaClient，这里不需要（配额扣减已在事务外完成）
			nil, // ticketClient，这里不需要
			nil, // jobClient，这里不需要
		)

		// 1. 验证revision状态是否仍然是IMPORTED（防止并发修改）
		// 使用 FOR SHARE 锁读取 revision 状态，确保状态没有改变
		// 锁顺序说明：
		// - 与 worker 的锁顺序一致：先 FOR SHARE 锁 revision，再 FOR UPDATE 锁 model
		// - 后续 UPDATE 语句会自动对 revision 加排他锁
		// - 然后调用 UpdateModelStateBasedOnRevisions，它内部会：
		//   * 先 FOR SHARE 锁所有 revisions（读取状态）
		//   * 再 FOR UPDATE 锁 model（更新状态）
		// - 这个顺序与 worker 一致，避免死锁
		currentRevisionEntity, err := txRevisionRepo.GetModelRevisionByIDForShare(ctx, tx, &req.RevisionID)
		if err != nil {
			if errors.Is(err, domain.ErrEntityNotFound) {
				return fmt.Errorf("revision not found: %s", req.RevisionID.String())
			}
			return fmt.Errorf("failed to get revision for share: %w", err)
		}
		if currentRevisionEntity == nil {
			return fmt.Errorf("revision not found: %s (entity is nil)", req.RevisionID.String())
		}

		// 验证状态是否仍然是IMPORTED（防止并发修改导致状态已改变）
		currentState := types.RevisionState(currentRevisionEntity.State)
		if currentState != types.RevisionStateImported {
			// 状态已经改变，可能是其他进程已经处理了
			// 如果状态是其他值，说明状态转换不合法
			if currentState == types.RevisionStateAvailable {
				logger.Warnf(
					"Revision state is already AVAILABLE, may have been processed by another process: revisionID=%s",
					req.RevisionID.String(),
				)
				// 注意：配额已经扣减（基于实际大小），但状态已经是AVAILABLE
				// 这是对预估大小的修正，配额原本就应该是扣减状态，不需要释放配额
				// 返回错误，因为状态已经是AVAILABLE，不应该调用此接口
				return fmt.Errorf(
					"revision state is already AVAILABLE, this interface should not be called: revisionID=%s",
					req.RevisionID.String(),
				)
			}
			return fmt.Errorf(
				"revision state has changed from IMPORTED to %s, cannot proceed: revisionID=%s",
				currentState,
				req.RevisionID.String(),
			)
		}

		// 2. 使用原子性条件更新revision状态（防止竞态条件）
		// 使用 UpdateRevisionStateIfNotIn 方法，只有当状态是 IMPORTED 时才更新为 AVAILABLE
		// 这样可以防止并发请求导致的重复扣减配额问题
		// 排除的状态：除了 IMPORTED 之外的所有状态（包括 AVAILABLE、UNAVAILABLE、DELETING 等）
		excludeStates := []types.RevisionState{
			types.RevisionStateAvailable,
			types.RevisionStateUnavailable,
			types.RevisionStateDeleting,
			types.RevisionStateAllocated,
			types.RevisionStateImporting,
			types.RevisionStateCreated,
		}
		updated, err := txRevisionRepo.UpdateRevisionStateIfNotIn(ctx, tx, req.RevisionID, targetState, excludeStates)
		if err != nil {
			return fmt.Errorf("failed to update revision state atomically: %w", err)
		}
		if !updated {
			// 状态已经被其他进程更新，需要重新检查状态并处理配额
			// 重新查询状态（在事务内，使用已锁定的数据）
			recheckEntity, recheckErr := txRevisionRepo.GetModelRevisionByID(ctx, tx, &req.RevisionID)
			if recheckErr != nil {
				return fmt.Errorf("failed to recheck revision state after atomic update failed: %w", recheckErr)
			}
			if recheckEntity == nil {
				return fmt.Errorf("revision not found after atomic update failed: %s", req.RevisionID.String())
			}
			recheckState := types.RevisionState(recheckEntity.State)
			if recheckState == types.RevisionStateAvailable {
				logger.Warnf(
					"Revision state was updated to AVAILABLE by another process during atomic update: revisionID=%s",
					req.RevisionID.String(),
				)
				// 注意：配额已经扣减（基于实际大小），但状态已经被其他进程更新为AVAILABLE
				// 这是对预估大小的修正，配额原本就应该是扣减状态，不需要释放配额
				return fmt.Errorf(
					"revision state was updated to AVAILABLE by another process: revisionID=%s",
					req.RevisionID.String(),
				)
			}
			return fmt.Errorf(
				"revision state was changed to %s by another process, cannot proceed: revisionID=%s",
				recheckState,
				req.RevisionID.String(),
			)
		}

		// 3. 获取更新后的实体用于后续操作
		updatedEntity, err := txRevisionRepo.GetModelRevisionByID(ctx, tx, &req.RevisionID)
		if err != nil {
			return fmt.Errorf("failed to get updated revision: %w", err)
		}
		if updatedEntity == nil {
			return fmt.Errorf("updated revision not found: %s", req.RevisionID.String())
		}

		logger.Infof("Updated revision state: revisionID=%s, oldState=%s, newState=%s",
			req.RevisionID.String(), oldState, targetState)

		// 4. 获取revision对应的model及其全部revision，根据revision状态聚合更新model状态
		// 使用business层的UpdateModelStateBasedOnRevisions方法
		// 注意：更新revision状态和更新model状态在同一个事务内，保证原子性
		// 如果model状态更新失败，整个事务会回滚，revision状态也会回滚
		err = revisionBusiness.UpdateModelStateBasedOnRevisions(ctx, tx, updatedEntity.ModelID)
		if err != nil {
			return fmt.Errorf("failed to update model state based on revisions: %w", err)
		}

		// 构建响应
		response = &AcceptRevisionResponse{
			RevisionID: req.RevisionID,
			ModelID:    updatedEntity.ModelID,
			OldState:   oldState,
			NewState:   targetState,
			QuotaSize:  quotaSize,
		}

		return nil
	})
	if err != nil {
		// 事务失败，但配额已经扣减（基于实际大小）
		// 这是对预估大小的修正，配额原本就应该是扣减状态，不需要释放配额
		logger.Errorf(
			"Failed to accept revision in transaction: revisionID=%s, targetState=%s, error=%v (quota already deducted based on actual size, no need to release)",
			req.RevisionID.String(),
			targetState,
			err,
		)
		return nil, err
	}

	// 防御性检查：确保响应不为 nil（虽然理论上不应该发生）
	if response == nil {
		logger.Errorf("AcceptRevision returned nil response after successful transaction: revisionID=%s",
			req.RevisionID.String())
		return nil, fmt.Errorf("internal error: accept succeeded but response is nil")
	}

	logger.Infof(
		"Successfully accepted revision with quota: revisionID=%s, modelID=%s, oldState=%s, newState=%s, quotaSize=%d bytes (%.2f MB)",
		response.RevisionID.String(),
		response.ModelID.String(),
		response.OldState,
		response.NewState,
		response.QuotaSize,
		float64(response.QuotaSize)/(1024*1024),
	)

	return response, nil
}

// getQuotaOwnerInfoFromModelEntity 根据模型实体确定配额管理的拥有者信息
// 这是一个工具函数，用于从模型实体中提取配额管理的拥有者信息
//
// 参数:
//   - modelEntity: 模型实体
//
// 返回:
//   - ownerType: 拥有者类型
//   - ownerID: 拥有者ID字符串
//   - projectID: 项目ID字符串（用于用户级模型）
//   - error: 查询失败时的错误信息
func getQuotaOwnerInfoFromModelEntity(
	modelEntity *domain.ModelEntity,
) (types.OwnerType, string, string, error) {
	if modelEntity == nil {
		return types.OwnerTypePlatform, "", "", fmt.Errorf("model entity is nil")
	}

	ownerType := types.OwnerType(modelEntity.OwnerType)

	switch ownerType {
	case types.OwnerTypePlatform:
		// 平台级：使用平台ID
		return ownerType, interapi.GetPlatformID().String(), "", nil
	case types.OwnerTypeOrganization:
		// 组织级：使用组织ID
		if modelEntity.OrganizationID != nil {
			return ownerType, modelEntity.OrganizationID.String(), "", nil
		}
		// 如果没有组织ID，报错而不是降级
		return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"organization model missing organization ID",
		)
	case types.OwnerTypeProject:
		// 项目级：使用项目ID
		if modelEntity.ProjectID != nil {
			return ownerType, modelEntity.ProjectID.String(), "", nil
		}
		// 如果没有项目ID，报错而不是降级
		return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"project model missing project ID",
		)
	case types.OwnerTypeUser:
		// 用户级：使用用户ID和项目ID
		if modelEntity.OwnerID == nil {
			return ownerType, "", "", commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"user model missing user ID",
			)
		}
		if modelEntity.ProjectID == nil {
			return ownerType, "", "", commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"user model missing project ID",
			)
		}
		return ownerType, fmt.Sprintf("%d", *modelEntity.OwnerID), modelEntity.ProjectID.String(), nil
	default:
		// 未知类型，报错
		return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"unsupported owner type: %v",
			ownerType,
		)
	}
}

// quotaClientSingleton 单例 quota client，避免每次调用都创建新连接
// 与 model service 的连接管理方式一致：长期持有连接并复用
var (
	quotaClientSingleton clients.QuotaManagerClient
	quotaClientOnce      sync.Once
	quotaClientErr       error
)

// quotaManagerEndpoint 缓存的 quota manager endpoint，避免每次调用都读取环境变量
var (
	quotaManagerEndpoint     string
	quotaManagerEndpointOnce sync.Once
)

// createQuotaClientFunc 创建配额管理客户端的函数类型
// 可以在测试中被替换
var createQuotaClientFunc = getOrCreateQuotaClient

// getOrCreateQuotaClient 获取或创建配额管理客户端（单例模式）
// 从环境变量或默认值获取 quota manager endpoint，然后创建客户端
// 使用单例模式避免每次调用都创建新连接，与 model service 的连接管理方式一致
func getOrCreateQuotaClient(ctx context.Context) (clients.QuotaManagerClient, error) {
	// 使用 sync.Once 确保只创建一次连接
	quotaClientOnce.Do(func() {
		// 获取 quota manager endpoint（已缓存，只读取一次环境变量）
		endpoint := getQuotaManagerEndpoint()
		logger := trace.GetLogger(ctx)
		logger.Infof("Creating quota manager client singleton with endpoint: %s", endpoint)

		// 使用 clients 包的便捷函数创建客户端
		quotaClientSingleton, quotaClientErr = clients.NewQuotaManagerClientFromEndpoint(endpoint)
		if quotaClientErr != nil {
			quotaClientErr = fmt.Errorf("failed to create quota manager client: %w", quotaClientErr)
		}
	})

	if quotaClientErr != nil {
		return nil, quotaClientErr
	}

	return quotaClientSingleton, nil
}

// getQuotaManagerEndpoint 从环境变量或默认值获取 quota manager endpoint（带缓存）
// 优先从 QUOTA_MANAGER_ENDPOINT 环境变量获取
// 如果没有，则尝试从 QUOTA_MANAGER_SERVICE_PORT 构建
// 如果都没有，使用默认值 localhost:31111
// 使用 sync.Once 确保只读取一次环境变量，后续调用直接返回缓存值
func getQuotaManagerEndpoint() string {
	quotaManagerEndpointOnce.Do(func() {
		// 优先从 QUOTA_MANAGER_ENDPOINT 环境变量获取
		endpoint := os.Getenv("QUOTA_MANAGER_ENDPOINT")
		if endpoint != "" {
			quotaManagerEndpoint = endpoint
			return
		}

		// 尝试从配置中获取（通过环境变量 QUOTA_MANAGER_SERVICE_PORT）
		portStr := os.Getenv("QUOTA_MANAGER_SERVICE_PORT")
		if portStr != "" {
			if port, err := strconv.Atoi(portStr); err == nil {
				quotaManagerEndpoint = "localhost:" + strconv.Itoa(port)
				return
			}
		}

		// 如果还是没有，使用默认值
		quotaManagerEndpoint = "localhost:31111" // 默认 quota manager endpoint
	})

	return quotaManagerEndpoint
}
