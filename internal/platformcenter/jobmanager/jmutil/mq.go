// Package jmutil 是任务管理工具包
package jmutil

import (
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// NotifyJobState 通知任务状态事件
func NotifyJobState(mqClient mq.PlatformMQ, job *domain.Job) error {
	state := commonpb.JobState(commonpb.JobState_value[string(job.Status.State)])
	event := &commonpb.JobEvent{
		Type:            commonpb.JobEventType_STATE,
		JobId:           job.ID.String(),
		WorkloadId:      job.Metadata.WorkloadID.String(),
		WorkloadType:    commonpb.WorkloadType(commonpb.WorkloadType_value[string(job.Metadata.WorkloadType)]),
		JobState:        &state,
		JobStateReason:  &job.Status.StateReason,
		JobStateMessage: &job.Status.StateMessage,
		PublishedAt:     timestamppb.Now(),
	}
	return sendJobEvent(mqClient, event)
}

func sendJobEvent(mqClient mq.PlatformMQ, event *commonpb.JobEvent) error {
	if mqClient == nil {
		return nil
	}
	msgBytes, err := proto.Marshal(event)
	if err != nil {
		return err
	}

	routingKey := ""
	switch event.WorkloadType {
	case commonpb.WorkloadType_INFER,
		commonpb.WorkloadType_APP_GENERAL,
		commonpb.WorkloadType_APP_WORKSPACE,
		commonpb.WorkloadType_APP_LABELSTUDIO:
		routingKey = mq.RoutingKeyJobManagerInfer
	case commonpb.WorkloadType_TRAINING:
		routingKey = mq.RoutingKeyJobManagerTraining
	case commonpb.WorkloadType_TRAINING_FT:
		routingKey = mq.RoutingKeyJobManagerTraining
	case commonpb.WorkloadType_BATCH_INFER:
		routingKey = mq.RoutingKeyJobManagerOfflineInfer
	case commonpb.WorkloadType_DS_PREPROCESS:
		routingKey = mq.RoutingKeyJobManagerDatasetPreprocess
	case commonpb.WorkloadType_IMAGE_SAVE:
		routingKey = mq.RoutingKeyJobManagerImageSave
	}

	err = mqClient.Publish(
		mq.DefaultTopicExchangeName,
		routingKey,
		msgBytes,
		nil,
	)

	return err
}

// NotifyJobReplicas 通知任务复本事件
func NotifyJobReplicas(mqClient mq.PlatformMQ, job *domain.Job) error {
	readyReplicas := job.Status.ReadyReplicas
	event := &commonpb.JobEvent{
		Type:          commonpb.JobEventType_REPLICAS,
		JobId:         job.ID.String(),
		WorkloadId:    job.Metadata.WorkloadID.String(),
		WorkloadType:  commonpb.WorkloadType(commonpb.WorkloadType_value[string(job.Metadata.WorkloadType)]),
		ReadyReplicas: &readyReplicas,
		ReplicaStatus: convert.ReplicaStatus(job.Status.ReplicaStatus),
		PublishedAt:   timestamppb.Now(),
	}
	return sendJobEvent(mqClient, event)
}

// NotifyJobStateAsync 异步发送任务状态消息
// 本方法的实现，只用到了retryhandler的线程池的功能，而没有用到其重试功能
// 因为底层的RabbitMQ.Publish已经实现了全局的重试
func NotifyJobStateAsync(mqClient mq.PlatformMQ, job *domain.Job) {
	retryhandler.AddReq(retryhandler.Apply(func() error {
		return NotifyJobState(mqClient, job)
	},
		retryhandler.Key(job.String()),
		retryhandler.RetryIf(func(err1 error) bool {
			zap.S().Errorf("NotifyJobStateAsync %s %s failed: %v", job, job.Status.State, err1)
			return false
		}),
		retryhandler.AfterSucceed(func() {
			zap.S().Infof("NotifyJobStateAsync %s ok, state: %s, reason: %s, message: %s", job, job.Status.State,
				job.Status.StateReason, job.Status.StateMessage)
		}),
	))
}

// NotifyJobReplicasAsync 异步发送任务复本消息
// 本方法的实现，只用到了retryhandler的线程池的功能，而没有用到其重试功能
// 因为底层的RabbitMQ.Publish已经实现了全局的重试
func NotifyJobReplicasAsync(mqClient mq.PlatformMQ, job *domain.Job) {
	retryhandler.AddReq(retryhandler.Apply(func() error {
		return NotifyJobReplicas(mqClient, job)
	},
		retryhandler.Key(job.String()),
		retryhandler.RetryIf(func(err1 error) bool {
			zap.S().Errorf("NotifyJobReplicasAsync %s %s failed: %v", job, job.Status.State, err1)
			return false
		}),
		retryhandler.AfterSucceed(func() {
			zap.S().
				Infof("NotifyJobReplicasAsync %s ok, replicas: %v, details: %+v", job, job.Status.ReadyReplicas, job.Status.ReplicaStatus)
		}),
	))
}
