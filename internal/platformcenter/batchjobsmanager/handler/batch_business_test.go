package handler

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	batchEntity "gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	"github.com/stretchr/testify/assert"
)

// 测试 validateBatchJobsForDeletion 函数
func TestBatchHandler_validateBatchJobsForDeletion(t *testing.T) {
	// 创建一个 BatchHandler 实例
	handler := &BatchHandler{}

	// 创建测试数据
	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	jobID1 := types.NewUUID()
	jobID2 := types.NewUUID()
	jobID3 := types.NewUUID()

	tasks := []*batchEntity.BatchJobsEntity{
		{
			JobID:     jobID1,
			ProjectID: projectID1,
			Status:    int32(types.Running), // 非终态
		},
		{
			JobID:     jobID2,
			ProjectID: projectID1,
			Status:    int32(types.Succeed), // 终态
		},
		{
			JobID:     jobID3,
			ProjectID: projectID2,
			Status:    int32(types.Succeed), // 终态
		},
	}

	projectList := types.UUIDList{projectID1}

	// 调用被测试的函数
	failedJobIDs, validTasks := handler.validateBatchJobsForDeletion(tasks, projectList)

	// 验证结果
	assert.Len(t, failedJobIDs, 2)
	assert.Contains(t, failedJobIDs, jobID1.String())
	assert.Contains(t, failedJobIDs, jobID3.String())

	assert.Len(t, validTasks, 1)
	assert.Equal(t, jobID2, validTasks[0].JobID)
}

// 测试 validateBatchJobsForCancellation 函数
func TestBatchHandler_validateBatchJobsForCancellation(t *testing.T) {
	// 创建一个 BatchHandler 实例
	handler := &BatchHandler{}

	// 创建测试数据
	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	jobID1 := types.NewUUID()
	jobID2 := types.NewUUID()
	jobID3 := types.NewUUID()
	jobID4 := types.NewUUID()

	tasks := []*batchEntity.BatchJobsEntity{
		{
			JobID:     jobID1,
			ProjectID: projectID1,
			Status:    int32(types.Succeed), // 终态
		},
		{
			JobID:     jobID2,
			ProjectID: projectID1,
			Status:    int32(types.Canceling), // Canceling 状态
		},
		{
			JobID:     jobID3,
			ProjectID: projectID1,
			Status:    int32(types.Running), // 非终态且非 Canceling
		},
		{
			JobID:     jobID4,
			ProjectID: projectID2,
			Status:    int32(types.Running),
		},
	}

	projectList := types.UUIDList{projectID1}

	// 调用被测试的函数
	failedJobIDs, validTasks := handler.validateBatchJobsForCancellation(tasks, projectList)

	// 验证结果
	assert.Len(t, failedJobIDs, 3)
	assert.Contains(t, failedJobIDs, jobID1.String()) // 终态任务
	assert.Contains(t, failedJobIDs, jobID2.String()) // Canceling 状态任务
	assert.Contains(t, failedJobIDs, jobID4.String()) // 不在项目列表中的任务

	assert.Len(t, validTasks, 1)
	assert.Equal(t, jobID3, validTasks[0].JobID)
}

// 测试 buildEntityFromRequest 函数
func TestBuildEntityFromRequest(t *testing.T) {
	// 创建测试数据
	jobID := types.NewUUID()
	projectID := types.NewUUID().String()
	organizationID := types.NewUUID().String()
	queueID := types.NewUUID().String()

	req := &pb.CreateBatchJobRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 12345,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID,
				OrganizationId: organizationID,
			},
		},
		JobName:     "test-job",
		Description: "test job description",
		JobType:     "test-type",
		ModelConfig: []*pbcommon.ResourceIdentifier{
			{
				Id:   "model-1",
				Name: "test-model",
				Rev:  "v1",
			},
		},
		DatasetsConfig: []*pbcommon.ResourceIdentifier{
			{
				Id:   "dataset-1",
				Name: "test-dataset",
				Rev:  "v1",
			},
		},
		ImageConfig: &pbcommon.ResourceIdentifier{
			Id:   "image-1",
			Name: "test-image",
			Rev:  "v1",
		},
		RuntimeConfig: &pb.RuntimeConfig{
			QueueId:  queueID,
			Priority: "high",
			Envs:     map[string]string{"key": "value"},
		},
		TrainCodeConfig: &pbcommon.TrainCodeConfig{
			CodeSource:  "git",
			CodeAddress: "https://github.com/test/repo.git",
			LaunchCmd:   "python train.py",
		},
		ResourceConfig: map[string]*pbcommon.ComputingQuotaItem{},
	}

	// 调用被测试的函数
	entity := buildEntityFromRequest(req, jobID)

	// 验证结果
	assert.Equal(t, jobID, entity.JobID)
	assert.Equal(t, int64(12345), entity.UserID)
	assert.Equal(t, types.MustParseUUID(projectID), entity.ProjectID)
	assert.Equal(t, types.MustParseUUID(organizationID), entity.OrganizationID)
	assert.Equal(t, "test-job", entity.JobName)
	assert.Equal(t, "test job description", entity.Description)
	assert.Equal(t, "test-type", entity.JobType)
	assert.Equal(t, int32(types.Pending), entity.Status)
	assert.Equal(t, int32(1), entity.Version)

	// 验证 ModelConfig
	assert.Len(t, entity.ModelConfig, 1)
	assert.Equal(t, "model-1", entity.ModelConfig[0].ID)
	assert.Equal(t, "test-model", entity.ModelConfig[0].Name)
	assert.Equal(t, "v1", entity.ModelConfig[0].Rev)

	// 验证 DatasetsConfig
	assert.Len(t, entity.DatasetsConfig, 1)
	assert.Equal(t, "dataset-1", entity.DatasetsConfig[0].ID)
	assert.Equal(t, "test-dataset", entity.DatasetsConfig[0].Name)
	assert.Equal(t, "v1", entity.DatasetsConfig[0].Rev)

	// 验证 ImageConfig
	assert.Equal(t, "image-1", entity.ImageConfig.ID)
	assert.Equal(t, "test-image", entity.ImageConfig.Name)
	assert.Equal(t, "v1", entity.ImageConfig.Rev)

	// 验证 RuntimeConfig
	assert.Equal(t, types.MustParseUUID(queueID), entity.RuntimeConfig.QueueID)
	assert.Equal(t, "high", entity.RuntimeConfig.Priority)
	assert.Equal(t, map[string]string{"key": "value"}, entity.RuntimeConfig.Envs)

	// 验证 TrainCodeConfig
	assert.Equal(t, "git", entity.JobCode.CodeSource)
	assert.Equal(t, "https://github.com/test/repo.git", entity.JobCode.CodeAddress)
	assert.Equal(t, "python train.py", entity.JobCode.LaunchCmd)

	// 验证 ResourceConfig
	assert.Len(t, entity.ResourceConfig, 0)
}

// 测试 handleDatasetsConfigField 函数
func TestHandleDatasetsConfigField(t *testing.T) {
	// 创建测试数据
	entity := &batchEntity.BatchJobsEntity{
		DatasetsConfig: api.ResourceIdentifiers{
			{
				ID:   "dataset-1",
				Name: "test-dataset-1",
				Rev:  "v1",
			},
			{
				ID:   "dataset-2",
				Name: "test-dataset-2",
				Rev:  "v2",
			},
		},
	}

	var detail []*pbcommon.ResourceIdentifier

	// 调用被测试的函数
	handleDatasetsConfigField(entity, &detail)

	// 验证结果
	assert.Len(t, detail, 2)
	assert.Equal(t, "dataset-1", detail[0].Id)
	assert.Equal(t, "test-dataset-1", detail[0].Name)
	assert.Equal(t, "v1", detail[0].Rev)
	assert.Equal(t, "dataset-2", detail[1].Id)
	assert.Equal(t, "test-dataset-2", detail[1].Name)
	assert.Equal(t, "v2", detail[1].Rev)
}

// 测试 handleModelConfigField 函数
func TestHandleModelConfigField(t *testing.T) {
	// 创建测试数据
	entity := &batchEntity.BatchJobsEntity{
		ModelConfig: api.ResourceIdentifiers{
			{
				ID:   "model-1",
				Name: "test-model-1",
				Rev:  "v1",
			},
			{
				ID:   "model-2",
				Name: "test-model-2",
				Rev:  "v2",
			},
		},
	}

	var detail []*pbcommon.ResourceIdentifier

	// 调用被测试的函数
	handleModelConfigField(entity, &detail)

	// 验证结果
	assert.Len(t, detail, 2)
	assert.Equal(t, "model-1", detail[0].Id)
	assert.Equal(t, "test-model-1", detail[0].Name)
	assert.Equal(t, "v1", detail[0].Rev)
	assert.Equal(t, "model-2", detail[1].Id)
	assert.Equal(t, "test-model-2", detail[1].Name)
	assert.Equal(t, "v2", detail[1].Rev)
}

// 测试 handleImageConfigField 函数
func TestHandleImageConfigField(t *testing.T) {
	// 创建测试数据
	entity := &batchEntity.BatchJobsEntity{
		ImageConfig: api.ResourceIdentifier{
			ID:   "image-1",
			Name: "test-image",
			Rev:  "v1",
		},
	}

	detail := &pbcommon.ResourceIdentifier{}

	// 调用被测试的函数
	handleImageConfigField(entity, detail)

	// 验证结果
	assert.Equal(t, "image-1", detail.Id)
	assert.Equal(t, "test-image", detail.Name)
	assert.Equal(t, "v1", detail.Rev)
}

// 测试 handleRuntimeConfigField 函数
func TestHandleRuntimeConfigField(t *testing.T) {
	// 创建测试数据
	queueID := types.NewUUID()
	entity := &batchEntity.BatchJobsEntity{
		RuntimeConfig: batchEntity.BatchRuntimeConfig{
			QueueID:    queueID,
			Priority:   "high",
			Envs:       map[string]string{"key": "value"},
			ExpertMode: true,
		},
	}

	detail := &pb.RuntimeConfig{}

	// 调用被测试的函数
	handleRuntimeConfigField(entity, detail)

	// 验证结果
	assert.Equal(t, queueID.String(), detail.QueueId)
	assert.Equal(t, "high", detail.Priority)
	assert.Equal(t, map[string]string{"key": "value"}, detail.Envs)
	assert.Equal(t, true, detail.IsExpertMode)
}

// 测试 handleResourceConfigField 函数
func TestHandleResourceConfigField(t *testing.T) {
	// 创建测试数据
	entity := &batchEntity.BatchJobsEntity{
		ResourceConfig: map[string]*pbcommon.ComputingQuotaItem{},
	}

	detail := make(map[string]*pbcommon.ComputingQuotaItem)

	// 调用被测试的函数
	handleResourceConfigField(entity, detail)

	// 验证结果
	assert.Len(t, detail, 0)
}

// 测试 handleTrainCodeConfigField 函数
func TestHandleTrainCodeConfigField(t *testing.T) {
	// 创建测试数据
	entity := &batchEntity.BatchJobsEntity{
		JobCode: api.TrainCodeConfig{
			CodeSource:  "git",
			CodeAddress: "https://github.com/test/repo.git",
			LaunchCmd:   "python train.py",
			Branch:      "main",
		},
	}

	detail := &pbcommon.TrainCodeConfig{}

	// 调用被测试的函数
	handleTrainCodeConfigField(entity, detail)

	// 验证结果
	assert.Equal(t, "git", detail.CodeSource)
	assert.Equal(t, "https://github.com/test/repo.git", detail.CodeAddress)
	assert.Equal(t, "python train.py", detail.LaunchCmd)
	assert.Equal(t, "main", detail.Branch)
}
