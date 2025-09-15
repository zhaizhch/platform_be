package manager

import (
	"context"
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/manager"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	storagequotacache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/storage_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// InternalQuotaManager is the internal quota manager for handling quota operations.
type InternalQuotaManager struct {
	db                  *gorm.DB
	centerManager       manager.QuotaManagerInterface
	accessor            dbmodel.QuotaAccessor
	computingQuotaCache cache.Cache
	storageQuotaCache   storagequotacache.Cache
	fileSystem          filesystem.FileSystem
	resourceClient      client.ResourceClientOperation
	jmClient            pbjob.JobManagerServiceClient
}

// NewInternalQuotaManager creates a new instance of InternalQuotaManager.
func NewInternalQuotaManager(db *gorm.DB,
	fileSystem filesystem.FileSystem,
	resourceClient client.ResourceClientOperation,
	jmClient pbjob.JobManagerServiceClient,
) *InternalQuotaManager {
	accessor := dbmodel.NewQuotaAccessor()
	computingQuotaCache := cache.GetInstance()
	computingQuotaCache.Initialize(db, accessor)
	storageCache := storagequotacache.GetInstance()
	return &InternalQuotaManager{
		db:                  db,
		centerManager:       manager.NewQuotaManager(db),
		accessor:            accessor,
		computingQuotaCache: computingQuotaCache,
		storageQuotaCache:   storageCache,
		fileSystem:          fileSystem,
		resourceClient:      resourceClient,
		jmClient:            jmClient,
	}
}

// CreateQuota create related quota when create a new entity.
func (m *InternalQuotaManager) CreateQuota(ctx context.Context, request *pbcenter.CreateQuotaRequest) (quotaIDStr string, err error) {
	// Check if parent entity's quota is enough
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("create quota request: %+v", request)
	err = m.checkQuota(ctx, request)
	if err != nil {
		return quotaIDStr, errors.NewRPCErrorf(codes.QuotaNotEnough, "check quota error: %v", err)
	}

	// Convert the request into matching database data
	organizationID := types.MustParseUUIDContainEmptyStr(request.EntityQuota.OrganizationId)
	projectID := types.MustParseUUIDContainEmptyStr(request.EntityQuota.ProjectId)
	quotaID := m.getQuotaID(request)

	// build mysql data structures
	quota := m.buildQuotaStruct(quotaID, userID)
	quotaItems := m.buildQuotaComputingItems(request, quotaID, userID)
	quotaOwnerBinding := m.buildQuotaOwnerBinding(request, quotaID, userID, organizationID, projectID)
	storageQuotas := m.buildStorageQuotas(request, userID, organizationID, projectID)

	// 如果失败，则进行rollback
	defer func() {
		if err != nil {
			m.rollbackCreateDirectory(ctx, organizationID.String(), projectID.String(), false)
			m.rollbackCreateDirectory(ctx, organizationID.String(), projectID.String(), true)
			m.retryDeleteVolcanoQueue(ctx, request.EntityQuota.EntityId)
		}
	}()
	// 注：只为叶子节点设置硬quota
	// 创建存储目录
	if request.EntityQuota.EntityType != string(commonapi.Queue) {
		if err = m.createDirectory(ctx, organizationID.String(), projectID.String(), false); err != nil {
			logger.Errorf("create storage directory error: %v", err)
			return quotaIDStr,
				errors.NewRPCErrorf(codes.CreateDirErr, "create storage directory error: %v", err)
		}
		// 创建公共存储目录
		if err = m.createDirectory(ctx, organizationID.String(), projectID.String(), true); err != nil {
			logger.Errorf("create public storage directory error: %v", err)
			return quotaIDStr,
				errors.NewRPCErrorf(codes.CreateDirErr, "create public storage directory error: %v", err)
		}
	}
	// 创建volcano
	_, parentEntityID := buildParentEntityQueryParam(request)
	parentQueueName := parentEntityID.String()
	// platform's queue's parent queue is "root"
	if request.EntityQuota.EntityType == string(commonapi.Platform) {
		parentQueueName = "root"
	}
	deserved, capability := buildResourceSpec(request.EntityQuota)
	annotations := buildAnnotations(request.EntityQuota.EntityType, request.EntityQuota.EntityName)
	if err = m.resourceClient.CreateQueue(ctx, &client.VolcanoQueueSpec{
		Name:            request.EntityQuota.EntityId,
		ParentQueueName: parentQueueName,
		Annotations:     annotations,
		Reclaimable:     true,
		Deserved:        deserved,
		Capability:      capability,
	}); err != nil {
		logger.Errorf("create queue error: %v", err)
		return quotaIDStr, errors.NewRPCErrorf(codes.CreateVolcanoQueueErr, "create queue error: %v", err)
	}
	// Create the quota, quota items, and quota owner binding in a transaction
	err = m.db.Transaction(func(tx *gorm.DB) error {
		logger.Infof("create quota, quotaID: %s, userID: %d, organizationID: %s, projectID: %s",
			quotaID.String(), userID, organizationID.String(), projectID.String())
		if err = m.accessor.CreateQuota(tx, quota); err != nil {
			logger.Errorf("create quota error: %v", err)
			return fmt.Errorf("create quota error")
		}
		if err = m.accessor.CreateComputeQuotaItems(tx, quotaItems); err != nil {
			logger.Errorf("create quota items error: %v", err)
			return fmt.Errorf("create quota items error")
		}
		if err = m.accessor.CreateQuotaOwnerBinding(tx, quotaOwnerBinding); err != nil {
			logger.Errorf("create quota owner binding error: %v", err)
			return fmt.Errorf("create quota owner binding error")
		}
		// 注：队列不设置存储配额
		if request.EntityQuota.EntityType != string(commonapi.Queue) {
			if err = m.accessor.SaveStorageQuotas(tx, storageQuotas); err != nil {
				logger.Errorf("create storage quotas error: %v", err)
				return fmt.Errorf("create storage quotas error")
			}
		}
		logger.Infof("create queue quota in cache completedly, quotaID: %s", quotaID.String())
		return nil
	})
	if err != nil {
		return quotaIDStr, errors.NewRPCErrorf(codes.CreateQuotaErr, "create quota transaction error: %v", err)
	}
	m.updateCache(request, quotaID, quotaItems)
	logger.Infof("create quota successfully, entityID: %+v", request.EntityQuota.EntityId)
	return quotaID.String(), nil
}

// update computing cache after create quota, contains two scenarios: 1. update quota node, 2. update queue total quota
func (m *InternalQuotaManager) updateCache(request *pbcenter.CreateQuotaRequest,
	quotaID types.UUID,
	quotaItems []*api.QuotaComputingItem,
) {
	// 创建相应的quotaNode
	computingQuotaNode := node.BuildComputingQuotaNode(types.MustParseUUID(request.EntityQuota.EntityId), quotaID,
		commonapi.EntityStringToIntMap[commonapi.EntityType(request.EntityQuota.EntityType)], quotaItems)
	// 如果是平台节点，设置为根节点，否则找到父节点并添加子节点
	if request.EntityQuota.EntityType == string(commonapi.Platform) {
		m.computingQuotaCache.SetQuotaRootNode(computingQuotaNode)
	} else {
		_, parentEntityID := buildParentEntityQueryParam(request)
		parentNode := m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(parentEntityID)
		parentNode.Lock()
		defer parentNode.Unlock()
		parentNode.AddChild(computingQuotaNode)
	}
	// 如果是队列，更新队列的总配额
	if request.EntityQuota.EntityType == string(commonapi.Queue) {
		// save quota info to cache
		m.computingQuotaCache.UpdateTotalQuotaOfQueue(quotaID,
			api.PbEntityQuotaToPriorityComputingQuotaMap(request.EntityQuota))
		// 队列没有存储配额
		return
	}
	// 更新存储配额缓存 生成该实体的存储容量节点和公共存储容量节点
	var storageQuota *pbcommon.StorageQuota
	// if the request storage quota is nil, set it to 0
	if request.EntityQuota.QuotaInfo == nil || request.EntityQuota.QuotaInfo.StorageQuota == nil {
		storageQuota = &pbcommon.StorageQuota{
			DevelopmentQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 0,
				ShareQuota: 0,
			},
			AssetQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 0,
				ShareQuota: 0,
			},
		}
	} else {
		storageQuota = request.EntityQuota.QuotaInfo.StorageQuota
	}
	storageNode := node.BuildStorageNode(request.EntityQuota.EntityId,
		commonapi.EntityStringToIntMap[commonapi.EntityType(request.EntityQuota.EntityType)],
		&node.StorageQuota{
			AssetStorageQuota:       storageQuota.AssetQuota.TotalQuota,
			DevelopmentStorageQuota: storageQuota.DevelopmentQuota.TotalQuota,
		})
	publicID := node.GetPublicStorageID(request.EntityQuota.EntityId)
	storagePublicNode := node.BuildStorageNode(publicID,
		commonapi.EntityStringToIntMap[commonapi.EntityType(request.EntityQuota.EntityType)]+1,
		&node.StorageQuota{
			AssetStorageQuota:       storageQuota.AssetQuota.ShareQuota,
			DevelopmentStorageQuota: storageQuota.DevelopmentQuota.ShareQuota,
		})
	// 将公共存储容量节点作为子节点添加到实体存储容量节点下
	storageNode.AddChild(storagePublicNode)
	// 如果是平台节点，设置为根节点，否则找到父节点并添加子节点
	if request.EntityQuota.EntityType == string(commonapi.Platform) {
		m.storageQuotaCache.SetCapabilityRootNode(storageNode)
	} else {
		_, parentID := buildParentEntityQueryParam(request)
		parentNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(parentID.String())
		parentNode.LockNodeAndRelatives()
		storageNode.Lock() // 因为defer unlock，所以这里必须给他加锁，要不然unlock的时候会报错
		defer parentNode.UnlockNodeAndRelatives()
		parentNode.AddChild(storageNode)
	}
}

// 获取 quotaID 如果请求中包含 quotaID，则使用该 ID，否则生成一个新的 UUID。
func (m *InternalQuotaManager) getQuotaID(request *pbcenter.CreateQuotaRequest) types.UUID {
	quotaID := types.NewUUID()
	if request.EntityQuota != nil && request.EntityQuota.QuotaInfo != nil && request.EntityQuota.QuotaInfo.QuotaId != "" {
		if !types.MustParseUUID(request.EntityQuota.QuotaInfo.QuotaId).IsEmpty() {
			quotaID = types.MustParseUUID(request.EntityQuota.QuotaInfo.QuotaId)
		}
	}
	return quotaID
}

// 组装 Quota 结构体
func (m *InternalQuotaManager) buildQuotaStruct(quotaID types.UUID, userID int64) *api.Quota {
	return &api.Quota{
		BaseModel: types.BaseModel{
			ID: quotaID,
		},
		CreatorID: userID,
	}
}

// 组装 QuotaComputingItem 列表
func (m *InternalQuotaManager) buildQuotaComputingItems(request *pbcenter.CreateQuotaRequest, quotaID types.UUID, userID int64) []*api.QuotaComputingItem {
	var items []*api.QuotaComputingItem
	if request.EntityQuota.QuotaInfo != nil {
		for _, quotaMeta := range request.EntityQuota.QuotaInfo.ComputingQuotaItemList {
			items = append(items, &api.QuotaComputingItem{
				QuotaID:          quotaID,
				MachineModel:     quotaMeta.ResourceSpec.MachineModel,
				CpuCores:         quotaMeta.ResourceSpec.CpuCores,
				HostMemMiB:       quotaMeta.ResourceSpec.HostMemMib,
				AcceleratorCount: quotaMeta.ResourceSpec.AcceleratorCount,
				Priority:         quotaMeta.Priority,
				CreatorID:        userID,
			})
		}
	}
	return items
}

// 组装 QuotaOwnerBinding
func (m *InternalQuotaManager) buildQuotaOwnerBinding(request *pbcenter.CreateQuotaRequest, quotaID types.UUID, userID int64, organizationID, projectID types.UUID) *api.QuotaOwnerBinding {
	if request.EntityQuota.QuotaInfo != nil {
		return &api.QuotaOwnerBinding{
			CreatorID:      userID,
			OwnerID:        types.MustParseUUID(request.EntityQuota.EntityId),
			OwnerType:      request.EntityQuota.EntityType,
			QuotaID:        quotaID,
			ProjectID:      projectID,
			OrganizationID: organizationID,
		}
	}
	return nil
}

// 组装 StorageQuota 列表
func (m *InternalQuotaManager) buildStorageQuotas(request *pbcenter.CreateQuotaRequest, userID int64, organizationID, projectID types.UUID) []*api.QuotaStorageItem {
	var storageQuotas []*api.QuotaStorageItem
	var developmentStorageQuota, developmentShareStorageQuota, assetStorageQuota, assetShareStorageQuota int64
	if request.EntityQuota.QuotaInfo != nil && request.EntityQuota.QuotaInfo.StorageQuota != nil {
		if request.EntityQuota.QuotaInfo.StorageQuota.DevelopmentQuota != nil {
			developmentStorageQuota = request.EntityQuota.QuotaInfo.StorageQuota.DevelopmentQuota.TotalQuota
			developmentShareStorageQuota = request.EntityQuota.QuotaInfo.StorageQuota.DevelopmentQuota.ShareQuota
		}
		if request.EntityQuota.QuotaInfo.StorageQuota.AssetQuota != nil {
			assetStorageQuota = request.EntityQuota.QuotaInfo.StorageQuota.AssetQuota.TotalQuota
			assetShareStorageQuota = request.EntityQuota.QuotaInfo.StorageQuota.AssetQuota.ShareQuota
		}
	}
	if request.EntityQuota.EntityType != string(commonapi.Queue) {
		storageQuotas = []*api.QuotaStorageItem{
			{
				OwnerID:          request.EntityQuota.EntityId,
				OwnerType:        request.EntityQuota.EntityType,
				OrganizationID:   organizationID,
				ProjectID:        projectID,
				StorageQuotaGiB:  developmentStorageQuota,
				StorageQuotaType: string(api.StorageQuotaTypeDevelopment),
				UserID:           userID,
			},
			{
				OwnerID:          request.EntityQuota.EntityId,
				OwnerType:        request.EntityQuota.EntityType,
				OrganizationID:   organizationID,
				ProjectID:        projectID,
				StorageQuotaGiB:  developmentShareStorageQuota,
				StorageQuotaType: string(api.StorageQuotaTypeDevelopmentShare),
				UserID:           userID,
			},
			{
				OwnerID:          request.EntityQuota.EntityId,
				OwnerType:        request.EntityQuota.EntityType,
				OrganizationID:   organizationID,
				ProjectID:        projectID,
				StorageQuotaGiB:  assetStorageQuota,
				StorageQuotaType: string(api.StorageQuotaTypeAsset),
				UserID:           userID,
			},
			{
				OwnerID:          request.EntityQuota.EntityId,
				OwnerType:        request.EntityQuota.EntityType,
				OrganizationID:   organizationID,
				ProjectID:        projectID,
				StorageQuotaGiB:  assetShareStorageQuota,
				StorageQuotaType: string(api.StorageQuotaTypeAssetShare),
				UserID:           userID,
			},
		}
	}
	return storageQuotas
}

// checkQuota checks if the parent entity's quota is enough for the request.
func (m *InternalQuotaManager) checkQuota(ctx context.Context, request *pbcenter.CreateQuotaRequest) error {
	// get the parent entity's quota(available quota)
	if request.EntityQuota.EntityType == string(commonapi.Platform) {
		return nil
	}
	parentEntityType, parentEntityID := buildParentEntityQueryParam(request)
	parentEntityQuota, err := m.centerManager.GetQuota(ctx, &pbcenter.GetQuotaRequest{
		EntityType: string(parentEntityType),
		EntityId:   parentEntityID.String(),
	})
	if err != nil {
		return err
	}
	// check if the parent entity quota is enough for the request
	if err = hasSufficientResources(parentEntityQuota.Available, request.EntityQuota); err != nil {
		zap.S().Errorf("parent entity quota is not enough, err: %+v, parent-entity available Quota: %+v,request quota: %+v",
			err, parentEntityQuota.Available, request)
		return err
	}
	return nil
}

// hasSufficientResources checks if the parent entity has sufficient resources for the child entity's request.
func hasSufficientResources(parentAvailable *pbcenter.QuotaResponse, childRequest *pbcenter.EntityQuota) error {
	//parentAvailableQuota has enough computing quota for childRequest
	parentAvailableQuota := api.PbQuotaResponseToPriorityComputingQuotaMap(parentAvailable)
	childRequestQuota := api.PbEntityQuotaToPriorityComputingQuotaMap(childRequest)
	if err := parentAvailableQuota.HasEnoughQuota(childRequestQuota); err != nil {
		return err
	}
	// parentAvailableQuota has enough storage quota for childRequest
	parentAvailableStorageQuota := parentAvailable.StorageQuota
	childRequestStorageQuota := childRequest.QuotaInfo.StorageQuota
	if parentAvailableStorageQuota == nil {
		parentAvailableStorageQuota = &pbcommon.StorageQuota{
			DevelopmentQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 0,
			},
			AssetQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 0,
			},
		}
	}
	if childRequestStorageQuota == nil {
		childRequestStorageQuota = &pbcommon.StorageQuota{
			DevelopmentQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 0,
			},
			AssetQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 0,
			},
		}
	}
	if parentAvailableStorageQuota.DevelopmentQuota.TotalQuota < childRequestStorageQuota.DevelopmentQuota.TotalQuota {
		return fmt.Errorf("development storage quota not enough, need %d, but only %d",
			childRequestStorageQuota.DevelopmentQuota.TotalQuota, parentAvailableStorageQuota.DevelopmentQuota.TotalQuota)
	}
	if parentAvailableStorageQuota.AssetQuota.TotalQuota < childRequestStorageQuota.AssetQuota.TotalQuota {
		return fmt.Errorf("asset storage quota not enough, need %d, but only %d",
			childRequestStorageQuota.AssetQuota.TotalQuota, parentAvailableStorageQuota.AssetQuota.TotalQuota)
	}
	return nil
}

// buildParentEntityQueryParam builds the parent entity type and ID based on the request's entity type.
func buildParentEntityQueryParam(request *pbcenter.CreateQuotaRequest) (parentEntityType commonapi.EntityType, parentEntityID types.UUID) {
	switch request.EntityQuota.EntityType {
	case string(commonapi.Organization):
		parentEntityType = commonapi.Platform
		parentEntityID = types.MustParseUUID(commonapi.PlatformEntityID)
	case string(commonapi.Project):
		parentEntityType = commonapi.Organization
		parentEntityID = types.MustParseUUID(request.EntityQuota.OrganizationId)
	case string(commonapi.Queue):
		parentEntityType = commonapi.Project
		parentEntityID = types.MustParseUUID(request.EntityQuota.ProjectId)
	}
	return
}

// PreCheckJobQuota check if job requested resource is validated
func (m *InternalQuotaManager) PreCheckJobQuota(ctx context.Context, req *pb.PreCheckQuotaRequest) error {
	quotaID, err := m.computingQuotaCache.GetQuotaIDByEntityID(req.JobQuotaDetail.QueueId)
	if err != nil {
		zap.S().Errorf("PutJobQuota GetQuotaIDByEntityID failed, err: %v", err)
		return errors.NewRPCError(codes.QueryQuotaErr, fmt.Sprintf("PutJobQuota GetQuotaIDByEntityID failed: %v", err))
	}
	consumer := cache.PbJobRequestToConsumerInfo(req.JobQuotaDetail, types.MustParseUUID(quotaID))
	_, err = m.computingQuotaCache.PreCheck(consumer)
	return err
}

// PutJobQuota check if quota is enough and put the job quota into cache
/**
PutJobQuota 用于检查并扣除批量Job的配额资源
该接口会先验证当前配额是否满足请求量，若不足则返回错误（保证原子性：要么全量扣除，要么不扣除）；
若配额充足，则从内存中原子性地扣除对应配额量，并返回nil错误。

返回值:
  error - 配额不足或预检测失败法时返回具体错误，成功时返回nil

错误类型:
  - Result_SUCCESS: 当剩余配额大于请求配额时返回
  - Result_PRECHECK_FAILED: 配额预检测失败时返回
  - Result_FAILED: 当剩余配额小于请求配额时返回
*/
func (m *InternalQuotaManager) PutJobQuota(ctx context.Context, request *pb.JobQuotaRequest) (reply *pb.JobQuotaResponse, err error) {
	reply = &pb.JobQuotaResponse{
		Items: make([]*pb.JobQuotaResponseDetail, 0, len(request.JobQuotaDetailList)),
	}
	for _, job := range request.JobQuotaDetailList {
		err = m.computingQuotaCache.PutJobQuota(job)
		result := pb.Result_SUCCESS
		var message string
		if err != nil {
			message = err.Error()
			if errors.IsError(err, codes.QuotaPreCheckErr) {
				result = pb.Result_PRECHECK_FAILED
			} else {
				result = pb.Result_FAILED
			}
		}
		reply.Items = append(reply.Items, &pb.JobQuotaResponseDetail{
			JobId:   job.JobId,
			QueueId: job.QueueId,
			Result:  result,
			Message: message,
		})
	}
	return reply, nil
}
