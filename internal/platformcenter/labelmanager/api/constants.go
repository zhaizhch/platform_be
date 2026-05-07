// Package api defines constants for the label manager module.
package api

// Label task serving configuration constants.
const (
	// TaskTypeLabelApp is the serving task type for label studio application.
	TaskTypeLabelApp int32 = 200

	// DeployModeSingleNodeCPU is the deploy mode for single node CPU deployment.
	DeployModeSingleNodeCPU int32 = 1

	// DefaultDesiredReplicas is the default number of replicas for label tasks.
	DefaultDesiredReplicas int32 = 1

	// RuntimeNameLabelStudioAMD64 is the runtime name for Label Studio on x86_64 architecture.
	RuntimeNameLabelStudioAMD64 = "app-rt26.1-labelstudio-amd64"

	// RuntimeNameLabelStudioARM64 is the runtime name for Label Studio on arm64 architecture.
	RuntimeNameLabelStudioARM64 = "app-rt26.1-labelstudio-arm64"
)

// Label Studio custom backend configuration constants.
// Note: Ports, timeout, and paths are now loaded from configmap via labelmanagerconfig package.
// These constants serve as fallback defaults if config is not available.
const (
	// CustomBackendInferPath is the inference path for Label Studio (loaded from configmap).
	// Default: "/"
	CustomBackendInferPath = "/"

	// CustomBackendStartupTimeoutSec is the startup timeout in seconds (loaded from configmap).
	// Default: 600 seconds
	CustomBackendStartupTimeoutSec = 600

	// CustomBackendHasUI indicates Label Studio has a UI interface.
	CustomBackendHasUI = true

	// CustomBackendServicePort is the main service port for Label Studio UI (loaded from configmap).
	// Default: 8085
	CustomBackendServicePort = 8085

	// CustomBackendAgentPort is the agent service port for AI annotation and export functionality (loaded from configmap).
	// Default: 9090
	// Used by Controller to access agent's export features and by Label Studio for AI annotation.
	CustomBackendAgentPort = 9090

	// CustomBackendAgentPortName is the K8s Service port name for the agent service.
	CustomBackendAgentPortName = "agent"

	// CustomBackendAgentPortProtocol is the protocol for the agent service port.
	CustomBackendAgentPortProtocol = "TCP"
)

// Label Studio entrypoint configuration constants.
var (
	// EntrypointCommand is the container entry command.
	EntrypointCommand = "/bin/sh"

	// EntrypointArgs is the container startup arguments.
	EntrypointArgs = []string{"/label-studio/entrypoint.sh"}
)

// Label Studio mount configuration constants.
const (
	// ShareDevMountScope is the mount scope for shared development storage.
	ShareDevMountScope = "user"

	// ShareDevMountPath is the mount path for shared development storage.
	ShareDevMountPath = "/workspace/app"

	// LabelStudioDataPath Label Studio 数据挂载路径，容器内（中间图片、导出文件等）
	LabelStudioDataPath = "label_studio_data"
)

// Architecture normalization constants.
const (
	// ArchAMD64 represents the normalized amd64 architecture key.
	ArchAMD64 = "amd64"

	// ArchARM64 represents the normalized arm64 architecture key.
	ArchARM64 = "arm64"
)
