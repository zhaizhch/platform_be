package dbmodel

import (
	"slices"
	"strconv"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
)

// getOrderSort get the "order sort" string based on order and sort
func getOrderSort(paging types.Paging) string {
	return paging.SortOrDefault("created_at") + " " + paging.OrderOrDefault("desc")
}

func convertIntStringToSlice(intStr string) []int64 {
	strSlice := strings.Split(intStr, ",")
	intSlice := make([]int64, 0, len(strSlice))
	for _, strID := range strSlice {
		if id, err := strconv.ParseInt(strID, 10, 64); err == nil {
			intSlice = append(intSlice, id)
		}
	}
	return intSlice
}

// convertMemberRaw convert the MemberInfoRaw to MemberInfo
func convertMemberRaw(memberRaw *api.MemberInfoRaw) *api.MemberInfo {
	if memberRaw != nil {
		var roleIDs []int64
		if memberRaw.RoleIDsStr != "" {
			roleIDs = convertIntStringToSlice(memberRaw.RoleIDsStr)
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
