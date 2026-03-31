# 1. 概述 (Overview)

本功能旨在允许用户将 Kubernetes 集群中正在运行的容器（如开发环境或训练任务容器）保存为新的镜像，如果不保存，这些容器内的状态变更（如新安装的库、修改的代码）在容器销毁后将丢失。通过本功能，用户可以将当前环境固化为镜像，推送到 Harbor 镜像仓库，并纳入平台的镜像管理模块中，以便后续重复使用或作为基础镜像分发。

# 2. 核心架构 (Architecture)

## 2.1 关键设计决策

在容器持久化为镜像的实现上，评估了两种主流的架构方案，最终选择了 **特权Job** 的方式。

### 方案一：直接调用宿主机网络 API (弃用)
- **思路**：平台服务直接跨网络连接目标容器所在宿主机的 CRI Daemon API（比如曾经的 Docker Daemon TCP API）。
- **劣势**：
  1. **安全隐患极为突出**：需要强制所有 Kubernetes Node 开放管理组件端口。即使配置 TLS 证书，也会显著增大系统的整体攻击面，并带来沉重的证书分发与运维负担。
  2. **严重缺乏向上兼容性**：强绑定早期的独立 Docker 引擎。随着当前 Kubernetes 主流版本全面弃用 Docker-shim 并转向 Containerd 运行时，后者天然缺乏类似于 Docker 的便捷 HTTP API 机制，使得此方案在较新集群上几近失效。
  3. **复杂网络依赖**：要求平台控制层拥有能够打通访问下层每一台计算节点管理网络的网络环境，路由架构臃肿。

### 方案二：特权Job (采纳方案)
- **思路**：将保存镜像的任务抽象成一个轻量级、一次性的 Kubernetes Job。任务下发时，通过设置 **节点亲和性(NodeAffinity)** 将本 Job 调度至目标容器正在运行的同一节点。该 Job 容器被赋予 `Privileged` 权限，并直接挂载宿主机底层的本地 Socket（即 `/run/containerd/containerd.sock`）。由 Job 容器内部运行的 CLI 工具（如`nerdctl`）接管后续的容器镜像保存与镜像推送逻辑。
- **选择该方案的原因**：
  1. **极佳的安全隔离**：摒弃了暴露宿主机远程端口的作法，所有敏感操作全部在内网环境通过 Local Socket 进行，并将操作权限限定在短暂被拉起的沙盒 Job 生命周期之内。
  2. **完美适配 Containerd 运行时**：在 Kubernetes 全面弃用 Docker-shim 转向 Containerd 的背景下，基于 Job 集成针对 Containerd 开发的 `nerdctl` 工具，能够无缝进行镜像保存。
  3. **利用 K8s 成熟架构保障高可用**：重试退避机制、节点失联容忍、运行态资源调度管控等麻烦问题直接通过复用 Kubernetes 对象机制彻底卸给底座管理端，平台逻辑极其清晰。
  4. **脚本化带来极强可扩展性**：未来任何业务定制逻辑（如：上传前清理临时大文件、同时将镜像分发推送到多个容灾 Registry），只需要更新脚本即可，无需更新平台代码。
  
## 2.2 总体架构与时序图

### 2.2.1 总体组件架构

系统的核心组件架构及其物理流转如下图所示：

```mermaid
graph TD
    User((用户)) -->|发起保存请求| PC[Platform Center]
    PC -->|1. 写入元数据| DB[(Database / 数据库)]
    PC -->|2. 发送异步任务| MQ((Message Queue / 消息队列))
    
    MQ -->|3. 消费任务| Worker[Image Worker]
    Worker -.->|4. gRPC获取容器运行节点| JM[Job Manager]
    Worker -->|7. 回写镜像状态| DB
    Worker -->|5. gRPC请求下发与监控 Job| JM
    
    JM -->|6. 创建 K8s Job 并 Watch 状态| K8s[Kubernetes API Server]
    
    K8s -->|7. 调度到目标容器所在计算节点| NodeArch
    
    subgraph NodeArch [Node Environment K8s Node]
        direction TB
        Socket[/ /run/containerd/containerd.sock /]
        TargetPod[待保存业务容器 DevEnv or Training]
        BuilderJob[特权打包容器 Image Builder Job]
        
        TargetPod -.->|Running on| Socket
        BuilderJob -.->|挂载 HostPath| Socket
        BuilderJob ==>|执行 nerdctl commit| Socket
    end
    
    BuilderJob ==>|执行 nerdctl push| Registry[(Harbor Registry / 镜像仓库)]
```

**组件架构说明**：
1. **Platform Center (控制平面)**：负责接收用户请求，校验目标业务容器所属用户及其当前状态是否允许保存，在数据库中创建处于 `Pending` 状态的镜像记录，并将具体封装后的打包操作指令投递至消息队列 (MQ)，实现了网关层的削峰与异步解耦。
2. **Job Manager**：作为平台资源状态的主要维护者，提供统一的 gRPC 接口。Worker 节点消费到任务后，会首先调用 Job Manager，通过业务实例标识（如 Development ID）换取该实例所在的准确宿主机（NodeName）及容器运行时标识（ContainerID）。
3. **Image Worker (资源编排)**：从 MQ 消费获取保存任务，并在向 Job Manager 解析获得对应的 Node 调度属性和 ContainerID 指标后，生成适配于 Containerd 和 `nerdctl` 环境的 Privileged `Job`，下发至 K8s。同时监听 K8s 中该 `Job` 的成功与否，从而回调修正 DB 中的镜像和操作状态。
4. **Image Builder Job (执行节点)**：利用节点亲和性 (NodeAffinity) 精准调度到目标容器驻留的 K8s 宿主机。Job 内部具备 `nerdctl` CLI 端，依托对于 `containerd.sock` 的共享，直接本地化提交（commit）该临时容器的所有改动，并在同容器网络中完成至远端 Harbor 仓库的分发（push）操作。

### 2.2.2 业务交互时序图

业务交互的具体时序说明如下：

```mermaid
sequenceDiagram
    participant User
    participant PC as Platform Center
    participant DB
    participant MQ
    participant Image Worker
    participant JM as JobManager
    participant K8s
    participant Node
    participant Registry

    User->>PC: 发起 CreateImage 请求 (source_type="save", from=目标ID)
    PC->>PC: 校验目标Pod状态、用户权限及镜像重名
    PC->>DB: 创建 Image (Status=Saving), Operation (Type=OperationSave)
    PC-->>User: 返回 ImageID & OperationID (异步执行)
    PC->>MQ: 投递 Save 任务消息至消息队列

    MQ-->>Worker: 消费 Save 任务消息
    Worker->>JM: 发起 gRPC 调用查询宿主节点
    JM-->>Worker: 返回 NodeName 与实际 ContainerID
    Worker->>Worker: 根据动态上下文构建 Job Spec
    Worker->>K8s: 提交 K8s Job 资源 (绑定 NodeAffinity)

    K8s->>Node: 调度并运行特权 Job 容器
    Node->>Node: 执行 nerdctl commit 固化镜像
    Node->>Registry: 执行 nerdctl push 推送新镜像
    Node-->>K8s: 任务终态 (Completed/Failed)

    Worker->>K8s: 轮询或 Watch Job 运行状态
    K8s-->>Worker: 返回 Job 成功事件
    Worker->>DB: 更新 Image(状态=Active)，及元数据
```

# 3. 模块详细设计 (Component Design)

## 3.1 平台中心 (PlatformCenter)

负责接收用户请求、校验参数、生成镜像记录并分发异步任务。

- API 接口: 复用现有的 `CreateImage` 接口，根据 `SourceType` 的不同执行不同的逻辑。
  - `SourceType`: `save` (关联常量 `models.Save`)
  - `From`: 传入目标开发环境的标识（如 Development ID 等 UUID）。
- 数据模型与数据库交互:
  - 检查镜像或相同命名的 Repo 是否已存在（解决 FQIN 冲突）。
  - 创建新的 Image 记录，初始状态置为 `Status.Pending`。
  - 创建 Operation 记录，类型为 `OperationSave` (`models.SaveOp`)。
- 任务分发:
  - 数据持久化完成后，通过 `enqueueSaveMessage` 将包含源标识、目标镜像信息的任务投递至基础消息队列 (MQ)，触发异步执行流程。
- 校验逻辑:
  - 校验目标目标容器资源/Pod是否处于 Running 状态。
  - 校验用户对目标资源的访问与修改权限。
  - 校验用户与项目的镜像配额 (Quota)。
  - 校验 `exclude_paths` 列表的合法性（如路径格式，需为绝对路径等）。
    
## 3.2 镜像工作节点 (ImageWorker)

核心执行模块，负责编排 K8s Job。

### 3.2.1 任务处理流程 (handleSave)
1. **解析任务**: 从下发的任务载荷 (`payload` 或 `operationEnvelope`) 中获取目标容器来源信息（如开发环境 UUID）、新镜像的存储名称及标签，以及用户指定的忽略路径列表 (`exclude_paths`)。
2. **查询目标容器**: 通过调用 Job Manager 提供的 gRPC 接口，传入上游的业务对象 ID，拿到该开发环境或训练任务当前所被分配调度的底层 `NodeName` 和具体的运行时 `ContainerID`。
3. **构建 Job Spec**:
  - **NodeAffinity**: 强制通过节点亲和性将 Job 调度到目标资源所在的宿主机 (`NodeName`)。
  - **HostPath Mount**:
    - 将宿主机的 `/run/containerd/containerd.sock` 挂载到 Job 容器内部。
  - **Privileged**: 配置 `securityContext.privileged = true` （为操作底层 Socket 和存储做准备）。
  - **Image**: 使用具备基础命令行工具(`nerdctl`) 的工作镜像（例如 `ai-platform/aipilot-image-utils:2.6.0-amd64`）。
  - **Secret**: 经由系统自动下发并在 Pod 中挂载 Registry (Harbor) 的推送凭证文件（也可配置给 `nerdctl`）。
  - **Env/Args**: 将 `exclude_paths` 解析并格式化后（如逗号分隔），通过环境变量或命令行参数的形式传递给 Job 启动脚本。
4. **触发运行**: 通过 K8s API 创建提交 Job 任务资源。
5. **监控与状态同步**: Watch 或定期轮询 Job 下的 Pod 运行状态。
  - **成功**: 成功退出后，更新 DB 中的 `Image` 状态为 `Active` 并回写容量大小等关键元数据；将 `Operation` 保存为成功态。
  - **失败**: 提取 Pod/Job 日志或 Event 作为异常原因，变更 `Image` 和 `Operation` 的态为 `Error`/`Failed`。
  - **清理资源**: 取决于系统的 TTLController 或手动显式删除，回收该批次临时产生的 Job 与 Pod 对象。
    
## 3.3 Kubernetes Job 脚本设计

Job 容器内部执行的 Shell 脚本伪代码：
```bash
#!/bin/sh
set -e

# 输入参数
TARGET_CONTAINER_ID=$1
TARGET_IMAGE_FULL_TAG=$2
# 需要排除的目录，逗号分隔，如 "/workspace/data,/tmp"
EXCLUDE_PATHS=$3

# nerdctl 认证配置 (Harbor 等鉴权)
# 假设 Secret 已经挂载到 /etc/secret/config.json
mkdir -p /root/.docker
cp /etc/secret/config.json /root/.docker/config.json

echo "Starting to save container $TARGET_CONTAINER_ID to $TARGET_IMAGE_FULL_TAG using containerd (nerdctl)..."

# Containerd 命名空间，视具体 K8s 发行版而定，通常 k8s.io 或者是 default
CONTAINERD_NAMESPACE="k8s.io"

# 1. Commit: 将容器保存为本地临时镜像
echo "Committing container $TARGET_CONTAINER_ID..."
# 如果底层工具链(如增强版 nerdctl 或 buildah)支持直接排除目录：
# nerdctl -n $CONTAINERD_NAMESPACE commit --exclude "$EXCLUDE_PATHS" "$TARGET_CONTAINER_ID" "$TARGET_IMAGE_FULL_TAG"
# (此处以伪参数表示排除逻辑，实际需依赖底层镜像保存工具链对特定跳过路径的支持或利用 dockerignore 机制)
nerdctl -n $CONTAINERD_NAMESPACE commit ${EXCLUDE_PATHS:+--exclude "$EXCLUDE_PATHS"} "$TARGET_CONTAINER_ID" "$TARGET_IMAGE_FULL_TAG"

# 2. Push: 推送到 Harbor
echo "Pushing image $TARGET_IMAGE_FULL_TAG..."
nerdctl -n $CONTAINERD_NAMESPACE push "$TARGET_IMAGE_FULL_TAG"

# 3. Cleanup: 清理本地缓存
echo "Cleaning up local image cache..."
nerdctl -n $CONTAINERD_NAMESPACE rmi "$TARGET_IMAGE_FULL_TAG"

echo "Image save completed successfully."
```

# 4. 接口设计 (API Design)

复用并扩展 `/api/v1/images` 接口。

## 4.1 Create Image 接口扩展
**POST** `/api/v1/images`

**Request Body:**
```json
{
  "name": "my-saved-env",
  "project_id": "proj-xxx",
  "source_type": "save",
  "source_id": "dev-env-uuid-xxx",
  "description": "Saved from development environment",
  "exclude_paths": ["/data", "/tmp/cache"],
  "tags": ["v1.0"]
}
```

- `source_type`: 新增枚举值 `save`。
- `source_id`: 当 `source_type` 为 `save` 时，传入目标开发环境或任务的 ID。
- `exclude_paths`: (可选) 字符串数组，指定在镜像构建时排除的目标容器内部文件或目录的绝对路径，这部分数据将不会存入到新镜像中。

**Response:**
```json
{
  "image_id": "img-xxx",
  "operation_id": "op-xxx"
}
```

# 5. 数据库设计 (Database Design)

## 5.1 Image 表扩展或状态梳理
表名: `image`

无需新增字段，但需明确状态流转：
- `status`: 初始为 `Saving`，成功后转为 `Active`，失败转为 `Error`。
- `source_type`: 增加 `save` 类型。
- `source_id`: 记录来源的容器所属的工作负载 ID（如开发环境实例 ID）。

## 5.2 Operation 表记录
表名: `operation`

- `type`: `OperationSave`
- `resource_type`: `image`
- `resource_id`: 关联的 `image_id`
- `status`: 初始 `Pending`/`Running`，终态 `Completed`/`Failed`。

# 6. 异常与错误处理 (Error Handling)

- **目标容器不存在或未运行**: 在 PlatformCenter 阶段直接报错拦截。
- **目标节点不可达或调度失败**: Job 在 K8s 中会处于 Pending 状态，ImageWorker 需设置超时机制（如设置 `activeDeadlineSeconds`），超时后置为 Failed。
- **镜像推送失败 (仓库鉴权/网络)**: K8s Job 执行报错退出，ImageWorker 捕获 Pod 失败状态及日志，更新 Operation 和 Image 状态为 Error，并提取错误日志展示给用户。
- **空间配额超限**:
  - Image 配额超限：PlatformCenter 阶段校验并拦截。
  - 存储空间满：容器 commit 或 push 过程中可能会由于节点磁盘或 Registry 磁盘满导致失败，需要在失败时清理本地遗留的无用镜像。

# 7. 安全性考虑 (Security)

1. 权限控制: 执行保存操作的 K8s Job 具有特权（Privileged），Job manger可以用白名单的方式或者(Service Token)严格限制。
2. Socket 隔离: 虽然挂载了 Host Socket，但 Job 生命周期短暂且由系统自动生成，用户无法直接 exec 进入该 Job，降低了逃逸风险。
3. 敏感数据: 镜像保存会将容器内的文件系统（包括可能的敏感环境变量文件、临时文件）完整打包。需在界面提示用户，保存前清理容器内的敏感数据。
  
# 7. 异常处理 (Error Handling)

- 节点不可达: 若 Pod 所在节点 NotReady，Job 无法调度，任务直接失败。
- 空间不足: 节点磁盘空间不足导致 Commit 失败，ImageWorker 捕获 Job 退出码并报错。
- 超时: 设置 Job 的 activeDeadlineSeconds，防止僵尸任务无限期占用资源。