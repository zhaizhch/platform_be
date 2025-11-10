package manager

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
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
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

// PMCManager project manager controller side manager
type PMCManager struct {
	resourceClient client.ResourceClientOperation
	pmcDBModel     dbmodel.PMCDBModel
	pmDBModel      dbmodelapiserver.ProjectManagementDBModel // the DB model for query operations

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

// Init do some initialization work after PMC starts
func (m *PMCManager) Init() {
	if m.GetPlatformQueue() == nil {
		if err := m.CreatePlatformQueue(); err != nil {
			panic(fmt.Sprintf("failed to init project manager controller: %v", err))
		}
	}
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

// CreatePlatformQueue create the platform's correspond volcano queue if not exist with zero values
func (m *PMCManager) CreatePlatformQueue() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// use zero values as initial value of platform's queue's deserved and capability
	zeroResource := client.ResourceSpec{}

	platformQueueName, err := api.GetPlatformQueueName()
	if err != nil {
		return err
	}
	queueSpec := client.VolcanoQueueSpec{
		Name:            platformQueueName,
		ParentQueueName: api.RootQueueName,
		Annotations:     api.GetPlatformQueueAnnotation(),
		Reclaimable:     false,
		Deserved:        zeroResource,
		Capability:      zeroResource,
	}

	if err := m.resourceClient.CreateQueue(ctx, &queueSpec); err != nil {
		return err
	}

	return nil
}

// CallVolcanoMaxRetry max retry times to call volcano to create platform level queue when starting
const CallVolcanoMaxRetry = 5

// GetPlatformQueue query the platform's correspond volcano queue
// This function is only called at starting stage
//
// return values:
//   - v1beta1.Queue: nil when not exist
func (m *PMCManager) GetPlatformQueue() *v1beta1.Queue {
	platformQueueName, err := api.GetPlatformQueueName()
	if err != nil {
		panic(fmt.Sprintf("failed to get platform queue name: %v", err))
	}

	var queue *v1beta1.Queue
	currentRetry := 0
	for {
		// retry 5 times with 2 seconds' timeout in each retry
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		queue, err = m.resourceClient.GetQueue(ctx, platformQueueName, false)
		cancel()

		if err != nil {
			if currentRetry == CallVolcanoMaxRetry {
				panic(fmt.Sprintf("failed to query platform queue from volcano: %v", err))
			}

			zap.S().Infof("failed to query platform queue from volcano: %v, current retry: %d",
				err, currentRetry)

			currentRetry++
			time.Sleep(time.Millisecond * 100)
		} else {
			break
		}
	}

	return queue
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
			orgUnitType:     api.Organization,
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
			orgUnitType:     api.Project,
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
			orgUnitType: api.Queue,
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
