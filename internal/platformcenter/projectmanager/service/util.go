package service

import (
	"time"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
)

func ConvertOrganizationInfoList(orgList []*api.OrganizationInfo) []*pb.OrgUnitInfo {
	result := make([]*pb.OrgUnitInfo, len(orgList))
	for i, org := range orgList {
		result[i] = &pb.OrgUnitInfo{
			Id:   org.ID.String(),
			Name: org.Name,
			Creator: &authmanager.UserSimplifiedInfo{
				UserId:      org.CreatorID,
				UserName:    org.CreatorName,
				DisplayName: org.CreatorDisplayName,
				Email:       org.CreatorEmail,
				UserDeleted: org.CreatorDeleted,
			},
			Owner: &authmanager.UserSimplifiedInfo{
				UserId:      org.OwnerID,
				UserName:    org.OwnerName,
				DisplayName: org.OwnerDisplayName,
				Email:       org.OwnerEmail,
			},
			Status:      org.Status,
			CreatedAt:   org.CreatedAt.Format(time.RFC3339),
			Description: org.Description,
		}
	}
	return result
}

func ConvertProjectInfoList(projList []*api.ProjectInfo) []*pb.OrgUnitInfo {
	result := make([]*pb.OrgUnitInfo, len(projList))
	for i, proj := range projList {
		result[i] = &pb.OrgUnitInfo{
			Id:   proj.ID.String(),
			Name: proj.Name,
			Creator: &authmanager.UserSimplifiedInfo{
				UserId:      proj.CreatorID,
				UserName:    proj.CreatorName,
				DisplayName: proj.CreatorDisplayName,
				Email:       proj.CreatorEmail,
				UserDeleted: proj.CreatorDeleted,
			},
			Owner: &authmanager.UserSimplifiedInfo{
				UserId:      proj.OwnerID,
				UserName:    proj.OwnerName,
				DisplayName: proj.OwnerDisplayName,
				Email:       proj.OwnerEmail,
			},
			Status:      proj.Status,
			CreatedAt:   proj.CreatedAt.Format(time.RFC3339),
			Description: proj.Description,
		}
	}
	return result
}

// ConvertQueueInfoList convert the QueueInfo to pb.QueueInfo
func ConvertQueueInfoList(queueList []*api.QueueInfo) []*pb.QueueInfo {
	result := make([]*pb.QueueInfo, len(queueList))
	for i, queue := range queueList {
		result[i] = &pb.QueueInfo{
			Id:   queue.ID.String(),
			Name: queue.Name,
			Creator: &authmanager.UserSimplifiedInfo{
				UserId:      queue.CreatorID,
				UserName:    queue.CreatorName,
				DisplayName: queue.CreatorDisplayName,
				Email:       queue.CreatorEmail,
				UserDeleted: queue.CreatorDeleted,
			},
			Status:           queue.Status,
			CreatedAt:        queue.CreatedAt.Format(time.RFC3339),
			Description:      queue.Description,
			ProjectId:        queue.ProjectId.String(),
			ProjectName:      queue.ProjectName,
			OrganizationId:   queue.OrganizationId.String(),
			OrganizationName: queue.OrganizationName,
		}
	}
	return result
}

// BuildMemberRoleItem generate the MemberRoleItem reply with the orgUnit's info and member info
func BuildMemberRoleItem(orgUnitInfo *api.SimplifiedOrgUnitInfo, memberInfo *api.MemberInfo) *pb.MemberRoleItem {
	isOwner := false
	if orgUnitInfo.OwnerID == memberInfo.ID {
		isOwner = true
	}

	result := &pb.MemberRoleItem{
		IsOwner: isOwner,
		UserInfo: &authmanager.UserSimplifiedInfo{
			UserId:      memberInfo.ID,
			DisplayName: memberInfo.DisplayName,
			Email:       memberInfo.Email,
		},
	}
	result.RoleList = make([]*authmanager.RoleBasicInfo, len(memberInfo.RoleIDs))
	for i, roleID := range memberInfo.RoleIDs {
		result.RoleList[i] = apicommon.RoleInfoMap[roleID]
	}

	return result
}

// BuildQueueMemberItem generate the QueueMemberItem reply with the member info
func BuildQueueMemberItem(memberInfo *api.MemberInfo) *pb.QueueMemberItem {
	isPrivilegedUser := false
	for _, roleID := range memberInfo.RoleIDs {
		if apicommon.RoleIdMap[apicommon.QueuePrivilegedUser] == roleID {
			isPrivilegedUser = true
			break
		}
	}

	result := &pb.QueueMemberItem{
		UserInfo: &authmanager.UserSimplifiedInfo{
			UserId:      memberInfo.ID,
			DisplayName: memberInfo.DisplayName,
			Email:       memberInfo.Email,
		},
		IsPrivilegedUser: isPrivilegedUser,
	}

	return result
}

// ConvertOrgUnitType convert the orgUnitType got from URL to EntityType
func ConvertOrgUnitType(orgUnitType string) apicommon.EntityType {
	if orgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		return apicommon.Organization
	}
	return apicommon.Project
}

func getParentOrgUnitType(orgUnitType apicommon.EntityType) apicommon.EntityType {
	switch orgUnitType {
	case apicommon.Organization:
		return apicommon.Platform
	case apicommon.Project:
		return apicommon.Organization
	case apicommon.Queue:
		return apicommon.Project
	default:
		return ""
	}
}
