# Infercenter & InferProxy APP 部署支持 -- 设计文档与深度 Review

---

## 1. 系统概述

系统由两个核心组件构成，共同支撑在线推理（Inference）和应用部署（APP）两大类场景：

- **Infercenter**（`internal/platformcenter/servingmanager/`）：控制面核心服务，负责 ServingTask 全生命周期管理（创建/启动/扩缩容/停止/删除）、K8s 资源编排；推理服务市场（`inference_service` / InferService API）与通用 APP 部署解耦，见 §3.3。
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

    WebUI -->|"Data-plane request<br/>/apps/... or /serving/..."| Envoy
    Envoy -->|ext_proc stream| IP
    IP -->|"AuthorizeAppService<br/>AuthorizeInferenceService"| IC
    Envoy --> Svc
    Svc --> Deploy
```

### 组件职责

| 组件 | 端口 | 职责 |
|------|------|------|
| Infercenter | gRPC:22111 / HTTP:22113 | 控制面：ServingTask 全生命周期管理；推理服务市场（InferService）仅面向 Inference 发布流，通用 APP 见 §3.3 |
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
| 200 | APP（内部） | AppInternalDataLabel | 数据标记类（Label Studio）；**`serving_config.runtime_name` 必填**（服务端不自动回填）。平台预置 name 常为 **`app-rt26.1-labelstudio-amd64`** / **`app-rt26.1-labelstudio-arm64`**（见 `deploy/platform/init/rtm.sql`）。（见 §4） |
| 210 | APP（内部） | AppInternalJupyter | Jupyter 开发环境；**`runtime_name` 必填**（与 200 相同，不自动默认）；须指向 DB 中已存在的 `runtime_definitions.name`（如与通用 APP 共用 `app-default`）。 |
| 300 | APP | AppGeneral | 通用自定义应用 |
| 301 | APP | AppAgent | AI Agent |
| 302 | APP | AppMCPServer | MCP 协议服务器 |

关键行为方法：

```go
func (t ServingTaskType) IsInference() bool        // == 0 || (>= 100 && < 200)
func (t ServingTaskType) IsApp() bool              // (>= 300 && < 400) || t == 200 || t == 210
func (t ServingTaskType) IsGeneralApp() bool       // >= 300 && < 400（通用 APP）
func (t ServingTaskType) UsesInternalAppControlPlaneRestrictions() bool // 仅 200/210，预留控制面策略（如 REST 代理）；endpoint_url 与 3xx 一致
func (t ServingTaskType) RequiresModel() bool      // IsInference
func (t ServingTaskType) ForbidsModel() bool       // IsGeneralApp（内部 200/210 可选 model_id）
func (t ServingTaskType) RequiresCustomBackend() bool // IsApp
func (t ServingTaskType) NeedsModelStorage() bool  // IsInference（内部 APP 绑真实模型时由编排层另判）
func (t ServingTaskType) ShouldExposeMetrics() bool // IsInference
```

**Review 评价**：范围编码设计优雅，一个 int32 字段同时承载主类型和子类型信息；APP 族列表/报表 SQL 使用 `(task_type >= 300 AND task_type < 400) OR task_type IN (200, 210)`。方法族覆盖了类型差异化行为，使得上层逻辑无需硬编码 if/else。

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
    AuthMode string                        // "passthrough"（默认）| "platform"

    // UI 标记（APP 类型专用）
    HasUI bool                             // 是否包含 Web UI，前端据此展示 UI 入口

    // 额外端口（APP 类型专用）
    ExtraServicePorts []ExtraPort          // 额外 K8s Service 端口（集群内部访问，最多 5 个）

    // 共享开发存储挂载（APP 类型专用，无 type 字段；读写由平台按 scope 推导）
    ShareDevMounts []ShareDevMount         // scope: user|project|org；sub_path；mount_path
}

// ServingConfig（节选 APP 相关）还包含：
//   DatasetRefs []DatasetVersionRef      // id + revision（与 ModelInfo 同形）；容器内固定挂载 /workspace/datasets/<revision>/

type ExtraPort struct {
    Name     string                        // 端口名称（K8s Service port name）
    Port     int32                         // 端口号
    Protocol string                        // "TCP"（默认）| "UDP"
}

type ShareDevMount struct {
    Scope     string                        // user（读写）| project | org（后两者只读）
    SubPath   string                        // 相对该 scope 在 Sharefs 下的根；空表示整根
    MountPath string                        // 容器内绝对路径；列表内唯一；不得与 dataset 固定路径冲突
}

type DatasetVersionRef struct {
    ID       UUID                          // 数据集 ID
    Revision UUID                          // 版本 ID；提交 JM resource_refs 为 DATASET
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

**通用 APP 与 `inference_service`（推理服务市场）的边界**

- **持久化**：通用 APP（`task_type` 为 3xx）仅写入 **`infer_serving`（ServingTask）** 表，**不**在创建/更新/部署/停止时同步写入或更新 **`inference_service` 影子行**（历史上 Inference 任务会与任务同 ID 的影子行联动，APP 不再采用该模式）。
- **列表与发现**：`ListInferenceService`、`GET /api/v2/inferenceservices/{id}` 面向推理服务市场；未单独发布的 APP **不应**出现在上述列表中（与「应用市场尚未设计」一致）。
- **发布**：创建任务时的影子行与 **`PublishServingTask` 插入的独立主键市场行**（`InferServingID` 指向任务）是两种概念。通用 APP **本期不**通过 `PublishServingTask` 进入推理服务市场；未来若落地「应用市场」，再单独定义 API 或是否复用 Publish。
- **删除**：删除 ServingTask 时仍可按 `infer_serving_id` 将已存在的市场副本置为 stale（若历史上曾对同一任务发布过），与是否存在影子行无关。

### 3.4 运行时常量

| 常量 | 值 | 说明 |
|------|-----|------|
| `RuntimeNameCustom` | `"custom"` | Inference 自定义后端的 runtime_name |
| `RuntimeNameAppDefault` | `"app-default"` | APP 类型内置默认运行时定义名称（200/210 等无单独预置 runtime 时常用此名） |
| （平台预置 name，200） | `app-rt26.1-labelstudio-amd64` / `app-rt26.1-labelstudio-arm64` | `runtime_definitions.name`（见 `deploy/platform/init/rtm.sql`）；`ServingConfig.IsCustomBackend()` 对 **`runtime_name` 以 `app-` 为前缀**（及 Inference 的 `custom`）为 true |
| `RuntimeTypeInfer` | `"dl-inference"` | Inference 运行时类型标签 |
| `RuntimeTypeApplication` | `"application"` | APP 运行时类型标签 |

---

## 4. Inference vs APP 行为差异汇总

| 维度 | Inference (1xx) | 通用 APP（3xx） | 内部 APP（200/210） |
|------|----------------|----------------|---------------------|
| `runtime_name` | 按推理/选 runtime 流程 | 可省略，默认 **`app-default`** | **必填**，不自动回填 |
| model_id | 必填 | 禁止 | 可选（走 ModelRepo 预检，与推理相同） |
| custom_backend | 可选 | 必填（含 runtime_image） | 必填（含 runtime_image） |
| 模型存储卷 | 挂载 | 不挂载 | 仅当绑定真实 model 时挂载 |
| ServedName | 从模型元数据生成 | `app-{task_id后8位}`（无 model） | 有 model 时同推理；否则 placeholder |
| 网关路径 | `/serving/<served_name>/...` | 见下文「路径说明（APP）」 | 见下文「路径说明（APP）」 |
| 控制面 `endpoint_url` | 按推理规则构建 | 优先 `app_hostname`，否则 `dataplane.endpoint` + `/apps/...` + infer 路径 | 同通用 APP |
| K8s Service selector | `ServedModelIDLabel` | `aipilot.bjuci.io/id` (task ID) | 同左 |
| Prometheus 采集 | 默认开启 | 默认关闭（可通过 expose_metrics 覆盖） | 同左 |
| Runtime 类型 | `dl-inference` | `application` | 同左 |
| K8s 模板路径 | `dl-inference/default` 或 `dl-inference/custom` | `application/default` | 同左 |
| 健康状态来源 | Health Poller（主动探测） | K8s Readiness 回调（被动） | 同左 |
| 数据面鉴权 | `AuthorizeInferenceService`（按 model_id），**须鉴权**（无免鉴权旁路） | **仅** `app-ext-proc=true` 的路由挂 ext_proc → `AuthorizeAppService`；passthrough 不挂 ext_proc | 同左 |
| auth_mode | N/A | passthrough（默认）/ platform；差异在 **HTTPRoute 标签** + 网关是否挂 ext_proc | 同左 |
| InferPath 默认值 | OpenAI: `/v1`; Custom: 必填 | `"/"`（catch-all） | 同左 |
| HasUI | N/A | 可选 | 同左 |
| ExtraServicePorts | N/A | 可选 | 同左 |
| 持久存储 / 数据集 | 不支持 | `share_dev_mounts[]` 可选；**禁止** `dataset_refs` | `share_dev_mounts[]` 与 `dataset_refs[]` 均可选；`dataset_refs` 创建/更新时经 **DatasetManager `BatchGetVersions`** 做与训练一致的鉴权 |
| `inference_service` 影子行与市场联动 | 创建任务时写入影子行；部署/停止联动状态 | **不写入**影子行；不联动市场表状态 | 同左 |
| Publish 操作 | 支持（进入推理服务市场） | **不支持**本期进入推理服务市场；应用市场后续迭代 | 同左 |
| Cookie 认证 | 不支持 | 支持（InferProxy Cookie fallback） | 同左 |

**路径说明（APP）**：通用 APP：`/apps/<task_id>/...`；200→`/apps/labelstudio/<task_id>/...`，210→`/apps/jupyter/...`，301→`/apps/agent/...`。HTTPRoute **RequestHeaderModifier** 主入口会 **Set** `X-Forwarded-Prefix`，并在配置了 `auth_bypass_path_prefixes` 时额外 **Set** `X-Aipilot-App-Auth-Bypass-Path-Prefixes`（逗号分隔）；**自定义域名**路由不做 URL rewrite，但同样可下发 bypass 头。**EnvoyExtensionPolicy** 仅对 `app-ext-proc=true` 的 HTTPRoute 挂 ext_proc；passthrough 流量不经过 InferProxy。

**APP 容器环境变量（对外 URL，首次部署即可用）**：任务 UUID 仅在创建后存在，无法在创建请求里预先填写完整公网 URL。编排构建 Deployment 时（`addAppGatewayPublicEnvs`），对 **APP 类型**自动注入下列变量，供 `user_command` 或镜像入口脚本引用；`user_envs` 若同名则覆盖。

| 变量名 | 说明 |
|--------|------|
| `AIPILOT_APP_HTTP_PATH_PREFIX` | 网关 HTTP 路径前缀（含 kind 段，如 `/apps/agent/<task_id>`），无末尾 `/`。 |
| `AIPILOT_GATEWAY_ENDPOINT` | 平台配置的 `dataplane.endpoint`（去空白与末尾 `/`）；未配置时不注入。 |
| `AIPILOT_APP_PUBLIC_BASE_URL` | `AIPILOT_GATEWAY_ENDPOINT` + `AIPILOT_APP_HTTP_PATH_PREFIX`，无末尾 `/`；仅当 endpoint 已配置时注入。 |

示例：需 `ROOT_URL` 的应用可在启动命令中执行 `export ROOT_URL="${AIPILOT_APP_PUBLIC_BASE_URL}/"`（若未配置 endpoint，可仅用 `AIPILOT_APP_HTTP_PATH_PREFIX` 与自建域名拼接）。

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

**APP 与控制面 API**：通用 APP 的创建/启停/扩缩容/删除/查询以 **`/api/v2/apps`** 与 ServingTask 为准；**不要求**通过 `/api/v2/inferenceservices` 观察 APP 状态。`AuthorizeAppService` 虽注册在 `inferservice_handler.go`（与 `OnlineInferenceService` 同服务），**语义上仅校验 ServingTask**，不依赖 `inference_service` 表。

**内部 APP（200/210）**：数据面与普通 APP 相同（HTTPRoute、`/apps/<task_id>/...` + 同上鉴权头）。控制面在实例详情中 **`endpoint_url` 与 3xx 一致**（自定义域名优先，否则平台网关前缀 + 任务路径）。

### 5.2 请求路径策略

`servingtask_handler.go` 实现了基于 `x-original-uri` 的路径族检测：

- `/api/v2/apps` -> `requestPathFamilyApp`: 接受 APP 族 task_type（3xx 或内部 200/210），未指定时默认补成 300
- `/api/v2/onlineinference` -> `requestPathFamilyInference`: 拒绝 APP 族 task_type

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
    C3 --> C4["4. 设置 auth_mode 默认值 passthrough"]
    C4 --> C5["5. InferPath 默认补 /"]
    C5 --> C6[6. 校验 auth_bypass_path_prefixes]
    C6 --> C7[7. 校验 ConfigFile 和 ConfigMountPath]
    C7 --> C8[8. 校验 ExtraServicePorts]
    C8 --> C9[9. 校验 Storage 配置]
    C9 --> C10[10. 校验 deploy_mode 和资源]
    C10 --> C11[11. 校验 custom_backend 镜像 UUID]
```

校验规则：
- **通用 APP（3xx）**：`model_id` 非空 -> 400；`dataset_refs` 非空 -> 400
- **内部 APP（200/210）**：`model_id` / `dataset_refs` 均为可选；若提供 `dataset_refs`，创建/更新时调用 DatasetManager **`BatchGetVersions`**（与训练一致）做可见性与版本校验
- `custom_backend` 为空或 `runtime_image` 为空 -> 400 错误
- `config_mount_path` 不以 `/` 开头 -> 400 错误
- `config_file_content` 非空但 `config_mount_path` 为空 -> 400 错误
- `InferPath` 为空时自动补全为 `"/"`
- `ExtraServicePorts` 校验：
  - 端口名不能与 `serve`/`metrics` 保留名冲突
  - 端口号不能与 `ServicePort`/`MetricsPort` 冲突
  - 端口名和端口号不能有重复
- `auth_bypass_path_prefixes` 校验：
  - 每项必须以 `/` 开头，空白项非法
  - 创建/更新时会去重并保留规范化后的前缀列表
  - 语义仅用于 `auth_mode=platform` 的性能优化（命中后不调用 `AuthorizeAppService`）
- `Storage` / 挂载校验（`validateAppMountsAndDatasets`）：
  - `dataset_refs`：`id`+`revision` 必填 UUID；最多 16 条；`revision` 不重复；与 `share_dev_mounts[].mount_path` 不得冲突（预留 `/workspace/datasets/<revision>`）
  - `share_dev_mounts`：`scope` ∈ {user, project, org}；`mount_path` 绝对路径且列表内唯一；`sub_path` 规范化并禁止 `..`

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
| Gateway 路由 | `/serving/<served_name>/...` | `/apps/<task_id>/...` + 标签 `app-ext-proc`；主路由 Set `X-Forwarded-Prefix` |
| Service selector | `ServedModelIDLabel` | `aipilot.bjuci.io/id` (task ID) |
| ConfigMap | 不生成 | 可选（ConfigFileContent -> ConfigMap） |
| Extra Service Ports | N/A | 可选，额外 K8s Service 端口 |
| 持久存储卷 | N/A | 可选（HostPath/PVC 挂载共享文件系统子目录） |
| Runtime 类型标签 | `dl-inference` | `application` |

#### HTTPRoute 构建

```go
func resolveGatewayRouteMeta(ctx *ServingContext) gatewayRouteMeta {
    if api.ServingTaskType(ctx.Task.TaskType).IsApp() {
        return gatewayRouteMeta{
            PathPrefix: "/apps",
            RouteKey:   ctx.Task.ID.String(),
        }
    }
    return gatewayRouteMeta{
        PathPrefix: "/serving",
        RouteKey:   servedModelName(ctx.Task),
    }
}
// HTTPRoute：APP 主入口 RequestHeaderModifier 仅 Set X-Forwarded-Prefix；ObjectMeta.Labels 含 app-ext-proc=true|false
```

路径与鉴权：
- **Inference**: 固定使用 `/serving`
- **APP**: 统一 `/apps/<task_id>/...`；**platform** 任务 HTTPRoute 带 `app-ext-proc=true` 且 EEP 挂 ext_proc → InferProxy 调 `AuthorizeAppService`；**passthrough** 带 `app-ext-proc=false` 且不挂 ext_proc（通用限流等用网关 Policy，不经 InferProxy）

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

#### APP 持久存储与数据集挂载

**共享开发目录（`share_dev_mounts`）**：列表项无 `type` 字段；`scope` 决定 Sharefs 逻辑根与 **只读/可写**（用户不可配置 `read_only`）：`user` 可写；`project` / `org` 只读。`sub_path` 为相对该根的路径，禁止 `..`。`mount_path` 为容器内绝对路径，列表内唯一，且不得等于任一数据集挂载路径 `/workspace/datasets/<revision>`。

Sharefs 下目录与离线训练 `cr_fill` / `hierarchy.GenerateDirectoryPath` 一致：`user` → `development/{org}/{project}/{user}/…`；`project` / `org` → 对应 `DevelopmentShare` 公共子树。

**数据集（`serving_config.dataset_refs`）**：仅 **内部 APP** 允许配置。声明 `id` + `revision`（与 `ModelInfo` 同形）；控制面在结构校验通过后调用 DatasetManager **`BatchGetVersions`** 做鉴权（与训练/离线批任务一致）。编排为每条 ref 生成 **只读** Volume，容器内路径固定为 **`/workspace/datasets/<revision>/`**（前缀与训练 `hierarchy.WORKSPACE` + `JobDatasetsPath` 一致）。物理路径按数据集软链约定构造：`platform-assets/datasets/{org}/{project}/{user}/{dataset_id}/{revision}`，经 `ParseStorageURI` 与 `SharefsMethod` 映射为 PVC 或 HostPath。**提交 JM** 时 `buildJobMeta` 为每条 ref 追加 `VersionedResourceType.DATASET`。

实现位于 `buildAppStorageVolumesAndMounts`（`builder_common.go`），`builder_single.go` 注入多卷。

| SharefsMethod | Volume 类型 | 行为 |
|--------------|------------|------|
| `hostpath` | `HostPath` | share_dev：用户可写目录 `DirectoryOrCreate`，只读目录 `Directory`；dataset：目录只读 |
| `pvc` | `PersistentVolumeClaim` + `SubPath` | SubPath 为相对 PVC 根的路径（与现有推理/训练约定一致） |

> **设计决策**: 存储清理不在 APP 删除时执行，留待后续与存储管理服务交互统一清理。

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
    alt APP path ext_proc attached (app-ext-proc=true)
        P->>IC: AuthorizeAppService(task_id)
        IC-->>P: Success + IdentityHeaders
        P-->>E: HeaderMutation<br/>(identity headers)
    else APP path no ext_proc (passthrough)
        Note over E: 流量不经过 InferProxy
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
- 当前注册了 `AppAuthHandler`（`/apps/<task-id>/...`，排除 `/apps/serving/`）；passthrough 由 **网关不挂 ext_proc**（`app-ext-proc=false`）实现

| 路径 | 行为 |
|---------|------|
| `/apps/<task-id>/...`（排除 `/apps/serving/`） | 若 HTTPRoute 挂 ext_proc（`app-ext-proc=true`）→ `AuthorizeAppService`；否则不经过 InferProxy |

### 6.3 AppAuthHandler

`auth/handler_app.go`：

- **Match**: 匹配 `/apps/<task-id>/...` 路径，提取第一段 path segment 作为 resourceID（task-id）
  - 特别排除 `/apps/serving/` 前缀（遗留推理路径，详见 6.6 节）
- **Authorize**: 调用 `AuthorizeAppService` gRPC RPC，传入 token + task_id
- **Result**: 成功时返回 identity headers（如 `x-platform-user-id`）

### 6.4 Passthrough（无独立 `/openapps` 前缀）

- 对外统一 `/apps/<task_id>/...`；Infercenter 在 HTTPRoute **Labels** 上设置 `aipilot.bjuci.io/app-ext-proc`=`true`（platform）或 `false`（passthrough）。**EnvoyExtensionPolicy** 的 `targetSelectors` 应仅匹配 `app-ext-proc=true`（可与 `runtime-type=application` 组合），使 passthrough APP **不**进入 ext_proc。
- 主入口 HTTPRoute 仍 **Set** `X-Forwarded-Prefix`（无 `X-Aipilot-App-Auth-Mode`）。

### 6.5 AuthorizeAppService 鉴权设计说明

`inferservice_handler.go` 实现了 APP 数据面鉴权（由 InferProxy 在 **已挂 ext_proc** 的 platform 路由上调用；若误配导致 passthrough 任务仍进 ext_proc，RPC 内仍可按 `auth_mode` 放行）：

- **鉴权粒度**：与控制台读取 ServingTask 一致，仅依据 **ServingTask 可见范围**（`GetServingTaskPO`）：请求头中的**项目**与任务的 `project_id` 一致；非管理态仅**创建者**；管理态按可见项目等规则。**不**使用 IAM `ViewService` 等推理服务市场类权限作为网关准入条件。
- **任务类型**：必须校验 `task_type` 为 APP（3xx）；非 APP 的 `task_id` 应拒绝，避免误将推理任务当作 APP 数据面访问。
- **设计理由**：平台无法感知 APP 内部的实际 RBAC 模型（每个 APP 可能有完全不同的权限体系），因此平台层只负责与「能看该 ServingTask 的用户」一致的**网关准入**。细粒度权限由 APP 自身实现。
- **auth_mode 语义**:
  - `platform`: HTTPRoute `app-ext-proc=true` 且 EEP 挂 ext_proc；InferProxy 调用 `AuthorizeAppService`，通过后注入 `x-platform-user-id` 等身份 headers
  - `passthrough`: HTTPRoute `app-ext-proc=false`，**不**挂 ext_proc；应用自行鉴权。若网关误挂 ext_proc，仍可能调用 `AuthorizeAppService`（服务端对 passthrough 任务可返回放行）
- **allowlist 语义（platform）**：
  - `custom_backend.auth_bypass_path_prefixes[]` 按 **APP 原生路径**（rewrite 后）做前缀匹配
  - 命中前缀时 InferProxy 直接放行，不调用 `AuthorizeAppService`
  - 主入口 rewrite 场景下：`/apps/<task_id>/static/app.js` 会按 `/static/app.js` 匹配；自定义域名（no-rewrite）按原始 `:path` 匹配
  - 该能力用于减少静态资源请求的鉴权开销，不替代应用 API 的真实授权边界

**请求上下文**：InferProxy 发起的 `AuthorizeAppService` gRPC 调用须携带与 REST 一致的 **组织/项目等 Header**；否则 `GetServingTaskPO` 会因 `project_id` 不匹配等原因失败。

```mermaid
flowchart TB
    A[Client Request /apps/...] --> B{HTTPRoute app-ext-proc}
    B -->|false / no ext_proc| C[不经过 InferProxy]
    B -->|true + ext_proc| D[AuthorizeAppService]
    D --> E[ServingTask 可见性 + APP 类型]
```

> **注意**: EEP 的 `targetSelectors` 须与 `app-ext-proc` 标签一致；推理路由仍用 `runtime-type=dl-inference` 等既有策略。

### 6.6 遗留推理路径兼容设计

数据面存在两套推理路径，均走 Inference 鉴权语义：

| 版本 | 路径格式 | 鉴权方式 |
|------|---------|---------|
| 当前版本 | `/serving/<served-name>/...` | AuthorizeInferenceService |
| 遗留版本 | `/apps/serving/<model-id>/...` | AuthorizeInferenceService |

在 InferProxy 中，`:path` header handler（`req_header.go:42-49`）专门处理遗留路径，从 `/apps/serving/<model-id>/...` 中提取 `model-id` 并标记 `ModelIDFromPath = true`，确保后续推理鉴权可正常获取模型标识。

关键实现：`AppAuthHandler.Match()` 排除 `/apps/serving/` 前缀路径，使其不被当作 APP 请求，而是 fall through 到 Inference 鉴权流程。

### 6.7 Cookie 认证支持

APP 路径支持 Cookie fallback（registry 分支内，Authorization 为空时从 Cookie 取 token）：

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
| APP（platform） | `/apps/<task-uuid>/<sub-path>` | HTTPRoute `app-ext-proc=true` + ext_proc → AuthorizeAppService | 平台鉴权 APP |
| APP（passthrough） | `/apps/<task-uuid>/<sub-path>` | HTTPRoute `app-ext-proc=false`，**不**挂 ext_proc | 应用自管鉴权；通用限流等用网关 Policy |
| Inference 请求 | `/serving/<served-name>/...` | AuthorizeInferenceService | 当前版本推理路径 |
| Inference 请求（遗留） | `/apps/serving/<model-id>/...` | AuthorizeInferenceService | 上一版本遗留，需兼容 |

### 7.4 内部 gRPC 接口（InferProxy -> Infercenter）

| RPC | 用途 | 参数 |
|-----|------|------|
| `AuthorizeInferenceService` | 推理数据面鉴权 | token + model_id |
| `AuthorizeAppService` | APP 数据面鉴权（ServingTask 可见范围 + APP 类型；无 HTTP 绑定） | token + task_id（及与 REST 一致的项目等 Header） |

---

## 8. 测试覆盖分析

`test/localfvt/infercenter/test_apps.py` 包含多组 FVT 测试，其中包括：

### 8.1 test_app_task_create
- 创建普通 APP 任务（task_type=300）
- 创建 passthrough auth_mode 的 APP
- 显式创建 301/302 子类型
- 隐式 task_type（不传则默认补成 300）
- 缺少 custom_backend -> 400
- 缺少 runtime_image -> 400
- 非法 config_mount_path -> 400
- 传入 model_id -> 400（通用 APP）；内部 APP 类型下另测（可选 model，依赖环境）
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

### 8.4 test_app_share_dev_mounts_and_dataset_refs_create
- 创建带 `share_dev_mounts` 与 `dataset_refs` 的 APP，校验 GET 回读字段一致

### 8.5 test_app_task_lifecycle
- 完整生命周期：create -> verify -> start -> deployed -> scale -> stop -> delete
- 验证 custom_backend 字段完整回读
- 验证 **ServingTask** 状态与 `/api/v2/apps/{id}` 回读（APP 不写入 `inference_service` 影子行，不以 `/api/v2/inferenceservices/{id}` 断言市场状态）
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
APP 和 Inference 共用 `ServingTaskPO` 和 `infer_serving` 表，通过行为方法封装差异，减少数据库表结构变更和迁移成本。通用 APP **不**共用 `inference_service` 影子行生命周期；市场表仅服务推理发布流与未来应用市场方案。

### 9.6 APP 能力增强 (APP Feature Enhancements)
CustomBackendConfig 通过增量扩展支持 APP 特有能力，保持向后兼容：
- **HasUI**: 纯元数据标记，前端据此决定是否展示 UI 入口，后端不做特殊处理
- **ExtraServicePorts**: 支持集群内部多端口通信，与主 ServicePort 共用同一 K8s Service 资源
- **InferPath 统一**: APP 类型下 InferPath 语义等同于 ServicePrefix，默认 `/` catch-all，避免引入冗余字段
- **持久存储**: 复用平台共享文件系统（HostPath/PVC），通过层级目录隔离 `{SharefsRoot}/development/{org}/{proj}/{user}/apps/{task}`，HostPath 模式下利用 `DirectoryOrCreate` 自动建目录，无需额外初始化

### 9.7 路径分流鉴权 (Path-based Auth Discrimination)
APP 统一 `/apps/<task_id>/...`；**是否**经过 InferProxy 由 HTTPRoute 标签 **`aipilot.bjuci.io/app-ext-proc`** 与 **EnvoyExtensionPolicy** 共同决定。platform 鉴权以 **ServingTask 可见范围**为准（`AuthorizeAppService`）。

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

**P1: APP Publish / 应用市场（后续迭代）**

- Inference 可以通过 `/api/v2/onlineinference/{id}/publish` 发布为 InferService（推理服务市场）
- 通用 APP **本期不**进入推理服务市场；`/publish` 对 APP 任务应拒绝，直至「应用市场」产品方案落地
- 后续若需要服务发现/共享，可单独定义 API 或扩展 Publish 语义

**P1: APP 健康状态仅基于 readyReplicas**

- 当前 `UpdateHealthByK8sReadiness` 仅使用 K8s readiness 作为健康源
- 对于需要应用层健康检查的场景（如 APP 的 HTTP liveness probe 返回了错误但 Pod 仍然 Ready），当前机制无法捕获
- 建议增加可选的应用层健康探测（可复用 Health Poller 的能力）

**P1: 缓存一致性风险**

- InferProxy 缓存 auth 结果 5 分钟，若 APP 被删除或 ServingTask 可见范围变更，数据面请求仍可在 TTL 内通过鉴权
- 建议引入缓存失效通知机制（如任务删除/停止时主动清理缓存，或缩短 APP 路径缓存 TTL）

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
- 缺少 `AuthorizeAppService` 的异常场景测试（task 不存在、task 非 APP 类型、token 无效、Header 缺少项目上下文等）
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
- **路径统一 + 标签分流**: APP 均为 `/apps/...`；passthrough 依赖 `app-ext-proc=false` 且不挂 ext_proc；platform 挂 ext_proc 并走 `AuthorizeAppService`
- **APP 能力增强**: 支持 UI 标记（HasUI）、额外内部端口（ExtraServicePorts）、`share_dev_mounts` 多挂载与 `dataset_refs` 数据集挂载（JM `DATASET` ref），InferPath 统一作为服务路径前缀

主要风险点在于：

- 核心文件代码量过大（`servingtask_mgr.go` 2891 行），维护成本高
- APP 子类型（Agent/MCP）差异化尚未实现，当前仅做了类型编码预留
- 数据面 auth 缓存一致性需要关注（APP 删除/停止后 5 分钟窗口期）
- APP 持久存储的生命周期管理尚未实现（删除 APP 时不清理存储，留待存储管理服务统一处理）

设计决策说明：

- **APP Publish / 应用市场**: 通用 APP 本期不进入推理服务市场；后续迭代单独规划
- **AuthorizeAppService 鉴权粒度**: 与 ServingTask 可见范围一致的平台准入；APP 内部 RBAC 由应用自身实现
- **`/apps/serving/` 路径语义**: 属于上一版本遗留的推理路径，与 `/serving/` 等价，均为 Inference 语义，需要持续兼容
- **passthrough 性能优化**: 采用 HTTPRoute 标签 **`app-ext-proc=false`** + EEP **不**对这类路由挂 ext_proc，避免 passthrough 走 InferProxy；`auth_mode` 变更**不改变**对外 URL，更新标签与网关策略即可
- **ServicePrefix 与 InferPath 统一**: APP 类型下 InferPath 语义即为 ServicePrefix（服务路径前缀），默认 `/`（catch-all），无需引入独立的 ServicePrefix 字段
- **存储清理延迟**: Infercenter 不挂载用户目录，APP 删除时不清理存储数据，后续由独立的存储管理服务统一处理

---

## 附录 A: Passthrough 鉴权优化方案选型（演进记录）

### 问题背景

passthrough 模式的 APP 不需要平台鉴权；若仍经过 ext_proc，即使读头短路也会产生固定开销。

### 演进

| 阶段 | 做法 |
|------|------|
| 早期 | HTTPRoute 注入 `X-Aipilot-App-Auth-Mode`，InferProxy 读头：`passthrough` → CONTINUE，`platform` → `AuthorizeAppService`。 |
| **当前** | HTTPRoute **Labels** `aipilot.bjuci.io/app-ext-proc`=`true`\|`false`；**EnvoyExtensionPolicy** 仅对 `true` 挂 ext_proc。passthrough **不**进 InferProxy；platform 进 ext_proc 并 **始终** `AuthorizeAppService`。主路由仅 Set `X-Forwarded-Prefix`。 |

### 运维要求

1. **统一 URL**: `/apps/<task_id>/...`（不变）。
2. **EEP**: 为 `runtime-type=application` **且** `app-ext-proc=true` 的 HTTPRoute 配置 ext_proc（建议 APP 使用仅 RequestHeaders / 无 body 的 processingMode）；passthrough 路由 **不要**被 ext_proc EEP 选中。
3. **推理**: `/serving` 与 `/apps/serving` **始终**走 `AuthorizeInferenceService`。
