package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type QueueInfo struct {
	QueueMeta        Queue
	OrganizationId   types.UUID
	OrganizationName string
	ProjectId        types.UUID
	ProjectName      string
}
