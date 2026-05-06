//go:build test

package service

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"reflect"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/service"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	modelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	modelinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/internalapi"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	internalpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	grpc_validator "github.com/grpc-ecosystem/go-grpc-middleware/validator"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gorm.io/gorm"
	k8sapps "k8s.io/api/apps/v1"
	k8score "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/wait"
)

var (
	svc *JobManagerService
	ctx context.Context
)

// 全局初始化
func TestMain(m *testing.M) {
	ctx = context.Background()
	svc = &JobManagerService{}
	setupControllers()
	svc.internalJMClient = setupGRPC()

	exitCode := m.Run()
	os.Exit(exitCode)
}

func setupControllers() {
	_ = retryhandler.GetInstance().Initialize(&framework.ControllerOption{})
	retryhandler.GetInstance().Run(wait.NeverStop)
}

func setupGRPC() internalpb.JobManagerServiceClient {
	var err error
	dialOption := grpc.WithTransportCredentials(insecure.NewCredentials())

	// start server
	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpc_validator.UnaryServerInterceptor()))
	svc := service.NewJobManagerService(nil)
	internalpb.RegisterJobManagerServiceServer(grpcServer, svc)
	//nolint:noctx // test
	listen, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		panic(err)
	}
	go grpcServer.Serve(listen)

	// return client
	var jmConn *grpc.ClientConn
	jmConn, err = grpc.NewClient(listen.Addr().String(), dialOption)
	if err != nil {
		panic(err)
	}

	return internalpb.NewJobManagerServiceClient(jmConn)
}

func setupDB(t *testing.T) {
	dbSuite := types.NewDatabaseSuite(
		&domain.Job{},
		&domain.VersionedResource{},
		&domain.JobOperation{},
		&api.Queue{},
	)
	dbSuite.SetT(t)
	dbSuite.SetupSuite()
	dbSuite.SetupTest()
	repo.InitDB(dbSuite.DB())
	cache.Init()
	svc.db = repo.DB()
	svc.modelLister = fakeModelLister{}
	createQueue(t)
}

func cleanDB(t *testing.T) {
	var err error
	err = repo.DB().Exec("DELETE FROM jobs").Error
	assert.Nil(t, err)
	err = repo.DB().Exec("DELETE FROM job_operations").Error
	assert.Nil(t, err)
	err = repo.DB().Exec("DELETE FROM job_resource_relations").Error
	assert.Nil(t, err)
}

func createQueue(t *testing.T) *api.Queue {
	q := &api.Queue{
		BaseModel: types.BaseModel{
			ID:        types.MustParseUUID("123e4567-e89b-12d3-a456-426614174016"),
			CreatedAt: time.Now(),
		},
		Name:        "queue-001",
		Creator:     1,
		Description: "处于active状态的queue-001",
		Status:      "active",
		ProjectID:   types.NewUUID(),
	}
	err := svc.db.Create(q).Error
	assert.Nil(t, err)
	return q
}

type fakeModelLister struct{}

func (fakeModelLister) ListModels(
	_ context.Context,
	_ *gorm.DB,
	modelIDs []types.UUID,
) (*modelinternalapi.ListModelsResponse, error) {
	models := make([]*modelapi.Model, 0, len(modelIDs))
	for _, id := range modelIDs {
		// 仅返回测试用到的那一个 model
		if id.String() == "8b9c0d1e-2f3a-4456-b7c8-d9e0f1a2b3c4" {
			models = append(models, &modelapi.Model{
				ID:        id.String(),
				Name:      "model1",
				Category:  types.ModelCategoryNLP,
				Type:      types.ModelTypeLLM,
				Usages:    []modelapi.Usage{types.UsageTextGeneration},
				Language:  types.LanguageEN,
				OwnerType: types.OwnerTypeUser,
				State:     types.ModelStateAvailable,
				Readme:    "Test model 1",
			})
		}
	}
	return &modelinternalapi.ListModelsResponse{Models: models}, nil
}

func createOneJob(t *testing.T) *domain.Job {
	jobAPI := basicJobAPI()
	resp, err := svc.CreateJob(ctx, &pb.CreateJobRequest{
		Metadata: jobAPI.Metadata,
		Spec:     jobAPI.Spec,
	})
	assert.Nil(t, err)
	assert.Equal(t, jobAPI.Metadata.Id, resp.Id)
	job, err := repo.JobRepo.GetJob(ctx, repo.DB(), types.MustParseUUID(resp.Id))
	assert.Nil(t, err)
	return job
}

func basicJobAPI() *pb.Job {
	meta := basicJobMetaAPI()
	spec := basicJobSpecAPI(meta)
	return &pb.Job{
		Metadata: meta,
		Spec:     spec,
	}
}

func basicJobSpecAPI(meta *pb.JobMeta) *pb.JobSpec {
	return &pb.JobSpec{
		JobQuotaRequestDetail: &commonpb.JobQuotaRequestDetail{
			JobId:    meta.Id,
			Priority: meta.Priority,
			QueueId:  meta.QueueId,
			QuotaItems: []*commonpb.ComputingQuotaItem{
				{
					Replica:  1,
					Priority: meta.Priority,
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "model1",
						AcceleratorCount: 1,
						CpuCores:         8,
						HostMemMib:       1024,
					},
				},
			},
		},
		K8SObjects: []*pb.WrappedK8SObject{newCrucialK8sObject()},
	}
}

func basicJobMetaAPI() *pb.JobMeta {
	return &pb.JobMeta{
		Id:             types.NewUUID().String(),
		Name:           "job1",
		WorkloadType:   commonpb.WorkloadType_INFER,
		WorkloadId:     types.NewUUID().String(),
		Priority:       types.High,
		ClusterId:      types.NewUUID().String(),
		OrganizationId: types.NewUUID().String(),
		ProjectId:      types.NewUUID().String(),
		QueueId:        "123e4567-e89b-12d3-a456-426614174016",
		OwnerId:        1001,
		ResourceRefs: []*pb.VersionedResource{
			{
				ResourceId:   types.NewUUID().String(),
				VersionId:    types.NewUUID().String(),
				ResourceType: pb.VersionedResourceType_DATASET,
			},
			{
				ResourceId:   "8b9c0d1e-2f3a-4456-b7c8-d9e0f1a2b3c4",
				VersionId:    types.NewUUID().String(),
				ResourceType: pb.VersionedResourceType_MODEL,
			},
		},
	}
}

func newCrucialK8sObject() *pb.WrappedK8SObject {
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
	return &pb.WrappedK8SObject{
		Type:      pb.JobK8SObjectType_DEPLOYMENT,
		IsCrucial: true,
		K8SObject: k8sObj1Bytes,
	}
}

func updateJobFunc(t *testing.T, id types.UUID, f func(job *domain.Job)) {
	if f == nil {
		return
	}
	job, err := repo.JobRepo.GetJob(ctx, repo.DB(), id)
	assert.Nil(t, err)
	f(job)
	err = repo.JobRepo.UpdateJob(ctx, repo.DB(), job)
	assert.Nil(t, err)
	cache.SetJob(job)
}

func updateOpFunc(t *testing.T, id types.UUID, f func(op *domain.JobOperation)) {
	if f == nil {
		return
	}
	op, err := repo.OpRepo.GetOperation(ctx, repo.DB(), id)
	assert.Nil(t, err)
	f(op)
	err = repo.OpRepo.UpdateOperation(ctx, repo.DB(), op)
	assert.Nil(t, err)
	job, err := repo.JobRepo.GetJob(ctx, repo.DB(), op.Metadata.JobID)
	assert.Nil(t, err)
	job.Status.LatestOp = op
	cache.SetJob(job)
}

func TestCreateJob(t *testing.T) {
	setupDB(t)

	// 构造数据
	job := createOneJob(t)

	// 执行测试方法

	// 验证结果
	assert.NotNil(t, job)
}

func TestCreateJob_ValidateJobSpec(t *testing.T) {
	setupDB(t)

	// 构造数据
	api := basicJobAPI()
	// 两个Crucial对象不合法
	api.Spec.K8SObjects = append(api.Spec.K8SObjects, newCrucialK8sObject())

	// 执行测试方法
	_, err := svc.CreateJob(ctx, &pb.CreateJobRequest{Metadata: api.Metadata, Spec: api.Spec})

	// 验证结果
	assert.True(t, errors.IsError(err, codes.JobSpecInvalid))

	// 构造数据
	api = basicJobAPI()
	// 1个Crucial对象合法
	api.Spec.K8SObjects = append(api.Spec.K8SObjects, newCrucialK8sObject())
	api.Spec.K8SObjects[1].IsCrucial = false

	// 执行测试方法
	_, err = svc.CreateJob(ctx, &pb.CreateJobRequest{Metadata: api.Metadata, Spec: api.Spec})

	// 验证结果
	assert.Nil(t, err)
}

func TestScaleJob_Scalable(t *testing.T) {
	setupDB(t)

	// 构造数据
	job := createOneJob(t)
	updateJobFunc(t, job.ID, func(job *domain.Job) {
		job.Metadata.WorkloadType = domain.WorkloadTypeDsPreprocess
	})

	// 执行测试方法
	_, err := svc.ScaleJob(
		ctx,
		&pb.ScaleJobRequest{
			Id:   job.ID.UUID().String(),
			Spec: basicJobSpecAPI(convert.JobMeta(&job.BaseModel, &job.Metadata)),
		},
	)

	// 验证结果
	assert.True(t, errors.IsError(err, codes.ScaleJobNotAllowed))
}

func TestScaleJob(t *testing.T) {
	setupDB(t)

	// 构造数据
	job := createOneJob(t)
	updateJobFunc(t, job.ID, func(job *domain.Job) {
		job.Status.State = domain.JobStateRunning
	})
	updateOpFunc(t, job.Status.LatestOpID, func(op *domain.JobOperation) {
		op.Status.Phase = domain.OperationPhaseSucceeded
	})

	oldSpec := job.Spec
	newSpecAPI := basicJobSpecAPI(convert.JobMeta(&job.BaseModel, &job.Metadata))
	newSpecAPI.JobQuotaRequestDetail.QuotaItems[0].Replica++
	newSpec := convert.JobSpecAPI(newSpecAPI)

	// 执行测试方法
	_, err := svc.ScaleJob(ctx, &pb.ScaleJobRequest{Id: job.ID.UUID().String(), Spec: newSpecAPI})
	assert.Nil(t, err)
	job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
	assert.Nil(t, err)

	// 验证结果
	assert.True(t, reflect.DeepEqual(oldSpec, job.Spec))
	assert.True(t, reflect.DeepEqual(newSpec, job.Status.LatestOp.Spec.JobSpec))
}

func createOneStopableJob(t *testing.T) *domain.Job {
	job1 := createOneJob(t)
	updateJobFunc(t, job1.ID, func(job *domain.Job) {
		job.Status.State = domain.JobStateRunning
	})
	updateOpFunc(t, job1.Status.LatestOpID, func(op *domain.JobOperation) {
		op.Status.Phase = domain.OperationPhaseSucceeded
	})
	job, err := repo.JobRepo.GetJob(ctx, repo.DB(), job1.ID)
	assert.Nil(t, err)
	return job
}

func createOneDeletableJob(t *testing.T) *domain.Job {
	job1 := createOneJob(t)
	updateJobFunc(t, job1.ID, func(job *domain.Job) {
		job.Status.State = domain.JobStateStopped
	})
	updateOpFunc(t, job1.Status.LatestOpID, func(op *domain.JobOperation) {
		op.Spec.Type = domain.OperationTypeStop
		op.Status.Phase = domain.OperationPhaseSucceeded
	})
	job, err := repo.JobRepo.GetJob(ctx, repo.DB(), job1.ID)
	assert.Nil(t, err)
	return job
}

func TestStopsJob(t *testing.T) {
	setupDB(t)

	// 构造数据
	job1 := createOneStopableJob(t)
	job2 := createOneStopableJob(t)

	// 执行测试方法
	resp, err := svc.StopJobs(ctx, &pb.StopJobsRequest{Ids: []string{job1.ID.String(), job2.ID.String()}})

	// 验证结果
	assert.Nil(t, err)
	assert.Equal(t, resp.SucceededIds[0], job1.ID.String())
	assert.Equal(t, resp.SucceededIds[1], job2.ID.String())
}

func TestDeletesJob_NotExistWorkload(t *testing.T) {
	setupDB(t)
	// 执行测试方法
	resp, err := svc.DeleteJobs(ctx, &pb.DeleteJobsRequest{WorkloadIds: []string{types.NewUUID().String()}})

	// 验证结果
	assert.Nil(t, err)
	assert.Equal(t, 1, len(resp.SucceededIds))
}

func TestDeletesJob(t *testing.T) {
	setupDB(t)

	// 构造数据
	job1 := createOneDeletableJob(t)
	job2 := createOneDeletableJob(t)

	// 执行测试方法
	resp, err := svc.DeleteJobs(
		ctx,
		&pb.DeleteJobsRequest{
			WorkloadIds: []string{job1.Metadata.WorkloadID.String(), job2.Metadata.WorkloadID.String()},
		},
	)
	_, err1 := svc.GetJob(ctx, &pb.GetJobRequest{Id: job1.ID.String()})
	_, err2 := svc.GetJob(ctx, &pb.GetJobRequest{Id: job2.ID.String()})

	// 验证结果
	assert.Nil(t, err)
	assert.Equal(t, 2, len(resp.SucceededIds))
	assert.True(t, errors.IsError(err1, codes.JobNotFound))
	assert.True(t, errors.IsError(err2, codes.JobNotFound))
}

func TestDeleteJobWithScope(t *testing.T) {
	setupDB(t)
	tests := []struct {
		name      string
		scopeType commonpb.ScopeType
	}{
		{
			name:      "1",
			scopeType: commonpb.ScopeType_SCOPE_ORGANIZATION,
		},
		{
			name:      "2",
			scopeType: commonpb.ScopeType_SCOPE_PROJECT,
		},
		{
			name:      "3",
			scopeType: commonpb.ScopeType_SCOPE_ORGANIZATION,
		},
		{
			name:      "4",
			scopeType: commonpb.ScopeType_SCOPE_PLATFORM,
		},
	}
	for _, tt := range tests {
		cleanDB(t)

		// 构造数据
		job := createOneDeletableJob(t)
		scopeID := ""
		switch tt.scopeType {
		case commonpb.ScopeType_SCOPE_QUEUE:
			scopeID = job.Metadata.Ownership.QueueID.String()
		case commonpb.ScopeType_SCOPE_PROJECT:
			scopeID = job.Metadata.Ownership.ProjectID.String()
		case commonpb.ScopeType_SCOPE_ORGANIZATION:
			scopeID = job.Metadata.Ownership.OrganizationID.String()
		case commonpb.ScopeType_SCOPE_PLATFORM:
			scopeID = job.Metadata.Ownership.ClusterID.String()
		}

		// 执行测试方法
		_, err := svc.DeleteWithScope(ctx, &commonpb.DeleteWithScopeRequest{ScopeType: tt.scopeType, ScopeId: scopeID})
		_, err1 := svc.GetJob(ctx, &pb.GetJobRequest{Id: job.ID.String()})

		// 验证结果
		assert.Nil(t, err)
		assert.True(t, errors.IsError(err1, codes.JobNotFound))
	}
}

func TestListJobs_Filters(t *testing.T) {
	setupDB(t)

	job := createOneJob(t)
	jobAPI := convert.Job(job, true, true, true)

	// 执行测试方法
	resp, err := svc.ListJobs(ctx, &pb.ListJobsRequest{Filters: &pb.JobFilters{
		OwnerId:              &job.Metadata.Ownership.OwnerID,
		JobStates:            []commonpb.JobState{jobAPI.Status.State},
		WorkloadType:         &jobAPI.Metadata.WorkloadType,
		WorkloadIds:          []string{jobAPI.Metadata.WorkloadId},
		ClusterId:            &jobAPI.Metadata.ClusterId,
		OrganizationId:       &jobAPI.Metadata.OrganizationId,
		ProjectId:            &jobAPI.Metadata.ProjectId,
		QueueId:              &jobAPI.Metadata.QueueId,
		Priority:             &jobAPI.Metadata.Priority,
		RefResourceId:        &jobAPI.Metadata.ResourceRefs[0].ResourceId,
		RefResourceVersionId: &jobAPI.Metadata.ResourceRefs[0].VersionId,
		Ids:                  []string{jobAPI.Metadata.Id},
	}})

	// 验证结果
	assert.Nil(t, err)
	assert.Equal(t, 1, len(resp.Jobs))
	job1 := resp.Jobs[0]
	assert.Equal(t, "job1", job1.Metadata.Name)
	assert.Equal(t, "queue-001", job1.Metadata.QueueName)
}

func TestListJobs_ExcludeSpec(t *testing.T) {
	setupDB(t)

	job := createOneJob(t)
	jobAPI := convert.Job(job, true, true, true)

	// 执行测试方法
	resp1, err1 := svc.ListJobs(ctx, &pb.ListJobsRequest{})
	resp2, err2 := svc.ListJobs(ctx, &pb.ListJobsRequest{ExcludeQuotaReq: true})

	// 验证结果
	assert.Nil(t, err1)
	assert.Nil(t, err2)
	assert.NotNil(t, resp1.Jobs[0].Spec.JobQuotaRequestDetail)
	assert.True(
		t,
		reflect.DeepEqual(jobAPI.Spec.JobQuotaRequestDetail, resp1.Jobs[0].Spec.JobQuotaRequestDetail),
		resp1.Jobs[0].Spec.JobQuotaRequestDetail,
	)
	assert.True(
		t,
		reflect.DeepEqual(jobAPI.Spec.JobQuotaRequestDetail, resp1.Jobs[0].Spec.JobQuotaRequestDetail),
		jobAPI.Spec.JobQuotaRequestDetail,
	)

	assert.Nil(t, resp2.Jobs[0].Spec)
}

func TestListJobs_Paging(t *testing.T) {
	setupDB(t)

	_ = createOneJob(t)
	_ = createOneJob(t)
	_ = createOneJob(t)

	// 不分页返回全量
	resp, err := svc.ListJobs(ctx, &pb.ListJobsRequest{})
	assert.Nil(t, err)
	assert.Equal(t, 3, len(resp.Jobs))

	// 第一页
	resp, err = svc.ListJobs(ctx, &pb.ListJobsRequest{Paging: &commonpb.PagingRequest{
		PageSize: 1,
		Page:     1,
	}})
	assert.Nil(t, err)
	assert.Equal(t, 1, len(resp.Jobs))

	// 最后一页
	resp, err = svc.ListJobs(ctx, &pb.ListJobsRequest{Paging: &commonpb.PagingRequest{
		PageSize: 1,
		Page:     3,
	}})
	assert.Nil(t, err)
	assert.Equal(t, 1, len(resp.Jobs))

	// 不存在的页
	resp, err = svc.ListJobs(ctx, &pb.ListJobsRequest{Paging: &commonpb.PagingRequest{
		PageSize: 1,
		Page:     4,
	}})
	assert.Nil(t, err)
	assert.Equal(t, 0, len(resp.Jobs))
}

func TestGetJob_OngoingScaleOp(t *testing.T) {
	setupDB(t)

	// 构造数据
	job := createOneJob(t)
	updateJobFunc(t, job.ID, func(job *domain.Job) {
		job.Status.State = domain.JobStateRunning
	})
	updateOpFunc(t, job.Status.LatestOpID, func(op *domain.JobOperation) {
		op.Spec.Type = domain.OperationTypeScale
		op.Status.Phase = domain.OperationPhaseReceived
		op.Status.Scheduled = true
	})

	// 执行测试方法
	jobAPI, err := svc.GetJob(ctx, &pb.GetJobRequest{
		Id: job.ID.String(),
	})
	assert.Nil(t, err)

	// 验证结果
	ongoingScaleOp := &pb.JobScaleOperation{
		Phase:     pb.JobOperationPhase_OP_RECEIVED,
		Scheduled: true,
	}
	assert.True(t, reflect.DeepEqual(ongoingScaleOp, jobAPI.Job.Status.OngoingScaleOp))
}

func TestCountJobs(t *testing.T) {
	setupDB(t)

	// 构造数据
	job := createOneJob(t)
	updateJobFunc(t, job.ID, func(job *domain.Job) {
		job.Status.State = domain.JobStateRunning
	})

	// 执行测试方法
	resp, err := svc.CountActiveJobs(ctx, &pb.CountActiveJobsRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{Id: 1001},
			Context: &commonpb.Context{
				OrganizationId: job.Metadata.Ownership.OrganizationID.String(),
				ProjectId:      job.Metadata.Ownership.ProjectID.String(),
			},
		},
	})
	assert.Nil(t, err)
	assert.Equal(t, 1, len(resp.JobCounts))
}

func TestCountActiveJobsExcludeWorkloadTypes(t *testing.T) {
	setupDB(t)

	jobInfer := createOneJob(t)
	updateJobFunc(t, jobInfer.ID, func(job *domain.Job) {
		job.Status.State = domain.JobStateRunning
	})

	metaWS := basicJobMetaAPI()
	metaWS.WorkloadType = commonpb.WorkloadType_APP_WORKSPACE
	metaWS.Id = types.NewUUID().String()
	metaWS.WorkloadId = types.NewUUID().String()
	metaWS.OrganizationId = jobInfer.Metadata.Ownership.OrganizationID.String()
	metaWS.ProjectId = jobInfer.Metadata.Ownership.ProjectID.String()
	metaWS.ClusterId = jobInfer.Metadata.Ownership.ClusterID.String()
	respWS, err := svc.CreateJob(ctx, &pb.CreateJobRequest{
		Metadata: metaWS,
		Spec:     basicJobSpecAPI(metaWS),
	})
	assert.Nil(t, err)
	jobWS, err := repo.JobRepo.GetJob(ctx, repo.DB(), types.MustParseUUID(respWS.Id))
	assert.Nil(t, err)
	updateJobFunc(t, jobWS.ID, func(job *domain.Job) {
		job.Status.State = domain.JobStateRunning
	})

	hdr := &commonpb.Header{
		User: &commonpb.User{Id: 1001},
		Context: &commonpb.Context{
			OrganizationId: jobInfer.Metadata.Ownership.OrganizationID.String(),
			ProjectId:      jobInfer.Metadata.Ownership.ProjectID.String(),
		},
	}

	allResp, err := svc.CountActiveJobs(ctx, &pb.CountActiveJobsRequest{Header: hdr})
	assert.Nil(t, err)
	assert.Len(t, allResp.JobCounts, 2)

	exResp, err := svc.CountActiveJobs(ctx, &pb.CountActiveJobsRequest{
		Header: hdr,
		ExcludeWorkloadTypes: []commonpb.WorkloadType{
			commonpb.WorkloadType_APP_WORKSPACE,
		},
	})
	assert.Nil(t, err)
	assert.Len(t, exResp.JobCounts, 1)
	assert.Equal(t, commonpb.WorkloadType_INFER.String(), exResp.JobCounts[0].JobType)
	assert.Equal(t, int32(1), exResp.JobCounts[0].Count)
}
