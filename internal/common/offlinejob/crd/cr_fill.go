// Package crd provides CRD related functions
package crd

import (
	"fmt"
	"strconv"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// BuildRunPolicy 构建运行策略
func BuildRunPolicy(runPolicy *v1.RunPolicy, queueID string) error {
	if queueID == "" {
		return fmt.Errorf("queueID is empty")
	}

	runPolicy.SchedulingPolicy = &v1.SchedulingPolicy{
		Queue: queueID,
	}

	return nil
}

// BuildMetadata builds metadata for batch jobs
func BuildMetadata(header *pbcommon.Header,
	metadata *metav1.ObjectMeta,
	namespace string,
	jobID string,
	runtimeType string,
	framework string,
	modelSourceName string,
) *metav1.ObjectMeta {
	if header == nil {
		zap.S().Error("[Batch Job] req is nil")
		return nil
	}
	metadata.Name = fmt.Sprintf("train-%s", jobID)
	metadata.Namespace = namespace
	metadata.Labels["aipilot.bjuci.io/id"] = jobID
	metadata.Labels["aipilot.bjuci.io/project"] = header.GetContext().GetProjectId()
	metadata.Labels["aipilot.bjuci.io/user"] = strconv.FormatInt(header.GetUser().GetId(), 10)
	metadata.Labels["aipilot.bjuci.io/runtime-type"] = runtimeType
	metadata.Labels["aipilot.bjuci.io/runtime-name"] = ""
	metadata.Labels["aipilot.bjuci.io/train-framework"] = framework
	if modelSourceName != "" {
		metadata.Labels["aipilot.bjuci.io/model-source"] = modelSourceName
	}

	return metadata
}
