package manager

import (
	"context"
	nativeErrors "errors"
	"fmt"
	"os"
	"strconv"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// UpdateStorageQuota update storage quota
func (m *InternalQuotaManager) UpdateStorageQuota(ctx context.Context,
	request *pbcenter.UpdateStorageQuotaRequest,
) error {
	logger := trace.GetLogger(ctx)
	entityID := request.GetEntityId()
	if request.EntityType == types.PlatformLevel {
		entityID = commonapi.GetPlatformID().String()
	}
	logger.Info("update storage quota", zap.String("entityID", entityID))
	// 1.1 check total storage quota
	totalQuota := node.StorageQuota{
		AssetStorageQuotaGiB:       request.StorageQuota.AssetQuota.TotalQuota,
		DevelopmentStorageQuotaGiB: request.StorageQuota.DevelopmentQuota.TotalQuota,
	}
	publicQuota := node.StorageQuota{
		AssetStorageQuotaGiB:       request.StorageQuota.AssetQuota.ShareQuota,
		DevelopmentStorageQuotaGiB: request.StorageQuota.DevelopmentQuota.ShareQuota,
	}
	// 1.2 get current node and lock it and its relatives
	capabilityNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(entityID)
	if capabilityNode == nil {
		zap.S().Panic("storage quota node not found", zap.String("entityID", entityID))
	}
	capabilityNode.LockNodeAndRelatives()
	defer capabilityNode.UnlockNodeAndRelatives()
	if err := m.checkStorageQuota(node.StorageQuota{}, totalQuota, publicQuota, entityID, capabilityNode); err != nil {
		return err
	}
	// 2. check public storage quota
	publicEntityID := node.GetPublicStorageID(entityID)
	publicNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(publicEntityID)
	if err := m.checkStorageQuota(totalQuota, publicQuota, node.StorageQuota{}, publicEntityID, publicNode); err != nil {
		return errors.NewRPCError(codes.QuotaCheckErr, err.Error())
	}
	// 3. update db and cache
	if err := m.updateStorageQuota(request, capabilityNode, entityID); err != nil {
		return errors.NewRPCError(codes.StorageQuotaDBUpdateErr, err.Error())
	}
	return nil
}

// checkStorageQuota checks if the new quota is valid
// 1. newQuota should be >= sum of children's quota
// 2. newQuota should be <= parent's available quota + current node's quota
// 3. for public or user's node, newQuota should be >= used quota
func (m *InternalQuotaManager) checkStorageQuota(totalQuota,
	newQuota,
	publicQuota node.StorageQuota,
	entityID string,
	capabilityNode *node.TreeNode[*node.StorageQuota, string],
) error {
	// 2. check parent and children quota
	if err := m.checkParentStorageQuota(capabilityNode, totalQuota, newQuota, entityID); err != nil {
		return err
	}
	// 3. check children quota
	if err := m.checkChildStorageQuota(capabilityNode, newQuota, publicQuota, entityID); err != nil {
		return err
	}
	return nil
}

// checkParentStorageQuota checks if the new quota is valid against its parent's available quota
func (m *InternalQuotaManager) checkParentStorageQuota(
	currentNode *node.TreeNode[*node.StorageQuota, string],
	totalQuota node.StorageQuota,
	newQuota node.StorageQuota,
	entityID string,
) error {
	// platform节点不需要检查父节点配额
	if currentNode.GetEntityIntType() == types.OwnerTypePlatform {
		return nil
	}
	// available = parent's quota - children' quota
	parentNodeID := currentNode.GetParent().GetID()
	// get parent's available quota, if entity is public, use totalQuota(to be modified entity
	// storage quota) instead of parent's quota
	parentAvailableQuota, err := m.GetAvailableStorageQuota(parentNodeID, entityID, totalQuota)
	if err != nil {
		zap.S().Error("get parent available storage quota failed", zap.String("entityID", entityID),
			zap.Error(err))
		return fmt.Errorf("get parent available storage quota failed, entityID: %s, err: %w", entityID, err)
	}
	// parent's available quota + current currentNode's quota should be >= new quota
	if parentAvailableQuota.AssetStorageQuotaGiB+currentNode.GetQuota().AssetStorageQuotaGiB < newQuota.AssetStorageQuotaGiB {
		zap.S().Error("new asset storage quota exceeds parent's available asset storage quota",
			zap.String("entityID", entityID))
		return fmt.Errorf("new asset storage quota exceeds parent's available asset storage quota, entityID: %s",
			entityID)
	}
	if parentAvailableQuota.DevelopmentStorageQuotaGiB+currentNode.GetQuota().DevelopmentStorageQuotaGiB <
		newQuota.DevelopmentStorageQuotaGiB {
		zap.S().Error("new development storage quota exceeds parent's available development storage quota",
			zap.String("entityID", entityID))
		return fmt.Errorf("new development storage quota exceeds parent's available development storage quota,"+
			" entityID: %s", entityID)
	}
	return nil
}

// GetAvailableStorageQuota gets available storage quota for an entity
func (m *InternalQuotaManager) GetAvailableStorageQuota(parentEntityID, currentEntityID string,
	totalQuota node.StorageQuota,
) (node.StorageQuota, error) {
	// available quota = total quota - sum(child quota)
	capabilityNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(parentEntityID)
	if capabilityNode == nil {
		zap.S().Panicf("get storage quota node failed, parentEntityID: %s", parentEntityID)
	}
	var availableStorageQuota node.StorageQuota
	if node.IsPublicStorageID(currentEntityID) {
		availableStorageQuota = totalQuota
	} else {
		availableStorageQuota = *capabilityNode.GetQuota()
	}
	// subtract children's quota
	for _, child := range capabilityNode.GetChildren() {
		availableStorageQuota.AssetStorageQuotaGiB -= child.GetQuota().AssetStorageQuotaGiB
		availableStorageQuota.DevelopmentStorageQuotaGiB -= child.GetQuota().DevelopmentStorageQuotaGiB
	}
	return availableStorageQuota, nil
}

// checkChildStorageQuota checks if the new quota is valid against its children's quota and used quota
func (m *InternalQuotaManager) checkChildStorageQuota(
	currentNode *node.TreeNode[*node.StorageQuota, string],
	newQuota node.StorageQuota,
	publicQuota node.StorageQuota,
	entityID string,
) error {
	// newQuota should be bigger equal than  sum of children's quota
	for _, childNode := range currentNode.GetChildren() {
		// if child is public node, we should use new publicQuota instead of child's quota
		if node.IsPublicStorageID(childNode.GetID()) {
			newQuota.AssetStorageQuotaGiB -= publicQuota.AssetStorageQuotaGiB
			newQuota.DevelopmentStorageQuotaGiB -= publicQuota.DevelopmentStorageQuotaGiB
		} else {
			newQuota.AssetStorageQuotaGiB -= childNode.GetQuota().AssetStorageQuotaGiB
			newQuota.DevelopmentStorageQuotaGiB -= childNode.GetQuota().DevelopmentStorageQuotaGiB
		}
		if newQuota.AssetStorageQuotaGiB < 0 {
			zap.S().Error("new asset storage quota is less than sum of children's asset storage quota",
				zap.String("entityID", entityID))
			return fmt.Errorf("new asset storage quota is less than sum of children's asset storage quota, "+
				"entityID: %s", entityID)
		}
		if newQuota.DevelopmentStorageQuotaGiB < 0 {
			zap.S().Error("new development storage quota is less than sum of children's development storage "+
				"quota", zap.String("entityID", entityID))
			return fmt.Errorf("new development storage quota is less than sum of children's development s"+
				"torage quota, entityID: %s", entityID)
		}
	}
	// for public or user's node, newQuota should be >= used quota
	// only user and public node have used quota, other nodes' used quota is always 0,
	// so we only need to check user and public node
	if node.IsUserStorageID(entityID) || node.IsPublicStorageID(entityID) {
		if m.storageQuotaCache.GetUsedRootNode() == nil {
			return nil
		}
		usedNode := m.storageQuotaCache.GetUsedRootNode().FindNodeByID(entityID)
		// usedNode may be nil, if the user or public node has no used quota
		// in this case, we don't need to check used quota
		if usedNode == nil {
			return nil
		}
		// usedNode only has asset storage used, don't care about development storage used
		if commonapi.GiBToBytes(newQuota.AssetStorageQuotaGiB) < usedNode.GetQuota().AssetStorageUsedBytes {
			zap.S().Error("new asset storage quota is less than used asset storage quota",
				zap.String("entityID", entityID))
			return fmt.Errorf("new asset storage quota is less than used asset storage quota, "+
				"entityID: %s", entityID)
		}
	}
	return nil
}

// updateStorageQuota updates storage quota in db and cache
func (m *InternalQuotaManager) updateStorageQuota(
	request *pbcenter.UpdateStorageQuotaRequest,
	currentNode *node.TreeNode[*node.StorageQuota, string],
	entityID string,
) error {
	if err := m.updateStorageQuotaInDB(request.EntityType, entityID, request.GetStorageQuota(), types.UUID{}); err != nil {
		return err
	}
	// update cache
	currentNode.SetQuota(&node.StorageQuota{
		AssetStorageQuotaGiB:       request.StorageQuota.AssetQuota.TotalQuota,
		DevelopmentStorageQuotaGiB: request.StorageQuota.DevelopmentQuota.TotalQuota,
	})
	childPublicID := node.GetPublicStorageID(entityID)
	childPublicNode := currentNode.FindNodeByID(childPublicID)
	// update public node quota
	childPublicNode.SetQuota(&node.StorageQuota{
		AssetStorageQuotaGiB:       request.StorageQuota.AssetQuota.ShareQuota,
		DevelopmentStorageQuotaGiB: request.StorageQuota.DevelopmentQuota.ShareQuota,
	})
	return nil
}

// updateStorageQuotaInDB updates storage quota in db within a transaction
func (m *InternalQuotaManager) updateStorageQuotaInDB(entityType string,
	entityID string,
	storageQuotaInfo *pbcommon.StorageQuota,
	projectID types.UUID,
) error {
	err := m.db.Transaction(func(tx *gorm.DB) error {
		// update db
		// get storage quota list by entityID
		storageQuotaList, err := m.accessor.ListStorageQuotas(tx, &dbmodel.StorageQuotaQueryParam{
			BaseQueryParams: dbmodel.BaseQueryParams{
				EntityType:  entityType,
				EntityIDStr: entityID,
				ProjectID:   projectID,
			},
		})
		if err != nil {
			zap.S().Error("list storage quota failed", zap.String("entityID", entityID),
				zap.Error(err))
			return err
		}
		if len(storageQuotaList) == 0 {
			zap.S().Error("storage quota not found", zap.String("entityID", entityID),
				zap.String("entityType", entityType))
			return errors.NewRPCErrorf(codes.QueryQuotaErr, "storage quota not found, entityID: %s, "+
				"entityType: %s", entityID, entityType)
		}
		// update storage quota items
		for _, storageQuota := range storageQuotaList {
			switch storageQuota.StorageQuotaType {
			case api.StorageQuotaTypeDevelopment:
				storageQuota.StorageQuotaGiB = storageQuotaInfo.DevelopmentQuota.TotalQuota
			case api.StorageQuotaTypeAsset:
				storageQuota.StorageQuotaGiB = storageQuotaInfo.AssetQuota.TotalQuota
			case api.StorageQuotaTypeDevelopmentShare:
				storageQuota.StorageQuotaGiB = storageQuotaInfo.DevelopmentQuota.ShareQuota
			case api.StorageQuotaTypeAssetShare:
				storageQuota.StorageQuotaGiB = storageQuotaInfo.AssetQuota.ShareQuota
			}
		}
		err = m.accessor.SaveStorageQuotas(tx, storageQuotaList)
		if err != nil {
			zap.S().Error("save storage quota failed", zap.String("entityID",
				entityID), zap.Error(err))
			return err
		}
		return nil
	})
	if err != nil {
		zap.S().Error("update storage quota failed", zap.String("entityID", entityID),
			zap.Error(err))
		return err
	}
	return nil
}

// SaveUserStorageQuota saves user's storage quota
// 1. check if user's storage quota exceed parent's available storage quota
// 2. check if user's storage quota is less than used storage quota
// 3. update user's storage quota in db and cache
func (m *InternalQuotaManager) SaveUserStorageQuota(request *pbcenter.UserStorageQuota) (err error) { //nolint // complexity
	// 1. get user's project storage node
	userID := node.GetUserStorageID(types.MustParseUUID(request.ProjectId), request.UserId)
	parentNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(request.ProjectId)
	if parentNode == nil {
		zap.S().Panicf("can not find user's parent storage node by id: %s", userID)
	}
	parentNode.LockNodeAndRelatives()
	defer parentNode.UnlockNodeAndRelatives()
	// 2. get user storage used node
	var usedNode *node.TreeNode[*node.UsedStorageQuota, string]
	if m.storageQuotaCache.GetUsedRootNode() != nil {
		usedNode = m.storageQuotaCache.GetUsedRootNode().FindNodeByID(userID)
	}
	// 3. check if exceed the user's asset storage quota
	parentCapabilityQuota := *(parentNode.GetQuota())
	var originalDevelopmentQuota int64
	for _, child := range parentNode.GetChildren() {
		if child.GetID() == userID {
			originalDevelopmentQuota = child.GetQuota().DevelopmentStorageQuotaGiB
			continue
		}
		parentCapabilityQuota.AssetStorageQuotaGiB -= child.GetQuota().AssetStorageQuotaGiB
		parentCapabilityQuota.DevelopmentStorageQuotaGiB -= child.GetQuota().DevelopmentStorageQuotaGiB
	}
	if parentCapabilityQuota.AssetStorageQuotaGiB < request.AssetStorageQuotaGib {
		zap.S().Errorf("user's asset storage quota(%v) exceeds parent's available asset storage quota(%v), "+
			"userID: %s", parentCapabilityQuota.AssetStorageQuotaGiB, request.AssetStorageQuotaGib, userID)
		return errors.NewRPCErrorf(codes.QuotaCheckErr,
			"user's asset storage quota exceeds parent's available asset storage quota, userID: %s", userID)
	}
	if parentCapabilityQuota.DevelopmentStorageQuotaGiB < request.DevelopmentStorageQuotaGib {
		zap.S().Errorf("user's development storage quota(%v) exceeds parent's available development "+
			"storage quota(%v), userID: %s", parentCapabilityQuota.DevelopmentStorageQuotaGiB,
			request.DevelopmentStorageQuotaGib, userID)
		return errors.NewRPCErrorf(codes.QuotaCheckErr, "user's development storage quota exceeds parent's "+
			"available development storage quota, userID: %s", userID)
	}
	// 4. check if less than used quota
	if usedNode != nil {
		if commonapi.GiBToBytes(request.AssetStorageQuotaGib) < usedNode.GetQuota().AssetStorageUsedBytes {
			zap.S().Errorf("user's asset storage used(%v) exceeds user's asset storage quota(%v), userID: %s",
				usedNode.GetQuota().AssetStorageUsedBytes, commonapi.GiBToBytes(request.AssetStorageQuotaGib), userID)
			return errors.NewRPCErrorf(codes.QuotaCheckErr,
				"user's asset storage used exceeds user's asset storage quota, userID: %s, used: %v, quota: %v",
				userID, usedNode.GetQuota().AssetStorageUsedBytes, commonapi.GiBToBytes(request.AssetStorageQuotaGib))
		}
	}
	// if don't exist in cache, create a new node and add it to the parent node else update the existing node's quota in cache create directory and set quota in filesystem
	path := hierarchy.GenerateDirectoryPath(api.StorageQuotaTypeDevelopment,
		request.OrganizationId, request.ProjectId, request.UserId)
	defer m.handleUserStorageQuotaRollback(err, path, originalDevelopmentQuota)
	currentNode := parentNode.FindNodeByID(userID)
	if currentNode == nil { //nolint // complexity
		// first create user's storage quota in db  4.1 create directory in filesystem
		if err := m.createUserDirectoryWithQuota(path, request.DevelopmentStorageQuotaGib, true); err != nil {
			return err
		}
		// 4.3 save user's storage quota in db
		userStorageQuotaList := []*api.QuotaStorageItem{
			{
				OrganizationID:   types.MustParseUUID(request.OrganizationId),
				ProjectID:        types.MustParseUUID(request.ProjectId),
				UserID:           request.UserId,
				StorageQuotaGiB:  request.AssetStorageQuotaGib,
				OwnerType:        types.UserLevel,
				OwnerID:          strconv.FormatInt(request.UserId, 10),
				StorageQuotaType: api.StorageQuotaTypeAsset,
			},
			{
				OrganizationID:   types.MustParseUUID(request.OrganizationId),
				ProjectID:        types.MustParseUUID(request.ProjectId),
				UserID:           request.UserId,
				StorageQuotaGiB:  request.DevelopmentStorageQuotaGib,
				OwnerType:        types.UserLevel,
				OwnerID:          strconv.FormatInt(request.UserId, 10),
				StorageQuotaType: api.StorageQuotaTypeDevelopment,
			},
		}
		if err = m.accessor.SaveStorageQuotas(m.db, userStorageQuotaList); err != nil {
			return errors.NewRPCErrorf(codes.StorageQuotaCreateErr,
				"set user directory quota failed, path: %s, err: %v", path, err)
		}
		// 4.4 add user's storage quota node in cache
		chileNode := node.BuildStorageNode(
			userID,
			types.OwnerTypeUser,
			&node.StorageQuota{
				AssetStorageQuotaGiB:       request.AssetStorageQuotaGib,
				DevelopmentStorageQuotaGiB: request.DevelopmentStorageQuotaGib,
			},
		)
		chileNode.Lock() // parentNode.UnlockRelatedNode will unlock it
		parentNode.AddChild(chileNode)
	} else {
		// update directory quota in filesystem
		if err = m.createUserDirectoryWithQuota(path, request.DevelopmentStorageQuotaGib, false); err != nil {
			return errors.NewRPCError(codes.StorageQuotaUpdateErr, "set user directory quota failed")
		}
		// 5. update user's storage quota in db
		if err = m.updateStorageQuotaInDB(types.UserLevel, strconv.FormatInt(request.UserId, 10),
			&pbcommon.StorageQuota{
				DevelopmentQuota: &pbcommon.StorageQuotaMeta{
					TotalQuota: request.DevelopmentStorageQuotaGib,
				},
				AssetQuota: &pbcommon.StorageQuotaMeta{
					TotalQuota: request.AssetStorageQuotaGib,
				},
			}, types.MustParseUUID(request.ProjectId)); err != nil {
			return errors.NewRPCError(codes.StorageQuotaDBUpdateErr, "update user directory quota failed")
		}
		// update user's storage quota in cache
		currentNode.SetQuota(&node.StorageQuota{
			AssetStorageQuotaGiB:       request.AssetStorageQuotaGib,
			DevelopmentStorageQuotaGiB: request.DevelopmentStorageQuotaGib,
		})
	}
	return nil
}

func (m *InternalQuotaManager) createUserDirectoryWithQuota(path string, quotaGiB int64, createDir bool) error {
	if createDir {
		err := m.fileSystem.CreateDirectory(path)
		if err != nil && !nativeErrors.Is(err, os.ErrExist) {
			return errors.NewRPCErrorf(codes.CreateDirErr, "create user directory failed, path: %s, err: %v", path, err)
		}
	}
	err := m.fileSystem.SetDirectoryQuota(path, &commonapi.QuotaSetting{
		MaxSize:  quotaGiB,
		SizeType: commonapi.GiB_UNIT,
		Soft:     false,
	})
	if err != nil {
		return errors.NewRPCErrorf(codes.StorageQuotaCreateErr,
			"set user directory quota failed, path: %s, err: %v", path, err)
	}
	return nil
}

func (m *InternalQuotaManager) handleUserStorageQuotaRollback(err error, path string, originalDevelopmentQuota int64) {
	// 如果是创建用户目录失败，则删除该目录
	if errors.IsError(err, codes.StorageQuotaCreateErr) {
		retryhandler.AddReq(retryhandler.Apply(func() error {
			err = m.fileSystem.RemoveDirectory(path)
			if err != nil && !nativeErrors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		},
			retryhandler.Key(path),
			retryhandler.Type(retryhandler.StorageRetryType),
			retryhandler.Attempts(0),
		))
		// 如果是升级用户目录配额失败，则回滚到原来的配额
	} else if errors.IsError(err, codes.StorageQuotaDBUpdateErr) {
		// rollback the directory quota
		retryhandler.AddReq(retryhandler.Apply(func() error {
			err = m.fileSystem.SetDirectoryQuota(path, &commonapi.QuotaSetting{
				MaxSize:  originalDevelopmentQuota,
				SizeType: commonapi.GiB_UNIT,
				Soft:     false,
			})
			if err != nil {
				return err
			}
			return nil
		},
			retryhandler.Key(path),
			retryhandler.Type(retryhandler.StorageRetryType),
			retryhandler.Attempts(0),
		))
	}
}

// PutStorageQuotaUsage put storage quota usage
func (m *InternalQuotaManager) PutStorageQuotaUsage(ctx context.Context,
	req *pb.StorageQuotaUsageRequest,
) (*pb.StorageQuotaResponse, error) {
	reply := make([]*pb.StorageQuotaResponseDetail, 0)
	logger := trace.GetLogger(ctx)
	for _, item := range req.StorageQuotaUsageList {
		err := m.storageQuotaCache.PutUsedStorageQuota(item)
		if err != nil {
			logger.Errorf("put used storage quota failed, entityID: %s, asset: (%s) %s, err: %v",
				item.EntityOrUserInfo, item.AssetType, item.AssetId, err)
			reply = append(reply, &pb.StorageQuotaResponseDetail{
				AssetId: item.AssetId,
				Pass:    false,
				Message: err.Error(),
			})
			continue
		}
		logger.Infof("put used storage quota success, entityID: %s, asset: (%s) %s",
			item.EntityOrUserInfo, item.AssetType, item.AssetId)
		reply = append(reply, &pb.StorageQuotaResponseDetail{
			AssetId: item.AssetId,
			Pass:    true,
			Message: "success",
		})
	}
	return &pb.StorageQuotaResponse{
		Items: reply,
	}, nil
}

// ListStorageQuotas list storage quotas for users
func (m *InternalQuotaManager) ListStorageQuotas(ctx context.Context,
	req *pb.ListStorageQuotaRequest,
) (*pb.ListStorageQuotaResponse, error) {
	logger := trace.GetLogger(ctx)
	reply := make(map[string]*pb.UserStorageQuotaMap)
	for _, userInfo := range req.UserStorageInfoList {
		userNodeID := node.GetUserStorageID(types.MustParseUUID(userInfo.ProjectId), userInfo.UserId)
		userCapabilityStorageNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(userNodeID)
		// 如果某个user的存储配额没找到，则直接跳过
		if userCapabilityStorageNode == nil {
			logger.Error("user storage quota node not found", zap.String("userNodeID", userNodeID))
			continue
		}
		if _, ok := reply[userInfo.ProjectId]; !ok {
			reply[userInfo.ProjectId] = &pb.UserStorageQuotaMap{
				UserStorageQuotaMap: make(map[int64]*pb.UserStorageQuota),
			}
		}

		reply[userInfo.ProjectId].UserStorageQuotaMap[userInfo.UserId] = &pb.UserStorageQuota{
			DevelopmentStorageQuotaGib: userCapabilityStorageNode.GetQuota().DevelopmentStorageQuotaGiB,
			AssetStorageQuotaGib:       userCapabilityStorageNode.GetQuota().AssetStorageQuotaGiB,
		}
	}
	return &pb.ListStorageQuotaResponse{
		StorageQuotaMap: reply,
	}, nil
}

// GetUserStorageQuota get user's storage quota
func (m *InternalQuotaManager) GetUserStorageQuota(ctx context.Context,
	request *pbcenter.GetUserStorageQuotaRequest,
) (*pbcenter.GetUserStorageQuotaResponse, error) {
	logger := trace.GetLogger(ctx)
	userNodeID := node.GetUserStorageID(types.MustParseUUID(request.ProjectId), request.UserId)
	userCapabilityStorageNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(userNodeID)
	// 如果某个user的存储配额没找到，则直接跳过
	if userCapabilityStorageNode == nil {
		logger.Error("user storage quota node not found", zap.String("userNodeID", userNodeID))
		return nil, errors.NewRPCErrorf(codes.InvalidArguments,
			"user storage quota node not found, userNodeID: %s", userNodeID)
	}
	reply := &pbcenter.GetUserStorageQuotaResponse{
		Quota: &pbcenter.UserStorageQuota{
			DevelopmentStorageQuotaGib: userCapabilityStorageNode.GetQuota().DevelopmentStorageQuotaGiB,
			AssetStorageQuotaGib:       userCapabilityStorageNode.GetQuota().AssetStorageQuotaGiB,
		},
	}
	usedNode := m.storageQuotaCache.GetUsedRootNode().FindNodeByID(userNodeID)
	if usedNode != nil {
		reply.Used = &pbcenter.UsedStorageQuota{
			AssetStorageUsedBytes: usedNode.GetQuota().AssetStorageUsedBytes,
		}
	}
	return reply, nil
}
