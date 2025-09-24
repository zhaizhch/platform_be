package manager

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"github.com/stretchr/testify/mock"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

var (
	platformQuotaID     = types.NewUUID()
	organizationQuotaID = types.NewUUID()
	projectQuotaID      = types.NewUUID()
	queueQuotaID        = types.NewUUID()
)

func (suite *ComputingQuotaManagerSuite) prepareDBData() {
	userID := int64(1001)
	// 创建computingQuotaItems
	computingQuotaItems := []*api.QuotaComputingItem{
		{
			QuotaID:          platformQuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
			CreatorID:        userID,
		},
		{
			QuotaID:          organizationQuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
			CreatorID:        userID,
		},
		{
			QuotaID:          projectQuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
			CreatorID:        userID,
		},
		{
			QuotaID:          queueQuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
			CreatorID:        userID,
		},
	}
	err := suite.manager.accessor.CreateComputeQuotaItems(suite.DB(), computingQuotaItems)
	suite.Nil(err)
	// build quota owner binding
	quotaOwnerBindings := []*api.QuotaOwnerBinding{
		{
			QuotaID:   platformQuotaID,
			OwnerID:   types.MustParseUUID("00000000-0000-0000-0000-000000000001"),
			OwnerType: string(commonapi.Platform),
			CreatorID: userID,
		},
		{
			QuotaID:        organizationQuotaID,
			OwnerID:        types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			OwnerType:      string(commonapi.Organization),
			OrganizationID: types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			CreatorID:      userID,
		},
		{
			QuotaID:        projectQuotaID,
			OwnerID:        types.MustParseUUID("00000000-0000-0000-0000-000000000003"),
			OwnerType:      string(commonapi.Project),
			OrganizationID: types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			ProjectID:      types.MustParseUUID("00000000-0000-0000-0000-000000000003"),
			CreatorID:      userID,
		},
		{
			QuotaID:        queueQuotaID,
			OwnerID:        types.MustParseUUID("00000000-0000-0000-0000-000000000004"),
			OwnerType:      string(commonapi.Queue),
			OrganizationID: types.MustParseUUID("00000000-0000-0000-0000-000000000002"),
			ProjectID:      types.MustParseUUID("00000000-0000-0000-0000-000000000003"),
			QueueID:        types.MustParseUUID("00000000-0000-0000-0000-000000000004"),
			CreatorID:      userID,
		},
	}
	err = suite.DB().Model(&api.QuotaOwnerBinding{}).CreateInBatches(quotaOwnerBindings, 100).Error
	suite.Nil(err)
	suite.jmClient.On("ListJobs", mock.Anything, mock.Anything).Return(&pbjob.ListJobsResponse{
		Jobs: getJobInfos(types.NewUUIDList(2)),
	}, nil).Times(3)
}

func (suite *ComputingQuotaManagerSuite) createVolcanoQueue(queueNumber int) {
	deserve, capability := buildResourceSpec(&pb.EntityQuota{
		QuotaInfo: &pbcommon.QuotaInfo{
			QuotaId: queueQuotaID.String(),
			ComputingQuotaItemList: []*pbcommon.ComputingQuotaRequestItem{
				{
					ResourceSpec: &pbcommon.ComputingResourceSpec{
						MachineModel:     "A100",
						AcceleratorCount: 8,
						CpuCores:         80,
						HostMemMib:       800,
					},
					Priority: api.Guaranteed,
				},
			},
		},
	})
	queueList := []v1beta1.Queue{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:              "00000000-0000-0000-0000-000000000001",
				CreationTimestamp: metav1.Now(),
				Annotations: map[string]string{
					types.QueueNameAnnotation: "platform",
				},
			},
			Spec: v1beta1.QueueSpec{
				Capability: client.GetResourceList(&capability),
				Parent:     "root",
				Deserved:   client.GetResourceList(&deserve),
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:              "00000000-0000-0000-0000-000000000002",
				CreationTimestamp: metav1.Now(),
				Annotations: map[string]string{
					types.QueueNameAnnotation: "org",
				},
			},
			Spec: v1beta1.QueueSpec{
				Capability: client.GetResourceList(&capability),
				Parent:     "00000000-0000-0000-0000-000000000001",
				Deserved:   client.GetResourceList(&deserve),
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:              "00000000-0000-0000-0000-000000000003",
				CreationTimestamp: metav1.Now(),
				Annotations: map[string]string{
					types.QueueNameAnnotation: "project",
				},
			},
			Spec: v1beta1.QueueSpec{
				Capability: client.GetResourceList(&capability),
				Parent:     "00000000-0000-0000-0000-000000000002",
				Deserved:   client.GetResourceList(&deserve),
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:              "00000000-0000-0000-0000-000000000004",
				CreationTimestamp: metav1.Now(),
				Annotations: map[string]string{
					types.QueueNameAnnotation: "queue1",
				},
			},
			Spec: v1beta1.QueueSpec{
				Capability: client.GetResourceList(&capability),
				Parent:     "00000000-0000-0000-0000-000000000003",
				Deserved:   client.GetResourceList(&deserve),
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:              "00000000-0000-0000-0000-000000000005",
				CreationTimestamp: metav1.Now(),
				Annotations: map[string]string{
					types.QueueNameAnnotation: "queue2",
				},
			},
			Spec: v1beta1.QueueSpec{
				Capability: client.GetResourceList(&capability),
				Parent:     "00000000-0000-0000-0000-000000000003",
				Deserved:   client.GetResourceList(&deserve),
			},
		},
	}
	suite.manager.resourceClient = &client.FakeResourceClient{QueueList: queueList[:queueNumber]}
}

func getJobInfos(jobIDs []types.JobID) []*pbjob.Job {
	return []*pbjob.Job{
		{
			Metadata: &pbjob.JobMeta{
				Id:      jobIDs[0].String(),
				QueueId: "00000000-0000-0000-0000-000000000004",
			},
			Spec: &pbjob.JobSpec{
				JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
					QuotaItems: []*pbcommon.ComputingQuotaItem{
						{
							ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
								MachineModel:     "A100",
								AcceleratorCount: 1,
								CpuCores:         10,
								HostMemMib:       100,
							},
							Replica:  1,
							Priority: types.Medium,
						},
					},
					JobId:    jobIDs[0].String(),
					QueueId:  "00000000-0000-0000-0000-000000000004",
					Priority: types.Medium,
				},
			},
		},
	}
}

func (suite *ComputingQuotaManagerSuite) TestRestoreQuotaNode() {
	// build DB data
	suite.prepareDBData()
	suite.createVolcanoQueue(4)
	err := suite.manager.RestoreComputingQuotaFromFailover(context.Background())
	totalQuota := suite.manager.computingQuotaCache.GetTotalQuota()
	// 测试total quota
	suite.NotEmpty(totalQuota)
	suite.Equal(int32(8), totalQuota[queueQuotaID][api.Guaranteed]["A100"].AcceleratorCount)
	suite.Equal(int32(80), totalQuota[queueQuotaID][api.Guaranteed]["A100"].CpuCores)
	suite.Equal(int64(800), totalQuota[queueQuotaID][api.Guaranteed]["A100"].HostMemMiB)
	// 测试usedQuota
	newQueueQuotaID, err := suite.manager.computingQuotaCache.
		GetQuotaIDByEntityID("00000000-0000-0000-0000-000000000004")
	suite.Nil(err)
	usedQuota := suite.manager.computingQuotaCache.GetUsedQuota()
	suite.NotEmpty(usedQuota)
	suite.Equal(int32(1), usedQuota[types.MustParseUUID(newQueueQuotaID)][api.Guaranteed]["A100"].AcceleratorCount)
	suite.Equal(int32(10), usedQuota[types.MustParseUUID(newQueueQuotaID)][api.Guaranteed]["A100"].CpuCores)
	suite.Equal(int64(100), usedQuota[types.MustParseUUID(newQueueQuotaID)][api.Guaranteed]["A100"].HostMemMiB)
	// 测试树结构
	root := suite.manager.computingQuotaCache.GetQuotaRootNode()
	suite.NotNil(root)
	suite.Equal(commonapi.EntityIntPlatform, root.GetEntityIntType())
	suite.Equal(types.MustParseUUID("00000000-0000-0000-0000-000000000001"), root.GetID())
	suite.Equal(platformQuotaID, root.GetQuotaID())
	suite.Equal(1, len(root.GetChildren()))
	suite.Equal(int32(8), root.GetQuota()[api.Guaranteed]["A100"].AcceleratorCount)
	suite.Equal(int32(80), root.GetQuota()[api.Guaranteed]["A100"].CpuCores)
	suite.Equal(int64(800), root.GetQuota()[api.Guaranteed]["A100"].HostMemMiB)
	orgNode := root.GetChildren()[0]
	suite.Equal(commonapi.EntityIntOrganization, orgNode.GetEntityIntType())
	suite.Equal(types.MustParseUUID("00000000-0000-0000-0000-000000000002"), orgNode.GetID())
	suite.Equal(organizationQuotaID, orgNode.GetQuotaID())
	suite.Equal(1, len(orgNode.GetChildren()))
	suite.Equal(int32(8), orgNode.GetQuota()[api.Guaranteed]["A100"].AcceleratorCount)
	suite.Equal(int32(80), orgNode.GetQuota()[api.Guaranteed]["A100"].CpuCores)
	suite.Equal(int64(800), orgNode.GetQuota()[api.Guaranteed]["A100"].HostMemMiB)
	projectNode := orgNode.GetChildren()[0]
	suite.Equal(commonapi.EntityIntProject, projectNode.GetEntityIntType())
	suite.Equal(types.MustParseUUID("00000000-0000-0000-0000-000000000003"), projectNode.GetID())
	suite.Equal(projectQuotaID, projectNode.GetQuotaID())
	suite.Equal(1, len(projectNode.GetChildren()))
	suite.Equal(int32(8), projectNode.GetQuota()[api.Guaranteed]["A100"].AcceleratorCount)
	suite.Equal(int32(80), projectNode.GetQuota()[api.Guaranteed]["A100"].CpuCores)
	suite.Equal(int64(800), projectNode.GetQuota()[api.Guaranteed]["A100"].HostMemMiB)
	queueNode := projectNode.GetChildren()[0]
	suite.Equal(commonapi.EntityIntQueue, queueNode.GetEntityIntType())
	suite.Equal(types.MustParseUUID("00000000-0000-0000-0000-000000000004"), queueNode.GetID())
	suite.Equal(queueQuotaID, queueNode.GetQuotaID())
	suite.Equal(0, len(queueNode.GetChildren()))
	suite.Equal(int32(8), queueNode.GetQuota()[api.Guaranteed]["A100"].AcceleratorCount)
	suite.Equal(int32(80), queueNode.GetQuota()[api.Guaranteed]["A100"].CpuCores)
	suite.Equal(int64(800), queueNode.GetQuota()[api.Guaranteed]["A100"].HostMemMiB)
	// queue无法校验，因为信息来源都是fake的
	suite.Nil(err)
}

// TestRestoreQueue test the case that the queue's volcano queue is not exist in k8s, the volcano queue will be created
func (suite *ComputingQuotaManagerSuite) TestRestoreQueue() {
	// if the queue's volcano queue is in k8s but not in DB, the volcano queue will be delete
	suite.prepareDBData()
	suite.createVolcanoQueue(5)
	_ = retryhandler.GetInstance().Initialize(&framework.ControllerOption{})
	retryhandler.GetInstance().Run(wait.NeverStop)
	err := suite.manager.RestoreComputingQuotaFromFailover(context.Background())
	suite.Nil(err)
	volcanoQueue := suite.manager.resourceClient.(*client.FakeResourceClient).QueueList[0]
	volcanoQueue.Name = "00000000-0000-0000-0000-000000000004"
	volcanoQueue.Spec.Parent = "00000000-0000-0000-0000-000000000003"
	volcanoQueue.Spec.Deserved = client.GetResourceList(&client.ResourceSpec{
		Gpu: []client.GPURes{
			{
				Name:  "A100",
				Cores: 4,
			},
		},
		MemoryMibs: 800,
		Cpu:        80,
	})
	suite.manager.resourceClient.(*client.FakeResourceClient).QueueList = append(
		suite.manager.resourceClient.(*client.FakeResourceClient).QueueList, volcanoQueue)
	err = suite.manager.RestoreComputingQuotaFromFailover(context.Background())
	suite.Nil(err)
}
