// Package resource 访问和操作k8s资源的相关实现
package resource

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	kubeflowfactory "github.com/kubeflow/training-operator/pkg/client/informers/externalversions"
	gerrors "github.com/pkg/errors"
	aibrix "github.com/vllm-project/aibrix/pkg/client/informers/externalversions"
	"go.uber.org/zap"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/util/retry"
	gateway "sigs.k8s.io/gateway-api/pkg/client/informers/externalversions"
)

type (
	// FaultTolerancePod 是面向容错流程的轻量 Pod 视图，
	// 用于避免在上层模块直接依赖 k8s Pod 类型。
	FaultTolerancePod struct {
		Namespace string
		Name      string
		Labels    map[string]string
		Phase     string
	}

	concreteResourceRepoInterface interface {
		// List 列出与job相关的所有本类型资源
		List(jobID types.UUID) (resources []k8smeta.Object, err error)
		// Get 获取资源
		Get(name string) (resources k8smeta.Object, err error)
		// Create 创建资源
		Create(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error)
		// Update 更新资源
		Update(ctx context.Context, job *domain.Job, resource k8smeta.Object) (err error)
		// Delete 删除资源
		Delete(ctx context.Context, resource k8smeta.Object, options *k8smeta.DeleteOptions) (err error)
	}

	// crucialResourceResolver 任务核心资源解析器
	crucialResourceResolver interface {
		// Resolve 从核心资源状态解析任务状态
		Resolve(resource k8smeta.Object) domain.JobStatus
	}

	// RepoInterface 资源仓库接口
	RepoInterface interface {
		// operate all job resources
		// Get 获得资源
		Get(dbObj *types.WrappedK8sObject) (resources k8smeta.Object, err error)
		// CreateJobResources 创建任务所有资源 // todo: jxw: 改成并发
		CreateJobResources(ctx context.Context, job *domain.Job, dbObjs types.WrappedK8sObjects) (err error)
		// UpdateJobResources 更新任务所有资源 // todo: jxw: 改成并发
		UpdateJobResources(
			ctx context.Context,
			job *domain.Job,
			oldDbObjs, newDbObjs types.WrappedK8sObjects,
		) (err error)
		// DeleteJobResources 删除任务所有资源 // todo: jxw: 改成并发
		DeleteJobResources(
			ctx context.Context,
			dbObjs types.WrappedK8sObjects,
		) (affectedResources int, err error)
		// ListPods 列出任务关联的所有Pod
		ListPods(jobID types.UUID) (pods []*core.Pod, err error)
		// GetPodEvents 获取Pod事件
		GetPodEvents(ctx context.Context, podName string) (events []core.Event, err error)
		// GetPodLogs 获取Pod日志
		GetPodLogs(ctx context.Context, podName string, option *core.PodLogOptions) (logs string, err error)
		// GetPod 查询Pod
		GetPod(ctx context.Context, podName string) (pod *core.Pod, err error)
		// LabelFaultNode 为故障节点打上"不可用"标签。
		// 统一使用 types.NodeFaultLabel 作为 key，由 value 区分屏蔽范围：
		//   - types.NodeFaultValueGPU   GPU 部分故障（仅屏蔽 GPU 类 Pod 调度）
		//   - types.NodeFaultValueNode  整机故障（屏蔽全部 Pod 调度）
		LabelFaultNode(ctx context.Context, nodeName, labelKey, labelValue string) error
		// MatchNodeLabel 查询节点 label 是否命中条件：
		//   - labelValue 非空：要求 labels[labelKey] 与 labelValue 完全一致；
		//   - labelValue 为空：仅判断 labelKey 是否存在（任意 value）。
		// 节点不存在时视同 "无标签" 返回 (false, nil)。
		MatchNodeLabel(ctx context.Context, nodeName, labelKey, labelValue string) (bool, error)
		// ListFaultTolerancePods 列出指定节点上启用了自动容错的平台 AI Pod。
		// onlyGPU=true 时，只返回至少申请了一种加速器（GPU/NPU 等）资源的 Pod，
		// 用于 GPU 类故障场景只驱逐 GPU 任务、保留 CPU 任务。
		ListFaultTolerancePods(ctx context.Context, nodeName string, onlyGPU bool) ([]FaultTolerancePod, error)
		// ForceDeletePod 强制删除指定 Pod。
		ForceDeletePod(ctx context.Context, namespace, podName string, gracePeriodSeconds int64) error
	}

	// ResolverInterface 资源解析器接口
	ResolverInterface interface {
		// ResolveCrucial 解析核心资源状态
		ResolveCrucial(crucialObj *types.WrappedK8sObject) (domain.JobStatus, error)
		// ResolvePod 解析Pod状态
		ResolvePod(pod *core.Pod) domain.PodStatus
		// ResolvePodMeta 解析Pod元数据
		ResolvePodMeta(pod *core.Pod) (domain.PodMeta, error)
		// ResolveJobID 解析JobID
		ResolveJobID(res k8smeta.Object) (types.UUID, error)
	}

	repo struct {
		resourceClients client.ResourceClientOperation
		repos           map[types.JobK8sObjectType]concreteResourceRepoInterface
	}

	resolver struct {
		resolvers map[types.JobK8sObjectType]crucialResourceResolver
	}
)

// GetPodEvents implements [RepoInterface].
func (r *repo) GetPodEvents(ctx context.Context, podName string) (events []core.Event, err error) {
	_, err = r.repos[types.JobK8sObjectTypePod].Get(podName)
	if err != nil {
		return nil, err
	}

	list, err := r.resourceClients.GetKubeClient().CoreV1().Events(namespace).List(ctx, k8smeta.ListOptions{
		FieldSelector: fmt.Sprintf(
			"involvedObject.kind=Pod,involvedObject.name=%s",
			podName,
		),
	})
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

// GetPod implements RepoInterface.
func (r *repo) GetPod(_ context.Context, podName string) (pod *core.Pod, err error) {
	obj, err := r.repos[types.JobK8sObjectTypePod].Get(podName)
	if err != nil {
		return nil, err
	}
	return obj.(*core.Pod), nil
}

func (r *repo) getNode(ctx context.Context, nodeName string) (*core.Node, error) {
	node, err := r.resourceClients.GetKubeClient().CoreV1().Nodes().Get(ctx, nodeName, k8smeta.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get node %s failed: %w", nodeName, err)
	}
	return node, nil
}

// LabelFaultNode implements RepoInterface.
//
// 设计要点：
//   - 统一使用 types.NodeFaultLabel 作为 key，由 value 决定屏蔽范围：
//     · types.NodeFaultValueGPU   GPU 部分故障（仅屏蔽 GPU 类 Pod 调度）
//     · types.NodeFaultValueNode  整机故障（屏蔽全部 Pod 调度）
//   - 使用 retry.RetryOnConflict 处理并发 Update 引发的 resourceVersion 冲突；
//   - 若节点上相同 key/value 的标签已存在则跳过更新，保证幂等。
func (r *repo) LabelFaultNode(ctx context.Context, nodeName, labelKey, labelValue string) error {
	if labelKey == "" {
		return fmt.Errorf("label key must not be empty")
	}

	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		node, getErr := r.getNode(ctx, nodeName)
		if getErr != nil {
			return getErr
		}
		if node == nil {
			zap.S().Warnf("node %s not found", nodeName)
			return errors.NewNotFound(core.Resource("node"), nodeName)
		}

		if existing, ok := node.Labels[labelKey]; ok && existing == labelValue {
			return nil
		}

		if node.Labels == nil {
			node.Labels = map[string]string{}
		}
		node.Labels[labelKey] = labelValue

		_, updateErr := r.resourceClients.GetKubeClient().CoreV1().Nodes().Update(ctx, node, k8smeta.UpdateOptions{})
		return updateErr
	})
	if err != nil {
		return fmt.Errorf("label node %s failed: %w", nodeName, err)
	}
	return nil
}

// MatchNodeLabel implements RepoInterface.
//
// 节点不存在时视同无标签（返回 false, nil），避免历史 / 已下线节点无法归档故障记录；
// 其它错误原样上抛给调用方决策（通常会直接回 5xx 并由运维人工复查）。
func (r *repo) MatchNodeLabel(ctx context.Context, nodeName, labelKey, labelValue string) (bool, error) {
	if labelKey == "" {
		return false, fmt.Errorf("MatchNodeLabel: label key must not be empty")
	}
	if nodeName == "" {
		return false, fmt.Errorf("MatchNodeLabel: node name must not be empty")
	}
	var req *labels.Requirement
	var err error
	if labelValue == "" {
		req, err = labels.NewRequirement(labelKey, selection.Exists, nil)
	} else {
		req, err = labels.NewRequirement(labelKey, selection.Equals, []string{labelValue})
	}
	if err != nil {
		return false, fmt.Errorf("MatchNodeLabel: build label selector: %w", err)
	}
	sel := labels.NewSelector().Add(*req)
	fieldSel := fields.OneTermEqualSelector(k8smeta.ObjectNameField, nodeName).String()
	list, err := r.resourceClients.GetKubeClient().CoreV1().Nodes().List(ctx, k8smeta.ListOptions{
		FieldSelector: fieldSel,
		LabelSelector: sel.String(),
		Limit:         1,
	})
	if err != nil {
		return false, fmt.Errorf("MatchNodeLabel: list nodes: %w", err)
	}
	return len(list.Items) > 0, nil
}

// ListFaultTolerancePods implements RepoInterface.
//
// 行为约定：
//   - 使用 fieldSelector=spec.nodeName=<node> 精确限定节点上的 Pod，
//     避免全集群 Pod 扫描；
//   - 使用 labelSelector 仅返回带 platform JobID 且 EnableAutoFaultTolerance=true 的 Pod，
//     非平台托管或未启用容错开关的 Pod 不应被此接口返回；
//   - onlyGPU=true 时在内存侧过滤未申请任何加速器资源的 Pod，以避免 GPU 类故障
//     误伤 CPU 类负载（例如同节点上的预处理/评估任务）；
//   - 遇到节点不存在或网络错误时向上抛错，由调用方决定是否回写 FAILED 或重试。
func (r *repo) ListFaultTolerancePods(
	ctx context.Context,
	nodeName string,
	onlyGPU bool,
) ([]FaultTolerancePod, error) {
	if nodeName == "" {
		return nil, fmt.Errorf("ListFaultTolerancePods: nodeName must not be empty")
	}

	// labelSelector: 必须携带 platform JobID 且 EnableAutoFaultTolerance=true
	jobIDExists, err := labels.NewRequirement(types.JobIDLabel, selection.Exists, nil)
	if err != nil {
		return nil, fmt.Errorf("build label requirement failed: %w", err)
	}
	ftEnabled, err := labels.NewRequirement(types.EnableAutoFaultToleranceLabel, selection.Equals, []string{"true"})
	if err != nil {
		return nil, fmt.Errorf("build label requirement failed: %w", err)
	}
	selector := labels.NewSelector().Add(*jobIDExists, *ftEnabled)

	listOpts := k8smeta.ListOptions{
		FieldSelector: "spec.nodeName=" + nodeName,
		LabelSelector: selector.String(),
	}

	podList, err := r.resourceClients.GetKubeClient().CoreV1().Pods(core.NamespaceAll).List(ctx, listOpts)
	if err != nil {
		return nil, fmt.Errorf("list pods on node %s failed: %w", nodeName, err)
	}

	out := make([]FaultTolerancePod, 0, len(podList.Items))
	for i := range podList.Items {
		pod := &podList.Items[i]
		if onlyGPU && !podRequestsAccelerator(pod) {
			zap.S().Debugf("ListFaultTolerancePods: skip non-GPU pod %s/%s on node=%s",
				pod.Namespace, pod.Name, nodeName)
			continue
		}
		out = append(out, FaultTolerancePod{
			Namespace: pod.Namespace,
			Name:      pod.Name,
			Labels:    pod.Labels,
			Phase:     string(pod.Status.Phase),
		})
	}

	return out, nil
}

// podRequestsAccelerator 判断 Pod 是否申请了任意加速器资源。
//
// 识别策略是启发式的：检查 initContainers / containers 的 Requests / Limits 中，
// 是否存在 Resource 名称命中常见加速器命名模式（gpu / npu / mlu / vcore / vmem 等）。
// 命中即视为 GPU/加速器类负载，不追求 100% 精确，而是尽量覆盖主流供应商。
func podRequestsAccelerator(pod *core.Pod) bool {
	check := func(c *core.Container) bool {
		if c == nil {
			return false
		}
		for name := range c.Resources.Requests {
			if isAcceleratorResourceName(string(name)) {
				return true
			}
		}
		for name := range c.Resources.Limits {
			if isAcceleratorResourceName(string(name)) {
				return true
			}
		}
		return false
	}
	for i := range pod.Spec.InitContainers {
		if check(&pod.Spec.InitContainers[i]) {
			return true
		}
	}
	for i := range pod.Spec.Containers {
		if check(&pod.Spec.Containers[i]) {
			return true
		}
	}
	return false
}

// isAcceleratorResourceName 识别 Kubernetes 资源名是否属于加速器类资源。
//
// 涵盖：
//   - NVIDIA GPU:          nvidia.com/gpu
//   - NVIDIA MIG / vGPU:   nvidia.com/mig-*, nvidia.com/vgpu
//   - 华为昇腾 NPU:        huawei.com/Ascend* / huawei.com/npu*
//   - 寒武纪:              cambricon.com/mlu*
//   - 天数 iluvatar:       iluvatar.ai/vcore / iluvatar.ai/vmem
//   - 海光:                hygon.com/dcu*
func isAcceleratorResourceName(name string) bool {
	// 快速通道：平台内置 nvidia.com/gpu
	if name == types.AccelResourceNameNvidia ||
		name == types.AccelResourceNameIluvatarVCore ||
		name == types.AccelResourceNameIluvatarVMem {
		return true
	}
	for _, prefix := range types.AcceleratorResourcePrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// ForceDeletePod implements RepoInterface.
func (r *repo) ForceDeletePod(ctx context.Context, namespace, podName string, gracePeriodSeconds int64) error {
	propagationPolicy := k8smeta.DeletePropagationForeground
	deleteOpts := k8smeta.DeleteOptions{
		GracePeriodSeconds: &gracePeriodSeconds,
		PropagationPolicy:  &propagationPolicy,
	}
	err := r.resourceClients.GetKubeClient().CoreV1().Pods(namespace).Delete(ctx, podName, deleteOpts)
	if err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("force delete pod %s/%s failed: %w", namespace, podName, err)
	}
	return nil
}

// GetPodLogs implements RepoInterface.
func (r *repo) GetPodLogs(ctx context.Context, podName string, option *core.PodLogOptions) (logs string, err error) {
	// 先查询, 看pod是否存在
	_, err = r.repos[types.JobK8sObjectTypePod].Get(podName)
	if err != nil {
		return "", err
	}

	podLogRequest := r.resourceClients.GetKubeClient().CoreV1().Pods(namespace).GetLogs(podName, option)

	// 获取日志字节流
	stream, err := podLogRequest.Stream(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = stream.Close() }()

	logBytes, err := io.ReadAll(stream)
	if err != nil {
		return "", err
	}

	return string(logBytes), nil
}

// ResolveJobID implements ResolverInterface.
func (r *resolver) ResolveJobID(res k8smeta.Object) (types.UUID, error) {
	return r.getUUIDLabelValue(res.GetLabels(), types.JobIDLabel)
}

func (r *resolver) getLabelValue(labels map[string]string, label string) (string, error) {
	if labels == nil {
		return "", gerrors.New("nil labels map")
	}
	value, ok := labels[label]
	if !ok {
		return "", gerrors.Errorf("label<%s> not found", label)
	}
	return value, nil
}

func (r *resolver) getUUIDLabelValue(labels map[string]string, label string) (types.UUID, error) {
	value, err := r.getLabelValue(labels, label)
	if err != nil {
		return types.NewUUID(), err
	}
	uuid, err := types.ParseUUID(value)
	if err != nil {
		return types.NewUUID(), gerrors.Errorf("parse label<%s> value to uuid failed: %v", label, err)
	}
	return uuid, nil
}

// ResolvePodMeta implements ResolverInterface.
func (r *resolver) ResolvePodMeta(pod *core.Pod) (domain.PodMeta, error) {
	var err error
	meta := domain.PodMeta{}
	// name
	meta.Name = pod.GetName()
	// jobID
	meta.JobID, err = r.getUUIDLabelValue(pod.GetLabels(), types.JobIDLabel)
	if err != nil {
		return meta, err
	}
	// workloadID
	meta.WorkloadID, err = r.getUUIDLabelValue(pod.GetLabels(), types.JobWorkloadIDLabel)
	if err != nil {
		return meta, err
	}
	// workloadType
	var workloadType string
	workloadType, err = r.getLabelValue(pod.GetLabels(), types.JobTypeLabel)
	if err != nil {
		return meta, err
	}
	meta.WorkloadType = domain.WorkloadType(workloadType)
	return meta, nil
}

// ResolveCrucial implements ResolverInterface.
func (r *resolver) ResolveCrucial(crucialObj *types.WrappedK8sObject) (domain.JobStatus, error) {
	k8sObj, err := Repo.Get(crucialObj)
	if err != nil {
		return domain.JobStatus{}, err
	}
	curicalResolver, ok := r.resolvers[crucialObj.Type]
	if !ok {
		return domain.JobStatus{}, gerrors.Errorf("resolver not found for type %s", crucialObj.Type)
	}
	return curicalResolver.Resolve(k8sObj), nil
}

// ResolvePod implements ResolverInterface.
func (r *resolver) ResolvePod(pod *core.Pod) domain.PodStatus {
	return resolvePodStatus(pod)
}

// ListPods implements RepoInterface.
func (r *repo) ListPods(jobID types.UUID) (pods []*core.Pod, err error) {
	resources, err := r.repos[types.JobK8sObjectTypePod].List(jobID)
	if err != nil {
		return nil, err
	}
	pods = make([]*core.Pod, len(resources))
	for i := range resources {
		pods[i] = resources[i].(*core.Pod)
	}
	return pods, nil
}

// CreateJobResources implements ResourceRepoInterface.
func (r *repo) CreateJobResources(ctx context.Context, job *domain.Job, dbObjs types.WrappedK8sObjects) (err error) {
	for _, obj := range dbObjs {
		if err := r.createIfNotFound(ctx, job, &obj); err != nil {
			return err
		}
	}
	return nil
}

// DeleteJobResources implements ResourceRepoInterface.
func (r *repo) DeleteJobResources(
	ctx context.Context,
	dbObjs types.WrappedK8sObjects,
) (affectedResources int, err error) {
	for _, obj := range dbObjs {
		curAffectedResources, err := r.deleteIfFound(ctx, &obj)
		if err != nil {
			return affectedResources, err
		}
		affectedResources += curAffectedResources
	}
	return affectedResources, nil
}

// UpdateJobResources implements ResourceRepoInterface.
func (r *repo) UpdateJobResources(
	ctx context.Context,
	job *domain.Job,
	oldDbObjs types.WrappedK8sObjects,
	newDbObjs types.WrappedK8sObjects,
) (err error) {
	oldMap := make(map[string]*types.WrappedK8sObject)
	newMap := make(map[string]*types.WrappedK8sObject)
	for _, obj := range oldDbObjs {
		oldMap[obj.FullName()] = &obj
	}
	for _, obj := range newDbObjs {
		newMap[obj.FullName()] = &obj
	}
	// delete removed resources
	for _, obj := range oldDbObjs {
		if _, ok := newMap[obj.FullName()]; !ok {
			if _, err := r.deleteIfFound(ctx, &obj); err != nil {
				return err
			}
		}
	}
	// create new resources
	for _, obj := range newDbObjs {
		if _, ok := oldMap[obj.FullName()]; !ok {
			if err := r.createIfNotFound(ctx, job, &obj); err != nil {
				return err
			}
		}
	}
	// update resources
	for _, obj := range newDbObjs {
		if oldObj, ok := oldMap[obj.FullName()]; ok {
			oldResource, err := r.Get(oldObj)
			if err != nil {
				return err
			}
			obj.K8sObject.SetResourceVersion(oldResource.GetResourceVersion())
			if err := r.update(ctx, job, &obj); err != nil {
				return err
			}
		}
	}
	return nil
}

// 创建资源，幂等
func (r *repo) createIfNotFound(ctx context.Context, job *domain.Job, dbObj *types.WrappedK8sObject) (err error) {
	_, err = r.Get(dbObj)
	if err == nil {
		return nil
	}
	if errors.IsNotFound(err) {
		return r.repos[dbObj.Type].Create(ctx, job, dbObj.K8sObject)
	}
	return err
}

// 删除资源，幂等
func (r *repo) deleteIfFound(
	ctx context.Context,
	dbObj *types.WrappedK8sObject,
) (affectedResources int, err error) {
	_, err = r.Get(dbObj)
	if err == nil {
		return 1, r.repos[dbObj.Type].Delete(ctx, dbObj.K8sObject, &k8smeta.DeleteOptions{})
	}
	if errors.IsNotFound(err) {
		return 0, nil
	}
	return 0, err
}

// Get implements ResourceRepoInterface.
func (r *repo) Get(dbObj *types.WrappedK8sObject) (resources k8smeta.Object, err error) {
	return r.repos[dbObj.Type].Get(dbObj.K8sObject.GetName())
}

func (r *repo) update(ctx context.Context, job *domain.Job, dbObj *types.WrappedK8sObject) (err error) {
	return r.repos[dbObj.Type].Update(ctx, job, dbObj.K8sObject)
}

var (
	// Repo 访问和操作job的k8s资源的仓库
	Repo      *repo
	namespace string
	once      sync.Once
	_         RepoInterface = new(repo)

	// Resolver 解析crucial对象的状态
	Resolver *resolver
	_        ResolverInterface = new(resolver)
)

func init() {
	Resolver = &resolver{
		resolvers: map[types.JobK8sObjectType]crucialResourceResolver{
			types.JobK8sObjectTypePytorchJob:      &pyTorchJobResolver{},
			types.JobK8sObjectTypeTfJob:           &tfJobResolver{},
			types.JobK8sObjectTypeMpiJob:          &mpiJobResolver{},
			types.JobK8sObjectTypeJob:             &jobResolver{},
			types.JobK8sObjectTypeDeployment:      &deploymentResolver{},
			types.JobK8sObjectTypeRayClusterFleet: &rayClusterFleetResolver{},
			types.JobK8sObjectTypeStormService:    &stormServiceResolver{},
		},
	}
}

// InitRepo init resource repo
func InitRepo(resourceClients client.ResourceClientOperation,
	kubeflowfactory kubeflowfactory.SharedInformerFactory,
	k8sfactory informers.SharedInformerFactory,
	aiBrixFactory aibrix.SharedInformerFactory,
	gatewayFactory gateway.SharedInformerFactory,
	namespace0 string,
) {
	once.Do(func() {
		doInitRepo(resourceClients, kubeflowfactory, k8sfactory, aiBrixFactory, gatewayFactory, namespace0)
	})
}

func doInitRepo(resourceClients client.ResourceClientOperation,
	kubeflowfactory kubeflowfactory.SharedInformerFactory,
	k8sfactory informers.SharedInformerFactory,
	aibrixFactory aibrix.SharedInformerFactory,
	gatewayFactory gateway.SharedInformerFactory,
	namespace0 string,
) {
	namespace = namespace0
	Repo = &repo{
		resourceClients: resourceClients,
		repos: map[types.JobK8sObjectType]concreteResourceRepoInterface{
			// kubeflow
			types.JobK8sObjectTypePytorchJob: newPyTorchJobRepo(resourceClients.GetKubeflowClient(), kubeflowfactory),
			types.JobK8sObjectTypeTfJob:      newTFJobRepo(resourceClients.GetKubeflowClient(), kubeflowfactory),
			types.JobK8sObjectTypeMpiJob:     newMPIJobRepo(resourceClients.GetKubeflowClient(), kubeflowfactory),
			// kubentes
			types.JobK8sObjectTypePod:        newPodRepo(resourceClients.GetKubeClient(), k8sfactory),
			types.JobK8sObjectTypeJob:        newJobRepo(resourceClients.GetKubeClient(), k8sfactory),
			types.JobK8sObjectTypeDeployment: newDeploymentRepo(resourceClients.GetKubeClient(), k8sfactory),
			types.JobK8sObjectTypeService:    newServiceRepo(resourceClients.GetKubeClient(), k8sfactory),
			types.JobK8sObjectTypeSecret:     newSecretRepo(resourceClients.GetKubeClient(), k8sfactory),
			types.JobK8sObjectTypeConfigMap:  newConfigMapRepo(resourceClients.GetKubeClient(), k8sfactory),
			// aibrix
			types.JobK8sObjectTypeRayClusterFleet: newRayClusterFleetRepo(
				resourceClients.GetAIBrixClient(),
				aibrixFactory,
			),
			types.JobK8sObjectTypeStormService: newStormServiceRepo(
				resourceClients.GetAIBrixClient(),
				aibrixFactory,
			),
			types.JobK8sObjectTypePodAutoScaler: newAutoscalerRepo(
				resourceClients.GetAIBrixClient(),
				aibrixFactory,
			),
			// gateway
			types.JobK8sObjectTypeHTTPRoute: newHTTPRouteRepo(
				resourceClients.GetGatewayClient(),
				gatewayFactory,
			),
		},
	}
}

func getJobIDSelection(jobID types.UUID) labels.Selector {
	selector := labels.NewSelector()
	req, _ := labels.NewRequirement(types.JobIDLabel, selection.Equals, []string{jobID.String()})
	return selector.Add(*req)
}

func castResourceList[R k8smeta.Object](resources []R, err error) ([]k8smeta.Object, error) {
	if err != nil {
		return nil, err
	}
	objs := make([]k8smeta.Object, len(resources))
	for i := range resources {
		objs[i] = resources[i]
	}
	return objs, nil
}

func addJobLabels(job *domain.Job, oldLabels map[string]string) (labels map[string]string) {
	if oldLabels == nil {
		labels = make(map[string]string)
	} else {
		labels = oldLabels
	}

	labels[types.JobIDLabel] = job.ID.String()
	labels[types.JobWorkloadIDLabel] = job.Metadata.WorkloadID.String()
	labels[types.JobTypeLabel] = string(job.Metadata.WorkloadType)
	labels[types.JobQueueIDLabel] = job.Metadata.Ownership.QueueID.String()
	labels[types.JobPriorityLabel] = string(job.Metadata.Priority)

	return labels
}
