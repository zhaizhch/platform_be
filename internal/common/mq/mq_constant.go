// Package mq provides the constants for MQ
package mq

const (
	// DefaultTopicExchangeName 默认的Topic Exchange名称
	DefaultTopicExchangeName = "platform.topic"

	// RoutingKeyJobManagerInfer 是JM发送的推理服务的消息RoutingKey
	RoutingKeyJobManagerInfer = "JobManager.Infer"
	// RoutingKeyJobManagerTraining 是JM发送的训练任务的消息RoutingKey
	RoutingKeyJobManagerTraining = "JobManager.Training"
	// RoutingKeyJobManagerOfflineInfer 是JM发送的离线推理的消息RoutingKey
	RoutingKeyJobManagerOfflineInfer = "JobManager.BatchJob.OfflineInfer"
	// RoutingKeyJobManagerDatasetPreprocess 是JM发送的数据集预处理的消息RoutingKey
	RoutingKeyJobManagerDatasetPreprocess = "JobManager.BatchJob.DatasetPreprocess"
)
