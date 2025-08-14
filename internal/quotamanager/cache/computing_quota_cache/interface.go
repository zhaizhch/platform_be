package computing_quota_cache

import (
	"gorm.io/gorm"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/quotamanager"
)

type Cache interface {
	// Initialize DB
	Initialize(db *gorm.DB, accessor dbmodel.QuotaAccessor)

	// PutJobQuota puts a job's quota request into the cache.
	PutJobQuota(job *pb.JobQuotaRequestDetail) (err error)
	// UpdateTotalQuotaOfQueue updates the total quota of a queue. used for create queue and update queue.
	UpdateTotalQuotaOfQueue(quotaID types.QuotaID, resource api.PriorityComputingQuotaMap)
	// DeleteTotalQuotaByID deletes the total quota of a queue by its ID. used for delete queue.
	DeleteTotalQuotaByID(quotaID types.QuotaID)
	// SetActiveConsumers sets the active consumers for each quotaID. used for failover.
	SetActiveConsumers(consumers map[types.QuotaID]map[types.JobID]*ConsumerInfo)
	// ClearActiveConsumers clears all active consumers. used for failover.
	ClearActiveConsumers()

	// GetUsedQuota returns the used quota of all queues.
	GetUsedQuota() api.QPComputingQuotaMap
	// GetTotalQuota returns the total quota of all queues.
	GetTotalQuota() api.QPComputingQuotaMap
}
