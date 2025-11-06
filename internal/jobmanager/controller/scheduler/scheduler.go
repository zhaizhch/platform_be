// Package scheduler 任务配额调度器
package scheduler

import (
	"container/list"
	"context"
	"slices"
	"sync"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/pkg/errors"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
)

func init() {
	globalScheduler = &scheduler{}

	err := framework.RegisterController(globalScheduler)
	if err != nil {
		panic(err)
	}
}

// globalScheduler 全局唯一的调度器
var globalScheduler *scheduler

// orderedPriorities 任务优先级排序
var orderedPriorities = []domain.JobPriority{domain.PriorityHigh, domain.PriorityMedium, domain.PriorityLow}

type (
	scheduler struct {
		// SchedulePeriod is period between each scheduling cycle
		schedulePeriod time.Duration
		// qmClient is client of quota manager
		qmClient qmpb.QuotaManagerServiceClient
		// queueMap is map of queues
		queueMap map[types.QueueID]*queue
		lock     sync.Mutex
	}

	// queue 是调度的队列
	queue struct {
		id types.UUID

		info *api.QueueInfo

		// listMap 以任务的优先级(高中低)为key，操作FIFO放入list
		listMap map[domain.JobPriority]*list.List
	}

	// operation 是调度的单元
	operation struct {
		// pendingForever == true when qm returns result == PreCheckFailed
		pendingForever bool
		// job is job related to
		job *domain.Job
		// op is operation
		op *domain.JobOperation
		// done 使自己出列
		done func()
		// queue is which this unit belonging to
		queue *queue
	}
)

// Name is scheduler name
func (sch *scheduler) Name() string {
	return "scheduler"
}

// Initialize use to initialize scheduler
func (sch *scheduler) Initialize(opt *framework.ControllerOption) error {
	sch.schedulePeriod = opt.SchedulePeriod
	sch.qmClient = opt.ResourceClient.GetQMClient()
	sch.queueMap = make(map[types.QueueID]*queue)
	return nil
}

// Run start the scheduler
func (sch *scheduler) Run(stopCh <-chan struct{}) {
	go wait.Until(sch.mainLoop, sch.schedulePeriod, stopCh)
	zap.S().Infof("scheduler is running ...... ")
}

func (sch *scheduler) mainLoop() {
	// 获取每个queue的top 1 op
	ops := sch.pickQueueTops()
	if len(ops) == 0 {
		return
	}

	// 按op所属队列的属性排序
	sch.sortOps(ops)

	// 记一下op的jobID，用于反查
	m := make(map[types.JobID]*operation)
	for _, op := range ops {
		m[op.job.ID] = op
	}

	detailList := make([]*pbcommon.JobQuotaRequestDetail, len(ops))
	for i, op := range ops {
		detailList[i] = convert.JobQuotaRequest(&op.op.Spec.JobQuotaRequestDetail)
	}
	resp, err := sch.qmClient.PutJobQuota(context.Background(), &qmpb.JobQuotaRequest{
		JobQuotaDetailList: detailList,
	})
	if err != nil {
		zap.S().Errorf("scheduler.PutJobQuota failed: %v", err)
		return
	}
	for _, item := range resp.Items {
		jobID, err := types.ParseUUID(item.JobId)
		if err != nil {
			zap.S().Errorf("scheduler.ParseUUID %s failed: %v", item.JobId, err)
			continue
		}
		op, ok := m[jobID]
		if !ok {
			zap.S().Errorf("scheduler.m[jobID] %s failed: jobID not found", jobID)
			continue
		}
		sch.handleQuotaResp(op, item.Result) // 目前item.Message对jm没有用
	}
}

func (sch *scheduler) sortOps(ops []*operation) {
	slices.SortStableFunc(ops, func(a, b *operation) int {
		if a.queue.info.ID < b.queue.info.ID {
			return -1
		} else if a.queue.info.ID > b.queue.info.ID {
			return 1
		}

		if a.queue.info.ProjectID < b.queue.info.ProjectID {
			return -1
		} else if a.queue.info.ProjectID > b.queue.info.ProjectID {
			return 1
		}

		if a.queue.info.OrganizationID < b.queue.info.OrganizationID {
			return -1
		} else if a.queue.info.OrganizationID > b.queue.info.OrganizationID {
			return 1
		}
		return 0
	})
}

func (sch *scheduler) handleQuotaResp(op *operation, result qmpb.Result) {
	switch result {
	case qmpb.Result_FAILED:
		zap.S().Debugf("scheduler.PutJobQuota denied for %s", op.op)
	case qmpb.Result_PRECHECK_FAILED:
		op.pendingForever = true
		zap.S().Infof("scheduler.PutJobQuota preCheck failed for %s", op.op)
	case qmpb.Result_SUCCESS:
		op.op.Status.PassSched = true
		op.op.Requeue()
		op.done()
	}
}

func genReleaseQuotaReq(jobSpecReq *domain.JobQuotaRequest) *pbcommon.JobQuotaRequestDetail {
	items := make([]commonapi.ComputingQuotaItem, 0)
	for _, itemAPI := range jobSpecReq.QuotaItems {
		items = append(items, commonapi.ComputingQuotaItem{
			Replica:  itemAPI.Replica,
			Priority: itemAPI.Priority,
			ComputingResourceSpec: commonapi.ComputingResourceSpec{
				MachineModel:     itemAPI.ComputingResourceSpec.MachineModel,
				AcceleratorCount: 0,
				CpuCores:         0,
				HostMemMiB:       0,
			},
		})
	}
	var storageQuotaUsages *domain.StorageQuotaUsage
	if jobSpecReq.StorageQuotaUsages != nil {
		storageQuotaUsages = &domain.StorageQuotaUsage{
			UserID:     jobSpecReq.StorageQuotaUsages.UserID,
			ProjectID:  jobSpecReq.StorageQuotaUsages.ProjectID,
			AssetType:  jobSpecReq.StorageQuotaUsages.AssetType,
			AssetID:    jobSpecReq.StorageQuotaUsages.AssetID,
			UsageBytes: 0,
			Enforce:    jobSpecReq.StorageQuotaUsages.Enforce,
		}
	}

	releaseReq := &domain.JobQuotaRequest{
		JobID:              jobSpecReq.JobID,
		QueueID:            jobSpecReq.QueueID,
		Priority:           jobSpecReq.Priority,
		QuotaItems:         items,
		StorageQuotaUsages: storageQuotaUsages,
	}

	return convert.JobQuotaRequest(releaseReq)
}

func (sch *scheduler) pickQueueTops() []*operation {
	sch.lock.Lock()
	defer sch.lock.Unlock()

	ops := []*operation{}
	for _, q := range sch.queueMap {
		op := q.pickTop()
		if op != nil {
			ops = append(ops, op)
		}
	}

	return ops
}

func (sch *scheduler) queryQueue(op *domain.JobOperation) *api.QueueInfo {
	job := op.Metadata.Job
	qInfo := &api.QueueInfo{
		ID: job.Metadata.Ownership.QueueID.String(),
		// QuotaID:        job.Metadata.QuotaID.String(),
		ProjectID:      job.Metadata.Ownership.ProjectID.String(),
		OrganizationID: job.Metadata.Ownership.OrganizationID.String(),
	}
	return qInfo
}

// ScheduleJobOperation 将start/scale等需要获取更多配额(可能等待)的操作入列
func ScheduleJobOperation(op *domain.JobOperation) {
	globalScheduler.lock.Lock()
	defer globalScheduler.lock.Unlock()

	// 找到操作所属的queueID
	queueID := op.Metadata.Job.Metadata.Ownership.QueueID
	// 任务的优先级
	priority := op.Metadata.Job.Metadata.Priority

	// 根据id获取queue，若还未创建则创建
	q, ok := globalScheduler.queueMap[queueID]
	if !ok {
		qInfo := globalScheduler.queryQueue(op)
		q = newQueue(queueID, qInfo)
		globalScheduler.queueMap[queueID] = q
	}

	l := q.listMap[priority]

	if l == nil {
		zap.S().Errorf("ScheduleJobOperation priority %v not supported", priority)
		return
	}

	operation := &operation{
		job:   op.Metadata.Job,
		op:    op,
		queue: q,
	}

	// 将op推入list队尾
	l.PushBack(operation)
	// 查出op所在的element
	ele := l.Back()
	// 设置让op出队的函数
	operation.done = func() {
		l.Remove(ele)
	}
}

// ReleaseJobQuota 同步等待配额释放
func ReleaseJobQuota(op *domain.JobOperation) error {
	req := genReleaseQuotaReq(&op.Metadata.Job.Spec.JobQuotaRequestDetail)
	resp, err := globalScheduler.qmClient.PutJobQuota(context.Background(), &qmpb.JobQuotaRequest{
		JobQuotaDetailList: []*pbcommon.JobQuotaRequestDetail{req},
	})
	if err != nil {
		zap.S().Errorf("scheduler.ReleaseJobQuota failed: %v", err)
		return err
	}
	if len(resp.Items) != 1 {
		zap.S().Errorf("scheduler.ReleaseJobQuota failed: len(resp.Items) == %v", len(resp.Items))
		return errors.New("PutJobQuota return wrong len(resp.Items)")
	}
	result := resp.Items[0].Result
	// release quota 应该总是返回成功
	if result != qmpb.Result_SUCCESS {
		zap.S().Errorf("PutJobQuota for %s release quota returns %s", op, result)
		return errors.Errorf("PutJobQuota release quota returns %s", result)
	}
	return nil
}

func newQueue(id types.UUID, q *api.QueueInfo) *queue {
	queue := &queue{
		id:      id,
		info:    q,
		listMap: make(map[domain.JobPriority]*list.List),
	}
	for _, p := range orderedPriorities {
		queue.listMap[p] = list.New()
	}
	return queue
}

func (q *queue) pickTop() *operation {
	// 按优先级高中低的顺序遍历list
	for _, p := range orderedPriorities {
		l := q.listMap[p]

		// 遍历
		for cur := l.Front(); cur != nil; {
			op := cur.Value.(*operation)
			cur = cur.Next() // 先执行本行，否则会被op.done()影响

			// 废弃的op直接出列
			if op.op.Status.Phase == domain.OperationPhaseObsolete {
				op.done()
				continue
			}
			// 当op不是永久pending时，返回；若是，跳过
			if !op.pendingForever {
				return op
			}
		}
	}
	return nil
}
