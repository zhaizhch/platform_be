# 镜像构建功能详细技术设计文档

## 1. 概述 (Overview)

本以档旨在设计镜像管理模块中的镜像构建功能。该功能允许用户基于现有镜像或自定义 Dockerfile 构建新的容器镜像。系统将支持基于平台纳管镜像或外部镜像（通过 FQIN 指定）作为基础镜像，并支持在构建过程中安装依赖包（如 apt, dnf, pip 等）。

## 2. 需求分析 (Requirements Analysis)

### 2.1 核心需求
1.  **构建来源支持**：
    *   **基于现有镜像 (Base Image)**：用户指定一个基础镜像，并在其上进行定制（如安装依赖）。
    *   **基于 Dockerfile**：用户直接提供 Dockerfile 内容或文件。
2.  **基础镜像类型**：
    *   **平台纳管镜像**：用户从平台已有的镜像列表中选择。
    *   **外部镜像**：用户提供完整的镜像地址 (FQIN, Fully Qualified Image Name)。
3.  **依赖安装支持**：
    *   在基于现有镜像构建时，支持声明式地指定需要安装的软件包。
    *   支持的包管理器：`apt` (Debian/Ubuntu), `dnf` (CentOS/Fedora/RHEL), `pip` (Python)。

## 3. 系统架构设计 (System Architecture)

### 3.1 模块交互流程

功能实现涉及以下主要模块：
*   **PlatformCenter (API Layer)**: 接收用户构建请求，校验参数，创建镜像记录和操作记录 (Operation)，将任务下发至 ImageWorker。
*   **ImageWorker (Worker Layer)**: 消费构建任务，生成构建上下文 (Context)，调度构建任务（如 K8s Job），监控构建状态。
*   **Kubernetes Cluster**: 运行实际的构建任务 (建议使用 Kaniko)。
*   **Image Registry**: 存储构建完成的镜像。

### 3.2 数据流向
1.  **用户请求** -> **PlatformCenter**: 提交构建配置 (BuildConfig)。
2.  **PlatformCenter** -> **Database**: 创建 `Image` (Status: Building) 和 `ImageOperation` (Type: Build)。
3.  **PlatformCenter** -> **MessageQueue/Database**: 触发异步操作。
4.  **ImageWorker** -> **MessageQueue/Database**: 获取构建任务。
5.  **ImageWorker** -> **K8s Job**: 提交 Kaniko 构建任务（包含生成的 Dockerfile 或 Context）。
6.  **K8s Job** -> **Registry**: 推送构建好的镜像。
7.  **ImageWorker** -> **Database**: 更新镜像状态为 Active 或 Failed。

## 4. 接口设计 (API Design)

### 4.1 创建构建任务接口

**Method**: `POST`
**Path**: `/api/v2/images/build`

**Request Body (`ImageBuildRequest`)**:

```json
{
  "name": "my-custom-image",
  "tag": "v1.0",
  "description": "Image built with custom dependencies",
  "project_id": "proj-123",
  "build_source": {
    "type": "base_image", // 或 "dockerfile"
    
    // 当 type="base_image" 时有效
    "base_image": {
      "source_type": "platform", // 或 "external"
      "image_id": "img-platform-123", // 当 source_type="platform"
      "fqin": "docker.io/library/python:3.9" // 当 source_type="external"
    },
    "dependencies": [
      {
        "manager": "apt",
        "packages": ["git", "curl"]
      },
      {
        "manager": "pip",
        "packages": ["numpy", "pandas"]
      }
    ],

    // 当 type="dockerfile" 时有效
    "dockerfile_content": "FROM ubuntu:20.04\nRUN ..."
  }
}
```

**Response**:
```json
{
  "operation_id": "op-12345", // 用于查询进度
  "image_id": "img-new-123"   // 预创建的镜像ID
}
```

## 5. 数据模型设计 (Data Model)

### 5.1 数据库变更

无需新增表，但需扩展现有枚举值。

1.  **Image SourceType**:
    *   在 `internal/platformcenter/imagemanager/models/image.go` 中，确认已存在 `Build` 类型。

2.  **Operation Type**:
    *   在 `internal/imageworker/internalservice/internal_service.go` 中增加 `OperationBuild` 常量。
    *   在 `internal/platformcenter/imagemanager/models/operation.go` 中确认 `BuildOp` 枚举。

### 5.2 消息队列 Payload 定义

在 `internal/platformcenter/imagemanager/utils/utils.go` 中新增 `ImageBuildMessage`：

```go
type ImageBuildMessage struct {
    OperationID   string            `json:"operation_id"`
    ImageID       string            `json:"image_id"`
    ProjectID     string            `json:"project_id"`
    BuildType     string            `json:"build_type"` // "dockerfile" or "base_image"
    
    // 构建上下文信息
    Dockerfile    string            `json:"dockerfile,omitempty"` // Dockerfile 内容
    BaseImage     string            `json:"base_image,omitempty"` // 基础镜像 FQIN
    Dependencies  []DependencyItem  `json:"dependencies,omitempty"`
    
    TargetFQIN    string            `json:"target_fqin"` // 目标推送到哪里
    TraceID       string            `json:"trace_id"`
}

type DependencyItem struct {
    Manager  string   `json:"manager"` // "apt", "dnf", "pip"
    Packages []string `json:"packages"`
}
```

## 6. 详细实现方案 (Detailed Implementation)

### 6.1 Dockerfile 动态生成逻辑

当用户选择 "基于现有镜像" 构建时，ImageWorker 需要根据请求自动生成 Dockerfile。

**逻辑伪代码**:
```go
func GenerateDockerfile(baseImage string, deps []DependencyItem) string {
    dockerfile := fmt.Sprintf("FROM %s\n", baseImage)
    
    for _, dep := range deps {
        switch dep.Manager {
        case "apt":
            // 自动处理 update 和 cleanup 以减小镜像体积
            pkgs := strings.Join(dep.Packages, " ")
            dockerfile += fmt.Sprintf("RUN apt-get update && apt-get install -y %s && rm -rf /var/lib/apt/lists/*\n", pkgs)
        case "dnf":
            pkgs := strings.Join(dep.Packages, " ")
            dockerfile += fmt.Sprintf("RUN dnf install -y %s && dnf clean all\n", pkgs)
        case "pip":
            pkgs := strings.Join(dep.Packages, " ")
            dockerfile += fmt.Sprintf("RUN pip install --no-cache-dir %s\n", pkgs)
        }
    }
    return dockerfile
}
```

### 6.2 ImageWorker 处理流程

ImageWorker 的 `handleBuild` 方法执行步骤：

1.  **解析 Payload**: 获取构建配置。
2.  **准备构建上下文 (Context)**:
    *   如果提供了 `Dockerfile` 内容，直接使用。
    *   如果基于 `BaseImage`，调用 `GenerateDockerfile` 生成内容。
    *   将 Dockerfile 上传至对象存储 (MinIO) 或通过 Kubernetes ConfigMap/Secret 挂载给构建 Job。
3.  **解析基础镜像地址**:
    *   如果是平台镜像，通过 `imageCfg` 和 `clients.Registry` 解析出内部可访问的 Pull 地址。
    *   如果是外部镜像，直接使用 FQIN。
4.  **创建 Kubernetes Build Job**:
    *   使用 **Kaniko** (gcr.io/kaniko-project/executor) 镜像。
    *   **Args**:
        *   `--dockerfile=<path-to-dockerfile>`
        *   `--destination=<target_fqin>`
        *   `--context=<context-source>` (如果是纯 Dockerfile 构建，可以使用 `git://` 或 `s3://`，简单情况可使用标准输入或 ConfigMap)。
    *   **Authentication**: 挂载 Push 权限的 Secret (用于推送到内部 Registry)。
5.  **监控 Job 状态**:
    *   轮询或 Watch Job 状态。
    *   **Success**: 更新 Image Status 为 `Active`，更新 Operation 为 `Completed`。
    *   **Failure**: 更新 Image Status 为 `Failed`，记录错误日志。

### 6.3 异常处理
*   **构建超时**: 设置 Job 的 `activeDeadlineSeconds`。
*   **依赖安装失败**: 用户提供的包名错误会导致 `RUN` 指令失败，Kaniko Job 会失败，正确捕获并反馈错误信息给用户。

## 7. 依赖组件
*   **Kaniko**: 用于在 Kubernetes 中无特权构建镜像。
*   **Kubernetes Client**: ImageWorker 需要操作 K8s API (创建 Job, ConfigMap, Secret)。

## 8. 安全性考虑
1.  **基础镜像信任**: 建议对 "External FQIN" 进行白名单限制或扫描，防止恶意镜像。
2.  **资源隔离**: 构建 Job 应运行在隔离的 Namespace 或通过 ResourceQuota 限制资源使用。
3.  **密钥安全**: 推送镜像的凭证应通过 K8s Secret 安全挂载。

