// Package orgunit used to check and set project and organization related data in interceptor
package orgunit

import (
	"context"
	"fmt"
	"strings"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

var serverDB *gorm.DB

type orgProjHandlerFunc func(logger *zap.SugaredLogger, projectID string, organizationID string) (
	organizationName string, projectName string, err error)

type headerGetter interface {
	GetHeader() *common.Header
}

// UnaryServerInterceptor interceptor to check and set organization and project data in header context
func UnaryServerInterceptor(db *gorm.DB) grpc.UnaryServerInterceptor {
	serverDB = db
	orgProjHandlerFunc := buildOrgProjHandlerFunc()

	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
			return handler(ctx, req)
		}

		headerGetter, ok := req.(headerGetter)
		if !ok {
			return nil, errors.NewRPCErrorf(
				codes.InvalidHeaders,
				"request message must have common header: platform.v1.common.Header",
			)
		}

		header := headerGetter.GetHeader()
		if header == nil {
			return nil, errors.NewRPCErrorf(
				codes.InvalidHeaders,
				"request.header must be initialized in request message ",
			)
		}

		headerCtx := header.GetContext()
		if headerCtx == nil {
			return nil, nil
		}

		userID, _, _, traceID := types.GetHeaderInfo(header)
		ctx = trace.SetTraceInfo(ctx, traceID, userID)
		loggerWithTrace := trace.GetLogger(ctx)

		organizationID := headerCtx.GetOrganizationId()
		projectID := headerCtx.GetProjectId()
		InManagementMode := headerCtx.GetInManagementMode()
		loggerWithTrace.Debugf("organizationID in header.context: %v", organizationID)
		loggerWithTrace.Debugf("projectID in header.context: %v", projectID)
		loggerWithTrace.Debugf("InManagementMode in header.context: %v", InManagementMode)

		if organizationID != "" || projectID != "" {
			organizationName, projectName, rpcErr := orgProjHandlerFunc(loggerWithTrace, projectID, organizationID)
			if rpcErr != nil {
				loggerWithTrace.Errorf(
					"failed to get and check organizatinonID and / or projectID in the context: %v",
					rpcErr,
				)
				return nil, rpcErr
			}

			// set the names
			headerCtx.OrganizationName = organizationName
			headerCtx.ProjectName = projectName
			loggerWithTrace.Debugf("projectName in header.context: %v", headerCtx.GetProjectName())
			loggerWithTrace.Debugf("organizationName in header.context: %v", headerCtx.GetOrganizationName())
			return handler(ctx, req)
		}
		return handler(ctx, req)
	}
}

func buildOrgProjHandlerFunc() orgProjHandlerFunc {
	return func(logger *zap.SugaredLogger, projectID string, organizationID string) (projectName string, organizationName string, err error) {
		if projectID != "" {
			return handleProjectCase(logger, projectID, organizationID)
		}
		// check and set the organization info when project_id is not set
		if organizationName, err = handleOrganizationCase(logger, organizationID); err != nil {
			return "", "", err
		}
		return "", organizationName, nil
	}
}

func handleProjectCase(logger *zap.SugaredLogger, projectID, organizationID string) (
	projectName string,
	organizationName string,
	err error,
) {
	projectInfo, err := getOrgUnitByID(logger, apicommon.Project, projectID, true)
	if err != nil {
		return "", "", err
	}

	// validate the project's organization and organization id provided
	if organizationID != "" && projectInfo.Parent.ID.String() != organizationID {
		errMsg := fmt.Sprintf(
			"the organization with id %s is not parent of the project with id %s",
			organizationID,
			projectID,
		)
		logger.Error(errMsg)
		return "", "", errors.NewRPCError(codes.BadProjectOrOrganizationID, errMsg)
	}

	return projectInfo.Name, projectInfo.Parent.Name, nil
}

func handleOrganizationCase(logger *zap.SugaredLogger, organizationID string) (string, error) {
	orgInfo, err := getOrgUnitByID(logger, apicommon.Organization, organizationID, false)
	if err != nil {
		return "", err
	}

	return orgInfo.Name, nil
}

func getOrgUnitByID(
	logger *zap.SugaredLogger,
	orgUnitType apicommon.EntityType,
	orgUnitID string,
	returnParent bool,
) (*internalapi.OrgUnitInTree, error) {
	orgUnitMap, _, err := internalapi.GetOrgUnitsWithIDs(serverDB, []*internalapi.OrgUnit{
		{
			Type: orgUnitType,
			ID:   types.MustParseUUID(orgUnitID),
		},
	}, returnParent)
	if err != nil {
		logger.Errorf("call GetOrgUnitsWithIDs fails with error: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.FailGetProjectOrOrganization,
			"failed to get %v with id %s",
			orgUnitType,
			orgUnitID)
	}

	if orgUnitMap == nil || len(orgUnitMap) == 0 {
		errMsg := fmt.Sprintf("no %s is found with id %s", orgUnitType, orgUnitID)
		logger.Error(errMsg)
		return nil, errors.NewRPCError(codes.BadProjectOrOrganizationID, errMsg)
	}

	return orgUnitMap[orgUnitID], nil
}
