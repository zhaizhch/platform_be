# 异构计算资源混合调度支持详细设计文档

## 1. 背景与业务价值

当前平台底座中，NVIDIA 系列 GPU 资源被抽象并统一注册为基础级别的资源名称 `nvidia.com/gpu`。该上报机制导致 Kubernetes 调度器（Volcano）及配额系统面临**资源维度感知缺失**的问题：在同一个计算队列（Queue）辖区内，调度平面无法区分如 A100、V100 等具备明显性能代差的异构设备硬件，因而无法满足精确的配额流控治理以及细粒度的异构计算环境混合调度需求。

本设计提出一项全链路的资源可见度增强方案：旨在通过设备感知层（Device Plugin）将同构 GPU 资源实体进行型号具象化标记（Resource Reification，如将 A100 特化为 `nvidia.com/gpu-a100`），辅以平台后端（Platform-Backend）的机器型号动态映射机制，从而在平台层达成以下核心交付价值：

- **异构配额精细化管控**：单一队列支持多种显卡型号及其精确配额控制。
- **异构节点混合调度**：支持异构加速器资源在同一计算集群（Cluster）及其逻辑队列（Queue）内的混合调度能力。

## 2. 总体架构设计

### 2.1 全链路架构图

本架构围绕前端交互（UI）、控制平面（Platform-BE）、数据库元数据（DB）、调度平面（Volcano）以及节点设施层（Node/DP）进行全链路协同。

```mermaid
graph TD
    subgraph "前端表现层 (UI/Frontend)"
        F_Job[任务提交页面: 资源选择器]
        F_Quota[配额管理页面: 异构看板]
    end

    subgraph "控制平面 (Platform Backend)"
        API[API Gateway]
        QM[Quota Manager: 多维资源校验]
        DM[Device Mapper: 机器型号与资源名映射]
        JobMgr[Job Manager: 注入特定 Resource Name]
        PM_DB[(Physical Machine DB: accelerator_resource_name)]
        
        API --> DM
        DM --> PM_DB
        QM --> PM_DB
    end

    subgraph "调度与资源层 (K8s / Volcano)"
        Volcano[Volcano Scheduler]
        NodeA100[Node A100: nvidia.com/gpu-a100]
        NodeV100[Node V100: nvidia.com/gpu-v100]
        DP[Device Plugin: 硬件型号自动上报]
    end

    F_Job -- "1.动态获取型号与资源键" --> API
    F_Job -- "2.提交包含 machine_model 的任务" --> API
    API -- "3.提交特化 Pod (Requests: a100)" --> JobMgr
    JobMgr -- "4.预扣减型号对应配额" --> QM
    JobMgr -- "5.提交job到调度" --> Volcano
    Volcano -- "6.感知型号，精准分发" --> NodeA100
    DP -- "自动上报特化资源" --> NodeA100
    DP -- "自动上报特化资源" --> NodeV100
```

### 2.2 全链路交互序列图

下面演示了配置初始化阶段及一个实际离线作业从提交至最终调度的系统交互时序。

```mermaid
sequenceDiagram
    participant Admin as 平台管理员
    participant BE as Control Plane (platform-be)
    participant DB as 关系型数据库 (physical_machine)
    participant K8s as K8s API (Volcano Controllers)
    participant Node as Kubelet / Device Plugin

    Note over Node: 1. 设备能力发现与上报
    Node->>K8s: 注册节点容量 (Allocatable: nvidia.com/gpu-a100=8)
    
    Note over Admin, BE: 2. 存量资产与队列配额管理阶段
    Admin->>DB: 绑定物理机型与异构资源字典 (A100 -> nvidia.com/gpu-a100)
    Admin->>BE: 为目标队列划拨混合套餐 (A100=4, V100=4)
    BE->>K8s: 修订 Volcano Queue (Deserved/Capability 区分布局不同 GPU)

    Note over User, K8s: 3. 业务提交与执行阶段
    User->>BE: 提交异构混合训练任务
    BE->>BE: Quota预检 & 额度即时冻结 (扣减该型号资源)
    BE->>K8s: 构造并提交 Pod YAML (Request/Limit: 特定卡型标量)
    K8s->>Volcano: 事件分发触发调度流水线
    Volcano->>Node: 匹配资源及节点亲和，将对应 Pod 绑定至合规异构节点
```

## 3. 核心机制设计

### 3.1 Device Plugin (DP) 演化方案

- **改动点**：基于 `nvidia-k8s-device-plugin` 源码，在 `main.go` 中植入逻辑，利用 NVML 库读取 GPU 型号（Model Name），并将其作为后缀附加到资源名称中（如 `nvidia.com/a100`）。
- 同款卡型不同机型不能在同一个队列中混用（原因：dp无法区分a100-1和a100-2）
- **向后兼容**：支持在集群中同时存在多种型号的卡，且每台机器根据其实际安装的卡型号精确上报。

### 3.2 资源映射策略 (Card vs. Machine Model)

- **拓扑映射与队列级一致性约束**：平台允许在全局维度将同款异构卡实体挂载于多种机型组合。但在单一资源队列（Queue）辖区内，同款卡型必须维持唯一规格的资源标识映射。例如，某队列下 A100 仅可统一注册为 `nvidia.com/a100-1`，禁止同队列内混入 `nvidia.com/a100-2` 等派生规格，以此保障配额计算的唯一性与确定性。
- **调度精确性**：Job 配合 `nodeSelector` 指定 `machine-type` 标签。

## 4. 业务场景示例：角色化异构混合训练 (Role-Based Scheduling)

以下 YAML 提供了一个具有代表性的分布式 PyTorch 训练任务范例：其中计算密集型 Master 角色独占利用 A100，同时一般运算能力的 Worker 集群按需申请 V100 以实现降本诉求。

```yaml
apiVersion: batch.volcano.sh/v1alpha1
kind: Job
metadata:
  name: hetero-mixed-workload
spec:
  minAvailable: 2
  schedulerName: volcano
  queue: heterogeneous-resource-queue
  tasks:
    - replicas: 1
      name: master-dense-compute-role
      template:
        spec:
          containers:
            - name: master
              resources:
                requests:
                  nvidia.com/a100: 8 # 精确请求 8 卡 A100
                limits:
                  nvidia.com/a100: 8
          nodeSelector:
            aipilot.bjuci.io/machine-model: A100-SUPER-NODE-TYPE
    - replicas: 2
      name: worker-general-compute-role
      template:
        spec:
          containers:
            - name: worker
              resources:
                requests:
                  nvidia.com/v100: 8 # 每副本独立请求 8 卡 V100
                limits:
                  nvidia.com/v100: 8
          nodeSelector:
            aipilot.bjuci.io/machine-model: V100-GENERAL-NODE-TYPE
```

## 5. 组件级改造实施说明

### 5.1 Device Plugin 层修改 (外部组件)

1. **资源重命名**：修改 NV DP logic，通过显卡型号自动生成资源名称。
2. **上报策略**：停止上报通用的 `nvidia.com/gpu`，改为上报具体的型号资源，如 `nvidia.com/a100`。

### 5.2 数据库元数据字典更新 (Physical Machine Metadata)

对于系统核心表 `physical_machine`，必须落实记录级别上的型号隔离字段 `accelerator_resource_name`。

**数据字典参照**：

| machine_model (平台机型) | accelerator_model (硬件实体) | accelerator_resource_name (资源名) |
| :--- | :--- | :--- |
| A100-NODE | A100 | nvidia.com/gpu-a100 |
| V100-NODE | V100 | nvidia.com/gpu-v100 |

### 5.3 控制平面服务端适配 (platform-be API)

#### 5.3.1 队列资源转化模块 (`volcano.go`)

**改造意图**：使 `buildResourceSpec` 在同步配额视图至 Volcano Queue CRD 时，引入自适应的 K8s 源名称。

```go
// buildResourceSpec 根据实体配额构建 Volcano Queue 的资源规格
// 遵循 Google 编程规范：逻辑清晰，带详细中文注释
func (m *InternalQuotaManager) buildResourceSpec(entityQuota *pbcenter.EntityQuota) (deserved client.ResourceSpec, capability client.ResourceSpec) {
    // 遍历计算队列中不同优先级的配额批次
    for _, quota := range computingQuotaList {
        // 从物理机缓存中捕获异构卡对应的真实资源名 (e.g. nvidia.com/gpu-a100)
        // physical_machine 表增加了 accelerator_resource_name 字段
        physicalMachine, err := m.computingQuotaCache.GetPhysicalMachine(quota.ResourceSpec.MachineModel)
        if err != nil {
            log.Errorf("获取物理机型失败: %v", err)
            continue
        }
        
        // 转换资源名为 K8s 标准 ResourceName 类型
        resourceName := v1.ResourceName(physicalMachine.AcceleratorResourceName)
        
        // 根据配额优先级（Guaranteed/NonGuaranteed）注入资源规格
        // AddPbResourceSpec 现已支持多维资源键的并发存入逻辑，不再只处理一维 nvidia.com/gpu
        switch quota.Priority {
        case api.NonGuaranteed:
            nonguaranteed.AddPbResourceSpec(quota.ResourceSpec, resourceName)
        case api.Guaranteed:
            guaranteed.AddPbResourceSpec(quota.ResourceSpec, resourceName)
        }
    }
    return deserved, capability
}
```

#### 5.3.2 任务资源构建模块 (`cr_fill.go`)

**改造意图**：`buildGPUResources` 需自适应地为容器投喂正确的 Request/Limit 参数及调度约束属性。

```go
// buildGPUResources 为任务容器注入异构 GPU 资源请求与限制
// model 参数包含从数据库中查询到的物理机元数据
func buildGPUResources(jobContainer *corev1.Container, resources *pbcommon.ComputingResourceSpec, model *pbquota.PhysicalMachineModel, nodeTotal int32) error {
    vendor := model.GetResourceDetail().GetVendor()
    
    // 仅针对 NVIDIA 厂商设备进行特化资源名注入
    if strings.Contains(strings.ToLower(vendor), types.AccelVendorNvidia) {
        // 关键变更：从数据库配置获取特化资源名（如 nvidia.com/gpu-a100），规避硬编码
        gpuResource := corev1.ResourceName(model.GetResourceDetail().GetAcceleratorResourceName())
        
        // 设置对应特化资源的 Request 和 Limit，确保调度精准匹配
        jobContainer.Resources.Requests[gpuResource] = resource.MustParse(fmt.Sprintf("%d", resources.GetAcceleratorCount()))
        jobContainer.Resources.Limits[gpuResource] = resource.MustParse(fmt.Sprintf("%d", resources.GetAcceleratorCount()))
    }
    return nil
}

// AddModelAffinity 为 Pod 注入节点亲和性，强制约束机器型号以实现双重保险
func AddModelAffinity(corev1Affinity *corev1.Affinity, machineModel string) {
    // 构造节点亲和性项：aipilot.bjuci.io/machine-model In [machineModel]
    // 预防万一资源名称冲突时，仍能正确落在指定型号节点上
}
```

## 6. 前端适配修改建议 (Frontend Adaptation)

由于资源维度从一维（GPU 数量）扩展为多维（型号 + 数量），前端需要进行以下联动调整：

### 6.1 配额管理面板(Quota Management) ——队列配额

1. **配额资产拓扑更新**：
   - 资源管理模型由原有的“**单队列-单一机型**”映射演进为**单队列-多种异构机型**的架构方案，实现队列深度感知下属多款异构硬件的配额并存与隔离。
2. **多维资源看板透视**：
   - 构建基于**型号维度的堆叠分布图 (Stacked Distribution View)**，实时呈现各硬件型号（如 A100/V100）在物理集群中的实时占用率、配额水位等监控指标。

### 6.2 任务提交页面 (Job Submission)

1. **上下文感知资源选择器 (Intelligent Resource Selector)**：
   - **机型动态过滤**：下拉选框将基于用户所属队列，动态列出已划分的合规机型列表。
   - **配额快照联动**：支持异步余量校验逻辑。在用户选定特定机型后，交互界面即时反馈该型号在当前调度周期内的**剩余可用配额（Quota Snapshot）**。
2. **异构角色规格编排 (Heterogeneous Role Orchestration)**：
   - 在分布式任务编排界面，支持为不同逻辑角色（如 Master、Worker、Helper）分别绑定异构的算力/机型规格，实现“角色级资源特化”配置。

### 6.3 报表模块

- **多维度统计视图**：队列相关的配额使用率与报表统计，需全面支持按具体机型（如 A100、V100）进行细粒度拆分与透视分析，以便于精确度量异构资源的投入产出比与核算成本。

## 7. 平滑升级方案 (Smooth Upgrade Strategy)

由于本设计深度涉及底层核心资源模型定义的重构（从单一维度的 `gpu` 演进为细粒度多维的 `gpu-型号`），必须执行“停服更新、双向兼容”的严格演练策略，确保生产环境业务的高可用性与状态的完整性。

### 7.1 核心原则

- **存量任务安全重启 (Safe Restart for Legacy Jobs)**：实行停服维保（Downtime Upgrade）流程。升级启动阶断，主动对集群内处于运行态（Running）的作业下发请求进行优雅终止（Graceful Stop）；在升级维护窗口期间，全局封锁 API 调度通道，拒绝接收从前端提交的新作业实例；待集群节点侧（Device Plugin）与管控侧完成升级并校验通过后，统一放行调度器并自动恢复旧任务的重新调度与唤醒执行。
- **资源感知平滑过渡 (Smooth Scheduling Transition)**：在平台控制平面与跨界调度的协议绑定过程中，严格防御因新旧资源标识（Resource Name）语义不一导致的调度黑洞或死锁。

### 7.2 监控与回滚计划

- **监控指标收敛点**：以 Volcano 调度器组件内触发的 `FailedScheduling` 及 `PodPending` 核心事件为首要监控告警信标，重点下钻排查由于“请求的显卡规格未定义（Request Resource Not Found）”诱发的异常挂起。
- **熔断回滚机制**：如在灰度验证中触发大规模调度崩塌阈值，需遵循无损回退原则

## 8. 重点问题讨论

### 8.1 混合调度场景下不同 Role 是否支持异构优先级

**结论：架构底层已原生支持，用户按需配置。**

基于对系统源码（如 `JobQuotaRequest` 与 `ComputingQuotaItem` 定义）的分析，本方案在架构层面具备为分布式任务中不同角色（Role）分配独立优先级的技术支撑：

- **原子化配额申请**：领域模型 `JobQuotaRequest` 允许其内部的每个 `QuotaItem` 携带独立的 `Priority` 属性。在执行 `PutJobQuota` 逻辑时，管控平面（Platform-BE）会完整透传这些细粒度优先级至 QuotaManager。
- **异构优先级优势**：在复杂的异构混合训练中，建议将 Master/Parameter Server 角色配置为高优先级（High），而将大量消耗算力的 Worker 角色配置为普通或低优先级（Medium/Low）。这种模式能有效防止在集群资源极度紧缺时，因 Worker 节点触发抢占导致的“Master 存活但无计算资源”的调度僵局，提升 Job 的整体健壮性。
- **现状与约束**：虽然底层数据流已打通，但目前的 UI 提交界面与 K8s 资源渲染逻辑（YAML 生成）仍默认采用 Job 维度的全局优先级。若需完全落地，仅需在前端增加 Role 级优先级配置项，并在 Backend 侧将该属性映射至 PodSpec 的 `priorityClassName` 即可。

## 9. 技术背景依赖材料 (Reference Context)

作为项目立项与方案定型的原始材料追溯来源：

- [异构混合调度方案推导：DP 更新策略、源码修编过程归档](https://uq7k0p2ou5h.feishu.cn/docx/KfnSd3FZVoRw34xUvRxcwRh1n6e)
- [资源模型梳理、机型混布影响及多维队列套餐架构分析](https://uq7k0p2ou5h.feishu.cn/docx/LiDfdlC73oWQZcx77HwcC3MznMg)
