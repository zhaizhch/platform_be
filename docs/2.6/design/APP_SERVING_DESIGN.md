# Infercenter & InferProxy APP 部署支持 -- 设计文档与深度 Review

---

## 1. 系统概述

系统由两个核心组件构成，共同支撑在线推理（Inference）和应用部署（APP）两大类场景：

- **Infercenter**（`internal/platformcenter/servingmanager/`）：控制面核心服务，负责 ServingTask 全生命周期管理（创建/启动/扩缩容/停止/删除）、InferService 发布管理、K8s 资源编排。
- **InferProxy**（`internal/inferproxy/`）：数据面网关组件，作为 Envoy External Processor 运行，负责请求鉴权、路由分发、限流。

---

## 2. 整体架构

```mermaid
flowchart TB
    subgraph client [Client Layer]
        WebUI[Web UI / SDK]
    end

    subgraph controlPlane [Control Plane]
        IC[Infercenter<br/>gRPC:22111 / HTTP:22113]
        JM[JobManager]
        QM[QuotaManager]
        IAM[IAM Service]
    end

    subgraph dataPlane [Data Plane]
        Envoy[Envoy Gateway]
        IP[InferProxy<br/>ExtProc gRPC:22121]
    end

    subgraph k8s [Kubernetes]
        Deploy[Deployment / RayCluster]
        Svc[K8s Service]
        Route[HTTPRoute]
        CM[ConfigMap]
    end

    WebUI -->|"REST /api/v2/apps<br/>/api/v2/onlineinference"| IC
    IC --> JM
    IC --> QM
    IC --> IAM
    IC -->|"Create K8s Resources"| Deploy
    IC --> Svc
    IC --> Route
    IC --> CM

    WebUI -->|"Data-plane request<br/>/apps/... or /openapps/... or /serving/..."| Envoy
    Envoy -->|ext_proc stream| IP
    IP -->|"AuthorizeAppService<br/>AuthorizeInferenceService"| IC
    Envoy --> Svc
    Svc --> Deploy
```

### 组件职责

| 组件 | 端口 | 职责 |
|------|------|------|
| Infercenter | gRPC:22111 / HTTP:22113 | 控制面：ServingTask/InferService 全生命周期管理，K8s 资源编排 |
| InferProxy | ExtProc gRPC:22121 / Monitor:22122 | 数据面：Envoy 外部处理器，请求鉴权、路由分发、限流 |
| JobManager | - | 作业管理：接收 Infercenter 下发的作业请求，管理 K8s workload 生命周期 |
| QuotaManager | - | 配额管理：资源配额校验与扣减 |
| IAM | - | 身份认证与授权：平台级别的权限检查 |

---

## 3. 核心领域模型

### 3.1 ServingTaskType -- 范围编码设计

使用数值段同时表达主类型和子类型（`api/types.go:114-158`）：

| 编码段 | 大类 | 子类型 | 说明 |
|-------|------|--------|------|
| 0 | INFERENCE | Unspecified | 向后兼容（等同 100） |
| 100 | INFERENCE | Inference | LLM 模型推理（默认） |
| 101 | INFERENCE | InferenceFunction | 带模型的函数推理（预留） |
| 300 | APP | AppGeneral | 通用自定义应用 |
| 301 | APP | AppAgent | AI Agent |
| 302 | APP | AppMCPServer | MCP 协议服务器 |

关键行为方法：

```go
func (t ServingTaskType) IsInference() bool        // == 0 || (>= 100 && < 200)
func (t ServingTaskType) IsApp() bool              // >= 300 && < 400
func (t ServingTaskType) RequiresModel() bool      // IsInference
func (t ServingTaskType) ForbidsModel() bool       // IsApp
func (t ServingTaskType) RequiresCustomBackend() bool // IsApp
func (t ServingTaskType) NeedsModelStorage() bool  // IsInference
func (t ServingTaskType) ShouldExposeMetrics() bool // IsInference
```

**Review 评价**：范围编码设计优雅，一个 int32 字段同时承载主类型和子类型信息，支持 SQL 范围过滤（`WHERE task_type >= 300 AND task_type < 400`），扩展性好（200-299 可预留给未来新大类）。方法族覆盖了所有类型差异化行为，使得上层逻辑无需硬编码 if/else。

### 3.2 CustomBackendConfig

`api/servingtask.go` 定义了完整的自定义后端配置：

```go
type CustomBackendConfig struct {
    // 镜像配置
    RuntimeImage string                    // 容器镜像（必填）

    // 启动配置（二选一）
    UserCommand string                     // Launcher 模式: 通过 DL_USER_CMD 传给内置 launcher
    Entrypoint  *Entrypoint               // 容器入口点模式: 直接覆盖 K8s command/args

    // 协议配置
    Protocol        string                 // "openai"（默认）| "custom"
    InferPath       string                 // 主推理路径（custom 协议必填）
    ExtraInferPaths []string               // 额外推理路径（多端点场景）

    // 网络配置
    ServicePort int32                      // 服务端口（默认 8000）

    // 健康检查与启动配置
    ReadinessPath     string               // Readiness 路径（默认 "/health"）
    StartupTimeoutSec int32                // 启动超时（默认 300s）

    // Metrics 配置
    MetricsPort   int32                    // Metrics 端口（0 则使用 service_port）
    MetricsPath   string                   // Metrics 路径（默认 "/metrics"）
    ExposeMetrics *bool                    // nil = 使用 task_type 默认值

    // 自定义注解
    Annotations map[string]string          // Pod 注解（自动加前缀 custom.bjuci.io/）

    // ConfigMap 挂载（APP 类型专用）
    ConfigFileContent string               // 配置文件内容（最大 1MB）
    ConfigMountPath   string               // 挂载全路径（含文件名，必须以 / 开头）

    // 鉴权模式（仅 APP 类型生效）
    AuthMode string                        // "platform"（默认）| "passthrough"

    // UI 标记（APP 类型专用）
    HasUI bool                             // 是否包含 Web UI，前端据此展示 UI 入口

    // 额外端口（APP 类型专用）
    ExtraServicePorts []ExtraPort          // 额外 K8s Service 端口（集群内部访问，最多 5 个）

    // 持久存储（APP 类型专用）
    EnableStorage    bool                  // 启用共享文件系统持久存储
    StorageMountPath string                // 容器内挂载路径（默认 "/data"）
}

type ExtraPort struct {
    Name     string                        // 端口名称（K8s Service port name）
    Port     int32                         // 端口号
    Protocol string                        // "TCP"（默认）| "UDP"
}
```

**InferPath 在 APP 中的语义**：对于 APP 类型，`InferPath` 作为服务路径前缀（Service Prefix）使用，默认补全为 `"/"`（catch-all），即 `/apps/<task_id>/...` 下的所有请求都会转发给后端。如果 APP 仅在特定路径下服务（如 `/api`），可显式设置 `InferPath = "/api"`。

### 3.3 ServingTaskPO -- 统一持久化模型

APP 和 Inference 共用同一张 `infer_serving` 表，通过 `task_type` 字段区分：

```go
type ServingTaskPO struct {
    ServingTaskInfo                        // 嵌入基础信息（ID, Name, State, TaskType, ModelInfo 等）
    Description   string                   // 服务描述
    Resources     *ServingResourceDemand   // 资源配置（JSONB）
    ServingConfig *ServingConfig           // 服务配置（JSONB，含 CustomBackend）
    LastReplicas  *ServingScaleInfo        // 上次副本配置（用于 cancel_scale 回滚）
    Epoch         int32                    // 纪元号
    RuntimeInstance *ServingInstancePO     // 运行时实例（关联查询）
}
```

APP 的 `ModelInfo` 为合成的 placeholder（`app-{task_id后8位}`），仅用于 K8s 资源命名，不关联真实模型。

### 3.4 运行时常量

| 常量 | 值 | 说明 |
|------|-----|------|
| `RuntimeNameCustom` | `"custom"` | Inference 自定义后端的 runtime_name |
| `RuntimeNameAppDefault` | `"app-default"` | APP 类型内置默认运行时定义名称 |
| `RuntimeTypeInfer` | `"dl-inference"` | Inference 运行时类型标签 |
| `RuntimeTypeApplication` | `"application"` | APP 运行时类型标签 |

---

## 4. Inference vs APP 行为差异汇总

| 维度 | Inference (1xx) | APP (3xx) |
|------|----------------|-----------|
| model_id | 必填 | 禁止 |
| custom_backend | 可选 | 必填（含 runtime_image） |
| 模型存储卷 | 挂载 | 不挂载 |
| ServedName | 从模型元数据生成 | `app-{task_id后8位}` |
| 网关路径 | `/serving/<served_name>/...` | platform: `/apps/<task_id>/...`; passthrough: `/openapps/<task_id>/...` |
| K8s Service selector | `ServedModelIDLabel` | `aipilot.bjuci.io/id` (task ID) |
| Prometheus 采集 | 默认开启 | 默认关闭（可通过 expose_metrics 覆盖） |
| Runtime 类型 | `dl-inference` | `application` |
| K8s 模板路径 | `dl-inference/default` 或 `dl-inference/custom` | `application/default` |
| 健康状态来源 | Health Poller（主动探测） | K8s Readiness 回调（被动） |
| 数据面鉴权 | `AuthorizeInferenceService`（按 model_id） | platform: `AppAuthHandler` → `AuthorizeAppService`; passthrough: `PassthroughHandler`（本地放行） |
| auth_mode | N/A | platform（默认，路径 `/apps/`）/ passthrough（路径 `/openapps/`） |
| InferPath 默认值 | OpenAI: `/v1`; Custom: 必填 | `"/"`（catch-all，作为服务路径前缀） |
| HasUI | N/A | 可选，标记是否包含 Web UI |
| ExtraServicePorts | N/A | 可选，额外 K8s Service 端口（集群内部访问） |
| 持久存储 | 不支持 | 可选（`enable_storage`），挂载共享文件系统子目录到容器 |
| Publish 操作 | 支持 | 后续迭代支持 |
| Cookie 认证 | 不支持 | 支持（InferProxy Cookie fallback） |

---

## 5. 控制面（Infercenter）详细分析

### 5.1 分层架构

```mermaid
flowchart TB
    subgraph serviceLayer [Service Layer - gRPC Handlers]
        SH[servingtask_handler.go]
        IH[inferservice_handler.go]
    end

    subgraph usecaseLayer [Usecase Layer - Business Logic]
        TM[servingtask_mgr.go]
        IM[inferservice_mgr.go]
    end

    subgraph repoLayer [Repo Layer - Data Access]
        TR[servingtask_repo.go]
        IR[inferservice_repo.go]
        InsR[servinginstance_repo.go]
    end

    subgraph infraLayer [Infra Layer - K8s Adapters]
        BC[builder_common.go]
        BS[builder_single.go]
        BM[builder_multi.go]
        DA[deployment_adapter.go]
        SA[stormservice_adapter.go]
    end

    SH --> TM
    IH --> IM
    TM --> TR
    TM --> InsR
    IM --> IR
    TM --> BC
    BC --> BS
    BC --> BM
    BS --> DA
    BM --> DA
```

### 5.2 请求路径策略

`servingtask_handler.go` 实现了基于 `x-original-uri` 的路径族检测：

- `/api/v2/apps` -> `requestPathFamilyApp`: 仅接受 3xx task_type，未指定时默认补成 300
- `/api/v2/onlineinference` -> `requestPathFamilyInference`: 拒绝 3xx task_type

同一套 gRPC RPC 通过 protobuf `additional_bindings` 注册双路径，handler 层通过路径策略做类型隔离。这是一种轻量级的路径多态设计，避免了为 APP 和 Inference 各写一套几乎相同的 RPC handler。

路径策略应用范围：
- **Create**: `applyServingTaskCreatePathPolicy` -- 校验 task_type 与路径匹配，补充默认 task_type
- **Get/Update/Delete/Start/Stop/Scale/Batch**: `enforceServingTaskFamilyForPath` -- 确保操作的 task 属于当前路径族
- **List**: 自动注入 `TaskTypeFamily` 过滤条件，确保列表查询只返回对应族的任务
- **Report**: 统计接口同样按路径族过滤

### 5.3 APP 创建流程

`servingtask_mgr.go` 中 `validateAndCompleteApp()` 的校验与补全步骤：

```mermaid
flowchart LR
    A[请求入口] --> B{taskType.IsApp?}
    B -->|Yes| C[validateAndCompleteApp]
    B -->|No| D[preCheckModel + validateInference]
    C --> C1[1. 防御性置空 ModelInfo]
    C1 --> C2[2. 校验 custom_backend 必填]
    C2 --> C3["3. 生成 placeholder ServedName<br/>app-{task_id后8位}"]
    C3 --> C4["4. 设置 auth_mode 默认值 platform"]
    C4 --> C5["5. InferPath 默认补 /"]
    C5 --> C6[6. 校验 ConfigFile 和 ConfigMountPath]
    C6 --> C7[7. 校验 ExtraServicePorts]
    C7 --> C8[8. 校验 Storage 配置]
    C8 --> C9[9. 校验 deploy_mode 和资源]
    C9 --> C10[10. 校验 custom_backend 镜像 UUID]
```

校验规则：
- `model_id` 非空 -> 400 错误（APP 类型禁止传入 model_id）
- `custom_backend` 为空或 `runtime_image` 为空 -> 400 错误
- `config_mount_path` 不以 `/` 开头 -> 400 错误
- `config_file_content` 非空但 `config_mount_path` 为空 -> 400 错误
- `InferPath` 为空时自动补全为 `"/"`
- `ExtraServicePorts` 校验：
  - 端口名不能与 `serve`/`metrics` 保留名冲突
  - 端口号不能与 `ServicePort`/`MetricsPort` 冲突
  - 端口名和端口号不能有重复
- `Storage` 校验：
  - `enable_storage=true` 时，`storage_mount_path` 默认为 `"/data"`
  - `storage_mount_path` 必须以 `/` 开头（绝对路径）

### 5.4 K8s 资源编排

#### Builder 选择

按 `DeployMode` 选择不同的 Builder：

| DeployMode | Builder | 说明 |
|-----------|---------|------|
| SingleCPU / Single | SingleNodeBuilder | 单节点部署 |
| Multi | MultiNodeBuilder | 多节点分布式部署 |
| XpYdMulti / XpYdPool | PDSeparationBuilder | P/D 分离部署 |

#### APP 与 Inference 的编排差异

| 编排维度 | Inference | APP |
|---------|-----------|-----|
| 模板路径 | `dl-inference/default` 或 `dl-inference/custom` | `application/default` |
| 模型存储 | 挂载模型卷（通过 ModelStorage） | 不挂载（ModelStorage = nil） |
| Gateway 路由 | `/serving/<served_name>/...` | platform: `/apps/<task_id>/...`; passthrough: `/openapps/<task_id>/...` |
| Service selector | `ServedModelIDLabel` | `aipilot.bjuci.io/id` (task ID) |
| ConfigMap | 不生成 | 可选（ConfigFileContent -> ConfigMap） |
| Extra Service Ports | N/A | 可选，额外 K8s Service 端口 |
| 持久存储卷 | N/A | 可选（HostPath/PVC 挂载共享文件系统子目录） |
| Runtime 类型标签 | `dl-inference` | `application` |

#### HTTPRoute 构建

```go
func resolveGatewayRouteMeta(ctx *ServingContext) gatewayRouteMeta {
    if api.ServingTaskType(ctx.Task.TaskType).IsApp() {
        prefix := "/apps"  // DefaultGatewayAppPathPrefix (platform 模式)
        if ctx.Task.ServingConfig != nil &&
            ctx.Task.ServingConfig.CustomBackend != nil &&
            ctx.Task.ServingConfig.CustomBackend.AuthMode == "passthrough" {
            prefix = "/openapps"  // DefaultGatewayPassthroughAppPathPrefix
        }
        return gatewayRouteMeta{
            PathPrefix: prefix,
            RouteKey:   ctx.Task.ID.String(),
        }
    }
    return gatewayRouteMeta{
        PathPrefix: "/serving",        // DefaultGatewayInferPathPrefix
        RouteKey:   servedModelName(ctx.Task),
    }
}
```

路径前缀选择逻辑：
- **Inference**: 固定使用 `/serving`
- **APP (platform)**: 使用 `/apps`，数据面请求经 `AppAuthHandler` 做平台鉴权
- **APP (passthrough)**: 使用 `/openapps`，数据面请求经 `PassthroughHandler` 直接放行，零鉴权开销

HTTPRoute 规则根据 `CustomBackendConfig.GetEffectiveInferPaths()` 生成，每条 inferPath 对应一条路由规则，支持路径前缀匹配和路径重写。

#### Extra Service Ports

APP 可声明额外的 K8s Service 端口，用于集群内部 APP 间通信（如 sidecar、gRPC 内部接口等）。

`BuildCustomService` 在生成 K8s Service 时，会将 `ExtraServicePorts` 追加到 Service spec.ports 中：

```go
for _, ep := range customBackend.ExtraServicePorts {
    proto := k8score.ProtocolTCP
    if strings.EqualFold(ep.Protocol, "UDP") {
        proto = k8score.ProtocolUDP
    }
    ports = append(ports, k8score.ServicePort{
        Name: ep.Name, Port: ep.Port, Protocol: proto,
        TargetPort: intstr.FromInt32(ep.Port),
    })
}
```

这些端口仅在集群内部通过 `<service-name>.<namespace>:<port>` 可达，不会暴露到 Gateway/HTTPRoute。

#### APP 持久存储

APP 可启用共享文件系统的持久存储，用于保存应用状态（如 SQLite 数据库、上传文件、缓存等）。

存储路径结构：
```
{SharefsRoot}/development/{org_id}/{project_id}/{user_id}/apps/{task_id}
```

实现位于 `buildAppStorageVolumeAndMount`，根据 `CommonConfig.SharefsMethod` 动态选择：

| SharefsMethod | Volume 类型 | 行为 |
|--------------|------------|------|
| `hostpath` | `HostPath` (`DirectoryOrCreate`) | 使用完整路径，目录不存在时自动创建 |
| `pvc` | `PersistentVolumeClaim` + `SubPath` | 使用 `SharefsPVCName` 对应的 PVC，SubPath 为去掉 SharefsRoot 前缀后的相对路径 |

容器内挂载路径由 `StorageMountPath` 指定（默认 `/data`）。

> **设计决策**: 存储清理不在 APP 删除时执行，留待后续与存储管理服务交互统一清理，避免 Infercenter 挂载用户目录。

### 5.5 健康管理双轨机制

- **Inference**: Health Poller 主动探测，定期轮询 `/health` 端点，更新 `ServingInstancePO.HealthStatus`
- **APP**: `UpdateHealthByK8sReadiness` 基于 JM 的 `readyReplicas` 回调被动更新

APP 健康状态映射规则：

| 条件 | 健康状态 | 枚举值 |
|------|---------|--------|
| `readyReplicas == 0` | Unhealthy | 2 |
| `0 < readyReplicas < desiredReplicas` | Degraded | 3 |
| `readyReplicas >= desiredReplicas` | Healthy | 1 |

设计理由：APP 不像 Inference 那样有标准化的 `/health` 接口可以探测，使用 K8s 原生的 readiness 机制更加通用。

---

## 6. 数据面（InferProxy）详细分析

### 6.1 架构

InferProxy 作为 Envoy External Processor（ext_proc）运行，不直接处理 HTTP 流量，而是通过 gRPC 流与 Envoy 交互。Envoy 将请求的 headers/body 发送给 InferProxy，InferProxy 返回 header mutations 或错误响应。

```mermaid
sequenceDiagram
    participant C as Client
    participant E as Envoy
    participant P as InferProxy
    participant IC as Infercenter

    C->>E: HTTP Request
    E->>P: ProcessingRequest<br/>(RequestHeaders)
    P->>P: Parse headers -> HeaderValue
    alt Path matches /openapps/<task-uuid>/*
        P->>P: Registry.Match -> PassthroughHandler
        P-->>E: CONTINUE (no auth, zero overhead)
    else Path matches /apps/<task-uuid>/*
        P->>P: Registry.Match -> AppAuthHandler
        P->>IC: AuthorizeAppService(task_id)
        IC-->>P: Success + IdentityHeaders
        P-->>E: HeaderMutation<br/>(identity headers)
    else Inference path with model-id
        P->>IC: AuthorizeInferenceService(model_id)
        IC-->>P: Success + routing-strategy
        P-->>E: HeaderMutation<br/>(routing headers)
    else No model-id in headers
        P-->>E: CONTINUE<br/>(defer to body phase)
        E->>P: ProcessingRequest<br/>(RequestBody)
        P->>P: Extract model from body
        P->>IC: AuthorizeInferenceService(model_id)
        IC-->>P: Success
        P-->>E: HeaderMutation
    end
    E->>C: Proxied Response
```

### 6.2 Auth Handler Registry 模式

`auth/registry.go` 实现了可插拔的 Handler 注册机制：

```go
type Handler interface {
    Name() string
    Match(path string) (resourceID string, matched bool)
    Authorize(ctx context.Context, req *Request) (*Result, error)
}
```

- `Registry`: 有序 Handler 列表，`Match(path)` 返回第一个匹配的 handler 及其提取的 resourceID
- `AuthorizeWithCache`: 包装 `Authorize` 方法，增加本地缓存
- 当前注册了 `PassthroughHandler` 和 `AppAuthHandler`，未来可扩展（如 Jupyter、MCP 等）

Handler 注册顺序（优先级从高到低）：

| Handler | 匹配路径 | 行为 |
|---------|---------|------|
| `PassthroughHandler` | `/openapps/<task-id>/...` | 直接返回 Success，不调用 Infercenter |
| `AppAuthHandler` | `/apps/<task-id>/...`（排除 `/apps/serving/`） | 调用 `AuthorizeAppService` 做平台鉴权 |

### 6.3 AppAuthHandler

`auth/handler_app.go`：

- **Match**: 匹配 `/apps/<task-id>/...` 路径，提取第一段 path segment 作为 resourceID（task-id）
  - 特别排除 `/apps/serving/` 前缀（遗留推理路径，详见 6.6 节）
- **Authorize**: 调用 `AuthorizeAppService` gRPC RPC，传入 token + task_id
- **Result**: 成功时返回 identity headers（如 `x-platform-user-id`）

### 6.4 PassthroughHandler -- 零开销免鉴权

`auth/handler_passthrough.go`：

- **Match**: 匹配 `/openapps/<task-id>/...` 路径，提取 task-id 作为 resourceID
- **Authorize**: 直接返回 `Success` 结果，不发起任何 gRPC 调用
- **设计理由**: passthrough 模式的 APP 自行负责认证和授权，InferProxy 无需与 Infercenter 通信，请求路径上零额外开销

安全性保障：
- HTTPRoute 由 Infercenter 控制面在创建/更新 APP 时生成，根据 `auth_mode` 选择 `/apps/` 或 `/openapps/` 前缀
- 外部用户无法自行将 platform 模式的 APP 伪装成 passthrough 路径访问（因为 HTTPRoute 不会生成对应规则）
- 修改 `auth_mode` 会触发 HTTPRoute 更新，路径前缀随之切换

```mermaid
flowchart LR
    A[Client] -->|"/openapps/uuid/..."| B[Envoy]
    B -->|ext_proc| C[InferProxy]
    C --> D[PassthroughHandler.Match ✓]
    D --> E["Return Success immediately<br/>(no gRPC call)"]
    E --> F[Envoy forwards to APP]
```

### 6.5 AuthorizeAppService 鉴权设计说明

`inferservice_handler.go` 实现了 APP 数据面鉴权（仅 platform 模式 `/apps/` 路径触发）：

- **鉴权粒度**: 检查 `ViewService` 权限
- **设计理由**: 平台无法感知 APP 内部的实际 RBAC 模型（每个 APP 可能有完全不同的权限体系），因此平台层只负责"网关准入"。细粒度的操作级别权限控制应由 APP 自身实现
- **auth_mode 语义**:
  - `platform`（默认）: 数据面路径为 `/apps/<task_id>/...`，经 `AppAuthHandler` 调用 `AuthorizeAppService`，平台通过 IAM 校验 `ViewService` 权限，通过后注入 `x-platform-user-id` 等身份 headers，APP 可据此做进一步的内部权限判断
  - `passthrough`: 数据面路径为 `/openapps/<task_id>/...`，经 `PassthroughHandler` 直接放行，不调用 `AuthorizeAppService`。认证和授权完全由 APP 自身负责。请求中的 Authorization header（若有）会原样透传给 APP

路径分流架构：

```mermaid
flowchart TB
    A[Client Request] --> B{Path prefix?}
    B -->|"/openapps/"| C[PassthroughHandler]
    C --> D["直接放行<br/>(零 gRPC 开销)"]
    B -->|"/apps/"| E[AppAuthHandler]
    E -->|"AuthorizeAppService(task_id)"| F[Infercenter]
    F --> G{CheckAuth<br/>ViewService}
    G -->|Denied| H[403 PermissionDenied]
    G -->|Allowed| I["Return Success<br/>+ x-platform-user-id"]
    B -->|"/serving/ or /apps/serving/"| J[Inference Auth Flow]
```

> **注意**: passthrough 模式的请求不会触发 `AuthorizeAppService` RPC，因为在 InferProxy 的 Handler Registry 中，`PassthroughHandler` 匹配 `/openapps/` 前缀并直接返回成功。这保证了 passthrough 请求的零额外延迟。

### 6.6 遗留推理路径兼容设计

数据面存在两套推理路径，均走 Inference 鉴权语义：

| 版本 | 路径格式 | 鉴权方式 |
|------|---------|---------|
| 当前版本 | `/serving/<served-name>/...` | AuthorizeInferenceService |
| 遗留版本 | `/apps/serving/<model-id>/...` | AuthorizeInferenceService |

在 InferProxy 中，`:path` header handler（`req_header.go:42-49`）专门处理遗留路径，从 `/apps/serving/<model-id>/...` 中提取 `model-id` 并标记 `ModelIDFromPath = true`，确保后续推理鉴权可正常获取模型标识。

关键实现：`AppAuthHandler.Match()` 排除 `/apps/serving/` 前缀路径，使其不被当作 APP 请求，而是 fall through 到 Inference 鉴权流程。

### 6.7 Cookie 认证支持

APP 路径支持 Cookie fallback（`req_header.go:219-221`）：

- 当 `Authorization` header 为空且配置了 `platform-cookie-name` 时
- 从 Cookie header 提取指定 cookie 的值作为 token
- 仅对 registry-matched 路径生效（即 APP），不影响 Inference 路径
- 设计目的：支持 Web UI 直接通过浏览器 session cookie 访问 APP

### 6.8 缓存策略

| 缓存维度 | TTL | Cache Key |
|---------|-----|-----------|
| 成功结果 | 5 分钟 | `handlerName + "#*#" + token + "#*#" + resourceID` |
| 失败结果 | 1 分钟 | 同上 |

使用 Ristretto 本地缓存，减少对 Infercenter 的 gRPC 调用。

---

## 7. API 设计

### 7.1 控制面 API -- gRPC 多路径绑定

通过 protobuf `additional_bindings` 实现同一 RPC 服务双 HTTP 路径：

```protobuf
service OnlineInferenceService {
  rpc ListServingTask(ListServingTaskRequest) returns (ListServingTaskResponse) {
    option (google.api.http) = {
      get: "/api/v2/onlineinference"
      additional_bindings { get: "/api/v2/apps" }
    };
  };
  // ... 同理：Get, Create, Update, Delete, Start, Stop, Scale 等
  rpc AuthorizeInferenceService(...) returns (...) {}
  rpc AuthorizeAppService(AuthorizeAppServiceRequest) returns (AuthorizeAppServiceResponse) {}
}
```

### 7.2 APP 完整 API 集合（12 个端点）

| 操作 | 方法 | 路径 |
|------|------|------|
| 列表 | GET | `/api/v2/apps` |
| 详情 | GET | `/api/v2/apps/{id}` |
| 创建 | POST | `/api/v2/apps` |
| 更新 | PUT | `/api/v2/apps/{id}` |
| 删除 | DELETE | `/api/v2/apps/{id}` |
| 批量删除 | DELETE | `/api/v2/apps?ids=...` |
| 启动 | POST | `/api/v2/apps/{id}/start` |
| 停止 | POST | `/api/v2/apps/{id}/stop` |
| 扩容 | POST | `/api/v2/apps/{id}/scale` |
| 取消扩容 | POST | `/api/v2/apps/{id}/cancel_scale` |
| 批量停止 | POST | `/api/v2/apps/batch_stop` |
| 状态统计 | GET | `/api/v2/apps/report_by_state` |

### 7.3 数据面端点

| 功能 | 路径格式 | 鉴权方式 | 说明 |
|------|---------|---------|------|
| APP（platform） | `/apps/<task-uuid>/<sub-path>` | AppAuthHandler → AuthorizeAppService | 平台鉴权 APP |
| APP（passthrough） | `/openapps/<task-uuid>/<sub-path>` | PassthroughHandler（直接放行） | 免鉴权，零 gRPC 开销 |
| Inference 请求 | `/serving/<served-name>/...` | AuthorizeInferenceService | 当前版本推理路径 |
| Inference 请求（遗留） | `/apps/serving/<model-id>/...` | AuthorizeInferenceService | 上一版本遗留，需兼容 |

### 7.4 内部 gRPC 接口（InferProxy -> Infercenter）

| RPC | 用途 | 参数 |
|-----|------|------|
| `AuthorizeInferenceService` | 推理数据面鉴权 | token + model_id |
| `AuthorizeAppService` | APP 数据面鉴权 | token + task_id |

---

## 8. 测试覆盖分析

`test/localfvt/infercenter/test_apps.py` 包含 4 个完整的 FVT 测试：

### 8.1 test_app_task_create
- 创建普通 APP 任务（task_type=300）
- 创建 passthrough auth_mode 的 APP
- 显式创建 301/302 子类型
- 隐式 task_type（不传则默认补成 300）
- 缺少 custom_backend -> 400
- 缺少 runtime_image -> 400
- 非法 config_mount_path -> 400
- 传入 model_id -> 400
- 使用 entrypoint 模式创建
- 多实例应用扩缩容

### 8.2 test_app_path_boundary_and_scoped_queries
- 路径隔离：`/api/v2/apps` 传 1xx task_type -> 400
- 路径隔离：`/api/v2/onlineinference` 传 3xx task_type -> 400
- 跨路径读取：用 apps 路径读 inference 任务 -> 400
- List 按 family 过滤：apps 列表不含推理任务，反之亦然
- Report 按 family 统计：各自只统计对应族的任务数

### 8.3 test_app_update_cancel_scale_and_batch_ops
- 更新 APP 名称、描述、副本数
- 启动 APP 并驱动到 deployed 状态
- cancel_scale 回滚
- batch_stop 批量停止
- batch_delete 批量删除及 404 验证

### 8.4 test_app_task_lifecycle
- 完整生命周期：create -> verify -> start -> deployed -> scale -> stop -> delete
- 验证 custom_backend 字段完整回读
- 验证 InferService 联动状态（部署后 state=1，停止后 state=2）
- 验证停止后清除 job_id 和 runtime_instance

---

## 9. 设计亮点

### 9.1 范围编码 (Range Encoding)
`ServingTaskType` 用数值段编码主类型+子类型，无需独立 `sub_type` 列，SQL 友好且扩展性强。每个百位段代表一个大类，每个个位代表子类型，200-299 等段可预留给未来新业务大类。

### 9.2 路径多态 (Path Polymorphism)
通过 gRPC `additional_bindings` + handler 层路径策略，一套 RPC 服务双路径。避免了为 APP 和 Inference 各维护一套几乎相同的 handler 代码，同时通过路径策略实现了严格的类型隔离。

### 9.3 可插拔 Auth Handler
InferProxy 的 Registry 模式支持未来扩展新的数据面资源类型（如 Jupyter Notebook、MCP Server）而不修改核心鉴权流程。新增类型只需实现 `Handler` 接口并注册即可。

### 9.4 双轨健康机制
Inference 用主动探测（Health Poller，适合有标准化 /health 端点的推理框架），APP 用被动回调（K8s Readiness，适合自定义应用），各取所需。

### 9.5 统一数据模型
APP 和 Inference 共用 `ServingTaskPO` 和 `infer_serving` 表，通过行为方法封装差异，减少数据库表结构变更和迁移成本。

### 9.6 APP 能力增强 (APP Feature Enhancements)
CustomBackendConfig 通过增量扩展支持 APP 特有能力，保持向后兼容：
- **HasUI**: 纯元数据标记，前端据此决定是否展示 UI 入口，后端不做特殊处理
- **ExtraServicePorts**: 支持集群内部多端口通信，与主 ServicePort 共用同一 K8s Service 资源
- **InferPath 统一**: APP 类型下 InferPath 语义等同于 ServicePrefix，默认 `/` catch-all，避免引入冗余字段
- **持久存储**: 复用平台共享文件系统（HostPath/PVC），通过层级目录隔离 `{SharefsRoot}/development/{org}/{proj}/{user}/apps/{task}`，HostPath 模式下利用 `DirectoryOrCreate` 自动建目录，无需额外初始化

### 9.7 路径分流鉴权 (Path-based Auth Discrimination)
passthrough 模式的 APP 使用 `/openapps/` 路径前缀，platform 模式使用 `/apps/` 路径前缀。InferProxy 通过路径前缀即可在本地判断鉴权策略，passthrough 请求完全跳过 gRPC 调用，实现零额外延迟。HTTPRoute 由控制面根据 `auth_mode` 生成，外部用户无法伪造路径绕过鉴权。

---

## 10. 改进建议

### 10.1 高优先级

**P0: `servingtask_mgr.go` 文件过大（2891 行）**

- 当前文件承载了全部 ServingTask 业务逻辑，包含 APP 验证、Inference 验证、状态机处理、健康管理等
- 建议拆分为：
  - `servingtask_mgr.go` -- 核心 CRUD 和公共逻辑
  - `servingtask_mgr_app.go` -- APP 相关验证和补全逻辑
  - `servingtask_mgr_health.go` -- 健康状态管理（Health Poller + K8s Readiness）
  - `servingtask_mgr_scale.go` -- 扩缩容相关逻辑

**P0: 遗留推理路径 `/apps/serving/` 需正确路由**

- `/apps/serving/<model-id>/...` 是上一版本的推理数据面路径，设计意图上 `/serving/` 和 `/apps/serving/` 均为推理路径，应走 `AuthorizeInferenceService`

### 10.2 中优先级

**P1: APP Publish 操作（后续迭代）**

- Inference 可以通过 `/api/v2/onlineinference/{id}/publish` 发布为 InferService
- APP 路径当前无此端点，属于规划中的后续能力，不在本期实现范围内
- 后续若 APP 也需要服务发现/共享能力，可基于现有 Publish 流程扩展 APP 的发布语义

**P1: APP 健康状态仅基于 readyReplicas**

- 当前 `UpdateHealthByK8sReadiness` 仅使用 K8s readiness 作为健康源
- 对于需要应用层健康检查的场景（如 APP 的 HTTP liveness probe 返回了错误但 Pod 仍然 Ready），当前机制无法捕获
- 建议增加可选的应用层健康探测（可复用 Health Poller 的能力）

**P1: 缓存一致性风险**

- InferProxy 缓存 auth 结果 5 分钟，若 APP 被删除或权限变更，数据面请求仍可在 5 分钟内通过鉴权
- 建议引入缓存失效通知机制（如 APP 删除/停止时主动清理缓存，或缩短 APP 缓存 TTL）

**P1: 未实现 APP 子类型差异化**

- `AppAgent(301)` 和 `AppMCPServer(302)` 目前行为与 `AppGeneral(300)` 完全一致
- 如果 Agent 需要特殊的多轮对话支持、MCP 需要 SSE/WebSocket 协议支持，当前框架未预留这些扩展点

### 10.3 低优先级

**P2: Builder 层重复逻辑**

- `builder_common.go`（1429 行）中 APP 和 Inference 的分支逻辑散布各处
- 建议考虑 Strategy Pattern，为 APP 和 Inference 分别封装 BuildStrategy，在 builder 内部组合使用

**P2: ServedName 生成策略可优化**

- APP 使用 `"app-" + task_id后8位` 作为 placeholder，8 位 UUID 后缀有碰撞风险（虽然概率极低）
- 建议使用完整 task_id 或至少 12 位作为后缀

**P2: 缺少 APP 级别的资源配额/限流**

- Inference 有 rate limiter 支持（基于 user header）
- APP 缺少独立的请求配额/限流策略，高并发场景下可能影响平台稳定性

**P2: APP 存储生命周期管理**

- APP 删除时不清理持久存储目录（`{SharefsRoot}/development/{org}/{proj}/{user}/apps/{task_id}`），可能导致存储空间泄漏
- 后续需与存储管理服务对接，实现存储的延迟清理或回收策略
- 建议支持 APP 级别的存储配额限制，避免单个 APP 占用过多共享存储空间

**P2: 测试补充**

- 缺少 InferProxy 对 APP 路径的集成测试（`registry_integration_test.go` 仅 99 行）
- 缺少 `AuthorizeAppService` 的异常场景测试（task 不存在、task 非 APP 类型、token 无效等）
- 建议补充 builder_common 中 APP 相关的 HTTPRoute 构建单元测试

**P2: Observability 增强**

- APP 请求的 Metrics 默认关闭，建议至少暴露基础的请求计数和延迟指标
- `AuthorizeAppService` 缺少审计日志能力

---

## 11. 总结

APP 部署支持的设计在整体上呈现出良好的工程素质：

- **复用优先**: 通过范围编码和路径多态，以最小改动将 APP 能力嵌入已有 Inference 框架
- **关注点分离**: 控制面/数据面/K8s 编排三层清晰
- **扩展性好**: Auth Handler Registry、ServingTaskType 范围编码都为未来扩展预留了空间
- **路径分流鉴权**: passthrough APP 通过 `/openapps/` 路径前缀实现零开销免鉴权，platform APP 通过 `/apps/` 路径走平台鉴权，路径由控制面 HTTPRoute 保证安全
- **APP 能力增强**: 支持 UI 标记（HasUI）、额外内部端口（ExtraServicePorts）、持久存储挂载（EnableStorage），InferPath 统一作为服务路径前缀

主要风险点在于：

- 核心文件代码量过大（`servingtask_mgr.go` 2891 行），维护成本高
- APP 子类型（Agent/MCP）差异化尚未实现，当前仅做了类型编码预留
- 数据面 auth 缓存一致性需要关注（APP 删除/停止后 5 分钟窗口期）
- APP 持久存储的生命周期管理尚未实现（删除 APP 时不清理存储，留待存储管理服务统一处理）

设计决策说明：

- **APP Publish 操作**: 规划在后续迭代中支持
- **AuthorizeAppService 鉴权粒度**: 当前仅做"准入控制"是合理设计，因为平台无法感知 APP 内部的 RBAC 模型，细粒度权限应由 APP 自身实现
- **`/apps/serving/` 路径语义**: 属于上一版本遗留的推理路径，与 `/serving/` 等价，均为 Inference 语义，需要持续兼容
- **passthrough 性能优化**: 采用路径分流方案（`/openapps/` vs `/apps/`）而非 gRPC roundtrip + 缓存方案，passthrough 请求在 InferProxy 本地即可完成判断，无需任何远程调用，实现最优性能。tradeoff 是修改 APP 的 `auth_mode` 会导致其外部 URL 变化
- **ServicePrefix 与 InferPath 统一**: APP 类型下 InferPath 语义即为 ServicePrefix（服务路径前缀），默认 `/`（catch-all），无需引入独立的 ServicePrefix 字段
- **存储清理延迟**: Infercenter 不挂载用户目录，APP 删除时不清理存储数据，后续由独立的存储管理服务统一处理

---

## 附录 A: Passthrough 鉴权优化方案选型

### 问题背景

passthrough 模式的 APP 不需要任何平台鉴权，但原始设计中每个数据面请求仍需 InferProxy → Infercenter 的 gRPC roundtrip 来获取 `auth_mode`，导致不必要的延迟。

### 备选方案分析

| 方案 | 延迟开销 | 实现复杂度 | 一致性 | 局限性 |
|------|---------|-----------|--------|--------|
| **A: gRPC roundtrip + 缓存** | 首次请求有 gRPC 延迟，后续缓存命中 ~0 | 低（复用现有缓存） | TTL 内可能不一致 | 仍有冷启动延迟；缓存失效窗口 |
| **B: HTTPRoute Header 注入** | 0 | 中 | 强一致 | Envoy filter 链顺序问题：header modification 在 ext_proc 之后执行，InferProxy 无法读取 |
| **C: ExtProcPerRoute 禁用 ext_proc** | 0 | 高（需 CRD 管理） | 强一致 | 丢失 InferProxy 其他功能（限流、日志等） |
| **D: 路径前缀分流** ✅ | 0 | 低 | 强一致（路径由控制面生成） | 修改 auth_mode 会变更外部 URL |

### 最终决策

采用 **方案 D: 路径前缀分流**，理由：

1. **零延迟**: passthrough 请求在 InferProxy 本地即完成，不发起任何远程调用
2. **强一致**: HTTPRoute 由 Infercenter 控制面根据 `auth_mode` 生成，路径前缀与鉴权策略始终一致
3. **天然安全**: 外部用户无法将 platform 模式的 APP 伪装为 passthrough（HTTPRoute 不会生成对应规则）
4. **实现简洁**: 仅需修改 `resolveGatewayRouteMeta` 选择路径前缀 + 新增 `PassthroughHandler`
5. **保留功能**: 不影响 InferProxy 对 passthrough 请求的其他处理（如日志、metrics）
