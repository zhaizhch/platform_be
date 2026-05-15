package manager

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/model"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/faulttolerance"
)

// ProtoActionStatusToModel maps fault tolerance action status from proto to model.
func ProtoActionStatusToModel(v pb.FaultToleranceActionStatus) model.FaultToleranceActionStatus {
	switch v {
	case pb.FaultToleranceActionStatus_FAULT_TOLERANCE_ACTION_STATUS_PROCESSING:
		return model.FaultToleranceActionStatusProcessing
	case pb.FaultToleranceActionStatus_FAULT_TOLERANCE_ACTION_STATUS_COMPLETED:
		return model.FaultToleranceActionStatusCompleted
	default:
		return ""
	}
}

// ModelActionStatusToProto maps fault tolerance action status from model to proto.
func ModelActionStatusToProto(v model.FaultToleranceActionStatus) pb.FaultToleranceActionStatus {
	switch v {
	case model.FaultToleranceActionStatusProcessing:
		return pb.FaultToleranceActionStatus_FAULT_TOLERANCE_ACTION_STATUS_PROCESSING
	case model.FaultToleranceActionStatusCompleted:
		return pb.FaultToleranceActionStatus_FAULT_TOLERANCE_ACTION_STATUS_COMPLETED
	default:
		return pb.FaultToleranceActionStatus_FAULT_TOLERANCE_ACTION_STATUS_UNSPECIFIED
	}
}

// BuildListJobActionsParams maps ListJobFaultToleranceActions RPC request to repo query params.
func BuildListJobActionsParams(
	req *pb.ListJobFaultToleranceActionsRequest,
) (*repo.FaultToleranceActionQueryParams, error) {
	params := &repo.FaultToleranceActionQueryParams{
		WithTotal:               true,
		WithFaultRecordSnapshot: true,
	}
	params.JobID = req.GetJobId()
	params.NodeName = req.GetNodeName()

	for _, st := range req.GetStatus() {
		params.Statuses = append(params.Statuses, ProtoActionStatusToModel(st))
	}

	params.FaultType = req.FaultType
	params.FaultLevel = req.FaultLevel

	if v := req.GetAlertTimestampStart(); v != 0 {
		params.AlertTimestampStart = v
	}
	if v := req.GetAlertTimestampEnd(); v != 0 {
		params.AlertTimestampEnd = v
	}
	if p := req.GetPaging(); p != nil {
		params.Page = p.GetPage()
		params.PageSize = p.GetPageSize()
	}
	return params, nil
}

// ModelActionToProto converts a fault tolerance action model to a proto list item.
func ModelActionToProto(a *model.FaultToleranceAction) *pb.JobFaultToleranceActionItem {
	if a == nil {
		return nil
	}
	return &pb.JobFaultToleranceActionItem{
		Id:               a.ID.String(),
		RecordId:         a.RecordID.String(),
		JobId:            a.JobID,
		WorkloadType:     a.WorkloadType,
		NodeName:         a.NodeName,
		PodName:          a.PodName,
		Status:           ModelActionStatusToProto(a.Status),
		ErrorMsg:         a.ErrorMsg,
		CreatedAt:        a.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:        a.UpdatedAt.UTC().Format(time.RFC3339),
		FaultType:        a.RecordFaultType,
		FaultLevel:       a.RecordFaultLevel,
		DetailMessage:    a.RecordDetailMessage,
		RemediationScope: ModelRemediationScopeToProto(a.RecordRemediationScope),
		AlertTimestamp:   a.RecordAlertTimestamp,
	}
}

// BuildListParams maps list RPC request to repo query params.
func BuildListParams(req *pb.ListNodeFaultRecordsRequest) (*repo.QueryParams, error) {
	params := &repo.QueryParams{WithTotal: true}

	params.NodeName = req.GetNodeName()

	params.FaultType = req.FaultType
	params.FaultLevel = req.FaultLevel

	for _, st := range req.GetStatus() {
		params.Statuses = append(params.Statuses, ProtoStatusToModel(st))
	}

	if raw := req.GetCreatedAtStart(); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return params, commonerrors.NewRPCErrorf(codes.InvalidArguments,
				"invalid created_at_start (RFC3339): %v", err)
		}
		params.CreatedAtStart = t
	}
	if raw := req.GetCreatedAtEnd(); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return params, commonerrors.NewRPCErrorf(codes.InvalidArguments,
				"invalid created_at_end (RFC3339): %v", err)
		}
		params.CreatedAtEnd = t
	}

	if p := req.GetPaging(); p != nil {
		params.Page = p.GetPage()
		params.PageSize = p.GetPageSize()
	}
	return params, nil
}

// ProtoRemediationScopeToModel maps proto enum to DB / model string.
func ProtoRemediationScopeToModel(v pb.FaultRemediationScope) string {
	switch v {
	case pb.FaultRemediationScope_FAULT_REMEDIATION_SCOPE_GPU_ONLY:
		return model.RemediationScopeGPUOnly
	case pb.FaultRemediationScope_FAULT_REMEDIATION_SCOPE_NODE_WIDE:
		return model.RemediationScopeNodeWide
	default:
		return ""
	}
}

// ModelRemediationScopeToProto maps stored string to proto enum.
func ModelRemediationScopeToProto(s string) pb.FaultRemediationScope {
	switch s {
	case model.RemediationScopeGPUOnly:
		return pb.FaultRemediationScope_FAULT_REMEDIATION_SCOPE_GPU_ONLY
	case model.RemediationScopeNodeWide:
		return pb.FaultRemediationScope_FAULT_REMEDIATION_SCOPE_NODE_WIDE
	default:
		return pb.FaultRemediationScope_FAULT_REMEDIATION_SCOPE_UNSPECIFIED
	}
}

// ModelRecordToProto maps a domain record to proto list item.
func ModelRecordToProto(r *model.NodeFaultRecord) *pb.NodeFaultRecordItem {
	return &pb.NodeFaultRecordItem{
		Id:               r.ID.String(),
		NodeName:         r.NodeName,
		FaultType:        r.FaultType,
		FaultLevel:       r.FaultLevel,
		AlertTimestamp:   r.AlertTimestamp,
		DetailMessage:    r.DetailMessage,
		Status:           ModelStatusToProto(r.Status),
		ErrorMsg:         r.ErrorMsg,
		CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:        r.UpdatedAt.UTC().Format(time.RFC3339),
		RemediationScope: ModelRemediationScopeToProto(r.RemediationScope),
	}
}

// ProtoStatusToModel converts proto fault record status to domain enum.
func ProtoStatusToModel(v pb.FaultRecordStatus) model.FaultRecordStatus {
	switch v {
	case pb.FaultRecordStatus_FAULT_RECORD_STATUS_PENDING:
		return model.FaultRecordStatusPending
	case pb.FaultRecordStatus_FAULT_RECORD_STATUS_SUCCESS:
		return model.FaultRecordStatusSuccess
	case pb.FaultRecordStatus_FAULT_RECORD_STATUS_FAILED:
		return model.FaultRecordStatusFailed
	case pb.FaultRecordStatus_FAULT_RECORD_STATUS_PROCESSING:
		return model.FaultRecordStatusProcessing
	default:
		return ""
	}
}

// ModelStatusToProto converts domain fault record status to proto enum.
func ModelStatusToProto(v model.FaultRecordStatus) pb.FaultRecordStatus {
	switch v {
	case model.FaultRecordStatusPending:
		return pb.FaultRecordStatus_FAULT_RECORD_STATUS_PENDING
	case model.FaultRecordStatusSuccess:
		return pb.FaultRecordStatus_FAULT_RECORD_STATUS_SUCCESS
	case model.FaultRecordStatusFailed:
		return pb.FaultRecordStatus_FAULT_RECORD_STATUS_FAILED
	case model.FaultRecordStatusProcessing:
		return pb.FaultRecordStatus_FAULT_RECORD_STATUS_PROCESSING
	default:
		return pb.FaultRecordStatus_FAULT_RECORD_STATUS_UNSPECIFIED
	}
}
