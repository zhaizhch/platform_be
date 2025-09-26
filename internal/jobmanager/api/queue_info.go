package api

// QueueInfo 队列信息
type QueueInfo struct {
	// ID 唯一标识
	ID string
	// QuotaID 配额ID
	QuotaID string
	// 所属项目ID
	ProjectID string
	// 所属组织ID
	OrganizationID string
}
