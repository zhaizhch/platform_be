package manager

import (
	"context"
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/sets"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

// DefaultVolcanoQueueSet 用于忽略默认的volcano queue
var DefaultVolcanoQueueSet = sets.NewString(
	"root",
	"default",
)

// InitializeOrDie 初始化配额管理器，如果失败则panic
func (m *InternalQuotaManager) InitializeOrDie(fakeK8sClient, mockFileSystem bool) {
	m.RestoreComputingQuotaFromFailover(context.Background(), fakeK8sClient)
	m.RestoreStorageQuotaFromFailover(mockFileSystem)
	m.IsFirstStartup()
	m.restorePriorityClass(fakeK8sClient)
}

// IsFirstStartup 检查是否是第一次启动，如果是则创建平台配额
func (m *InternalQuotaManager) IsFirstStartup() {
	platformID := commonapi.GetPlatformID()
	_, err := m.resourceClient.GetQueue(context.Background(), platformID.String(), true)
	if err != nil {
		_, err = m.CreateQuota(context.Background(), &pbcenter.CreateQuotaRequest{
			EntityQuota: &pbcenter.EntityQuota{
				QuotaInfo: &pbcommon.QuotaInfo{
					ComputingQuotaItemList: []*pbcommon.ComputingQuotaRequestItem{},
					StorageQuota: &pbcommon.StorageQuota{
						DevelopmentQuota: &pbcommon.StorageQuotaMeta{
							TotalQuota: 0,
							ShareQuota: 0,
						},
						AssetQuota: &pbcommon.StorageQuotaMeta{
							TotalQuota: 0,
							ShareQuota: 0,
						},
					},
				},
				PlatformId: platformID.String(),
				EntityId:   platformID.String(),
				EntityType: types.PlatformLevel,
				EntityName: "",
			},
		})
		if err != nil {
			zap.S().Panicf("failed create platform quota on first startup: %v", err)
		}
	}
}

// RestoreComputingQuotaFromFailover 计算配额的恢复
func (m *InternalQuotaManager) RestoreComputingQuotaFromFailover(ctx context.Context, fakeK8sClient bool) {
	logger := trace.GetLogger(ctx)
	// 1. restore quota from failover
	// 1.1 恢复queue total quota
	logger.Infof("start to restore total quotas")
	if err := m.restoreTotalQuotas(ctx); err != nil {
		logger.Panicf("failed to restore total quotas: %v", err)
	}
	// 1.2 恢复entity quota node
	logger.Infof("start to restore quota node")
	if err := m.restoreQuotaNode(ctx); err != nil {
		logger.Panicf("failed to restore quota node: %v", err)
	}
	// 2. restore active consumer
	logger.Infof("start to restore active consumers")
	if err := m.restoreActiveConsumers(); err != nil {
		logger.Panicf("failed to restore active consumers: %v", err)
	}
	// quotaOwnerBinding比entityID多的情况
	logger.Infof("start to restore volcano queue")
	if err := m.restoreVolcanoQueue(ctx, fakeK8sClient); err != nil {
		logger.Panicf("failed to restore volcano queue: %v", err)
	}
	logger.Infof("restore computing quota from failover completed")
}

// restoreTotalQuotas restore quota node from db
func (m *InternalQuotaManager) restoreTotalQuotas(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	quotaItems, err := m.accessor.ListQuotaDetailByOwner(m.db, &dbmodel.QuotaQueryParams{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityType: types.QueueLevel,
		},
	})
	if err != nil {
		logger.Errorf("failed to get queue quota when restore: %w", err)
		return err
	}
	if len(quotaItems) == 0 {
		logger.Infof("no queue quota found when restore")
		return nil
	}
	// GroupByQuotaID
	quotaItemMap := api.GroupQuotaItemByQuotaID(quotaItems)
	for quotaID, items := range quotaItemMap {
		m.computingQuotaCache.UpdateTotalQuotaOfQueue(quotaID, items.ToPriorityComputingResourceMap())
	}
	return nil
}

// restoreQuotaNode restore quota node from db
func (m *InternalQuotaManager) restoreQuotaNode(ctx context.Context) error {
	logger := trace.GetLogger(ctx)
	quotaItems, err := m.accessor.ListQuotaDetailByOwner(m.db, &dbmodel.QuotaQueryParams{
		BaseQueryParams: dbmodel.BaseQueryParams{},
	})
	if err != nil {
		logger.Errorf("failed to get queue quota when restore: %w", err)
		return err
	}
	quotaItemEntityMap := api.GroupQuotaItemByEntityType(quotaItems)
	// 按照 平台、组织、项目、队列 的顺序构建树
	for _, entityType := range []string{types.PlatformLevel, types.OrganizationLevel, types.ProjectLevel, types.QueueLevel} {
		for quotaID, items := range quotaItemEntityMap[entityType] {
			computingQuotaItems := make([]*api.QuotaComputingItem, 0, len(items))
			for _, item := range items {
				computingQuotaItems = append(computingQuotaItems, &item.QuotaComputingItem)
			}
			currentNode := node.BuildComputingQuotaNode(items[0].OwnerID, quotaID,
				types.StringToOwnerTypeMap[items[0].OwnerType],
				computingQuotaItems)
			if entityType == types.PlatformLevel {
				m.computingQuotaCache.SetQuotaRootNode(currentNode)
			} else {
				var parentNodeID types.UUID
				switch entityType {
				case types.OrganizationLevel:
					parentNodeID = commonapi.GetPlatformID()
				case types.ProjectLevel:
					parentNodeID = items[0].OrganizationID
				case types.QueueLevel:
					parentNodeID = items[0].ProjectID
				}
				parentNode := m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(parentNodeID)
				if parentNode == nil {
					return fmt.Errorf("cannot find parent node(%v)", parentNodeID)
				}
				parentNode.AddChild(currentNode)
			}
		}
	}
	m.computingQuotaCache.GetQuotaRootNode().PrintTree(0)
	return nil
}

// restoreActiveConsumers restore active consumers from job-manager
func (m *InternalQuotaManager) restoreActiveConsumers() error {
	activeJobs, err := m.jmClient.ListJobs(context.Background(), &pbjob.ListJobsRequest{
		Header: &pbcommon.Header{
			// TODO: zhaizhicheng 暂时先用admin的token，待后续IAM实现之后，再改为service token
			Token: env.GetServiceTokenWithPrefix(),
		},
		Filters: &pbjob.JobFilters{
			ActiveOnly: true,
		},
	})
	if err != nil {
		zap.S().Errorf("failed to list active jobs when restore: %v", err)
		return err
	}
	if len(activeJobs.Jobs) == 0 {
		zap.S().Infof("no active job found when restore")
		return nil
	}
	consumers, err := m.aggregateJobInfo(activeJobs.Jobs)
	if err != nil {
		zap.S().Errorf("failed to aggregate job info when restore: %v", err)
		return err
	}
	m.computingQuotaCache.SetActiveConsumers(consumers)
	return nil
}

func (m *InternalQuotaManager) aggregateJobInfo(jobs []*pbjob.Job,
) (map[types.QuotaID]map[types.JobID]*cache.ConsumerInfo, error) {
	if len(jobs) == 0 {
		zap.S().Warnf("no job found when aggregateJobInfo")
		return nil, nil
	}
	activeJobs := make(map[types.QuotaID]map[types.JobID]*cache.ConsumerInfo)
	for _, job := range jobs {
		jobQuotaIDStr, err := m.computingQuotaCache.GetQuotaIDByEntityID(job.Metadata.QueueId)
		jobQuotaID := types.MustParseUUID(jobQuotaIDStr)
		if _, found := activeJobs[jobQuotaID]; !found {
			activeJobs[jobQuotaID] = map[types.JobID]*cache.ConsumerInfo{}
		}
		if err != nil {
			return nil, err
		}
		consumer := cache.PbJobRequestToConsumerInfo(job.Spec.JobQuotaRequestDetail, jobQuotaID)
		activeJobs[jobQuotaID][types.MustParseUUID(job.Metadata.Id)] = consumer
	}
	return activeJobs, nil
}

// restoreVolcanoQueue restore volcano queue
func (m *InternalQuotaManager) restoreVolcanoQueue(ctx context.Context, fakeK8sClient bool) error {
	// fakeK8sClient用于单元测试，单元测试不需要真正调用k8s api
	if fakeK8sClient {
		return nil
	}
	computingQuotaRoot := m.computingQuotaCache.GetQuotaRootNode()
	if computingQuotaRoot == nil {
		zap.S().Warnf("no computing quota root found when restore volcano queue")
		return nil
	}
	// 从 volcano中获取所有的queue
	volcanoQueues, err := m.resourceClient.ListQueue(context.Background())
	if err != nil {
		zap.S().Errorf("failed to list volcano queues when restore: %v", err)
		return err
	}
	volcanoQueueMap := make(map[types.UUID]*v1beta1.Queue)
	for i := range volcanoQueues {
		if DefaultVolcanoQueueSet.Has(volcanoQueues[i].Name) {
			continue
		}
		volcanoQueueMap[types.MustParseUUID(volcanoQueues[i].Name)] = &volcanoQueues[i]
	}
	// check queue, db has but not in volcano, create it; both have but different, update it;
	if err = m.checkQueue(ctx, computingQuotaRoot, volcanoQueueMap); err != nil {
		zap.S().Errorf("failed to check volcano queues when restore: %v", err)
		return err
	}
	// in volcano but not in db, delete it;
	for queueID := range volcanoQueueMap {
		queueNode := m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(queueID)
		if queueNode == nil {
			// delete queue in volcano
			m.retryDeleteVolcanoQueue(ctx, queueID.String())
			zap.S().Infof("delete volcano queue %s which is not in db", queueID.String())
		}
	}
	return nil
}

func (m *InternalQuotaManager) checkQueue(ctx context.Context,
	node *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID],
	volcanoQueues map[types.UUID]*v1beta1.Queue,
) error {
	logger := trace.GetLogger(ctx)
	if node == nil {
		return nil
	}
	queueID := node.GetID()
	volcanoQueue, exists := volcanoQueues[queueID]
	deserved, capability := m.buildResourceSpec(node.GetQuota().ToPbEntityQuota())
	if !exists {
		logger.Panicf("volcano queue doesn't exist for entityID: %s", queueID)
		return errors.NewRPCErrorf(codes.VolcanoQueueNotExistErr,
			"volcano queue doesn't exist for entityID: %s", queueID)
	}
	// check if the quota is the same
	if volcanoQueue == nil ||
		!deserved.IsEqual(volcanoQueue.Spec.Deserved) ||
		!capability.IsEqual(volcanoQueue.Spec.Capability) {
		// update queue in volcano
		err := m.resourceClient.UpdateQueueResources(ctx, node.GetID().String(), &deserved, &capability)
		if err != nil {
			logger.Errorf("update queue error: %v", err)
			return errors.NewRPCErrorf(codes.UpdateVolcanoQueueErr, "update queue error: %v", err)
		}
	}
	// check children
	for _, child := range node.GetChildren() {
		err := m.checkQueue(ctx, child, volcanoQueues)
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *InternalQuotaManager) restorePriorityClass(fakeK8sClient bool) {
	if fakeK8sClient {
		return
	}
	priorityClass, err := m.resourceClient.ListPriority()
	if err != nil {
		zap.S().Panicf("Fail to fetch priority info from k8s, err:%v", err)
	}

	for name, value := range types.PriorityClassRepo {
		if _, ok := priorityClass[name]; !ok {
			zap.S().Infof("Need create priority class:%v", name)
			_, err = m.resourceClient.CreatePriority(name, value)
			if err != nil {
				zap.S().Panicf("Fail to create priority class:%v, err:%v", name, err)
			}
		}
	}
}
