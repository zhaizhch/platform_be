package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// infer_serving_event 行：event_category 区分 STATE（可 Outbox）与 ACTION（仅审计）。
const (
	InferServingEventCategoryState  int16 = 1
	InferServingEventCategoryAction int16 = 2
)

// 事件类型（event_type 列，便于查询与扩展）。
const (
	InferServingEventTypeStateChanged   = "STATE_CHANGED"
	InferServingEventTypeTaskCreated    = "TASK_CREATED"
	InferServingEventTypeTaskUpdated    = "TASK_UPDATED"
	InferServingEventTypeTaskDeleted    = "TASK_DELETED"
	InferServingEventTypeStartRequested = "START_REQUESTED"
	InferServingEventTypeStopRequested  = "STOP_REQUESTED"
	InferServingEventTypeScaleRequested = "SCALE_REQUESTED"
	InferServingEventTypeCancelScale    = "CANCEL_SCALE_REQUESTED"
	InferServingEventTypePublish        = "PUBLISH_REQUESTED"
	InferServingEventTypeHealthChanged  = "HEALTH_CHANGED"
)

// 事件来源（source 列）。
const (
	InferServingEventSourceAPI          = "api"
	InferServingEventSourceMQHandler    = "mq_handler"
	InferServingEventSourceRecover      = "recover"
	InferServingEventSourceHousekeeping = "housekeeping"
	InferServingEventSourceHealthPoller = "health_poller"
)

// infer_serving_event.payload JSON 键（HEALTH_CHANGED 等，供 Outbox 序列化 MQ）。
const (
	InferServingEventPayloadKeyHealthStatus = "health_status"
)

// InferServingEventPO 对应表 infer_serving_event。
type InferServingEventPO struct {
	ID                int64          `gorm:"column:id;primaryKey;autoIncrement"`
	TaskID            types.UUID     `gorm:"column:task_id;type:uuid"`
	OccurredAt        time.Time      `gorm:"column:occurred_at"`
	EventCategory     int16          `gorm:"column:event_category"`
	EventType         string         `gorm:"column:event_type;type:varchar(64)"`
	State             *int32         `gorm:"column:state"`
	OngoingStatus     *int32         `gorm:"column:ongoing_status"`
	JobID             *types.UUID    `gorm:"column:job_id;type:uuid"`
	Epoch             *int32         `gorm:"column:epoch"`
	PrevState         *int32         `gorm:"column:prev_state"`
	PrevOngoingStatus *int32         `gorm:"column:prev_ongoing_status"`
	ActorType         *string        `gorm:"column:actor_type;type:varchar(32)"`
	ActorID           *int64         `gorm:"column:actor_id"`
	Source            *string        `gorm:"column:source;type:varchar(32)"`
	CorrelationID     *string        `gorm:"column:correlation_id;type:varchar(64)"`
	Payload           datatypes.JSON `gorm:"column:payload;type:jsonb"`
	PublishedAt       *time.Time     `gorm:"column:published_at"`
}

// TableName GORM 表名。
func (InferServingEventPO) TableName() string {
	return "infer_serving_event"
}
