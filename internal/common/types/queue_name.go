// Package types 用于定义所有的MQ 队列名称
package types

// TrainQueueName is the name of the RabbitMQ queue for training tasks
const TrainQueueName = "train_task_queue"

// BatchJobQueueName is the name of the RabbitMQ queue for inference tasks
const BatchJobQueueName = "Batch_job_queue"

// WorkspaceQueueName is the name of the RabbitMQ queue for workspace tasks
const WorkspaceQueueName = "workspace_task_queue"
