// Package quota for quota manager error message which expose to customer
package quota

import "github.com/nicksnyder/go-i18n/v2/i18n"

// ListQuotaPermission error message for user list quota
var ListQuotaPermission = i18n.Message{
	ID:    "quota.list.permission",
	Other: "user does not have permission to list quota",
}
