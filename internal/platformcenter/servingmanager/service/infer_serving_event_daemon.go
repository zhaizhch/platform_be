package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	commonmq "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

const (
	defaultInferServingNotifyChannel = "infer_serving_event_outbox"
	outboxDrainMaxRounds             = 10000
	// notifyWaitDeadline：无新 NOTIFY 时周期性 flush，兜底漏通知、触发器未部署等
	notifyWaitDeadline = 60 * time.Second
)

// InitInferServingEventDaemons 启动 Outbox 与清理后台任务。
// 实际投递与删除仅在 isLeader 为 true 时执行，避免多副本重复发 MQ 或并发清理；与 MQ 消费者、健康轮询一致。
func (s *Service) InitInferServingEventDaemons(cfg *config.Configuration) {
	if cfg == nil || s.db == nil {
		return
	}
	se := cfg.InferCenter.ServingEvent
	if se.Outbox.Enabled {
		s.startInferServingOutboxComponents(cfg)
	}
	if se.Purge.Enabled {
		s.startInferServingPurgeComponents(cfg)
	}
}

func inferServingNormalizedOutboxBatch(size int) int {
	if size <= 0 {
		return 200
	}
	return size
}

func inferServingNormalizedOutboxPoll(interval time.Duration) time.Duration {
	if interval <= 0 {
		return time.Second
	}
	return interval
}

func (s *Service) startInferServingOutboxComponents(cfg *config.Configuration) {
	o := cfg.InferCenter.ServingEvent.Outbox
	batch := inferServingNormalizedOutboxBatch(o.BatchSize)
	interval := inferServingNormalizedOutboxPoll(o.PollInterval)
	go s.runInferServingOutboxLoop(interval, batch)
	if !o.ListenNotify {
		return
	}
	ch := o.NotifyChannel
	if ch == "" {
		ch = defaultInferServingNotifyChannel
	}
	go s.runInferServingOutboxListenLoop(cfg, batch, ch)
}

func inferServingNormalizedPurgeBatch(size int) int {
	if size <= 0 {
		return 5000
	}
	return size
}

func inferServingNormalizedPurgeInterval(interval time.Duration) time.Duration {
	if interval <= 0 {
		return time.Hour
	}
	return interval
}

func inferServingNormalizedRetentionDays(days int) int {
	if days <= 0 {
		return 90
	}
	return days
}

func inferServingNormalizedGraceDays(days int) int {
	if days < 0 {
		return 0
	}
	return days
}

func (s *Service) startInferServingPurgeComponents(cfg *config.Configuration) {
	p := cfg.InferCenter.ServingEvent.Purge
	batch := inferServingNormalizedPurgeBatch(p.BatchSize)
	interval := inferServingNormalizedPurgeInterval(p.Interval)
	retention := inferServingNormalizedRetentionDays(p.RetentionDays)
	grace := inferServingNormalizedGraceDays(p.StateUnpublishedGraceDays)
	go s.runInferServingPurgeLoop(interval, batch, retention, grace)
}

func (s *Service) runInferServingOutboxLoop(interval time.Duration, batch int) {
	r := repo.NewInferServingEventRepo()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		s.flushInferServingOutboxBatch(r, batch)
	}
}

func inferServingPostgresDSN(db *config.DBConfig) string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		db.Host,
		db.Port,
		db.User,
		db.Password,
		db.DBName,
	)
}

func isSafePgListenChannel(name string) bool {
	if name == "" || len(name) > 63 {
		return false
	}
	for _, c := range name {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func (s *Service) runInferServingOutboxListenLoop(cfg *config.Configuration, batch int, channel string) {
	if !isSafePgListenChannel(channel) {
		zap.S().
			Errorw("infer_serving_event listen: invalid notify channel (use lowercase [a-z0-9_])", "channel", channel)
		return
	}
	r := repo.NewInferServingEventRepo()
	dsn := inferServingPostgresDSN(&cfg.Databases.Master)
	baseCtx := context.Background()

	for {
		if !s.isLeader {
			time.Sleep(300 * time.Millisecond)
			continue
		}
		conn, err := pgx.Connect(baseCtx, dsn)
		if err != nil {
			zap.S().Warnw("infer_serving_event listen: pg connect failed", "error", err)
			time.Sleep(5 * time.Second)
			continue
		}
		_, err = conn.Exec(baseCtx, "LISTEN "+channel)
		if err != nil {
			zap.S().Warnw("infer_serving_event listen: LISTEN failed", "channel", channel, "error", err)
			_ = conn.Close(baseCtx)
			time.Sleep(5 * time.Second)
			continue
		}
		zap.S().Infow("infer_serving_event outbox LISTEN started", "channel", channel)
		s.flushInferServingOutboxBatch(r, batch)

		for s.isLeader {
			waitCtx, cancel := context.WithTimeout(baseCtx, notifyWaitDeadline)
			_, err := conn.WaitForNotification(waitCtx)
			cancel()
			if !s.isLeader {
				break
			}
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					s.flushInferServingOutboxBatch(r, batch)
					continue
				}
				zap.S().Warnw("infer_serving_event listen: WaitForNotification failed", "error", err)
				break
			}
			s.flushInferServingOutboxBatch(r, batch)
		}
		_ = conn.Close(baseCtx)
	}
}

func (s *Service) flushInferServingOutboxBatch(r *repo.InferServingEventRepo, batch int) {
	s.outboxFlushMu.Lock()
	defer s.outboxFlushMu.Unlock()
	for round := 0; round < outboxDrainMaxRounds; round++ {
		if !s.isLeader {
			return
		}
		more := s.flushInferServingOutboxBatchOnce(r, batch)
		if !more {
			return
		}
	}
	zap.S().
		Warnw("infer_serving_event outbox drain stopped after max rounds", "maxRounds", outboxDrainMaxRounds, "batch", batch)
}

// inferServingStateMQAllowSet STATE 投递 MQ 的 task_type 白名单；空 map 表示不允许任何类型投 MQ。
func inferServingStateMQAllowSet() map[int32]struct{} {
	m := make(map[int32]struct{})
	cfg := config.GetConfig()
	if cfg == nil {
		return m
	}
	for _, v := range cfg.InferCenter.ServingEvent.Outbox.StateMQTaskTypes {
		m[v] = struct{}{}
	}
	return m
}

func (s *Service) inferServingTaskTypesForOutbox(ctx context.Context, taskIDs []types.UUID) map[types.UUID]int32 {
	out := make(map[types.UUID]int32)
	if len(taskIDs) == 0 || s.db == nil {
		return out
	}
	seen := make(map[types.UUID]struct{}, len(taskIDs))
	uniq := make([]types.UUID, 0, len(taskIDs))
	for _, id := range taskIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	var rows []struct {
		ID       types.UUID `gorm:"column:id"`
		TaskType int32      `gorm:"column:task_type"`
	}
	if err := s.db.WithContext(ctx).Table((&api.ServingTaskPO{}).TableName()).
		Select("id", "task_type").
		Where("id IN ?", uniq).
		Find(&rows).Error; err != nil {
		zap.S().Warnw("infer_serving_event outbox: batch load task_type failed", "error", err)
		return out
	}
	for i := range rows {
		out[rows[i].ID] = rows[i].TaskType
	}
	return out
}

// inferServingOutboxMarkPublishedSkipMQ 仅标记 STATE 已处理（不投 MQ）。
func inferServingOutboxMarkPublishedSkipMQ(
	ctx context.Context,
	db *gorm.DB,
	r *repo.InferServingEventRepo,
	row *api.InferServingEventPO,
) {
	n, err := r.MarkPublished(ctx, db, row.ID)
	if err != nil {
		zap.S().Warnw("infer_serving_event mark published (skip mq) failed", "id", row.ID, "error", err)
		return
	}
	if n == 0 {
		zap.S().Debugw("infer_serving_event mark published skipped (race)", "id", row.ID)
	}
}

// inferServingOutboxSkipMQIfNotAllowlisted 白名单外或查不到 task_type 则不投 MQ，返回 true 表示本行已处理。
func inferServingOutboxSkipMQIfNotAllowlisted(
	ctx context.Context,
	db *gorm.DB,
	r *repo.InferServingEventRepo,
	row *api.InferServingEventPO,
	allow map[int32]struct{},
	taskTypes map[types.UUID]int32,
) bool {
	tt, ok := taskTypes[row.TaskID]
	if !ok {
		inferServingOutboxMarkPublishedSkipMQ(ctx, db, r, row)
		return true
	}
	if _, allowed := allow[tt]; !allowed {
		inferServingOutboxMarkPublishedSkipMQ(ctx, db, r, row)
		return true
	}
	return false
}

// inferServingOutboxSkipMQIfSendingOngoing 当前快照的 ongoing_status 为 Sending 时不投 MQ（serving 内部阶段，仅 DB 审计）。
func inferServingOutboxSkipMQIfSendingOngoing(row *api.InferServingEventPO) bool {
	if row == nil || row.OngoingStatus == nil {
		return false
	}
	if row.EventType == api.InferServingEventTypeHealthChanged {
		return false
	}
	return *row.OngoingStatus == int32(api.ServingOngoingStatusSending)
}

func inferServingStateRoutingKeyForTaskType(tt int32) string {
	switch api.ServingTaskType(tt) {
	case api.ServingTaskTypeAppInternalDataLabel:
		return commonmq.RoutingKeyServingManagerStateEventData
	case api.ServingTaskTypeAppInternalJupyter:
		return commonmq.RoutingKeyServingManagerStateEventWorkspace
	case api.ServingTaskTypeAppAgent:
		return commonmq.RoutingKeyServingManagerStateEventAgent
	default:
		return commonmq.RoutingKeyServingManagerInferServingState
	}
}

func (s *Service) flushInferServingOutboxBatchOnce(r *repo.InferServingEventRepo, batch int) bool {
	ctx := context.Background()
	rows, err := r.ListUnpublishedState(ctx, s.db, batch)
	if err != nil {
		zap.S().Warnw("infer_serving_event outbox list failed", "error", err)
		return false
	}
	allow := inferServingStateMQAllowSet()
	var taskTypes map[types.UUID]int32
	if len(allow) > 0 && len(rows) > 0 {
		taskIDs := make([]types.UUID, 0, len(rows))
		for _, row := range rows {
			taskIDs = append(taskIDs, row.TaskID)
		}
		taskTypes = s.inferServingTaskTypesForOutbox(ctx, taskIDs)
	}
	for _, row := range rows {
		if len(allow) == 0 {
			inferServingOutboxMarkPublishedSkipMQ(ctx, s.db, r, row)
			continue
		}
		if inferServingOutboxSkipMQIfNotAllowlisted(ctx, s.db, r, row, allow, taskTypes) {
			continue
		}
		if inferServingOutboxSkipMQIfSendingOngoing(row) {
			inferServingOutboxMarkPublishedSkipMQ(ctx, s.db, r, row)
			continue
		}
		tt := taskTypes[row.TaskID]
		routingKey := inferServingStateRoutingKeyForTaskType(tt)
		msg, err := inferServingStateEventProto(row, tt)
		if err != nil {
			zap.S().Warnw("infer_serving_event marshal failed", "id", row.ID, "error", err)
			continue
		}
		payload, err := proto.Marshal(msg)
		if err != nil {
			zap.S().Warnw("infer_serving_event proto marshal failed", "id", row.ID, "error", err)
			continue
		}
		headers := map[string]interface{}{
			commonmq.HeaderKeyMessageType: commonmq.MessageTypeInferServingStateEvent,
		}
		if s.mqClient == nil {
			zap.S().Warnw("infer_serving_event mq client nil, skip state publish", "id", row.ID)
			continue
		}
		// 使用 publisher confirm：Broker ack 后才 MarkPublished，避免仅客户端 Write 成功即认为已投递
		if err := s.mqClient.PublishConfirmed(
			commonmq.DefaultTopicExchangeName,
			routingKey,
			payload,
			headers,
		); err != nil {
			zap.S().Warnw("infer_serving_event publish failed", "id", row.ID, "error", err)
			continue
		}
		n, err := r.MarkPublished(ctx, s.db, row.ID)
		if err != nil {
			zap.S().Warnw("infer_serving_event mark published failed", "id", row.ID, "error", err)
			continue
		}
		if n == 0 {
			zap.S().Debugw("infer_serving_event mark published skipped (race)", "id", row.ID)
		}
	}
	return len(rows) == batch
}

func inferServingStateEventProto(row *api.InferServingEventPO, taskType int32) (*pb.InferServingStateEvent, error) {
	if row == nil {
		return nil, gorm.ErrInvalidDB
	}
	ev := &pb.InferServingStateEvent{
		EventId:    row.ID,
		TaskId:     row.TaskID.String(),
		OccurredAt: timestamppb.New(row.OccurredAt.UTC()),
		Source:     derefString(row.Source),
		TaskType:   &taskType,
	}
	if row.State != nil {
		ev.State = *row.State
	}
	if row.OngoingStatus != nil {
		ev.OngoingStatus = *row.OngoingStatus
	}
	if row.JobID != nil && !row.JobID.IsEmpty() {
		j := row.JobID.String()
		ev.JobId = &j
	}
	if row.Epoch != nil {
		e := *row.Epoch
		ev.Epoch = &e
	}
	if row.PrevState != nil {
		ps := *row.PrevState
		ev.PrevState = &ps
	}
	if row.PrevOngoingStatus != nil {
		po := *row.PrevOngoingStatus
		ev.PrevOngoingStatus = &po
	}
	if row.EventType == api.InferServingEventTypeHealthChanged && len(row.Payload) > 0 {
		var hp struct {
			HealthStatus int32 `json:"health_status"`
		}
		if err := json.Unmarshal(row.Payload, &hp); err == nil {
			h := hp.HealthStatus
			ev.HealthStatus = &h
		}
	}
	return ev, nil
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Service) runInferServingPurgeLoop(interval time.Duration, batchSize, retentionDays, graceDays int) {
	r := repo.NewInferServingEventRepo()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		s.purgeInferServingEventsOnce(r, batchSize, retentionDays, graceDays)
	}
}

func (s *Service) purgeInferServingEventsOnce(r *repo.InferServingEventRepo, batchSize, retentionDays, graceDays int) {
	if !s.isLeader {
		return
	}
	ctx := context.Background()
	now := time.Now().UTC()
	cutoff := now.AddDate(0, 0, -retentionDays)
	poisonCutoff := now.AddDate(0, 0, -(retentionDays + graceDays))

	var total int64
	for {
		n, err := r.PurgeActionBefore(ctx, s.db, cutoff, batchSize)
		if err != nil {
			zap.S().Warnw("infer_serving_event purge action failed", "error", err)
			break
		}
		total += n
		if n < int64(batchSize) {
			break
		}
	}
	for {
		n, err := r.PurgePublishedStateBefore(ctx, s.db, cutoff, batchSize)
		if err != nil {
			zap.S().Warnw("infer_serving_event purge published state failed", "error", err)
			break
		}
		total += n
		if n < int64(batchSize) {
			break
		}
	}
	for {
		n, err := r.PurgeStaleUnpublishedStateBefore(ctx, s.db, poisonCutoff, batchSize)
		if err != nil {
			zap.S().Warnw("infer_serving_event purge stale unpublished state failed", "error", err)
			break
		}
		total += n
		if n < int64(batchSize) {
			break
		}
	}
	if total > 0 {
		zap.S().Infow("infer_serving_event purge batch completed", "deleted", total)
	}
}
