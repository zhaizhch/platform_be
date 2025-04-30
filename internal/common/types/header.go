package types

import (
	"bjuci/internal/common/codes"
	"bjuci/internal/common/errors"
	"bjuci/proto/demo/common"
)

// name of http headers
const (
	HeaderRequestID     = "X-Request-ID"
	HeaderBjuciToken    = "BJUCI-Token"
	HeaderXForwardedFor = "X-Forwarded-For"
)

// HeaderParam struct

// NewHeader creates header
func NewHeader(projset, project string, userID int64) *common.Header {
	return &common.Header{
		Trace: &common.Trace{Id: NewUUID().String()},
		User:  &common.User{Id: userID},
		Context: &common.Context{
			ProjsetId: projset,
			ProjId:    project,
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
	CheckPset  bool
	CheckProj  bool
}

// ValidateHeader validates header
func ValidateHeader(header *common.Header, uid, ualias, pset, proj bool) error {
	return ValidateHeaderWithClusterZone(&HeaderValidator{Header: header, CheckUID: uid, CheckAlias: ualias, CheckPset: pset, CheckProj: proj})
}

// ValidateHeaderWithClusterZone validates header
func ValidateHeaderWithClusterZone(h *HeaderValidator) error {
	if h.Header == nil {
		return errors.NewRPCError(codes.InvalidArguments, "header is required")
	}

	u := h.Header.User
	if h.CheckUID && (u == nil || u.Id <= 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.user.id is required")
	}
	if h.CheckAlias && (u == nil || len(u.Alias) == 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.user.alias is required")
	}

	c := h.Header.Context
	if h.CheckPset && (c == nil || len(c.ProjsetId) == 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.context.projset_id is required")
	}
	if h.CheckProj && (c == nil || len(c.ProjId) == 0) {
		return errors.NewRPCError(codes.InvalidArguments, "header.context.proj_id is required")
	}
	return nil
}

// GetHeaderInfo get header info by pbcommon.Header and return
func GetHeaderInfo(in *common.Header) (userID int64, projsetID UUID, projID UUID) {
	if len(in.GetContext().GetProjsetId()) != 0 {
		projsetID = MustParseUUID(in.GetContext().GetProjsetId())
	}
	if len(in.GetContext().GetProjId()) != 0 {
		projID = MustParseUUID(in.GetContext().GetProjId())
	}
	userID = in.GetUser().GetId()
	//token info
	//trace info
	return userID, projsetID, projID
}
