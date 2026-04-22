package resource

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func TestIsAcceleratorResourceName(t *testing.T) {
	tests := []struct {
		res  string
		want bool
	}{
		{types.AccelResourceNameNvidia, true},
		{types.AccelResourceNameIluvatarVCore, true},
		{"nvidia.com/mig-1g.5gb", true},
		{"huawei.com/Ascend910", true},
		{"cambricon.com/mlu", true},
		{"cpu", false},
		{"memory", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isAcceleratorResourceName(tt.res); got != tt.want {
			t.Errorf("isAcceleratorResourceName(%q) = %v, want %v", tt.res, got, tt.want)
		}
	}
}

func TestPodRequestsAccelerator(t *testing.T) {
	q := resource.MustParse("1")
	podGPU := &core.Pod{
		Spec: core.PodSpec{
			Containers: []core.Container{{
				Name: "c",
				Resources: core.ResourceRequirements{
					Requests: core.ResourceList{types.AccelResourceNameNvidia: q},
				},
			}},
		},
	}
	if !podRequestsAccelerator(podGPU) {
		t.Fatal("expected GPU pod to request accelerator")
	}
	podCPU := &core.Pod{
		Spec: core.PodSpec{
			Containers: []core.Container{{
				Name: "c",
				Resources: core.ResourceRequirements{
					Requests: core.ResourceList{core.ResourceCPU: q},
				},
			}},
		},
	}
	if podRequestsAccelerator(podCPU) {
		t.Fatal("expected CPU-only pod to not request accelerator")
	}
}
