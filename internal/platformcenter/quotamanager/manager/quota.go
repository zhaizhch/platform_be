package manager

import (
	"context"
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// QuotaManager 配额管理器 information: 这里的函数都是无状态的，可供platformcenter 内的quota-manager调用
type QuotaManager struct {
	db       *gorm.DB
	accessor dbmodel.QuotaAccessor
}

// NewQuotaManager 创建配额管理器， 提供给platformcenter下的quota-manager服务调用
func NewQuotaManager(db *gorm.DB) *QuotaManager {
	accessor := dbmodel.NewQuotaAccessor()
	manager := &QuotaManager{
		accessor: accessor,
		db:       db,
	}
	return manager
}

// GetQuota 获取配额详情
func (qm *QuotaManager) GetQuota(ctx context.Context, request *pbcenter.GetQuotaRequest) (reply *pbcenter.QuotaDetail, err error) {
	// 获取计算配额
	sumQuotaInfo, err := qm.getComputingQuotaDetail(commonapi.EntityType(request.EntityType), types.MustParseUUIDContainEmptyStr(request.EntityId))
	if err != nil {
		return nil, err
	}
	quotaDetailMap := make(map[string]*pbcenter.QuotaDetail)
	quotaDetailMap[request.EntityId] = &pbcenter.QuotaDetail{
		Used:      sumQuotaInfo.Used.ToPbEntityQuota(),
		Quota:     sumQuotaInfo.Total.ToPbEntityQuota(),
		Available: sumQuotaInfo.Available.ToPbEntityQuota(),
	}

	// 获取存储配额
	if request.EntityType == string(commonapi.Queue) {
		// 队列不支持存储配额查询
		return quotaDetailMap[request.EntityId], nil
	}
	storageQuotaInfo, err := qm.getStorageQuotaDetail(commonapi.EntityType(request.EntityType), types.MustParseUUIDContainEmptyStr(request.EntityId))
	if err != nil {
		return nil, err
	}
	quotaDetailMap[request.EntityId].Quota.QuotaInfo.StorageQuota = storageQuotaInfo.Total.ToPbStorageQuota()
	quotaDetailMap[request.EntityId].Used.QuotaInfo.StorageQuota = storageQuotaInfo.Used.ToPbStorageQuota()
	quotaDetailMap[request.EntityId].Available.QuotaInfo.StorageQuota = storageQuotaInfo.Available.ToPbStorageQuota()
	return quotaDetailMap[request.EntityId], nil
}

// getComputingQuotaDetail 获取计算配额详情
func (qm *QuotaManager) getComputingQuotaDetail(entityType commonapi.EntityType, entityID types.UUID) (quotaInfo api.ComputingQuota, err error) {
	// 查询总配额
	totalQuota, err := qm.accessor.ListQuotaDetailByOwner(qm.db, &dbmodel.QuotaQueryParams{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityID:   entityID,
			EntityType: entityType,
		},
	})
	if err != nil {
		zap.S().Errorf("list quota detail by owner error: %v", err)
		return quotaInfo, errors.NewRPCError(codes.QueryQuotaErr, fmt.Sprintf("list quota detail by owner error: %v", err))
	}
	// 查询已用配额
	var usedQuota api.ComputingQuotaItemList
	if entityType != commonapi.Queue {
		usedQuota, err = qm.accessor.SumQuotaDetail(qm.db, &dbmodel.QuotaQueryParams{
			BaseQueryParams: buildAllocationQueryParam(entityType, entityID),
		})
		if err != nil {
			zap.S().Errorf("sum quota detail error: %v", err)
			return quotaInfo, errors.NewRPCError(codes.QueryQuotaErr, fmt.Sprintf("sum quota detail error: %v", err))
		}
	}
	quotaInfo = api.ComputingQuota{
		Total: totalQuota.ToPriorityComputingResourceMap(),
		Used:  usedQuota.ToPriorityComputingResourceMap(),
	}
	// available = total - used
	quotaInfo.Available = api.SubPriorityComputingResourceMap(quotaInfo.Total, quotaInfo.Used)
	return
}

// getStorageQuotaDetail 获取存储配额详情
func (qm *QuotaManager) getStorageQuotaDetail(entityType commonapi.EntityType, entityID types.UUID) (storageQuota api.StorageQuota, err error) {
	// 查询存储分配配额
	storageQuotas, err := qm.accessor.ListStorageQuotas(qm.db, &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityID:   entityID,
			EntityType: entityType,
		},
	})
	if err != nil {
		return
	}
	bucketStorageQuota(storageQuotas, &storageQuota)
	// 查询已用存储配额
	queryParam := buildAllocationQueryParam(entityType, entityID)
	if queryParam.EntityType == commonapi.Queue {
		queryParam.EntityType = commonapi.User // 队列不支持存储配额查询，转换为用户
	}
	usedStorageQuotas, err := qm.accessor.ListStorageQuotas(qm.db, &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: queryParam,
	})
	if err != nil {
		return
	}
	bucketUsedStorageQuota(usedStorageQuotas, &storageQuota)
	// 计算可用存储配额
	storageQuota.Available = getAvailableStorageQuota(storageQuota.Total, storageQuota.Used)
	return
}

// bucketStorageQuota 对存储配额按照StorageQuotaType进行分类
func bucketStorageQuota(storageQuotas []*api.QuotaStorageItem, sumStorageQuota *api.StorageQuota) {
	for _, storageQuota := range storageQuotas {
		switch storageQuota.StorageQuotaType {
		case string(api.StorageQuotaTypeAsset):
			sumStorageQuota.Total.AssetQuota += storageQuota.StorageQuotaGiB
		case string(api.StorageQuotaTypeDevelopment):
			sumStorageQuota.Total.DevelopQuota += storageQuota.StorageQuotaGiB
		case string(api.StorageQuotaTypeAssetShare):
			sumStorageQuota.Total.AssetShare += storageQuota.StorageQuotaGiB
			// shared storage is a part of total storage
			sumStorageQuota.Used.AssetQuota += storageQuota.StorageQuotaGiB
		case string(api.StorageQuotaTypeDevelopmentShare):
			sumStorageQuota.Total.DevelopShare += storageQuota.StorageQuotaGiB
			// shared storage is a part of total storage
			sumStorageQuota.Used.DevelopQuota += storageQuota.StorageQuotaGiB
		}
	}
}

// bucketUsedStorageQuota 将subEntity中的存储配额按照StorageQuotaType分类, 加到相对应的UsedStorageQuota中
func bucketUsedStorageQuota(storageQuotas []*api.QuotaStorageItem, sumStorageQuota *api.StorageQuota) {
	for _, storageQuota := range storageQuotas {
		if storageQuota.StorageQuotaType == string(api.StorageQuotaTypeAsset) {
			sumStorageQuota.Used.AssetQuota += storageQuota.StorageQuotaGiB
		} else if storageQuota.StorageQuotaType == string(api.StorageQuotaTypeDevelopment) {
			sumStorageQuota.Used.DevelopQuota += storageQuota.StorageQuotaGiB
		}
	}
}

// getAvailableStorageQuota AvailableStorageQuota = TotalStorageQuota - UsedStorageQuota
func getAvailableStorageQuota(total commonapi.StorageQuotaDetail, used commonapi.StorageQuotaDetail) commonapi.StorageQuotaDetail {
	return commonapi.StorageQuotaDetail{
		AssetQuota:   total.AssetQuota - used.AssetQuota,
		DevelopQuota: total.DevelopQuota - used.DevelopQuota,
	}
}

func buildAllocationQueryParam(ownerType commonapi.EntityType, ownerID types.UUID) dbmodel.BaseQueryParams {
	switch ownerType {
	case commonapi.Platform:
		return dbmodel.BaseQueryParams{
			EntityType: commonapi.Organization,
		}
	case commonapi.Organization:
		return dbmodel.BaseQueryParams{
			EntityType:     commonapi.Project,
			OrganizationID: ownerID,
		}
	case commonapi.Project:
		return dbmodel.BaseQueryParams{
			EntityType: commonapi.Queue,
			ProjectID:  ownerID,
		}
	default:
		return dbmodel.BaseQueryParams{}
	}
}
