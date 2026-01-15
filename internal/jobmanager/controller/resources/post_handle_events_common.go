package resources

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type (
	// EventPostHandlerBase (任务资源)事件后处理器基类
	EventPostHandlerBase struct {
		mq mq.PlatformMQ
	}

	// ResourceEventType defines the type of k8s resource event.
	ResourceEventType string

	// ResourceEvent 任务资源事件
	ResourceEvent struct {
		// Type 资源事件的类型
		Type ResourceEventType
		// Job 任务
		Job *domain.Job
		// Resource 关联资源
		Resource k8smeta.Object
		// OldResource 旧的关联资源，对于Updated类型的事件，本字段有效
		OldResource k8smeta.Object
	}

	// EventPostHandler k8s事件后处理器
	EventPostHandler interface {
		// PostHandle 后处理
		PostHandle(event *ResourceEvent)
	}
)

// ResourceEventTypes defines the constants for different resource event types.
const (
	ResourceEventAdded      = "RESOURCE_ADDED"
	ResourceEventUpdated    = "RESOURCE_UPDATED"
	ResourceEventDeleted    = "RESOURCE_DELETED"
	ResourceEventPodAdded   = "POD_ADDED"
	ResourceEventPodUpdated = "POD_UPDATED"
	ResourceEventPodDeleted = "POD_DELETED"
)

// String 返回事件名称
func (r *ResourceEvent) String() string {
	resourceName := ""
	if r.Resource != nil {
		resourceName = r.Resource.GetName()
	}
	return fmt.Sprintf("ResourceEvent[%s,type:%s,name:%s]", r.Job, r.Type, resourceName)
}
