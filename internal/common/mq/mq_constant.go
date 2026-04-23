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
	// RoutingKeyJobManagerImageSave 是JM发送的镜像保存任务的消息RoutingKey
	RoutingKeyJobManagerImageSave = "JobManager.BatchJob.ImageSave"
	// RoutingKeyJobManagerDatasetPreprocess 是JM发送的数据集预处理的消息RoutingKey
	RoutingKeyJobManagerDatasetPreprocess = "JobManager.BatchJob.DatasetPreprocess"
	// RoutingKeyServingManagerStateEventData ServingManager STATE Outbox，task_type=200（内部数据标注 APP）
	RoutingKeyServingManagerStateEventData = "ServingManager.StateEvent.Data"
	// RoutingKeyServingManagerStateEventWorkspace ServingManager STATE Outbox，task_type=210（Jupyter/工作区类 APP）
	RoutingKeyServingManagerStateEventWorkspace = "ServingManager.StateEvent.Workspace"
	// RoutingKeyServingManagerStateEventAgent ServingManager STATE Outbox，task_type=301（Agent）
	RoutingKeyServingManagerStateEventAgent = "ServingManager.StateEvent.Agent"
	// RoutingKeyServingManagerInferServingState 其它 task_type（如 300/302 ）
	RoutingKeyServingManagerInferServingState = "ServingManager.InferServingState"
	// HeaderKeyMessageType MQ消息类型header键，用于标识消息的proto类型
	HeaderKeyMessageType = "x-message-type"
	// MessageTypeServingOperation 在线推理内部通信用的消息类型
	MessageTypeServingOperation = "ServingOperation"
	// MessageTypeInferServingStateEvent Outbox 投递的 InferServingStateEvent（protobuf）
	MessageTypeInferServingStateEvent = "InferServingStateEvent"
)
