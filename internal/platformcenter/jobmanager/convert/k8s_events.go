package convert

import (
	corepb "gitlab.bjuci.io/platform-be/proto/k8s.io/api/core/v1"
	metapb "gitlab.bjuci.io/platform-be/proto/k8s.io/apimachinery/pkg/apis/meta/v1"

	"google.golang.org/protobuf/proto"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// PodEvent 将 client-go 返回的 core/v1 Event 转为 API 层使用的 protobuf Event。
func PodEvent(event *corev1.Event) *corepb.Event {
	if event == nil {
		return nil
	}
	return &corepb.Event{
		Metadata: objectMetaToPB(&event.ObjectMeta),
		// InvolvedObject:      objectReferenceToPB(&event.InvolvedObject),
		Reason:  proto.String(event.Reason),
		Message: proto.String(event.Message),
		// Source:              eventSourceToPB(&event.Source),
		FirstTimestamp: metav1TimeToPB(event.FirstTimestamp),
		LastTimestamp:  metav1TimeToPB(event.LastTimestamp),
		Count:          proto.Int32(event.Count),
		Type:           proto.String(event.Type),
		EventTime:      microTimeToPB(event.EventTime),
		// Series:              coreEventSeriesToPB(event.Series),
		Action: proto.String(event.Action),
		// Related:             objectReferencePtrToPB(event.Related),
		// ReportingComponent:  proto.String(event.ReportingController),
		// ReportingInstance:   proto.String(event.ReportingInstance),
	}
}

// PodEvents 将 Event 列表转为 protobuf 列表。
func PodEvents(events []corev1.Event) []*corepb.Event {
	if len(events) == 0 {
		return nil
	}
	out := make([]*corepb.Event, len(events))
	for i := range events {
		out[i] = PodEvent(&events[i])
	}
	return out
}

func microTimeToPB(t metav1.MicroTime) *metapb.MicroTime {
	pt := &t
	if pt.IsZero() {
		return nil
	}
	return &metapb.MicroTime{
		Seconds: proto.Int64(pt.Unix()),
		Nanos:   proto.Int32(int32(pt.Nanosecond())), //nolint:gosec // nanoseconds fit in int32
	}
}

func metav1TimeToPB(t metav1.Time) *metapb.Time {
	pt := &t
	if pt.IsZero() {
		return nil
	}
	return &metapb.Time{
		Seconds: proto.Int64(pt.Unix()),
		Nanos:   proto.Int32(int32(pt.Nanosecond())), //nolint:gosec // nanoseconds fit in int32
	}
}

func objectMetaToPB(om *metav1.ObjectMeta) *metapb.ObjectMeta {
	out := &metapb.ObjectMeta{
		// Name:                       proto.String(om.Name),
		// GenerateName:               proto.String(om.GenerateName),
		// Namespace:                  proto.String(om.Namespace),
		// SelfLink:                   proto.String(om.SelfLink),
		// Uid:                        proto.String(string(om.UID)),
		// ResourceVersion:            proto.String(om.ResourceVersion),
		// Generation:                 proto.Int64(om.Generation),
		CreationTimestamp: metav1TimeToPB(om.CreationTimestamp),
		// DeletionGracePeriodSeconds: optionalInt64Ptr(om.DeletionGracePeriodSeconds),
		// Labels:                     cloneStringMap(om.Labels),
		// Annotations:                cloneStringMap(om.Annotations),
		// Finalizers:                 append([]string(nil), om.Finalizers...),
		// OwnerReferences:            ownerReferencesToPB(om.OwnerReferences),
		// ManagedFields:              managedFieldsToPB(om.ManagedFields),
	}
	return out
}
