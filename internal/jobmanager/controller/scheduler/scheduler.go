// Package scheduler 任务配额调度器
package scheduler

import (
	"container/list"
	"context"
	"slices"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/api"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/jmutil"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	set "github.com/deckarep/golang-set/v2"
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

const (
	// StateReasonPrecheckFailed 状态原因：预检查失败————例如，本操作所申请的任务配额超过了所在队列的配额上限
	StateReasonPrecheckFailed = "PrecheckFailed"
)

type (
	scheduler struct {
		// SchedulePeriod is period between each scheduling cycle
		schedulePeriod time.Duration
		// qmClient is client of quota manager
		qmClient qmpb.QuotaManagerServiceClient
		// queueMap is map of queues
		queueMap map[types.QueueID]*queue
		lock     sync.Mutex
		// 调度循环编号
		loopNo int
		controller.CommonOpHandler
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
		// job is job related to
		job *domain.Job
		// op is operation
		op *domain.JobOperation
		// done 使自己出列
		done func()
		// queue is which this unit belonging to
		queue *queue
		// skipLoopNo means skipping the {skipLoopNo}th scheduling
		skipLoopNo int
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
	sch.CommonOpHandler = controller.CommonOpHandler{MQ: opt.Components.GetMQ()}
	return nil
}

// Run start the scheduler
func (sch *scheduler) Run(stopCh <-chan struct{}) {
	go wait.Until(sch.mainLoop, sch.schedulePeriod, stopCh)
	zap.S().Infof("scheduler is running ...... ")
}

func (sch *scheduler) mainLoop() {
	sch.loopNo++
	sch.sched(domain.PriorityHigh, nil)
	sch.sched(domain.PriorityMedium, nil)
	sch.sched(domain.PriorityLow, nil)
}

func (sch *scheduler) sched(priority domain.JobPriority, filterQueues set.Set[types.QueueID]) {
	ops := sch.pickOps(priority, filterQueues)
	if len(ops) == 0 {
		return
	}

	// 按op所属队列的属性排序
	sch.sortOps(ops)

	passedQueues := sch.schedOps(ops)

	// 若存在调度成功的队列，继续对这些队列进行调度
	if passedQueues.Cardinality() > 0 {
		sch.sched(priority, passedQueues)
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

// schedOps 对操作列表进行调度
// 返回值passedQueues中的queue，表示该队列的下一个操作需要立即进行调度
func (sch *scheduler) schedOps(ops []*operation) (passedQueues set.Set[types.QueueID]) {
	passedQueues = set.NewSet[types.QueueID]()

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
		Header: &pbcommon.Header{
			Token: env.GetServiceTokenWithPrefix(),
		},
		JobQuotaDetailList: detailList,
	})
	if err != nil {
		zap.S().Errorf("scheduler.PutJobQuota failed: %v", err)
		return passedQueues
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
		passed := sch.handleQuotaResp(op, item.Result) // 目前item.Message对jm没有用
		if passed {
			passedQueues.Add(op.queue.id)
		}
	}

	return passedQueues
}

func (sch *scheduler) handleQuotaResp(op *operation, result qmpb.Result) (pass bool) {
	switch result {
	case qmpb.Result_FAILED:
		zap.S().Infof("scheduler.PutJobQuota denied for %s", op.op)
	case qmpb.Result_PRECHECK_FAILED:
		op.skipLoopNo = sch.loopNo      // precheck失败，本轮调度不再尝试本op
		pass = true                     // 继续调度下一个op
		sch.handlePrecheckFailed(op.op) // 更新任务的状态原因为precheck failed
		zap.S().Infof("scheduler.PutJobQuota preCheck failed for %s", op.op)
	case qmpb.Result_SUCCESS:
		op.op.Status.PassSched = true
		op.op.Requeue()
		op.done()
		pass = true
	}
	return pass
}

func (sch *scheduler) handlePrecheckFailed(op *domain.JobOperation) {
	// 只处理一次
	if op.Metadata.Job.Status.StateReason == StateReasonPrecheckFailed {
		return
	}

	// 重试
	if err := sch.HandleWithRetry(op, func() error {
		return sch.doHandlePrecheckFailed(op)
	}); err != nil {
		zap.S().Warnf("scheduler.handlePrecheckFailed %s failed: %v", op, err)
		return
	}

	jmutil.NotifyJobStateAsync(sch.MQ, op.Metadata.Job)

	zap.S().Infof("scheduler.handlePrecheckFailed %s ok", op)
}

func (sch *scheduler) doHandlePrecheckFailed(op *domain.JobOperation) error {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	// 这个版本先不考虑扩容操作precheck failed时改state reason的需求
	if job.Status.State != domain.JobStatePending {
		return controller.ErrJobStateChanged
	}

	return sch.UpdateStatusTx(op, func(job *domain.Job) {
		job.Status.StateReason = StateReasonPrecheckFailed
	}, nil)
}

func (sch *scheduler) pickOps(priority domain.JobPriority, filterQueues set.Set[types.QueueID]) []*operation {
	sch.lock.Lock()
	defer sch.lock.Unlock()

	ops := []*operation{}
	for _, q := range sch.queueMap {
		if filterQueues != nil {
			// 过滤一下
			if !filterQueues.Contains(q.id) {
				continue
			}
		}
		ops = append(ops, q.pickQueueOps(priority)...)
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

// ScheduleJobOperation 将更新任务配额的操作(start/stop等)入列
// start/scale等可能须等待的操作放入列尾，stop/fail等不须等待的操作放入队头
func ScheduleJobOperation(op *domain.JobOperation) (ok bool) {
	globalScheduler.lock.Lock()
	defer globalScheduler.lock.Unlock()

	// 找到操作所属的queueID
	queueID := op.Metadata.Job.Metadata.Ownership.QueueID
	// 任务的优先级
	priority := op.Metadata.Job.Metadata.Priority
	// 释放配额的操作放入高优调度队列(仅影响调度顺序，不影响请求qm时的priority参数)
	if op.IsCompleteOp() {
		priority = domain.PriorityHigh
	}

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
		return false
	}

	schedOp := &operation{
		job:   op.Metadata.Job,
		op:    op,
		queue: q,
	}

	for cur := l.Front(); cur != nil; cur = cur.Next() {
		curOp := cur.Value.(*operation)

		zap.S().Debugf("cur operation %s, phase %s", curOp.op, curOp.op.Status.Phase)
		if curOp.op.ID == op.ID {
			// 此时情况出现于：
			// 处理一个STOP/STOP_AND_DELETE类型的op时，若这个op删除了多个k8s资源，而这多个ResourceEventDeleted事件同时被触发
			// 此时每个事件都会成功地调用本方法，导致同一个op被重复加入到scheduler中
			// 因此这里需要去重
			return false
		}
	}

	var ele *list.Element

	if op.IsCompleteOp() {
		// 将op推入list队头
		l.PushFront(schedOp)
		ele = l.Front()
	} else {
		// 将op推入list队尾
		l.PushBack(schedOp)
		ele = l.Back()
	}
	// 设置让op出队的函数
	schedOp.done = func() {
		l.Remove(ele)
	}

	return true
}

// ReleaseJobQuota 同步等待配额释放
func ReleaseJobQuota(op *domain.JobOperation) error {
	releaseReq := op.Metadata.Job.Spec.JobQuotaRequestDetail.GenerateReleaseRequest()
	resp, err := globalScheduler.qmClient.PutJobQuota(context.Background(), &qmpb.JobQuotaRequest{
		Header: &pbcommon.Header{
			Token: env.GetServiceTokenWithPrefix(),
		},
		JobQuotaDetailList: []*pbcommon.JobQuotaRequestDetail{convert.JobQuotaRequest(&releaseReq)},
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

func (q *queue) pickQueueOps(priority domain.JobPriority) (ops []*operation) {
	switch priority {
	case domain.PriorityHigh:
		highOps := q.pickListOps(q.listMap[domain.PriorityHigh], func(op *operation) (picked bool, continued bool) {
			if op.op.IsCompleteOp() {
				return true, true
			}
			return true, false
		})
		return highOps
	case domain.PriorityMedium:
		mediumOps := q.pickListOps(q.listMap[domain.PriorityMedium], func(_ *operation) (picked bool, continued bool) {
			return true, false
		})
		return mediumOps
	case domain.PriorityLow:
		lowOps := q.pickListOps(q.listMap[domain.PriorityLow], func(_ *operation) (picked bool, continued bool) {
			return true, false
		})
		return lowOps
	default:
		panic("unsupported job priority")
	}
}

func (q *queue) pickListOps(l *list.List, f func(op *operation) (picked, continued bool)) (ops []*operation) {
	for cur := l.Front(); cur != nil; {
		op := cur.Value.(*operation)
		cur = cur.Next() // 先执行本行，否则会被op.done()影响

		// 废弃的op直接出列
		if op.op.Status.Phase == domain.OperationPhaseObsolete {
			op.done()
			continue
		}
		// 普通op的skipLoopNo是0，scheduler.loopNo从1开始自增
		// 当op的本轮调度响应是PreCheckFailed时，须跳过本轮调度
		if op.skipLoopNo == globalScheduler.loopNo {
			continue
		}
		picked, continued := f(op)
		if picked {
			ops = append(ops, op)
		}
		if !continued {
			break
		}
	}

	return ops
}
