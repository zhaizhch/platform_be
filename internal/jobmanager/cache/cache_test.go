package cache_test

import (
	"context"
	"encoding/json"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/stretchr/testify/assert"
	k8sapps "k8s.io/api/apps/v1"
	k8score "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/wait"
)

var (
	mng *manager.JobManager
	ctx context.Context
)

func setup(t *testing.T) {
	ctx = context.Background()
	mng = &manager.JobManager{}
	setupDB(t)
	setupControllers()
}

func setupControllers() {
	_ = retryhandler.GetInstance().Initialize(&framework.ControllerOption{})
	retryhandler.GetInstance().Run(wait.NeverStop)
}

func setupDB(t *testing.T) {
	dbSuite := types.NewDatabaseSuite(
		&domain.Job{},
		&domain.VersionedResource{},
		&domain.JobOperation{},
	)
	dbSuite.SetT(t)
	dbSuite.SetupSuite()
	dbSuite.SetupTest()
	repo.InitDB(dbSuite.DB())
	cache.Init()
}

func addOneJob(t *testing.T) *domain.Job {
	jobAPI := basicJobAPI()
	job := convert.JobAPI(&pb.CreateJobRequest{Spec: jobAPI.Spec, Metadata: jobAPI.Metadata})
	err := mng.CreateJob(ctx, job)
	assert.Nil(t, err)
	return job
}

func basicJobAPI() *pb.Job {
	k8sObj1 := k8sapps.Deployment{
		Spec: k8sapps.DeploymentSpec{
			Template: k8score.PodTemplateSpec{
				Spec: k8score.PodSpec{
					Containers: []k8score.Container{
						{
							Name:    "containre1",
							Image:   "hub.bjuci.io/library/golang:1.23.5",
							Command: []string{"go", "version"},
						},
					},
				},
			},
		},
	}
	k8sObj1Bytes, _ := json.Marshal(k8sObj1)
	return &pb.Job{
		Metadata: &pb.JobMeta{
			Id:             types.NewUUID().String(),
			WorkloadType:   commonpb.WorkloadType_INFER,
			WorkloadId:     types.NewUUID().String(),
			Priority:       types.High,
			OrganizationId: types.NewUUID().String(),
			ProjectId:      types.NewUUID().String(),
			QueueId:        types.NewUUID().String(),
			OwnerId:        1,
			ResourceRefs: []*pb.VersionedResource{
				{
					ResourceId:   types.NewUUID().String(),
					VersionId:    types.NewUUID().String(),
					ResourceType: pb.VersionedResourceType_DATASET,
				},
				{
					ResourceId:   types.NewUUID().String(),
					VersionId:    types.NewUUID().String(),
					ResourceType: pb.VersionedResourceType_MODEL,
				},
			},
		},
		Spec: &pb.JobSpec{
			JobQuotaRequestDetail: &commonpb.JobQuotaRequestDetail{
				QuotaItems: []*commonpb.ComputingQuotaItem{
					{
						Replica: 1,
						ComputingResourceSpec: &commonpb.ComputingResourceSpec{
							MachineModel:     "model1",
							AcceleratorCount: 1,
							CpuCores:         8,
							HostMemMib:       1024,
						},
					},
				},
			},
			K8SObjects: []*pb.WrappedK8SObject{
				{
					Type:      pb.JobK8SObjectType_DEPLOYMENT,
					IsCrucial: true,
					K8SObject: k8sObj1Bytes,
				},
			},
		},
	}
}

func TestListAllJobs(t *testing.T) {
	setup(t)
	for i := 0; i < 10; i++ {
		_ = addOneJob(t)
	}
	jobs, err := repo.JobRepo.ListAllJobs(ctx, repo.DB())
	assert.Nil(t, err)
	for _, job := range jobs {
		assert.Equal(t, domain.OperationTypeStart, job.Status.LatestOp.Spec.Type)
	}
}
