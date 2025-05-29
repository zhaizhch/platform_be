package resources

import (
	"fmt"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"

	trv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestUpdatePyTorchJob(t *testing.T) {
	cache.SetFakeInstance()
	resController := &resourceController{}
	opt := &framework.ControllerOption{
		ResourceClient: &client.FakeResourceClient{
			StartInformer: true,
		},
		WorkerNum: 2,
	}
	_ = resController.Initialize(opt)

	jobID := types.MustParseUUID("12438ef2-825c-4320-abde-c9352c9f08d7")

	originalJob := &trv1.PyTorchJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "ft-20250527073544-12438ef2-825c-4320-abde-c9352c9f08d7",
			ResourceVersion: "test1",
		},
		Status: trv1.JobStatus{
			Conditions: []trv1.JobCondition{
				{
					Type: trv1.JobCreated,
				},
			},
		},
	}

	newJob := &trv1.PyTorchJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "ft-20250527073544-12438ef2-825c-4320-abde-c9352c9f08d7",
			ResourceVersion: "test2",
		},
		Status: trv1.JobStatus{
			Conditions: []trv1.JobCondition{
				{
					Type: trv1.JobCreated,
				},
				{
					Type: trv1.JobRunning,
				},
			},
		},
	}

	resController.updateJob(originalJob, newJob)

	queue := resController.getWorkerQueue(fmt.Sprintf("%s/%s", "", "ft-20250527073544-12438ef2-825c-4320-abde-c9352c9f08d7"))
	assert.Equal(t, queue.Len(), 1)
	obj, shutdown := queue.Get()
	assert.True(t, !shutdown)
	req := obj
	assert.Equal(t, req.JobID, jobID)
	jobInfo := req.Obj.(*trv1.PyTorchJob)
	assert.Equal(t, jobInfo.Status.Conditions[len(jobInfo.Status.Conditions)-1].Type, trv1.JobRunning)
}
