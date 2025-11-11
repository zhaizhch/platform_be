package client

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/sirupsen/logrus"
	apiv1 "k8s.io/api/core/v1"
	v1 "k8s.io/api/scheduling/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
)

// CreatePriority create priority class
func (rc *resourceClient) CreatePriority(name string,
	value int32,
) (*v1.PriorityClass, error) {
	policy := apiv1.PreemptLowerPriority
	return rc.kubeClient.SchedulingV1().PriorityClasses().Create(
		context.TODO(),
		&v1.PriorityClass{
			ObjectMeta: metav1.ObjectMeta{
				Name: name,
				Labels: map[string]string{
					types.PriorityNameLabel: name,
				},
			},
			Value:            value,
			PreemptionPolicy: &policy,
		},
		metav1.CreateOptions{})
}

// ListPriority list priority
func (rc *resourceClient) ListPriority() (map[string]*v1.PriorityClass, error) {
	req, err := labels.NewRequirement(types.PriorityNameLabel, selection.Exists, []string{})
	if err != nil {
		logrus.Fatalf("error %s, bad requirement", err.Error())
		return nil, err
	}

	result, err := rc.kubeClient.SchedulingV1().PriorityClasses().List(context.TODO(), metav1.ListOptions{
		LabelSelector: labels.NewSelector().Add(*req).String(),
	})
	if err != nil {
		return nil, err
	}

	priorities := make(map[string]*v1.PriorityClass)
	for index := range result.Items {
		item := &result.Items[index]
		priorities[item.Name] = item
	}

	return priorities, nil
}
