package service

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	authz "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// PermissionChecker defines the interface for checking permissions
type PermissionChecker interface {
	IsAllowed(ctx context.Context, h *pbcommon.Header) bool
}

// DefaultPermissionChecker implements the default permission checking logic
type DefaultPermissionChecker struct {
	db *gorm.DB
}

// IsAllowed implements the PermissionChecker interface
func (d *DefaultPermissionChecker) IsAllowed(ctx context.Context, h *pbcommon.Header) bool {
	if h.GetUser() == nil {
		return false
	}

	logger := trace.GetLogger(ctx)
	permissions := make([]authz.VerifyPermissionItem, 0)
	permissions = append(permissions, authz.VerifyPermissionItem{
		OrgUnit:       apipm.OrgUnit{Type: types.PlatformLevel, ID: commonapi.GetPlatformID()},
		PermissionIDs: []int64{commonapi.PermissionIDMap[commonapi.PermissionManageRuntime]},
	})

	hasPermission, _, err := authz.VerifyPermissions(d.db, h.GetUser().Id, permissions, true, false)
	if hasPermission {
		return true
	}

	logger.Errorf("permission denied for user %d, error: %v", h.GetUser().Id, err)
	return false
}
