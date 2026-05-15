// Package manager contains fault tolerance domain logic used by the gRPC service layer.
package manager

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/grpcheader"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/model"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/repo"
	jmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
)

// staleFaultProcessingRecordAge 依据 updated_at 判断 PROCESSING 是否僵死（worker 每次写 error_msg 会刷新 updated_at）。
const staleFaultProcessingRecordAge = 30 * time.Minute

// Manager coordinates fault record persistence and jobmanager interactions.
type Manager struct {
	repo       repo.NodeFaultRepoInterface
	actionRepo repo.FaultToleranceActionRepoInterface
	jmClient   jmpb.JobManagerServiceClient
}

// NewManager constructs a Manager.
func NewManager(
	r repo.NodeFaultRepoInterface,
	ar repo.FaultToleranceActionRepoInterface,
	jm jmpb.JobManagerServiceClient,
) *Manager {
	return &Manager{repo: r, actionRepo: ar, jmClient: jm}
}

// ReportNodeFault 持久化一条新故障事件（调用方已保证上游去重）。
func (m *Manager) ReportNodeFault(
	ctx context.Context,
	nodeName string,
	faultType string,
	faultLevel string,
	remediationScope string,
	alertTimestamp int64,
	detail string,
) (*model.NodeFaultRecord, error) {
	record := &model.NodeFaultRecord{
		BaseModel:        types.NewBaseModel(types.NewUUID()),
		NodeName:         nodeName,
		FaultType:        faultType,
		FaultLevel:       faultLevel,
		RemediationScope: remediationScope,
		AlertTimestamp:   alertTimestamp,
		DetailMessage:    detail,
		Status:           model.FaultRecordStatusPending,
	}
	if err := m.repo.CreateRecord(ctx, record); err != nil {
		return nil, err
	}
	return record, nil
}

// ListNodeFaultRecords loads fault records for list RPC.
func (m *Manager) ListNodeFaultRecords(
	ctx context.Context,
	params *repo.QueryParams,
) ([]model.NodeFaultRecord, int64, error) {
	return m.repo.Query(ctx, params)
}

// ListJobFaultToleranceActions returns fault tolerance actions for a job with filters and paging.
func (m *Manager) ListJobFaultToleranceActions(
	ctx context.Context,
	params *repo.FaultToleranceActionQueryParams,
) ([]model.FaultToleranceAction, int64, error) {
	return m.actionRepo.List(ctx, params)
}

// ClaimFaultRecordsForEngine reclaims stuck PROCESSING rows then SKIP LOCKED-claims PENDING into PROCESSING for the async engine.
func (m *Manager) ClaimFaultRecordsForEngine(ctx context.Context, limit int) ([]model.NodeFaultRecord, error) {
	if limit <= 0 {
		limit = 200
	}
	staleBefore := time.Now().Add(-staleFaultProcessingRecordAge)
	if err := m.repo.ReclaimStaleProcessingFaultRecords(ctx, limit, staleBefore); err != nil {
		return nil, err
	}
	return m.repo.ClaimPendingFaultRecordsForProcessing(ctx, limit)
}

// MarkFaultRecordTerminalFailure marks a record FAILED after the engine gives up on a non-retryable error.
func (m *Manager) MarkFaultRecordTerminalFailure(ctx context.Context, recordID string, errMsg string) error {
	id, err := types.ParseUUID(recordID)
	if err != nil {
		return fmt.Errorf("invalid record id %q: %w", recordID, err)
	}
	_, err = m.repo.UpdateByID(ctx, id, map[string]interface{}{
		"status":                model.FaultRecordStatusFailed,
		"error_msg":             errMsg,
		"processing_claimed_at": nil,
	}, nil)
	return err
}

func (m *Manager) persistRecordRetryHint(ctx context.Context, id types.UUID, msg string) error {
	_, err := m.repo.UpdateByID(ctx, id, map[string]interface{}{
		"error_msg": msg,
	}, nil)
	if err != nil {
		return WrapRetryable(fmt.Errorf("persist record retry hint: %w", err))
	}
	return nil
}

// ProcessFaultRecord executes the fault tolerance remediation pipeline for one record id string.
//
// 流水线包含 JobManager / K8s 调用，不能与数据库长事务绑定；此处按顺序提交多次 INSERT/UPDATE。
// JobManager 的 gRPC 错误一律按可重试处理（记录保持 PROCESSING，写 error_msg 提示），由引擎限速重试。
func (m *Manager) ProcessFaultRecord(ctx context.Context, recordID string) error {
	id, err := types.ParseUUID(recordID)
	if err != nil {
		return fmt.Errorf("invalid record id %q: %w", recordID, err)
	}

	records, _, err := m.repo.Query(ctx, &repo.QueryParams{
		ID:    &id,
		Limit: 1,
	})
	if err != nil {
		return WrapRetryable(fmt.Errorf("get record: %w", err))
	}
	if len(records) == 0 {
		return fmt.Errorf("get record: record %s not found", id.String())
	}
	record := &records[0]

	onlyGPU := model.RemediationScopeTargetsGPUOnly(record.RemediationScope)
	podResp, err := m.jmClient.ListFaultTolerancePodsOnNode(ctx, &jmpb.ListFaultTolerancePodsOnNodeRequest{
		Header:   grpcheader.InternalRequestHeader(true),
		NodeName: record.NodeName,
		OnlyGpu:  onlyGPU,
	})
	if err != nil {
		msg := fmt.Sprintf("list pods on node %q failed: %v", record.NodeName, err)
		if err2 := m.persistRecordRetryHint(ctx, record.ID, msg); err2 != nil {
			return err2
		}
		return WrapRetryable(fmt.Errorf("list pods: %w", err))
	}

	podListDB, err := m.actionRepo.ListByRecordID(ctx, record.ID)
	if err != nil {
		return WrapRetryable(fmt.Errorf("list fault tolerance actions for record: %w", err))
	}

	jmPodNames := make(map[string]struct{}, len(podResp.GetPods()))
	for _, p := range podResp.GetPods() {
		if name := p.GetName(); name != "" {
			jmPodNames[name] = struct{}{}
		}
	}

	// DB 中有、JM 当前节点列表中已无：认为 Pod 已不在节点上，将仍处 PROCESSING 的动作标为终态（成功收口，无需再删）。
	for i := range podListDB {
		a := &podListDB[i]
		if a.Status != model.FaultToleranceActionStatusProcessing {
			continue
		}
		if _, stillOnNode := jmPodNames[a.PodName]; stillOnNode {
			continue
		}
		if _, err := m.actionRepo.UpdateByID(ctx, a.ID, map[string]interface{}{
			"status":    model.FaultToleranceActionStatusCompleted,
			"error_msg": "",
		}); err != nil {
			return WrapRetryable(fmt.Errorf("mark action terminal (pod %q absent from JM list): %w", a.PodName, err))
		}
		a.Status = model.FaultToleranceActionStatusCompleted
	}

	// podListDB 已按 created_at 升序；同一 pod 取最后一次出现即为「最新」动作，与 FindLatestByRecordAndPod 一致。
	latestByPod := make(map[string]*model.FaultToleranceAction, len(podListDB))
	for i := range podListDB {
		a := &podListDB[i]
		latestByPod[a.PodName] = a
	}

	for _, p := range podResp.GetPods() {
		jobID := podLabel(p.GetLabels(), types.JobIDLabel)
		ns, podName := p.GetNamespace(), p.GetName()
		if podName == "" {
			continue
		}

		existing := latestByPod[podName]

		var act *model.FaultToleranceAction
		if existing == nil {
			act = &model.FaultToleranceAction{
				BaseModel:    types.NewBaseModel(types.NewUUID()),
				RecordID:     record.ID,
				JobID:        jobID,
				WorkloadType: podLabel(p.GetLabels(), types.JobTypeLabel),
				NodeName:     record.NodeName,
				PodName:      podName,
				Status:       model.FaultToleranceActionStatusProcessing,
			}
			if err := m.actionRepo.Create(ctx, act); err != nil {
				return WrapRetryable(fmt.Errorf("create fault tolerance action for pod %s/%s: %w", ns, podName, err))
			}
			latestByPod[podName] = act
		} else {
			act = existing
		}

		if _, err := m.jmClient.ForceDeletePod(ctx, &jmpb.ForceDeletePodRequest{
			Header:             grpcheader.InternalRequestHeader(true),
			Namespace:          ns,
			PodName:            podName,
			GracePeriodSeconds: 0,
		}); err != nil {
			actMsg := fmt.Sprintf("force delete pod %s/%s failed: %v", ns, podName, err)
			if _, upErr := m.actionRepo.UpdateByID(ctx, act.ID, map[string]interface{}{
				"error_msg": actMsg,
			}); upErr != nil {
				return WrapRetryable(fmt.Errorf("mark action failed after force-delete error: %w", upErr))
			}

			recMsg := fmt.Sprintf("force delete pod %s/%s failed: %v", ns, podName, err)
			if err2 := m.persistRecordRetryHint(ctx, record.ID, recMsg); err2 != nil {
				return err2
			}
			return WrapRetryable(fmt.Errorf("force delete pod %s/%s: %w", ns, podName, err))
		}

		if _, err := m.actionRepo.UpdateByID(ctx, act.ID, map[string]interface{}{
			"status":    model.FaultToleranceActionStatusCompleted,
			"error_msg": "",
		}); err != nil {
			return WrapRetryable(fmt.Errorf("mark action success for pod %s/%s: %w", ns, podName, err))
		}
	}

	if _, err := m.repo.UpdateByID(ctx, record.ID, map[string]interface{}{
		"status":                model.FaultRecordStatusSuccess,
		"error_msg":             "",
		"processing_claimed_at": nil,
	}, nil); err != nil {
		return WrapRetryable(fmt.Errorf("update record success: %w", err))
	}
	return nil
}

func podLabel(labels map[string]string, key string) string {
	if labels == nil || key == "" {
		return ""
	}
	return labels[key]
}
