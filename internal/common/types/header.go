package types

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// name of http headers
const (
	HeaderRequestID      = "X-Request-ID"
	HeaderPlatformToken  = "Authorization"
	HeaderXForwardedFor  = "X-Forwarded-For"
	HeaderOrganizationID = "Organization-ID"
	HeaderProjectID      = "Project-ID"
)

// HeaderParam struct

// NewHeader creates header
func NewHeader(organization, project string, userID int64) *common.Header {
	return &common.Header{
		Trace: &common.Trace{Id: NewUUID().String()},
		User:  &common.User{Id: userID},
		Context: &common.Context{
			OrganizationId: organization,
			ProjectId:      project,
		},
	}
}

// FillHeader fill in nil fields
func FillHeader(header *common.Header) {
	if header.Context == nil {
		header.Context = &common.Context{}
	}
	if header.User == nil {
		header.User = &common.User{}
	}
	if header.Trace == nil {
		header.Trace = &common.Trace{}
	}
}

// ValidateHeader validates header
func ValidateHeader(header *common.Header, uid, username, org, proj bool) error {
	if header == nil {
		return errors.NewRPCError(codes.InvalidArguments, "header is required")
	}

	u := header.User
	if uid && (u == nil || u.Id <= 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.user.id is required")
	}
	if username && (u == nil || len(u.Username) == 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.user.username is required")
	}

	c := header.Context
	if org && (c == nil || len(c.OrganizationId) == 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.context.organization_id is required")
	}
	if proj && (c == nil || len(c.ProjectId) == 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.context.project_id is required")
	}
	return nil
}

// GetHeaderInfo get header info by pbcommon.Header and return
func GetHeaderInfo(in *common.Header) (userID int64, organization, projectID UUID, traceID string) {
	if len(in.GetContext().GetOrganizationId()) != 0 {
		organization = MustParseUUID(in.GetContext().GetOrganizationId())
	}
	if len(in.GetContext().GetProjectId()) != 0 {
		projectID = MustParseUUID(in.GetContext().GetProjectId())
	}
	userID = in.GetUser().GetId()
	//token info
	//trace info
	traceID, _ = GetTraceInfo(in)
	return userID, organization, projectID, traceID
}

// GetTraceInfo get Trace info by pbcommon.Header and return
func GetTraceInfo(in *common.Header) (traceID string, debug bool) {
	debug = false
	if in.Trace != nil {
		if len(in.GetTrace().GetId()) != 0 {
			traceID = in.GetTrace().GetId()
		}
		if in.GetTrace().GetDebug() {
			debug = true
		}
	}
	if len(traceID) == 0 {
		traceID = NewUUID().String()
	}
	return traceID, debug
}
