package manager

import (
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	dbmodeliam "gitlab.bjuci.io/platform-be/internal/authmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	apiseverapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	dbmodelapiserver "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/projectmanager/dbmodel"
	datapb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	imagepb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	jmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	modelpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	inferpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// PMCManager project manager controller side manager
type PMCManager struct {
	resourceClient client.ResourceClientOperation
	pmcDBModel     dbmodel.PMCDBModel
	pmDBModel      dbmodelapiserver.ProjectManagementDBModel // the DB model for query operations
	iamDBModel     dbmodeliam.AuthDBModel

	// following two clients are standalone servers, not in platform api-server
	qmcClient   quotamanager.QuotaManagerServiceClient
	inferClient inferpb.OnlineInferenceServiceClient

	srvToken string

	jmClient    jmpb.JobManagerServiceClient
	modelClient modelpb.ModelServiceClient
	dataClient  datapb.DatasetManagerServiceClient
	imageClient imagepb.ImageServiceClient

	orgUnitsDelHandler *SafeDeletingHandler
}

var (
	pmcManagerOnce     sync.Once
	pmcManagerInstance *PMCManager
)

// NewPMCManager create the pmc's manager instance
func NewPMCManager(
	resourceClient client.ResourceClientOperation,
	db *gorm.DB,
	quotaManagerControllerClient quotamanager.QuotaManagerServiceClient,
	inferClient inferpb.OnlineInferenceServiceClient,
	centerConn *grpc.ClientConn,
) *PMCManager {
	pmcManagerOnce.Do(func() {
		pmcManagerInstance = &PMCManager{
			resourceClient: resourceClient,
			pmcDBModel:     dbmodel.NewDBModel(db),
			pmDBModel:      dbmodelapiserver.NewDBModel(db),
			iamDBModel:     dbmodeliam.NewAuthDBModel(),

			srvToken: env.GetServiceTokenWithPrefix(),

			qmcClient:   quotaManagerControllerClient,
			inferClient: inferClient,

			jmClient:    jmpb.NewJobManagerServiceClient(centerConn),
			modelClient: modelpb.NewModelServiceClient(centerConn),
			dataClient:  datapb.NewDatasetManagerServiceClient(centerConn),
			imageClient: imagepb.NewImageServiceClient(centerConn),
		}
		pmcManagerInstance.orgUnitsDelHandler = NewSafeDeletingHandler(pmcManagerInstance)
	})
	return pmcManagerInstance
}

const maxRecoverRetry = 5

// Recover recovery logic. Only need to handle the under deleting items for now.
func (m *PMCManager) Recover() {
	m.recoverDeletingMembers()
	m.recoverDeletingOrgUnits()
}

// GetRunner return the delete handler as runner
func (m *PMCManager) GetRunner() server.Runner {
	return m.orgUnitsDelHandler
}

type orgUnitWithFlag struct {
	orgUnitType     string
	orgUnitID       types.UUID
	keepStorageFlag bool
}

func (m *PMCManager) getDeletingOrgUnits() ([]*orgUnitWithFlag, error) {
	queryParams := &apiseverapi.QueryOrgUnitsParam{
		Paging: types.NewNoPaging(),
		Status: api.DELETING,
	}
	orgUnitsWithFlag := []*orgUnitWithFlag{}
	deletingOrganizations, _, err := m.pmDBModel.GetOrganizations(queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to query organizations under deleting:%w", err)
	}
	for _, organization := range deletingOrganizations {
		orgUnitsWithFlag = append(orgUnitsWithFlag, &orgUnitWithFlag{
			orgUnitType:     types.OrganizationLevel,
			orgUnitID:       organization.ID,
			keepStorageFlag: organization.KeepStorageOnDelete,
		})
	}

	deletingProjects, _, err := m.pmDBModel.GetProjects(queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to query projects under deleting:%w", err)
	}
	for _, project := range deletingProjects {
		orgUnitsWithFlag = append(orgUnitsWithFlag, &orgUnitWithFlag{
			orgUnitType:     types.ProjectLevel,
			orgUnitID:       project.ID,
			keepStorageFlag: project.KeepStorageOnDelete,
		})
	}

	deletingQueues, err := m.pmDBModel.GetQueues(queryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to query queues under deleting:%w", err)
	}
	for _, queue := range deletingQueues {
		orgUnitsWithFlag = append(orgUnitsWithFlag, &orgUnitWithFlag{
			orgUnitType: types.QueueLevel,
			orgUnitID:   queue.ID,
		})
	}
	return orgUnitsWithFlag, nil
}

// recoverDeletingOrgUnits query the org-units in "deleting" status and add to the delete handler to do async delete
func (m *PMCManager) recoverDeletingOrgUnits() {
	zap.S().Infof("recovering deleting org-units")
	retryTimes := 0
	for retryTimes < maxRecoverRetry {
		deletingOrgUnits, err := m.getDeletingOrgUnits()
		if err == nil {
			for _, deleteItem := range deletingOrgUnits {
				m.orgUnitsDelHandler.addDelItemWithoutLock(
					deleteItem.orgUnitType, deleteItem.orgUnitID, deleteItem.keepStorageFlag, 0)
			}
			break
		}

		zap.S().Errorf("failed to query org-units under deleting :%v", err)
		retryTimes++
		time.Sleep(time.Second * 1)
	}
	if retryTimes == maxRecoverRetry {
		panic("failed to recover the deleting org-units from DB")
	}
}

// recoverDeletingMembers query the members in "deleting" status and add to the delete handler to do async delete
func (m *PMCManager) recoverDeletingMembers() {
	zap.S().Infof("recovering deleting members")
	queryParams := &apiseverapi.QueryMemberRelationParam{
		Paging: types.NewNoPaging(),
		Status: api.DELETING,
	}

	retryTimes := 0
	for retryTimes < maxRecoverRetry {
		deletingRelations, _, err := m.pmDBModel.GetMemberRelations(queryParams)
		if err == nil {
			for _, deleteItem := range deletingRelations {
				m.orgUnitsDelHandler.addDelItemWithoutLock(
					deleteItem.PeerType, deleteItem.PeerID, deleteItem.KeepStorageOnDelete, deleteItem.UserID)
			}
			break
		}
		zap.S().Errorf("failed to query relations under deleting:%v", err)
		retryTimes++
		time.Sleep(time.Second * 1)
	}
	if retryTimes == maxRecoverRetry {
		panic("failed to recover the deleting members from DB")
	}
}
