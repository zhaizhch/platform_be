package service

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	commonmq "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

// InitInferServingEventDaemons 启动 Outbox 与清理后台任务。
func (s *Service) InitInferServingEventDaemons(cfg *config.Configuration) {
	if cfg == nil || s.db == nil {
		return
	}
	se := cfg.InferCenter.ServingEvent
	if se.Outbox.Enabled {
		batch := se.Outbox.BatchSize
		if batch <= 0 {
			batch = 200
		}
		interval := se.Outbox.PollInterval
		if interval <= 0 {
			interval = time.Second
		}
		go s.runInferServingOutboxLoop(interval, batch)
	}
	if se.Purge.Enabled {
		batch := se.Purge.BatchSize
		if batch <= 0 {
			batch = 5000
		}
		interval := se.Purge.Interval
		if interval <= 0 {
			interval = time.Hour
		}
		retention := se.Purge.RetentionDays
		if retention <= 0 {
			retention = 90
		}
		grace := se.Purge.StateUnpublishedGraceDays
		if grace < 0 {
			grace = 0
		}
		go s.runInferServingPurgeLoop(interval, batch, retention, grace)
	}
}

func (s *Service) runInferServingOutboxLoop(interval time.Duration, batch int) {
	r := repo.NewInferServingEventRepo()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		s.flushInferServingOutboxBatch(r, batch)
	}
}

func (s *Service) flushInferServingOutboxBatch(r *repo.InferServingEventRepo, batch int) {
	ctx := context.Background()
	rows, err := r.ListUnpublishedState(ctx, s.db, batch)
	if err != nil {
		zap.S().Warnw("infer_serving_event outbox list failed", "error", err)
		return
	}
	for _, row := range rows {
		msg, err := inferServingStateEventProto(row)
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
		if err := s.mqClient.Publish(
			commonmq.DefaultTopicExchangeName,
			commonmq.RoutingKeyServingManagerInferServingState,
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
}

func inferServingStateEventProto(row *api.InferServingEventPO) (*pb.InferServingStateEvent, error) {
	if row == nil {
		return nil, gorm.ErrInvalidDB
	}
	ev := &pb.InferServingStateEvent{
		EventId:    row.ID,
		TaskId:     row.TaskID.String(),
		OccurredAt: timestamppb.New(row.OccurredAt.UTC()),
		Source:     derefString(row.Source),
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
