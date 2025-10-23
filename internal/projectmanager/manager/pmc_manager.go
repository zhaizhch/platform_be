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

func GetResourceClient() client.ResourceClientOperation {
	if pmcManagerInstance != nil {
		return pmcManagerInstance.resourceClient
	}
	return nil
}

// Init do some initialization work after PMC starts
func (m *PMCManager) Init() {
	if m.GetPlatformQueue() == nil {
		if err := m.CreatePlatformQueue(); err != nil {
			panic(fmt.Sprintf("failed to init project manager controller: %v", err))
		}
	}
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
