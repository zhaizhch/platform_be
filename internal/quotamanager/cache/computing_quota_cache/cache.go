// Package computingquotacache computing quota related cache
package computingquotacache

import (
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	cmap "github.com/orcaman/concurrent-map/v2"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var _ Cache = (*ComputingQuotaCache)(nil)

var (
	instance Cache
	once     sync.Once
)

func init() {
	once.Do(func() {
		instance = newCache()
	})
}

// ComputingQuotaCache is a Cache for computing quota management.
type ComputingQuotaCache struct { //nolint // embed sync.RWMutes
	sync.RWMutex // read-write lock

	db       *gorm.DB              // gorm db
	accessor dbmodel.QuotaAccessor // db accessor

	// map[quotaID]map[priority]map[machineModel]QuotaComputingDetail
	totalQuota api.QPComputingQuotaMap // the quota of each queue
	usedQuota  api.QPComputingQuotaMap // the used quota of each queue

	// quotaID  => JobInfo
	// 每个队列中active的job数量map[队列的quotaID]map[JobID]ConsumerInfo
	activeJobs map[types.QuotaID]map[types.JobID]*ConsumerInfo

	physicalMachine      cmap.ConcurrentMap[string, *api.PhysicalMachine] // physical machine cache
	entityIDToQuotaIDMap cmap.ConcurrentMap[string, string]               // key is entityID, value is quotaID
	quotaPackageMap      cmap.ConcurrentMap[string, *api.QuotaPackage]    // machine model package cache

	quotaNodeTree *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID] // quota tree root node
}

// newCache creates a new instance of ComputingQuotaCache.
func newCache() Cache {
	qc := &ComputingQuotaCache{}
	qc.initialData()
	return qc
}

// InitForUT initialize Cache data for unit test
func (qc *ComputingQuotaCache) InitForUT() {
	qc.initialData()
}

// initialData initialize Cache data
func (qc *ComputingQuotaCache) initialData() {
	qc.totalQuota = make(api.QPComputingQuotaMap)
	qc.usedQuota = make(api.QPComputingQuotaMap)
	qc.activeJobs = make(map[types.QuotaID]map[types.JobID]*ConsumerInfo)
	qc.physicalMachine = cmap.New[*api.PhysicalMachine]()
	qc.entityIDToQuotaIDMap = cmap.New[string]()
	qc.quotaPackageMap = cmap.New[*api.QuotaPackage]()
}

// GetInstance returns the singleton instance of ComputingQuotaCache.
func GetInstance() Cache {
	return instance
}

// Initialize initialize db and accessor
func (qc *ComputingQuotaCache) Initialize(db *gorm.DB, accessor dbmodel.QuotaAccessor) {
	qc.db = db
	qc.accessor = accessor
}

// setTotalQuota set one queue's totalQuota by quotaID
func (qc *ComputingQuotaCache) setTotalQuota(quotaID types.QuotaID, resources api.PriorityComputingQuotaMap) {
	qc.totalQuota[quotaID] = resources
}

// GetTotalQuota get deep copied of c.totalQuota
func (qc *ComputingQuotaCache) GetTotalQuota() api.QPComputingQuotaMap {
	qc.RLock()
	defer qc.RUnlock()
	return qc.totalQuota.DeepCopy()
}

// UpdateTotalQuotaOfQueue update one queue's totalQuota by quotaID
func (qc *ComputingQuotaCache) UpdateTotalQuotaOfQueue(quotaID types.QuotaID, resource api.PriorityComputingQuotaMap) {
	qc.Lock()
	defer qc.Unlock()
	qc.setTotalQuota(quotaID, resource)
}

// DeleteQuotaByID delete one queue's totalQuota and usedQuota by quotaID
func (qc *ComputingQuotaCache) DeleteQuotaByID(quotaID types.QuotaID) {
	qc.Lock()
	defer qc.Unlock()
	delete(qc.totalQuota, quotaID)
	delete(qc.usedQuota, quotaID)
}

// SetActiveConsumers sets the active consumers map and updates the used quota accordingly.
func (qc *ComputingQuotaCache) SetActiveConsumers(consumers map[types.QuotaID]map[types.JobID]*ConsumerInfo) {
	qc.Lock()
	defer qc.Unlock()
	qc.activeJobs = consumers
	qc.updateUsedQuota()
}

// ClearActiveConsumers clears all active consumers and updates the used quota accordingly.
func (qc *ComputingQuotaCache) ClearActiveConsumers() {
	qc.activeJobs = make(map[types.QuotaID]map[types.JobID]*ConsumerInfo)
	qc.usedQuota = make(api.QPComputingQuotaMap)
	qc.updateUsedQuota()
}

// GetActiveConsumers retrieves the active consumer for a given quotaID and jobID.
func (qc *ComputingQuotaCache) GetActiveConsumers(quotaID, jobID types.UUID) (consumer *ConsumerInfo, exist bool) {
	if qc.activeJobs == nil {
		return consumer, false
	}
	if _, found := qc.activeJobs[quotaID]; !found {
		return consumer, false
	}
	job, found := qc.activeJobs[quotaID][jobID]
	return job, found
}

// addConsumer adds a new consumer to the active jobs and updates the used quota.
func (qc *ComputingQuotaCache) addConsumer(consumer *ConsumerInfo) {
	defer qc.updateUsedQuotaByQuotaID(consumer.QuotaID)
	consumerID := consumer.ConsumerID
	_, found := qc.activeJobs[consumer.QuotaID]
	if !found {
		qc.activeJobs[consumer.QuotaID] = map[types.JobID]*ConsumerInfo{}
	}

	// first added
	if _, exists := qc.activeJobs[consumer.QuotaID][consumerID]; !exists {
		qc.activeJobs[consumer.QuotaID][consumerID] = consumer

		return
	}
	// already exists, update it, used for scaling job
	qc.activeJobs[consumer.QuotaID][consumerID] = consumer
}

// deleteConsumer removes a consumer from the active jobs and updates the used quota.
func (qc *ComputingQuotaCache) deleteConsumer(consumer *ConsumerInfo) {
	delete(qc.activeJobs[consumer.QuotaID], consumer.ConsumerID)
	qc.updateUsedQuotaByQuotaID(consumer.QuotaID)
}

// updateUsedQuota update queue's used-totalQuota according to activeJobs
func (qc *ComputingQuotaCache) updateUsedQuota() {
	for quotaID := range qc.activeJobs {
		qc.updateUsedQuotaByQuotaID(quotaID)
	}
}

// updateUsedQuotaByQuotaID updates the used quota for a specific quotaID based on active consumers.
func (qc *ComputingQuotaCache) updateUsedQuotaByQuotaID(quotaID types.QuotaID) {
	activeConsumers := qc.activeJobs[quotaID]

	priorityQuota := make(api.PriorityComputingQuotaMap, 3)

	for _, consumer := range activeConsumers {
		quotaPriorityList := make([]api.QuotaPriority, 0, 2)
		if consumer.Priority == types.High {
			// 高优任务占用高优资源和保障型资源
			quotaPriorityList = append(quotaPriorityList, api.High, api.Guaranteed)
		} else if consumer.Priority == types.Medium {
			// 中优任务占用保障型资源
			quotaPriorityList = append(quotaPriorityList, api.Guaranteed)
		} else {
			// 低优任务占用非保障型资源
			quotaPriorityList = append(quotaPriorityList, api.NonGuaranteed)
		}
		for _, priority := range quotaPriorityList {
			if _, found := priorityQuota[priority]; !found {
				priorityQuota[priority] = make(api.ComputingQuotaMap)
			}
			for _, resource := range consumer.AggregatedRequestedResources {
				am := resource
				if _, found := priorityQuota[priority][am.MachineModel]; !found {
					priorityQuota[priority][am.MachineModel] = &api.ComputingQuotaDetail{
						QuotaComputingItem: api.QuotaComputingItem{
							MachineModel: am.MachineModel,
							Priority:     priority,
							QuotaID:      quotaID,
						},
					}
				}
				priorityQuota[priority][am.MachineModel].AcceleratorCount += resource.AcceleratorCount
				priorityQuota[priority][am.MachineModel].CpuCores += resource.CpuCores
				priorityQuota[priority][am.MachineModel].HostMemMiB += resource.HostMemMiB
			}
		}
	}
	qc.usedQuota[quotaID] = priorityQuota
}

// GetUsedQuota get deep copied of c.usedQuota
func (qc *ComputingQuotaCache) GetUsedQuota() api.QPComputingQuotaMap {
	qc.RLock()
	defer qc.RUnlock()
	return qc.usedQuota.DeepCopy()
}

// canBeAllocated check if given consumer can be allocated totalQuota
func (qc *ComputingQuotaCache) canBeAllocated(
	quotaRequest api.ComputingQuotaMap,
	quotaID types.UUID,
	priority types.JobPriority,
) (err error) {
	/* 1. calculate used
	   2. calculate available totalQuota
	   3. compare requested resource with available totalQuota
	*/
	available := CalculateAvailableQuota(qc.totalQuota[quotaID], qc.usedQuota[quotaID])
	priorityComputingQuotaMap := make(api.PriorityComputingQuotaMap)
	priorityComputingQuotaMap[priority] = quotaRequest

	return available.HasEnoughQuota(priorityComputingQuotaMap)
}

// PreCheck with lock
func (qc *ComputingQuotaCache) PreCheck(consumer *ConsumerInfo) (pass bool, err error) {
	qc.RLock()
	defer qc.RUnlock()
	return qc.preCheck(consumer)
}

// preCheck checks accelerator_model, single role's resource request with physical-machine' resource and total requested resource vs queue's capacity
func (qc *ComputingQuotaCache) preCheck(consumer *ConsumerInfo) (pass bool, err error) {
	// 检查job所申请的资源是否超过了单机上限
	for _, resource := range consumer.RawRequestResources.QuotaItems {
		machineModel := resource.ComputingResourceSpec.MachineModel
		physicalMachine, DBErr := qc.GetPhysicalMachine(machineModel)
		if DBErr != nil {
			zap.S().Errorf("PreCheck GetPhysicalMachine failed, err: %v", DBErr)
			return false, errors.NewRPCError(codes.PhysicalMachineQueryErr, DBErr.Error())
		}
		if resource.ComputingResourceSpec.AcceleratorCount > physicalMachine.AcceleratorCount {
			zap.S().Errorf("PreCheck the requested acceleratorCount exceeds the per-node physical limit for "+
				"machine model %s, requested: %d, available: %d",
				machineModel, resource.ComputingResourceSpec.AcceleratorCount, physicalMachine.AcceleratorCount)
			return false, errors.NewRPCErrorf(codes.QuotaPreCheckFailed, "the requested acceleratorCount "+
				"exceeds the per-node physical limit. machineModel %s, requested: %d, available: %d",
				machineModel, resource.ComputingResourceSpec.AcceleratorCount, physicalMachine.AcceleratorCount)
		}
		if resource.ComputingResourceSpec.CpuCores > physicalMachine.CpuCoresLimit {
			zap.S().Errorf("PreCheck the requested CpuCores exceeds the per-node physical limit for "+
				"machine model %s, requested: %d, available: %d",
				machineModel, resource.ComputingResourceSpec.CpuCores, physicalMachine.CpuCoresLimit)
			return false, errors.NewRPCErrorf(codes.QuotaPreCheckFailed, "the requested CpuCores exceeds"+
				" the per-node physical limit for machine model %s, requested: %d, available: %d",
				machineModel, resource.ComputingResourceSpec.CpuCores, physicalMachine.CpuCoresLimit)
		}
		if resource.ComputingResourceSpec.HostMemMib > int64(physicalMachine.HostMemMiBLimit) {
			zap.S().Errorf("PreCheck the requested HostMemMiB exceeds the per-node physical limit for "+
				"machine model %s, requested: %d, available: %d",
				machineModel, resource.ComputingResourceSpec.HostMemMib, physicalMachine.HostMemMiBLimit)
			return false, errors.NewRPCErrorf(codes.QuotaPreCheckFailed, "the requested HostMemMiB exceeds "+
				"the per-node physical limit for machine model %s, requested: %d, available: %d",
				machineModel, resource.ComputingResourceSpec.HostMemMib, physicalMachine.HostMemMiBLimit)
		}
	}
	// 检查job所申请的资源是否超过了queue的配额总量
	for _, resource := range consumer.AggregatedRequestedResources {
		totalQuota := qc.totalQuota.DeepCopy()
		quota, exists := totalQuota[consumer.QuotaID]
		if !exists {
			zap.S().
				Errorf("PreCheck no total quota found for quotaID: %s, priority: %s", consumer.QuotaID, resource.Priority)
			return false, fmt.Errorf(
				"no total quota found for quotaID: %s, priority: %s",
				consumer.QuotaID,
				resource.Priority,
			)
		}
		var capabilityQuota api.ComputingQuotaMap
		if consumer.Priority == types.High {
			// 高优任务可以使用高优资源
			capabilityQuota = quota[api.High]
		} else if consumer.Priority == types.Medium {
			// 中优任务可以使用保障型资源
			capabilityQuota = quota[api.Guaranteed]
		} else if consumer.Priority == types.Low {
			// 低优任务可以使用非保障型资源和保障型资源（即所有资源）
			capabilityQuota = quota.SumGuaranteedAndNonGuaranteedQuota()[api.NonGuaranteed]
		}
		capabilityMachineQuota, exist := capabilityQuota[resource.MachineModel]
		if !exist {
			zap.S().
				Errorf("PreCheck no available quota found for machine model: %s, priority: %s", resource.MachineModel, resource.Priority)
			return false, errors.NewRPCErrorf(codes.QuotaPreCheckFailed, "no available quota found for "+
				"machine model: %s, priority: %s", resource.MachineModel, resource.Priority)
		}
		if resource.AcceleratorCount > capabilityMachineQuota.AcceleratorCount {
			zap.S().
				Errorf("the requested AcceleratorCount exceeds the queue's capability quota. machine model %s, priority: %s, requested: %d, available: %d",
					resource.MachineModel, resource.Priority, resource.AcceleratorCount, capabilityMachineQuota.AcceleratorCount)
			return false, errors.NewRPCErrorf(codes.QuotaPreCheckFailed, "the requested AcceleratorCount"+
				" exceeds the queue's capability quota. machine model %s, priority: %s, requested: %d, available: %d",
				resource.MachineModel, resource.Priority, resource.AcceleratorCount,
				capabilityMachineQuota.AcceleratorCount)
		}
		if resource.CpuCores > capabilityMachineQuota.CpuCores {
			zap.S().
				Errorf("PreCheck the requested CpuCores exceeds the queue's capability quota. machine model %s, priority: %s, requested: %d, available: %d",
					resource.MachineModel, resource.Priority, resource.CpuCores, capabilityMachineQuota.CpuCores)
			return false, errors.NewRPCErrorf(codes.QuotaPreCheckFailed, "the requested CpuCores exceeds "+
				"the queue's capability quota. machine model %s, priority: %s, requested: %d, available: %d",
				resource.MachineModel, resource.Priority, resource.CpuCores, capabilityMachineQuota.CpuCores)
		}
		if resource.HostMemMiB > capabilityMachineQuota.HostMemMiB {
			zap.S().
				Errorf("PreCheck the requested HostMemMiB exceeds the queue's capability quota. machine model %s, priority: %s, requested: %d, available: %d",
					resource.MachineModel, resource.Priority, resource.HostMemMiB, capabilityMachineQuota.HostMemMiB)
			return false, errors.NewRPCErrorf(codes.QuotaPreCheckFailed, "the requested HostMemMiB "+
				"exceeds the queue's capability quota. machine model %s, priority: %s, requested: %d, available: %d",
				resource.MachineModel, resource.Priority, resource.HostMemMiB, capabilityMachineQuota.HostMemMiB)
		}
	}
	return true, nil
}

// CalculateAvailableQuota calculate available-totalQuota
func CalculateAvailableQuota(total, used api.PriorityComputingQuotaMap) api.PriorityComputingQuotaMap {
	// 高优可用 等于 高优总量 减去 高优已用
	// 保障型可用 等于 保障型总量 减去 保障型已用
	// 非保障型可用 等于 非保障型总量 减去 非保障型已用 加上 保障型可用
	if len(total) == 0 {
		return nil
	}
	available := total.DeepCopy()
	available.Sub(used)
	available = available.SumGuaranteedAndNonGuaranteedQuota()
	return available
}

// PutJobQuota puts a job's quota request into the cache.
func (qc *ComputingQuotaCache) PutJobQuota(job *pbcommon.JobQuotaRequestDetail) (err error) {
	qc.Lock()
	defer qc.Unlock()
	quotaID, err := qc.GetQuotaIDByEntityID(job.QueueId)
	if err != nil {
		zap.S().Errorf("PutJobQuota GetQuotaIDByEntityID failed, err: %v", err)
		return errors.NewRPCError(codes.QueryQuotaErr, fmt.Sprintf("PutJobQuota GetQuotaIDByEntityID failed: %v", err))
	}
	oldConsumer, exist := qc.GetActiveConsumers(types.MustParseUUID(quotaID), types.MustParseUUID(job.JobId))
	newConsumer := PbJobRequestToConsumerInfo(job, types.MustParseUUID(quotaID))
	// newConsumer == 0
	if newConsumer.CalculateComputingQuota().IsZero() {
		qc.deleteConsumer(newConsumer)
		return nil
	}
	// oldConsumer 等于 newConsumer
	if exist && oldConsumer.CalculateComputingQuota().IsEqual(newConsumer.CalculateComputingQuota()) {
		zap.S().Errorf("this consumer's requested resource don't change. comsumerID: %v", newConsumer.ConsumerID)
		return nil
	}
	// oldConsumer 大于 newConsumer or oldConsumer 小于 newConsumer or oldConsumer 等于 nil
	delta := api.SubComputingQuotaMap(newConsumer.CalculateComputingQuota(), oldConsumer.CalculateComputingQuota())
	if passPreCheck, errPreCheck := qc.preCheck(newConsumer); !passPreCheck {
		zap.S().Errorf("AllocateQuota PreCheck failed.%w", errPreCheck)
		return errPreCheck
	}

	err = qc.canBeAllocated(delta, newConsumer.QuotaID, newConsumer.Priority)
	if err != nil {
		return errors.NewRPCError(codes.QuotaNotEnough, fmt.Sprintf("insufficient quota to start job(%v), err: %v",
			newConsumer.ConsumerID, err))
	}

	qc.addConsumer(newConsumer)
	return nil
}

// GetPhysicalMachine retrieves a physical machine by its model from the cache or database.
func (qc *ComputingQuotaCache) GetPhysicalMachine(machineModel string) (*api.PhysicalMachine, error) {
	if val, ok := qc.physicalMachine.Get(machineModel); ok {
		return val, nil
	}
	physicalMachines, err := qc.accessor.ListPhysicalMachines(qc.db, machineModel, types.Paging{})
	if err != nil {
		zap.S().Errorf("failed to list physical machines: %v", err)
		return nil, fmt.Errorf("failed to list physical machines: %w", err)
	}
	if len(physicalMachines) == 0 {
		zap.S().Infof("no physical machines found, machine model: %s", machineModel)
		return nil, fmt.Errorf("no physical machines found, machine model: %s", machineModel)
	}
	qc.physicalMachine.Set(machineModel, physicalMachines[0])
	return physicalMachines[0], nil
}

// GetQuotaIDByEntityID retrieves a quotaID by its entityID from the cache or database.
func (qc *ComputingQuotaCache) GetQuotaIDByEntityID(entityID string) (string, error) {
	if val, ok := qc.entityIDToQuotaIDMap.Get(entityID); ok {
		return val, nil
	}
	quotaOwnerBindings, err := qc.accessor.ListQuotaOwnerBindings(qc.db, &dbmodel.QuotaQueryParams{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityID: types.MustParseUUID(entityID),
		},
	})
	if err != nil {
		zap.S().Errorf("failed to list quota owner bindings: %v", err)
		return "", fmt.Errorf("failed to list quota owner bindings: %w", err)
	}
	if len(quotaOwnerBindings) == 0 {
		zap.S().Infof("no quota owner binding found, queue id: %s", entityID)
		return "", fmt.Errorf("no quota owner binding found, queue id: %s", entityID)
	}
	qc.entityIDToQuotaIDMap.Set(entityID, quotaOwnerBindings[0].QuotaID.String())
	return quotaOwnerBindings[0].QuotaID.String(), nil
}

// GetQuotaRootNode returns the root node of the quota tree.
func (qc *ComputingQuotaCache) GetQuotaRootNode() *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID] {
	qc.RLock()
	defer qc.RUnlock()
	return qc.quotaNodeTree
}

// SetQuotaRootNode sets the root node of the quota tree.
func (qc *ComputingQuotaCache) SetQuotaRootNode(node *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID]) {
	qc.Lock()
	defer qc.Unlock()
	qc.quotaNodeTree = node
}

// GetQuotaPackageByMachineModel get quota package by machine model
func (qc *ComputingQuotaCache) GetQuotaPackageByMachineModel(machineModel string) (*api.QuotaPackage, error) {
	if val, ok := qc.quotaPackageMap.Get(machineModel); ok {
		return val, nil
	}
	quotaPackages, err := qc.accessor.ListQuotaPackages(qc.db,
		&dbmodel.QuotaPackageQueryParam{MachineModel: machineModel})
	if err != nil {
		zap.S().Errorf("failed to list quota package: %v", err)
		return nil, fmt.Errorf("failed to list quota package: %w", err)
	}
	if len(quotaPackages) == 0 {
		zap.S().Infof("no quota package found, machine model: %s", machineModel)
		return nil, fmt.Errorf("no quota package found, machine model: %s", machineModel)
	}
	qc.quotaPackageMap.Set(machineModel, quotaPackages[0])
	return quotaPackages[0], nil
}
