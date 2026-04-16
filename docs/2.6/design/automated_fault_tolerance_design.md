# 自动容错（Automated Fault Tolerance）详细设计文档

## 1. 背景与业务价值

在大规模 AI 分布式训练（如 PyTorchJob）与常态化推理服务（如 Deployment、Aibrix）场景中，基础设施的硬件故障（如 GPU XID 错误、ECC 隔离、节点宕机、网络割接等）常常导致应用级任务中断与资源死锁。此时往往需要人工介入清理异常 Pod，恢复效率低下。本设计旨在构建一套自适应的“自动容错系统（Automated Fault Tolerance）”，通过与监控侧的联动结合 K8s 控制与调度流，实现故障节点的敏捷感知与作业的自动化恢复。

主要包含的核心功能点：

1. **多态任务支持**：当前覆盖 PyTorchJob 弹性容灾、在线推理任务强杀恢复；P2 规划覆盖数据预处理（K8s 原生 Job）、Label Studio 与 Notebook 原生任务容错。
2. **范围边界明确**：离线推理任务与非 PyTorchJob 训练任务当前暂不支持自动容错。
3. **前后端接口全链路管控**：用户可在前端启停容错动作并配置重试次数限制。
4. **低延迟感知交互**：服务契约保持 gRPC，监控侧通过 grpc-gateway 以 RESTful 方式接入，缩短故障恢复窗口期。

## 2. 总体架构设计

自动容错管理横跨了前端面板、平台控制面（Platform-BE）、K8s调度与引擎设施层，以及额外的监控告警组件。

### 2.1 架构流转图

```mermaid
graph TD
    subgraph "前端业务层 (UI)"
        F_Config[任务提交界面: 配置容错策略]
        F_Dash[监控面板: 节点及任务状态总览]
    end

    subgraph "Platform 控制面 (Platform-Backend)"
        API[API Server]
        FTEngine[Fault Tolerance Engine 容错引擎]
        JobMgr[Job Lifecycle Manager]
        GRPC_Srv[gRPC Listener & grpc-gateway]
        
        API --> JobMgr
        GRPC_Srv -.-> |1.事件分发| FTEngine
        JobMgr <--> |状态同步| FTEngine
    end

    subgraph "Kube & Workload 层"
        K_API[K8s API Server]
        JobPyTorch[PyTorchJob Elastic]
        JobPreprocess[数据预处理: K8s Job]
        JobInfer[推理负载: Deployment/Aibrix]
        JobLabelStudio[Label Studio 原生任务]
        JobNotebook[Notebook 原生任务]
        JobUnsupported[暂不支持: 离线推理/非PyTorch训练]
        NodeA[故障节点: Node-A]
        NodeB[健康节点: Node-B]
        
        FTEngine --> |2.资源调拨与干预| K_API
        K_API --> JobPyTorch
        K_API --> JobPreprocess
        K_API --> JobInfer
        K_API --> JobLabelStudio
        K_API --> JobNotebook
        FTEngine -.-> |仅记录并告警，不自动恢复| JobUnsupported
    end

    subgraph "监控与告警层 (Monitor & Alert)"
        AlertManager[AlertManager/Node Agent]
        Prometheus[Metrics 引擎]
    end

    F_Config --> API
    Prometheus --> AlertManager
    AlertManager -- "RESTful(Webhook) 推送故障事件" --> GRPC_Srv
    NodeA -- "物理故障上报" --> Prometheus
```

### 2.2 核心容错流程图

```mermaid
sequenceDiagram
    participant Alert as Monitoring & Alert
    participant backend as Fault Tolerance Engine (Platform-BE)
    participant DB as 关系型数据库 (DB)
    participant k8s as K8s API Server
    participant workloads as Traning/Inference Workloads
    
    Alert->>backend: 通过 grpc-gateway 发送 RESTful 节点故障告警 (NodeFaultRequest)
    backend->>DB: 1.将过滤并去重后的故障节点数据及告警上下文持久化保存
    backend-->>Alert: 2.直接返回 RESTful 响应，非阻塞以便监控侧快速流转 (NodeFaultResponse)
    
    Note over backend, k8s: 进入后端异步故障恢复处理流程
    
    backend->>k8s: 3.优先对故障节点打上 Cordon 标签 / Taint，阻断新 Pod 调度
    backend->>backend: 4.确定影响范围，检索该故障节点所有的关联 AI Pods
    
    loop 针对节点上的每个故障关联作业 / 推理实例
        backend->>backend: 5.判断负载归属 (训练任务 / 推理任务) 及配置 (容错是否开启?)
        
        alt 容错及恢复开关未开启
           backend-->>backend: 仅记录审计与拦截日志，跳过自动干预
        else 归属【训练任务】: PyTorchJob
           backend->>k8s: Pod Force Delete (强制剔除掉线 GPU 卡节点)
           k8s->>workloads: Elastic RDZV 感知并自动收缩/恢复容灾拓扑
        else 归属【数据预处理】: K8s 原生 Job (P2)
           backend->>k8s: Pod Force Delete + Cordon/Taint 避免回调度
           k8s->>workloads: Job 控制器在健康节点重建 Pod，任务从可恢复点继续
        else 归属【推理任务】: 原生 Deployment 或 Aibrix
           backend->>k8s: 立刻触发该节点上涉事推理 Pod 的 Force Delete
           k8s->>workloads: RS/控制器发现副本缺失，避开 Cordon 靶点并迅速在其他健康节点拉起新副本
        else 归属【Label Studio / Notebook】原生任务 (P2)
           backend->>k8s: 故障实例剔除并触发重建，复用节点隔离能力
           k8s->>workloads: 控制器在健康节点恢复实例；会话态任务提示状态持久化风险
        else 归属【离线推理 / 非 PyTorch 训练】
           backend-->>backend: 当前暂不支持自动容错，仅记录事件并上报告警
        end
    end
```

## 3. 前端交互与开关设计 (Frontend Adaptation)

### 3.1 任务提交与表单模型

针对**训练任务**和**推理任务**的创建面板，需在表单“高级设置（Advanced Settings）”中增加【自动容错】模块；P2 阶段扩展到**数据预处理（K8s Job）**、**Label Studio** 与 **Notebook** 原生任务。

1. **自动容错开关 (Auto Fault Tolerance Toggle)**：
   - 默认值：推荐关闭 (`false`)
   - 描述：发生节点级/硬件级故障时，平台是否主动抛弃损坏节点并发起故障恢复逻辑。
2. ~~**容灾重试阈值 (Max Restart Times)**（非弹性或非推理特有）：~~
   ~~- 支持数值输入（如 1 ~ 5 次）。~~
   ~~- 说明：非弹性任务在每次遭遇宕机重跑时会扣减一次容忍度，归零后将判定为 `Failed`。弹性任务和后端常驻推理任务则不受此影响（无限制拉起或靠K8s副本维持机制）。~~
3. **节点亲和性过滤 (Node Hard Affinity)**：
   - 描述：Job 需要添加硬亲和性，确保不会被调度到已经标记为坏节点（Taints/Labels）的机器上。
4. **重启策略 (Restart Policy)**：
   - 描述：Job 的重启策略需要设置为 **`OnFailure`**(训练任务)或者 **`Always`**（推理任务）。

### 3.2 接口负载 (API Payload)

对应 Platform-BE 暴露的配置实体内需要扩展：

```go
// 自动容错相关配置
// 遵循 Google 编程规范，增加注释
type FaultToleranceConfig struct {
    // 是否启用自动容错特权
    EnableAutoFaultTolerance bool  `json:"enable_auto_fault_tolerance"`
}
```

## 4. 监控告警 gRPC + grpc-gateway（RESTful）交互接口契约设计

由于故障具备偶发与高时效性，通过轮询 K8s Event 获取故障可能会产生延迟或者脱落。对内保持 gRPC 契约，通过 grpc-gateway 对外提供 RESTful Webhook 入口更稳妥。

### 4.1 Proto 契约 (Protobuf)

```protobuf
syntax = "proto3";

package faulttolerance.v1;

// 故障等级枚举
enum FaultLevel {
    FAULT_LEVEL_UNSPECIFIED = 0;
    FAULT_LEVEL_WARNING = 1;     // 告警，暂不需要剔除替换节点
    FAULT_LEVEL_FATAL = 2;       // 致命阻塞，必须干预作业
}

// 故障种类枚举
enum FaultType {
    FAULT_TYPE_UNSPECIFIED = 0;
    GPU_XID_ERROR = 1;           // GPU XIL/XID 隔离保护错误
    GPU_ECC_ERROR = 2;           // GPU 显存严重报错
    NODE_DOWN = 3;               // 机器网络/系统服务失联
    RDMA_LINK_DOWN = 4;          // 节点侧网络网卡跌落
}

// 节点异常通报请求
message NodeFaultRequest {
    string node_name = 1;        // K8s 集群中此 Node 的对象名称
    []string pods_name=6;
    FaultType fault_type = 2;
    FaultLevel fault_level = 3;
    int64 timestamp = 4;         // 纳秒级发生告警时间戳
    string detail_message = 5;   // 原始告警/日志片段
}

// 节点异常处理结果回复
message NodeFaultResponse {
    bool success = 1;            // 是否成功接收并持久化保存该告警
}

// 服务订阅
service FaultToleranceService {
    // 监控系统触发的节点硬件熔断事件上报入口
    rpc ReportNodeFault(NodeFaultRequest) returns (NodeFaultResponse) {}
}
```

### 4.2 告警持久化表结构设计 (DB Schema)

为了实现告警的去重防抖（防止监控高频连续播报同一节点的相同错误）以及保存异步故障恢复链路的上下文状态，在 Platform-BE 侧引入 `node_fault_records` 数据表。

| 字段名 | 数据类型 | 说明 / 备注 |
| :--- | :--- | :--- |
| `id` | BIGINT (PK) | 主键，自增 |
| `node_name` | VARCHAR(128) | 发生故障的底层 K8s Node 名称（业务索引字段） |
| `fault_type` | TINYINT | 枚举对应 `FaultType` (如 GPU_XID_ERROR = 1) |
| `fault_level` | TINYINT | 枚举对应 `FaultLevel` (1=Warning, 2=Fatal) |
| `alert_timestamp` | BIGINT | 监控模块上报的原始发生时间戳 |
| `detail_message` | TEXT | 原始错误事件文案或堆栈快照 |
| `status` | VARCHAR(32) | 异步流水线处理状态：`PENDING`（待处理）,  `SUCCESS`（处理成功） |
| `affected_targets` | JSON | 在处理期内匹配定位到的涉及 AI Pod 清单 |
| `error_msg` | TEXT | 恢复流水线某异步环节出现代码异常时的错误痕迹 |
| `created_at` | DATETIME | 入库时间 |
| `updated_at` | DATETIME | 更新时间 |
| `deleted_at` | DATETIME | 删除时间 |

**去重与容灾恢复依据：**
在 Platform-BE 服务接收到新节点告警事件后（RESTful 请求由 grpc-gateway 转发为 gRPC 调用），首先开启 DB 事务通过 `node_name` + `fault_type` 倒序查询该机器的既往错误。如果在指定防抖窗口（如15分钟内），或其最新的一条记录之状态尚处于 `PENDING`，即判定为冗余脉冲。Platform-BE 丢弃该条信息，可直接抵御连续告警风暴引起的重复驱逐问题。另外如果是遗留死锁，运维也可随时查询该表对应的 `error_msg` 反馈。

注：与告警模块沟通，推送的告警信息为去重之后的。

## 5. 多态业务的异构干预落地机制（含 P2 规划）

Platform-BE 侧接收告警以后，任务特例容错管理控制器负责处理后续的解耦修复：

### 5.1 PyTorchJob (Elastic RDZV 架构) 容错——(P0)

**前置依赖：**
依托于 PyTorch 内置的 Elastic RDZV 组网能力，实现节点动态上下线容灾。

**实施流程：**

1. 监控服务推入严重的节点级别硬件故障事件。
2. 控制平面（Platform-BE）筛选受该 `node` 影响并且具备 PyTorch训练身份标签的所有 `Worker Pods` 容器。
3. 执行强制删除调用：`k8s.CoreV1().Pods(ns).Delete(ctx, podId, metav1.DeleteOptions{GracePeriodSeconds: 0})`（Force Delete 策略，旨在防止 Klet 因为网络离线造成的 Terminating 等待，借强制摘卡驱赶剩余正常的 Worker 进入 C10d 的等待 Rendezvous 初始化汇聚环境）。
4. 上层弹性算子重新编排下发健康 Pod，补充到健康节点上。

### 5.2 数据预处理任务（K8s 原生 Job）容错——(P2)

**定位与约束：**
数据预处理任务容器编排形态通常为 K8s 原生 Job，容错处理路径与训练任务基本一致，但需满足任务幂等或断点续跑能力。

**实施策略（与训练基本一致）：**

1. Engine（Platform-BE）根据故障节点反查受影响的 K8s Job Pod。
2. 对受影响 Pod 执行 Force Delete，快速释放坏节点占用并触发 Job 控制器重建。
3. 结合 Cordon/Taint 机制避免重建 Pod 再次调度到故障节点。
4. 对于业务侧无断点机制的预处理任务，需在文档和前端显式提示“故障恢复可能导致阶段性进度回退”。

### 5.3 推理任务（在线 Deployment / Aibrix）容错——(P1)

**前置局限 / 依赖：**
推理实例（尤其是大模型 Aibrix 与 常驻 Deployment ），容错必须兼具极致响应效率，任何挂在 `Terminating` 僵死的副本均可能占据网络负载均衡 IP 或者强关联外部配额调度锁。

**实施策略：**

1. Engine（Platform-BE）筛查掉线硬件涉及的上述推理后端代理容器。
2. **立刻执行 Force Delete**，剥夺其计算权限使其归还逻辑配额位标。
3. 如果是 K8s Core 原生 Deployment 对象：由于主动掐断加附带 Node 问题封禁机制打通，上游 ReplicaSet 检查到缺失 Pod 会光速往其余完好群内投递新的实例补充算力规模。
4. 如果是专用的 Aibrix 引擎：Engine 通过同步信息让 Aibrix 控制器剥离该死机相关的 KV 缓存记录与映射指针。使得整体网关服务能把并发流量安全排产向新诞生的或其余现有存活状态推理节点。

### 5.4 Label Studio 与 Notebook 原生任务容错——(P2)

**范围定义：**
面向平台内置的 Label Studio 与 Notebook 原生任务形态，提供统一自动容错开关能力并接入节点故障恢复链路。

**实施策略：**

1. 故障检测后按任务关联关系识别受影响实例 Pod。
2. 执行故障实例剔除与重建流程，并复用节点隔离能力（Cordon/Taint）。
3. 对存在本地态/会话态依赖的 Notebook 任务，前端需增加状态提示，建议用户开启外置存储或定期保存。

### 5.5 暂不支持范围（P2）

1. **离线推理任务**：当前暂不纳入自动容错处理范围。
2. **非 PyTorchJob 训练任务**（如 MPIJob/Volcano Job）：当前暂不支持自动容错。
3. 上述两类任务在后续能力完善后再评估纳入优先级与技术方案。

## 6. 用户使用手册与最佳实践 (User Manual & Best Practices)

为了保障自动容错机制能够达到预期效果，用户在使用时请务必遵循以下规范：

1. **断点续训 (Checkpointing)**：
   - **说明**：凡是开启自动容错的训练任务，务必在训练代码中定期保存 Checkpoint。
   - **要求**：任务在发生故障被重新拉起时，需要确保代码能够自动读取并从最近的 Checkpoint 继续训练，避免因故障重启导致进度归零。

2. **PyTorchJob 弹性策略 (Elastic Policy)**：
   - **说明**：提交 PyTorch 训练任务时，若要使容错和节点动态摘除（弹性下线）生效，必须在任务的~~配置或~~启动命令中开启 `ElasticPolicy`。

## 7. 技术背景与参考文档 (Reference Context)

以下飞书文档供后续开发或排障时作为原始方案回溯参考：

- [自动容错底座与异常监控交互设计原案](https://uq7k0p2ou5h.feishu.cn/docx/SXWtdAb0foGdLExJeYYcauEpnFh)
注：离线推理当前不支持自动容错；数据预处理、Label Studio、Notebook 在 P2 阶段接入时，若业务无断点或状态持久化机制，故障重启仍可能导致部分进度丢失。
