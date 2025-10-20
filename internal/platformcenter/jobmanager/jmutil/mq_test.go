package jmutil

import (
	"context"
	"os"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/proto"
	"k8s.io/apimachinery/pkg/util/wait"
)

var (
	ctx context.Context
)

// 全局初始化
func TestMain(m *testing.M) {
	ctx = context.Background()
	setupControllers()

	exitCode := m.Run()
	os.Exit(exitCode)
}

func setupControllers() {
	_ = retryhandler.GetInstance().Initialize(&framework.ControllerOption{})
	retryhandler.GetInstance().Run(wait.NeverStop)
}

func setupMQ() mq.PlatformMQ {
	testMQ := mq.NewFakeMQ()
	return testMQ
}

func oneJobWithStatus() *domain.Job {
	return &domain.Job{
		BaseModel: types.BaseModel{ID: types.NewUUID()},
		Metadata: domain.JobMeta{
			WorkloadID:   types.NewUUID(),
			WorkloadType: domain.WorkloadTypeBatchInfer,
		},
		Status: domain.JobStatus{
			State:         domain.JobStateStarting,
			ReadyReplicas: 3,
		},
	}
}

func TestNotifyJobStateAsync(t *testing.T) {
	testMQ := setupMQ()
	NotifyJobStateAsync(testMQ, oneJobWithStatus())
	assertF := func(event *commonpb.JobEvent) bool {
		return *event.JobState == commonpb.JobState_STARTING
	}
	testMQ.Consume("", func(b []byte) error {
		consumeTestJobMsg(t, b, assertF)
		_ = testMQ.Close()
		return nil
	})
}

func TestNotifyJobState(t *testing.T) {
	testMQ := setupMQ()
	defer testMQ.Close()

	assertF := func(event *commonpb.JobEvent) bool {
		return *event.JobState == commonpb.JobState_STARTING
	}
	testMQ.Consume("", func(b []byte) error {
		consumeTestJobMsg(t, b, assertF)
		return nil
	})

	err := NotifyJobState(testMQ, oneJobWithStatus())
	assert.Nil(t, err)
}

func consumeTestJobMsg(t *testing.T, msg []byte, assertF func(event *commonpb.JobEvent) bool) {
	var jobEvent commonpb.JobEvent
	err := proto.Unmarshal(msg, &jobEvent)
	assert.Nil(t, err)
	assert.True(t, assertF(&jobEvent))
}

func TestNotifyJobReplicasAsync(t *testing.T) {
	testMQ := setupMQ()
	NotifyJobReplicasAsync(testMQ, oneJobWithStatus())
	assertF := func(event *commonpb.JobEvent) bool {
		return *event.ReadyReplicas == 3
	}
	testMQ.Consume("", func(b []byte) error {
		consumeTestJobMsg(t, b, assertF)
		_ = testMQ.Close()
		return nil
	})
}

func TestNotifyJobReplicas(t *testing.T) {
	testMQ := setupMQ()
	defer testMQ.Close()

	assertF := func(event *commonpb.JobEvent) bool {
		return *event.ReadyReplicas == 3
	}
	testMQ.Consume("", func(b []byte) error {
		consumeTestJobMsg(t, b, assertF)
		return nil
	})

	err := NotifyJobReplicas(testMQ, oneJobWithStatus())
	assert.Nil(t, err)
}
