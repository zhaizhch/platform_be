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
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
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
func (qm *QuotaManager) GetQuota(
	ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (reply *pbcenter.QuotaDetail, err error) {
	_ = ctx
	// 获取计算配额
	sumQuotaInfo, err := qm.getComputingQuotaDetail(
		request.EntityType,
		types.MustParseUUIDContainEmptyStr(request.EntityId),
	)
	if err != nil {
		return nil, err
	}
	quotaDetail := &pbcenter.QuotaDetail{
		Used: &pbcenter.QuotaResponse{
			ComputingQuotaMap: sumQuotaInfo.Used.ToPbComputingQuota(),
		},
		Quota: &pbcenter.QuotaResponse{
			ComputingQuotaMap: sumQuotaInfo.Total.ToPbComputingQuota(),
		},
		Available: &pbcenter.QuotaResponse{
			ComputingQuotaMap: sumQuotaInfo.Available.ToPbComputingQuota(),
		},
	}
	// get quota package info
	quotaPackageList, err := qm.accessor.ListQuotaPackages(qm.db, &dbmodel.QuotaPackageQueryParam{
		// 获取所有的配额包
		Paging: types.Paging{
			Page: -1,
		},
	})
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.AcceleratorPackageQueryErr,
			"list quota package error: %v", err)
	}
	quotaPackageMap := make(map[string]*api.QuotaPackage, len(quotaPackageList))
	for _, quotaPackage := range quotaPackageList {
		quotaPackageMap[quotaPackage.MachineModel] = quotaPackage
	}
	for machineModel, computingQuota := range quotaDetail.Quota.ComputingQuotaMap {
		if quotaPackage, ok := quotaPackageMap[machineModel]; ok {
			computingQuota.AcceleratorPackage = &pbcommon.ComputingResourceSpec{
				MachineModel:     machineModel,
				AcceleratorCount: quotaPackage.AcceleratorCount,
				CpuCores:         quotaPackage.CpuCores,
				HostMemMib:       quotaPackage.HostMemMib,
			}
		}
	}
	// 获取存储配额
	if request.EntityType == commonapi.Queue {
		// 队列不支持存储配额查询
		return quotaDetail, nil
	}
	storageQuotaInfo, err := qm.getStorageQuotaDetail(
		request.EntityType,
		types.MustParseUUIDContainEmptyStr(request.EntityId),
	)
	if err != nil {
		return nil, err
	}
	quotaDetail.Quota.StorageQuota = storageQuotaInfo.Total.ToPbStorageQuota()
	quotaDetail.Used.StorageQuota = storageQuotaInfo.Used.ToPbStorageQuota()
	quotaDetail.Available.StorageQuota = storageQuotaInfo.Available.ToPbStorageQuota()
	return quotaDetail, nil
}

// getComputingQuotaDetail 获取计算配额详情
func (qm *QuotaManager) getComputingQuotaDetail(
	entityType commonapi.EntityType,
	entityID types.UUID,
) (quotaInfo api.ComputingQuota, err error) {
	// 查询总配额
	totalQuota, err := qm.accessor.ListQuotaDetailByOwner(qm.db, &dbmodel.QuotaQueryParams{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityID:   entityID,
			EntityType: entityType,
		},
	})
	if err != nil {
		zap.S().Errorf("list quota detail by owner error: %v", err)
		return quotaInfo, errors.NewRPCError(
			codes.QueryQuotaErr,
			fmt.Sprintf("list quota detail by owner error: %v", err),
		)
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
	// available 等于 total 减去 used
	quotaInfo.Available = api.SubPriorityComputingResourceMap(quotaInfo.Total, quotaInfo.Used)
	return quotaInfo, err
}

// getStorageQuotaDetail 获取存储配额详情
func (qm *QuotaManager) getStorageQuotaDetail(
	entityType commonapi.EntityType,
	entityID types.UUID,
) (storageQuota api.StorageQuota, err error) {
	// 查询存储分配配额
	storageQuotas, err := qm.accessor.ListStorageQuotas(qm.db, &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityID:   entityID,
			EntityType: entityType,
		},
	})
	if err != nil {
		return storageQuota, err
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
		return storageQuota, err
	}
	bucketUsedStorageQuota(usedStorageQuotas, &storageQuota)
	// 计算可用存储配额
	storageQuota.Available = getAvailableStorageQuota(storageQuota.Total, storageQuota.Used)
	return storageQuota, nil
}

// bucketStorageQuota 对存储配额按照StorageQuotaType进行分类
func bucketStorageQuota(storageQuotas []*api.QuotaStorageItem, sumStorageQuota *api.StorageQuota) {
	for _, storageQuota := range storageQuotas {
		switch storageQuota.StorageQuotaType {
		case api.StorageQuotaTypeAsset:
			sumStorageQuota.Total.AssetQuota += storageQuota.StorageQuotaGiB
		case api.StorageQuotaTypeDevelopment:
			sumStorageQuota.Total.DevelopQuota += storageQuota.StorageQuotaGiB
		case api.StorageQuotaTypeAssetShare:
			sumStorageQuota.Total.AssetShare += storageQuota.StorageQuotaGiB
			// shared storage is a part of total storage
			sumStorageQuota.Used.AssetQuota += storageQuota.StorageQuotaGiB
		case api.StorageQuotaTypeDevelopmentShare:
			sumStorageQuota.Total.DevelopShare += storageQuota.StorageQuotaGiB
			// shared storage is a part of total storage
			sumStorageQuota.Used.DevelopQuota += storageQuota.StorageQuotaGiB
		}
	}
}

// bucketUsedStorageQuota 将subEntity中的存储配额按照StorageQuotaType分类, 加到相对应的UsedStorageQuota中
func bucketUsedStorageQuota(storageQuotas []*api.QuotaStorageItem, sumStorageQuota *api.StorageQuota) {
	for _, storageQuota := range storageQuotas {
		if storageQuota.StorageQuotaType == api.StorageQuotaTypeAsset {
			sumStorageQuota.Used.AssetQuota += storageQuota.StorageQuotaGiB
		} else if storageQuota.StorageQuotaType == api.StorageQuotaTypeDevelopment {
			sumStorageQuota.Used.DevelopQuota += storageQuota.StorageQuotaGiB
		}
	}
}

// getAvailableStorageQuota AvailableStorageQuota = TotalStorageQuota - UsedStorageQuota
func getAvailableStorageQuota(
	total commonapi.StorageQuotaDetail,
	used commonapi.StorageQuotaDetail,
) commonapi.StorageQuotaDetail {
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
