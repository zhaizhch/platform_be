package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	datainternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/internalapi"
	imageapi "gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/api"
	modelinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	storagequotacache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/storage_quota_cache"

	"go.uber.org/zap"
)

// RestoreStorageQuotaFromFailover 存储配额的恢复
func (m *InternalQuotaManager) RestoreStorageQuotaFromFailover(mockFileSystem bool) {
	// 1. restore quota from failover
	// 1.1 恢复entity quota node
	if err := m.restoreStorageQuotaNode(); err != nil {
		zap.S().Panicf("unable to restore storage quota: %v", err)
	}
	// 2. restore asset used quota
	// 2.1 恢复asset used quota node （user's storage quota or public storage quota）
	if err := m.restoreUsedStorageQuotaNode(); err != nil {
		zap.S().Panicf("unable to restore used storage quota: %v", err)
	}
	// 3. restore directory and enforce quota in filesystem
	if err := m.syncStorageQuotaWithFilesystem(mockFileSystem); err != nil {
		zap.S().Panicf("unable to sync storage quota with filesystem: %v", err)
	}
}

// restoreQuotaNode restore storage quota node from db
func (m *InternalQuotaManager) restoreStorageQuotaNode() error {
	// 1. list all storage quota from db
	storageQuotas, err := m.accessor.ListStorageQuotas(m.db, &dbmodel.StorageQuotaQueryParam{})
	if err != nil {
		return err
	}
	// 2. for each storage quota, restore to cache
	storageQuotaByOwner := groupStorageQuotaByOwner(storageQuotas)
	for _, entityType := range []string{types.PlatformLevel, types.OrganizationLevel, types.ProjectLevel, types.UserLevel} {
		for entityID, items := range storageQuotaByOwner[entityType] {
			// 根据storageItem组装storageQuota
			quota := &node.StorageQuota{}
			for _, item := range items {
				if item.StorageQuotaType == api.StorageQuotaTypeAsset ||
					item.StorageQuotaType == api.StorageQuotaTypeAssetShare {
					quota.AssetStorageQuotaGiB += item.StorageQuotaGiB
				} else {
					quota.DevelopmentStorageQuotaGiB += item.StorageQuotaGiB
				}
			}
			currentNode := node.BuildStorageNode(entityID, types.StringToOwnerTypeMap[entityType], quota)
			if entityType == types.PlatformLevel {
				// 根节点
				m.storageQuotaCache.SetCapabilityRootNode(currentNode)
			} else {
				// 先找到父级节点，然后把当前节点加到父节点下面
				var parentNodeID types.UUID
				switch entityType {
				case types.OrganizationLevel:
					parentNodeID = commonapi.GetPlatformID()
				case types.ProjectLevel:
					parentNodeID = items[0].OrganizationID
				case types.UserLevel:
					parentNodeID = items[0].ProjectID
				}
				parentNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(parentNodeID.String())
				if parentNode == nil {
					zap.S().Panicf("parent storage quota node %s not found for entity %s of type %s",
						parentNodeID.String(), entityID, entityType)
				}
				parentNode.AddChild(currentNode)
			}
		}
	}
	zap.S().Info("restore storage quota from db to cache successfully")
	m.storageQuotaCache.GetCapabilityRootNode().PrintTree(0)
	return nil
}

// groupStorageQuotaByOwner 按照属主类型和属主ID进行分组
// 返回值 map[entityType]map[entityID][]*api.QuotaStorageItem
// entityType: 平台、组织、项目、用户
// entityID: 平台ID、组织ID、项目ID、用户存储ID(由projectID+userID组成)、公共存储ID(由entityID+public组成)
func groupStorageQuotaByOwner(storageQuotas []*api.QuotaStorageItem) map[string]map[string][]*api.QuotaStorageItem {
	reply := make(map[string]map[string][]*api.QuotaStorageItem, 4)
	for _, item := range storageQuotas {
		var entityType, entityID string
		if item.StorageQuotaType == api.StorageQuotaTypeDevelopment || //nolint // complex nested blocks
			item.StorageQuotaType == api.StorageQuotaTypeAsset {
			// 如果是用户的目录，则entityID是由project+userID组成的
			if item.OwnerType == types.UserLevel {
				entityID = node.GetUserStorageID(item.ProjectID, item.UserID)
			} else {
				entityID = item.OwnerID
			}
			entityType = item.OwnerType
		} else {
			// 共享目录的entityID是由OwnerID+public组成的
			entityID = node.GetPublicStorageID(item.OwnerID)
			// 项目共享和用户的目录属于同一级
			if item.OwnerType == types.ProjectLevel {
				entityType = types.UserLevel
			} else {
				// eg: 平台共享目录属于组织一级的
				entityType = types.OwnerTypeStringMap[types.StringToOwnerTypeMap[item.OwnerType]-1]
			}
		}
		if _, ok := reply[entityType]; !ok {
			reply[entityType] = make(map[string][]*api.QuotaStorageItem, len(storageQuotas)/2)
		}
		if _, ok := reply[entityType][entityID]; !ok {
			reply[entityType][entityID] = make([]*api.QuotaStorageItem, 0, 2)
		}
		reply[entityType][entityID] = append(reply[entityType][entityID], item)
	}
	return reply
}

func (m *InternalQuotaManager) restoreUsedStorageQuotaNode() error {
	// 构建一颗和capabilityQuotaTree一样结构的usedQuotaTree
	m.buildUsedStorageQuotaTree(m.storageQuotaCache.GetCapabilityRootNode())

	// AI 资产模块提供internal api。信息包括组织、项目、用户、属主类型、属主大小、reversion ID、所扣减配额的大小
	err := m.restoreImageUsedStorageQuota()
	if err != nil {
		return err
	}
	err = m.restoreDataUsedStorageQuota()
	if err != nil {
		return err
	}
	err = m.restoreModelUsedStorageQuota()
	if err != nil {
		return err
	}
	// 打印used quota tree
	m.storageQuotaCache.GetUsedRootNode().PrintTree(0)
	return nil
}

func (m *InternalQuotaManager) restoreImageUsedStorageQuota() error {
	imageInfos, err := imageapi.GetImageQuotaUsage(m.db)
	if err != nil {
		zap.S().Errorf("failed to get image quota usage: %v", err)
		return err
	}
	for _, img := range imageInfos.ActiveImages {
		var nodeID string
		// user storage or public storage
		// user storage id = projectID_userID
		// public storage id = ownerID_public
		var userID int64
		var parsErr error
		if img.OwnerType == types.OwnerTypeUser.String() {
			userID, parsErr = strconv.ParseInt(img.OwnerID, 10, 64)
			if parsErr != nil {
				zap.S().Panicf("unable to parse owner id %s: %v", img.OwnerID, parsErr)
			}
			nodeID = node.GetUserStorageID(types.MustParseUUID(img.ProjectID), userID)
		} else {
			nodeID = node.GetPublicStorageID(img.OwnerID)
		}
		usedStorageNode := m.storageQuotaCache.GetUsedRootNode().FindNodeByID(nodeID)
		if usedStorageNode == nil {
			if m.IsUserOrProjectExist(types.MustParseUUIDContainEmptyStr(img.OrganizationID),
				types.MustParseUUIDContainEmptyStr(img.ProjectID), userID) {
				zap.S().Panicf("used storage node %s not found", nodeID)
			}
			zap.S().Warnf("used storage node %s not found, skip it", nodeID)
			continue
		}
		if usedStorageNode.GetQuota().AssetStorageDetail[node.AssetTypeImage] == nil {
			usedStorageNode.GetQuota().AssetStorageDetail[node.AssetTypeImage] = make(map[types.UUID]int64)
		}
		usedStorageNode.GetQuota().
			AssetStorageDetail[node.AssetTypeImage][types.MustParseUUID(img.ID)] = img.Size
		storagequotacache.SumUsedStorageQuota(usedStorageNode)
	}
	return nil
}

func (m *InternalQuotaManager) restoreDataUsedStorageQuota() error {
	dataInfos, err := datainternalapi.GetDatasetVersionQuotaUsage(m.db)
	if err != nil {
		zap.S().Errorf("failed to get dataset version quota usage: %v", err)
		return err
	}
	for _, data := range dataInfos.ActiveVersions {
		nodeID := getNodeID(data.OwnerType, data.ProjectID, data.OrganizationID, data.OwnerID)
		usedStorageNode := m.storageQuotaCache.GetUsedRootNode().FindNodeByID(nodeID)
		if usedStorageNode == nil {
			if m.IsUserOrProjectExist(types.MustParseUUIDContainEmptyStr(data.OrganizationID),
				types.MustParseUUIDContainEmptyStr(data.ProjectID), data.OwnerID) {
				zap.S().Panicf("used storage node %s not found", nodeID)
			}
			zap.S().Warnf("used storage node %s not found, skip it", nodeID)
			continue
		}
		if usedStorageNode.GetQuota().AssetStorageDetail[node.AssetTypeData] == nil {
			usedStorageNode.GetQuota().AssetStorageDetail[node.AssetTypeData] = make(map[types.UUID]int64)
		}
		usedStorageNode.GetQuota().AssetStorageDetail[node.AssetTypeData][types.MustParseUUID(data.
			VersionID)] = data.TotalSize
		storagequotacache.SumUsedStorageQuota(usedStorageNode)
	}
	return nil
}

func (m *InternalQuotaManager) restoreModelUsedStorageQuota() error {
	modelInfos, err := modelinternalapi.BatchGetModelRevisionQuotaUsages(context.Background(), m.db)
	if err != nil {
		zap.S().Errorf("failed to get model revision quota usage: %v", err)
		return err
	}
	for _, model := range modelInfos.QuotaUsages {
		var projectID, organizationID string
		var userID int64
		if model.ProjectID != nil {
			projectID = *model.ProjectID
		}
		if model.OrganizationID != nil {
			organizationID = *model.OrganizationID
		}
		ownerType := model.OwnerType
		if types.OwnerType(ownerType).String() == types.OwnerTypeUser.String() && model.OwnerID != nil {
			var parseErr error
			userID, parseErr = strconv.ParseInt(*model.OwnerID, 10, 64)
			if parseErr != nil {
				zap.S().Panicf("unable to parse owner id %s: %v", *model.OwnerID, parseErr)
			}
		}
		nodeID := getNodeID(types.OwnerType(ownerType).String(), projectID, organizationID, userID)
		usedStorageNode := m.storageQuotaCache.GetUsedRootNode().FindNodeByID(nodeID)
		if usedStorageNode == nil {
			if m.IsUserOrProjectExist(types.MustParseUUIDContainEmptyStr(organizationID),
				types.MustParseUUIDContainEmptyStr(projectID), userID) {
				zap.S().Panicf("used storage node %s not found", nodeID)
			}
			zap.S().Warnf("used storage node %s not found, skip it", nodeID)
			continue
		}
		if usedStorageNode.GetQuota().AssetStorageDetail[node.AssetTypeModel] == nil {
			usedStorageNode.GetQuota().AssetStorageDetail[node.AssetTypeModel] = make(map[types.UUID]int64)
		}
		usedStorageNode.GetQuota().AssetStorageDetail[node.AssetTypeModel][types.MustParseUUID(model.
			RevisionID)] = model.TotalSize
		storagequotacache.SumUsedStorageQuota(usedStorageNode)
	}
	return nil
}

// IsUserOrProjectExist 检查用户是否存在且是项目成员，或者项目是否存在
// 如果userID为0，则只检查项目是否存在
func (m *InternalQuotaManager) IsUserOrProjectExist(organizationID, projectID types.UUID, userID int64) bool {
	if organizationID.IsEmpty() && projectID.IsEmpty() {
		return true
	}
	orgUnits := make([]*internalapi.OrgUnit, 0, 1)
	var entityID types.UUID
	if projectID.IsEmpty() {
		entityID = organizationID
		orgUnits = append(orgUnits, &internalapi.OrgUnit{
			Type: types.OrganizationLevel,
			ID:   organizationID,
		})
	} else {
		entityID = projectID
		orgUnits = append(orgUnits, &internalapi.OrgUnit{
			Type: types.ProjectLevel,
			ID:   projectID,
		})
	}
	orgUnitMap, badIDs, err := internalapi.GetOrgUnitsWithIDs(m.db, orgUnits, false)
	if err != nil || len(badIDs) > 0 {
		zap.S().Errorf("get org units from pm failed: err=%v, badIDs=%v", err, badIDs)
		return false
	}
	if _, ok := orgUnitMap[entityID.String()]; !ok {
		zap.S().Warnf("project %s not found in pm", projectID.String())
		return false
	}
	if orgUnitMap[entityID.String()].Status == commonapi.DELETING {
		return false
	}
	if userID != 0 {
		ok, err := internalapi.IsMemberOfOrgUnit(m.db, userID, *orgUnits[0])
		if err != nil {
			zap.S().Warnf("check user %d is member of project %s failed: %v", userID, entityID.String(), err)
			return false
		}
		if !ok {
			zap.S().Warnf("user %d is not member of project %s", userID, entityID.String())
			return false
		}
	}
	return true
}

func getNodeID(ownerType, projectID, organizationID string, ownerID int64) string {
	// user storage or public storage
	// user storage id = projectID_userID
	// public storage id = ownerID_public
	var nodeID string
	switch ownerType {
	case types.OwnerTypeUser.String():
		nodeID = node.GetUserStorageID(types.MustParseUUID(projectID), ownerID)
	case types.OwnerTypeProject.String():
		nodeID = node.GetPublicStorageID(projectID)
	case types.OwnerTypeOrganization.String():
		nodeID = node.GetPublicStorageID(organizationID)
	case types.OwnerTypePlatform.String():
		nodeID = node.GetPublicStorageID(commonapi.GetPlatformID().String())
	default:
		zap.S().Panicf("unknown owner type %s", ownerType)
	}
	return nodeID
}

func (m *InternalQuotaManager) buildUsedStorageQuotaTree(capabilityNode *node.TreeNode[*node.StorageQuota, string],
) {
	if capabilityNode == nil {
		return
	}
	usedNode := node.BuildUsedStorageQuotaNode(capabilityNode.GetID())
	if capabilityNode.GetEntityIntType() == types.OwnerTypePlatform {
		// 根节点
		m.storageQuotaCache.SetUsedRootNode(usedNode)
	} else {
		parentUsedQuotaNode := m.storageQuotaCache.GetUsedRootNode().FindNodeByID(capabilityNode.GetParent().GetID())
		if parentUsedQuotaNode == nil {
			zap.S().Panicf("parent used quota node %s not found", capabilityNode.GetParent().GetID())
		}
		parentUsedQuotaNode.AddChild(usedNode)
	}
	for _, child := range capabilityNode.GetChildren() {
		m.buildUsedStorageQuotaTree(child)
	}
}

// syncStorageQuotaWithFilesystem 同步存储配额到文件系统
// 1. 遍历缓存中的存储配额节点，检查文件系统中是否存在对应的目录，如果不存在则panic异常
// 2. 检查文件系统中的目录是否有设置配额，如果没有设置或者设置的配额不正确，则更新为正确的配额
// 3. 遍历文件系统中的目录，检查缓存中是否存在对应的存储配额节点，如果不存在则删除该目录
// 注意：
// 创建时先创建目录再保存数据库，删除时先删除数据库再删除目录。所以不会出现数据库中有而目录不存在的情况
// 但是可能会出现目录存在而数据库中没有的情况，这种需要将文件目录进行删除
func (m *InternalQuotaManager) syncStorageQuotaWithFilesystem(mockFileSystem bool) error {
	if mockFileSystem {
		return nil
	}
	storageRootNode := m.storageQuotaCache.GetCapabilityRootNode()
	if storageRootNode == nil {
		zap.S().Warn("storage quota root node is nil, skip check storage quota in filesystem")
		return nil
	}
	directoryNode, err := m.fileSystem.ListDirectory()
	if err != nil {
		return err
	}
	storageMap := storageRootNode.ToMap()
	directoryMap := directoryNode.ToMap()
	// 创建时先创建目录再保存数据库，删除时先删除数据库再删除目录。所以不会出现数据库中有而目录不存在的情况
	for id, storageNode := range storageMap {
		// 平台和平台共享的目录不一致，需要做一下转换。
		hostRoot := m.fileSystem.GetHostRoot()
		parts := strings.Split(filepath.Clean(hostRoot), string(filepath.Separator))
		platformPath := parts[len(parts)-1]
		if id == commonapi.GetPlatformID().String() {
			id = platformPath
		} else if id == node.GetPublicStorageID(commonapi.GetPlatformID().String()) {
			id = node.GetPublicStorageID(platformPath)
		}
		if dirNode, ok := directoryMap[id]; ok {
			// check quota; local filesystem不支持配额，设置为-1， 不做检测
			// 如果配额不一致，更新
			// 只有叶子节点拥有enforce quota
			if dirNode.Quota >= 0 && storageNode.GetQuota().AssetStorageQuotaGiB != dirNode.Quota {
				// enforce quota
				retryhandler.AddReq(retryhandler.Apply(func() error {
					return m.fileSystem.SetDirectoryQuota(dirNode.Path, &commonapi.QuotaSetting{
						MaxSize:  storageNode.GetQuota().AssetStorageQuotaGiB,
						SizeType: commonapi.GiB_UNIT,
						Soft:     false,
					})
				},
					retryhandler.Key(dirNode.Path),
					retryhandler.Type(retryhandler.StorageRetryType),
					retryhandler.Attempts(0),
				))
			}
		} else { // 如果数据库中有而文件系统中没有，此事异常，panic待管理员解决
			zap.S().Panicf(
				"storage quota id %s exists in db but not in filesystem, please check it manually", id)
		}
	}
	// 如果文件系统中有而数据库中没有，则删除目录
	for id, dirNode := range directoryMap {
		if _, ok := storageMap[id]; !ok {
			retryhandler.AddReq(retryhandler.Apply(func() error {
				err = m.fileSystem.RemoveDirectory(dirNode.Path)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				return nil
			},
				retryhandler.Key(dirNode.Path),
				retryhandler.Type(retryhandler.StorageRetryType),
				retryhandler.Attempts(0),
			))
		}
	}
	return nil
}
