package dbmodel

import (
	"fmt"
	"slices"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// getOrderSort get the "order sort" string based on order and sort
func getOrderSort(paging types.Paging) string {
	return paging.SortOrDefault("created_at") + " " + paging.OrderOrDefault("desc")
}

// convertMemberRaw convert the MemberInfoRaw to MemberInfo
func convertMemberRaw(memberRaw *api.MemberInfoRaw) *api.MemberInfo {
	if memberRaw != nil {
		var roleIDs []int64
		if memberRaw.RoleIDsStr != "" {
			roleIDs = util.ConvertIntStringToSlice(memberRaw.RoleIDsStr)
		}

		return &api.MemberInfo{
			SimplifiedUserInfo: memberRaw.SimplifiedUserInfo,
			RoleIDs:            roleIDs,
		}
	}
	return nil
}

// EqualMemberSlice compare if the two MemberInfo slices contain same items with same order
func EqualMemberSlice(a, b []*api.MemberInfo) bool {
	if len(a) != len(b) {
		return false
	}

	for i, memberA := range a {
		if !EqualMemberInfos(memberA, b[i]) {
			return false
		}
	}

	return true
}

// EqualMemberInfos compare if the two MemberInfo are same
func EqualMemberInfos(m1, m2 *api.MemberInfo) bool {
	if m1 == m2 {
		return true
	}

	if m1.ID != m2.ID ||
		m1.Username != m2.Username ||
		m1.DisplayName != m2.DisplayName ||
		m1.Email != m2.Email ||
		m1.Deleted != m2.Deleted {
		return false
	}

	slices.Sort(m1.RoleIDs)
	slices.Sort(m2.RoleIDs)
	return slices.Equal(m1.RoleIDs, m2.RoleIDs)
}

func getOrgUnits[T any](db *gorm.DB, queryParams *api.QueryOrgUnitsParam, model T) ([]T, int64, error) {
	tx := db.Model(&model).Select("*")

	if queryParams.Status != "" {
		tx = tx.Where("status = ?", queryParams.Status)
	}
	if queryParams.KeepStorageOnDelete {
		tx = tx.Where("keep_storage_on_delete = ?", true)
	}
	if len(queryParams.IDs) > 0 {
		tx = tx.Where("id IN ?", queryParams.IDs)
	}
	if queryParams.Name != "" {
		tx = tx.Where("name LIKE ?", fmt.Sprintf("%%%s%%", util.EscapeLikePattern(queryParams.Name)))
	}
	if queryParams.Deleted {
		tx = tx.Unscoped().Where("deleted_at IS NOT NULL")
	}
	if len(queryParams.OwnerIDs) > 0 {
		tx = tx.Where("owner IN ?", queryParams.OwnerIDs)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	paging := queryParams.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}

	if queryParams.Deleted {
		// when querying deleted items, sort by deleted time by default
		tx = tx.Order(paging.SortOrDefault("deleted_at") + " " + paging.OrderOrDefault("desc"))
	} else {
		tx = tx.Order(getOrderSort(paging))
	}

	var results []T
	if err := tx.Find(&results).Error; err != nil {
		return nil, 0, err
	}
	return results, total, nil
}

func getOrgUnitsStatusCount[T any](db *gorm.DB, filterColumns map[string]interface{}, model T) (map[string]int64,
	error,
) {
	type StatusCount struct {
		Status string `gorm:"column:status"`
		Count  int64  `gorm:"column:count"`
	}

	tx := db.Model(&model).
		Select("status, COUNT(*) as count").
		Where("deleted_at IS NULL")

	for k, v := range filterColumns {
		tx = tx.Where(k+" = ?", v)
	}

	var results []StatusCount
	err := tx.Group("status").
		Find(&results).Error
	if err != nil {
		return nil, err
	}

	statusCountMap := make(map[string]int64)
	for _, result := range results {
		statusCountMap[result.Status] = result.Count
	}

	return statusCountMap, nil
}
