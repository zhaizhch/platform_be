package types

import (
	"fmt"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	k8sv1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// label related const
const (
	// BAAILabelPostfix is general AIRS label postfix
	BAAILabelPostfix string = ".baai.ac.cn/"
	// JobHeadLabel is job label head
	JobHeadLabel = "job" + BAAILabelPostfix
	// JobNameHead is k8s job head
	JobNameHead = "job-"
	// MachineLabelHead is machine label head
	MachineLabelHead = "machine" + BAAILabelPostfix
	// WorkspaceLabelHead is workspace label head
	WorkspaceLabelHead = "workspace" + BAAILabelPostfix
	// QueueLabelHead is queue label head
	QueueLabelHead = "queue" + BAAILabelPostfix
	// PrivateMachineLabelHead is private machine label head
	PrivateMachineLabelHead = "private-machine" + BAAILabelPostfix
	// PodHeadLabel is pod head label
	PodHeadLabel = "pod" + BAAILabelPostfix
	// TritonInferLabelHead for inference service
	TritonInferLabelHead = "tritoninfer" + BAAILabelPostfix
	// ZoneHeadLabel is zone label head
	ZoneHeadLabel = "zone" + BAAILabelPostfix
	// ClusterHeadLabel is cluster label head
	ClusterHeadLabel = "cluster" + BAAILabelPostfix

	// BatchJobLabelValue is batch job label value
	BatchJobLabelValue = "batch"
	// WorkspaceJobLabelValue is workspace job label value
	WorkspaceJobLabelValue = "workspace"
	// JobTypeLabel is job type label
	JobTypeLabel = JobHeadLabel + "type"
	// JobNameLabel is job name label
	JobNameLabel = JobHeadLabel + "name"
	// WorkspaceIDLabel is ws id label
	WorkspaceIDLabel = WorkspaceLabelHead + "ws-id"
	// WorkspaceHashIDLabel is ws id label
	WorkspaceHashIDLabel = WorkspaceLabelHead + "ws-hashid"
	// JobQueueIDLabel is queue id for this job
	JobQueueIDLabel = JobHeadLabel + "queue-id"
	// JobCreatorIDLabel is job creator id
	JobCreatorIDLabel = JobHeadLabel + "creator-id"
	// JobCreatorLabel is job creator name
	JobCreatorLabel = JobHeadLabel + "creator"
	// JobExperimentName is the name of the experiment to which the job belongs
	JobExperimentName = JobHeadLabel + "experiment_name"
	// JobExperimentID is the id of the experiment to which the job belongs
	JobExperimentID = JobHeadLabel + "experiment-id"
	// JobConfigName is config name for this job
	JobConfigName = JobHeadLabel + "config_name"
	// TritonInferLabel, if exists, it is triton inference
	TritonInferLabel = TritonInferLabelHead + "flag"

	// PodRoleLabel is pod role
	PodRoleLabel = PodHeadLabel + "role"

	// ProjSetHeadLabel is project set label head
	ProjSetHeadLabel = "projset" + BAAILabelPostfix
	// ProjSetIDLabel is project set id label
	ProjSetIDLabel = ProjSetHeadLabel + "id"

	// ProjHeadLabel is project label head
	ProjHeadLabel = "proj" + BAAILabelPostfix
	// ProjIDLabel is project id label
	ProjIDLabel = ProjHeadLabel + "id"

	// AIRSCenterEndpoint is airs center endpoint
	AIRSCenterEndpoint = "airs-center-endpoint"

	// QueueCustomizedNameLabel is user defined queue name
	QueueCustomizedNameLabel = QueueLabelHead + "name"
	// QueueOversoldRateAnnotationKey is queue oversold rate key
	QueueOversoldRateAnnotationKey = QueueLabelHead + "oversold-rate"
	// QueueUsersAnnotationKey is queue users key
	QueueUsersAnnotationKey = QueueLabelHead + "users"

	// PriorityNameLabel is priority name key
	PriorityNameLabel = "priority" + BAAILabelPostfix + "name"

	// AcceleratorTypeLabel is gpu type label
	AcceleratorTypeLabel = MachineLabelHead + "accelerator"

	// PrivateMachineNameLabel is private machine name label
	PrivateMachineNameLabel = PrivateMachineLabelHead + "project"

	// NativeClusterNameLabel is cluster name label
	NativeClusterNameLabel = "cluster" + BAAILabelPostfix + "name"
	// ClusterIDLabel is cluster id label
	ClusterIDLabel = ClusterHeadLabel + "id"

	// ZoneIDLabel is zone id label
	ZoneIDLabel = ZoneHeadLabel + "id"
	// ZoneNodeLabel is the zone label on the node, which is used to select the node with the specified zone
	ZoneNodeLabel = MachineLabelHead + "multi-zone"

	// ProjectSetIDLabel is project set id label
	ProjectSetIDLabel = "projset" + BAAILabelPostfix + "id"
	// ProjectIDLabel is project id label
	ProjectIDLabel = "proj" + BAAILabelPostfix + "id"
	// QuotaIDLabel is quota id label
	QuotaIDLabel = "quota" + BAAILabelPostfix + "id"
	// CreatorNameLabel is creator name label
	CreatorNameLabel = "creator" + BAAILabelPostfix + "name"
	// CreatorIDLabel is creator id label
	CreatorIDLabel = "creator" + BAAILabelPostfix + "id"
	// ResourceTypeLabel is resource label
	ResourceTypeLabel = "machine" + BAAILabelPostfix + "accelerator"

	// ViewerLabelHead is viewer label head
	ViewerLabelHead = "viewer" + BAAILabelPostfix
	// ViewerIDLabel is lable name of viewer id
	ViewerIDLabel = ViewerLabelHead + "id"

	// DescriptionAnnotationKey is description annotation key
	DescriptionAnnotationKey = "desc" + BAAILabelPostfix + "content"

	//PrivilegeJobLabel is describing privilege job
	PrivilegeJobLabel = MachineLabelHead + "privilege"

	RequireNodeList = MachineLabelHead + "phase"

	// SelectNodeLabel is node name label in k8s
	SelectNodeLabel = "kubernetes.io/hostname"
	// QueueLabelsAnnotationKey is queue label key
	QueueLabelsAnnotationKey = QueueLabelHead + "labels"
	// PrivateNodeLabel for privatized machine
	PrivateNodeLabel = MachineLabelHead + "private"
)

// EntityType defines entity type
type EntityType = string

// entity related const
const (
	// EntityTypeUniversal universal type
	EntityTypeUniversal EntityType = "universal"
	// EntityTypePlatform platform type
	EntityTypePlatform EntityType = "platform"
	// EntityTypeProjset projset type
	EntityTypeProjset EntityType = "projset"
	// EntityTypeProject project type
	EntityTypeProject EntityType = "project"
	// EntityTypeQueue queue type
	EntityTypeQueue EntityType = "queue"
	// EntityTypeJob job type
	EntityTypeJob EntityType = "job"
	// EntityTypeWorkspace workspace type
	EntityTypeWorkspace EntityType = "workspace"
	// EntityExperiment experiment type
	EntityExperiment EntityType = "experiment"
)

// Namespace is user working namespace
var Namespace = "airs"

// DefaultNativeClusterName is default k8s cluster name
var DefaultNativeClusterName = "default-cluster"

// cluster related const
const (
	// GPU is GPU resource type
	GPU k8sv1.ResourceName = "nvidia.com/gpu"
	// RDMA is RDMA shared count
	RDMA k8sv1.ResourceName = "rdma/mlnx_shared"
	// FbMem is GPU resource MEM
	FbMem k8sv1.ResourceName = "FBMEM"

	// HighPriorityClass high job priority class
	HighPriorityClass = "high-priority"
	// MediumPriorityCLass medium job priority class
	MediumPriorityCLass = "medium-priority"
	// LowPriorityClass low job priority class
	LowPriorityClass = "low-priority"

	// WorkspaceStorageLimit is ws storage limit
	WorkspaceStorageLimit = WorkspaceLabelHead + "ephemeral-storage-limit"
	// DefaultDownwardAPIMountPath is default downward api path
	DefaultDownwardAPIMountPath = "/etc/downwardapi"
	// DefaultDownwardAPILabelsFileName is default downward api labels file name
	DefaultDownwardAPILabelsFileName = "labels"
	// DefaultDownwardAPIAnnotationsFileName is default downward api annotations file name
	DefaultDownwardAPIAnnotationsFileName = "annotations"
	// DefaultDownwardAPIHostfileFileName is default downward api hostfile file name
	DefaultDownwardAPIHostfileFileName = "/etc/hostfile"
	// DefaultImagePullSecrets default pull image secret
	DefaultImagePullSecrets = "harbor-platform-readonly-secret"

	// K8sSecretName ssh key
	K8sSecretName string = "secret-ssh-key-%d"
	// UserTokenSecretName user token
	UserTokenSecretName string = "secret-user-token-%d"
	// DefaultUserTokenSecretMountPath user token mount path
	DefaultUserTokenSecretMountPath = "/etc/token"
	// DefaultUserTokenSecretFileName user token file name
	DefaultUserTokenSecretFileName = "user-token"

	// DefaultAirsPubKeyName is airs pub key volume name
	DefaultAirsPubKeyName = "sshproxy-keys-config"
	// DefaultSSHProxyPubPath sshproxy public key path
	DefaultSSHProxyPubPath = "/etc/pub"
	// DefaultSSHProxyPubName sshproxy public key name
	DefaultSSHProxyPubName = "id_rsa.pub"

	// EnvAirsDomainUrl is airs domain URL
	EnvAirsDomainUrl = "AIRS_DOMAIN_URL"
	// EnvAirsProfilerLevel is level of profiler
	EnvAirsProfilerLevel = "AIRS_PROFILER_LEVEL"
	// EnvAirsProfilerDir is directory for profiler
	EnvAirsProfilerDir = "AIRS_PROFILER_DIR"
	//EnvAcceleratorCount is count of accelerator
	EnvAcceleratorCount = "AIRS_ACCELERATOR_COUNT"
	// EnvSize is the same as WORLD_SIZE
	EnvSize = "AIRS_SIZE"
	// EnvSwitch  is the switch of transform accelerator
	EnvSwitch = "AIRS_SWITCH"
	//EnvHostname is the hostname of pod
	EnvHostname = "AIRS_HOSTNAME"
	//EnvHostfilePath is the path of hostfile
	EnvHostfilePath = "AIRS_HOSTFILE_PATH"
	//EnvAcceleratorModel is the accelerator model
	EnvAcceleratorModel = "AIRS_ACCELERATOR_MODEL"
	//EnvFbMem is FbMem
	EnvFbMem = "AIRS_FBMEM"
	// EnvWorldSize is word size
	EnvWorldSize = "AIRS_WORLD_SIZE"

	// TZName is TZ name
	TZName = "TZ"
	// DefaultTZValue is default TZ value
	DefaultTZValue = "Asia/Shanghai"

	// DefaultSLAWaitingTime is SLA waiting time
	DefaultSLAWaitingTime = "1h"

	// DatasetMountPathPrefix is dataset mount path prefix
	DatasetMountPathPrefix = "/home/airs-dataset"
)

// PriorityClassRepo are supported priority class
var PriorityClassRepo = map[string]int32{
	HighPriorityClass:   1000000,
	MediumPriorityCLass: 1000,
	LowPriorityClass:    -1,
}

// TrainingFrameToJobType Dictionary
var TrainingFrameToJobType = map[string]string{
	"TensorFlow": v1.TFJobKind,
	"PyTorch":    v1.PyTorchJobKind,
	"MPI":        v1.MPIJobKind,
	"Paddle":     v1.PaddleJobKind,
	"FlagScale":  FlagScaleJobKind,
}

var FlagScaleJobKind = "FlagScaleJob"

// JobTypeToTrainingFrame Dictionary
var JobTypeToTrainingFrame = map[string]string{
	v1.TFJobKind:      "TensorFlow",
	v1.PyTorchJobKind: "PyTorch",
	v1.MPIJobKind:     "MPI",
	v1.PaddleJobKind:  "Paddle",
	FlagScaleJobKind:  "FlagScale",
}

var JobTypeSort = map[string]int{
	v1.PyTorchJobKind: 1,
	v1.TFJobKind:      2,
	v1.PaddleJobKind:  3,
	v1.MPIJobKind:     4,
	FlagScaleJobKind:  5,
}

// SupportedJobType are supported job type
var SupportedJobType = map[string][]v1.ReplicaType{
	v1.MPIJobKind: {
		v1.MPIJobReplicaTypeLauncher,
		v1.MPIJobReplicaTypeWorker,
	},
	v1.TFJobKind: {
		v1.TFJobReplicaTypePS,
		v1.TFJobReplicaTypeWorker,
		v1.TFJobReplicaTypeChief,
		v1.TFJobReplicaTypeMaster,
		v1.TFJobReplicaTypeEval,
	},
	v1.PyTorchJobKind: {
		v1.PyTorchJobReplicaTypeMaster,
		v1.PyTorchJobReplicaTypeWorker,
	},
	v1.PaddleJobKind: {
		v1.PaddleJobReplicaTypeMaster,
		v1.PaddleJobReplicaTypeWorker,
	},
	FlagScaleJobKind: {
		v1.PyTorchJobReplicaTypeMaster,
		v1.PyTorchJobReplicaTypeWorker,
	},
}

// JobFrameworkName k8s supported framework name
var JobFrameworkName = map[string]string{
	v1.MPIJobKind:     v1.MPIJobFrameworkName,
	v1.PyTorchJobKind: v1.PyTorchJobFrameworkName,
	v1.TFJobKind:      v1.TFJobFrameworkName,
	v1.PaddleJobKind:  v1.PaddleJobFrameworkName,
}

// SupportedJobGroupVersionResource are supported job
var SupportedJobGroupVersionResource = []schema.GroupVersionResource{
	v1.SchemeGroupVersion.WithResource(v1.MPIJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.TFJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.PyTorchJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.PaddleJobPlural)}

// ClusterNameType defines type for cluster-name
type ClusterNameType = string

const (
	// DefaultClusterName defines default cluster name
	DefaultClusterName        ClusterNameType = "airs-beijing-01"
	DefaultClusterID                          = "7ca8c76a-0974-4a69-a232-44e4de9254af"
	DefaultClusterDisplayName                 = "北京"
	DefaultZoneID                             = "da27a37a-ef05-4972-873b-97dc96e62688"
	DefaultZoneName                           = "cn-beijing-daxing-a"
	DefaultZoneDisplayName                    = "海淀"
)

var (
	// DefaultCalcAirsCenterPort airscenter port, init by ServerConfig
	DefaultCalcAirsCenterPort = "6080"
	// DefaultDevopsPort devops port
	DefaultDevopsPort = "8000"
)

const (
	// NullUUIDString defines null uuid's string notation
	NullUUIDString = "00000000-0000-0000-0000-000000000000"
	// PlatformUUIDString defines Platform UUID string
	PlatformUUIDString = "9356ea4e-0b36-4cb4-8192-1fe3238d902c"
	// PlatformQuotaIDStr defines platform quotaID string
	PlatformQuotaIDStr = "ce15cab1-6cb5-424f-b9f7-7d8cbf46196f"
)

// OperationType defines operation type for audit-log
type OperationType = string

const (
	// OperationCreate defines create operation
	OperationCreate OperationType = "create"
	// OperationUpdate defines update operation
	OperationUpdate OperationType = "update"
	// OperationDelete defines delete operation
	OperationDelete OperationType = "delete"
)

// JobPriority defines JobPriority type
type JobPriority = string

const (
	// High priority
	High JobPriority = "high"
	// Medium priority
	Medium JobPriority = "medium"
	// Low priority
	Low JobPriority = "low"
)

const (
	// ClientToolsVolumeName volume name
	ClientToolsVolumeName = "client-tools"
	// ClientToolsMountPath mount path
	ClientToolsMountPath = "/client-tools"
)

// JobPriorityList is job priority from high to low
var JobPriorityList = [...]JobPriority{High, Medium, Low}

// JobID job-id
type JobID = UUID

// ProjSetID projset-id
type ProjSetID = UUID

// ProjID proj-id
type ProjID = UUID

// ZoneID zone-id
type ZoneID = UUID

// ClusterID cluster-id
type ClusterID = UUID

// ModelVersionID model-version-id
type ModelVersionID = UUID

// QuotaID quota_id
type QuotaID = UUID

// QueueID queue_id
type QueueID = UUID

// ExperimentID experiment-id
type ExperimentID = UUID

// PodID pod-id
type PodID = UUID

// CodeID code-id
type CodeID = UUID

// ConfID conf-id
type ConfID = UUID

// ResourceConfID resource config id
type ResourceConfID = UUID

// State type define
type State int32

const (
	// Pending state
	Pending State = 0
	// Running state
	Running State = 1
	// Succeed state
	Succeed State = 2
	// Failed state
	Failed State = 3
	// Cancelled state
	Cancelled State = 4
	// Starting state
	Starting State = 5
	// Scheduling state
	Scheduling State = 6
)

var (
	// UnTerminatedStates states which job is not terminated
	UnTerminatedStates = []State{Pending, Scheduling, Starting, Running}
)

// ExperimentType type
type ExperimentType int32

const (
	// ExperimentTypeNONE is none
	ExperimentTypeNONE = 0
	// ExperimentNormal is general experiment for airs job
	ExperimentNormal ExperimentType = 1
	// ExperimentWorkspace is workspace experiment
	ExperimentWorkspace ExperimentType = 2
	// ExperimentInfer is triton inference svc
	ExperimentInfer ExperimentType = 3
)

// OperandType type
type OperandType string

const (
	// OperandTypeNormal normal
	OperandTypeNormal OperandType = "job"
	// OperandTypeWorkspace workspace
	OperandTypeWorkspace OperandType = "ws"
)

// AccessMode AccessMode
type AccessMode int32

const (
	// ReadOnly mode
	ReadOnly AccessMode = 0
	// ReadWrite mode
	ReadWrite AccessMode = 1
)

// ProfilerLevel level of profiler
type ProfilerLevel string

const (
	// ProfilerLevelTypical typical
	ProfilerLevelTypical ProfilerLevel = "typical"
	// ProfilerLevelCustom custom
	ProfilerLevelCustom ProfilerLevel = "custom"
)

// ResourceName type
type ResourceName = string

const (
	// ResourceNameAcceleratorModel AcceleratorModel
	ResourceNameAcceleratorModel ResourceName = "ACCELERATOR_MODEL"
	// ResourceNameCPU CPU
	ResourceNameCPU ResourceName = "CPU"
	// ResourceNameMemory MEM
	ResourceNameMemory ResourceName = "MEMORY"
)

const (
	// DefaultPageSize default page size
	DefaultPageSize = 10
	// DefaultLogDisplayLineSize default log display line size
	DefaultLogDisplayLineSize = 100
	// DefaultLogDisplayBytesSize default log display bytes size
	DefaultLogDisplayBytesSize = 102400
)

// ResourceConversionStrategy defines dataType that convert computing resources for JobManager
type ResourceConversionStrategy = int

const (
	// ResourceConversionStrategyPrincipleResource unified PrincipleResource regardless of accelerator
	ResourceConversionStrategyPrincipleResource ResourceConversionStrategy = iota + 1
	// ResourceConvertingStrategyOriginalValue original value from portal
	ResourceConvertingStrategyOriginalValue
)

// WS related info
const (
	// WsSnapshotChannel for redis pub/sub
	WsSnapshotChannel = "wsSnapshot"
	// WsSnapshotStopChannel for redis pub/sub
	WsSnapshotStopChannel = "wsSnapshotStop"
	// WsNerdCtlDir nerdctl dir
	WsNerdCtlDir = "/home/work/bin"
	// WsNerdCtlPath nerdctl path
	WsNerdCtlPath = WsNerdCtlDir + "/nerdctl"
	// HarborPrivateProject dir name
	HarborPrivateProject = "airs-user"
)

// FlagEval related info
const (
	// SysTools ks3 dir
	SysTools = "sys-tools"
	// KS3Util ks3util name
	KS3Util = "ks3util"
	// KS3CheckPointDir checkpoint dir
	KS3CheckPointDir = "ks3util_checkpoint"
)

// NotificationState type
type NotificationState = int32

// OperationHistoryType type
type OperationHistoryType int8

const (
	// OperationHistoryTypeStart start
	OperationHistoryTypeStart = 1
	// OperationHistoryTypeStop stop
	OperationHistoryTypeStop = 2
)

type CopyJobType int32

const (
	// CopyJobTypeUndefined not used
	CopyJobTypeUndefined CopyJobType = iota
	// CopyJobTypeFlagEval for flageval
	CopyJobTypeFlagEval
	// CopyJobTypeManualModel for manual model
	CopyJobTypeManualModel
	// CopyJobTypeWorkOrder for work order
	CopyJobTypeWorkOrder
	// CopyJobTypeHuggingFace for hugging face
	CopyJobTypeHuggingFace
	// CopyJobTypeUploadModelHub for upload model to model-hub
	CopyJobTypeUploadModelHub
)

const (
	// FengdongTestingLabel label for fengdong-testing
	FengdongTestingLabel string = "fengdong-testing"
)

const (
	TritonInferenceModelPrefix string = "inference"
	TritonInferenceConfigDir   string = "infer-config"
	TritonInferenceLooseCMD    string = "tritonserver --model-repository=%s"
)

// compatible with TritonInferenceLooseCMD
var TritonInferenceMediumCMD string = fmt.Sprintf("cp /home/airs-model/%s*/*/*txt /home/airs-model/%s*/ && tritonserver --model-repository=/home/airs-model", TritonInferenceModelPrefix, TritonInferenceModelPrefix)

// incompatible with TritonInferenceLooseCMD
var TritonInferenceStrictMD string = fmt.Sprintf("cp /home/airs-model/%s*/*/%s/*txt /home/airs-model/%s*/ && tritonserver --model-repository=/home/airs-model", TritonInferenceModelPrefix, TritonInferenceConfigDir, TritonInferenceModelPrefix)

const (
	DataPlatformProjSetTag string = "data_platform"
)
