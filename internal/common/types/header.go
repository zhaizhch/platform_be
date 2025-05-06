package types

import (
	"bjuci/internal/common/codes"
	"bjuci/internal/common/errors"
	"bjuci/proto/demo/common"
)

// name of http headers
const (
	HeaderRequestID      = "X-Request-ID"
	HeaderBjuciToken     = "BJUCI-Token"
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

// HeaderValidator check header
type HeaderValidator struct {
	*common.Header
	CheckUID   bool
	CheckAlias bool
	CheckOrg   bool
	CheckProj  bool
}

// ValidateHeader validates header
func ValidateHeader(header *common.Header, uid, ualias, org, proj bool) error {
	if header == nil {
		return errors.NewRPCError(codes.InvalidArguments, "header is required")
	}

	u := header.User
	if uid && (u == nil || u.Id <= 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.user.id is required")
	}
	if ualias && (u == nil || len(u.Alias) == 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.user.alias is required")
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
func GetHeaderInfo(in *common.Header) (userID int64, organization UUID, projectID UUID) {
	if len(in.GetContext().GetOrganizationId()) != 0 {
		organization = MustParseUUID(in.GetContext().GetOrganizationId())
	}
	if len(in.GetContext().GetProjectId()) != 0 {
		projectID = MustParseUUID(in.GetContext().GetProjectId())
	}
	userID = in.GetUser().GetId()
	//token info
	//trace info
	return userID, organization, projectID
}
