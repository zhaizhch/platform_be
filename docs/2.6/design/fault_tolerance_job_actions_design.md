# 自动容错（Job 维度动作明细）详细设计

## 背景

自动容错模块当前以 `node_fault_records` 记录节点级故障事件与处理状态，并在处理期间将受影响 Pod 清单以 JSON 形式写入 `affected_targets`。

随着运维/审计诉求提升，需要支持从 **job 维度**回答如下问题：

- 某个 `job_id` 曾经因自动容错被“重启/驱逐”过几次？
- 这些动作发生在哪些节点上？
- 发生故障时具体驱逐了哪些 Pod？成功/失败各多少？失败原因是什么？

为保证可审计与可扩展性，本设计引入“动作明细事实表”，并提供 job 维度查询接口供前端展示与筛选。

## 目标与口径

### 统计口径（必须统一）

- **重启次数 / 容错次数**：以平台自动容错流程中对该 job 关联 Pod 发起的 **`ForceDeletePod` 成功次数**计数（`fault_tolerance_actions` 中 `status=COMPLETED` 且 `error_msg` 为空的行数）。
- **job 标识**：以平台 **JobID（Pod label `types.JobIDLabel`）**作为聚合主键，跨 namespace / workload_type 归并。
- **故障节点**：动作明细表中 `node_name` 去重得到。

> 说明：该口径不等价于 K8s `containerStatuses[].restartCount`，也不等价于 Kubeflow/Job 控制器重试次数；它反映的是平台容错引擎执行的驱逐动作次数，便于审计与排障。

## 数据模型设计

### 现有表：`node_fault_records`

用途：节点级告警事件与处理状态流水。

关键字段：`node_name`、`fault_type`、`fault_level`、`alert_timestamp`、`status`、`affected_targets`、`error_msg`、`created_at/updated_at`。

### 新增表：`fault_tolerance_actions`

用途：记录一次容错处理过程中对单个 Pod 的强删尝试，作为 job 维度可统计、可审计事实表。

#### 字段（核心）

- `id`：UUID PK
- `record_id`：关联 `node_fault_records.id`
- `job_id`：平台 JobID（来自 Pod label `types.JobIDLabel`）
- `workload_type`：来自 Pod label `types.JobTypeLabel`
- `node_name`：动作发生节点（当前写入 `record.node_name`）
- `pod_name`：被操作的 Pod 名称（集群内假定 Pod 名唯一；强删时 namespace 来自 JobManager 列表返回值，不落库）
- `status` / `error_msg`：两态语义见上文（`COMPLETED` 时 `error_msg` 空为成功，非空为失败）
- `created_at` / `updated_at` / `deleted_at`

#### 索引建议

- `(job_id, created_at DESC)`：job 明细列表主索引（默认按时间倒序）
- `(job_id, node_name)`：按节点聚合/筛选
- `(record_id)`：按节点故障记录回溯动作
- `(pod_name, created_at DESC)`：排障追踪某个 Pod 的动作历史

对应 SQL：

- `deploy/platform/schema/fault_tolerance_actions.sql`
- `deploy/platform/migration/.../06_fault_tolerance_actions.sql`

## 写入流程（后端实现）

落点：`internal/platformcenter/faulttolerance/manager/manager.go` 的 `ProcessFaultRecord`。

对 `ListFaultTolerancePodsOnNode` 返回的每个 Pod：

1. **插入动作行（`status=PROCESSING`）**
   - 写入 `job_id/workload_type/node_name/pod_name/record_id`
2. **执行 `ForceDeletePod`**
3. **更新动作状态**
   - 成功：`status=COMPLETED` 且 `error_msg` 置空
   - 失败：`status=COMPLETED` 且写入 `error_msg`（并保留现有 `node_fault_records` 重试提示逻辑）

> 注意：动作明细写入不应阻断主容错流程（写入失败在当前实现中允许忽略），以免因审计链路问题影响容错本身。

## 接口设计（前端交互）

### 1) Job 动作明细列表（支持筛选）

- **RPC**：`ListJobFaultToleranceActions`
- **REST**：`GET /api/v2/faulttolerance/jobs/{job_id}/actions`

#### 请求参数（可筛选字段）

- `job_id`（path / 必填）
- `paging.page`（默认 1）
- `paging.page_size`（默认 20；建议前端提供 10/20/50）
- `node_name`（可选，精确匹配）
- `status`（可选，多选；`PROCESSING|COMPLETED`）
- `alert_timestamp_start` / `alert_timestamp_end`（可选，纳秒 Unix 时间戳，对应关联 `node_fault_records.alert_timestamp` 闭区间；0 表示该端不限）

#### 返回字段（表格建议列）

`actions[]` 每条包含：

- `created_at`（建议第一列）
- `status`（标签：PROCESSING / COMPLETED）
- `node_name`
- `pod_name`（与 `node_name` 等并列展示）
- `workload_type`
- `error_msg`（`COMPLETED` 且失败时展示/折叠；成功时为空）
- `record_id`（可复制，用于回溯到节点故障记录）

并返回 `paging.total` 支持分页。

#### 前端交互建议

- **筛选区**：node_name 输入框、status 多选、时间区间选择器
- **行为**：筛选条件变更时重置 page=1；支持“重置筛选”
- **空态**：提示“当前 job 暂无容错动作记录”
- **刷新**：默认手动刷新；可选对 `PROCESSING` 状态提供 15s 轮询

## 错误处理

推荐前端处理：

- `400 InvalidArguments`：job_id 为空等参数错误（`ListNodeFaultRecords` 仍可能对 RFC3339 时间格式返回非法参数）
- `500`：内部错误（当前实现复用 faulttolerance 模块既有错误码），提示“系统错误，请稍后重试”

## 权限与审计

沿用 FaultToleranceService 现有鉴权方式（Header token + admin/ops 场景），前端调用需带管理员 token。

动作明细表天然具备审计属性：可按 `job_id` 或 `record_id` 回溯驱逐明细与失败原因。

## 性能与容量评估

- 单 job 在故障频繁情况下动作记录可能较多，必须分页拉取，避免全量返回。
- 依赖索引 `(job_id, created_at DESC)` 保证列表查询稳定。
- 建议在网关/前端限制 `page_size` 上限（例如 ≤200）。

## 可选增强（后续）

- 增加 `record_id -> actions` 反查接口，用于“节点故障记录详情页”展示对应驱逐明细。
- 动作明细增加 `request_json/response_json` 的前端展示（需明确展示诉求与脱敏策略）。
- 若未来需要聚合页，可单独设计 job stats 接口（避免在列表查询上做重聚合造成性能波动）。

