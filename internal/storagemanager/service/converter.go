package service

import (
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/storagemanager/dbmodel"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/storagemanager"
)

// requesterFromHeader extracts a short textual identifier of the caller
// purely for audit / logging purposes. It is best-effort and never rejects
// a request when the header is missing.
func requesterFromHeader(h *pbcommon.Header) string {
	if h == nil || h.GetUser() == nil {
		return ""
	}
	if h.GetUser().GetUsername() != "" {
		return h.GetUser().GetUsername()
	}
	if h.GetUser().GetId() != 0 {
		return strconv.FormatInt(h.GetUser().GetId(), 10)
	}
	return ""
}

// toPBOp converts a dbmodel.Op into the wire enum.
func toPBOp(op dbmodel.Op) pb.DirectoryTaskOp {
	switch op {
	case dbmodel.OpCreate:
		return pb.DirectoryTaskOp_DIRECTORY_TASK_OP_CREATE
	case dbmodel.OpDelete:
		return pb.DirectoryTaskOp_DIRECTORY_TASK_OP_DELETE
	default:
		return pb.DirectoryTaskOp_DIRECTORY_TASK_OP_UNSPECIFIED
	}
}

// toPBStatus converts a dbmodel.Status into the wire enum.
func toPBStatus(status dbmodel.Status) pb.DirectoryTaskStatus {
	switch status {
	case dbmodel.StatusPending:
		return pb.DirectoryTaskStatus_DIRECTORY_TASK_STATUS_PENDING
	case dbmodel.StatusProcessing:
		return pb.DirectoryTaskStatus_DIRECTORY_TASK_STATUS_PROCESSING
	case dbmodel.StatusSucceeded:
		return pb.DirectoryTaskStatus_DIRECTORY_TASK_STATUS_SUCCEEDED
	case dbmodel.StatusFailed:
		return pb.DirectoryTaskStatus_DIRECTORY_TASK_STATUS_FAILED
	case dbmodel.StatusCancelled:
		return pb.DirectoryTaskStatus_DIRECTORY_TASK_STATUS_CANCELLED
	default:
		return pb.DirectoryTaskStatus_DIRECTORY_TASK_STATUS_UNSPECIFIED
	}
}

// toPBResponse serialises a DB task row into the GetDirectoryTaskResponse.
func toPBResponse(t *dbmodel.StorageTask) *pb.GetDirectoryTaskResponse {
	out := &pb.GetDirectoryTaskResponse{
		TaskId:     t.ID.String(),
		Path:       t.Path,
		Op:         toPBOp(t.Op),
		Status:     toPBStatus(t.Status),
		RetryCount: t.RetryCount,
		MaxRetries: t.MaxRetries,
		LastError:  t.LastError,
		CreatedAt:  t.CreatedAt.Unix(),
		UpdatedAt:  t.UpdatedAt.Unix(),
	}
	if t.CompletedAt != nil {
		out.CompletedAt = t.CompletedAt.Unix()
	}
	return out
}
