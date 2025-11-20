// Package types package types provide some constant
package types

// JobVolumeNameConst 任务卷名称常量
const (
	// DatasetsVolumeName 任务卷名称
	DatasetsVolumeName = "dataset-volume"

	// ModelVolumeName 模型卷名称
	ModelVolumeName = "model-volume"

	// ModelResultVolumeName 模型结果存储地址
	ModelResultVolumeName = "model-result-volume"

	// SecretVolumeName 密钥卷名称
	SecretVolumeName = "secret-volume"

	// SecretKeyName 密钥卷Key名称
	SecretKeyName = "task_token"

	// DatasetsWorkspacePath 模型结果存储地址挂载路径
	DatasetsWorkspacePath = "/workspace/datasets/"

	// ModelWorkspacePath 模型卷挂载路径
	ModelWorkspacePath = "/workspace/model/"

	// ModelResultWorkspacePath 模型结果存储地址挂载路径
	ModelResultWorkspacePath = "/workspace/model-result/"

	// StorageProtocolPVC 存储协议
	StorageProtocolPVC = "pvc"

	// StorageProtocolHostPath 存储协议
	StorageProtocolHostPath = "hostpath"

	// JobOutputPath 训练任务结果输出路径
	JobOutputPath = "/model_result/"

	// SharedMemoryVolumeName 共享内存卷名称
	SharedMemoryVolumeName = "dshm"

	// SharedMemoryMountPath 共享内存挂载路径
	SharedMemoryMountPath = "/dev/shm"

	// SharedMemoryDefaultSize 共享内存大小
	SharedMemoryDefaultSize = 1024 * 1024 * 1024
)
