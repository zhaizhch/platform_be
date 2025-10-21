// Package computingquotacache computing quota related cache
package computingquotacache

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// Cache computing quota cache interface
type Cache interface {
	// Initialize DB
	Initialize(db *gorm.DB, accessor dbmodel.QuotaAccessor)

	// PutJobQuota puts a job's quota request into the cache.
	PutJobQuota(job *pbcommon.JobQuotaRequestDetail) (err error)
	// UpdateTotalQuotaOfQueue updates the total quota of a queue. used for create queue and update queue.
	UpdateTotalQuotaOfQueue(quotaID types.QuotaID, resource api.PriorityComputingQuotaMap)
	// DeleteQuotaByID deletes the total quota and used quota of a queue by its quota ID. used for delete queue.
	DeleteQuotaByID(quotaID types.QuotaID)
	// SetActiveConsumers sets the active consumers for each quotaID. used for failover.
	SetActiveConsumers(consumers map[types.QuotaID]map[types.JobID]*ConsumerInfo)
	// ClearActiveConsumers clears all active consumers. used for failover.
	ClearActiveConsumers()
	// PreCheck if the job's quota is validated
	PreCheck(consumer *ConsumerInfo) (pass bool, err error)

	// GetUsedQuota returns the used quota of all queues.
	GetUsedQuota() api.QPComputingQuotaMap
	// GetTotalQuota returns the total quota of all queues.
	GetTotalQuota() api.QPComputingQuotaMap
	// GetActiveConsumers returns the active consumer by a specific consumer id.
	GetActiveConsumers(quotaID, jobID types.UUID) (consumer *ConsumerInfo, exist bool)
	// GetPhysicalMachine returns the physical machine details by machineModel.
	GetPhysicalMachine(machineModel string) (*api.PhysicalMachine, error)
	// GetQuotaIDByEntityID return the quotaID by entityID.
	GetQuotaIDByEntityID(entityID string) (string, error)
	// GetQuotaPackageByMachineModel return quota package details by machineModel
	GetQuotaPackageByMachineModel(machineModel string) (*api.QuotaPackage, error)

	// GetQuotaRootNode returns the root node of the quota tree.
	GetQuotaRootNode() *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID]
	// SetQuotaRootNode sets the root node of the quota tree.
	SetQuotaRootNode(node *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID])
}
