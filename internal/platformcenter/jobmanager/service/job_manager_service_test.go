package service

import (
	"context"
	"encoding/json"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/stretchr/testify/suite"
	k8sapps "k8s.io/api/apps/v1"
	k8score "k8s.io/api/core/v1"
)

type JobManagerServiceSuite struct {
	*types.DatabaseSuite
	svc *JobManagerService
}

func TestJobManagerService(t *testing.T) {
	s := &JobManagerServiceSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&domain.Job{},
			&domain.VersionedResource{},
			&domain.JobOperation{},
		),
	}
	suite.Run(t, s)
}

func (suite *JobManagerServiceSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.svc = &JobManagerService{db: suite.DB()}
}

func (suite *JobManagerServiceSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *JobManagerServiceSuite) CleanDB() {
	var err error
	err = suite.DB().Exec("DELETE FROM jobs").Error
	suite.Nil(err)
	err = suite.DB().Exec("DELETE FROM job_operations").Error
	suite.Nil(err)
	err = suite.DB().Exec("DELETE FROM job_resource_relations").Error
	suite.Nil(err)
}

func (suite *JobManagerServiceSuite) AddOneJob() *domain.Job {
	jobAPI := suite.basicJobAPI()
	response, err := suite.svc.CreateJob(context.Background(), &pb.CreateJobRequest{Metadata: jobAPI.Metadata, Spec: jobAPI.Spec})
	suite.Nil(err)
	job, err := repo.JobRepo.GetJob(context.Background(), suite.svc.db, types.MustParseUUID(response.Id))
	suite.Nil(err)
	return job
}

// func (suite *JobManagerServiceSuite) basicJob() *domain.Job {
// 	jobAPI := suite.basicJobAPI()
// 	job := convertJobAPI(&pb.CreateJobRequest{
// 		Metadata: jobAPI.Metadata,
// 		Spec:     jobAPI.Spec,
// 	})
// 	job.Status = domain.JobStatus{
// 		State: domain.JobStateCreated,
// 	}
// 	return job
// }

func (suite *JobManagerServiceSuite) basicJobAPI() *pb.Job {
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
	k8sObj1Bytes, err := json.Marshal(k8sObj1)
	suite.Nil(err)
	return &pb.Job{
		Metadata: &pb.JobMeta{
			Id:             types.NewUUID().String(),
			WorkloadType:   commonpb.WorkloadType_DISTRIBUTED_INFER,
			WorkloadId:     types.NewUUID().String(),
			QuotaId:        types.NewUUID().String(),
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

func (suite *JobManagerServiceSuite) UpdateJob(id types.UUID, f func(job *domain.Job)) {
	job, err := repo.JobRepo.GetJob(context.Background(), suite.svc.db, id)
	suite.Nil(err, job.ID.String())
	f(job)
	err = repo.JobRepo.UpdateJob(context.Background(), suite.svc.db, job)
	suite.Nil(err)
}

func (suite *JobManagerServiceSuite) TestScaleJob() {
	tests := []struct {
		name     string
		dataFunc func(*domain.Job)
		want     *codes.ErrorCode
	}{
		{name: "JobStateCreated", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateCreated }, want: &codes.InvalidJobTransition},
		{name: "JobStatePending", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStatePending }, want: &codes.InvalidJobTransition},
		{name: "JobStateStarting", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStarting }, want: &codes.InvalidJobTransition},
		{name: "JobStateRunning", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateRunning }, want: nil},
		{name: "JobStateStopping", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStopping }, want: &codes.InvalidJobTransition},
	}
	for _, tt := range tests {
		suite.CleanDB()
		job := suite.AddOneJob()
		suite.UpdateJob(job.ID, tt.dataFunc)
		_, err := suite.svc.ScaleJob(context.Background(), &pb.ScaleJobRequest{
			Id:   job.ID.String(),
			Spec: suite.basicJobAPI().Spec,
		})
		suite.Equal(tt.want, errors.ErrorCode(err))
	}
}

func (suite *JobManagerServiceSuite) TestStopJobs_Transition() {
	tests := []struct {
		name     string
		dataFunc func(*domain.Job)
		want     *codes.ErrorCode
	}{
		{name: "JobStateCreated", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateCreated }, want: &codes.InvalidJobTransition},
		{name: "JobStatePending", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStatePending }, want: nil},
		{name: "JobStateStarting", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStarting }, want: nil},
		{name: "JobStateRunning", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateRunning }, want: nil},
		{name: "JobStateStopping", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStopping }, want: &codes.InvalidJobTransition},
	}
	for _, tt := range tests {
		suite.CleanDB()
		job := suite.AddOneJob()
		suite.UpdateJob(job.ID, tt.dataFunc)
		resp, err := suite.svc.StopJobs(context.Background(), &pb.StopJobsRequest{
			Ids: []string{job.ID.String()},
		})
		suite.Nil(err)
		if tt.want == nil {
			suite.Equal(resp.SucceededIds[0], job.ID.String())
			suite.Nil(resp.Error)
		} else {
			suite.Equal(tt.want.Code, resp.Error.Code)
		}
	}
}

func (suite *JobManagerServiceSuite) TestStopJobs_Batch() {
	suite.CleanDB()
	job := suite.AddOneJob()
	suite.UpdateJob(job.ID, func(job *domain.Job) { job.Status.State = domain.JobStateStopping })
	job2 := suite.AddOneJob()
	suite.UpdateJob(job2.ID, func(job *domain.Job) { job.Status.State = domain.JobStatePending })
	resp, err := suite.svc.StopJobs(context.Background(), &pb.StopJobsRequest{
		Ids: []string{job.ID.String(), job2.ID.String()},
	})
	suite.Nil(err)
	suite.Equal(0, len(resp.SucceededIds))
	suite.Equal(codes.InvalidJobTransition.Code, resp.Error.Code)
}

func (suite *JobManagerServiceSuite) TestDeleteJobs_Transition() {
	tests := []struct {
		name     string
		dataFunc func(*domain.Job)
		want     *codes.ErrorCode
	}{
		{name: "JobStateCreated", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateCreated }, want: &codes.DeleteUncompletedJob},
		{name: "JobStatePending", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStatePending }, want: &codes.DeleteUncompletedJob},
		{name: "JobStateStopping", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStopping }, want: &codes.DeleteUncompletedJob},
		{name: "JobStateStarting", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStopped }, want: nil},
		{name: "JobStateStarting", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateSucceeded }, want: nil},
		{name: "JobStateStarting", dataFunc: func(job *domain.Job) { job.Status.State = domain.JobStateFailed }, want: nil},
	}
	for _, tt := range tests {
		suite.CleanDB()
		job := suite.AddOneJob()
		suite.UpdateJob(job.ID, tt.dataFunc)
		resp, err := suite.svc.DeleteJobs(context.Background(), &pb.DeleteJobsRequest{
			WorkloadIds: []string{job.Metadata.WorkloadID.String()},
		})
		suite.Nil(err)
		if tt.want == nil {
			suite.Equal(resp.SucceededIds[0], job.Metadata.WorkloadID.String())
			suite.Nil(resp.Error)
		} else {
			suite.Equal(tt.want.Code, resp.Error.Code)
		}
	}
}

func (suite *JobManagerServiceSuite) TestDeleteJobs_Batch() {
	suite.CleanDB()
	job := suite.AddOneJob()
	suite.UpdateJob(job.ID, func(job *domain.Job) { job.Status.State = domain.JobStateStopped })
	job2 := suite.AddOneJob()
	suite.UpdateJob(job2.ID, func(job *domain.Job) { job.Status.State = domain.JobStateSucceeded })
	resp, err := suite.svc.DeleteJobs(context.Background(), &pb.DeleteJobsRequest{
		WorkloadIds: []string{job.Metadata.WorkloadID.String(), job2.Metadata.WorkloadID.String()},
	})
	suite.Nil(err)
	suite.Equal(2, len(resp.SucceededIds))
	suite.Nil(resp.Error)
}
