// Package workspaceutil provides workspaceutil functions for workspace.
package workspaceutil

import "fmt"

// Workspace 开发环境相关常量
const (
	// CustomBackendProtocol  自定义后端配置常量
	CustomBackendProtocol                = "custom"      // 协议类型
	CustomBackendInferPath               = "/"           // 推理路径
	CustomBackendStartupTimeoutSec int32 = 600           // 启动超时时间（秒）
	CustomBackendAuthMode                = "passthrough" // 认证模式
	CustomBackendHasUI                   = true          // 是否有UI界面

	// ShareDevMountScope 共享开发挂载配置常量
	ShareDevMountScope = "user"             // 挂载范围
	ShareDevMountPath  = "/home/workspace/" // 挂载路径
	// CondaEnvMountPath conda 环境变量
	CondaEnvMountPath = "/opt/conda/envs"
	// CondaPkgsMountPath conda 环境变量
	CondaPkgsMountPath = "/opt/conda/pkgs"

	// ServingRuntimeName ServingConfig 服务配置常量
	ServingRuntimeName = "app-default" // 运行时名称
	// TaskTypeApp 任务类型常量
	TaskTypeApp int32 = 210 // APP类型（开发环境属于APP）
	// DeployModeNonDistributed 部署模式常量
	DeployModeNonDistributed int32 = 1 // 非分布式模式（CPU/GPU）
	// DeployModeNonDistributedWithGPU  （CPU/GPU）
	DeployModeNonDistributedWithGPU int32 = 2
	// DefaultDesiredReplicas 期望副本数常量
	DefaultDesiredReplicas int32 = 1 // 开发环境默认为单副本

	// OperationStartWorkspace 工作空间操作名称常量
	OperationStartWorkspace    = "StartWorkspace"       // 启动工作空间
	OperationStopWorkspace     = "StopWorkspace"        // 停止工作空间
	OperationDeleteWorkspace   = "DeleteWorkspace"      // 删除工作空间
	OperationUpdateWorkspace   = "UpdateWorkspace"      // 更新工作空间
	OperationExtendWorkspace   = "ExtendWorkspaceLease" // 续期工作空间
	OperationWebLoginWorkspace = "WebLoginWorkspace"    // Web登录工作空间

	// ExtraConfigJobID ExtraConfig key 常量
	ExtraConfigJobID = "job_id" // job_id 在 ExtraConfig 中的 key

	// EnvTypeJupyter EnvType 开发环境类型常量
	EnvTypeJupyter = "jupyter" // Jupyter Notebook/Lab 环境
	EnvTypeSSH     = "ssh"     // SSH 远程开发环境
	EnvTypeVSCode  = "vscode"  // VSCode Web 开发环境

	// EnvWorkspacePersonalStoragePath 工作空间个人存储路径环境变量
	EnvWorkspacePersonalStoragePath = "WORKSPACE_PERSONAL_STORAGE_PATH"
	// EnvWorkspaceModelPath 工作空间模型路径环境变量
	EnvWorkspaceModelPath = "WORKSPACE_MODEL_PATH"
	// EnvWorkspaceDatasetPath 工作空间数据集路径环境变量
	EnvWorkspaceDatasetPath = "WORKSPACE_DATASET_PATH"
	// EnvWorkspaceSharedStoragePath 工作空间共享存储路径环境变量
	EnvWorkspaceSharedStoragePath = "WORKSPACE_SHARED_STORAGE_PATH"

	// JupyterLabSuffix  JupyterLab后缀
	JupyterLabSuffix = "lab/tree"
	// JupyterLabLoginURI Jupyter后缀
	JupyterLabLoginURI = "/lab?token="
)

// EntrypointCommand 容器入口点配置变量（因为slice不能作为const）
var (
	EntrypointCommand = "bash" // 使用bash执行命令以支持环境变量展开
)

// BuildEntrypointArgs 构建容器启动参数
// workspaceID: 工作空间ID，用作Jupyter的token
// workDir: 工作目录路径
// servicePort: 服务端口号
func BuildEntrypointArgs(workspaceID string, servicePort int32) []string {
	// 使用 bash -c 执行 jupyter lab 命令，以便 shell 能够展开环境变量 AIPILOT_APP_HTTP_PATH_PREFIX
	// 注意：必须使用 bash -c 才能让 shell 展开 ${AIPILOT_APP_HTTP_PATH_PREFIX}
	// 参数说明：
	// --ip=0.0.0.0: 监听所有网络接口
	// --port: 监听端口（由 servicePort 指定）
	// --ServerApp.base_url: 使用环境变量 AIPILOT_APP_HTTP_PATH_PREFIX 设置基础URL
	// --ServerApp.token: 设置访问token（使用workspaceID）
	// --allow-root: 允许以root用户运行（容器环境通常需要）
	return []string{
		"-c",
		"exec jupyter lab " +
			"--ip=0.0.0.0 " +
			fmt.Sprintf("--port=%d ", servicePort) +
			"--ServerApp.base_url=${AIPILOT_APP_HTTP_PATH_PREFIX} " +
			"--ServerApp.token=" + workspaceID + " " +
			"--ServerApp.root_dir=/ " +
			"--allow-root",
	}
}
