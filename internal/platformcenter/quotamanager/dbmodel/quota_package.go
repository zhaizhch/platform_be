package dbmodel

import (
	"gorm.io/gorm"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
)

// QuotaPackageQueryParam defines the parameters for querying quota packages
type QuotaPackageQueryParam struct {
	PackageModel int32
	MachineModel string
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
	if params.PackageModel != 0 {
		query = query.Where("package_model = ?", params.PackageModel)
	}
	if err := query.Find(&quotaPackages).Error; err != nil {
		return nil, err
	}
	return quotaPackages, nil
}
