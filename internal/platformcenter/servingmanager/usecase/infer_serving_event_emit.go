package usecase

import (
	"context"
	"encoding/json"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func inferEventActorFromContext(ctx context.Context) (actorType string, actorID int64) {
	header, _ := types.HeaderFromContext(ctx)
	if header != nil && header.GetUser() != nil {
		return "user", header.GetUser().GetId()
	}
	return "system", 0
}

func inferOptionalJobID(j types.UUID) *types.UUID {
	if j.IsEmpty() {
		return nil
	}
	jj := j
	return &jj
}

func inferInt32Ptr(v int32) *int32 {
	return &v
}

func inferStringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func inferJobIDEqual(a, b types.UUID) bool {
	a0, b0 := a.IsEmpty(), b.IsEmpty()
	if a0 && b0 {
		return true
	}
	return a == b
}

// inferServingStateSnapshotUnchanged 状态与 job 绑定均未变时不写 STATE 事件，避免 recover/MQ 重复收敛产生大量相同快照。
func inferServingStateSnapshotUnchanged(
	prevState, prevOngoing, newState, newOngoing int32,
	prevJobID, newJobID types.UUID,
) bool {
	return prevState == newState &&
		prevOngoing == newOngoing &&
		inferJobIDEqual(prevJobID, newJobID)
}

// appendInferStateEvent 写入 STATE 事件（同一业务事务内）。
func (s *servingTaskMgr) appendInferStateEvent(
	ctx context.Context,
	tx *gorm.DB,
	taskID types.UUID,
	prevState, prevOngoing int32,
	newState, newOngoing int32,
	prevJobID, newJobID types.UUID,
	epoch int32,
	source string,
) error {
	if s.eventRepo == nil {
		return nil
	}
	if inferServingStateSnapshotUnchanged(prevState, prevOngoing, newState, newOngoing, prevJobID, newJobID) {
		return nil
	}
	at, aid := inferEventActorFromContext(ctx)
	ev := &api.InferServingEventPO{
		TaskID:            taskID,
		EventCategory:     api.InferServingEventCategoryState,
		EventType:         api.InferServingEventTypeStateChanged,
		State:             inferInt32Ptr(newState),
		OngoingStatus:     inferInt32Ptr(newOngoing),
		PrevState:         inferInt32Ptr(prevState),
		PrevOngoingStatus: inferInt32Ptr(prevOngoing),
		Source:            inferStringPtr(source),
	}
	ev.JobID = inferOptionalJobID(newJobID)
	if epoch != 0 {
		ev.Epoch = inferInt32Ptr(epoch)
	}
	ev.ActorType = inferStringPtr(at)
	if aid != 0 {
		ev.ActorID = &aid
	}
	return s.eventRepo.Append(ctx, tx, ev)
}

// appendInferHealthChangeStateEvent 实例 health_status 变化时写入 STATE 行（默认开启，可由 infercenter.servingEvent.outbox.publishHealthStatusChanges 关闭）。
func (s *servingTaskMgr) appendInferHealthChangeStateEvent(
	ctx context.Context,
	tx *gorm.DB,
	task *api.ServingTaskPO,
	prevHealth, newHealth int32,
	source string,
) error {
	if s.eventRepo == nil || s.cfg == nil || !s.cfg.InferCenter.PublishHealthStatusChangesEnabled() {
		return nil
	}
	if task == nil || prevHealth == newHealth {
		return nil
	}
	// 健康类 Outbox/MQ 仅在已部署（运行中）态通知，避免部署中/扩缩容等过渡态噪声。
	if task.State != int32(api.ServingTaskStateDeployed) {
		return nil
	}
	at, aid := inferEventActorFromContext(ctx)
	payload := map[string]interface{}{
		api.InferServingEventPayloadKeyHealthStatus: newHealth,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	st := task.State
	og := task.OngoingStatus
	ev := &api.InferServingEventPO{
		TaskID:            task.ID,
		EventCategory:     api.InferServingEventCategoryState,
		EventType:         api.InferServingEventTypeHealthChanged,
		State:             inferInt32Ptr(st),
		OngoingStatus:     inferInt32Ptr(og),
		PrevState:         inferInt32Ptr(st),
		PrevOngoingStatus: inferInt32Ptr(og),
		Source:            inferStringPtr(source),
		Payload:           datatypes.JSON(b),
	}
	ev.JobID = inferOptionalJobID(task.JobID)
	if task.Epoch != 0 {
		ev.Epoch = inferInt32Ptr(task.Epoch)
	}
	ev.ActorType = inferStringPtr(at)
	if aid != 0 {
		ev.ActorID = &aid
	}
	return s.eventRepo.Append(ctx, tx, ev)
}

// appendInferActionEvent 写入 ACTION 事件（同一业务事务内）。
func (s *servingTaskMgr) appendInferActionEvent(
	ctx context.Context,
	tx *gorm.DB,
	taskID types.UUID,
	eventType string,
	source string,
	payload map[string]interface{},
) error {
	if s.eventRepo == nil {
		return nil
	}
	at, aid := inferEventActorFromContext(ctx)
	ev := &api.InferServingEventPO{
		TaskID:        taskID,
		EventCategory: api.InferServingEventCategoryAction,
		EventType:     eventType,
		Source:        inferStringPtr(source),
	}
	ev.ActorType = inferStringPtr(at)
	if aid != 0 {
		ev.ActorID = &aid
	}
	if len(payload) > 0 {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		ev.Payload = datatypes.JSON(b)
	}
	return s.eventRepo.Append(ctx, tx, ev)
}

// appendInferActionEventInNewTx 独立事务追加 ACTION（JM 调用成功后与状态事务已分离的场景）。
func (s *servingTaskMgr) appendInferActionEventInNewTx(
	ctx context.Context,
	taskID types.UUID,
	eventType string,
	source string,
	payload map[string]interface{},
) error {
	if s.eventRepo == nil {
		return nil
	}
	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		return s.appendInferActionEvent(ctx, tx, taskID, eventType, source, payload)
	})
}
