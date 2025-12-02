// Package projectmgr for project manager error message which expose to customer
package projectmgr

import "github.com/nicksnyder/go-i18n/v2/i18n"

// ProjectStatusInactive error message
var ProjectStatusInactive = i18n.Message{
	ID:    "project.status.inactive",
	Other: "failed to create queue because the project {{.id}} (or any of its ancestors) is inactive",
}
