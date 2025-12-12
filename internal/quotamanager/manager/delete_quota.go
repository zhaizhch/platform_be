package manager

import (
	"context"
	"errors"
	"os"
	"sort"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// DeleteQuota deletes the quota for a given entity based on the request parameters.
/**
删除操作校验由project-manager控制，此处无需再校验，直接删除。
删除操作不可逆，删除失败则一直重试，所有操作也无需放在一个事务中，确保删除操作的幂等性和一致性。
删除操作只有project-manager可以调用，因为该接口位grpc接口，不提供restful接口，没有网关暴露。
数据以数据库中的数据为准，首先删除数据库操作。如果删除失败则一直进行重试，其中找不到数据的失败认为删除成功。
因为首先删除数据库，所以也没有查询动作会不一致的情况。
如果删除数据库失败，则返回给PM，PM接收到失败后会进行重试。
除数据库删除外，其余的删除操作为异步重试操作，确保最终一致性。
如果删除过程中进程crash，则由failover保证数据一致性。
该组织下的项目都删除完，才可以删除组织。删除项目时则无需考虑队列的情况。
*/
func (m *InternalQuotaManager) DeleteQuota(ctx context.Context, request *pb.DeleteQuotaRequest) error {
	logger := trace.GetLogger(ctx)
	err := m.deleteComputingQuota(request, logger)
	if err != nil {
		return err
	}
	err = m.deleteStorageQuota(ctx, request)
	if err != nil {
		return err
	}
	return nil
}

func (m *InternalQuotaManager) deleteComputingQuota(request *pb.DeleteQuotaRequest, //nolint // complexity
	logger *zap.SugaredLogger,
) error {
	if !request.DeleteComputingQuota || request.EntityType == types.UserLevel {
		return nil
	}
	// 0 数据准备
	// 0.0 获取quotaID
	var projectID, organizationID, queueID string
	switch request.EntityType {
	case types.OrganizationLevel:
		organizationID = request.GetEntityId()
	case types.ProjectLevel:
		projectID = request.GetEntityId()
	case types.QueueLevel:
		queueID = request.GetEntityId()
	}
	bindings, err := m.accessor.ListQuotaOwnerBindings(m.db, &dbmodel.QuotaQueryParams{
		BaseQueryParams: dbmodel.BaseQueryParams{
			OrganizationID: types.MustParseUUIDContainEmptyStr(organizationID),
			ProjectID:      types.MustParseUUIDContainEmptyStr(projectID),
			QueueID:        types.MustParseUUIDContainEmptyStr(queueID),
		},
	})
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		// 认为已经被删除
		logger.Warnf("quota owner bindings not found when delete computing quota, params: %+v")
		return nil
	}
	if err != nil {
		logger.Errorf("ListQuotaOwnerBindings failed, err: %v", err)
		return err
	}
	quotaIDs := make([]types.UUID, 0, len(bindings))
	entityIDs := make([]types.UUID, 0, len(bindings))
	for _, binding := range bindings {
		quotaIDs = append(quotaIDs, binding.QuotaID)
		entityIDs = append(entityIDs, binding.OwnerID)
	}
	// 1 删除数据库，没有找到则认为已经删除，不需要重试
	// transaction 防止删除了quota、computing_quota_item表中的东西，而没有删除quota_owner_binding表中的东西
	err = m.db.Transaction(func(tx *gorm.DB) error {
		// 1.1 删除quota
		err = m.accessor.DeleteQuota(tx, quotaIDs)
		if err != nil {
			return err
		}
		// 1.2 删除quota computing items
		err = m.accessor.DeleteComputeQuotaItems(tx, &dbmodel.QuotaQueryParams{
			QuotaIDs: quotaIDs,
		})
		if err != nil {
			return err
		}
		// 1.3 删除quota owner binding
		err = m.accessor.DeleteQuotaOwnerBinding(tx, &dbmodel.QuotaQueryParams{
			QuotaIDs: quotaIDs,
		})
		if err != nil {
			return err
		}
		return nil
	})
	// 没找到相关的记录，则认为已经删除，不需要重试
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		logger.Errorf("DeleteQuota failed, err: %v", err)
		return err
	}
	retryhandler.AddReq(retryhandler.Apply(func() error {
		// 2 volcano queue的操作
		// 按照创建时间排序，子队列排在父队列的前面，防止删除失败。
		sort.SliceStable(bindings, func(i, j int) bool {
			return bindings[i].CreatedAt.After(bindings[j].CreatedAt)
		})
		for _, binding := range bindings {
			err = m.resourceClient.DeleteQueue(context.Background(), binding.OwnerID.String(), false)
			if err != nil {
				logger.Errorf("DeleteQueue failed, err: %v", err)
				return err
			}
		}

		// 3 内存操作
		entityID := types.MustParseUUID(request.GetEntityId())
		computingNode := m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(entityID)
		// 如果computingNode为空，则已经被删除，不需要操作
		if computingNode != nil {
			computingNode.LockNodeAndRelatives()
			defer computingNode.UnlockNodeAndRelatives()
			computingNode.GetParent().RemoveChild(computingNode)
		}
		for _, quotaID := range quotaIDs {
			// 删除totalQuota和usedQuota
			m.computingQuotaCache.DeleteQuotaByID(types.MustParseUUID(quotaID.String()))
		}
		return nil
	},
		retryhandler.Key(request.GetEntityId()),
		retryhandler.Type(retryhandler.DeleteComputingQuotaRetryType),
		retryhandler.Attempts(0),
	))
	return nil
}

func (m *InternalQuotaManager) deleteStorageQuota(
	ctx context.Context,
	request *pb.DeleteQuotaRequest,
) error {
	logger := trace.GetLogger(ctx)
	// 队列没有存储配额
	if !request.DeleteStorageQuota || request.EntityType == types.QueueLevel {
		return nil
	}
	var entityID, projectID, organizationID string
	if request.EntityType == types.UserLevel {
		projectID = request.GetUserInfo().GetProjectId()
		organizationID = request.GetUserInfo().GetOrganizationId()
	} else {
		entityID = request.GetEntityId()
		switch request.EntityType {
		case types.OrganizationLevel:
			organizationID = request.GetEntityId()
		case types.ProjectLevel:
			organizationID = request.OrganizationId
			projectID = request.GetEntityId()
		}
	}
	if request.EntityType != types.UserLevel {
		return m.deleteStorageQuotaByNodeID(ctx,
			request.EntityType,
			entityID,
			organizationID,
			projectID,
			0,
		)
	}

	// 根据条件查询相关的用户存储，有可能是删除平台下、组织下、项目下的某个用户
	userStorageItems, err := m.accessor.ListStorageQuotas(m.db, &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: dbmodel.BaseQueryParams{
			OrganizationID: types.MustParseUUIDContainEmptyStr(organizationID),
			ProjectID:      types.MustParseUUIDContainEmptyStr(projectID),
			EntityType:     types.UserLevel,
			EntityIDStr:    strconv.FormatInt(request.GetUserInfo().GetUserId(), 10),
		},
	})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logger.Errorf("ListStorageQuotas failed when delete user, err: %v", err)
		return err
	}
	for _, item := range userStorageItems {
		// 每个用户都会有development storage 和asset storage，只处理一个就可以
		if item.StorageQuotaType == api.StorageQuotaTypeDevelopment {
			continue
		}
		err = m.deleteStorageQuotaByNodeID(ctx, types.UserLevel, "", item.OrganizationID.String(),
			item.ProjectID.String(), item.UserID)
		if err != nil {
			return err
		}
	}
	return nil
}

// 根据相关参数删除存储相关的数据库、文件系统文件夹、内存
// 如果entityType为User，则不用填写entityID，如果不是，则不用填userID
func (m *InternalQuotaManager) deleteStorageQuotaByNodeID(ctx context.Context,
	entityType,
	entityID string,
	organizationID string,
	projectID string,
	userID int64,
) error {
	logger := trace.GetLogger(ctx)
	var nodeID string
	deleteParam := &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: dbmodel.BaseQueryParams{
			ProjectID:      types.MustParseUUIDContainEmptyStr(projectID),
			OrganizationID: types.MustParseUUIDContainEmptyStr(organizationID),
		},
	}
	// 0. prepare data
	if entityType == types.UserLevel {
		nodeID = node.GetUserStorageID(types.MustParseUUID(projectID), userID)
		deleteParam.EntityType = types.UserLevel
		deleteParam.EntityIDStr = strconv.FormatInt(userID, 10)
	} else {
		nodeID = entityID
	}
	// 1 数据库操作
	// 删除quota-storage-item
	err := m.accessor.DeleteStorageQuotas(m.db, deleteParam)
	// 数据库中不存在，则认为已经删除
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		logger.Errorf("DeleteStorageQuota failed, err: %v", err)
		return err
	}
	retryhandler.AddReq(retryhandler.Apply(func() error {
		// 2 文件系统操作，如果传入项目的相关信息，则认为项目的整个目录都给删除，包括公共目录、项目下所有用户的目录。以此类推
		err = m.fileSystem.RemoveDirectory(
			hierarchy.GenerateDirectoryPath(api.StorageQuotaTypeDevelopment, organizationID, projectID, userID))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			logger.Errorf("DeleteStorageQuota failed, directory, err: %v", err)
			return err
		}
		// 3 cache操作
		capabilityNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(nodeID)
		// 如果为空则认为已经被删除了，不需要额外处理
		if capabilityNode != nil {
			logger.Infof("DeleteStorageQuota capability node exists: %+v", nodeID)
			capabilityNode.LockNodeAndRelatives()
			defer capabilityNode.UnlockNodeAndRelatives()
			capabilityNode.GetParent().RemoveChild(capabilityNode)
		}
		if m.storageQuotaCache.GetUsedRootNode() == nil {
			return nil
		}
		usedNode := m.storageQuotaCache.GetUsedRootNode().FindNodeByID(nodeID)
		if usedNode != nil {
			usedNode.LockNodeAndRelatives()
			defer usedNode.UnlockNodeAndRelatives()
			usedNode.GetParent().RemoveChild(usedNode)
		}
		return nil
	},
		retryhandler.Key(nodeID),
		retryhandler.Type(retryhandler.DeleteStorageQuotaRetryType),
		retryhandler.Attempts(0),
	))
	return nil
}
