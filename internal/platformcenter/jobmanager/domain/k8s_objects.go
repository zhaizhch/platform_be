package domain

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"

	// orchest "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
	kubeflow "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/pkg/errors"
	autoscaling "github.com/vllm-project/aibrix/api/autoscaling/v1alpha1"
	"go.uber.org/zap"
	k8sapps "k8s.io/api/apps/v1"
	k8sbatch "k8s.io/api/batch/v1"
	k8score "k8s.io/api/core/v1"
	volcano "volcano.sh/apis/pkg/apis/batch/v1alpha1"
)

type (
	WrappedK8sObjects []WrappedK8sObject

	// 封装的k8s对象
	WrappedK8sObject struct {
		// 类型
		Type JobK8sObjectType
		// 是否核心对象
		IsCrucial bool
		// 对象实体
		K8sObject any `json:"-"`
		// 对象jsonString
		K8sObjectBytes []byte
	}

	// 任务k8s对象类型
	JobK8sObjectType string
)

// 任务操作类型
const (
	JobK8sObjectTypeUnspecified = "UNSPECIFIED"
	JobK8sObjectTypePod         = "POD"
	JobK8sObjectTypeDeployment  = "DEPLOYMENT"
	JobK8sObjectTypeSecret      = "SECRET"
	JobK8sObjectTypeService     = "SVC"
	JobK8sObjectTypeJob         = "JOB"

	JobK8sObjectTypeVolcanoJob      = "VOLCANO_JOB"
	JobK8sObjectTypePytorchJob      = "PYTORCH_JOB"
	JobK8sObjectTypeTfJob           = "TF_JOB"
	JobK8sObjectTypeMpiJob          = "MPI_JOB"
	JobK8sObjectTypeRayClusterFleet = "RAY_CLUSTER_FLEET"
	JobK8sObjectTypePodAutoScaler   = "POD_AUTOSCALER"
	JobK8sObjectTypeStormService    = "STORM_SERVICE"
	JobK8sObjectTypeHttpRouter      = "HTTP_ROUTER"
)

func NewJobK8sObjectTemplate(objType JobK8sObjectType) (any, error) {
	var template any
	switch objType {
	case JobK8sObjectTypePod:
		template = &k8score.Pod{}
	case JobK8sObjectTypeDeployment:
		template = &k8sapps.Deployment{}
	case JobK8sObjectTypeSecret:
		template = &k8score.Secret{}
	case JobK8sObjectTypeService:
		template = &k8score.Service{}
	case JobK8sObjectTypeJob:
		template = &k8sbatch.Job{}
	case JobK8sObjectTypeVolcanoJob:
		template = &volcano.Job{}
	case JobK8sObjectTypePytorchJob:
		template = &kubeflow.PyTorchJob{}
	case JobK8sObjectTypeTfJob:
		template = &kubeflow.TFJob{}
	case JobK8sObjectTypeMpiJob:
		template = &kubeflow.MPIJob{}
	// case JobK8sObjectTypeRayClusterFleet:
	// 	template = &orchest.RayClusterFleet{}
	case JobK8sObjectTypePodAutoScaler:
		template = &autoscaling.PodAutoscaler{}
	case JobK8sObjectTypeStormService:
		// todo
	case JobK8sObjectTypeHttpRouter:
		// todo
	default:
		return nil, errors.Errorf("unsupported JobK8sObjectType:%v", objType)
	}
	return template, nil
}

func MustNewWrappedK8sObject(objType JobK8sObjectType, isCrucial bool, bytes []byte) WrappedK8sObject {
	wobj, err := NewWrappedK8sObject(objType, isCrucial, bytes)
	if err != nil {
		zap.S().Errorf("MustNewWrappedK8sObject failed:%v", err)
		panic(err)
	}
	return wobj
}

func NewWrappedK8sObject(objType JobK8sObjectType, isCrucial bool, bytes []byte) (WrappedK8sObject, error) {
	obj, err := NewJobK8sObjectTemplate(objType)
	if err != nil {
		return WrappedK8sObject{}, err
	}
	if err := json.Unmarshal(bytes, obj); err != nil {
		return WrappedK8sObject{}, err
	}
	return WrappedK8sObject{
		Type:           objType,
		IsCrucial:      isCrucial,
		K8sObject:      obj,
		K8sObjectBytes: bytes,
	}, nil
}

var _ sql.Scanner = new(WrappedK8sObjects)
var _ driver.Value = new(WrappedK8sObjects)

// Scan scan value into Jsonb, implements sql.Scanner interface
func (objs *WrappedK8sObjects) Scan(value interface{}) error {
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New(fmt.Sprint("Failed to cast WrappedK8sObjects value:", value))
	}
	if len(bytes) == 0 {
		return nil
	}

	result := make([]WrappedK8sObject, 0)
	err := json.Unmarshal(bytes, &result)
	if err != nil {
		return errors.New(fmt.Sprint("Failed to unmarshal WrappedK8sObjects value:", value))
	}
	for i := range result {
		if result[i], err = NewWrappedK8sObject(result[i].Type, result[i].IsCrucial, result[i].K8sObjectBytes); err != nil {
			return errors.New(fmt.Sprint("Failed to NewWrappedK8sObject value:", result[i].K8sObjectBytes))
		}
	}
	*objs = WrappedK8sObjects(result)
	return nil
}

// Value return json value, implement driver.Valuer interface
func (objs WrappedK8sObjects) Value() (driver.Value, error) {
	if len(objs) == 0 {
		return nil, nil
	}
	// var err error
	// for _, obj := range objs {
	// 	if obj.K8sObject, err = json.Marshal(obj.K8sObject); err != nil {
	// 		return nil, err
	// 	}
	// }
	return json.Marshal([]WrappedK8sObject(objs))
}
