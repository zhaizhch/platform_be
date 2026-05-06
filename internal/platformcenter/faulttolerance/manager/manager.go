// Package manager contains fault tolerance domain logic used by the gRPC service layer.
package manager

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/grpcheader"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/model"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/repo"
	jmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
)

// Manager coordinates fault record persistence and jobmanager interactions.
type Manager struct {
	repo     repo.NodeFaultRepoInterface
	jmClient jmpb.JobManagerServiceClient
}

// NewManager constructs a Manager.
func NewManager(r repo.NodeFaultRepoInterface, jm jmpb.JobManagerServiceClient) *Manager {
	return &Manager{repo: r, jmClient: jm}
}

// ReportNodeFault 持久化一条新故障事件（调用方已保证上游去重）。
func (m *Manager) ReportNodeFault(
	ctx context.Context,
	nodeName string,
	faultType model.FaultType,
	faultLevel model.FaultLevel,
	alertTimestamp int64,
	detail string,
) (*model.NodeFaultRecord, error) {
	record := &model.NodeFaultRecord{
		BaseModel:      types.NewBaseModel(types.NewUUID()),
		NodeName:       nodeName,
		FaultType:      faultType,
		FaultLevel:     faultLevel,
		AlertTimestamp: alertTimestamp,
		DetailMessage:  detail,
		Status:         model.FaultRecordStatusPending,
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

// ListUnfinishedFaultRecords returns pending/failed records for the async engine.
func (m *Manager) ListUnfinishedFaultRecords(ctx context.Context, limit int) ([]model.NodeFaultRecord, error) {
	if limit <= 0 {
		limit = 200
	}
	records, _, err := m.repo.Query(ctx, &repo.QueryParams{
		Statuses: []model.FaultRecordStatus{
			model.FaultRecordStatusPending,
			model.FaultRecordStatusFailed,
		},
		OrderBy: repo.QueryOrderByCreatedAtAsc,
		Limit:   limit,
	})
	return records, err
}

// ProcessFaultRecord executes the fault tolerance remediation pipeline for one record id string.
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
		return fmt.Errorf("get record: %w", err)
	}
	if len(records) == 0 {
		return fmt.Errorf("get record: record %s not found", id.String())
	}
	record := &records[0]
	if record.Status == model.FaultRecordStatusSuccess {
		return nil
	}

	labelKey := model.FaultTypeToNodeLabel(record.FaultType)
	labelVal := model.FaultTypeToNodeLabelValue(record.FaultType)
	if labelKey == "" || labelVal == "" {
		_, _ = m.repo.UpdateByID(ctx, record.ID, map[string]interface{}{
			"status":    model.FaultRecordStatusFailed,
			"error_msg": "unsupported fault_type for node labeling",
		}, nil)
		return nil
	}

	if _, err := m.jmClient.LabelNodeUnavailable(ctx, &jmpb.LabelNodeUnavailableRequest{
		Header:     grpcheader.InternalRequestHeader(true),
		NodeName:   record.NodeName,
		LabelKey:   labelKey,
		LabelValue: labelVal,
	}); err != nil {
		_, _ = m.repo.UpdateByID(ctx, record.ID, map[string]interface{}{
			"status":    model.FaultRecordStatusFailed,
			"error_msg": fmt.Sprintf("label node failed: %v", err),
		}, nil)
		return fmt.Errorf("label node: %w", err)
	}

	onlyGPU := model.FaultTypeOnlyGPU(record.FaultType)
	podResp, err := m.jmClient.ListFaultTolerancePodsOnNode(ctx, &jmpb.ListFaultTolerancePodsOnNodeRequest{
		Header:   grpcheader.InternalRequestHeader(true),
		NodeName: record.NodeName,
		OnlyGpu:  onlyGPU,
	})
	if err != nil {
		_, _ = m.repo.UpdateByID(ctx, record.ID, map[string]interface{}{
			"status":    model.FaultRecordStatusFailed,
			"error_msg": fmt.Sprintf("list pods failed: %v", err),
		}, nil)
		return fmt.Errorf("list pods: %w", err)
	}

	targets := make(model.AffectedTargets, 0, len(podResp.GetPods()))
	for _, p := range podResp.GetPods() {
		jobID := podLabel(p.GetLabels(), types.JobIDLabel)
		targets = append(targets, model.AffectedTargetItem{
			Namespace:    p.GetNamespace(),
			PodName:      p.GetName(),
			WorkloadType: podLabel(p.GetLabels(), types.JobTypeLabel),
			JobID:        jobID,
		})
	}
	_, _ = m.repo.UpdateByID(ctx, record.ID, map[string]interface{}{
		"affected_targets": targets,
	}, nil)

	for _, p := range podResp.GetPods() {
		if _, err := m.jmClient.ForceDeletePod(ctx, &jmpb.ForceDeletePodRequest{
			Header:             grpcheader.InternalRequestHeader(true),
			Namespace:          p.GetNamespace(),
			PodName:            p.GetName(),
			GracePeriodSeconds: 0,
		}); err != nil {
			_, _ = m.repo.UpdateByID(ctx, record.ID, map[string]interface{}{
				"status":    model.FaultRecordStatusFailed,
				"error_msg": fmt.Sprintf("force delete pod %s/%s failed: %v", p.GetNamespace(), p.GetName(), err),
			}, nil)
			return fmt.Errorf("force delete pod %s/%s: %w", p.GetNamespace(), p.GetName(), err)
		}
	}

	if _, err := m.repo.UpdateByID(ctx, record.ID, map[string]interface{}{
		"status":    model.FaultRecordStatusSuccess,
		"error_msg": "",
	}, nil); err != nil {
		return fmt.Errorf("update status success: %w", err)
	}
	return nil
}

func podLabel(labels map[string]string, key string) string {
	if labels == nil || key == "" {
		return ""
	}
	return labels[key]
}
