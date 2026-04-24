package service

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	commonmq "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"gorm.io/datatypes"
)

func TestInferServingNormalizedOutboxBatch(t *testing.T) {
	assert.Equal(t, 200, inferServingNormalizedOutboxBatch(0))
	assert.Equal(t, 200, inferServingNormalizedOutboxBatch(-1))
	assert.Equal(t, 50, inferServingNormalizedOutboxBatch(50))
}

func TestInferServingNormalizedOutboxPoll(t *testing.T) {
	assert.Equal(t, time.Second, inferServingNormalizedOutboxPoll(0))
	assert.Equal(t, time.Second, inferServingNormalizedOutboxPoll(-1))
	assert.Equal(t, 5*time.Second, inferServingNormalizedOutboxPoll(5*time.Second))
}

func TestInferServingNormalizedPurgeParams(t *testing.T) {
	assert.Equal(t, 5000, inferServingNormalizedPurgeBatch(0))
	assert.Equal(t, 100, inferServingNormalizedPurgeBatch(100))

	assert.Equal(t, time.Hour, inferServingNormalizedPurgeInterval(0))
	assert.Equal(t, 10*time.Minute, inferServingNormalizedPurgeInterval(10*time.Minute))

	assert.Equal(t, 90, inferServingNormalizedRetentionDays(0))
	assert.Equal(t, 30, inferServingNormalizedRetentionDays(30))

	assert.Equal(t, 0, inferServingNormalizedGraceDays(-1))
	assert.Equal(t, 7, inferServingNormalizedGraceDays(7))
}

func TestInferServingPostgresDSN(t *testing.T) {
	dsn := inferServingPostgresDSN(&config.DBConfig{
		Host:     "db.example",
		Port:     "5432",
		User:     "u",
		Password: "p",
		DBName:   "app",
	})
	assert.Equal(t, "host=db.example port=5432 user=u password=p dbname=app sslmode=disable", dsn)
}

func TestIsSafePgListenChannel(t *testing.T) {
	assert.False(t, isSafePgListenChannel(""))
	assert.False(t, isSafePgListenChannel("Infer_Event"))
	assert.True(t, isSafePgListenChannel("a"))
	assert.True(t, isSafePgListenChannel("infer_serving_event_outbox"))
	assert.False(t, isSafePgListenChannel(string(make([]byte, 64))))
}

func TestInferServingStateRoutingKeyForTaskType(t *testing.T) {
	cases := []struct {
		tt       int32
		expected string
	}{
		{int32(api.ServingTaskTypeAppInternalDataLabel), commonmq.RoutingKeyServingManagerStateEventData},
		{int32(api.ServingTaskTypeAppInternalJupyter), commonmq.RoutingKeyServingManagerStateEventWorkspace},
		{int32(api.ServingTaskTypeAppAgent), commonmq.RoutingKeyServingManagerStateEventAgent},
		{int32(api.ServingTaskTypeInference), commonmq.RoutingKeyServingManagerInferServingState},
		{int32(api.ServingTaskTypeAppMCPServer), commonmq.RoutingKeyServingManagerInferServingState},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, inferServingStateRoutingKeyForTaskType(c.tt), "task_type=%d", c.tt)
	}
}

func TestInferServingOutboxSkipMQIfSendingOngoing(t *testing.T) {
	sending := int32(api.ServingOngoingStatusSending)
	pending := int32(api.ServingOngoingStatusPending)
	assert.False(t, inferServingOutboxSkipMQIfSendingOngoing(nil))
	assert.False(t, inferServingOutboxSkipMQIfSendingOngoing(&api.InferServingEventPO{}))
	assert.True(t, inferServingOutboxSkipMQIfSendingOngoing(&api.InferServingEventPO{OngoingStatus: &sending}))
	assert.False(t, inferServingOutboxSkipMQIfSendingOngoing(&api.InferServingEventPO{OngoingStatus: &pending}))
	assert.False(t, inferServingOutboxSkipMQIfSendingOngoing(&api.InferServingEventPO{
		EventType:     api.InferServingEventTypeHealthChanged,
		OngoingStatus: &sending,
	}))
}

func TestInferServingStateEventProto(t *testing.T) {
	taskID := types.NewUUID()
	ts := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	state := int32(7)
	ongoing := int32(2)
	src := api.InferServingEventSourceAPI
	row := &api.InferServingEventPO{
		ID:            1001,
		TaskID:        taskID,
		OccurredAt:    ts,
		State:         &state,
		OngoingStatus: &ongoing,
		Source:        &src,
	}

	ev, err := inferServingStateEventProto(row, int32(api.ServingTaskTypeInference))
	require.NoError(t, err)
	require.NotNil(t, ev)
	assert.Equal(t, int64(1001), ev.EventId)
	assert.Equal(t, taskID.String(), ev.TaskId)
	assert.Equal(t, state, ev.State)
	assert.Equal(t, ongoing, ev.OngoingStatus)
	assert.Equal(t, api.InferServingEventSourceAPI, ev.Source)
	require.NotNil(t, ev.TaskType)
	assert.Equal(t, int32(api.ServingTaskTypeInference), *ev.TaskType)
	assert.NotNil(t, ev.OccurredAt)

	raw, err := proto.Marshal(ev)
	require.NoError(t, err)
	var back pb.InferServingStateEvent
	require.NoError(t, proto.Unmarshal(raw, &back))
	assert.Equal(t, ev.EventId, back.EventId)
	assert.Equal(t, ev.TaskId, back.TaskId)
}

func TestInferServingStateEventProtoNilRow(t *testing.T) {
	_, err := inferServingStateEventProto(nil, 0)
	require.Error(t, err)
}

func TestInferServingStateEventProtoHealthPayload(t *testing.T) {
	taskID := types.NewUUID()
	ts := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	state := int32(4)
	ongoing := int32(1)
	src := api.InferServingEventSourceHealthPoller
	row := &api.InferServingEventPO{
		ID:            42,
		TaskID:        taskID,
		OccurredAt:    ts,
		State:         &state,
		OngoingStatus: &ongoing,
		EventType:     api.InferServingEventTypeHealthChanged,
		Source:        &src,
		Payload:       datatypes.JSON(`{"health_status":3}`),
	}

	ev, err := inferServingStateEventProto(row, int32(api.ServingTaskTypeAppGeneral))
	require.NoError(t, err)
	require.NotNil(t, ev)
	require.NotNil(t, ev.HealthStatus)
	assert.Equal(t, int32(3), *ev.HealthStatus)
}

// TestInferServingStateEvent_FakeMQPublishConsume：先订阅再发布，验证 Outbox 侧会用到的 exchange / routingKey / header 与 payload 在 FakeMQ 里可端到端递送。
func TestInferServingStateEvent_FakeMQPublishConsume(t *testing.T) {
	fmq := commonmq.NewFakeMQ()
	t.Cleanup(func() { _ = fmq.Close() })

	const queueName = "test_infer_serving_state"
	routingKey := commonmq.RoutingKeyServingManagerInferServingState

	received := make(chan []byte, 1)
	handler := func(body []byte, _ map[string]interface{}) error {
		received <- body
		return nil
	}
	require.NoError(t, fmq.ConsumeTopic(queueName, routingKey, handler))

	taskID := types.NewUUID()
	ts := time.Date(2026, 4, 13, 10, 0, 0, 0, time.UTC)
	st := int32(3)
	row := &api.InferServingEventPO{
		ID:         99,
		TaskID:     taskID,
		OccurredAt: ts,
		State:      &st,
	}
	src := "ut"
	row.Source = &src

	ev, err := inferServingStateEventProto(row, int32(api.ServingTaskTypeAppGeneral))
	require.NoError(t, err)
	payload, err := proto.Marshal(ev)
	require.NoError(t, err)

	headers := map[string]interface{}{
		commonmq.HeaderKeyMessageType: commonmq.MessageTypeInferServingStateEvent,
	}
	require.NoError(t, fmq.PublishConfirmed(
		commonmq.DefaultTopicExchangeName,
		routingKey,
		payload,
		headers,
	))

	var body []byte
	select {
	case body = <-received:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for FakeMQ consumer")
	}

	var out pb.InferServingStateEvent
	require.NoError(t, proto.Unmarshal(body, &out))
	assert.Equal(t, int64(99), out.EventId)
	assert.Equal(t, taskID.String(), out.TaskId)
	require.NotNil(t, out.TaskType)
	assert.Equal(t, int32(api.ServingTaskTypeAppGeneral), *out.TaskType)
}
