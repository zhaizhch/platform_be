package jmutil

import (
	"context"
	"os"
	"reflect"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/proto"
	"k8s.io/apimachinery/pkg/util/wait"
)

var ctx context.Context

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
			ReplicaStatus: types.ReplicaStatus{
				RoleStatuses: []types.RoleStatus{
					{
						Name:          "test-p",
						ReadyReplicas: 1,
					},
					{
						Name:          "test-d",
						ReadyReplicas: 2,
					},
				},
			},
		},
	}
}

func TestNotifyJobStateAsync(t *testing.T) {
	testMQ := setupMQ()
	NotifyJobStateAsync(testMQ, oneJobWithStatus())
	assertF := func(event *commonpb.JobEvent) bool {
		return *event.JobState == commonpb.JobState_STARTING
	}
	testMQ.Consume("", func(b []byte, headers map[string]interface{}) error {
		_ = headers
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
	testMQ.Consume("", func(b []byte, headers map[string]interface{}) error {
		_ = headers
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
	testMQ.Consume("", func(b []byte, headers map[string]interface{}) error {
		_ = headers
		consumeTestJobMsg(t, b, assertJobReplicas)
		_ = testMQ.Close()
		return nil
	})
}

func assertJobReplicas(event *commonpb.JobEvent) bool {
	if *event.ReadyReplicas != 3 {
		return false
	}
	desiredJob := oneJobWithStatus()
	desired := convert.ReplicaStatus(desiredJob.Status.ReplicaStatus)
	return reflect.DeepEqual(desired, event.ReplicaStatus)
}

func TestNotifyJobReplicas(t *testing.T) {
	testMQ := setupMQ()
	defer testMQ.Close()

	testMQ.Consume("", func(b []byte, headers map[string]interface{}) error {
		_ = headers
		consumeTestJobMsg(t, b, assertJobReplicas)
		return nil
	})

	err := NotifyJobReplicas(testMQ, oneJobWithStatus())
	assert.Nil(t, err)
}
