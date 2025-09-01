package service

import (
	"time"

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

func contains(slice []string, target string) bool {
	for _, item := range slice {
		if item == target {
			return true
		}
	}
	return false
}
