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
	// RoutingKeyServingManagerScaleOperation 是ServingManager内部扩缩容操作的消息RoutingKey
	// 用于非leader节点通知leader节点执行扩缩容操作
	RoutingKeyServingManagerScaleOperation = "ServingManager.ScaleOperation"
	// RoutingKeyServingManagerInferServingState ServingManager 出站 infer_serving 状态快照（Outbox）
	RoutingKeyServingManagerInferServingState = "ServingManager.InferServingState"

	// HeaderKeyMessageType MQ消息类型header键，用于标识消息的proto类型
	HeaderKeyMessageType = "x-message-type"
	// MessageTypeServingOperation 在线推理内部通信用的消息类型
	MessageTypeServingOperation = "ServingOperation"
	// MessageTypeInferServingStateEvent Outbox 投递的 InferServingStateEvent（protobuf）
	MessageTypeInferServingStateEvent = "InferServingStateEvent"
)
