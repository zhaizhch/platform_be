package manager

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/model"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/faulttolerance"
)

// BuildListParams maps list RPC request to repo query params.
func BuildListParams(req *pb.ListNodeFaultRecordsRequest) (*repo.QueryParams, error) {
	params := &repo.QueryParams{WithTotal: true}

	params.NodeName = req.GetNodeName()

	if req.FaultType != nil {
		v := ProtoFaultTypeToModel(*req.FaultType)
		params.FaultType = &v
	}
	if req.FaultLevel != nil {
		v := ProtoFaultLevelToModel(*req.FaultLevel)
		params.FaultLevel = &v
	}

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

// ModelRecordToProto maps a domain record to proto list item.
func ModelRecordToProto(r *model.NodeFaultRecord) *pb.NodeFaultRecordItem {
	return &pb.NodeFaultRecordItem{
		Id:             r.ID.String(),
		NodeName:       r.NodeName,
		FaultType:      ModelFaultTypeToProto(r.FaultType),
		FaultLevel:     ModelFaultLevelToProto(r.FaultLevel),
		AlertTimestamp: r.AlertTimestamp,
		DetailMessage:  r.DetailMessage,
		Status:         ModelStatusToProto(r.Status),
		ErrorMsg:       r.ErrorMsg,
		CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// ProtoFaultTypeToModel converts proto fault type to domain enum.
func ProtoFaultTypeToModel(v pb.FaultType) model.FaultType {
	switch v {
	case pb.FaultType_GPU_XID_ERROR:
		return model.FaultTypeGPUXIDError
	case pb.FaultType_GPU_ECC_ERROR:
		return model.FaultTypeGPUECCError
	case pb.FaultType_NODE_DOWN:
		return model.FaultTypeNodeDown
	default:
		return model.FaultTypeUnspecified
	}
}

// ModelFaultTypeToProto converts domain fault type to proto enum.
func ModelFaultTypeToProto(v model.FaultType) pb.FaultType {
	switch v {
	case model.FaultTypeGPUXIDError:
		return pb.FaultType_GPU_XID_ERROR
	case model.FaultTypeGPUECCError:
		return pb.FaultType_GPU_ECC_ERROR
	case model.FaultTypeNodeDown:
		return pb.FaultType_NODE_DOWN
	default:
		return pb.FaultType_FAULT_TYPE_UNSPECIFIED
	}
}

// ProtoFaultLevelToModel converts proto fault level to domain enum.
func ProtoFaultLevelToModel(v pb.FaultLevel) model.FaultLevel {
	switch v {
	case pb.FaultLevel_FAULT_LEVEL_WARNING:
		return model.FaultLevelWarning
	case pb.FaultLevel_FAULT_LEVEL_FATAL:
		return model.FaultLevelFatal
	default:
		return model.FaultLevelUnspecified
	}
}

// ModelFaultLevelToProto converts domain fault level to proto enum.
func ModelFaultLevelToProto(v model.FaultLevel) pb.FaultLevel {
	switch v {
	case model.FaultLevelWarning:
		return pb.FaultLevel_FAULT_LEVEL_WARNING
	case model.FaultLevelFatal:
		return pb.FaultLevel_FAULT_LEVEL_FATAL
	default:
		return pb.FaultLevel_FAULT_LEVEL_UNSPECIFIED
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
	default:
		return pb.FaultRecordStatus_FAULT_RECORD_STATUS_UNSPECIFIED
	}
}
