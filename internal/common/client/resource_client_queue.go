package client

import (
	"context"
	"fmt"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	cmap "github.com/orcaman/concurrent-map/v2"
	"go.uber.org/zap"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
	v1beta1client "volcano.sh/apis/pkg/client/clientset/versioned/typed/scheduling/v1beta1"
)

// GPURes define the gpu resource name and cores
type GPURes struct {
	// gpuName specify the gpu's resource name in volcano resource. Like: nvidia.com/gpu
	Name  v1.ResourceName
	Cores int
}

// ResourceSpec define resource type and values used in volcano's resource spec
type ResourceSpec struct {
	// for platform/organization/project levels' queue, there might multiple gpu card types
	// for the same gpu card type, the value is the sum value from multiple quotas
	Gpu cmap.ConcurrentMap[string, GPURes]
	// for platform/organization/project levels' queue, the cpu and memory are the sum value from multiple quotas
	Cpu       int //nolint // cpu is the sum value from multiple quotas
	MemoryMiB int64
}

// NewResourceSpec create a new ResourceSpec instance
func NewResourceSpec() *ResourceSpec {
	return &ResourceSpec{
		Gpu: cmap.New[GPURes](),
	}
}

// Add  two ResourceSpec together and return a new ResourceSpec
func Add(addend1, addend2 *ResourceSpec) ResourceSpec {
	var res ResourceSpec

	res.Cpu = addend1.Cpu + addend2.Cpu
	res.MemoryMiB = addend1.MemoryMiB + addend2.MemoryMiB

	// 合并 GPU 资源
	res.Gpu = cmap.New[GPURes]()
	addend1.Gpu.IterCb(func(key string, val GPURes) {
		res.Gpu.Set(key, val)
	})
	addend2.Gpu.IterCb(func(key string, val GPURes) {
		if v, ok := res.Gpu.Get(key); ok {
			// 同名 GPU 累加 Cores
			v.Cores += val.Cores
			res.Gpu.Set(key, v)
		} else {
			res.Gpu.Set(key, val)
		}
	})

	return res
}

// AddPbResourceSpec add a new kind of machineModel resourceSpec
func (r *ResourceSpec) AddPbResourceSpec(resourceSpec *pbcommon.ComputingResourceSpec, resourceName v1.ResourceName) {
	r.Cpu += int(resourceSpec.CpuCores)
	r.MemoryMiB += resourceSpec.HostMemMib
	if r.Gpu.Has(resourceName.String()) {
		gpuRes, _ := r.Gpu.Get(resourceName.String())
		gpuRes.Cores += int(resourceSpec.AcceleratorCount)
		r.Gpu.Set(resourceName.String(), gpuRes)
	} else {
		r.Gpu.Set(resourceName.String(), GPURes{
			Name:  resourceName,
			Cores: int(resourceSpec.AcceleratorCount),
		})
	}
}

// IsEqual compare two ResourceSpec, return true if equal
func (r *ResourceSpec) IsEqual(v v1.ResourceList) bool {
	resourceList := GetResourceList(r)
	if len(resourceList) != len(v) {
		return false
	}
	for a, b := range resourceList {
		if !v[a].Equal(b) {
			return false
		}
	}
	return true
}

// VolcanoQueueSpec define values used in volcano's queue spec
type VolcanoQueueSpec struct {
	// project manager will use uuid string of organization/project/queue as the name
	Name            string
	ParentQueueName string
	// project manager will add name of organization/project/queue as the annotations
	Annotations map[string]string
	Reclaimable bool
	Deserved    ResourceSpec
	Capability  ResourceSpec
}

func (rc *resourceClient) GetQueueClient() v1beta1client.QueueInterface {
	return rc.GetVolcanoClient().SchedulingV1beta1().Queues()
}

// CreateQueue Create Volcano queue
//
// input params:
// - queueSpec: the spec of volcano queue
func (rc *resourceClient) CreateQueue(ctx context.Context, queueSpec *VolcanoQueueSpec) error {
	deservedResSpec := GetResourceList(&queueSpec.Deserved)
	capabilityResSpec := GetResourceList(&queueSpec.Capability)
	platformID := api.GetPlatformID().String()
	queue := &v1beta1.Queue{
		ObjectMeta: metav1.ObjectMeta{
			Name:        queueSpec.Name,
			Annotations: queueSpec.Annotations,
			Labels: map[string]string{
				types.ClusterIDLabel: platformID,
			},
		},
		Spec: v1beta1.QueueSpec{
			Reclaimable: &(queueSpec.Reclaimable),
			Deserved:    deservedResSpec,
			Capability:  capabilityResSpec,
			Parent:      queueSpec.ParentQueueName,
		},
	}

	_, err := rc.GetQueueClient().Create(ctx, queue, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to create queue: %w", err)
	}

	return nil
}

// UpdateQueueResources update the queue's Deserved AND/OR Capability resource of Volcano queue
//
// input params:
//   - queueName: the platform/organization/project/queue's uuid string
//   - updatedDeserved: the updated deserved resources' values.
//     Caller must specify all resource metrics which have value no matter this resource metric's value is updated or not.
//   - updatedCapability: the updated deserved resources' values.
//     Caller must specify all resource metric which has value no matter this resource metric's value is updated or not.
func (rc *resourceClient) UpdateQueueResources(
	ctx context.Context,
	queueName string,
	updatedDeserved *ResourceSpec,
	updatedCapability *ResourceSpec,
) error {
	// query the queue from volcano
	currentQueue, err := rc.GetQueue(ctx, queueName, true)
	if err != nil {
		return fmt.Errorf("failed to get queue: %w", err)
	}

	// update the queue's deserved and capability values
	if updatedDeserved != nil {
		currentQueue.Spec.Deserved = GetResourceList(updatedDeserved)
	}
	if updatedCapability != nil {
		currentQueue.Spec.Capability = GetResourceList(updatedCapability)
	}

	// call volcano to do the update
	_, err = rc.GetQueueClient().Update(ctx, currentQueue, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update queue %s: %w", queueName, err)
	}

	return nil
}

// UpdateQueue update a Volcano queue, used for rollback
func (rc *resourceClient) UpdateQueue(ctx context.Context, queue *v1beta1.Queue) error {
	if queue == nil {
		return fmt.Errorf("queue cannot be nil")
	}
	_, err := rc.GetQueueClient().Update(ctx, queue, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update queue %s: %w", queue.Name, err)
	}
	return nil
}

// DeleteQueue delete a Volcano queue
func (rc *resourceClient) DeleteQueue(ctx context.Context, queueName string, failOnNotExist bool) error {
	if queueName == "" {
		return fmt.Errorf("queue name cannot be empty")
	}
	if err := rc.GetQueueClient().Delete(ctx, queueName, metav1.DeleteOptions{}); err != nil {
		if !failOnNotExist && errors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("failed to delete queue: %w", err)
	}

	return nil
}

// GetQueue query a volcano queue
// input params:
//   - failOnNotExist: specify if return error when the queue cannot be found at Volcano;
//     When it is false, return nil as error
func (rc *resourceClient) GetQueue(ctx context.Context, queueName string, failOnNotExist bool) (*v1beta1.Queue, error) {
	if queueName == "" {
		return nil, fmt.Errorf("queue name cannot be empty")
	}

	queue, err := rc.GetQueueClient().Get(ctx, queueName, metav1.GetOptions{})
	if err != nil {
		if !failOnNotExist && errors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get queue: %w", err)
	}

	return queue, nil
}

// ListQueue list all volcano queues
func (rc *resourceClient) ListQueue(ctx context.Context) ([]v1beta1.Queue, error) {
	platformID := api.GetPlatformID().String()
	req, err := labels.NewRequirement(types.ClusterIDLabel, selection.Equals, []string{platformID})
	if err != nil {
		zap.S().Errorf("list queue error %s, bad requirement", err.Error())
		return nil, err
	}
	queueList, err := rc.GetQueueClient().List(ctx, metav1.ListOptions{
		LabelSelector: labels.NewSelector().Add(*req).String(),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list queues: %w", err)
	}
	return queueList.Items, nil
}

// GetResourceList get the v1.ResourceList from the ResourceSpec
func GetResourceList(resSpec *ResourceSpec) v1.ResourceList {
	if resSpec != nil {
		resList := make(v1.ResourceList, 3)

		resList[v1.ResourceCPU] = resource.MustParse(strconv.Itoa(resSpec.Cpu))
		resList[v1.ResourceMemory] = resource.MustParse(strconv.FormatInt(resSpec.MemoryMiB, 10) + "Mi")
		resSpec.Gpu.IterCb(func(_ string, val GPURes) {
			resList[val.Name] = resource.MustParse(strconv.Itoa(val.Cores))
		})

		return resList
	}

	return nil
}
