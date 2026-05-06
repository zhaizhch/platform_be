package business

import (
	"context"
	"errors"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/infra/dmclient"
	ticketrepo "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"gorm.io/gorm"
)

const (
	// DefaultFailoverRevisionTimeInterval is the default time interval to look back for revisions.
	DefaultFailoverRevisionTimeInterval = 30 * 24 * time.Hour // 30 days

	// EnvFailoverRevisionTimeIntervalKey is the environment variable key to override the default interval.
	EnvFailoverRevisionTimeIntervalKey = "FAILOVER_REVISION_TIME_INTERVAL"
)

// FailoverManager handles ticket failover logic
type FailoverManager struct {
	db             *gorm.DB
	ticketRepo     ticketrepo.TicketRepo
	datasetClient  pbdataset.DatasetManagerServiceClient
	modelClient    pbmodel.ModelServiceClient
	revisionLister revisionLister
}

// NewFailoverManager creates a new failover manager
func NewFailoverManager(
	db *gorm.DB,
	ticketRepo ticketrepo.TicketRepo,
	datasetClient pbdataset.DatasetManagerServiceClient,
	modelClient pbmodel.ModelServiceClient,
) *FailoverManager {
	return &FailoverManager{
		db:             db,
		ticketRepo:     ticketRepo,
		datasetClient:  datasetClient,
		modelClient:    modelClient,
		revisionLister: defaultRevisionLister{},
	}
}

type revisionLister interface {
	ListRevisions(
		ctx context.Context,
		db *gorm.DB,
		req *internalapi.ListRevisionsRequest,
	) (*internalapi.ListRevisionsResponse, error)
}

type defaultRevisionLister struct{}

func (defaultRevisionLister) ListRevisions(
	ctx context.Context,
	db *gorm.DB,
	req *internalapi.ListRevisionsRequest,
) (*internalapi.ListRevisionsResponse, error) {
	return internalapi.ListRevisions(ctx, db, req)
}

// ProcessFailover processes ticket failover
// It checks for datasets in PRE_CALCULATED status and creates tickets if they don't exist
func (fm *FailoverManager) ProcessFailover(ctx context.Context) {
	logger := trace.GetLogger(ctx)
	logger.Info("Starting ticket failover process")

	fm.processDatasetFailover(ctx)
	fm.processModelFailover(ctx)

	logger.Info("Failover: Ticket failover process completed")
}

// processDatasetFailover processes dataset ticket failover
func (fm *FailoverManager) processDatasetFailover(ctx context.Context) {
	logger := trace.GetLogger(ctx)
	logger.Info("Starting dataset ticket failover process")

	// Generate UUID for trace ID and use service token user ID
	traceID := types.NewUUID()
	header := &pbcommon.Header{
		Trace: &pbcommon.Trace{
			Id: traceID.String(),
		},
		Token: env.GetServiceTokenWithPrefix(),
	}

	// 1. Get versions with relevant statuses
	statuses := []pbdataset.DatasetVersionStatus{
		pbdataset.DatasetVersionStatus_VERSION_AVAILABLE,
		pbdataset.DatasetVersionStatus_VERSION_CALCULATING,
		pbdataset.DatasetVersionStatus_VERSION_QUOTA_PENDING,
		pbdataset.DatasetVersionStatus_VERSION_CALCULATED,
		pbdataset.DatasetVersionStatus_VERSION_CALCULATE_FAILED,
	}

	resp, err := dmclient.GetVersionsByStatus(ctx, header, statuses, fm.datasetClient)
	if err != nil {
		logger.Panicf("Failover: Failed to get versions by status: %v", err)
	}

	if len(resp.ManualVersions) == 0 {
		logger.Info("Failover: No manual versions found in relevant statuses")
		return
	}

	logger.Infof("Failover: Found %d manual versions to process", len(resp.ManualVersions))

	// 4. Process versions
	for _, v := range resp.ManualVersions {
		if err := fm.processVersionTicket(ctx, v.DatasetId, v.VersionId, v.Status); err != nil {
			logger.Panicf(
				"Failover: Failed to process ticket for dataset %s version %s: %v",
				v.DatasetId,
				v.VersionId,
				err,
			)
		}
	}
}

// shouldUpdateTicketToAccepted 检查是否应该将工单更新为待验收状态
// 仅当最新日志不是 ACCEPTANCE_FAIL 时，才允许更新
func (fm *FailoverManager) shouldUpdateTicketToAccepted(
	ctx context.Context,
	tx *gorm.DB,
	ticketID types.UUID,
) (bool, error) {
	logger := trace.GetLogger(ctx)
	logs, err := fm.ticketRepo.GetTicketLogs(ctx, tx, ticketID)
	if err != nil {
		// 如果是记录不存在错误，视为没有日志，允许更新
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Infof("Failover: No logs found for ticket %s", ticketID)
			return true, nil
		}
		logger.Errorf("Failover: Failed to get logs for ticket %s: %v", ticketID, err)
		return false, err
	}

	if len(logs) == 0 {
		logger.Infof("Failover: No logs found for ticket %s", ticketID)
		return true, nil
	}

	latestLog := logs[0]
	if latestLog.Action == TicketActionAcceptanceFail.String() {
		logger.Infof("Failover: Latest log action is ACCEPTANCE_FAIL for ticket %s, skipping update", ticketID)
		return false, nil
	}

	logger.Infof("Failover: Latest log action is %s (not ACCEPTANCE_FAIL) for ticket %s", latestLog.Action, ticketID)
	return true, nil
}

// updateTicketToBeAccepted 将工单状态更新为 TO_BE_ACCEPTED
func (fm *FailoverManager) updateTicketToBeAccepted(ctx context.Context, tx *gorm.DB, ticket *api.Ticket) error {
	fields := map[string]interface{}{
		"status": TicketStatusToBeAccepted.String(),
	}
	if err := fm.ticketRepo.UpdateTicketFields(ctx, tx, ticket.ID, fields); err != nil {
		return err
	}
	trace.GetLogger(ctx).Infof("Failover: Updated ticket %s to TO_BE_ACCEPTED", ticket.ID)
	return nil
}

// processVersionTicket processes a single ticket failover
func (fm *FailoverManager) processVersionTicket(
	ctx context.Context,
	datasetID, versionID string,
	status pbdataset.DatasetVersionStatus,
) error {
	logger := trace.GetLogger(ctx)
	return fm.db.Transaction(func(tx *gorm.DB) error {
		// Lock the ticket row for update
		ticket, err := fm.ticketRepo.GetTicketByDatasetAndVersionForUpdate(ctx, tx, datasetID, versionID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) && status == pbdataset.DatasetVersionStatus_VERSION_AVAILABLE {
				logger.Infof(
					"Failover: Ticket not found for available dataset %s version %s, ignoring",
					datasetID,
					versionID,
				)
				return nil
			}
			return err
		}
		// Condition 1: AVAILABLE
		if status == pbdataset.DatasetVersionStatus_VERSION_AVAILABLE {
			if !TicketStatus(ticket.Status).IsFinal() {
				// Update to CLOSE
				fields := map[string]interface{}{
					"status": TicketStatusClose.String(),
				}
				if err := fm.ticketRepo.UpdateTicketFields(ctx, tx, ticket.ID, fields); err != nil {
					return err
				}
				logger.Infof(
					"Failover: Closed ticket %s for available dataset %s version %s",
					ticket.ID,
					datasetID,
					versionID,
				)
			}
			return nil
		}

		// Condition 2: CALCULATING/QUOTA_PENDING/CALCULATED/CALCULATE_FAILED
		// (Implicitly covered by remaining statuses in the list)
		if (status == pbdataset.DatasetVersionStatus_VERSION_CALCULATING ||
			status == pbdataset.DatasetVersionStatus_VERSION_QUOTA_PENDING ||
			status == pbdataset.DatasetVersionStatus_VERSION_CALCULATED ||
			status == pbdataset.DatasetVersionStatus_VERSION_CALCULATE_FAILED) &&
			ticket.Status == TicketStatusProcessing.String() {
			// 检查是否可以更新，然后更新
			shouldUpdate, err := fm.shouldUpdateTicketToAccepted(ctx, tx, ticket.ID)
			if err != nil {
				return err
			}
			if shouldUpdate {
				if err := fm.updateTicketToBeAccepted(ctx, tx, ticket); err != nil {
					return err
				}
				logger.Infof(
					"Failover: Updated ticket %s to TO_BE_ACCEPTED for dataset %s version %s",
					ticket.ID,
					datasetID,
					versionID,
				)
			}
		}
		return nil
	})
}

// processModelFailover processes model ticket failover
func (fm *FailoverManager) processModelFailover(ctx context.Context) {
	logger := trace.GetLogger(ctx)
	logger.Info("Starting model ticket failover process")

	// Generate UUID for trace ID and use service token user ID
	traceID := types.NewUUID()

	// 获取或创建 header，保留原有 User 信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		header = &pbcommon.Header{}
	}

	// 更新 Trace 和 Token 字段
	header.Trace = &pbcommon.Trace{
		Id: traceID.String(),
	}
	header.Token = env.GetServiceTokenWithPrefix()

	// 赋予 ServiceUser 信息（用于内部 service token 调用）
	header.User = &pbcommon.User{
		Id:            commonapi.BuildInUserIDMap[commonapi.ServiceTokenUserName],
		Username:      commonapi.ServiceTokenUserName,
		IsServiceUser: true,
	}

	// 将更新后的 header 放入 context 中
	ctx = types.WithHeader(ctx, header)

	// 1. Get revisions with relevant statuses
	// 注意：这里需要使用 types.RevisionState 而不是 types.ModelState
	// 注意：不包括 RevisionStateImporting，因为在这个状态下 ticket 可能还没有创建
	// (见 revision_business.go:703，先更新状态为 IMPORTING，然后才调用 callWorkerOrTicketSystem 创建 ticket)
	statuses := []types.RevisionState{
		types.RevisionStateAvailable,
		types.RevisionStateUnavailable,
		types.RevisionStateImported,
		// types.RevisionStateImporting, // 排除：此时 ticket 可能还未创建
		types.RevisionStateImportCommitting,
	}

	// 构建 ListRevisionsRequest
	// 允许通过环境变量 `FAILOVER_REVISION_TIME_INTERVAL` 覆盖，格式为 time.Duration（eg. "720h"）。
	intervalStr := env.GetEnvOrDefault(EnvFailoverRevisionTimeIntervalKey, DefaultFailoverRevisionTimeInterval.String())
	interval, err := time.ParseDuration(intervalStr)
	if err != nil {
		logger.Warnf(
			"Failover: invalid %s=%q, using default %s: %v",
			EnvFailoverRevisionTimeIntervalKey,
			intervalStr,
			DefaultFailoverRevisionTimeInterval.String(),
			err,
		)
		interval = DefaultFailoverRevisionTimeInterval
	}

	req := &internalapi.ListRevisionsRequest{
		States:       statuses,
		TimeInterval: interval, // 查询最近 N 天的 revisions
	}

	resp, err := fm.revisionLister.ListRevisions(ctx, fm.db, req)
	if err != nil {
		logger.Panicf("Failover: Failed to list revisions by status: %v", err)
		return
	}

	logger.Infof("Failover: ListRevisions returned %d revisions", len(resp.Revisions))

	if len(resp.Revisions) == 0 {
		logger.Info("Failover: No revisions found in relevant statuses")
		return
	}

	logger.Infof("Failover: Found %d revisions to process", len(resp.Revisions))

	// 2. Process revisions
	for _, revision := range resp.Revisions {
		logger.Debugf("Failover: Found revision %s (ID: %s) with state: %s", revision.ID, revision.ID, revision.State)

		if err := fm.processModelRevisionTicket(ctx, revision.ModelID.String(), revision.ID.String(), types.RevisionState(revision.State)); err != nil {
			logger.Panicf(
				"Failover: Failed to process ticket for revision %s: %v",
				revision.ID,
				err,
			)
		}
	}
}

// processModelRevisionTicket processes a single ticket failover for model revision
//
//nolint:gocyclo,funlen // 函数包含复杂的工单处理逻辑（状态检查、工单更新），需要按顺序执行多个步骤，拆分会影响可读性和错误处理
func (fm *FailoverManager) processModelRevisionTicket(
	ctx context.Context,
	modelID, revisionID string,
	state types.RevisionState,
) error {
	logger := trace.GetLogger(ctx)

	return fm.db.Transaction(func(tx *gorm.DB) error {
		// Lock the ticket row for update
		ticket, err := fm.ticketRepo.GetTicketByModelAndRevisionForUpdate(ctx, tx, modelID, revisionID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) && state == types.RevisionStateAvailable {
				logger.Infof(
					"Failover: Ticket not found for available model %s revision %s, ignoring",
					modelID,
					revisionID,
				)
				return nil
			}
			return err
		}

		logger.Debugf("Failover: Checking ticket %s (Status: %s) for model %s revision %s (State: %s)",
			ticket.ID, ticket.Status, modelID, revisionID, state)

		// Condition 1: AVAILABLE / UNAVAILABLE -> CLOSE
		if state == types.RevisionStateAvailable || state == types.RevisionStateUnavailable {
			if !TicketStatus(ticket.Status).IsFinal() {
				// Update to CLOSE
				fields := map[string]interface{}{
					"status": TicketStatusClose.String(),
				}
				if err := fm.ticketRepo.UpdateTicketFields(ctx, tx, ticket.ID, fields); err != nil {
					return err
				}
				logger.Infof(
					"Failover: Closed ticket %s for model %s revision %s (state: %s)",
					ticket.ID,
					modelID,
					revisionID,
					state,
				)
			}
			return nil
		}

		// Condition 2: IMPORTED -> TO_BE_ACCEPTED
		//nolint:nestif // complex conditional logic is necessary for failover state handling
		if state == types.RevisionStateImported {
			if ticket.Status == TicketStatusProcessing.String() {
				// 检查是否可以更新，然后更新
				shouldUpdate, err := fm.shouldUpdateTicketToAccepted(ctx, tx, ticket.ID)
				if err != nil {
					return err
				}
				if shouldUpdate {
					if err := fm.updateTicketToBeAccepted(ctx, tx, ticket); err != nil {
						return err
					}
					logger.Infof(
						"Failover: Updated ticket %s to TO_BE_ACCEPTED for model %s revision %s",
						ticket.ID,
						modelID,
						revisionID,
					)
				}
			}
			return nil
		}

		// Condition 3: IMPORT_COMMITTING -> PROCESSING
		if state == types.RevisionStateImportCommitting {
			if !TicketStatus(ticket.Status).IsFinal() && ticket.Status != TicketStatusProcessing.String() {
				// Update to PROCESSING
				fields := map[string]interface{}{
					"status": TicketStatusProcessing.String(),
				}
				if err := fm.ticketRepo.UpdateTicketFields(ctx, tx, ticket.ID, fields); err != nil {
					return err
				}
				logger.Infof(
					"Failover: Updated ticket %s to PROCESSING for model %s revision %s (state: IMPORT_COMMITTING)",
					ticket.ID,
					modelID,
					revisionID,
				)
			}
			return nil
		}

		// Condition 4: IMPORTING -> PROCESSING
		if state == types.RevisionStateImporting {
			if !TicketStatus(ticket.Status).IsFinal() && ticket.Status != TicketStatusProcessing.String() {
				// Update to PROCESSING
				fields := map[string]interface{}{
					"status": TicketStatusProcessing.String(),
				}
				if err := fm.ticketRepo.UpdateTicketFields(ctx, tx, ticket.ID, fields); err != nil {
					return err
				}
				logger.Infof(
					"Failover: Updated ticket %s to PROCESSING for model %s revision %s",
					ticket.ID,
					modelID,
					revisionID,
				)
			}
			return nil
		}

		return nil
	})
}
