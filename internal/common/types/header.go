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
	// name of http headers for upload
	HeaderOriginalFileName = "X-Original-File-Name"
	HeaderXFileName        = "X-File-Name"
	HeaderXFileSizeBytes   = "X-File-Size-Bytes"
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

// ExtractOrgAndProjectIDs extracts organization ID and project ID from request header context
// Returns UUIDs which will be empty if not provided in the header
// If provided in header, they must be valid UUIDs or an error is returned
func ExtractOrgAndProjectIDs(in *common.Header) (orgID, projectID UUID, err error) {
	// Handle case where context is nil
	if in.GetContext() == nil {
		return UUID{}, UUID{}, nil
	}

	// Extract organization ID from context
	if orgStr := in.GetContext().GetOrganizationId(); orgStr != "" {
		orgID, err = ParseUUID(orgStr)
		if err != nil {
			return UUID{}, UUID{}, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid organization ID format: %v",
				err)
		}
	}

	// Extract project ID from context
	if projectStr := in.GetContext().GetProjectId(); projectStr != "" {
		projectID, err = ParseUUID(projectStr)
		if err != nil {
			return UUID{}, UUID{}, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid project ID format: %v",
				err)
		}
	}

	return orgID, projectID, nil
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

// ValidateUploadHeader validates header for upload
func ValidateUploadHeader(header *common.Header) error {
	if header == nil {
		return errors.NewRPCError(codes.InvalidArguments, "header is required")
	}

	upload := header.Upload
	if upload == nil {
		return errors.NewRPCError(codes.InvalidArguments, "header.upload is required")
	}

	if upload.XOriginalFileName == "" {
		return errors.NewRPCError(codes.InvalidArguments, "header.upload.XOriginalFileName is required")
	}

	if upload.XFileName == "" {
		return errors.NewRPCError(codes.InvalidArguments, "header.upload.XFileName is required")
	}

	if upload.XFileSizeBytes == nil {
		return errors.NewRPCError(codes.InvalidArguments, "header.upload.XFileSizeBytes is required")
	}

	return nil
}

// GetUploadHeaderInfo get header info by pbcommon.Header and return
// It extracts the original file name, file name, and file size from the upload header
func GetUploadHeaderInfo(in *common.Header) (originalFileName string, fileName string, fileSize int64) {
	originalFileName = in.GetUpload().GetXOriginalFileName()
	fileName = in.GetUpload().GetXFileName()
	fileSize = in.GetUpload().GetXFileSizeBytes()
	return originalFileName, fileName, fileSize
}
