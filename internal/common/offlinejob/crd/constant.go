// Package crd provide crd constant
package crd

// JobVolumeNameConst 任务卷名称常量
const (
	// JobDatasetsPath 训练任务数据集挂载路径 容器内
	JobDatasetsPath = "datasets"

	// JobModelPath 训练任务模型挂载路径 容器内
	JobModelPath = "model"

	// JobResultPath 训练任务结果挂载路径 容器内
	JobResultPath = "result"
)
