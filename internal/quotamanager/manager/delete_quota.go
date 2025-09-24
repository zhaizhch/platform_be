package manager

import (
	"context"
	"errors"
	"os"
	"strconv"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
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
如果删除过程中进程crash，则由failover保证数据一致性。
*/
func (m *InternalQuotaManager) DeleteQuota(ctx context.Context, request *pb.DeleteQuotaRequest) {
	logger := trace.GetLogger(ctx)
	m.deleteComputingQuota(request, logger)
	m.deleteStorageQuota(request, logger)
}

func (m *InternalQuotaManager) deleteComputingQuota(request *pb.DeleteQuotaRequest, logger *zap.SugaredLogger) {
	if !request.DeleteComputingQuota || request.EntityType == string(commonapi.User) {
		return
	}
	retryhandler.AddReq(retryhandler.Apply(func() error {
		// 0 数据准备
		// 0.0 获取quotaID
		quotaID, err := m.computingQuotaCache.GetQuotaIDByEntityID(request.GetEntityId())
		if err != nil {
			logger.Errorf("GetQuotaIDByEntityID failed, err: %v", err)
			return nil
		}
		// 1 删除数据库，没有找到则认为已经删除，不需要重试
		// transaction 防止删除了quota、computing_quota_item表中的东西，而没有删除quota_owner_binding表中的东西
		err = m.db.Transaction(func(tx *gorm.DB) error {
			// 1.1 删除quota
			err = m.accessor.DeleteQuota(tx, &api.Quota{BaseModel: types.BaseModel{ID: types.MustParseUUID(quotaID)}})
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 1.2 删除quota computing items
			err = m.accessor.DeleteComputeQuotaItems(tx, &dbmodel.QuotaQueryParams{
				QuotaID: types.MustParseUUID(quotaID),
			})
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 1.3 删除quota owner binding
			err = m.accessor.DeleteQuotaOwnerBinding(tx, &dbmodel.QuotaQueryParams{
				QuotaID: types.MustParseUUID(quotaID),
			})
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			return nil
		})
		if err != nil {
			logger.Errorf("DeleteQuota failed, err: %v", err)
			return err
		}
		// 2 volcano queue的操作
		err = m.resourceClient.DeleteQueue(context.Background(), request.GetEntityId(), false)
		if err != nil {
			return err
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
		if request.EntityType == string(commonapi.Queue) {
			// 删除totalQuota和usedQuota
			m.computingQuotaCache.DeleteQuotaByID(types.MustParseUUID(quotaID))
		}
		return nil
	},
		retryhandler.Key(request.GetEntityId()),
		retryhandler.Type(retryhandler.DeleteComputingQuotaRetryType),
		retryhandler.Attempts(0),
	))
}

func (m *InternalQuotaManager) deleteStorageQuota(request *pb.DeleteQuotaRequest, logger *zap.SugaredLogger) {
	// 队列没有存储配额
	if !request.DeleteStorageQuota || request.EntityType == string(commonapi.Queue) {
		return
	}
	var nodeID string
	var entityID string
	if request.EntityType == string(commonapi.User) {
		nodeID = node.GetUserStorageID(types.MustParseUUID(request.GetUserInfo().GetProjectId()),
			request.GetUserInfo().GetUserId())
		entityID = strconv.FormatInt(request.GetUserInfo().GetUserId(), 10)
	} else {
		nodeID = request.GetEntityId()
		entityID = request.GetEntityId()
	}
	retryhandler.AddReq(retryhandler.Apply(func() error {
		// 1 数据库操作
		// 删除quota-storage-item
		err := m.accessor.DeleteStorageQuotas(m.db, &dbmodel.StorageQuotaQueryParam{
			BaseQueryParams: dbmodel.BaseQueryParams{
				EntityType:  commonapi.EntityType(request.EntityType),
				EntityIDStr: entityID,
			},
		})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Errorf("DeleteStorageQuota failed, err: %v", err)
			return err
		}
		// 2 文件系统操作，如果传入项目的相关信息，则认为项目的整个目录都给删除，包括公共目录、项目下所有用户的目录。以此类推
		var organizationID, projectID string
		var userID int64
		switch request.EntityType {
		case string(commonapi.Organization):
			organizationID = request.GetEntityId()
		case string(commonapi.Project):
			organizationID = request.OrganizationId
			projectID = request.GetEntityId()
		case string(commonapi.User):
			organizationID = request.OrganizationId
			projectID = request.GetUserInfo().GetProjectId()
			userID = request.GetUserInfo().GetUserId()
		}
		err = m.fileSystem.RemoveDirectory(
			hierarchy.GenerateDirectoryPath(api.StorageQuotaTypeDevelopment, organizationID, projectID, userID))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// 3 cache操作
		capabilityNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(nodeID)
		// 如果为空则认为已经被删除了，不需要额外处理
		if capabilityNode != nil {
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
}
