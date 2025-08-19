package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"gorm.io/gorm"
)

// QuotaPackageQueryParam defines the parameters for querying quota packages
type QuotaPackageQueryParam struct {
	PackageModel string
	MachineModel string
	Paging       types.Paging
}

// ListQuotaPackages defines a method to list quota packages based on the provided parameters
func (q *quotaAccessor) ListQuotaPackages(db *gorm.DB, params *QuotaPackageQueryParam) ([]*api.QuotaPackage, error) {
	var quotaPackages []*api.QuotaPackage
	query := db.Model(&api.QuotaPackage{})
	// 根据机型筛选
	if params.MachineModel != "" {
		query = query.Where("machine_model = ?", params.MachineModel)
	}
	// 根据套餐类型（GPU or CPU）筛选
	if params.PackageModel != "" {
		query = query.Where("package_model = ?", params.PackageModel)
	}
	paging := params.Paging
	// if pageSize is less than 0, it can query all records
	// if pageSize is 0, it will return the first 10 records
	if paging.PageSize >= 0 && paging.Page >= 0 {
		query = query.Offset(paging.Offset()).Limit(paging.LimitOrDefault(10))
	}

	query = query.Order(fmt.Sprintf("%s %s", paging.SortOrDefault("created_at"), paging.OrderOrDefault("desc")))
	if err := query.Find(&quotaPackages).Error; err != nil {
		return nil, err
	}
	return quotaPackages, nil
}
