// Package internalapi provides internal APIs for modelrepo module
// These APIs are designed to be used by other modules within the platform
package internalapi

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"

	"gorm.io/gorm"
)

// UpdateRevisionStateRequest 更新版本状态的请求
type UpdateRevisionStateRequest struct {
	RevisionID types.UUID          `json:"revision_id"` // 版本ID
	State      types.RevisionState `json:"state"`       // 目标状态
}

// UpdateRevisionStateResponse 更新版本状态的响应
type UpdateRevisionStateResponse struct {
	RevisionID types.UUID          `json:"revision_id"` // 版本ID
	ModelID    types.UUID          `json:"model_id"`    // 模型ID
	OldState   types.RevisionState `json:"old_state"`   // 更新前的状态
	NewState   types.RevisionState `json:"new_state"`   // 更新后的状态
}

// UpdateRevisionState 更新版本状态
// 这是一个内部接口，用于ticket manager等模块更新版本状态
// 函数会验证revision是否存在，状态是否合法，然后在事务内更新revision状态并聚合更新model状态
//
// 参数:
//   - ctx: 上下文
//   - db: 数据库连接实例
//   - req: 更新请求，包含revision_id和state
//
// 返回:
//   - *UpdateRevisionStateResponse: 更新响应，包含更新前后的状态信息
//   - error: 更新失败时的错误信息
//
//nolint:gocyclo,funlen // 函数包含复杂的业务逻辑，复杂度较高但逻辑清晰
func UpdateRevisionState(
	ctx context.Context,
	db *gorm.DB,
	req *UpdateRevisionStateRequest,
) (*UpdateRevisionStateResponse, error) {
	logger := trace.GetLogger(ctx)

	// 参数验证
	if req == nil {
		return nil, fmt.Errorf("request cannot be nil")
	}

	if req.RevisionID.IsEmpty() {
		return nil, fmt.Errorf("revision_id cannot be empty")
	}

	// 验证状态是否合法
	if !domain.ValidateRevisionState(req.State) {
		return nil, fmt.Errorf("invalid revision state: %s", req.State)
	}

	logger.Infof("UpdateRevisionState: revisionID=%s, targetState=%s",
		req.RevisionID.String(), req.State)

	var response *UpdateRevisionStateResponse
	var oldState types.RevisionState

	// 在事务内执行更新
	// 注意：在事务内创建 repo 和 business 实例，确保它们使用事务内的 tx
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 在事务内创建 repo 实例，确保使用事务内的 tx
		revisionRepo := repo.NewModelRevisionRepo(tx)
		modelRepo := repo.NewModelRepo(tx)

		// 在事务内创建 business 实例（用于调用UpdateModelStateBasedOnRevisions）
		// 注意：我们需要一个business实例来调用UpdateModelStateBasedOnRevisions方法
		// 由于该方法只需要repo和db，其他参数可以为nil
		revisionBusiness := business.NewModelRevisionBusiness(
			revisionRepo,
			modelRepo,
			nil, // revisionMapper，这里不需要
			nil, // modelMapper，这里不需要
			tx,  // 使用事务内的 tx
			nil, // workerClient，这里不需要
			nil, // externalClient，这里不需要
			nil, // quotaClient，这里不需要
			nil, // ticketClient，这里不需要
			nil, // jobClient，这里不需要
		)

		// 1. 验证revision是否存在并加共享锁（SELECT FOR SHARE）
		// 锁顺序说明：
		// - 与 worker 的锁顺序一致：先 FOR SHARE 锁 revision，再 FOR UPDATE 锁 model
		// - 这里使用 FOR SHARE 锁读取 revision 状态，不修改 revision
		// - 后续 UPDATE 语句会自动对 revision 加排他锁
		// - 然后调用 UpdateModelStateBasedOnRevisions，它内部会：
		//   * 先 FOR SHARE 锁所有 revisions（读取状态）
		//   * 再 FOR UPDATE 锁 model（更新状态）
		// - 这个顺序与 worker 一致，避免死锁
		revisionEntity, err := revisionRepo.GetModelRevisionByIDForShare(ctx, tx, &req.RevisionID)
		if err != nil {
			// 检查是否是"未找到"错误
			if errors.Is(err, domain.ErrEntityNotFound) {
				return fmt.Errorf("revision not found: %s", req.RevisionID.String())
			}
			return fmt.Errorf("failed to get revision for share: %w", err)
		}

		// 防御性检查：虽然 GetModelRevisionByIDForShare 在未找到时返回错误，但为了安全起见仍然检查
		if revisionEntity == nil {
			return fmt.Errorf("revision not found: %s (entity is nil)", req.RevisionID.String())
		}

		// 2. 记录旧状态（此时 revision 已被共享锁锁定，状态不会改变）
		oldState = types.RevisionState(revisionEntity.State)

		// 验证旧状态是否合法（防御性编程，虽然从数据库读取的应该是合法的）
		if !domain.ValidateRevisionState(oldState) {
			return fmt.Errorf(
				"revision has invalid current state: %s (revisionID=%s)",
				oldState,
				req.RevisionID.String(),
			)
		}

		// 如果状态相同，直接返回，不需要更新
		if oldState == req.State {
			logger.Infof("Revision state is already %s, skipping update: revisionID=%s",
				req.State, req.RevisionID.String())
			response = &UpdateRevisionStateResponse{
				RevisionID: req.RevisionID,
				ModelID:    revisionEntity.ModelID,
				OldState:   oldState,
				NewState:   req.State,
			}
			return nil
		}

		// 5. 使用状态机验证状态转换是否合法
		// 如果验证失败，提供详细的错误信息，包括允许的转换列表
		if err := domain.ValidateRevisionStateTransition(oldState, req.State); err != nil {
			// 获取允许的转换列表，用于提供更详细的错误信息
			allowedTransitions, getAllowedErr := domain.GetDefaultStateMachine().GetAllowedTransitions(oldState)
			if getAllowedErr == nil && len(allowedTransitions) > 0 {
				allowedStatesStr := make([]string, len(allowedTransitions))
				for i, state := range allowedTransitions {
					allowedStatesStr[i] = string(state)
				}
				return fmt.Errorf("invalid state transition from %s to %s: %w (allowed transitions from %s: %v)",
					oldState, req.State, err, oldState, allowedStatesStr)
			}
			return fmt.Errorf("invalid state transition from %s to %s: %w", oldState, req.State, err)
		}

		logger.Debugf("State transition validated: revisionID=%s, from=%s, to=%s",
			req.RevisionID.String(), oldState, req.State)

		// 6. 更新revision状态（UPDATE 语句会自动对 revision 加排他锁，可以安全更新）
		// 使用 UpdateRevisionState 方法而不是 UpdateModelRevision，避免 Save 方法的外键约束问题
		// UpdateRevisionState 使用 UPDATE 语句，不会触发外键约束检查
		if err := revisionRepo.UpdateRevisionState(ctx, tx, req.RevisionID, req.State); err != nil {
			return fmt.Errorf("failed to update revision state: %w", err)
		}

		// 获取更新后的实体用于后续操作
		updatedEntity, err := revisionRepo.GetModelRevisionByID(ctx, tx, &req.RevisionID)
		if err != nil {
			return fmt.Errorf("failed to get updated revision: %w", err)
		}
		if updatedEntity == nil {
			return fmt.Errorf("updated revision not found: %s", req.RevisionID.String())
		}

		logger.Infof("Updated revision state: revisionID=%s, oldState=%s, newState=%s",
			req.RevisionID.String(), oldState, req.State)

		// 3. 获取revision对应的model及其全部revision，根据revision状态聚合更新model状态
		// 使用business层的UpdateModelStateBasedOnRevisions方法
		err = revisionBusiness.UpdateModelStateBasedOnRevisions(ctx, tx, updatedEntity.ModelID)
		if err != nil {
			return fmt.Errorf("failed to update model state based on revisions: %w", err)
		}

		// 构建响应
		response = &UpdateRevisionStateResponse{
			RevisionID: req.RevisionID,
			ModelID:    updatedEntity.ModelID,
			OldState:   oldState,
			NewState:   req.State,
		}

		return nil
	})
	if err != nil {
		logger.Errorf("Failed to update revision state in transaction: revisionID=%s, targetState=%s, error=%v",
			req.RevisionID.String(), req.State, err)
		return nil, err
	}

	// 防御性检查：确保响应不为 nil（虽然理论上不应该发生）
	if response == nil {
		logger.Errorf("UpdateRevisionState returned nil response after successful transaction: revisionID=%s",
			req.RevisionID.String())
		return nil, fmt.Errorf("internal error: update succeeded but response is nil")
	}

	logger.Infof("Successfully updated revision state: revisionID=%s, modelID=%s, oldState=%s, newState=%s",
		response.RevisionID.String(), response.ModelID.String(), response.OldState, response.NewState)

	return response, nil
}
