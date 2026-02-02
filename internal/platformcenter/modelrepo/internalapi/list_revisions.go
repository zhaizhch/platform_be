// Package internalapi provides internal APIs for modelrepo module
// These APIs are designed to be used by other modules within the platform
package internalapi

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	authinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"

	"gorm.io/gorm"
)

// RevisionListItem revision列表项
// 仅包含工单需要的字段
type RevisionListItem struct {
	ID        types.UUID `json:"id"`         // revision ID
	ModelID   types.UUID `json:"model_id"`   // model ID
	State     string     `json:"state"`      // revision状态
	CreatedAt time.Time  `json:"created_at"` // 创建时间
}

// ListRevisionsRequest 获取revision列表的请求
type ListRevisionsRequest struct {
	ImportMethod *types.ImportMethod   `json:"import_method"` // 导入方法（单选，可选）
	States       []types.RevisionState `json:"states"`        // revision状态列表（多选，可选）
	TimeInterval time.Duration         `json:"time_interval"` // 有效时间间隔（从现在开始向过去的时间跨度）
}

// ListRevisionsResponse 获取revision列表的响应
type ListRevisionsResponse struct {
	Revisions []*RevisionListItem `json:"revisions"` // revision列表
}

// ListRevisions 获取revision列表
// 这是一个内部接口，用于工单等场景查询revision列表
// 仅允许service token认证调用
//
// 参数:
//   - ctx: 上下文（必须包含header信息用于service token认证）
//   - db: 数据库连接实例
//   - req: 查询请求，包含import_method、states和time_interval
//
// 返回:
//   - *ListRevisionsResponse: revision列表响应，包含id、state、created_at字段
//   - error: 查询失败时的错误信息
//
//nolint:gocyclo,funlen // 函数包含完整的参数验证逻辑（时间间隔、导入方法、状态列表验证和去重、认证检查），复杂度较高但逻辑清晰
func ListRevisions(
	ctx context.Context,
	db *gorm.DB,
	req *ListRevisionsRequest,
) (*ListRevisionsResponse, error) {
	logger := trace.GetLogger(ctx)

	// 参数验证
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be nil")
	}

	// 验证时间间隔必须大于0且小于等于30天（防止查询过大的时间范围导致性能问题）
	if req.TimeInterval <= 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "time_interval must be greater than 0")
	}
	maxTimeInterval := 30 * 24 * time.Hour // 最大30天
	if req.TimeInterval > maxTimeInterval {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "time_interval must be less than or equal to 30 days")
	}

	// 验证导入方法（如果指定）
	if req.ImportMethod != nil {
		validMethods := []types.ImportMethod{
			types.ImportMethodDownload,
			types.ImportMethodSaveAs,
			types.ImportMethodManualUpload,
			types.ImportMethodShare,
		}
		isValid := false
		for _, validMethod := range validMethods {
			if *req.ImportMethod == validMethod {
				isValid = true
				break
			}
		}
		if !isValid {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid import_method: %v, must be one of: DOWNLOAD, SAVE_AS, MANUAL_UPLOAD, SHARE",
				*req.ImportMethod,
			)
		}
	}

	// 验证状态列表（如果指定）
	// 去重并验证状态值
	if len(req.States) > 0 {
		validStates := []types.RevisionState{
			types.RevisionStateCreated,
			types.RevisionStateAllocating,
			types.RevisionStateAllocated,
			types.RevisionStateImporting,
			types.RevisionStateImportCommitting,
			types.RevisionStateImported,
			types.RevisionStateAvailable,
			types.RevisionStateUnavailable,
			types.RevisionStateDeleting,
		}
		validStatesMap := make(map[types.RevisionState]bool)
		for _, validState := range validStates {
			validStatesMap[validState] = true
		}

		// 验证并去重状态列表
		seenStates := make(map[types.RevisionState]bool)
		deduplicatedStates := make([]types.RevisionState, 0, len(req.States))
		for _, state := range req.States {
			// 检查状态是否有效
			if !validStatesMap[state] {
				return nil, errors.NewRPCErrorf(
					codes.InvalidArguments,
					"invalid state: %v, must be one of: CREATED, ALLOCATING, ALLOCATED, IMPORTING, IMPORT_COMMITTING, IMPORTED, AVAILABLE, UNAVAILABLE, DELETING",
					state,
				)
			}
			// 去重
			if !seenStates[state] {
				seenStates[state] = true
				deduplicatedStates = append(deduplicatedStates, state)
			}
		}
		// 使用去重后的状态列表
		req.States = deduplicatedStates
	}

	// Service token认证检查
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, _, _, _ := types.GetHeaderInfo(header)
	var userName string
	if header.User != nil {
		userName = header.User.GetUsername()
	}

	// 仅允许service token调用
	// 注意：IsServiceUser会检查userID和userName，如果userID <= 0，IsServiceUser会返回false
	if !authinternalapi.IsServiceUser(userID, userName) {
		return nil, errors.NewRPCErrorf(
			codes.PermissionDenied,
			"ListRevisions requires service token authentication",
		)
	}

	logger.Infof("ListRevisions: importMethod=%v, states=%v, timeInterval=%v",
		req.ImportMethod, req.States, req.TimeInterval)

	// 计算时间范围：从现在开始向过去的时间跨度
	sinceTime := time.Now().Add(-req.TimeInterval)

	// 创建repo实例
	revisionRepo := repo.NewModelRevisionRepo(db)

	// 调用repo方法查询
	entities, err := revisionRepo.ListRevisionsByFilters(
		ctx,
		db,
		req.ImportMethod,
		req.States,
		sinceTime,
	)
	if err != nil {
		logger.Errorf("Failed to list revisions by filters: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to list revisions: %v",
			err,
		)
	}

	// 转换为响应格式
	revisions := make([]*RevisionListItem, 0, len(entities))
	for _, entity := range entities {
		// 防御性检查：确保entity不为nil（虽然GORM通常不会返回nil）
		if entity == nil {
			logger.Warnf("ListRevisions: encountered nil entity, skipping")
			continue
		}
		revisions = append(revisions, &RevisionListItem{
			ID:        entity.ID,
			ModelID:   entity.ModelID,
			State:     entity.State,
			CreatedAt: entity.CreatedAt,
		})
	}

	logger.Infof("ListRevisions: found %d revisions", len(revisions))

	return &ListRevisionsResponse{
		Revisions: revisions,
	}, nil
}
