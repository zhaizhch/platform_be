package types

import (
	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// JobID job-id
type JobID = UUID

// QueueID queue_id
type QueueID = UUID

// QuotaID quota_id
type QuotaID = UUID

// Namespace is user working namespace TODO：need change ns later
var Namespace = "ai"

// SupportedJobGroupVersionResource are supported job TODO: need change type later
var SupportedJobGroupVersionResource = []schema.GroupVersionResource{
	v1.SchemeGroupVersion.WithResource(v1.MPIJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.TFJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.PyTorchJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.PaddleJobPlural)}

const (
	// BJUCILabelPostfix is general BJUCI label postfix
	BJUCILabelPostfix string = ".bjuci.com.cn/"
	// JobHeadLabel is job label head
	JobHeadLabel = "job" + BJUCILabelPostfix
	// JobTypeLabel is job type label
	JobTypeLabel = JobHeadLabel + "type"
	// JobNameLabel is job name label
	JobNameLabel = JobHeadLabel + "name"
)

type JobPriority = string

const (
	// High priority
	High JobPriority = "high"
	// Medium priority
	Medium JobPriority = "medium"
	// Low priority
	Low JobPriority = "low"
)

type State int32

const (
	// Pending state
	Pending State = 0
	// Running state
	Running State = 1
	// Succeed state
	Succeed State = 2
	// Failed state
	Failed State = 3
	// Cancelled state
	Cancelled State = 4
	// Starting state
	Starting State = 5
	// Scheduling state
	Scheduling State = 6
)

// OwnerType 资源所有者类型
type OwnerType int

const (
	OwnerTypeUser         OwnerType = iota + 1 // 用户
	OwnerTypeProject                           // 项目
	OwnerTypeOrganization                      // 组织
	OwnerTypePlatform                          // 平台
)
