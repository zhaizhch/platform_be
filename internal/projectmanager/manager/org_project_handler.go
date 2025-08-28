package manager

import (
	"context"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
)

// this file defines the organization and project related business logic of controller side

func (m *PMCManager) CreateOrgUnit(ctx context.Context, request *pbcenter.CreateOrgUnitRequest) (reply *pbcommon.SuccessResponse, err error) {
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		//todo - call QM to create quota and volcano queue

		//create organization in DB
		organization := api.Organization{
			Name:    request.Name,
			Creator: request.Header.User.Id,
			Owner:   request.OwnerId,
			Status:  apicommon.ACTIVE,
		}
		err := m.pmcDBModel.CreateOrganization(&organization)
		if err != nil {
			//todo - call QM to delete the quota and volcano queue

			return nil, errors.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed on DB operations, detail: %s", err.Error()))
		}
		return &pbcommon.SuccessResponse{Id: organization.ID.String()}, nil

	} else {
		return &pbcommon.SuccessResponse{Id: types.NewUUID().String()}, nil
	}

}
