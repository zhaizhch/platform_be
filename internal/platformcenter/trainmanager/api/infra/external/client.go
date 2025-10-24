// Package external client for other services
package external

import (
	"context"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	auth "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	project "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbimage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pbruntime "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

/*************************************  权限相关接口 **/

// CheckManagementPermissions IAM 检查用户是否具备某个权限
// 删除/取消使用
func CheckManagementPermissions(db *gorm.DB, header *pbcommon.Header, authCode api.PlatformPermission) (bool, error) {
	// 最后一个参数为true 关注当前项目是否冻结
	permissionList := []auth.VerifyPermissionItem{
		{
			OrgUnit: project.OrgUnit{Type: "project", ID: types.MustParseUUID(header.GetContext().GetProjectId())},
			PermissionIDs: []int64{
				api.PermissionIDMap[authCode],
			},
		},
	}

	pass, lacks, err := auth.VerifyPermissions(
		db,
		header.GetUser().GetId(),
		permissionList,
		header.GetContext().GetInManagementMode(),
		false,
	)

	zap.S().Info("CheckManagementPermissions",
		zap.Any("permissionList", permissionList),
		zap.Any("pass", pass),
		zap.Any("lacks", lacks),
		zap.Any("err", err),
	)

	return pass, err
}

// CheckListPermissionsAndGetOrg IAM 获取权限下的project范围列表
// 列表和批量操作使用
func CheckListPermissionsAndGetOrg(
	db *gorm.DB,
	header *pbcommon.Header,
	authCode api.PlatformPermission,
) (types.UUIDList, error) {
	// 仅关注结果中的project结构即可 不用关注org
	gotTargets, err := auth.GetOrgUnitsUserHasPermission(
		db,
		header.GetUser().GetId(),
		api.PermissionIDMap[authCode],
		header.GetContext().GetInManagementMode(),
	)
	if err != nil {
		return nil, err
	}

	// 筛选出 Type 为 "project" 的 OrgUnit，并将它们的 ID 组装成 UUID 列表
	projectIDs := types.NewUUIDList(0)
	for _, target := range gotTargets {
		if target != nil && target.Type == api.Project {
			projectIDs = append(projectIDs, target.ID)
		}
	}

	return projectIDs, nil
}

// CheckQueueWithParentID QueueManager 获取队列和项目关系
// 创建使用
func CheckQueueWithParentID(
	db *gorm.DB,
	projectID types.UUID,
	queueID types.UUID,
) (string, error) {
	if db == nil || queueID.IsEmpty() {
		return "", fmt.Errorf("input parameters are invalid")
	}
	zap.S().Debugf("[ProjectManager] fetch Queue %s information", queueID)

	orgUnitMap, badIDs, err := project.GetOrgUnitsWithIDs(db, []*project.OrgUnit{
		{
			Type: api.Queue,
			ID:   queueID,
		},
	}, true)
	if err != nil {
		zap.S().Errorf("[ProjectManager] failed to fetch Queue %s information: %v", queueID, err)
		return "", fmt.Errorf("queue %s not available: %w", queueID, err)
	}

	if len(orgUnitMap) == 0 {
		return "", fmt.Errorf("queue %s not found, badIDs: %v", queueID, badIDs)
	}

	orgUnit := orgUnitMap[queueID.String()]
	if orgUnit.Parent == nil || orgUnit.Parent.ID != projectID {
		return "", fmt.Errorf("queue %s has no parent or parent is not project %s", queueID, projectID)
	}

	zap.S().Debugf("[ProjectManager] fetch Queue %s information: %s", queueID, orgUnit.Name)
	return orgUnit.Name, nil // Return the name of the queue organization unit
}

// GetNamesByUserIDs 根据用户ID列表获取用户名称
func GetNamesByUserIDs(ctx context.Context, db *gorm.DB, userIDs []int64) (names map[int64]string, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("fetch names on User IDs: %v", userIDs)
	result, err := auth.GetUsersSimplifiedInfo(db, userIDs, false)
	if err != nil {
		logger.Errorf("failed to fetch names on User: %v", err)
		return nil, err
	}

	names = make(map[int64]string)
	for _, user := range result {
		names[user.ID] = user.DisplayName
	}
	return names, err
}

// GetNamesByTypeIDs 根据TypeID列表获取Type名称
// 组织/项目/队列
func GetNamesByTypeIDs(ctx context.Context,
	db *gorm.DB,
	orgUnits []*project.OrgUnit,
) (orgUnitMap map[string]*project.OrgUnitInTree, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("fetch names on User IDs: %v", orgUnits)
	nameMap, _, err := project.GetOrgUnitsWithIDs(db, orgUnits, false)
	if err != nil {
		logger.Errorf("failed to fetch names on User: %v", err)
		return nil, err
	}

	if len(nameMap) == 0 {
		return nil, fmt.Errorf("no names found")
	}

	return nameMap, err
}

// GenerateSecret SecretManager 生成密钥
func GenerateSecret(_ context.Context) error {
	return nil
}

/*************************************  配额相关接口 **/

// PreCheckQuota Quota Manager 预检查资源配额
func PreCheckQuota(ctx context.Context,
	header *pbcommon.Header, queueID, priority string,
	quotaList []*pbcommon.ComputingQuotaItem,
	quotaClient pbquota.QuotaManagerServiceClient,
) (*pbquota.PrecheckResponse, error) {
	JobQuotaDetail := &pbcommon.JobQuotaRequestDetail{
		QueueId:    queueID,
		Priority:   priority,
		QuotaItems: quotaList,
	}

	resp, err := quotaClient.PreCheckJobQuota(
		ctx,
		&pbquota.PreCheckQuotaRequest{
			Header:         header,
			JobQuotaDetail: JobQuotaDetail,
		},
	)
	if err != nil {
		zap.S().Error("PreCheckQuota",
			zap.Error(err),
			zap.Any("quotaList", quotaList),
		)
		return nil, errors.NewRPCErrorf(codes.QuotaPreCheckErr, "quota precheck error: %v", err)
	}

	return resp, nil
}

/*************************************  资产类：model/dataset/镜像 相关接口 **/

// CheckModelStatus ModelRepo 获取模型和版本信息
func CheckModelStatus(
	ctx context.Context,
	header *pbcommon.Header,
	models []*pb.ResourceIdentifier,
	modelClient pbmodel.ModelServiceClient,
) (*pbmodel.BatchPreCheckRevisionInfoResponse, error) {
	IDList := make([]string, len(models))
	for i, model := range models {
		IDList[i] = model.GetRev()
	}

	zap.S().Infof("CheckModelStatus model revision: %v", IDList)
	revisionResp, err := modelClient.BatchPreCheckRevisionInfo(
		ctx,
		&pbmodel.BatchPreCheckRevisionInfoRequest{
			Header:      header,
			RevisionIds: IDList,
		},
	)
	if err != nil {
		zap.S().Error("CheckModelStatus",
			zap.Error(err),
			zap.Any("models", models),
		)
		return nil, errors.NewRPCErrorf(
			codes.TrainExternalServiceError,
			"model-manager : failed to get model revision: %v",
			err,
		)
	}
	zap.S().Infof("CheckModelStatus model revision: %v", revisionResp.GetRevisionInfos())

	return revisionResp, nil
}

// CheckDatasetStatus DatasetRepo 获取数据集和版本信息
func CheckDatasetStatus(ctx context.Context,
	header *pbcommon.Header,
	datasets *pb.TrainDataset,
	datasetClient pbdataset.DatasetManagerServiceClient,
) (*pbdataset.BatchGetVersionsResponse, error) {
	IDList := make([]string, len(datasets.GetDatasets()))
	for i, dataset := range datasets.GetDatasets() {
		IDList[i] = dataset.GetRev()
	}
	resp, err := datasetClient.BatchGetVersions(
		ctx,
		&pbdataset.BatchGetVersionsRequest{
			Header:    header,
			VersionId: IDList,
		},
	)
	if err != nil {
		zap.S().Error("CheckDatasetStatus",
			zap.Error(err),
			zap.Any("datasets", datasets),
		)
		return nil, errors.NewRPCErrorf(
			codes.TrainExternalServiceError,
			"dataset-manager : failed to get dataset revision: %v",
			err,
		)
	}
	zap.S().Infof("CheckDatasetStatus dataset revision: %v", resp.GetVersionsBasic())

	return resp, nil
}

// CheckImageStatus RuntimeManager 获取镜像和版本信息
func CheckImageStatus(ctx context.Context,
	header *pbcommon.Header,
	image *pb.ResourceIdentifier,
	imageClient pbimage.ImageServiceClient,
) (*pbimage.GetImageFQINResponse, error) {
	resp, err := imageClient.GetImageFQIN(
		ctx,
		&pbimage.GetImageFQINRequest{
			Header: header,
			Id:     image.GetId(),
		},
	)
	if err != nil {
		zap.S().Error("CheckImageStatus",
			zap.Error(err),
			zap.Any("image", image),
		)
		return nil, errors.NewRPCErrorf(
			codes.TrainExternalServiceError,
			"image-manager : failed to get image revision: %v",
			err,
		)
	}
	zap.S().Infof("CheckImageStatus image revision: %v", resp.GetFqin())

	return resp, nil
}

/*************************************  runtime 相关接口 **/

// GetRuntime RuntimeManager 获取运行时信息
func GetRuntime(ctx context.Context,
	header *pbcommon.Header,
	quota *pbcommon.ComputingQuotaItem,
	runtimeManagerClient pbruntime.RuntimeServiceClient,
) (*pbruntime.RuntimeDefinition, error) {
	var runTimeName string
	trainConfig := trainutils.GetTrainConfig()
	// 先判断是否是GPU训练
	if quota.GetComputingResourceSpec().GetAcceleratorCount() > 0 {
		if strings.HasPrefix(quota.GetComputingResourceSpec().GetMachineModel(), types.AccelVendorNvidia) {
			// 检查是否是Nvidia GPU
			runTimeName = trainConfig.Runtime.NvidiaGPU
		} else if strings.HasPrefix(quota.GetComputingResourceSpec().GetMachineModel(), types.AccelVendorIluvatar) {
			// 检查是否是Iluvatar GPU
			runTimeName = trainConfig.Runtime.WithTianShuGPU
		}
	} else {
		runTimeName = trainConfig.Runtime.WithoutGPU
	}

	resp, err := runtimeManagerClient.ListRuntimes(
		ctx,
		&pbruntime.ListRuntimesRequest{
			Header: header,
			Name:   runTimeName,
		},
	)
	if err != nil {
		zap.S().Error("GetRuntime",
			zap.Error(err),
			zap.Any("runTimeName", runTimeName),
		)
		return nil, errors.NewRPCErrorf(
			codes.TrainExternalServiceError,
			"runtime-manager : failed to get runtime: %v",
			err,
		)
	}
	if len(resp.GetRuntimes()) == 0 {
		zap.S().Error("GetRuntime",
			zap.Error(err),
			zap.Any("runtimeID", runTimeName),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "runtime-manager : query no runtime: %v", err)
	}
	zap.S().Infof("GetRuntime runtime: %v", resp)

	return resp.GetRuntimes()[0], nil
}

/*************************************  jm 相关接口 **/

// CreateFineTuneJob Job Manager 提交任务
func CreateFineTuneJob(ctx context.Context,
	req *pb.CreateFinetunesTaskRequest,
	trainEntity *entity.TrainDetailEntity,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbjob.CreateJobResponse, error) {
	JobSpec, jobMeta := buildFinetuneJobSpecAndMeta(req, trainEntity)
	resp, err := jobManagerClient.CreateJob(
		ctx,
		&pbjob.CreateJobRequest{
			Header:   req.Header,
			Metadata: jobMeta,
			Spec:     JobSpec,
		},
	)
	if err != nil {
		zap.S().Error("CreateFineTuneJob",
			zap.Error(err),
			zap.Any("train_id", trainEntity.TrainID),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "job-manager : failed to create job: %v", err)
	}
	zap.S().Infof("CreateFineTuneJob job_id: %v", resp.GetId())

	return resp, nil
}

// CreateTrainingJob JobManager 提交任务
func CreateTrainingJob(ctx context.Context,
	req *pb.CreateTrainingsTaskRequest,
	trainEntity *entity.TrainDetailEntity,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbjob.CreateJobResponse, error) {
	JobSpec, jobMeta := buildTrainingJobSpecAndMeta(req, trainEntity)
	resp, err := jobManagerClient.CreateJob(
		ctx,
		&pbjob.CreateJobRequest{
			Header:   req.Header,
			Metadata: jobMeta,
			Spec:     JobSpec,
		},
	)
	if err != nil {
		zap.S().Error("CreateTrainingJob",
			zap.Error(err),
			zap.Any("train_id", trainEntity.TrainID),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "job-manager : failed to create job: %v", err)
	}
	zap.S().Infof("CreateTrainingJob job_id: %v", resp.GetId())

	return resp, nil
}

// StopJobs JobManager 停止任务
func StopJobs(ctx context.Context,
	header *pbcommon.Header,
	idList types.UUIDList,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbcommon.BatchResponse, error) {
	resp, err := jobManagerClient.StopJobs(
		ctx,
		&pbjob.StopJobsRequest{
			Header: header,
			Ids:    idList.StringList(),
		},
	)
	if err != nil {
		zap.S().Error("StopJobs",
			zap.Error(err),
			zap.Any("job_id", idList),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "job-manager : failed to stop job: %v", err)
	}
	zap.S().Infof("StopJobs job_id: %v", idList)

	return resp, nil
}

// ListJobs JobManager 列出任务
func ListJobs(ctx context.Context,
	header *pbcommon.Header,
	paging *pbcommon.PagingRequest,
	idList types.UUIDList,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbjob.ListJobsResponse, error) {
	resp, err := jobManagerClient.ListJobs(
		ctx,
		&pbjob.ListJobsRequest{
			Header: header,
			Paging: paging,
			Filters: &pbjob.JobFilters{
				WorkloadIds: idList.StringList(),
			},
		},
	)
	if err != nil {
		zap.S().Error("ListJobs",
			zap.Error(err),
			zap.Any("job_ids", idList),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "job-manager : failed to list jobs: %v", err)
	}
	zap.S().Infof("ListJobs job_ids: %v", idList)

	return resp, nil
}

// buildTrainingJobSpec 构建任务
func buildTrainingJobSpecAndMeta(req *pb.CreateTrainingsTaskRequest,
	trainEntity *entity.TrainDetailEntity,
) (*pbjob.JobSpec, *pbjob.JobMeta) {
	resourceList := make([]*pbjob.VersionedResource, 0)
	for _, dataset := range req.GetTrainDatasets().GetDatasets() {
		resourceList = append(resourceList, &pbjob.VersionedResource{
			ResourceId:   dataset.GetId(),
			ResourceType: pbjob.VersionedResourceType_DATASET,
			VersionId:    dataset.GetRev(),
		})
	}

	for _, model := range req.GetModel() {
		resourceList = append(resourceList, &pbjob.VersionedResource{
			ResourceId:   model.GetId(),
			ResourceType: pbjob.VersionedResourceType_MODEL,
			VersionId:    model.GetRev(),
		})
	}

	jobMeta := &pbjob.JobMeta{
		Id:             trainEntity.TrainID.String(),
		WorkloadType:   pbcommon.WorkloadType_TRAINING,
		WorkloadId:     trainEntity.TrainID.String(),
		Priority:       req.GetRuntimeConfig().GetPriority(),
		OwnerId:        trainEntity.UserID,
		ProjectId:      trainEntity.ProjectID.String(),
		OrganizationId: trainEntity.OrganizationID.String(),
		QueueId:        req.GetRuntimeConfig().QueueId,
		ResourceRefs:   resourceList,
	}

	resourceGroups := make([]*pbcommon.ComputingQuotaItem, 0, len(req.GetRuntimeConfig().GetResourceGroups()))
	for _, item := range req.GetRuntimeConfig().GetResourceGroups() {
		resourceGroups = append(resourceGroups, item)
	}

	k8sObjects := &pbjob.WrappedK8SObject{
		Type:      transTrainFrameworkToK8sObjectType(req.GetTrainFramework()),
		IsCrucial: true,
		K8SObject: []byte(fmt.Sprintf("%s", trainEntity.TrainResults.Yaml)),
	}

	jobSpec := &pbjob.JobSpec{
		JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
			JobId:      trainEntity.TrainID.String(),
			QueueId:    req.GetRuntimeConfig().QueueId,
			Priority:   req.GetRuntimeConfig().GetPriority(),
			QuotaItems: resourceGroups,
		},
		K8SObjects: []*pbjob.WrappedK8SObject{k8sObjects},
	}

	return jobSpec, jobMeta
}

// buildFinetuneJobSpecAndMeta
func buildFinetuneJobSpecAndMeta(req *pb.CreateFinetunesTaskRequest,
	trainEntity *entity.TrainDetailEntity,
) (*pbjob.JobSpec, *pbjob.JobMeta) {
	resourceList := make([]*pbjob.VersionedResource, 0)
	for _, dataset := range req.GetTrainDatasets().GetDatasets() {
		resourceList = append(resourceList, &pbjob.VersionedResource{
			ResourceId:   dataset.GetId(),
			ResourceType: pbjob.VersionedResourceType_DATASET,
			VersionId:    dataset.GetRev(),
		})
	}

	resourceList = append(resourceList, &pbjob.VersionedResource{
		ResourceId:   req.GetModel().GetId(),
		ResourceType: pbjob.VersionedResourceType_MODEL,
		VersionId:    req.GetModel().GetRev(),
	})

	jobMeta := &pbjob.JobMeta{
		Id:             trainEntity.TrainID.String(),
		WorkloadType:   pbcommon.WorkloadType_TRAINING,
		WorkloadId:     trainEntity.TrainID.String(),
		Priority:       req.GetRuntimeConfig().GetPriority(),
		OwnerId:        trainEntity.UserID,
		ProjectId:      trainEntity.ProjectID.String(),
		OrganizationId: trainEntity.OrganizationID.String(),
		QueueId:        req.GetRuntimeConfig().QueueId,
		ResourceRefs:   resourceList,
	}

	resourceGroups := make([]*pbcommon.ComputingQuotaItem, 0, 1)
	resourceGroups = append(
		resourceGroups,
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)],
	)

	k8sObjects := &pbjob.WrappedK8SObject{
		Type:      transTrainFrameworkToK8sObjectType(trainEntity.TrainFramework),
		IsCrucial: true,
		K8SObject: []byte(fmt.Sprintf("%s", trainEntity.TrainResults.Yaml)),
	}

	jobSpec := &pbjob.JobSpec{
		JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
			JobId:      trainEntity.TrainID.String(),
			QueueId:    req.GetRuntimeConfig().QueueId,
			Priority:   req.GetRuntimeConfig().GetPriority(),
			QuotaItems: resourceGroups,
		},
		K8SObjects: []*pbjob.WrappedK8SObject{k8sObjects},
	}

	return jobSpec, jobMeta
}

// transTrainFrameworkToK8sObjectType 转化训练框架为K8sObjectType
func transTrainFrameworkToK8sObjectType(trainFramework string) pbjob.JobK8SObjectType {
	switch trainFramework {
	case common.TrainFrameworkList[0]:
		return pbjob.JobK8SObjectType_PYTORCH_JOB
	case common.TrainFrameworkList[1]:
		return pbjob.JobK8SObjectType_TF_JOB
	case common.TrainFrameworkList[2]:
		return pbjob.JobK8SObjectType_MPI_JOB
	default:
		return pbjob.JobK8SObjectType_PYTORCH_JOB
	}
}
