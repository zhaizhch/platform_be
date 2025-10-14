package manager

import (
	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
)

func buildEntityQuota(
	request *pbcenter.CreateOrgUnitRequest,
	orgUnitID string,
) *pbqm.EntityQuota {
	entityType := getEntityType(request.OrgUnitType)
	entityID := orgUnitID

	entityQuotaReq := &pbqm.EntityQuota{
		EntityType: entityType,
		EntityId:   entityID,
		QuotaInfo: &common.QuotaInfo{
			ComputingQuotaItemList: request.ComputingQuotaItemList,
			StorageQuota:           request.StorageQuota,
		},
	}
	if entityType == apicommon.Project {
		entityQuotaReq.OrganizationId = request.ParentId
	}

	return entityQuotaReq
}

func buildUserStorageQuota(request *pbcenter.ManageMembersRequest, organizationID string) *pbqm.UserStorageQuota {
	addMemberInfo := request.MemberRolesList[0]
	return &pbqm.UserStorageQuota{
		UserId:                     addMemberInfo.UserId,
		DevelopmentStorageQuotaGib: addMemberInfo.DevelopmentQuota,
		AssetStorageQuotaGib:       addMemberInfo.AssetQuota,
		ProjectId:                  request.OrgUnitId,
		OrganizationId:             organizationID,
	}
}

func getEntityType(orgUnitTypeFromURL string) (entityType string) {
	switch orgUnitTypeFromURL {
	case api.OrgUnitTypeOrganizations:
		entityType = apicommon.Organization
	case api.OrgUnitTypeProjects:
		entityType = apicommon.Project
	case api.OrgUnitTypeQueues:
		entityType = apicommon.Queue
	default:
		entityType = ""
	}
	return entityType
}
