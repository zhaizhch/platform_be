package client

import (
	"context"
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// FakeExternalClient 用于测试的 Fake 外部服务客户端
//
// 该结构体实现了 ExternalClient 接口，提供可控制的测试行为。
// 可以通过配置不同的字段来模拟各种场景，包括成功、失败、特定错误等。
type FakeExternalClient struct {
	// 权限检查相关配置
	CheckAuthError  error // CheckAuth 返回的错误
	CheckAuthResult bool  // CheckAuth 的权限检查结果

	// 发布权限检查相关配置
	CheckPublishAuthError error // CheckPublishAuth 返回的错误

	// 平台权限检查相关配置
	CheckPlatformAuthError error // CheckPlatformAuth 返回的错误

	// 组织树获取相关配置
	UserTreeOrgs  map[types.UUID]string // 用户模式下的组织映射
	UserTreeProjs map[types.UUID]string // 用户模式下的项目映射
	UserTreeError error                 // GetOrgUnitUserTree 返回的错误
	MgmtTreeOrgs  map[types.UUID]string // 管理模式下的组织映射
	MgmtTreeProjs map[types.UUID]string // 管理模式下的项目映射
	MgmtTreeError error                 // GetOrgUnitMgmtTree 返回的错误

	// Job & Quota Manager 相关配置
	PreCheckQuotaResult bool        // PreCheckQuota 返回的错误
	PreCheckQuotaError  error       // PreCheckQuota 返回的错误
	SubmitJobResult     *types.UUID // SubmitJob 返回的任务ID
	SubmitJobError      error       // SubmitJob 返回的错误
	ScaleJobError       error       // ScaleJob 返回的错误
	GetJobResult        *pb.Job     // GetJob 返回的任务详情
	GetJobError         error       // GetJob 返回的错误
	ListJobsResult      []*pb.Job   // ListJobs 返回的任务列表
	ListJobsNextPage    int32       // ListJobs 返回的下一页页码
	ListJobsError       error       // ListJobs 返回的错误

	// ModelRepo 相关配置
	ModelInfo     *api.ModelInfo // GetModelAndRevision 返回的模型信息
	GetModelError error          // GetModelAndRevision 返回的错误

	// ImageManager 相关配置
	GetImageFQINResult string // GetImageFQIN 返回的 FQIN
	GetImageFQINError  error  // GetImageFQIN 返回的错误

	// DatasetManager 相关配置
	PrecheckDatasetVersionsError error // PrecheckDatasetVersions 返回的错误

	// CheckQueueWithParentID 相关配置
	CheckQueueWithParentIDResult string // CheckQueueWithParentID 返回的队列名称
	CheckQueueWithParentIDError  error  // CheckQueueWithParentID 返回的错误

	// StopJobs 相关配置
	StopJobsError error // StopJobs 返回的错误

	// GetNamesByUserIDs 相关配置
	GetNamesByUserIDsResult map[int64]string // GetNamesByUserIDs 返回的结果
	GetNamesByUserIDsError  error            // GetNamesByUserIDs 返回的错误

	// 调用追踪（用于验证调用是否正确）
	CheckAuthCalls                  []CheckAuthCall                  // CheckAuth 的调用记录
	CheckPublishAuthCalls           []CheckPublishAuthCall           // CheckPublishAuth 的调用记录
	CheckPlatformAuthCalls          []CheckPlatformAuthCall          // CheckPlatformAuth 的调用记录
	UserTreeCalls                   []UserTreeCall                   // GetOrgUnitUserTree 的调用记录
	PreCheckQuotaCalls              []PreCheckQuotaCall              // PreCheckQuota 的调用记录
	SubmitJobCalls                  []SubmitJobCall                  // SubmitJob 的调用记录
	GetJobCalls                     []GetJobCall                     // GetJob 的调用记录
	StopJobCalls                    []StopJobCall                    // StopJob 的调用记录
	GetModelCalls                   []GetModelCall                   // GetModelAndRevision 的调用记录
	GetImageFQINCalls               []GetImageFQINCall               // GetImageFQIN 的调用记录
	BatchGetModelUnitCalls          []BatchGetModelUnitCall          // BatchGetModelUnitWithIDs 的调用记录
	GetAcceleratorResourceMetaCalls []GetAcceleratorResourceMetaCall // GetAcceleratorResourceMeta 的调用记录
	CheckQueueWithParentIDCalls     []CheckQueueWithParentIDCall     // CheckQueueWithParentID 的调用记录
	StopJobsCalls                   []StopJobsCall                   // StopJobs 的调用记录
	DeleteJobsCalls                 []DeleteJobsCall                 // DeleteJobs 的调用记录
	GetNamesByUserIDsCalls          []GetNamesByUserIDsCall          // GetNamesByUserIDs 的调用记录
	ListJobsCalls                   []ListJobsCall                   // ListJobs 的调用记录
	PrecheckDatasetVersionsCalls    []PrecheckDatasetVersionsCall    // PrecheckDatasetVersions 调用记录
}

// PrecheckDatasetVersionsCall 调用记录
type PrecheckDatasetVersionsCall struct {
	Header *common.Header
	Refs   []api.DatasetVersionRef
}

// CheckAuthCall 调用记录结构体定义
type CheckAuthCall struct {
	Header  *common.Header
	Action  string
	QueueID *types.UUID
}

// UserTreeCall 调用记录结构体定义
type UserTreeCall struct {
	Header *common.Header
}

// MgmtTreeCall 调用记录结构体定义
type MgmtTreeCall struct {
	Header *common.Header
}

// PreCheckQuotaCall 调用记录结构体定义
type PreCheckQuotaCall struct {
	Header        *common.Header
	Demand        *api.ServingResourceDemand
	InstanceCount int32
}

// SubmitJobCall 调用记录结构体定义
type SubmitJobCall struct {
	Header *common.Header
	JobReq *SubmitJobRequest
}

// GetJobCall 调用记录结构体定义
type GetJobCall struct {
	Header *common.Header
	JobID  *types.UUID
}

// StopJobCall 调用记录结构体定义
type StopJobCall struct {
	Header *common.Header
	JobID  *types.UUID
	TaskID *types.UUID
}

// GetModelCall 调用记录结构体定义
type GetModelCall struct {
	Header   *common.Header
	Model    *types.UUID
	Revision *types.UUID
}

// GetImageFQINCall 调用记录结构体定义
type GetImageFQINCall struct {
	Header  *common.Header
	ImageID types.UUID
}

// BatchGetModelUnitCall 调用记录结构体定义
type BatchGetModelUnitCall struct {
	Header *common.Header
	Units  []*commonapi.ModelUnit
}

// CheckPublishAuthCall 调用记录结构体定义
type CheckPublishAuthCall struct {
	Header *common.Header
	Action string
	Params *api.ServingTaskPublishParams
}

// CheckPlatformAuthCall 调用记录结构体定义
type CheckPlatformAuthCall struct {
	Header *common.Header
	Action string
}

// GetAcceleratorResourceMetaCall 调用记录结构体定义
type GetAcceleratorResourceMetaCall struct {
	Header       *common.Header
	MachineModel string
}

// CheckQueueWithParentIDCall 调用记录结构体定义
type CheckQueueWithParentIDCall struct {
	Header    *common.Header
	ProjectID types.UUID
	QueueID   types.UUID
}

// StopJobsCall 调用记录结构体定义
type StopJobsCall struct {
	Header *common.Header
	JobReq *pb.StopJobsRequest
}

// DeleteJobsCall 调用记录结构体定义
type DeleteJobsCall struct {
	Header      *common.Header
	WorkloadIDs []types.UUID
	Forced      bool
}

// GetNamesByUserIDsCall 调用记录结构体定义
type GetNamesByUserIDsCall struct {
	UserIDs []int64
}

// ListJobsCall 调用记录结构体定义
type ListJobsCall struct {
	Header   *common.Header
	PageSize int32
	Page     int32
}

// NewFakeExternalClient 创建新的 Fake 外部服务客户端实例
//
// 返回一个用于测试的 Fake 客户端，可以通过配置其字段来控制各种测试场景。
//
// 返回值：
// - *FakeExternalClient：Fake 客户端实例
func NewFakeExternalClient() *FakeExternalClient {
	return &FakeExternalClient{
		// 初始化默认的成功值
		CheckAuthResult:     true,
		PreCheckQuotaResult: true, // 与 preCheckRuntime / validateAndCompleteApp 中配额预检通过一致
		UserTreeOrgs:        make(map[types.UUID]string),
		UserTreeProjs:       make(map[types.UUID]string),
		MgmtTreeOrgs:        make(map[types.UUID]string),
		MgmtTreeProjs:       make(map[types.UUID]string),
		SubmitJobResult:     &types.UUID{},
		ModelInfo: &api.ModelInfo{
			ID:       types.NewUUID(),
			Revision: types.NewUUID(),
			Attributes: map[string]string{
				"max_context_length":       "8192",
				"model_family":             "Qwen",
				"support_thinking":         "true",
				"fake-model-attribute-key": "fake-model-attribute-value",
				"storage_path":             "hostpath:///aipilot/fake-hostpath",
			},
			Type:       "LLM",
			ServedName: "Qwen3-32B",
		},
		GetNamesByUserIDsResult: make(map[int64]string), // 初始化GetNamesByUserIDsResult

		// 初始化调用记录切片
		CheckAuthCalls:                  make([]CheckAuthCall, 0),
		CheckPublishAuthCalls:           make([]CheckPublishAuthCall, 0),
		CheckPlatformAuthCalls:          make([]CheckPlatformAuthCall, 0),
		UserTreeCalls:                   make([]UserTreeCall, 0),
		PreCheckQuotaCalls:              make([]PreCheckQuotaCall, 0),
		SubmitJobCalls:                  make([]SubmitJobCall, 0),
		GetJobCalls:                     make([]GetJobCall, 0),
		StopJobCalls:                    make([]StopJobCall, 0),
		GetModelCalls:                   make([]GetModelCall, 0),
		GetImageFQINCalls:               make([]GetImageFQINCall, 0),
		BatchGetModelUnitCalls:          make([]BatchGetModelUnitCall, 0),
		GetAcceleratorResourceMetaCalls: make([]GetAcceleratorResourceMetaCall, 0),
		CheckQueueWithParentIDCalls:     make([]CheckQueueWithParentIDCall, 0),
		StopJobsCalls:                   make([]StopJobsCall, 0),
		GetNamesByUserIDsCalls:          make([]GetNamesByUserIDsCall, 0),
		PrecheckDatasetVersionsCalls:    make([]PrecheckDatasetVersionsCall, 0),
	}
}

// ===========================================
// IAM 客户端接口实现
// ===========================================

// CheckAuth 检查用户权限（Fake 实现）
func (f *FakeExternalClient) CheckAuth(
	_ context.Context,
	h *common.Header,
	action string,
	queueID *types.UUID,
) error {
	// 记录调用
	f.CheckAuthCalls = append(f.CheckAuthCalls, CheckAuthCall{
		Header:  h,
		Action:  action,
		QueueID: queueID,
	})

	// 返回配置的错误或根据权限检查结果返回
	if f.CheckAuthError != nil {
		return f.CheckAuthError
	}

	if !f.CheckAuthResult {
		return fmt.Errorf("permission denied for action: %s", action)
	}

	return nil
}

// GetImageFQIN resolves image id to fqin (Fake implementation).
func (f *FakeExternalClient) GetImageFQIN(
	_ context.Context,
	h *common.Header,
	imageID types.UUID,
) (string, error) {
	f.GetImageFQINCalls = append(f.GetImageFQINCalls, GetImageFQINCall{
		Header:  h,
		ImageID: imageID,
	})
	if f.GetImageFQINError != nil {
		return "", f.GetImageFQINError
	}
	return f.GetImageFQINResult, nil
}

// CheckPublishAuth 检查用户发布权限（Fake 实现）
func (f *FakeExternalClient) CheckPublishAuth(
	_ context.Context,
	h *common.Header,
	action string,
	params *api.ServingTaskPublishParams,
) error {
	// 记录调用
	f.CheckPublishAuthCalls = append(f.CheckPublishAuthCalls, CheckPublishAuthCall{
		Header: h,
		Action: action,
		Params: params,
	})

	// 返回配置的错误
	if f.CheckPublishAuthError != nil {
		return f.CheckPublishAuthError
	}

	return nil
}

// CheckPlatformAuth 检查用户平台权限（Fake 实现）
func (f *FakeExternalClient) CheckPlatformAuth(
	_ context.Context,
	h *common.Header,
	action string,
) error {
	// 记录调用
	f.CheckPlatformAuthCalls = append(f.CheckPlatformAuthCalls, CheckPlatformAuthCall{
		Header: h,
		Action: action,
	})

	// 返回配置的错误
	if f.CheckPlatformAuthError != nil {
		return f.CheckPlatformAuthError
	}

	return nil
}

// GetOrgUnitUserTree 获取用户模式下的组织单元树（Fake 实现）
func (f *FakeExternalClient) GetOrgUnitUserTree(
	_ context.Context,
	h *common.Header,
	_ types.OwnerType,
) (orgs, projs map[types.UUID]string, err error) {
	// 记录调用
	f.UserTreeCalls = append(f.UserTreeCalls, UserTreeCall{Header: h})

	if f.UserTreeError != nil {
		return nil, nil, f.UserTreeError
	}

	return f.UserTreeOrgs, f.UserTreeProjs, nil
}

// CheckQueueWithParentID 检查队列是否属于指定项目（Fake 实现）
func (f *FakeExternalClient) CheckQueueWithParentID(
	_ context.Context,
	h *common.Header,
	projectID types.UUID,
	queueID types.UUID,
) (string, error) {
	// 记录调用
	f.CheckQueueWithParentIDCalls = append(f.CheckQueueWithParentIDCalls, CheckQueueWithParentIDCall{
		Header:    h,
		ProjectID: projectID,
		QueueID:   queueID,
	})

	// 返回配置的错误或结果
	if f.CheckQueueWithParentIDError != nil {
		return "", f.CheckQueueWithParentIDError
	}

	return f.CheckQueueWithParentIDResult, nil
}

// ===========================================
// JobManager 客户端接口实现
// ===========================================

// PreCheckQuota 预检查资源配额（Fake 实现）
func (f *FakeExternalClient) PreCheckQuota(
	_ context.Context,
	h *common.Header,
	demand *api.ServingResourceDemand,
	instanceCount int32,
) (bool, error) {
	// 记录调用
	f.PreCheckQuotaCalls = append(f.PreCheckQuotaCalls, PreCheckQuotaCall{
		Header:        h,
		Demand:        demand,
		InstanceCount: instanceCount,
	})

	return f.PreCheckQuotaResult, f.PreCheckQuotaError
}

// GetAcceleratorResourceMeta 获取加速卡资源元信息（Fake 实现）
func (f *FakeExternalClient) GetAcceleratorResourceMeta(
	_ context.Context,
	h *common.Header,
	machineModel string,
) (map[string]*types.AcceleratorResourceMeta, error) {
	// 记录调用
	f.GetAcceleratorResourceMetaCalls = append(f.GetAcceleratorResourceMetaCalls, GetAcceleratorResourceMetaCall{
		Header:       h,
		MachineModel: machineModel,
	})
	meta := &types.AcceleratorResourceMeta{
		AcceleratorVendor:       "nvidia",
		AcceleratorModel:        "H100",
		AcceleratorResourceName: "nvidia.com/gpu",
		RDMASharedCount:         1,
	}
	return map[string]*types.AcceleratorResourceMeta{
		// 和localfvt中配置的资源模型一致
		"H100-80G-8X-XXX": meta,
	}, nil
}

// SubmitJob 提交任务（Fake 实现）
func (f *FakeExternalClient) SubmitJob(
	_ context.Context,
	h *common.Header,
	jobReq *SubmitJobRequest,
) (*types.UUID, error) {
	// 记录调用
	f.SubmitJobCalls = append(f.SubmitJobCalls, SubmitJobCall{
		Header: h,
		JobReq: jobReq,
	})

	if f.SubmitJobError != nil {
		return nil, f.SubmitJobError
	}

	return f.SubmitJobResult, nil
}

// GetJob 获取任务详情（Fake 实现）
func (f *FakeExternalClient) GetJob(
	_ context.Context,
	h *common.Header,
	jobID *types.UUID,
) (*pb.Job, error) {
	// 记录调用
	f.GetJobCalls = append(f.GetJobCalls, GetJobCall{
		Header: h,
		JobID:  jobID,
	})

	if f.GetJobError != nil {
		return nil, f.GetJobError
	}

	return f.GetJobResult, nil
}

// StopJob 停止任务（Fake 实现）
func (f *FakeExternalClient) StopJob(
	_ context.Context,
	h *common.Header,
	jobID *types.UUID,
	taskID *types.UUID,
) error {
	// 记录调用
	f.StopJobCalls = append(f.StopJobCalls, StopJobCall{
		Header: h,
		JobID:  jobID,
		TaskID: taskID,
	})

	return nil
}

// DeleteJobs 删除任务（Fake 实现）
func (f *FakeExternalClient) DeleteJobs(
	_ context.Context,
	h *common.Header,
	workloadIDs []types.UUID,
	forced bool,
) (*common.BatchResponse, error) {
	// 记录调用
	f.DeleteJobsCalls = append(f.DeleteJobsCalls, DeleteJobsCall{
		Header:      h,
		WorkloadIDs: workloadIDs,
		Forced:      forced,
	})

	return &common.BatchResponse{}, nil
}

// ListJobs 查询任务列表（Fake 实现）
func (f *FakeExternalClient) ListJobs(
	_ context.Context,
	h *common.Header,
	pageSize int32,
	page int32,
) ([]*pb.Job, int64, error) {
	// 记录调用
	f.ListJobsCalls = append(f.ListJobsCalls, ListJobsCall{
		Header:   h,
		PageSize: pageSize,
		Page:     page,
	})

	if f.ListJobsError != nil {
		return nil, 0, f.ListJobsError
	}

	// 模拟分页逻辑：如果设置了分页结果，则根据page返回相应页的数据
	if len(f.ListJobsResult) > 0 {
		jobs, _, _ := f.simulatePagination(pageSize, page)
		var total int64
		if page <= 1 {
			total = int64(len(f.ListJobsResult)) // 模拟总数
		}
		return jobs, total, nil
	}

	var total int64
	if page <= 1 {
		total = int64(len(f.ListJobsResult)) // 模拟总数
	}
	return f.ListJobsResult, total, nil
}

// simulatePagination 模拟分页逻辑
//
//nolint:unparam // fake func
func (f *FakeExternalClient) simulatePagination(pageSize int32, page int32) ([]*pb.Job, int32, error) {
	// 处理页码：0表示第一页，转换为1
	currentPage := page
	if currentPage <= 0 {
		currentPage = 1
	}

	// 计算分页
	startIndex := (currentPage - 1) * pageSize
	endIndex := startIndex + pageSize

	if int(startIndex) >= len(f.ListJobsResult) {
		// 超出范围，返回空结果
		return []*pb.Job{}, 0, nil
	}

	if int(endIndex) > len(f.ListJobsResult) {
		endIndex = int32(len(f.ListJobsResult))
	}

	pageJobs := f.ListJobsResult[startIndex:endIndex]

	// 生成下一页页码
	nextPage := int32(0)
	if int(endIndex) < len(f.ListJobsResult) {
		nextPage = currentPage + 1
	}

	return pageJobs, nextPage, nil
}

// StopJobs 停止任务（Fake 实现）
func (f *FakeExternalClient) StopJobs(
	_ context.Context,
	h *common.Header,
	jobReq *pb.StopJobsRequest,
) (*common.BatchResponse, error) {
	// 记录调用
	f.StopJobsCalls = append(f.StopJobsCalls, StopJobsCall{
		Header: h,
		JobReq: jobReq,
	})

	// 返回配置的错误
	if f.StopJobsError != nil {
		return nil, f.StopJobsError
	}

	return &common.BatchResponse{
		SucceededIds: jobReq.Ids,
	}, nil
}

// ScaleJob 扩缩容任务（Fake 实现）
func (f *FakeExternalClient) ScaleJob(
	_ context.Context,
	h *common.Header,
	jobReq *SubmitJobRequest,
) error {
	// 记录调用
	f.SubmitJobCalls = append(f.SubmitJobCalls, SubmitJobCall{
		Header: h,
		JobReq: jobReq,
	})

	return f.ScaleJobError
}

// ===========================================
// ModelRepo / DatasetManager 客户端接口实现
// ===========================================

// PrecheckDatasetVersions 预检数据集版本（Fake 实现）：记录调用并可注入错误。
func (f *FakeExternalClient) PrecheckDatasetVersions(
	_ context.Context,
	h *common.Header,
	refs []api.DatasetVersionRef,
) error {
	f.PrecheckDatasetVersionsCalls = append(f.PrecheckDatasetVersionsCalls, PrecheckDatasetVersionsCall{
		Header: h,
		Refs:   refs,
	})
	return f.PrecheckDatasetVersionsError
}

// GetModelAndRevision 获取模型和版本信息（Fake 实现）
func (f *FakeExternalClient) GetModelAndRevision(
	ctx context.Context,
	h *common.Header,
	model, revision *types.UUID,
) (*api.ModelInfo, error) {
	_ = ctx
	// 记录调用
	f.GetModelCalls = append(f.GetModelCalls, GetModelCall{
		Header:   h,
		Model:    model,
		Revision: revision,
	})

	if f.GetModelError != nil {
		return nil, f.GetModelError
	}

	return f.ModelInfo, nil
}

// BatchGetModelUnitWithIDs 批量获取模型单元信息（Fake 实现）
func (f *FakeExternalClient) BatchGetModelUnitWithIDs(
	ctx context.Context,
	units []*commonapi.ModelUnit,
) (map[string]*commonapi.ModelUnitInfo, error) {
	_ = ctx
	// 记录调用
	f.BatchGetModelUnitCalls = append(f.BatchGetModelUnitCalls, BatchGetModelUnitCall{
		Header: util.CreateServiceHeader(),
		Units:  units,
	})

	result := make(map[string]*commonapi.ModelUnitInfo, len(units))
	for _, unit := range units {
		result[unit.ID.String()] = &commonapi.ModelUnitInfo{
			Type: unit.Type,
			ID:   unit.ID,
			Name: fmt.Sprintf("%s-%s", unit.Type, unit.ID.String()),
		}
	}

	return result, nil
}

// GetNamesByUserIDs 获取用户ID列表对应的用户名称列表（Fake 实现）
func (f *FakeExternalClient) GetNamesByUserIDs(
	_ context.Context,
	userIDs []int64,
) (map[int64]string, error) {
	// 记录调用
	f.GetNamesByUserIDsCalls = append(f.GetNamesByUserIDsCalls, GetNamesByUserIDsCall{
		UserIDs: userIDs,
	})

	// 返回配置的错误或结果
	if f.GetNamesByUserIDsError != nil {
		return nil, f.GetNamesByUserIDsError
	}

	// 如果配置了返回结果，则返回配置的结果
	if f.GetNamesByUserIDsResult != nil {
		return f.GetNamesByUserIDsResult, nil
	}

	// 默认返回一些测试数据
	result := make(map[int64]string)
	for _, id := range userIDs {
		result[id] = fmt.Sprintf("user_%d", id)
	}
	return result, nil
}

// ===========================================
// 测试辅助方法
// ===========================================

// Reset 重置所有调用记录和配置
//
// 用于在测试之间清理状态，确保测试的独立性。
func (f *FakeExternalClient) Reset() {
	// 重置错误配置
	f.CheckAuthError = nil
	f.CheckAuthResult = true
	f.CheckPublishAuthError = nil
	f.CheckPlatformAuthError = nil
	f.UserTreeError = nil
	f.PreCheckQuotaError = nil
	f.SubmitJobError = nil
	f.GetModelError = nil
	f.PrecheckDatasetVersionsError = nil
	f.CheckQueueWithParentIDError = nil
	f.StopJobsError = nil
	f.GetNamesByUserIDsError = nil

	// 重置结果配置
	f.GetNamesByUserIDsResult = make(map[int64]string) // 重置GetNamesByUserIDsResult

	// 清空调用记录
	f.CheckAuthCalls = f.CheckAuthCalls[:0]
	f.CheckPublishAuthCalls = f.CheckPublishAuthCalls[:0]
	f.CheckPlatformAuthCalls = f.CheckPlatformAuthCalls[:0]
	f.UserTreeCalls = f.UserTreeCalls[:0]
	f.PreCheckQuotaCalls = f.PreCheckQuotaCalls[:0]
	f.SubmitJobCalls = f.SubmitJobCalls[:0]
	f.StopJobCalls = f.StopJobCalls[:0]
	f.GetModelCalls = f.GetModelCalls[:0]
	f.PrecheckDatasetVersionsCalls = f.PrecheckDatasetVersionsCalls[:0]
	f.BatchGetModelUnitCalls = f.BatchGetModelUnitCalls[:0]
	f.GetAcceleratorResourceMetaCalls = f.GetAcceleratorResourceMetaCalls[:0]
	f.CheckQueueWithParentIDCalls = f.CheckQueueWithParentIDCalls[:0]
	f.StopJobsCalls = f.StopJobsCalls[:0]
	f.GetNamesByUserIDsCalls = f.GetNamesByUserIDsCalls[:0]
}

// GetCallCount 获取指定方法的调用次数
//
// 用于在测试中验证方法是否被正确调用。
//
// 参数：
// - method string：方法名称
//
// 返回值：
// - int：调用次数
func (f *FakeExternalClient) GetCallCount(method string) int {
	switch method {
	case "CheckAuth":
		return len(f.CheckAuthCalls)
	case "CheckPublishAuth":
		return len(f.CheckPublishAuthCalls)
	case "CheckPlatformAuth":
		return len(f.CheckPlatformAuthCalls)
	case "GetOrgUnitUserTree":
		return len(f.UserTreeCalls)
	case "PreCheckQuota":
		return len(f.PreCheckQuotaCalls)
	case "SubmitJob":
		return len(f.SubmitJobCalls)
	case "StopJob":
		return len(f.StopJobCalls)
	case "GetModelAndRevision":
		return len(f.GetModelCalls)
	case "PrecheckDatasetVersions":
		return len(f.PrecheckDatasetVersionsCalls)
	case "BatchGetModelUnitWithIDs":
		return len(f.BatchGetModelUnitCalls)
	case "GetAcceleratorResourceMeta":
		return len(f.GetAcceleratorResourceMetaCalls)
	case "CheckQueueWithParentID":
		return len(f.CheckQueueWithParentIDCalls)
	case "StopJobs":
		return len(f.StopJobsCalls)
	case "GetNamesByUserIDs":
		return len(f.GetNamesByUserIDsCalls)
	default:
		return 0
	}
}
