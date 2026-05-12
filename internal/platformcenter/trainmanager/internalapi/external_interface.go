// Package internalapi 提供离线任务相关的通用功能
package internalapi

import (
	"context"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	auth "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	project "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbauth "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pbcloudstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/cloudstoragemanager"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbimage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbruntime "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"
	pbserving "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
	pbstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/storagemanager"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

/************************************* 权限相关接口 封装 */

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
		false,
	)
	if err != nil {
		return nil, err
	}

	// 筛选出 Type 为 "project" 的 OrgUnit，并将它们的 ID 组装成 UUID 列表
	projectIDs := types.NewUUIDList(0)
	for _, target := range gotTargets {
		if target != nil && target.Type == types.ProjectLevel {
			projectIDs = append(projectIDs, target.ID)
		}
	}
	zap.S().Debugf("[ProjectManager] fetch permission targets: %v", projectIDs)

	// 管理标识仅与是否查询其他人相关
	// 只要header中有projectID，则只返回该projectID，否则返回全部列表
	if header.GetContext().GetProjectId() != "" {
		projectIDs = []types.UUID{types.MustParseUUID(header.GetContext().GetProjectId())}

		return projectIDs, nil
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
			Type: types.QueueLevel,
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
func GenerateSecret(ctx context.Context,
	trainID string, authClient pbauth.AuthServiceClient,
) (*pbauth.TaskAPIKeyResponse, error) {
	logger := trace.GetLogger(ctx)
	trainConfig := trainutils.GetTrainConfig()
	request := &pbauth.CreateTaskAPIKeyRequest{
		Header:      util.CreateServiceHeader(),
		TaskId:      trainID,
		ValidPeriod: trainConfig.Basic.TrainExpired,
	}

	resp, err := authClient.CreateTaskAPIKey(context.Background(), request)
	if err != nil {
		logger.Error("GenerateSecret",
			zap.Error(err),
			zap.Any("trainID", trainID),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "secret generate error: %v", err)
	}
	return resp, nil
}

// CheckManagementPermissions IAM 检查用户是否具备某个权限
// 删除/取消使用
func CheckManagementPermissions(db *gorm.DB,
	header *pbcommon.Header,
	userAuthCode api.PlatformPermission,
	otherPermission *auth.VerifyPermissionItem,
	needFrozenState bool,
) (bool, error) {
	permissionList := []auth.VerifyPermissionItem{
		{
			OrgUnit: project.OrgUnit{
				Type: types.ProjectLevel,
				ID:   types.MustParseUUID(header.GetContext().GetProjectId()),
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[userAuthCode],
			},
		},
	}
	if otherPermission != nil {
		permissionList = append(permissionList, *otherPermission)
	}

	// 最后一个参数为 关注当前项目是否冻结
	pass, lacks, err := auth.VerifyPermissions(
		db,
		header.GetUser().GetId(),
		permissionList,
		header.GetContext().GetInManagementMode(),
		needFrozenState,
	)

	zap.S().Info("CheckManagementPermissions",
		zap.Any("permissionList", permissionList),
		zap.Any("pass", pass),
		zap.Any("lacks", lacks),
		zap.Any("err", err),
	)
	return pass, err
}

// CheckQueuePermission IAM 检查用户是否具备queue权限
func CheckQueuePermission(queueID types.UUID, priority string) auth.VerifyPermissionItem {
	var queueAuthCode api.PlatformPermission
	if priority == types.High {
		queueAuthCode = api.PermissionUseQueueHighPriorityQuota
	} else {
		queueAuthCode = api.PermissionUseQueueQuota
	}
	return auth.VerifyPermissionItem{
		OrgUnit: project.OrgUnit{
			Type: types.QueueLevel,
			ID:   queueID,
		},
		PermissionIDs: []int64{
			api.PermissionIDMap[queueAuthCode],
		},
	}
}

/*************************************  配额相关接口 **/

// PreCheckQuota Quota Manager 预检查资源配额
func PreCheckQuota(ctx context.Context,
	header *pbcommon.Header, queueID, priority string,
	quotaList []*pbcommon.ComputingQuotaItem,
	quotaClient pbqm.QuotaManagerServiceClient,
) (*pbqm.PrecheckResponse, error) {
	JobQuotaDetail := &pbcommon.JobQuotaRequestDetail{
		QueueId:    queueID,
		Priority:   priority,
		QuotaItems: quotaList,
	}

	resp, err := quotaClient.PreCheckJobQuota(
		ctx,
		&pbqm.PreCheckQuotaRequest{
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

// GetPhysicalMachineModel 获取加速卡资源元信息
func GetPhysicalMachineModel(
	ctx context.Context,
	machineModel string,
	quotaClient pbquota.QuotaManagerServiceClient,
) (*pbquota.PhysicalMachineModel, error) {
	// 调用ListPhysicalMachineModel获取物理机器型号信息
	header := util.CreateServiceHeader()
	req := &pbquota.ListPhysicalMachineModelRequest{
		Header:       header,
		MachineModel: machineModel,
		Paging: &pbcommon.PagingRequest{
			Page:     0,
			PageSize: 1, // cache大小
		},
	}

	logger := trace.GetLogger(ctx)
	logger.Debugw("[QuotaManager] list physical machine model", "machineModel", machineModel)
	resp, err := quotaClient.ListPhysicalMachineModel(ctx, req)
	if err != nil {
		logger.Errorw("[QuotaManager] failed to list physical machine model", "error", err)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError,
			"quota GetPhysicalMachineModel error: %v", err)
	}

	if len(resp.Items) == 0 {
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "no physical machine model found")
	}

	return resp.Items[0], nil
}

/*************************************  资产类：model/dataset/镜像 相关接口 **/

// CheckModelStatus ModelRepo 获取模型和版本信息
func CheckModelStatus(
	ctx context.Context,
	header *pbcommon.Header,
	models []*pbcommon.ResourceIdentifier,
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
	// 处理“/”
	for _, model := range revisionResp.GetRevisionInfos() {
		sourceName := model.GetSourceName()
		if strings.Contains(sourceName, "/") {
			parts := strings.Split(sourceName, "/")
			sourceName = parts[len(parts)-1]
			model.SourceName = sourceName
		}
	}

	return revisionResp, nil
}

// GetModelDetail ModelRepo 获取模型和版本信息
func GetModelDetail(
	ctx context.Context,
	header *pbcommon.Header,
	model *pbcommon.ResourceIdentifier,
	modelClient pbmodel.ModelServiceClient,
) (*pbmodel.GetModelResponse, error) {
	resp, err := modelClient.GetModel(
		ctx,
		&pbmodel.GetModelRequest{
			Header:           header,
			ModelId:          model.GetId(),
			IncludeRevisions: false,
		},
	)
	if err != nil {
		zap.S().Error("GetModelDetail",
			zap.Error(err),
			zap.Any("model", model),
		)
		return nil, errors.NewRPCErrorf(
			codes.TrainExternalServiceError,
			"model-manager : failed to get model revision: %v",
			err,
		)
	}
	zap.S().Infof("GetModelDetail model : %v", resp.GetModel())

	return resp, nil
}

// CheckDatasetStatus DatasetRepo 获取数据集和版本信息
func CheckDatasetStatus(ctx context.Context,
	header *pbcommon.Header,
	datasets []*pbcommon.ResourceIdentifier,
	datasetClient pbdataset.DatasetManagerServiceClient,
) (*pbdataset.BatchGetVersionsResponse, error) {
	IDList := make([]string, len(datasets))
	for i, dataset := range datasets {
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
	image *pbcommon.ResourceIdentifier,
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
	zap.S().Infof("CheckImageStatus image revision: %v", resp)

	return resp, nil
}

/*************************************  runtime 相关接口 **/

// getRuntimeName 根据作业类型、配额和供应商确定运行时名称
func getRuntimeName(jobType string, quota *pbcommon.ComputingQuotaItem, vendor string) string {
	trainConfig := trainutils.GetTrainConfig()

	// 如果是批量推理任务
	if jobType == string(types.WorkloadTypeBatchInfer) {
		return trainConfig.Runtime.InferOffline
	}

	// 对于非批量推理任务，根据计算资源配置选择运行时
	return getRuntimeNameByComputeResource(quota, vendor, trainConfig)
}

// getRuntimeNameByComputeResource 根据计算资源配置选择合适的运行时
func getRuntimeNameByComputeResource(quota *pbcommon.ComputingQuotaItem,
	vendor string, trainConfig *config.TrainConfig,
) string {
	// 判断是否是GPU训练
	if quota.GetComputingResourceSpec().GetAcceleratorCount() <= 0 {
		return trainConfig.Runtime.WithoutGPU
	}

	// GPU训练情况下，根据厂商选择对应的运行时
	if strings.HasPrefix(vendor, types.AccelVendorNvidia) {
		return trainConfig.Runtime.NvidiaGPU
	} else if strings.HasPrefix(vendor, types.AccelVendorIluvatar) {
		return trainConfig.Runtime.WithTianShuGPU
	}

	// 默认情况使用无GPU运行时
	return trainConfig.Runtime.WithoutGPU
}

// GetRuntime RuntimeManager 获取运行时信息
func GetRuntime(ctx context.Context,
	header *pbcommon.Header,
	quota *pbcommon.ComputingQuotaItem,
	vendor, jobType string,
	runtimeManagerClient pbruntime.RuntimeServiceClient,
) (*pbruntime.RuntimeDefinition, error) {
	runTimeName := getRuntimeName(jobType, quota, vendor)
	zap.S().Infof("GetRuntime runtime: %s", runTimeName)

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
	zap.S().Infof("GetRuntime runtime: %+v", resp)

	return resp.GetRuntimes()[0], nil
}

/************************************* JobManager 接口 */

// ListJobsFromJobManager 调用jobManager获取任务列表
func ListJobsFromJobManager(ctx context.Context,
	jobIDs []types.UUID,
	jmClient pbjob.JobManagerServiceClient,
) (*pbjob.ListJobsResponse, error) {
	// 构造请求头
	// todo 附带token
	header := &pbcommon.Header{
		Token: env.GetServiceTokenWithPrefix(),
		Context: &pbcommon.Context{
			InManagementMode: true,
		},
	}
	paging := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: util.SafeIntToInt32(len(jobIDs)),
	}

	// 调用jobManager的ListJobs接口
	resp, err := ListJobs(ctx, header, paging, jobIDs, jmClient)
	if err != nil {
		zap.S().Errorf("Failed to list jobs from jobmanager: %v", err)
		return nil, err
	}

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

// DeleteJobs JobManager 删除任务
func DeleteJobs(ctx context.Context,
	header *pbcommon.Header,
	idList types.UUIDList,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbcommon.BatchResponse, error) {
	resp, err := jobManagerClient.DeleteJobs(
		ctx,
		&pbjob.DeleteJobsRequest{
			Header:      header,
			WorkloadIds: idList.StringList(),
			Forced:      true,
		},
	)
	if err != nil {
		zap.S().Error("DeleteJobs",
			zap.Error(err),
			zap.Any("job_id", idList),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "job-manager : failed to delete job: %v", err)
	}
	zap.S().Infof("DeleteJobs job_id: %v", idList)

	return resp, nil
}

// CheckAllowOperate 确认是否允许操作
func CheckAllowOperate(params *api.CheckAuthParams) bool {
	// 以header为准 不过多扩散权限
	if params.Header.GetContext().GetProjectId() != params.ProjectID.String() {
		return false
	}
	// 管理员视角/自己视角
	if params.Header.GetContext().GetInManagementMode() || params.Header.User.GetId() == params.UserID {
		return true
	}

	return false
}

/************************************* gRPC客户端初始化相关接口 */

// GRPCClients 统一的gRPC客户端集合
type GRPCClients struct {
	DatasetClient      pbdataset.DatasetManagerServiceClient
	ImageClient        pbimage.ImageServiceClient
	ModelClient        pbmodel.ModelServiceClient
	RuntimeClient      pbruntime.RuntimeServiceClient
	JobManagerClient   pbjob.JobManagerServiceClient
	QuotaClient        pbquota.QuotaManagerServiceClient
	AuthClient         pbauth.AuthServiceClient
	CloudStorageClient pbcloudstorage.CloudStorageServiceClient
	QmClient           pbqm.QuotaManagerServiceClient
	ServingClient      pbserving.OnlineInferenceServiceClient
	StorageClient      pbstorage.StorageManagerServiceClient
}

// InitGRPCClients 初始化所有gRPC客户端（公共函数）
// 参数:
//   - qmEndpoint: Quota Manager服务的endpoint
//   - commonConn: 通用gRPC连接，用于连接大部分服务
//
// 返回:
//   - *GRPCClients: 包含所有初始化好的gRPC客户端
//   - error: 初始化失败时返回错误
func InitGRPCClients(
	qmEndpoint string,
	commonConn *grpc.ClientConn,
	inferConn *grpc.ClientConn,
) (*GRPCClients, error) {
	// 检查通用连接是否有效
	if commonConn == nil {
		zap.S().Errorf("all external service connect err: %v", commonConn)
		return nil, errors.NewRPCErrorf(codes.CreateServiceError, "common service connection is nil")
	}

	clients := &GRPCClients{
		DatasetClient:      pbdataset.NewDatasetManagerServiceClient(commonConn),
		ImageClient:        pbimage.NewImageServiceClient(commonConn),
		ModelClient:        pbmodel.NewModelServiceClient(commonConn),
		RuntimeClient:      pbruntime.NewRuntimeServiceClient(commonConn),
		JobManagerClient:   pbjob.NewJobManagerServiceClient(commonConn),
		AuthClient:         pbauth.NewAuthServiceClient(commonConn),
		CloudStorageClient: pbcloudstorage.NewCloudStorageServiceClient(commonConn),
		ServingClient:      pbserving.NewOnlineInferenceServiceClient(inferConn),
		QuotaClient:        pbquota.NewQuotaManagerServiceClient(commonConn),
	}

	// 初始化quota manager gRPC客户端（独立连接）
	quotaConn, err := grpc.NewClient(
		qmEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		zap.S().Errorf("quota service connect err: %v, endPoint: %v", err, qmEndpoint)
		return nil, errors.NewRPCErrorf(codes.CreateServiceError, "quota service connection failed")
	}
	clients.QmClient = pbqm.NewQuotaManagerServiceClient(quotaConn)
	clients.StorageClient = pbstorage.NewStorageManagerServiceClient(quotaConn)

	return clients, nil
}
