# 1. 概述 (Overview)

本功能旨在允许用户将 Kubernetes 集群中正在运行的容器（如开发环境或训练任务容器）保存为新的镜像，如果不保存，这些容器内的状态变更（如新安装的库、修改的代码）在容器销毁后将丢失。通过本功能，用户可以将当前环境固化为镜像，推送到 Harbor 镜像仓库，并纳入平台的镜像管理模块中，以便后续重复使用或作为基础镜像分发。

# 2. 核心架构 (Architecture)

## 2.1 关键设计决策
采用 "In-Cluster Privileged Job" 模式，而非直接调用 Docker API。
- 安全性：无需在宿主机开启 Docker TCP 端口，减少攻击面。
- 兼容性：通过挂载宿主机 Socket，兼容 Docker 和 Containerd (配合 nerdctl) 运行时。
- 调度性：利用 K8s 调度能力，将打包任务调度到容器所在节点（Node Affinity）。
  
## 2.2 架构图

<img src='../../images/image_save.png' />

# 3. 模块详细设计 (Component Design)

## 3.1 平台中心 (PlatformCenter)

负责接收用户请求、校验参数、生成镜像记录并分发异步任务。

- API 接口: 复用现有的 CreateImage 接口，扩展 SourceType。
  - SourceType: Save (关联常量 models.Save)
  - From: 传入目标容器的标识（如 Development ID）。
- 数据模型:
  - 创建新的 Image 记录，状态置为 Status.Saving 。
  - 创建 Operation 记录，类型为 OperationSave。
- 校验逻辑:
  - 校验目标Pod是否处于 Running 状态。
  - 校验用户对目标的访问权限。
  - 检查目标镜像FQIN是否与现有镜像冲突。
    
## 3.2 镜像工作节点 (ImageWorker)

核心执行模块，负责编排 K8s Job。

### 3.2.1 任务处理流程 (handleSave)
1. 解析任务: 从 operationEnvelope 中获取目标 Pod 信息和目标镜像名称。
2. 定位节点: 调用 Job Manager API 查询目标 Pod 所在的 NodeName 和 ContainerID。
3. 构建 Job Spec:
  - NodeAffinity: 强制 Job 调度到目标 Pod 所在的 NodeName。
  - HostPath Mount:
    - docker.sock 或 containerd.sock -> 挂载到 Job 容器内。
  - Privileged: securityContext.privileged = true (用于访问宿主机资源)。
  - Image: 使用包含 docker CLI 或 nerdctl 工具的辅助镜像（如 ai-platform/image-builder:2.6.0-amd64）。
  - Secret: 挂载 Harbor 的 Push 凭证（docker-config）。
4. 提交 Job: 创建 Job 等待执行。
5. 监控进度: 轮询或 Watch Job 状态。
  - 成功: 更新 DB 镜像状态为 Active，更新镜像大小等元数据。
  - 失败: 更新 DB 镜像状态为 Error，并在 Operation Log 中记录 Job 失败原因。
  - 清理: 无论成功失败，需删除创建的 Job 资源（或依赖 TTLController）。
    
## 3.3 Kubernetes Job 脚本设计

Job 容器内部执行的 Shell 脚本伪代码：
``` bash
#!/bin/sh
set -e

# 输入参数
CONTAINER_RUNTIME=$1   # docker 或 containerd
TARGET_CONTAINER_ID=$2
TARGET_IMAGE_FULL_TAG=$3

# 认证
mkdir -p /root/.docker
cp /etc/secret/config.json /root/.docker/config.json

if [ "$CONTAINER_RUNTIME" = "docker" ]; then
    # 1. Commit: 将容器保存为本地临时镜像
    echo "Committing container $TARGET_CONTAINER_ID..."
    docker commit -m "Saved from platform" "$TARGET_CONTAINER_ID" "$TARGET_IMAGE_FULL_TAG"
    
    # 2. Push: 推送到 Harbor
    echo "Pushing image $TARGET_IMAGE_FULL_TAG..."
    docker push "$TARGET_IMAGE_FULL_TAG"
    
    # 3. Cleanup: 清理本地缓存
    docker rmi "$TARGET_IMAGE_FULL_TAG"
    
elif [ "$CONTAINER_RUNTIME" = "containerd" ]; then
    # 使用 nerdctl 操作 containerd
    # Containerd namespacing might be required (e.g. -n k8s.io)
    
    echo "Committing container (nerdctl) $TARGET_CONTAINER_ID..."
    nerdctl -n k8s.io commit "$TARGET_CONTAINER_ID" "$TARGET_IMAGE_FULL_TAG"
    
    echo "Pushing image (nerdctl) $TARGET_IMAGE_FULL_TAG..."
    nerdctl -n k8s.io push "$TARGET_IMAGE_FULL_TAG"
    
    nerdctl -n k8s.io rmi "$TARGET_IMAGE_FULL_TAG"
fi

echo "Image save completed successfully."
```

# 4. 数据交互与状态机

## 4.1 操作类型 (OperationType)
在 internal_service.go 中已定义：
const (
    OperationSave OperationType = "save"
)

## 4.2 镜像状态流转
- 初始: Saving (正在保存中)
- 成功: Active (Job 完成且 Push 成功)
- 失败: Failed (Job 失败或超时)
  
# 5. 接口定义 (API Definition)

## 5.1 Protobuf 定义 (image.proto)

``` go
CreateImageRequest 结构体：
message CreateImageRequest {
  string name = 2;       // 保存的新镜像名称
  string tag = 3;        // 保存的新镜像 Tag
  string from = 4;       // 来源标识：Container ID 或 Workspace UUID
  string source_type = 8; // "save"
  // ... 其他元数据
}
```

# 6. 安全性考虑 (Security)

1. 权限控制: 执行保存操作的 K8s Job 具有特权（Privileged），Job manger可以用白名单的方式或者(Service Token)严格限制。
2. Socket 隔离: 虽然挂载了 Host Socket，但 Job 生命周期短暂且由系统自动生成，用户无法直接 exec 进入该 Job，降低了逃逸风险。
3. 敏感数据: 镜像保存会将容器内的文件系统（包括可能的敏感环境变量文件、临时文件）完整打包。需在界面提示用户，保存前清理容器内的敏感数据。
  
# 7. 异常处理 (Error Handling)

- 节点不可达: 若 Pod 所在节点 NotReady，Job 无法调度，任务直接失败。
- 空间不足: 节点磁盘空间不足导致 Commit 失败，ImageWorker 捕获 Job 退出码并报错。
- 超时: 设置 Job 的 activeDeadlineSeconds，防止僵尸任务无限期占用资源。