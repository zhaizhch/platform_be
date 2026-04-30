# 模型推荐与首推机制架构设计方案

## 1. 业务新需求 (New Business Requirements)
为了更好地在平台向用户推广优质模型资源，现需在现有推荐机制基础上引入**“首推模型 (Top-Recommended Models)”**功能。核心约束如下：

1. **推荐得分（非层级枚举）**：以 **`recommend_score`（推荐得分）** 表达推荐程度。
    *   **所有模型初始得分为 `0`**，表示未进入推荐池。
    *   **设为推荐时写入非 `0` 的整型得分**；得分越高，排序越靠前（见下文「展示位次」）。
    *   **首推（topK，数量可配置）**：在「模型 + 推荐值非 0」的集合内，按得分**降序**取前 **`top_recommend_model_limit`** 条（默认 K=3）。位次完全由得分顺序决定，**不设独立 position 字段**。
    *   **一般推荐（topN，可配置）**：同一集合内按得分降序取前 **`recommend_model_limit`** 条（默认 30）；约定 **`recommend_model_limit` ≥ `top_recommend_model_limit`**，从而 **首推集合 ⊆ 一般推荐集合 ⊆ 全量非 0 列表**。
    *   **首推 / 一般推荐的截取上限**由下文 **§4.2 与现有代码一致的配置** 提供默认值与加载方式。

2. **鉴权与管控**：针对模型的推广设置（设置/调整得分）操作均仅限**系统平台管理员**使用。

3. **视觉展示内容**：首页首推卡片**不展示版本历史**，而是展示运营侧配置的**推荐理由**、以及模型自身的**描述信息**（配合推广背景图片形成完整卡面）。

4. **开箱即用保障**：系统 OOB 默认自带 K 个内置首推模型（默认 K=3，对应得分与推荐表记录），以便系统启动时首页即可拥有良好的视觉形态。

---

## 2. 当前现状与痛点分析 (Current Status & Pain Points)
当前系统已落地的旧有推荐逻辑无法直接承接上述新需求，具体卡点包括：

1. **现有交互过于单一 (UI卡点)**：旧版仅支持「推荐 / 取消推荐」式 Toggle，难以表达**推荐强弱**与**排序意图**（需改为可配置得分或明确的分档输入，由服务端落为非 0 得分）。
2. **数据模型高度耦合 (DB卡点)**：若把宣传图、运营文案等全部堆在模型主表，会导致资产表臃肿；宜拆到**通用推荐附属表**。
3. **内容载体缺失导致的展示缺陷 (UX卡点)**：首推卡片应展示**推荐理由**与模型**描述**；不依赖版本发布历史作为卖点，在 OOB 未下载等场景下易为空，破坏体验。

---

## 3. 数据库设计 (Database Schema)

贯彻「**主表轻量得分 + 通用推荐附属表承载运营扩展**」：`models` 上保留可筛选的 `recommend_score`；**图文、操作者、时间戳等**落在通用推荐表，并支持未来扩展到智能体、数据集等类型。

### 改动 1：核心 `models` 表（轻量得分）

*   剔除旧的布尔字段 `is_recommended` 字段。
*   新增或统一为 **`recommend_score` (INT)**：
    *   **`0`**：未推荐（默认）。
    *   **非 `0`**：已推荐；数值大小表示推荐程度，用于排序与截取 TopN。**不设 `position` 列**；列表中的「第几名」= 按得分排序后的序号。

> **单一事实来源**：推荐得分仅存于 `models.recommend_score`，`recommendations` 不存 `recommend_score`，避免双写一致性问题。

### 改动 2：通用推荐表 `recommendations`

该表仅承载**推荐附属信息**。本期仅覆盖 **model**类型；其它资产类型（如 `agent`、`dataset`）**暂不纳入推荐体系**，只保证可扩展性。

| 字段名称 (Column) | 类型 (Type) | 约束及业务含义 |
| :--- | :--- | :--- |
| `id` | UUID | 主键。 |
| `recommend_type` | VARCHAR / TINYINT | **推荐对象类型**：如 `model`、`agent`、`dataset` 等（枚举可配置扩展）。 |
| `entity_id` | UUID | 业务实体 ID；与 `recommend_type` 联合唯一（同一实体一条推荐运营记录）。 |
| `slogan` | VARCHAR(60) | **推荐理由 / 宣传标语**。**选填**，最长 **60 字符**。 |
| `image_id` | UUID | 展示配图资源 ID（由前端图库/素材中心管理）。 |
| `operator` | BIGINT | 操作管理员 ID（类型参考 `models.creator_id` / `models.owner_id`）。 |
| `recommended_at` | TIMESTAMP WITH TIME ZONE | 进入推荐池/变更推荐配置的时间（类型参考 `models.updated_at`）；用于同分时排序兜底。 |

**明确不包含**：`position` 字段，也**不存储** `recommend_score`。排序一律以 **`models.recommend_score`** 为准；其他资产未来若纳入推荐体系，也应在其各自基础表维护 score：

- 主排序：`ORDER BY models.recommend_score DESC`
- **同分**：`ORDER BY recommended_at DESC`（更晚变更的更靠前）

---

## 4. API 接口规范策略

**推荐列表采用单接口 `ListRecommendedModels`**，通过 `mode` 覆盖三类语义；并且**不在 `ListModels` 上增加推荐分支**，避免与普通列表的权限、排序、分页契约纠缠。

### 4.0 单接口：`ListRecommendedModels(mode=...)`

单接口支持三种模式（均以 `recommend_type=model` 为例，其它类型可平行扩展）：

| mode | 语义 | 说明 |
| :--- | :--- | :--- |
| `top` | **首推列表（首页卡）** | `models.recommend_score != 0`；默认 `ORDER BY models.recommend_score DESC, recommended_at DESC`；返回条数由后端配置 **`top_recommend_model_limit`** 决定（默认 3，可热更新）。**LEFT JOIN `recommendations`** 返回运营附属字段（`slogan`、`image_id`、`recommended_at`、`operator` 等）；未命中运营记录时这些字段可为空。 |
| `general` | **一般推荐列表（广场等）** | `models.recommend_score != 0`；默认 `ORDER BY models.recommend_score DESC`；返回条数由后端配置 **`recommend_model_limit`** 决定（默认 30，可热更新）。**不做 JOIN `recommendations`**（不返回 `slogan/image_id/recommended_at/operator` 等运营字段）。 |
| `all` | **全量可推荐模型列表（运营）** | **仅平台管理员**；列出**所有平台共享模型**（即使 `models.recommend_score = 0`），用于统一承载“查看全部可推荐模型 + 一键推荐/取消推荐”。默认排序建议：`ORDER BY models.recommend_score DESC, recommended_at DESC`（推荐模型优先，同分按最近变更靠前）；支持分页；**LEFT JOIN `recommendations`** 返回运营附属字段（未推荐时运营字段可为空）。 |

> 说明：`mode` 由前端/调用方传入，但 `top/general` 的条数不由前端传 N，而是由后端配置（支持热更新）统一控盘，避免多端不一致与滥用风险。

### 4.1 `ListModels` 与推荐列表的职责边界

*   **`ListModels`**（及现有 `include_revisions` 等）：**仅**承担通用模型资源列表；**不**承担「按推荐得分排序的推荐池列表」，也**不**在请求中扩展推荐相关开关来拼出推荐运营列表。
*   **推荐相关只读列表**：统一走 **`ListRecommendedModels(mode=...)`**；鉴权、默认排序、是否 JOIN 在该接口内封闭实现。
*   **`include_revisions` 的启示**：与版本列表类似——**重载荷、专用语义**走专用或显式开关；推荐列表因 **权限与排序语义与主列表不同**，采用**独立接口**而非再向 `ListModels` 叠加分支。

### 4.1.1 角标查询（普通列表展示是否 top/general）

为满足普通用户在 `ListModels` 场景下展示“是否推荐（top/general）”角标，但又不让 `ListModels` 变复杂/默认带出推荐排序，新增轻量接口：

*   **BatchGetModelRecommendFlags**  
    **输入**：资产类型 + 资产 ID 列表（本期仅支持 `type=model`）。  
    **输出**：每个资产的推荐角标信息（不返回 `recommend_score`）。

**请求示例（概念）**：

- `type`: `model`
- `ids`: `[uuid, uuid, ...]`（建议上限 100）

**响应字段（概念）**：

- `type`: `model`
- `items`: `[{id, is_top, is_general}]`

**判定规则（服务端）**：

- `is_general`: 该 `id` 是否落在 `ListRecommendedModels(mode=general)` 的 TopN 集合内。
- `is_top`: 该 `id` 是否落在 `ListRecommendedModels(mode=top)` 的 TopK 集合内（`is_top=true` 时必然 `is_general=true`）。

**校验与权限（尽量简单）**：

- `type` 必须为 `model`；`ids` 为空直接返回空列表；超出上限返回 `400 Bad Request`。
- 普通用户可调用；仅返回角标布尔值，不泄露 `recommend_score`、不暴露运营字段。

*   **PUT 设置推荐 (`/api/v1/models/{model_id}/recommend`)**  
    Payload 携带 **`recommend_score`（非 0 整数）** 及推荐表字段（如 `slogan`、`image_id`）。其中 `slogan` **选填**，最长 **60 字符**。将得分写回 `models.recommend_score`，并 **UPSERT** `recommendations` 中 `recommend_type=model` 且 `entity_id=model_id` 的行。  
    **取消推荐**：`recommend_score = 0`，并删除或清空对应推荐表记录（与「无行即未推荐」策略一致）。

### 4.2 可配置 topK / topN（首推条数、一般推荐条数）：与现有代码一致的设置逻辑

当前仓库中，与 **modelrepo** 相关的全局配置已挂在 **`config.Configuration.ModelRepo`**（类型为 `ModelRepoFailoverCfg`，见 `internal/common/config/api.go`），并由 **`configs/modelrepo/modelrepo.yaml`** 顶层键 **`modelrepo:`** 注入（与 `internal/common/config/configuration.go` 的 viper `mapstructure` 合并、`CONFIG_` 环境变量覆盖、`WatchConfig` 热更新路径一致）。

**落地约定（实现侧）**：

1. 在 **`ModelRepoFailoverCfg`** 上新增两个整型字段（命名示例，与 YAML snake_case 对齐）：
    *   `TopRecommendModelLimit int` → `mapstructure:"top_recommend_model_limit"`：**首推截取条数**（默认 **3**，对应口语 **topK**）。
    *   `RecommendModelLimit int` → `mapstructure:"recommend_model_limit"`：**一般推荐截取条数**（默认 **30**，对应口语 **topN**）。
2. 在 **`configs/modelrepo/modelrepo.yaml`** 的 `modelrepo:` 下增加对应键；未配置或 `<=0` 时，在业务代码中回退到默认值（与现有 failover 各时长「未配置则回退默认」写法一致，参考 `internal/platformcenter/modelrepo/constants/failover.go` 模式）。
3. 业务读取：**`config.GetConfig().ModelRepo`**（与 `internal/platformcenter/imagemanager/service/service.go` 等模块读取配置方式一致），不得在业务里硬编码 `3` / `30` 散落多处。

**YAML 示例（片段）**：

```yaml
modelrepo:
  # ... 既有 failover 字段 ...
  top_recommend_model_limit: 3  # 首推截取条数，口语 topK
  recommend_model_limit: 30     # 一般推荐截取条数，口语 topN
```

---

## 5. 核心业务逻辑与防护 (Guardrails Hook)

*   **得分与排序**：首推与一般推荐的「位次」完全由 **`models.recommend_score`** 排序导出；**同分允许平分**，以 `recommended_at DESC` 作为稳定次序（更晚推荐/变更的更靠前）。
*   **topK / topN 边界**：接口层截取使用 **`top_recommend_model_limit`**、**`recommend_model_limit`**（见 §4.2）；写入层可选是否限制「全局最多 N 个模型同时 `recommend_score != 0`」以防运营堆积（与产品确认后落地）。
*   **首推下限约束（可选，默认开启）**：为避免首页“天窗”，平台可配置或固定要求：**首推至少保留 1 个模型**（即 `ListRecommendedModels(mode=top)` 结果集大小 \(\ge 1\)）。
    *   **清零推荐得分（取消推荐）时校验**：当请求把某模型的 `models.recommend_score` 置 `0` 时，需先判断该操作是否会导致首推集合为空（即当前 TopK 中的最后 1 个被清零）。若违反，拒绝请求并返回明确错误（建议 `409 Conflict`），前端提示“至少需保留 1 个首推模型”。
    *   **删除模型 / 删除版本前校验**：当请求删除模型或删除其关键版本会导致模型不可用/下线，且该模型当前处于首推集合、并且删除后会导致首推集合为空，则拒绝该删除请求（建议 `409 Conflict`），提示“请先取消首推或提拔其他模型填补空缺后再删除”。
    > 说明：此约束会同时影响 **推荐设置接口（清零得分）** 与 **删除类接口**，需要在服务端统一实现，避免绕过。

---

## 6. 前端与交互行为变更同步说明 (UI/UX Sync)

### 6.1 模型列表 (Model List)

*   **展示**：广场/权限内 **`ListModels`** 仅依赖布尔或轻量标识即可（若保留 `recommended` 兼容字段，可与 `recommend_score != 0` 同步）；**不得依赖 `ListModels` 拉取推荐运营数据或得分**。
*   **推荐运营页 / 首推区 / 一般推荐区**：统一调用 **`ListRecommendedModels`**，通过 `mode=all/top/general` 区分；配置 **`top_recommend_model_limit` / `recommend_model_limit`** 决定 `top/general` 的返回条数与文案（如「当前配置下得分最高的 K 个为首推区」）。

### 6.2 推荐设置流程 (Set Recommendation)

*   管理端若需展示当前推荐池，**列表数据来自 `ListRecommendedModels(mode=all)`**，而非 `ListModels`。
*   入口仍为 **「推荐设置」**。
*   表单支持：**取消推荐（得分置 0）** 或 **设置非 0 得分**；推荐素材中 `slogan` **选填**（最长 **60 字符**），并选择 `image_id` 等（写入 `recommendations`）。
*   **不再提供**「手动填 position」；顺序完全由得分决定。

### 6.3 取消推荐

*   将得分调为 `0` 并同步推荐表。
    *   若命中 **首推下限约束**（清零会导致 TopK 为空），后端拒绝并返回 `409 Conflict`；前端展示“至少需保留 1 个首推模型”。
    *   若触达其它配额/业务约束，展示后端返回的错误信息。

### 6.4 模型删除

*   删除模型（或删除关键版本导致模型不可用）前，若命中 **首推下限约束**（删除会导致 TopK 为空），后端拒绝并返回 `409 Conflict`；前端提示“请先取消首推或补齐首推名额后再删除”。
*   否则按常规模型删除策略处理，并级联清理 `recommendations` 行。

---

*(附带：前端静态字典映射法对照示例以供落地参读)*
```javascript
// 前端内置图集词典库：
const RECOMMEND_IMAGE_DICT = {
    'sys_bg_01': require('@/assets/images/banner/tech_blue.webp'),
    'sys_bg_02': require('@/assets/images/banner/cosmos.webp'),
};
```
