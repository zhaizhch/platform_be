package types

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// name of http headers
const (
	HeaderRequestID        = "X-Request-ID"
	HeaderPlatformToken    = "Authorization"
	HeaderXForwardedFor    = "X-Forwarded-For"
	HeaderOrganizationID   = "Organization-ID"
	HeaderProjectID        = "Project-ID"
	HeaderInManagementMode = "In-Management-Mode"
	// HeaderOriginalFileName is the name of http header for upload original file name
	HeaderOriginalFileName = "X-Original-File-Name"
	HeaderXFileName        = "X-File-Name"
	HeaderXFileSizeBytes   = "X-File-Size-Bytes"
	HeaderXOriginalURI     = "X-Original-URI"

	// HeaderLanguage local language
	HeaderLanguage = "Accept-Language"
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
	if username && (u == nil || u.Username == "") {
		return errors.NewRPCError(codes.InvalidArguments, "header.user.username is required")
	}

	c := header.Context
	if org && (c == nil || c.OrganizationId == "") {
		return errors.NewRPCError(codes.InvalidArguments, "header.context.organization_id is required")
	}
	if proj && (c == nil || c.ProjectId == "") {
		return errors.NewRPCError(codes.InvalidArguments, "header.context.project_id is required")
	}
	return nil
}

// GetHeaderInfo get header info by pbcommon.Header and return
func GetHeaderInfo(in *common.Header) (userID int64, organization, projectID UUID, traceID string) {
	// 检查Context是否为空，避免空指针解引用
	if in.GetContext() != nil {
		if in.GetContext().GetOrganizationId() != "" {
			organization = MustParseUUID(in.GetContext().GetOrganizationId())
		}
		if in.GetContext().GetProjectId() != "" {
			projectID = MustParseUUID(in.GetContext().GetProjectId())
		}
	}

	// 检查User是否为空，避免空指针解引用
	if in.GetUser() != nil {
		userID = in.GetUser().GetId()
	}

	// token info
	// trace info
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

// ExtractScopeTypeFromHeader 从header中提取组织和项目ID，并确定scopeType
func ExtractScopeTypeFromHeader(
	header *common.Header,
) (orgID, projID UUID, scopeType OwnerType) {
	scopeType = OwnerTypePlatform
	if header == nil || header.GetContext() == nil {
		return UUID{}, UUID{}, scopeType
	}

	orgID = MustParseUUIDContainEmptyStr(header.GetContext().OrganizationId)
	projID = MustParseUUIDContainEmptyStr(header.GetContext().ProjectId)
	if !orgID.IsEmpty() {
		scopeType = OwnerTypeOrganization
	}
	if !projID.IsEmpty() {
		scopeType = OwnerTypeProject
	}

	return orgID, projID, scopeType
}

// GetTraceInfo get Trace info by pbcommon.Header and return
func GetTraceInfo(in *common.Header) (traceID string, debug bool) {
	debug = false
	if in != nil && in.Trace != nil {
		if in.GetTrace().GetId() != "" {
			traceID = in.GetTrace().GetId()
		}
		if in.GetTrace().GetDebug() {
			debug = true
		}
	}
	if traceID == "" {
		traceID = NewUUID().String()
	}
	return traceID, debug
}

// UploadHeaderInfo 包含上传头文件的信息
type UploadHeaderInfo struct {
	OriginalFileName string
	FileName         string
	FileSize         int32
}

// ValidateHeaderOption 定义验证选项
type ValidateHeaderOption struct {
	RequireOriginalFileName bool // 是否必需原始文件名
	RequireFileName         bool // 是否必需文件名
	RequireFileSize         bool // 是否必需文件大小
}

// DefaultValidateHeaderOption 返回默认验证选项(全部必需)
func DefaultValidateHeaderOption() ValidateHeaderOption {
	return ValidateHeaderOption{
		RequireOriginalFileName: true,
		RequireFileName:         true,
		RequireFileSize:         true,
	}
}

// ValidateAndGetUploadHeader 验证上传头文件并提取信息
// 如果验证失败，返回错误信息；如果验证成功，返回提取的信息
// option 参数用于控制哪些字段是必需的
func ValidateAndGetUploadHeader(header *common.Header, option *ValidateHeaderOption) (*UploadHeaderInfo, error) {
	if header == nil || header.Upload == nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, "header or header.upload is required")
	}

	// 如果没有提供选项，使用默认选项
	if option == nil {
		defaultOption := DefaultValidateHeaderOption()
		option = &defaultOption
	}

	upload := header.Upload

	// 根据选项验证必需字段
	if option.RequireOriginalFileName && upload.XOriginalFileName == "" {
		return nil, errors.NewRPCError(codes.InvalidArguments, "header.upload.XOriginalFileName is required")
	}

	if option.RequireFileName && upload.XFileName == "" {
		return nil, errors.NewRPCError(codes.InvalidArguments, "header.upload.XFileName is required")
	}

	if option.RequireFileSize && upload.XFileSizeBytes == nil {
		return nil, errors.NewRPCError(codes.InvalidArguments, "header.upload.XFileSizeBytes is required")
	}

	// 提取信息并返回
	info := &UploadHeaderInfo{
		OriginalFileName: upload.GetXOriginalFileName(),
		FileName:         upload.GetXFileName(),
		FileSize:         upload.GetXFileSizeBytes(),
	}

	return info, nil
}
