//go:build test

package manager

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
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
	mng *JobManager
	ctx context.Context
)

func setup(t *testing.T) {
	ctx = context.Background()
	mng = &JobManager{}
	setupDB(t)
	setupControllers()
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

func setupControllers() {
	_ = retryhandler.GetInstance().Initialize(&framework.ControllerOption{})
	retryhandler.GetInstance().Run(wait.NeverStop)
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

func updateJobFunc(t *testing.T, id types.UUID, f func(job *domain.Job)) {
	if f == nil {
		return
	}
	job, err := repo.JobRepo.GetJob(ctx, repo.DB(), id)
	assert.Nil(t, err)
	f(job)
	err = repo.JobRepo.UpdateJob(ctx, repo.DB(), job)
	assert.Nil(t, err)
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
}

func TestScaleJob_Transition(t *testing.T) {
	setup(t)
	tests := []struct {
		name    string
		jobFunc func(*domain.Job)
		opFunc  func(*domain.JobOperation)
		want    error
	}{
		{
			name:    "1",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateRunning },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStart
				op.Status.Phase = domain.OperationPhaseSucceeded
			},
			want: nil,
		},
		{
			name:    "2",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStarting },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStart
			},
			want: domain.ErrInvalidJobTransition,
		},
		{
			name:    "3",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateRunning },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeScale
			},
			want: nil,
		},
		{
			name:    "4",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStopped },
			want:    domain.ErrInvalidJobTransition,
		},
	}
	for _, tt := range tests {
		cleanDB(t)

		// 构造数据
		var err error
		job := addOneJob(t)
		updateJobFunc(t, job.ID, tt.jobFunc)
		updateOpFunc(t, job.Status.LatestOp.ID, tt.opFunc)

		// 执行测试方法
		newSpecAPI := basicJobAPI().Spec
		newSpec := convert.JobSpecAPI(newSpecAPI)
		job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
		assert.Nil(t, err)
		err = mng.ScaleJob(ctx, job, &newSpec)

		// 验证结果
		assert.True(t, errors.Is(err, tt.want), tt.name)
	}
}

func TestStopJob_Transition(t *testing.T) {
	setup(t)
	tests := []struct {
		name    string
		jobFunc func(*domain.Job)
		opFunc  func(*domain.JobOperation)
		want    error
	}{
		{
			name: "1",
			want: nil,
		},
		{
			name:    "2",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateScheduled },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStart
			},
			want: nil,
		},
		{
			name: "3",
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStop
			},
			want: domain.ErrInvalidJobTransition,
		},
		{
			name:    "4",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateFailed },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeFail
				op.Status.Phase = domain.OperationPhaseSucceeded
			},
			want: domain.ErrInvalidJobTransition,
		},
		{
			name:    "5",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateRunning },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeFail
				op.Status.Phase = domain.OperationPhaseFailed
			},
			want: domain.ErrInvalidJobTransition,
		},
	}
	for _, tt := range tests {
		cleanDB(t)

		// 构造数据
		var err error
		job := addOneJob(t)
		updateJobFunc(t, job.ID, tt.jobFunc)
		updateOpFunc(t, job.Status.LatestOp.ID, tt.opFunc)

		// 执行测试方法
		job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
		assert.Nil(t, err)
		err = mng.StopJob(ctx, job)
		job2, err2 := repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
		assert.Nil(t, err2)

		// 验证结果
		assert.True(t, errors.Is(err, tt.want), tt.name)
		if tt.want == nil {
			assert.Equal(t, domain.JobStateStopping, job2.Status.State)
		} else {
			assert.Equal(t, job.Status.State, job2.Status.State)
		}
	}
}

func TestCompleteJob_Transition(t *testing.T) {
	setup(t)
	tests := []struct {
		name    string
		jobFunc func(*domain.Job)
		opFunc  func(*domain.JobOperation)
		want    error
	}{
		{
			name: "1",
			want: nil,
		},
		{
			name:    "2",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateScheduled },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStart
			},
			want: nil,
		},
		{
			name: "3",
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStop
			},
			want: domain.ErrInvalidJobTransition,
		},
		{
			name:    "4",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateFailed },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeFail
				op.Status.Phase = domain.OperationPhaseSucceeded
			},
			want: domain.ErrInvalidJobTransition,
		},
		{
			name:    "5",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateRunning },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeFail
				op.Status.Phase = domain.OperationPhaseFailed
			},
			want: domain.ErrInvalidJobTransition,
		},
	}
	for _, tt := range tests {
		cleanDB(t)

		// 构造数据
		var err error
		job := addOneJob(t)
		updateJobFunc(t, job.ID, tt.jobFunc)
		updateOpFunc(t, job.Status.LatestOp.ID, tt.opFunc)

		// 执行测试方法
		job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
		assert.Nil(t, err)
		err = mng.CompleteJob(ctx, job, domain.JobStateExt{State: domain.JobStateFailed, StateReason: "test reason"})

		// 验证结果
		assert.True(t, errors.Is(err, tt.want), tt.name)
	}
}

func TestDeleteJob_Transition(t *testing.T) {
	setup(t)
	tests := []struct {
		name    string
		jobFunc func(*domain.Job)
		opFunc  func(*domain.JobOperation)
		want    error
	}{
		{
			name: "1",
			want: domain.ErrInvalidJobTransition,
		},
		{
			name:    "2",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateScheduled },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStart
			},
			want: domain.ErrInvalidJobTransition,
		},
		{
			name:    "3",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStopped },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStop
				op.Status.Phase = domain.OperationPhaseSucceeded
			},
			want: nil,
		},
		{
			name:    "4",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateFailed },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeFail
				op.Status.Phase = domain.OperationPhaseSucceeded
			},
			want: nil,
		},
		{
			name:    "5",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateSucceeded },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeSucceed
				op.Status.Phase = domain.OperationPhaseSucceeded
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		cleanDB(t)

		// 构造数据
		var err error
		job := addOneJob(t)
		updateJobFunc(t, job.ID, tt.jobFunc)
		updateOpFunc(t, job.Status.LatestOp.ID, tt.opFunc)

		// 执行测试方法
		job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
		assert.Nil(t, err)
		err = mng.DeleteJob(ctx, job, false)

		// 验证结果
		assert.True(t, errors.Is(err, tt.want), tt.name)
	}
}

func TestDeleteJobForced_Transition(t *testing.T) {
	setup(t)
	tests := []struct {
		name    string
		jobFunc func(*domain.Job)
		opFunc  func(*domain.JobOperation)
		want    error
	}{
		{
			name: "1",
			want: nil,
		},
		{
			name:    "2",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateScheduled },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStart
			},
			want: nil,
		},
		{
			name:    "3",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateStopped },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStop
				op.Status.Phase = domain.OperationPhaseSucceeded
			},
			want: nil,
		},
		{
			name:    "4",
			jobFunc: func(job *domain.Job) { job.Status.State = domain.JobStateFailed },
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeFail
				op.Status.Phase = domain.OperationPhaseSucceeded
			},
			want: nil,
		},
		{
			name: "5",
			opFunc: func(op *domain.JobOperation) {
				op.Spec.Type = domain.OperationTypeStopAndDelete
			},
			want: domain.ErrInvalidJobTransition,
		},
	}
	for _, tt := range tests {
		cleanDB(t)

		// 构造数据
		var err error
		job := addOneJob(t)
		updateJobFunc(t, job.ID, tt.jobFunc)
		updateOpFunc(t, job.Status.LatestOp.ID, tt.opFunc)

		// 执行测试方法
		job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
		assert.Nil(t, err)
		err = mng.DeleteJob(ctx, job, true)

		// 验证结果
		assert.True(t, errors.Is(err, tt.want), tt.name)
	}
}

func TestDeleteJob(t *testing.T) {
	setup(t)
	// 构造数据
	var err error
	job := addOneJob(t)
	updateJobFunc(t, job.ID, func(job *domain.Job) { job.Status.State = domain.JobStateFailed })
	updateOpFunc(t, job.Status.LatestOp.ID, func(op *domain.JobOperation) {
		op.Spec.Type = domain.OperationTypeFail
		op.Status.Phase = domain.OperationPhaseSucceeded
	})

	// 执行测试方法
	job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
	assert.Nil(t, err)
	oldOp := job.Status.LatestOp
	err = mng.DeleteJob(ctx, job, false)
	assert.Nil(t, err)
	newOp := job.Status.LatestOp

	// 验证结果
	assert.True(t, oldOp.Status.Phase == domain.OperationPhaseSucceeded)
	assert.True(t, newOp.Spec.Type == domain.OperationTypeDelete)
	assert.True(t, newOp.Status.Phase == domain.OperationPhaseSucceeded)
	assert.Nil(t, cache.GetJob(job.ID))
}

func TestDeleteJobForced(t *testing.T) {
	setup(t)
	// 构造数据
	var err error
	job := addOneJob(t)

	// 执行测试方法
	job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
	assert.Nil(t, err)
	oldOp := job.Status.LatestOp
	err = mng.DeleteJob(ctx, job, true)
	assert.Nil(t, err)
	newOp := job.Status.LatestOp

	// 验证结果
	assert.True(t, oldOp.Status.Phase == domain.OperationPhaseObsolete)
	assert.True(t, newOp.Spec.Type == domain.OperationTypeStopAndDelete)
	assert.True(t, newOp.Status.Phase == domain.OperationPhaseReceived)
}

func TestSucceedJob(t *testing.T) {
	setup(t)
	// 构造数据
	var err error
	job := addOneJob(t)
	updateJobFunc(t, job.ID, func(job *domain.Job) { job.Status.State = domain.JobStateRunning })
	updateOpFunc(t, job.Status.LatestOp.ID, func(op *domain.JobOperation) {
		op.Status.Phase = domain.OperationPhaseSucceeded
	})

	// 执行测试方法
	job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
	assert.Nil(t, err)
	oldOp := job.Status.LatestOp
	err = mng.CompleteJob(ctx, job, domain.JobStateExt{State: domain.JobStateSucceeded})
	assert.Nil(t, err)
	newOp := job.Status.LatestOp

	// 验证结果
	assert.True(t, oldOp.Status.Phase == domain.OperationPhaseSucceeded)
	assert.True(t, newOp.Spec.Type == domain.OperationTypeSucceed)
	assert.True(t, newOp.Status.Phase == domain.OperationPhaseReceived)
}

func TestFailJob(t *testing.T) {
	setup(t)
	// 构造数据
	var err error
	job := addOneJob(t)
	updateJobFunc(t, job.ID, func(job *domain.Job) { job.Status.State = domain.JobStateRunning })
	updateOpFunc(t, job.Status.LatestOp.ID, func(op *domain.JobOperation) {
		op.Status.Phase = domain.OperationPhaseSucceeded
	})

	// 执行测试方法
	job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
	assert.Nil(t, err)
	oldOp := job.Status.LatestOp
	err = mng.CompleteJob(ctx, job, domain.JobStateExt{State: domain.JobStateFailed, StateReason: "test reason"})
	assert.Nil(t, err)
	newOp := job.Status.LatestOp

	// 验证结果
	assert.True(t, oldOp.Status.Phase == domain.OperationPhaseSucceeded)
	assert.True(t, newOp.Spec.Type == domain.OperationTypeFail)
	assert.True(t, newOp.Status.Phase == domain.OperationPhaseReceived)
}

func TestScaleJob(t *testing.T) {
	setup(t)
	// 构造数据
	var err error
	job := addOneJob(t)
	updateJobFunc(t, job.ID, func(job *domain.Job) { job.Status.State = domain.JobStateRunning })
	updateOpFunc(t, job.Status.LatestOp.ID, func(op *domain.JobOperation) {
		op.Status.Phase = domain.OperationPhaseSucceeded
	})

	// 执行测试方法
	job, err = repo.JobRepo.GetJob(ctx, repo.DB(), job.ID)
	assert.Nil(t, err)
	err = mng.ScaleJob(ctx, job, &domain.JobSpec{})
	assert.Nil(t, err)
	newOp := job.Status.LatestOp

	// 验证结果
	assert.True(t, newOp.Spec.Type == domain.OperationTypeScale)
	assert.True(t, newOp.Status.Phase == domain.OperationPhaseReceived)
}

func TestStartJob(t *testing.T) {
	setup(t)
	// 构造数据
	job := addOneJob(t)
	op := job.Status.LatestOp

	// 验证结果
	assert.True(t, op.Spec.Type == domain.OperationTypeStart)
	assert.True(t, op.Status.Phase == domain.OperationPhaseReceived)
	assert.NotNil(t, cache.GetJob(job.ID))
}

func TestStartJob_DuplicateKey(t *testing.T) {
	setup(t)
	// 构造数据
	job := addOneJob(t)
	for i := range job.Metadata.ResourceRefs {
		job.Metadata.ResourceRefs[i].ID = types.NewUUID()
	}
	// 执行方法
	err := mng.CreateJob(ctx, job)

	// 验证结果
	assert.True(t, IsErrDuplicateJobID(err))
}
