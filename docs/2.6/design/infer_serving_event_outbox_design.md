# infer_serving 统一事件表与状态 Outbox 设计说明

## 1. 文档目的与范围

本文描述在线推理 / APP 任务（`infer_serving`）侧 **领域事件持久化** 与 **主状态异步通知** 的方案：

- **阶段 B**：仅新增事件表与写入逻辑，支持对账与操作审计（拉取或内部查询），**不**发 MQ。
- **阶段 A**：在阶段 B 基础上增加 **Transactional Outbox**，**仅**将 **状态类（STATE）** 事件投递至 RabbitMQ；**操作类（ACTION）** 永不投递。

本文与实现细节以 `internal/platformcenter/servingmanager` 为落点；出站 MQ 与现有 **JM → JobEvent** 入站链路解耦。

**数据库**：平台持久化使用 **PostgreSQL**；下列类型、分区与锁语义均以 PG 为准（非 MySQL）。

---

## 2. 背景与问题

### 2.1 现状

- **入站**：JobManager 通过 MQ 下发 `JobEvent`，ServingManager 经 FSM 收敛后调用 `PostProcessTaskStateChange` 更新 `infer_serving` 等表。
- **缺口**：无 **出站**「`infer_serving` 权威状态已落库」的广播；且 **Deploying / Scaling** 等由 API 事务直接写库，仅依赖 JM 事件会让其他模块 **漏阶段或滞后**。
- **APP 任务**：不写入 `inference_service` 影子行，下游更依赖 **`infer_serving` 主状态** 作为单一真相来源。

### 2.2 目标

| 目标 | 说明 |
|------|------|
| 对账 | 按单调 `id` 游标拉取事件，补全下游投影。 |
| 审计 | 记录关键操作动作（创建、编辑、启动/停止请求等），payload 宜摘要化。 |
| 异步通知（阶段 A） | **主状态**（`state` / `ongoing_status` / `job_id` 等）变化经 Outbox 发 MQ；可选 **实例健康**（`infer_serving_instances.health_status`）在配置开启且满足条件时同样记 STATE 并发 MQ（见 **§4.3**）。**操作动作不推 MQ**。 |

---

## 3. 总体架构

```mermaid
flowchart TB
  subgraph tx [业务事务]
    T[infer_serving 等更新]
    E[infer_serving_event INSERT]
    T --> E
  end
  subgraph phaseB [阶段 B]
    DB[(PostgreSQL)]
    Pull[按 id 游标拉取 / 对账]
    tx --> DB
    DB --> Pull
  end
  subgraph phaseA [阶段 A]
    Relay[Outbox 中继]
    MQ[RabbitMQ 新 RoutingKey]
    DB --> Relay
    Relay --> MQ
    Sub[订阅方]
    MQ --> Sub
  end
```

- **统一表** 使用 `event_category` 区分 **STATE** 与 **ACTION**。
- **Outbox 扫描条件**：`event_category = STATE AND published_at IS NULL`。
- **ACTION** 行 `published_at` 恒为 `NULL`，且 **不得** 被中继扫描（SQL 必须带 category 过滤）。

---

## 4. 事件分类与语义

### 4.1 STATE（状态类）

- **含义**：事务提交后，`infer_serving` 的 **权威状态视图**（至少包含 `state`、`ongoing_status`；可与 `job_id` 联动变更合并为一行）。
- **触发**：凡事务内 **`state` 或 `ongoing_status`** 相对读锁前快照发生变化，或业务规定的 **job_id 与状态联动** 变更。
- **不单独记 STATE**：仅改 `desired_replicas` / `resources` 等元数据且 **未** 改 `state`/`ongoing_status` 时（扩缩容路径若进入 `Scaling` 则应记 STATE）。
- **实例健康**：`infer_serving_instances.health_status` 的 Outbox/MQ 语义见 **§4.3**（`HEALTH_CHANGED`），与主表 `state`/`ongoing_status` 迁移条件 **独立**。

**主要写入来源（实现时需代码审计补全）**：

- `PostProcessTaskStateChange`（JM / recover）。
- `updateTaskStateToDeploying`、`updateTaskStateInTx`、`UpdateTaskStateToScaling` 及回滚路径。
- `StopServingTask`、部署失败回滚、`UpdateServingTask` 等所有更新 `state`/`ongoing_status` 的路径。

### 4.2 ACTION（操作类）

- **含义**：用户或系统 **已接受** 的操作事实（如创建、更新配置、发起启动/停止/扩缩容/发布等），用于审计与排障。
- **payload**：摘要（变更字段名列表、缩略参数等），避免整镜像与敏感数据失控。
- **MQ**：**不投递**。

### 4.3 STATE：实例健康变化（`HEALTH_CHANGED`，可选）

在 **`infer_serving.state = Deployed`（已部署）** 的前提下，当 **`infer_serving_instances.health_status` 与事务内读到的旧值不同** 时，可追加一行 **STATE**，`event_type = HEALTH_CHANGED`（仍为 `event_category = STATE`，走同一 Outbox）。

- **主表快照**：行的 `state` / `ongoing_status` / `job_id` / `epoch` 与当前 `infer_serving` 一致；`prev_state` / `prev_ongoing_status` 与当前相同（表示主状态未迁移），**语义以健康字段为准**。
- **payload（JSONB）**：仅存小摘要，如 `health_status`（当前健康枚举），供对账与 Outbox 序列化 MQ；**不在 MQ 中带大 JSON**。上一健康值可通过对账游标上一条记录或下游自行缓存推断，事件内不携带 `prev_health`。
- **Protobuf**（`InferServingStateEvent`）：可选字段 `health_status`（由 Outbox 从 `payload` 填入）。
- **写入来源（与实例更新同一事务）**：Prometheus/HealthPoller 路径（`source = health_poller`）、JM `readyReplicas` 回调（`source = mq_handler`）、`PostProcess` 内 APP 副本就绪推导健康（`source = mq_handler`）。
- **配置**：`infercenter.servingEvent.outbox.publishHealthStatusChanges`（**`*bool`**）：**未配置时默认为开启**；显式 `false` 则不再插入 `HEALTH_CHANGED` 行。
- **与 `STATE_CHANGED` 共存**：同一事务内可能先记主状态再记健康，或仅健康变；消费者按 `event_id` 幂等即可。
- **Outbox 特例**：`ongoing_status = Sending` 时普通 `STATE_CHANGED` 可不投 MQ（内部阶段）；**`HEALTH_CHANGED` 不受此限**，仍可按白名单投递（便于联调与运行态感知）。

---

## 5. 表结构设计

**表名建议**：`infer_serving_event`

以下为 **PostgreSQL** 类型建议（与 `infer_serving` 主表 UUID/时间类型风格对齐；若主表用 `uuid` + `timestamptz`，此处应一致）。

| 列名 | PostgreSQL 类型 | 说明 |
|------|------------------|------|
| `id` | `BIGSERIAL` 或 `BIGINT GENERATED ALWAYS AS IDENTITY` | 全局单调，对账与 MQ `event_id` |
| `task_id` | `UUID`（或与 `infer_serving.id` 一致） | 任务 ID |
| `occurred_at` | `TIMESTAMPTZ(3)`（或 `TIMESTAMP(3)`，全库统一即可） | 事件发生时间 |
| `event_category` | `SMALLINT` 或 `CREATE TYPE ... AS ENUM` | **STATE** / **ACTION** |
| `event_type` | `VARCHAR(64)` 或 `SMALLINT` | 如 `STATE_CHANGED`、`HEALTH_CHANGED`、`TASK_CREATED`、`START_REQUESTED` 等 |
| `state` | `SMALLINT NULL` | STATE 行：变更后 `state` |
| `ongoing_status` | `SMALLINT NULL` | STATE 行：变更后 `ongoing_status` |
| `job_id` | `UUID NULL` | STATE 行：变更后 job_id |
| `epoch` | `BIGINT NULL` | 可选，与消费者乐观对齐 |
| `prev_state` / `prev_ongoing_status` | `SMALLINT NULL` | 可选，便于展示迁移 |
| `actor_type` / `actor_id` | `VARCHAR(32)` / `BIGINT NULL` 等 | user / system / job_event / recover |
| `source` | `VARCHAR(32)` | api / mq_handler / recover / housekeeping |
| `correlation_id` | `VARCHAR(64)` | trace / request |
| `payload` | `JSONB NULL` | ACTION 摘要为主；`HEALTH_CHANGED` 等 STATE 行可存健康小摘要；其余 STATE 可空；可按需 GIN 索引 |
| `published_at` | `TIMESTAMPTZ(3) NULL` | **仅 STATE**：Outbox 投递成功后写入；**ACTION 恒 NULL** |

**索引建议**：

- `PRIMARY KEY (id)`
- `(task_id, id)`：单任务时间线
- `(event_category, published_at, id)`：Outbox 扫描（`WHERE event_category = ? AND published_at IS NULL`）
- `(occurred_at)`：统一 TTL 清理

可选：冗余 `organization_id` + `(organization_id, occurred_at)` 便于按租户审计查询。

**DDL 提示**：迁移可用 `golang-migrate` / Atlas 等与现有 `infer_serving` 同库执行；分区表见 §8.3。

---

## 6. 阶段 B：实现要点

1. DDL 迁移 + Go 枚举常量。
2. `EventRepo.Append(tx, row)` 统一插入，禁止业务层散落 SQL。
3. 所有 STATE / ACTION 写入点与业务 **同一事务**（含 **§4.3** `HEALTH_CHANGED` 与实例健康更新）。
4. 文档化下游 **按 `id` 游标** 拉取协议（见 **§11.1**）。
5. **清理任务**（见第 8 节）可与阶段 B 同步上线，避免表失控增长。

---

## 7. 阶段 A：Outbox 与 MQ

### 7.1 中继行为

- 查询：`event_category = STATE AND published_at IS NULL`，按 `id` 升序批量（如 100～500）。
- 成功 Publish 后：`UPDATE ... SET published_at = clock_timestamp() WHERE id = ? AND published_at IS NULL`（或与库统一的 `NOW()`）。
- 失败：不更新 `published_at`，下次重试；配合监控与告警。
- 多实例：使用 `SELECT ... FOR UPDATE SKIP LOCKED`（**PostgreSQL 支持**）或等价分片 lease，避免重复投递。
- **投递语义**：至少一次；消费者 **必须** 按 `event_id`（即表 `id`）幂等。

### 7.2 与现有 MQ 约定

- **Exchange**：`platform.topic`（`DefaultTopicExchangeName`）。
- **RoutingKey**：按 `infer_serving.task_type` 分支（与实现 `inferServingStateRoutingKeyForTaskType` 一致），例如内部 APP **200** → `ServingManager.StateEvent.Data`，**210** → `ServingManager.StateEvent.Workspace`，**301** → `ServingManager.StateEvent.Agent`；**其余** → `ServingManager.InferServingState`（`RoutingKeyServingManagerInferServingState`，`internal/common/mq/mq_constant.go`）。
- **投递白名单**：`infercenter.servingEvent.outbox.stateMQTaskTypes`（`ServingTaskType` 数值列表）。**仅**列表内的 `task_type` 会 **Publish**；不在列表内的 STATE 行（含 `HEALTH_CHANGED`）Outbox 会 **MarkPublished 跳过 MQ**（事件表仍可落库供对账）。样例默认可为 **仅 200、210**；环境可按需追加（如 301、300 等）。
- **不与** `JobManager.Infer` 混用语义。

### 7.3 消息体（Protobuf）

- 消息类型：`aipilot.v2.platformcenter.serving.InferServingStateEvent`（`task_message.proto`）。
- Header：`x-message-type` = `InferServingStateEvent`（`MessageTypeInferServingStateEvent`）。
- 不在 MQ 中携带大 JSON；ACTION 永不发出。`HEALTH_CHANGED` 仅带可选 `health_status`（整型），字段明细、幂等与运维绑定见 **§11**。

### 7.4 LISTEN / NOTIFY 唤醒（推荐）

当 `infer_serving_event` 历史行数很大时，仅靠缩短 **定时轮询** 会带来不必要的索引扫描与负载；推荐：

- 库内 **AFTER INSERT** 触发器：对 `event_category = STATE` 且 `published_at IS NULL` 的新行执行 `pg_notify('infer_serving_event_outbox', '')`（见 `deploy/platform/schema/infer.sql`）。
- **InferCenter leader** 使用独立连接 `LISTEN infer_serving_event_outbox`，收到通知后（及最长等待超时后）执行与轮询相同的 Outbox flush；**仅 leader** 执行，与 §7.1 多实例约束一致。
- 配置：`infercenter.servingEvent.outbox.listenNotify`、`notifyChannel`（须与触发器通道名一致，默认 `infer_serving_event_outbox`）。**定时轮询保留为兜底**（漏通知、连接闪断、未部署触发器的环境），间隔可放宽（如 30s～数分钟）。
- 轮询与 NOTIFY 两条路径对同一批 Outbox flush **串行化**（互斥），避免重复 Publish。

---

## 8. 数据清理与保留策略

### 8.1 统一保留期

- **STATE 与 ACTION 强制同一保留天数**，单一配置项，例如：`infer_serving_event_retention_days`。
- 超期行按 `occurred_at` 与截止时间比较，**分批 DELETE**（配置 `purge_batch_size`），禁止单次无界大删除。

### 8.2 STATE 未投递保护

- **STATE** 且 `published_at IS NULL` 表示 **尚未成功投递**。
- 清理时必须避免 **静默删除未投递 STATE** 导致下游永远收不到通知。推荐策略示例：

  - **ACTION**：`occurred_at < cutoff` 即可删除（无 MQ 语义）。
  - **STATE**：仅当 `published_at IS NOT NULL` 且 `occurred_at < cutoff`，或 `published_at IS NULL` 且 `occurred_at` 早于 **保留期 + 投递滞后宽限期** 并已有告警/人工处置（毒行策略）。

  实现上可分为两条 DELETE 或单条带 `(category, published_at, occurred_at)` 组合条件，以可读性为准。

### 8.3 分区与归档（可选）

- 数据量极大时：使用 **PostgreSQL 声明式分区**（`PARTITION BY RANGE (occurred_at)`，例如按月子表）；清理可对 **过期子分区** `DETACH PARTITION` 后 `DROP TABLE` / 归档，降低大表 `DELETE` 成本。需与 §8.2 毒行策略协调（确保分区内无不应删除的未投递 STATE，或分区边界晚于 poison 窗口）。
- 合规要求长期留存：删除前归档至对象存储或 `infer_serving_event_archive`。

### 8.4 下游义务

- 订阅方 / 对账方须在 **平台统一保留期内** 完成消费或自行持久化；平台不承诺 TTL 之外的在线可查。

### 8.5 监控

- 表行数、最老 `occurred_at`、`event_category=STATE AND published_at IS NULL` 积压量、清理任务成败。

---

## 9. 风险与缓解

| 风险 | 缓解 |
|------|------|
| 漏插事件 | 集中 `Append`、维护写入路径清单、集成测试 |
| Outbox 堆积 | 中继扩容、批量大小、告警 |
| 清理误删未投递 STATE | §8.2 谓词 + 监控 |
| 敏感信息 | ACTION payload 摘要化；MQ 不含全量配置 |

---

## 10. 落地顺序建议

**阶段 B**

1. 建表 + Repo + 枚举。
2. `PostProcessTaskStateChange` 等 STATE 路径插入。
3. Create/Update/Publish/Start/Stop/Scale 等 ACTION 路径插入。
4. 对账/查询文档 + **清理任务**（§8）。

**阶段 A**

5. Proto + RoutingKey + Publish 封装。
6. Outbox 中继 + `published_at` 更新。
7. 订阅方联调 + 幂等存储 + 监控告警。
8. （扩展）`HEALTH_CHANGED` 写入与 `InferServingStateEvent` 健康字段；`stateMQTaskTypes` 与 `publishHealthStatusChanges`（见 **§4.3**、**§7.2**）。

---

## 11. 对账拉取与 MQ 消费约定

### 11.1 表内对账（阶段 B）

- **表名**：`infer_serving_event`
- **游标**：单调自增主键 `id`。
- **拉取示例**：

```sql
SELECT * FROM infer_serving_event
WHERE id > $last_id
ORDER BY id ASC
LIMIT $page_size;
```

- **分类**：`event_category = 1`（STATE）表示状态快照；`2`（ACTION）表示操作审计，**不**经 Outbox 发 MQ。
- **下游义务**：在平台配置的 **统一保留期**（`infercenter.servingEvent.purge.retentionDays`）内完成拉取或自行落库。

### 11.2 RabbitMQ 出站（阶段 A）

- **Exchange**：`platform.topic`。
- **RoutingKey**：依 `task_type` 选择（见 **§7.2**），常见如 `ServingManager.InferServingState` 或 `ServingManager.StateEvent.*`。
- **Header**：`x-message-type` = `InferServingStateEvent`（`MessageTypeInferServingStateEvent`）。
- **Body**：protobuf `InferServingStateEvent`（`task_message.proto`）。
- **是否 Publish**：仍受 `infercenter.servingEvent.outbox.stateMQTaskTypes` 约束（见 **§7.2**）。

**消息字段说明**

| 字段 | 说明 |
|------|------|
| `event_id` | 等于表 `infer_serving_event.id`，**幂等键** |
| `task_id` | 任务 UUID |
| `occurred_at` | 事件发生时间 |
| `state` / `ongoing_status` | 变更后的主状态与子状态 |
| `job_id` | 可选 |
| `epoch` | 可选 |
| `prev_state` / `prev_ongoing_status` | 可选 |
| `health_status` | 可选；`HEALTH_CHANGED` 等行由表 `payload` 映射 |
| `source` | 如 `mq_handler`、`api`、`recover`、`health_poller` |

**事件类型提示**：`STATE_CHANGED` 表示主状态快照迁移；`HEALTH_CHANGED` 表示已部署态下实例健康枚举变化，可与主状态字段同帧携带（主状态列与当前库一致）。

**幂等与顺序**

- **幂等**：消费者应以 `event_id` 去重；投递为 **至少一次**，可能重复。
- **顺序**：同一 `task_id` 下 `event_id` 递增；跨任务无序。若业务需要强顺序，请按 `task_id` 分区单线程处理。

### 11.3 运维绑定

- 需在 RabbitMQ 上将 **所用 RoutingKey**（含 `ServingManager.InferServingState` 及内部 APP 的 `StateEvent.*` 等，见 **§7.2**）绑定到订阅队列（由部署侧完成）。

---

## 12. 修订记录

| 日期 | 说明 |
|------|------|
| 2026-04-09 | 初稿：B→A、category 区分 STATE/ACTION、ACTION 不推 MQ、统一保留期与清理策略 |
| 2026-04-09 | 库类型明确为 **PostgreSQL**（类型、分区、`SKIP LOCKED`、时间列） |
| 2026-04-09 | 实现：迁移、`InferServingEventRepo`、usecase 挂钩、Outbox/Purge daemon、配置 `infercenter.servingEvent` |
| 2026-04-09 | Outbox：`pg_notify` 触发器 + leader `LISTEN`；`listenNotify` / `notifyChannel`；轮询与 flush 互斥；仅 leader 投递 |
| 2026-04-09 | 合并：对账/MQ 消费约定并入本文，删除独立 consumer 文档 |
| 2026-04-24 | **HEALTH_CHANGED**：`Deployed` 且 `health_status` 实际变化时记 STATE + 可选 MQ；`InferServingStateEvent` 仅可选 `health_status`（无 `prev_health_status`，proto 13 `reserved`）；`publishHealthStatusChanges` 默认开启；`stateMQTaskTypes` 白名单与按 `task_type` 选 RoutingKey；`Sending` 跳过规则不适用于 `HEALTH_CHANGED` |
