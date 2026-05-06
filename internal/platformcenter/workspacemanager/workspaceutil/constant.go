// Package workspaceutil provides workspaceutil functions for workspace.
package workspaceutil

// Workspace 开发环境相关常量
const (
	// CustomBackendProtocol  自定义后端配置常量
	CustomBackendProtocol          = "custom"      // 协议类型
	CustomBackendInferPath         = "/"           // 推理路径
	CustomBackendStartupTimeoutSec = 600           // 启动超时时间（秒）
	CustomBackendAuthMode          = "passthrough" // 认证模式
	CustomBackendHasUI             = true          // 是否有UI界面

	// ShareDevMountScope 共享开发挂载配置常量
	ShareDevMountScope = "user"           // 挂载范围
	ShareDevMountPath  = "/workspace/app" // 挂载路径

	// ServingRuntimeName ServingConfig 服务配置常量
	ServingRuntimeName = "app-default" // 运行时名称

	// TaskTypeApp 任务类型常量
	TaskTypeApp = 210 // APP类型（开发环境属于APP）

	// DeployModeNonDistributed 部署模式常量
	DeployModeNonDistributed int32 = 1 // 非分布式模式（CPU/GPU）

	// DeployModeNonDistributedWithGPU  （CPU/GPU）
	DeployModeNonDistributedWithGPU int32 = 2

	// DefaultDesiredReplicas 期望副本数常量
	DefaultDesiredReplicas = 1 // 开发环境默认为单副本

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

	// EnvAppHTTPPathPrefix ContainerEnvironment 容器环境变量常量
	EnvAppHTTPPathPrefix = "AIPILOT_APP_HTTP_PATH_PREFIX" // 应用HTTP路径前缀环境变量

	// JupyterLabSuffix  JupyterLab后缀
	JupyterLabSuffix = "lab"
	// JupyterLabLoginURI Jupyter后缀
	JupyterLabLoginURI = "/lab?token="
)

// EntrypointCommand 容器入口点配置变量（因为slice不能作为const）
var (
	EntrypointCommand = "tini" // 容器入口命令
)

// BuildEntrypointArgs 构建容器启动参数
// workspaceID: 工作空间ID，用作Jupyter的token
// workDir: 工作目录路径
func BuildEntrypointArgs(workspaceID string, workDir string) []string {
	// -g: tini的全局模式
	// --: 分隔符，后面的参数传递给子进程
	// start.sh: Jupyter启动脚本
	// start-notebook.py: Notebook启动脚本
	// 后续参数通过shell从环境变量中读取并传递
	// 注意：
	// 1. 使用 \\\" 转义双引号，确保 YAML 序列化后 shell 能正确展开环境变量
	// 2. token 使用单引号包裹
	return []string{
		"-g", "--",
		"bash", "-c",
		"start.sh start-notebook.py " +
			"--ServerApp.base_url=\\\"${AIPILOT_APP_HTTP_PATH_PREFIX}\\\" " +
			"--ServerApp.root_dir='" + workDir + "' " +
			"--ServerApp.token='" + workspaceID + "' " +
			"--allow-root",
	}
}
