# Jobflow

# 深入理解 Volcano JobFlow：云原生批量计算的作业编排利器

在复杂的云原生 HPC（高性能计算）、AI 模型训练以及大数据处理场景中，一个完整的工作流往往不是单一的任务，而是由多个互相依赖、先后解耦的子任务组成的 DAG（有向无环图）。


为了原生解决这一痛点，华为云主导的开源项目 [Volcano](https://volcano.sh) 在 **v1.8.2** 版本中正式引入了 **JobFlow**。作为 Volcano 生态内的轻量级任务流编排引擎，JobFlow 专门用于管理多个批量计算任务（Batch Jobs）的并发与依赖关系，从而大幅提升整体的计算效率与资源利用率。

本文将结合 Volcano 官方文档与设计方案，详细剖析 JobFlow 的核心术语、工作架构，列举其已支持的强大能力，并展望其未来的演进路线图（Roadmap）。

---

## 1. 核心术语与概念（Core Concepts）

要理解 JobFlow 的编排逻辑，首先要掌握其引入的两个全新基石对象，以及它们与传统 Volcano 任务的关系：

- **`JobTemplate`（任务模板）**
    
    扮演着"蓝图"的角色。它声明了一个作业的配置规格（如所需的 CPU/GPU 资源、镜像、挂载卷等）。用户只需定义一次 `JobTemplate` 就可以在不同的流程中被多次引用，极大提升了配置的可重用性。扮演着“蓝图”的角色。它声明了一个作业的配置规格（如所需的 CPU/GPU 资源、镜像、挂载卷等）。用户只需定义一次 `JobTemplate` 就可以在不同的流程中被多次引用，极大提升了配置的可重用性。
    
- **`JobFlow`（任务流）**
    
    负责控制逻辑的 CRD（Custom Resource Definition）。`JobFlow` 聚合了多个 `JobTemplate`，并通过强大的控制流原语（过程控制语句），定义了这些作业的依赖关系、执行阶段和执行顺序。
    
- **`VcJob`（Volcano Job）**
    
    Volcano 最核心的批量任务资源实体。`JobFlow` 本身并不直接拉起 Pod 执行计算，而是作为上层编排者。当满足触发条件时，`JobFlow` 会根据绑定的 `JobTemplate`，在 K8s 中动态创建出实际运行的 `VcJob`。
    
    

---

## 2. 工作原理与架构剖析

通过以下的系统流转拓扑图，我们可以清晰地看到 JobFlow 是如何在 Kubernetes 集群中运转的：

```mermaid
graph TD
    subgraph 用户层
        A[开发者/数据科学家] -->|kubectl apply| B(JobFlow YAML)
        A -->|kubectl apply| C(JobTemplate YAML)
    end

    subgraph K8s APIServer
        B --> D[JobFlow CRD]
        C --> E[JobTemplate CRD]
    end

    subgraph Volcano 控制面
        D -. Watch .- F
        E -. Watch .- F
        F[JobFlowController] -->|解析依赖依赖 & 满足条件| G{生成 VcJob 实例}
        G -->|Task 1: VcJob-A| H[VcJobController]
        G -->|Task 2: VcJob-B| H
        H -->|拆解为任务组| I[创建 PodGroup & Pods]
    end

    subgraph 调度层
        I -. 资源请求 .- J
        J[vc-scheduler] -->|统一调度, Gang Scheduling| K((Worker Nodes))
    end
```

**解析：**

1. 用户向 K8s 提交 `JobTemplate` 和定义了编排逻辑的 `JobFlow` 资源。
2. 驻留在后台的 **`JobFlowController`** 监听这些对象，解析出第一批需要启动的任务。
3. Controller 利用 `JobTemplate` 中的配置，"实例化" 对应的 Volcano `VcJob` 对象。
4. **`VcJobController`** 接手并创建出 PodGroup，最终交由 **`vc-scheduler`** 进行高级调度（如 Gang Scheduling 或 Binpack）。
5. 当前一个 `VcJob` 完成（Succeeded）或失败（Failed）时，`JobFlowController` 捕捉到状态变化，根据设定的逻辑决定是否拉起下一步的 `VcJob`。

---

## 3. 当前已支持的核心能力：基于 DAG 的 Multi-in-Multi-out 编排（Supported Capabilities）

与市面上偏向原生代码级控制逻辑（如 if/else、循环）的通用工作流引擎不同，**JobFlow 目前的核心设计哲学是基于有向无环图（DAG）的状态依赖流**。它通过声明任务节点之间的前置条件，优雅地实现了复杂的 `Multi-in-Multi-out`（多入多出）拓扑。

以下是其当前支持的核心编排能力：

**Features that have been implemented**

- Create JobFlow and JobTemplate CRD
- Support sequential start of vcjob
- Support vcjob to depend on other vcjobs to start
- Support the conversion of vcjob and JobTemplate to each other
- Supports viewing of the running status of JobFlow

**Features not yet implemented**

- JobFlow supports making changes to jobtemplate when referencing jobtemplate
- `if` statements
- `switch` statements
- `for` statements
- Support job failure retry in JobFlow
- Integration with volcano-scheduler
- Support for scheduling plugins at JobFlow level

### 3.1 基于拓扑依赖的 DAG 构建

JobFlow 允许用户通过定义任务节点（`VcJob`）之间的先后依赖（`dependsOn`），从而实现纯粹的任务先后顺序控制。目前的 `dependsOn` 仅要求上游指定的任务全部成功执行完毕后，下游才会被触发。通过这种确定性的"完成即放行"机制，自然形成了复杂的扇入（Fan-in）与扇出（Fan-out）结构。JobFlow 允许用户通过定义任务节点（`VcJob`）之间的先后依赖（`dependsOn`），从而实现纯粹的任务先后顺序控制。目前的 `dependsOn` 仅要求上游指定的任务全部成功执行完毕后，下游才会被触发。通过这种确定性的“完成即放行”机制，自然形成了复杂的扇入（Fan-in）与扇出（Fan-out）结构。

- **顺序执行（Sequential）**：最基础的依赖，Job B 等待 Job A 完成。
- **单入多出（Fan-out / 并行执行）**：Job A 完成后，所有将 Job A 设为前置节点的后续任务（如 Job B、C、D）会同时被触发并并发执行。
- **多入单出（Multi-in）**：Job D 配置了同时依赖 Job A、B、C。此时表现为严格的前置阻塞。只有当 A、B、C 三个任务**全部成功执行完毕**时，Job D 才会进行调度。

### 3.2 Multi-in-Multi-out DAG 拓扑图示

为了更直观地理解，我们可以看下面这个极简的 AI 数据处理到模型训练的 `Multi-in-Multi-out` 流水线拓扑图。在目前的 JobFlow 机制中，所有的有向边都**隐式代表着"依赖的上游成功跑完"这一固化条件**，不存在其他的判断侧枝。为了更直观地理解，我们可以看下面这个极简的 AI 数据处理到模型训练的 `Multi-in-Multi-out` 流水线拓扑图。在目前的 JobFlow 机制中，所有的有向边都**隐式代表着“依赖的上游成功跑完”这一固化条件**，不存在其他的判断侧枝。

```mermaid
graph TD
    classDef success fill:#d4edda,stroke:#28a745,color:#155724;
    classDef pending fill:#fff3cd,stroke:#ffc107,color:#856404;

    subgraph Data Processing Stage Fan-out
        A(["Job A - Data Extraction"])
        A --> B(["Job B - Data Clean 1"])
        A --> C(["Job C - Data Clean 2"])
        A --> D(["Job D - Data Clean 3"])
    end

    subgraph Model Training Stage Multi-in
        B --> E(["Job E - Distributed Training GNN"])
        C --> E
        D --> E
    end

    subgraph Validation Multi-out
        E --> F(["Job F - Eval Stage 1"])
        E --> G(["Job G - Eval Stage 2"])
    end

    class A,B,C,D success;
    class E,F,G pending;
```

**图解说明：**

1. **Fan-out**：`Job A` 成功执行后，由于无其它限制，系统扇出拉起 3 个并行的清洗任务。
2. **Multi-in（严格等待）**：`Job E` 仅声明了 `dependsOn: [B, C, D]`。JobFlow 会令其保持等待状态，直到这 3 个数据清洗任务**全部标记为成功**后，才会触发 `Job E` 的创建。
3. **Multi-out**：训练任务 `Job E` 完成后，系统并发拉起后续无关依赖的评测任务 F 和 G。

### 3.3 原生 Volcano 状态洞察

相比独立的工作流引擎，JobFlow 作为"亲儿子"，天然能读懂 `VcJob`。即便流控逻辑极简，但对于底层因资源下发失败导致 Pending，甚至是驱逐事件引起的重试，JobFlow 都能够原生正确拾取状态并维护整个 DAG 的鲁棒性流转，避免发生引擎僵死现象。相比独立的工作流引擎，JobFlow 作为“亲儿子”，天然能读懂 `VcJob`。即便流控逻辑极简，但对于底层因资源下发失败导致 Pending，甚至是驱逐事件引起的重试，JobFlow 都能够原生正确拾取状态并维护整个 DAG 的鲁棒性流转，避免发生引擎僵死现象。

---

## 4. 未来演进与路线图（Roadmap）

虽然这种极简的 DAG 依赖模型解决了常规的并行批处理调度需求，但在面向高阶的算子流水线时仍缺少弹性逻辑。根据社区的长线规划方向，这些当前不支持的高级功能都在未来的补足清单中：

### 4.1 灵活的触发机制与条件解耦（Status-driven Triggers）

目前 JobFlow 局限于"等待全部前提成功"。后续计划在 DAG 控制器中引入丰富的按条件触发和松散放行策略：目前 JobFlow 局限于“等待全部前提成功”。后续计划在 DAG 控制器中引入丰富的按条件触发和松散放行策略：

- **细粒度结果捕获（onSuccess/onFailed 等）**：上游任务失败也能走入特异性的分支链，支持补救节点的错误处理，并借此可扩展各类 `Switch-case` 判定路由。
- **汇聚控制（All/Any Iteration）**：在类似于 Multi-in 的场景下，支持只要某一个源节点完成（`any`）即可触发的并发"抢跑"机制，打破死板的绝对同步。**汇聚控制（All/Any Iteration）**：在类似于 Multi-in 的场景下，支持只要某一个源节点完成（`any`）即可触发的并发“抢跑”机制，打破死板的绝对同步。

### 4.2 复杂编程逻辑与底层兜底层

- **循环语义（Loop）**：计划实现解决超参数分布探索等痛点的重复派发执行流程。
- **原生的流层面隔离重试机制**：允许在流控级别中定义 `maxRetries`（最大拉起次数）及其它如 `Exponential Backoff` 指数级退避重启等恢复策略，保证大型任务的安全重跑。

### 4.3 解耦与可重用性提升

计划进一步对不同 Namespace 或大型跨租户场景下的 `JobTemplate` 进行统一管理，探索基于中心化仓库的 Template Hub 机制，提升算力复用的便捷性。

## 5. 更多特性与落地实践（博云贡献与实践）

JobFlow 是 Volcano 社区孵化中的子项目，由博云主导并联合社区开发者共同贡献。作为轻量化任务流编排引擎，它可以帮助用户简洁地管理多个任务的并行与依赖关系，大幅度提升整体计算效率。可广泛应用于高性能计算、AI、生物医药、图片处理、美颜、游戏 AGI、科学计算等场景。据博云分享，JobFlow 已在国内某知名研究所落地应用，通过任务流编排解决了用户数据预热、回收、业务资源限制、过高 IO 导致节点宕机等问题，在硬件环境不变的前提下，持续提升了任务计算效率。

### 工作流编排的现状与优势

云原生批量计算如果生态隔离、技术栈不兼容，将无法满足对资源利用率的更高要求，JobFlow 提供了统一的作业编排管理：

- **大规模与复杂场景**：用于大规模、复杂的作业编排运行，如大规模作业管理、复杂的流程编排、作业流程可视化等。
- **无人值守与自动化**：通过 JobFlow 可以实现无人值守、自动运行、定时启动等高级特性。比如下发一个 AI 训练作业，开发工程师只需在对应时间节点检查运行情况，节省大量时间与精力。
- **高可用与容错机制**：JobFlow 提供多种容错机制。当节点发生故障时，可将作业迁移到其他节点保证稳定运行。JobFlow 还提供了多种执行策略，如条件判断、`onSuccess`、`onFailed` 以及串行、并行的处理逻辑。
- **大规模分布式作业支持**：支持动辄几千上万核心的分布式、大规模作业（如 AI 作业训练），通过 Volcano 和 JobFlow 可确保大规模作业的稳定执行。

### 详细的 JobFlow 资源创建及调度执行流

除了前文的架构剖析外，实际在 K8s 中启动的精细步骤如下：

1. **资源创建**：鉴权通过之后，将通过 `kube-apiserver` 创建 `JobTemplate` 和 `JobFlow` 两个资源对象。
2. **作业实例化**：`JobFlowController` 根据 JobFlow 的配置，以 `JobTemplate` 为模板（JobTemplate 是可复用资源，作业模板类似时只需创建一个即可），创建并下发对应的 `VcJob`。
3. **Pod 组创建**：`VcJob` 创建完成后，`VcJob Controller` 会创建对应的 `Pod` 和 `PodGroup`。
4. **调度与状态回写**：`vc-scheduler` 会从 `kube-apiserver` 获取 `Pod`/`PodGroup` 和节点信息，统一进行高级调度，并将节点信息回写到对应的 `VcJob` 状态中。
5. **节点分配**：节点被成功分配给对应的 Pod。
6. **容器启动**：`Kubelet` 从 `kube-apiserver` 获得配置，启动相应的容器执行具体计算。

---

## 参考文档

- [深入理解 Volcano JobFlow：云原生批量计算的作业编排利器](https://www.bocloud.com.cn/dynamic/show-2062.html)
- [JobFlow Design（Volcano 官方设计文档）](https://github.com/volcano-sh/volcano/blob/master/docs/design/jobflow/README.md)