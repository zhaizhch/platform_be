// Package service the project manager controller service
package service

import (
	"context"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	errorrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	"gitlab.bjuci.io/platform-be/internal/projectmanager/manager"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	inferpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// PMCService struct.
type PMCService struct {
	server.PlatformServiceBase
	pmcManager *manager.PMCManager

	pbpmc.UnimplementedPMCServiceServer
}

// NewPMCService the project manager controller service
func NewPMCService(
	components components.PlatformComponents,
	qmcClient pbqm.QuotaManagerServiceClient,
	inferClient inferpb.OnlineInferenceServiceClient,
	conn *grpc.ClientConn,
) (
	server.PlatformService,
	server.Runner,
	error,
) {
	pmcManager := manager.NewPMCManager(components.GetDB(), qmcClient, inferClient, conn)
	if pmcManager == nil {
		panic(fmt.Errorf("failed to create PMCManager instance"))
	}
	pmcManager.Recover()

	return &PMCService{
		pmcManager: pmcManager,
	}, pmcManager.GetRunner(), nil
}

// CollectMetrics just empty for now.
func (s *PMCService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *PMCService) AttachToServer(server *grpc.Server) {
	pbpmc.RegisterPMCServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *PMCService) ServiceName() string {
	return "PMCService"
}

// CreateOrgUnit create organization / project
func (s *PMCService) CreateOrgUnit(
	ctx context.Context,
	request *pbcenter.CreateOrgUnitRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	return s.pmcManager.CreateOrgUnit(ctx, request)
}

// UpdateOrgUnit - update an organization or a project
func (s *PMCService) UpdateOrgUnit(
	ctx context.Context,
	request *pbcenter.UpdateOrgUnitRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	return s.pmcManager.UpdateOrgUnit(ctx, request)
}

// FreezeUnfreeze freeze or unfreeze organization or project
func (s *PMCService) FreezeUnfreeze(
	ctx context.Context,
	request *pbpmc.FreezeUnFreezeRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	if request.Operation == "freeze" {
		return s.pmcManager.Freeze(ctx, request)
	}
	return s.pmcManager.Unfreeze(ctx, request)
}

// ManageMembers - add/delete multiple members or modify one member's role
func (s *PMCService) ManageMembers(
	ctx context.Context,
	request *pbcenter.ManageMembersRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	switch request.Operation {
	case apicommon.AddMemberOperation:
		return s.pmcManager.AddMembers(ctx, request)
	case apicommon.RemoveMemberOperation:
		return s.pmcManager.RemoveMembers(ctx, request)
	case apicommon.ModifyMemberOperation:
		return s.pmcManager.UpdateMember(ctx, request)
	default:
		return nil, errorrpc.NewRPCError(codes.InvalidParams,
			i18n.TWithData(request.Header.AcceptLanguage, i18n.InvalidParamValue.ID,
				map[string]interface{}{
					"param": "operation",
				}),
		)
	}
}

// DeleteOrgUnit delete an organization / project
func (s *PMCService) DeleteOrgUnit(
	ctx context.Context,
	request *pbcenter.DeleteOrgUnitRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	return s.pmcManager.DeleteOrgUnit(ctx, request)
}

// CreateQueue create a queue
func (s *PMCService) CreateQueue(
	ctx context.Context,
	request *pbcenter.CreateQueueRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	return s.pmcManager.CreateQueue(ctx, request)
}

// UpdateQueue update a queue
func (s *PMCService) UpdateQueue(
	ctx context.Context,
	request *pbcenter.UpdateQueueRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	return s.pmcManager.UpdateQueue(ctx, request)
}

// ManageQueueMembers API
func (s *PMCService) ManageQueueMembers(
	ctx context.Context,
	request *pbcenter.ManageQueueMembersRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	switch request.Operation {
	case apicommon.AddMemberOperation:
		return s.pmcManager.AddQueueMembers(ctx, request)
	case apicommon.RemoveMemberOperation:
		return s.pmcManager.RemoveQueueMembers(ctx, request)
	case apicommon.ModifyMemberOperation:
		return s.pmcManager.UpdateQueueMember(ctx, request)
	default:
		return nil, errorrpc.NewRPCError(codes.InvalidParams,
			i18n.TWithData(request.Header.AcceptLanguage, i18n.InvalidParamValue.ID,
				map[string]interface{}{
					"param": "operation",
				}),
		)
	}
}

// DeleteQueue API
func (s *PMCService) DeleteQueue(
	ctx context.Context,
	request *pbcenter.DeleteQueueRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	return s.pmcManager.DeleteQueue(ctx, request)
}

// DeleteStorageKeptItem API
func (s *PMCService) DeleteStorageKeptItem(
	ctx context.Context,
	request *pbcenter.DeleteStorageKeptRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	if request.Type == types.MemberStr {
		return s.pmcManager.DeleteMemberStorageQuota(ctx, request)
	}
	return s.pmcManager.DeleteOrgUnitStorageQuota(ctx, request)
}

// DeleteUserFromAllOrgUnits internal API to delete a user from all org-units
func (s *PMCService) DeleteUserFromAllOrgUnits(ctx context.Context,
	request *pbpmc.DeleteUserRequest,
) (*pbcommon.SuccessResponse, error) {
	s.pmcManager.DeleteUserFromAllOrgUnits(ctx, request)
	return &pbcommon.SuccessResponse{}, nil
}
