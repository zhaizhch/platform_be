package resources

import (
	"fmt"
	"reflect"

	"gitlab.bjuci.io/platform-be/internal/common/util"
	api "gitlab.bjuci.io/platform-be/internal/jobmanager/controller/types"

	trv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
)

func (rc *resourceController) updateMPIJob(oldObj, newObj interface{}) {
}

func (rc *resourceController) updateTFJob(oldObj, newObj interface{}) {
}

func (rc *resourceController) updatePyTorchJob(oldObj, newObj interface{}) {
	newJob, ok := newObj.(*trv1.PyTorchJob)
	if !ok {
		zap.S().Errorf("newObj is not Job")
		return
	}

	oldJob, ok := oldObj.(*trv1.PyTorchJob)
	if !ok {
		zap.S().Errorf("oldJob is not Job")
		return
	}

	// No need to update if ResourceVersion is not changed
	if newJob.ResourceVersion == oldJob.ResourceVersion {
		zap.S().Infof("No need to update because job is not modified.")
		return
	}

	var newType, oldType trv1.JobConditionType
	newLen := len(newJob.Status.Conditions)
	if newLen > 0 {
		newType = newJob.Status.Conditions[newLen-1].Type
	}

	oldLen := len(oldJob.Status.Conditions)
	if oldLen > 0 {
		oldType = oldJob.Status.Conditions[oldLen-1].Type
	}
	// only update job when status or spec changed
	if reflect.DeepEqual(newJob.Spec, oldJob.Spec) && newType == oldType {
		zap.S().Infof("Job update types is ignored since no update in 'Spec'.")
		return
	}

	jobName := newJob.Name

	jobID, err := util.FetchJobUUIDFromName(jobName)
	if err != nil {
		zap.S().Errorf("Fail to get job id from job<%v>, err:%v", jobName, err)
		return
	}

	req := &api.Request{
		Namespace: newJob.Namespace,
		JobName:   newJob.Name,
		Event:     api.UpdateJobInfoEvent,
		Obj:       newJob,
		JobID:     jobID,
	}
	queue := rc.getWorkerQueue(api.GetJobKeyByReq(req))
	queue.Add(req)
}

func (rc *resourceController) updatePaddleJob(oldObj, newObj interface{}) {
}

func (rc *resourceController) updateJob(oldObj, newObj interface{}) {
	switch newObj.(type) {
	case *trv1.MPIJob:
		rc.updateMPIJob(oldObj, newObj)
	case *trv1.TFJob:
		rc.updateTFJob(oldObj, newObj)
	case *trv1.PyTorchJob:
		rc.updatePyTorchJob(oldObj, newObj)
	case *trv1.PaddleJob:
		rc.updatePaddleJob(oldObj, newObj)
	}
}

func (rc *resourceController) updatePod(oldObj, newObj interface{}) {
}

func getJobName(obj interface{}) (string, string, error) {
	switch newJob := obj.(type) {
	case *trv1.MPIJob:
		return newJob.Namespace, newJob.Name, nil
	case *trv1.TFJob:
		return newJob.Namespace, newJob.Name, nil
	case *trv1.PyTorchJob:
		return newJob.Namespace, newJob.Name, nil
	case *trv1.PaddleJob:
		return newJob.Namespace, newJob.Name, nil
	default:
		return "", "", fmt.Errorf("unsupported job type:%v", obj)
	}
}

func (rc *resourceController) deleteJob(obj interface{}) {
	namespace, jobName, err := getJobName(obj)
	if err != nil {
		zap.S().Errorf("Ignore handle job deleted event, message:%v", err)
		return
	}

	jobID, err := util.FetchJobUUIDFromName(jobName)
	if err != nil {
		zap.S().Errorf("Fail to get job id from job<%v>, err:%v", jobName, err)
		return
	}

	req := &api.Request{
		Namespace: namespace,
		JobName:   jobName,
		JobID:     jobID,
		Event:     api.DeleteJobEvent,
		Obj:       obj,
	}
	queue := rc.getWorkerQueue(api.GetJobKeyByReq(req))
	queue.Add(req)
}
