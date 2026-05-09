# 模型仓库 API 设计文档

## 概述

本文档描述了 AI 平台模型仓库（ModelRepo）的 Protobuf API 设计，包括数据结构、验证规则、业务逻辑和接口定义。模型仓库负责管理各种类型的 AI 模型及其版本，支持从外部平台导入、本地管理和版本控制等功能。 TODO：更新描述

## 文件结构

模型仓库的 Protobuf 定义分为三个文件：

- **types.proto**：包含所有枚举定义、核心消息定义、模型规格定义和可复用的信息结构体
- **messages.proto**：包含所有 API 请求和响应消息定义，导入 types.proto
- **service.proto**：包含 gRPC 服务定义和 HTTP 路由配置，导入 messages.proto

### 文件依赖关系
```
service.proto → messages.proto → types.proto
```

这种分层设计确保了：
- **types.proto** 作为基础层，定义所有基本类型和数据结构
- **messages.proto** 作为消息层，定义 API 的输入输出格式
- **service.proto** 作为服务层，定义 gRPC 接口和 HTTP 路由

## 核心概念

### 模型（Model）
- **定义**：AI 模型的基本单位，包含模型的元数据、配置信息和管理属性
- **生命周期**：创建 → 导入版本 → 可用 → 更新/维护 → 删除
- **版本管理**：每个模型可以包含多个版本（Revision），支持版本间的独立管理

### 模型版本（ModelRevision）
- **定义**：模型的具体实现版本，包含实际的模型文件和运行时配置
- **导入方式**：支持从外部下载、手动复制、另存为等多种方式
- **状态管理**：导入中 → 可用/不可用

### 版本源（ModelRevisionSource）
- **定义**：模型版本的来源信息，记录从外部平台获取模型的详细信息
- **支持平台**：HuggingFace、ModelScope 等主流模型平台
- **状态管理**：已创建 → 待处理 → 运行中 → 已完成/已取消/失败 → 正在删除
- **创建时机**：
  - `MANUAL_UPLOAD` 方式：在创建 revision 时同步创建 source
  - `DOWNLOAD` 和 `SAVE_AS` 方式：由 worker 在作业开始时创建 source

## 数据结构设计

### 枚举类型

#### 模型类型（ModelType）
```protobuf
enum ModelType {
  MODEL_TYPE_UNSPECIFIED = 0;
  LLM = 1;        // 大语言模型
  EMBEDDING = 2;  // 嵌入模型
  RERANK = 3;     // 重排序模型
  MLLM = 4;       // 多模态大语言模型
}
```

**说明**：
- API 层面当前支持上述 4 种模型类型
- 未来可通过扩展 proto 枚举来支持新的模型类型

#### 支持语言（Language）
```protobuf
enum Language {
  LANGUAGE_UNSPECIFIED = 0;
  EN = 1;      // 英文
  CN = 2;      // 中文
  CN_EN = 3;   // 中英文
  OTHERS = 4;  // 其他语言
}
```

#### 模型状态（ModelState）
```protobuf
enum ModelState {
  MODEL_STATE_UNSPECIFIED = 0;
  CREATED = 1;      // 已创建
  ALLOCATED = 2;    // 已分配（存储配额扣减后）
  IMPORTING = 3;    // 导入中
  IMPORTED = 7;     // 已导入（上传完成，介于导入中和可用之间）
  AVAILABLE = 4;    // 可用
  UNAVAILABLE = 5;  // 不可用
  DELETING = 6;     // 正在删除
}
```

**状态说明**：
- `CREATED`：模型已创建，但尚未分配存储配额
- `ALLOCATED`：模型已分配存储配额，但尚未开始导入
- `IMPORTING`：模型正在导入中，文件下载或复制进行中
- `IMPORTED`：模型已导入（上传完成），介于导入中和可用之间，通过工单创建模型时，管理员上传完成后通过完成接口设置此状态
- `AVAILABLE`：模型可用，可以正常使用
- `UNAVAILABLE`：模型不可用，可能存在错误或文件损坏
- `DELETING`：模型正在删除中，已标记删除但配额尚未释放

#### 来源网站（SourceWebsite）
```protobuf
enum SourceWebsite {
  SOURCE_WEBSITE_UNSPECIFIED = 0;
  HUGGINGFACE_MIRROR = 1;  // HuggingFace镜像平台
  MODELSCOPE = 2;   // ModelScope平台
}
```

#### 导入方法（ImportMethod）
```protobuf
enum ImportMethod {
  IMPORT_METHOD_UNSPECIFIED = 0;
  DOWNLOAD = 1;     // 从外部下载
  MANUAL_UPLOAD = 2;  // 手动复制
  SAVE_AS = 3;      // 另存为
}
```

**说明**：
- API 层面使用 proto 枚举值：`DOWNLOAD`, `MANUAL_UPLOAD`, `SAVE_AS`
- 数据库层面使用对应的字符串值：`DOWNLOAD`, `ManualUpload`, `SaveAs`

#### 版本状态（RevisionState）
```protobuf
enum RevisionState {
  REVISION_STATE_UNSPECIFIED = 0;
  REVISION_CREATED = 1;      // 已创建
  REVISION_ALLOCATED = 2;    // 已分配（存储配额扣减后）
  REVISION_IMPORTING = 3;    // 导入中
  REVISION_IMPORTED = 7;     // 已导入（上传完成，介于导入中和可用之间）
  REVISION_AVAILABLE = 4;    // 可用
  REVISION_UNAVAILABLE = 5;  // 不可用
  REVISION_DELETING = 6;     // 正在删除
}
```

**状态说明**：
- `REVISION_CREATED`：版本已创建，但尚未分配存储配额
- `REVISION_ALLOCATED`：版本已分配存储配额，但尚未开始导入
- `REVISION_IMPORTING`：版本正在导入中，文件下载或复制进行中
- `REVISION_IMPORTED`：版本已导入（上传完成），介于导入中和可用之间，通过工单创建模型时，管理员上传完成后通过完成接口设置此状态
- `REVISION_AVAILABLE`：版本可用，可以正常使用
- `REVISION_UNAVAILABLE`：版本不可用，可能存在错误或文件损坏
- `REVISION_DELETING`：版本正在删除中，已标记删除但配额尚未释放

#### 属主类型（Ownership）
```protobuf
enum Ownership {
  OWNERSHIP_UNSPECIFIED = 0;
  user = 1;         // 用户级别
  project = 2;      // 项目级别
  organization = 3; // 组织级别
  platform = 4;     // 平台级别
}
```

**说明**：
- 此枚举定义在 `aipilot/v2/common/scope.proto` 中，为共享枚举类型
- 在 API 层面使用 proto 枚举值：`user`, `project`, `organization`, `platform`（小写）
- 在内部实现中映射为字符串：`user`, `project`, `organization`, `platform`（小写）
- API 响应中返回小写字符串值，与 proto 枚举值保持一致

### 核心数据结构

#### 模型规格（ModelSpecs）
存储模型的技术规格信息，统一包含所有类型模型的参数：

**LLM 相关字段**：
- `max_context_length`：上下文窗口大小，表示单次推理能处理的最大 token 数量
- `model_family`：模型的架构系列，用于标识模型的基础架构（如 GPT、BERT、LLaMA、Baichuan 等）
- `support_thinking`：是否支持思维链推理

**Embedding 相关字段**：
- `embedding_dimensions`：嵌入向量维度，表示生成的向量维度大小
- `embedding_tokens`：支持的最大 token 数量，表示单次能处理的最大文本长度

**使用说明**：
- 对于 LLM 模型，只使用 LLM 相关字段，Embedding 字段为空
- 对于 Embedding 模型，只使用 Embedding 相关字段，LLM 字段为空
- 所有字段都使用 `omitempty` 标签，未设置的字段不会出现在 JSON 响应中

#### 模型（Model）
模型的完整信息结构，包含：
- **基本信息**：ID、名称、类型、用途、语言支持
- **管理信息**：创建者ID、拥有者ID、所属组织/项目/集群
- **所有权信息**：拥有者类型（ownertype），使用 Ownership 枚举值
- **状态信息**：当前状态、创建/更新时间
- **属性标识**：是否为内置模型、是否推荐（由 `recommend_score != 0` 推导；列表/详情仍暴露布尔字段 `recommended`，不返回具体得分）
- **来源信息**：来源平台、外部模型ID
- **技术信息**：支持框架列表、规格参数
- **文档信息**：描述、README
- **标签信息**：标签列表（tags），用于模型分类和检索，支持多个标签，最多20个，每个标签最大100字符
- **扩展信息**：扩展元数据（使用 Struct 支持任意字段）
- **版本信息**：关联的版本列表（仅当请求包含版本时返回）

#### 模型版本（ModelRevision）
版本的详细信息：
- **基本信息**：ID、名称、关联模型ID、描述（可选）
- **状态信息**：当前状态、创建时间、可用时间、更新时间
- **导入信息**：导入方法、版本源ID
- **存储信息**：挂载路径、另存为存储路径
- **上传信息**：手动上传模型ID（仅Manual Upload时使用）
- **文档信息**：README
- **文件信息**：文件列表信息（使用 Struct 存储）、文件总大小
- **扩展信息**：扩展元数据（使用 Struct 支持任意字段）

#### 可复用的信息结构体

**模型信息（ModelInfo）**：
创建模型时使用的模型信息结构，包含模型的基本属性、技术规格和扩展信息。

**版本信息（RevisionInfo）**：
创建版本时使用的版本信息结构，包含版本基本信息、导入方法、存储路径、另存为存储路径、手动上传预估大小、手动上传模型ID、文件信息和版本源信息。

**字段说明**：
- `name`：版本名称，必填，1-32字符，支持字母、数字、点、下划线
- `description`：版本描述，可选，最大1000字符
- `import_method`：导入方法，必填，支持 `DOWNLOAD`、`MANUAL_UPLOAD`、`SAVE_AS`
- `readme`：模型文档，可选
- `source_version`：**源版本标识符**，可选，最大100字符，格式：`^[a-zA-Z0-9._-]+$`
  - **使用场景**：仅在 `DOWNLOAD` 导入方法时使用
  - **作用**：指定从外部平台下载的具体版本（如 git commit hash、分支名或版本号）
  - **默认行为**：如果不设置或设置为空，worker 会自动获取最新的 source version
  - **限制**：`SAVE_AS` 和 `MANUAL_UPLOAD` 方法不允许设置此字段（验证时会报错）
  - **示例值**：`"main"`、`"master"`、`"v1.0"`、`"abc123def"`（commit hash）
- `saveas_storage_path`：另存为存储路径，仅在 `SAVE_AS` 方法时使用
- `upload_estimated_size`：手动上传预估大小（字节），仅在 `MANUAL_UPLOAD` 方法时使用，必须大于0
- `upload_model_id`：手动上传模型ID，格式为 `{repo}/{name}`，仅在 `MANUAL_UPLOAD` 方法时使用
- `extra_info`：扩展元数据，可选

**更新模型信息（UpdateModelInfo）**：
更新模型时使用的信息结构，所有字段均为可选，支持部分更新。注意：README字段已移除，改由专门的更新README接口处理。

**作业文件信息（JobFile）**：
描述模型文件的详细信息，包含文件名、路径、大小、MD5校验和、修改时间。

**作业状态信息（JobStatus）**：
用于更新模型导入作业的状态，包含版本源ID、作业状态（SUCCESS/FAILED）、错误信息、存储路径、文件列表和文件总大小。

**删除失败项（DeleteFailureItem）**：
批量删除操作中失败项的信息，包含失败的ID和错误原因。当批量删除操作因 in-use 检查失败时，会返回所有 in-use 的项及其错误信息。

**模型单元（ModelUnit）**：
模型或版本的统一表示结构，用于批量操作中同时处理模型和版本，包含类型标识（"model"或"revision"）和对应的UUID。

**模型单元信息（ModelUnitInfo）**：
模型单元的详细信息，包含类型、UUID和名称，用于批量查询操作的返回结果。

## 验证规则

### 字符串格式验证

| 字段类型 | 正则表达式 | 说明 |
|---------|-----------|------|
| 模型名称 | `^[\p{Han}a-zA-Z0-9._-]+$` | 支持中文、字母、数字、点、下划线、连字符 |
| 版本名称 | `^[a-zA-Z0-9._]+$` | 字母、数字、点、下划线 |
| 来源模型ID | `^[a-zA-Z0-9_-]+/[a-zA-Z0-9._-]+$` | 格式：{repo}/{name} |
| 手动上传模型ID | `^[a-zA-Z0-9_-]+/[a-zA-Z0-9._-]+$` | 格式：{repo}/{name}，仅Manual Upload时使用 |
| 文件路径 | `^[a-zA-Z0-9._/-]+$` | 标准文件路径格式 |
| 另存为存储路径 | `^[a-zA-Z0-9._/-]+$` | 另存为操作的存储路径格式 |
| 文件名 | `^[a-zA-Z0-9._-]+$` | 标准文件名格式 |
| 文件校验和 | `^[a-fA-F0-9]{32}$` | MD5 格式 |
| 版本标识符 | `^[a-zA-Z0-9._-]+$` | 版本号格式 |

### 长度限制

| 字段 | 最小长度 | 最大长度 | 备注 |
|------|---------|---------|------|
| 模型名称 | 2 | 100 | - |
| 模型用途 | 1 | 50 | - |
| 版本名称 | 1 | 32 | - |
| 模型描述 | 0 | 1000 | 可选 |
| 版本描述 | 0 | 1000 | 可选 |
| README | 1 | 100000 | 版本README最大100KB |
| 文件路径 | 1 | 500 | 挂载路径和存储路径 |
| 另存为存储路径 | 0 | 500 | 另存为操作的存储路径，可选 |
| 来源模型ID | 0 | 100 | 可选 |
| 手动上传模型ID | 0 | 100 | 仅Manual Upload时使用，可选 |
| 版本标识符 | 0 | 100 | - |
| 文件校验和 | 32 | 128 | MD5格式，固定32位 |
| 推荐理由（`slogan`） | 0 | 60 | 可选，仅 `SetModelRecommend` |

### 业务规则验证

#### API 层面验证
- **UUID 格式**：所有 ID 字段必须符合 UUID 格式
- **枚举值**：所有枚举字段必须使用预定义的值（defined_only: true）
- **拥有者类型**：只能是 "user"、"project"、"organization" 或 "platform"（小写）
- **数值范围**：用户 ID 和创建者 ID 必须大于 0
- **状态约束**：下载状态只能是 "downloading" 或 "available"
- **作业状态**：只能是 "SUCCESS" 或 "FAILED"
- **分享范围**：只能是 "public"、"organization" 或 "project"
- **批量操作限制**：批量删除操作最多支持 50 个项目，批量查询模型单元最多支持 100 个
- **模型单元类型**：只能是 "model" 或 "revision"
- **可选字段**：部分字段支持 ignore_empty 验证，允许为空时跳过验证

#### 数据库层面约束
- **模型类型约束**：数据库层面支持 'LLM', 'EMBEDDING', 'RERANK', 'MLLM' 类型
- **语言约束**：只能是 'EN', 'CN', 'CN_EN', 'OTHERS'
- **拥有者类型约束**：数据库中使用整数值 1=user, 2=project, 3=organization, 4=platform
- **模型状态约束**：只能是 'CREATED', 'IMPORTING', 'AVAILABLE', 'ALLOCATED', 'UNAVAILABLE', 'DELETING'，默认为 'UNAVAILABLE'
- **版本状态约束**：只能是 'CREATED', 'IMPORTING', 'AVAILABLE', 'ALLOCATED', 'UNAVAILABLE', 'DELETING'
- **导入方法约束**：数据库中使用 'DOWNLOAD', 'ManualUpload', 'SaveAs'
- **来源网站约束**：只能是 'HUGGINGFACE_MIRROR', 'MODELSCOPE' 或为空
- **版本源状态约束**：只能是 'CREATED', 'PENDING', 'RUNNING', 'COMPLETED', 'CANCELED', 'FAILED', 'DELETING'

#### 数据完整性约束
- **外键约束**：
  - `model_revisions.model_id` 必须引用有效的 `models.id`
  - `model_revision_sources` 通过 `source_id` 字段关联到 `model_revisions`（允许为 NULL，因为 source 可能后于 revision 创建）
- **级联删除**：删除模型时会级联删除相关的版本和版本源记录
- **软删除一致性**：所有表都使用软删除机制，确保数据的可追溯性
- **唯一性约束**：
  - 模型名称在同一拥有者范围内必须唯一
  - 版本名称在同一模型下必须唯一
- **非空约束**：关键字段如 `name`、`type`、`state` 等不能为空
- **默认值约束**：状态字段有合理的默认值，确保数据一致性

## API 接口设计

### 分页参数说明

所有支持分页的接口都使用统一的 `PagingRequest` 参数格式。由于 `PagingRequest` 是嵌套在请求消息中的字段，在 HTTP 查询参数中必须使用**点号分隔格式**：

**参数格式**：
- ✅ **正确**：`{字段名}.page`、`{字段名}.page_size`、`{字段名}.sort`、`{字段名}.order`
- ❌ **错误**：`page`、`page_size`、`sort`、`order`（这些参数不会被正确解析）

**字段名说明**：
- 字段名前缀取决于 proto 定义中的字段名：
  - 如果 proto 中字段名为 `paging`，则使用：`paging.page`、`paging.page_size`、`paging.sort`、`paging.order`
  - 如果 proto 中字段名为 `page`，则使用：`page.page`、`page.page_size`、`page.sort`、`page.order`
- **ModelRepo 服务**使用 `paging` 作为字段名，因此格式为：`paging.page`、`paging.page_size` 等
- **其他服务**（如 ProjectManager、AuthManager）可能使用 `page` 作为字段名，因此格式为：`page.page`、`page.page_size` 等

**参数说明**：
- `{字段名}.page`：页码，从 1 开始（可选，默认 1）
- `{字段名}.page_size`：每页大小（可选，默认 20；设置为 `-1` 表示返回全部数据，此时响应中 `page_size` 字段为 `-1`）
- `{字段名}.sort`：排序字段，支持 `created_at`、`updated_at`（可选，默认 `created_at`）
- `{字段名}.order`：排序顺序，支持 `ASC`、`DESC`（可选，默认 `DESC`）

**响应格式**：
- `paging.page`：当前页码
- `paging.page_size`：每页大小（当 `page_size=-1` 返回全量时，此字段为 `-1`）
- `paging.total`：总记录数

**示例**：
```bash
# ModelRepo 服务（字段名为 paging）
GET /api/v2/models?paging.page=1&paging.page_size=10&paging.sort=created_at&paging.order=DESC

# ProjectManager 服务（字段名为 page）
GET /api/v2/org-units/organizations?page.page=1&page.page_size=10
```

### 模型管理接口

#### 1. 查询模型列表
```
rpc ListModels(ListModelsRequest) returns (ListModelsResponse)
```
**HTTP路由**：`GET /api/v2/models`
**功能**：分页查询模型列表，支持多种过滤条件和排序

**查询参数**：
- **分页参数**（使用点号分隔格式）：
  - `paging.page`：页码，从 1 开始（可选，默认 1）
  - `paging.page_size`：每页大小（可选，默认 20；设置为 `-1` 表示返回全部数据，不指定分页参数时也返回全部数据）
  - `paging.sort`：排序字段，支持 `created_at`、`updated_at`（可选，默认 `created_at`）
  - `paging.order`：排序顺序，支持 `ASC`、`DESC`（可选，默认 `DESC`）
  - **注意**：由于 `PagingRequest` 是嵌套消息，必须使用点号分隔格式（如 `paging.page_size`），不能使用扁平格式（如 `page_size`）
- **过滤参数**：名称模糊匹配、类型、状态、拥有者类型、是否推荐（`recommended`）、标签列表（tags）等
  - `tags`：标签列表过滤，支持多值过滤，使用 `tags=tag1&tags=tag2` 格式，或使用 `tags=tag1` 进行单值过滤
- **选项参数**：是否包含版本列表

**管理模式**：
- 支持管理模式（通过 header 中的 `In-Management-Mode` 字段启用）
- **项目级别管理模式**：需要项目管理员权限，只能查看有管理权限的项目下的模型
- **组织级别管理模式**：需要组织管理员权限，只能查看有管理权限的组织及其下有管理权限的项目下的模型
- **平台级别管理模式**：需要平台管理员权限，可以查看所有管理范围的模型
- **权限范围**：管理模式下的可见范围基于 `ResolveAdminScope` 获取的用户管理权限范围，确保用户只能看到自己有管理权限的项目/组织的模型

**示例**：
```
GET /api/v2/models?paging.page=1&paging.page_size=10&paging.sort=created_at&paging.order=DESC
GET /api/v2/models?paging.page_size=-1  # 返回全部数据
GET /api/v2/models  # 不指定分页参数时，返回全部数据
GET /api/v2/models?tags=llm&tags=text-generation  # 多值标签过滤
GET /api/v2/models?tags=llm  # 单值标签过滤
```

#### 2. 创建模型
```
rpc CreateModel(CreateModelRequest) returns (CreateModelResponse)
```
**HTTP路由**：`POST /api/v2/models`
**功能**：创建新模型并同时创建首个版本

**请求体**：包含模型基本信息和首个版本信息

#### 3. 获取模型详情
```
rpc GetModel(GetModelRequest) returns (GetModelResponse)
```
**HTTP路由**：`GET /api/v2/models/{model_id}`
**功能**：获取指定模型的详细信息

**选项**：可选择是否包含版本列表

#### 4. 更新模型
```
rpc UpdateModel(UpdateModelRequest) returns (aipilot.v2.common.SuccessResponse)
```
**HTTP路由**：`PUT /api/v2/models/{model_id}`
**功能**：更新模型的基本信息（所有字段可选）

#### 5. 批量删除模型
```
rpc BatchDeleteModels(BatchDeleteModelsRequest) returns (BatchDeleteModelsResponse)
```
**HTTP路由**：`POST /api/v2/models:batchDelete`
**功能**：批量删除多个模型（最多50个）

**请求参数**：
- `model_ids`：模型ID列表，必填，1-50个UUID
- `force`：是否强制删除，可选，默认为 `false`
  - `false`（默认）：先检查所有模型是否正在被任务使用（in-use）
    - 如果**任何一个**模型 in-use，立即返回失败，返回所有 in-use 的模型列表
    - **不删除任何模型**（全有或全无原则，保证原子性）
    - 如果**所有**模型都未 in-use，则删除所有模型
  - `true`：跳过 in-use 检查，强制删除所有模型（即使正在被任务使用）

**In-Use 检查说明**：
- 检查模型是否被以下类型的任务引用：`TRAINING`、`INFER`、`BATCH_INFER`、`TRAINING_FT`
- 如果模型正在被任何任务使用，则视为 in-use
- 检查通过 JobManager 服务查询任务引用关系

**响应字段**：
- `all_success`：是否全部删除成功
- `failures`：删除失败的详情列表，包含失败的模型ID和错误原因

**使用场景**：
- **force=false（默认）**：日常删除操作，确保数据安全，避免删除正在使用的模型
- **force=true**：紧急清理、系统维护、数据迁移等场景，需要强制删除所有内容

**示例**：
```json
// 默认行为（force=false）：先检查 in-use，如果有任何一个 in-use，全部不删除
POST /api/v2/models:batchDelete
{
  "model_ids": ["uuid1", "uuid2", "uuid3"]
}

// 强制删除（force=true）：跳过检查，直接删除
POST /api/v2/models:batchDelete
{
  "model_ids": ["uuid1", "uuid2", "uuid3"],
  "force": true
}
```

#### 6. 设置推荐（得分与运营字段）
```
rpc SetModelRecommend(SetModelRecommendRequest) returns (aipilot.v2.common.SuccessResponse)
```
**HTTP 路由**：`PUT /api/v2/models/{model_id}/recommend`

**功能**：对**平台共享模型**设置推荐得分与可选运营展示字段；`recommend_score = 0` 表示取消推荐并删除 `recommendations` 表中对应行。

**权限**：平台管理员 + 管理模式（与下文「管理员模式」一致）；仅可操作平台共享模型。

**请求体（JSON）**：
| 字段 | 类型 | 说明 |
|------|------|------|
| `recommend_score` | int32 | **必填语义**：`0` 取消推荐；非 `0` 表示推荐强弱（排序用，具体档位见部署配置 `top_recommend_model_limit` / `recommend_model_limit`） |
| `slogan` | string | 可选，推荐理由，最长 60 字符 |
| `image_id` | string | 可选，配图素材 UUID |

**错误**：
- 违反「至少保留 1 个平台首推模型」约束时返回 **409 Conflict**，错误码 `ModelRepoTopRecommendGuardConflict`（例如在最后一个首推模型上取消推荐或删除模型路径触发）。

#### 6a. 推荐模型列表
```
rpc ListRecommendedModels(ListRecommendedModelsRequest) returns (ListRecommendedModelsResponse)
```
**HTTP 路由**：`GET /api/v2/models/recommended`

**功能**：按模式返回平台共享池中的推荐视图（数据源为 `recommend_score` + `recommendations`）。

**查询参数**：
- `mode`：**必填**，`top` | `general` | `all`
  - `top`：首推卡（条数上限由配置 `top_recommend_model_limit` 决定）
  - `general`：广场推荐列表（上限由 `recommend_model_limit` 决定）
  - `all`：运营侧「可推荐模型」全量列表，**仅平台管理员 + 管理模式**；支持分页
- **分页**（仅 `mode=all`）：`paging.page`、`paging.page_size`、`paging.sort`、`paging.order`（与其它接口相同的点号格式）

**权限**：
- `mode=top` / `general`：与 `ListModels` 相同的平台级读权限（`checkListModelsPermissions`）
- `mode=all`：与 `SetModelRecommend` 相同（`checkSetModelRecommendPermissions`）

**响应说明**：
- 每项为「模型 + 可选运营字段」：`model`、`slogan`、`image_id`、`recommended_at`、`operator`
- **`mode=general` 时仅返回 `model`**（不包含 slogan / 配图 / 操作信息等运营字段）

#### 6b. 批量查询推荐角标
```
rpc BatchGetModelRecommendFlags(BatchGetModelRecommendFlagsRequest) returns (BatchGetModelRecommendFlagsResponse)
```
**HTTP 路由**：`POST /api/v2/models:batchGetRecommendFlags`

**功能**：为列表页等场景批量查询模型是否属于「首推集合」「一般推荐集合」；**不返回得分**。

**权限**：与 `ListModels` 相同（`checkListModelsPermissions`）。

**请求体（JSON）**：
| 字段 | 说明 |
|------|------|
| `type` | 固定为 `"model"` |
| `ids` | 模型 UUID 列表，最多 100 个 |

**响应**：`items[]` 每项包含 `id`、`is_top`、`is_general`（首推模型同时视为一般推荐，`is_general` 可为 true）。

#### 7. 模型统计（纯统计数据）
```
rpc GetModelStatistics(GetModelStatisticsRequest) returns (GetModelStatisticsResponse)
```
**HTTP 路由**：`GET /api/v2/models/statistics`
**功能**：按指定作用域统计模型数量（仅返回数字，不返回模型列表）

**查询参数（HTTP Query）**：
- 无查询参数，统计范围从 header 中的用户信息和权限相关字段确定

**统计范围确定方式**：
- **平台级**：不传 organization 和 project（通过 header 确定）
- **组织级**：通过 header 中的 organization 确定
- **项目级**：通过 header 中的 organization 和 project 确定

**响应字段**：
- `total`：总模型数
- `private_models_count`：私人模型数（Ownership=user 且 owner_id=当前用户，非管理模式）
- `shared_models_count`：共享模型数（Ownership ∈ {platform, organization, project}）

**管理模式**：
- 支持管理模式（通过 header 中的 `In-Management-Mode` 字段启用）
- **项目级别管理模式**：需要项目管理员权限，统计当前项目下的模型（不包含平台级模型）
- **组织级别管理模式**：需要组织管理员权限，统计组织及其下有管理权限的项目下的模型（不包含平台级模型）
- **平台级别管理模式**：需要平台管理员权限，统计所有管理范围的模型（不包含平台级模型）
- **权限范围**：管理模式下的统计范围基于 `ResolveAdminScope` 获取的用户管理权限范围
- **统计特点**：统计模式不包含平台级共享模型，只统计组织级和项目级模型

**平台范围说明**：
- **非管理模式**：统计包含平台级共享模型 + 用户有权限可见的组织/项目下共享模型，私人模型计数限定为当前用户
- **管理模式**：统计只包含用户有管理权限的组织/项目下的模型，不包含平台级模型

#### 8. 统计模式下的模型列表
```
rpc ListModelsInStatistics(ListModelsRequest) returns (ListModelsInStatisticsResponse)
```
**HTTP 路由**：`GET /api/v2/models/statistics/list`
**功能**：按统计范围返回模型列表（分页），不返回统计数字

**说明**：
- 复用 `ListModelsRequest` 的所有字段，通过用户信息和权限相关字段确定统计范围
- 与 `ListModels` 的区别：统计只关心当前组织或项目下的模型，不包含上级共享模型

**查询参数（HTTP Query）**：
- **分页参数**（使用点号分隔格式）：
  - `paging.page`：页码，从 1 开始（可选，默认 1）
  - `paging.page_size`：每页大小（可选，默认 20；设置为 `-1` 表示返回全部数据，不指定分页参数时也返回全部数据）
  - `paging.sort`：排序字段，支持 `created_at`、`updated_at`（可选，默认 `created_at`）
  - `paging.order`：排序顺序，支持 `ASC`、`DESC`（可选，默认 `DESC`）
  - **注意**：由于 `PagingRequest` 是嵌套消息，必须使用点号分隔格式（如 `paging.page_size`），不能使用扁平格式（如 `page_size`）
- **查询选项**：
  - `include_revisions`：是否包含模型版本列表（可选）
- **过滤条件**：支持与 `ListModels` 相同的所有过滤条件（名称、类型、状态、拥有者类型等）

**统计范围确定方式**：
- **平台级**：不传 organization 和 project（通过 header 确定）
- **组织级**：通过 header 中的 organization 确定
- **项目级**：通过 header 中的 organization 和 project 确定

**示例**：
```
GET /api/v2/models/statistics/list?paging.page=1&paging.page_size=5&paging.sort=created_at&paging.order=DESC
GET /api/v2/models/statistics/list?paging.page_size=-1  # 返回全部数据
GET /api/v2/models/statistics/list  # 不指定分页参数时，返回全部数据
GET /api/v2/models/statistics/list?include_revisions=true&names=model1&types=LLM  # 带过滤条件
GET /api/v2/models/statistics/list?tags=llm&tags=text-generation  # 多值标签过滤
```

**响应字段**：
- `paging`：分页信息（page、page_size、total）
- `models`：模型列表（不包含统计数字）

**管理模式**：
- 支持管理模式（通过 header 中的 `In-Management-Mode` 字段启用）
- **项目级别管理模式**：需要项目管理员权限，只能查看当前项目下的模型（不包含平台级模型）
- **组织级别管理模式**：需要组织管理员权限，只能查看组织及其下有管理权限的项目下的模型（不包含平台级模型）
- **平台级别管理模式**：需要平台管理员权限，可以查看所有管理范围的模型（不包含平台级模型）
- **权限范围**：管理模式下的可见范围基于 `ResolveAdminScope` 获取的用户管理权限范围，确保用户只能看到自己有管理权限的项目/组织的模型
- **统计特点**：统计模式不包含平台级共享模型，只包含组织级和项目级模型

#### 9. 根据作用域删除模型
```
rpc DeleteWithScope(aipilot.v2.common.DeleteWithScopeRequest) returns (aipilot.v2.common.BooleanResponse)
```
**功能**：根据作用域（平台、组织、项目）删除模型，支持删除指定用户的模型
**说明**：此接口为内部 gRPC 接口，不提供 HTTP 路由

### 版本管理接口

#### 1. 查询版本列表
```
rpc ListModelRevisions(ListModelRevisionsRequest) returns (ListModelRevisionsResponse)
```
**HTTP路由**：`GET /api/v2/models/{model_id}/revisions`
**功能**：获取指定模型的所有版本列表

#### 2. 创建版本
```
rpc CreateModelRevision(CreateModelRevisionRequest) returns (CreateModelRevisionResponse)
```
**HTTP路由**：`POST /api/v2/models/{model_id}/revisions`
**功能**：为指定模型创建新版本

#### 3. 获取版本详情
```
rpc GetModelRevision(GetModelRevisionRequest) returns (GetModelRevisionResponse)
```
**HTTP路由**：`GET /api/v2/models/{model_id}/revisions/{revision_id}`
**功能**：获取指定版本的详细信息

#### 4. 重新下载版本
```
rpc RedownloadRevision(RedownloadRevisionRequest) returns (aipilot.v2.common.SuccessResponse)
```
**HTTP路由**：`POST /api/v2/models/{model_id}/revisions/{revision_id}`
**功能**：重新下载指定版本的文件

#### 5. 批量删除版本
```
rpc BatchDeleteModelRevisions(BatchDeleteModelRevisionsRequest) returns (BatchDeleteModelRevisionsResponse)
```
**HTTP路由**：`POST /api/v2/models/{model_id}/revisions:batchDelete`
**功能**：批量删除指定模型的多个版本

**请求参数**：
- `model_id`：模型ID，必填，UUID格式
- `revision_ids`：版本ID列表，必填，1-50个UUID
- `force`：是否强制删除，可选，默认为 `false`
  - `false`（默认）：先检查所有版本是否正在被任务使用（in-use）
    - 如果**任何一个**版本 in-use，立即返回失败，返回所有 in-use 的版本列表
    - **不删除任何版本**（全有或全无原则，保证原子性）
    - 如果**所有**版本都未 in-use，则删除所有版本
  - `true`：跳过 in-use 检查，强制删除所有版本（即使正在被任务使用）

**In-Use 检查说明**：
- 检查版本是否被以下类型的任务引用：`TRAINING`、`INFER`、`BATCH_INFER`、`TRAINING_FT`
- 如果版本正在被任何任务使用，则视为 in-use
- 检查通过 JobManager 服务查询任务引用关系

**响应字段**：
- `all_success`：是否全部删除成功
- `failures`：删除失败的详情列表，包含失败的版本ID和错误原因

**使用场景**：
- **force=false（默认）**：日常删除操作，确保数据安全，避免删除正在使用的版本
- **force=true**：紧急清理、系统维护、数据迁移等场景，需要强制删除所有内容

**示例**：
```json
// 默认行为（force=false）：先检查 in-use，如果有任何一个 in-use，全部不删除
POST /api/v2/models/{model_id}/revisions:batchDelete
{
  "model_id": "model-uuid",
  "revision_ids": ["rev-uuid1", "rev-uuid2", "rev-uuid3"]
}

// 强制删除（force=true）：跳过检查，直接删除
POST /api/v2/models/{model_id}/revisions:batchDelete
{
  "model_id": "model-uuid",
  "revision_ids": ["rev-uuid1", "rev-uuid2", "rev-uuid3"],
  "force": true
}
```

#### 6. 更新版本README
```
rpc UpdateModelRevisionReadme(UpdateModelRevisionReadmeRequest) returns (aipilot.v2.common.SuccessResponse)
```
**HTTP路由**：`PUT /api/v2/models/{model_id}/revisions/{revision_id}/readme`
**功能**：更新指定版本的README文档内容

**请求体**：包含新的README内容（最大100KB）

#### 7. 分享版本
```
rpc ShareModelRevision(ShareModelRevisionRequest) returns (ShareModelRevisionResponse)
```
**HTTP路由**：`POST /api/v2/models/{model_id}/revisions/{revision_id}/share`
**功能**：将模型版本分享到指定范围，创建新的模型和版本

#### 8. 获取模型版本配额占用情况
```
rpc BatchGetModelRevisionQuotaUsages(BatchGetModelRevisionQuotaUsagesRequest) returns (BatchGetModelRevisionQuotaUsagesResponse)
```
**功能**：获取全量模型版本配额占用情况，返回所有已分配配额的版本信息
**说明**：此接口为内部 gRPC 接口，不提供 HTTP 路由

**响应结构**：
- `quota_usages`：配额占用情况列表，每个元素包含：
  - `revision_id`：版本ID
  - `model_id`：模型ID
  - `organization_id`：组织ID（如果有）
  - `project_id`：项目ID（如果有）
  - `owner_id`：拥有者ID（如果有）
  - `owner_type`：拥有者类型
  - `total_size`：总大小（字节）

**说明**：
- 只返回状态为 `AVAILABLE`、`ALLOCATED`、`DELETING` 的版本
- `total_size` 字段单位为字节（bytes）
- 此接口主要用于配额管理和统计

#### 9. 批量查询模型版本信息
```
rpc BatchPreCheckRevisionInfo(BatchPreCheckRevisionInfoRequest) returns (BatchPreCheckRevisionInfoResponse)
```
**HTTP路由**：`POST /api/v2/model-revisions:batchGetInfo`
**功能**：根据版本ID列表批量查询模型版本的基本信息，包括模型ID、版本ID和文件挂载路径

### 内部管理接口

#### 1. 根据ID获取模型单元信息
```
rpc BatchGetModelUnitWithIDs(BatchGetModelUnitWithIDsRequest) returns (BatchGetModelUnitWithIDsResponse)
```
**功能**：根据提供的模型单元ID列表批量获取模型或版本的基本信息
**说明**：此接口为内部 gRPC 接口，不提供 HTTP 路由

#### 2. 获取模型版本配额占用情况
```
rpc BatchGetModelRevisionQuotaUsages(BatchGetModelRevisionQuotaUsagesRequest) returns (BatchGetModelRevisionQuotaUsagesResponse)
```
**功能**：获取全量模型版本配额占用情况，用于配额管理和监控
**说明**：此接口为内部 gRPC 接口，不提供 HTTP 路由

#### 3. 批量查询模型版本信息
```
rpc BatchPreCheckRevisionInfo(BatchPreCheckRevisionInfoRequest) returns (BatchPreCheckRevisionInfoResponse)
```
**功能**：根据版本ID列表批量查询模型版本的基本信息，包括模型ID、版本ID和文件挂载路径
**HTTP路由**：`POST /api/v2/model-revisions:batchGetInfo`

## 代码架构设计

### 分层架构

模型仓库采用经典的分层架构设计，确保代码的可维护性和可扩展性：

```
┌─────────────────┐
│     API 层      │  ← 数据传输对象
├─────────────────┤
│   Service 层    │  ← HTTP/gRPC 接口处理
├─────────────────┤
│  Business 层    │  ← 业务逻辑实现
├─────────────────┤
│ Repository 层   │  ← 数据访问抽象
├─────────────────┤
│   Domain 层     │  ← 领域实体定义
└─────────────────┘
```

### Service 层权限检查架构

Service 层采用统一的权限检查架构，检查接口的基本访问控制（不依赖模型内容的权限检查部分）：

#### 权限检查架构图

```
┌─────────────────────────────────────────────────────────────┐
│                    Service 层权限检查架构                    │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  ┌─────────────────┐    ┌─────────────────────────────────┐  │
│  │   接口层调用     │───▶│    具体权限检查函数              │  │
│  │ (Handler层)     │    │ - checkListModelsPermissions     │  │
│  │                 │    │ - checkCreateModelPermissions     │  │
│  │                 │    │ - checkGetModelPermissions       │  │
│  │                 │    │ - checkUpdateModelPermissions    │  │
│  │                 │    │ - checkSetModelRecommendPermissions│  │
│  │                 │    │ - checkDeleteWithScopePermissions │  │
│  │                 │    │ - 其他权限检查函数...             │  │
│  └─────────────────┘    └─────────────────────────────────┘  │
│           │                           │                     │
│           ▼                           ▼                     │
│  ┌─────────────────┐    ┌─────────────────────────────────┐  │
│  │ 通用权限检查函数  │    │        AuthClient 接口        │  │
│  │ checkUserMembership│  │  - IsOrganizationMember        │  │
│  │ (底层实现)       │    │  - IsProjectMember             │  │
│  └─────────────────┘    │  - IsPlatformAdmin            │  │
│                        │  - GetUserAccessibleProjects    │  │
│                        │  - GetUserAccessibleOrganizations│  │
│                        └─────────────────────────────────┘  │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

#### 权限检查模式

**1. 项目级模式（Project Level Mode）**
- 要求 `orgUUID` 和 `projectUUID` 都不为空
- 检查用户必须是组织和项目的成员
- 适用于：只能在项目中执行的接口（创建、更新、删除等写操作）

**2. 平台级模式（Platform Level Mode）**
- 允许 `orgUUID` 和 `projectUUID` 为空
- 如果提供了ID，则检查用户成员关系
- 适用于：可以在组织和平台执行的接口（查询、统计等读操作）

**3. 组织级模式（Organization Level Mode）**
- 要求 `orgUUID` 不为空，允许 `projectUUID` 为空
- 适用于：可以在组织中执行，但不能在平台层执行的接口（分享操作等特殊场景）

**4. 管理员模式（Admin Mode）**
- 检查用户是否为平台管理员
- 适用于：只有平台管理员可以执行的接口（设置推荐、`ListRecommendedModels` 且 `mode=all` 等管理操作）

**5. 管理模式（Management Mode）**
- 管理模式时跳过 Service 层的快速关系检查（`checkUserMembership`）
- 实际的权限控制由业务层的权限检查函数（如 `checkModelAccessPermission`）来完成
- 适用于：管理模式下访问资源，此时 org/project id 可能会缺失
- 注意：管理模式不是完全跳过权限检查，而是将权限控制交给业务层进行更细粒度的检查

**6. 服务密钥模式（Service Key Mode）**
- 通过服务密钥访问，跳过用户权限检查
- 适用于：通过服务秘钥访问的接口（内部系统调用）

#### 权限检查实现

**通用权限检查函数**：
```go
func (s *ModelRepoService) checkUserMembership(
    userID int64, 
    orgUUID, projectUUID types.UUID, 
    requireOrg, requireProject bool,
    inManagementMode bool
) error
```

**参数说明**：
- `userID`：用户ID，必须大于0
- `orgUUID`：组织UUID，可选
- `projectUUID`：项目UUID，可选
- `requireOrg`：是否要求组织ID不为空
- `requireProject`：是否要求项目ID不为空
- `inManagementMode`：是否处于管理模式，管理模式时跳过快速关系检查，由业务层的权限检查来控制

**检查逻辑**：
1. 验证 `userID` 不为空
2. **管理模式检查**：如果 `inManagementMode` 为 true，直接返回 nil（跳过快速关系检查）
   - 管理模式时 org/project id 可能会缺失
   - 实际的权限控制由业务层的权限检查函数（如 `checkModelAccessPermission`）来控制
3. 如果 `requireOrg` 为 true，检查 `orgUUID` 不为空
4. 如果 `orgUUID` 不为空，检查用户是否为组织成员
5. 如果 `requireProject` 为 true，检查 `projectUUID` 不为空
6. 如果 `projectUUID` 不为空，检查用户是否为项目成员

**设计说明**：
- **快速关系检查**：`checkUserMembership` 是 Service 层的快速关系检查，用于验证用户是否是组织/项目成员
- **管理模式支持**：管理模式时跳过快速关系检查，因为 org/project id 可能缺失，但实际的权限控制由业务层完成
- **权限分层**：Service 层进行快速关系检查，Business 层进行细粒度的权限检查（如模型访问权限、操作权限等）

**组织/项目活跃状态检查函数**：
```go
func checkOrgUnitActive(
    ctx context.Context,
    pmClient clients.ProjectManagerClient,
    orgUUID, projectUUID types.UUID,
    inManagementMode bool,
) error
```

**参数说明**：
- `ctx`：上下文
- `pmClient`：项目管理器客户端
- `orgUUID`：组织UUID，如果为空则只检查项目
- `projectUUID`：项目UUID，如果为空则只检查组织
- `inManagementMode`：是否为管理模式，管理模式时跳过检查

**检查逻辑**：
1. **管理模式检查**：如果 `inManagementMode` 为 true，直接返回 nil（跳过检查）
   - 管理模式时 org/project id 可能会缺失，实际的权限控制由业务层的权限检查函数来控制
2. **平台模型检查**：如果组织ID和项目ID都为空，直接返回 nil（跳过检查）
   - 平台模型不需要组织或项目上下文，权限检查在业务层完成
3. **项目状态检查**：如果项目ID存在，优先检查项目状态
   - 项目状态检查会递归检查其父组织状态
   - 如果项目或其父组织不活跃，返回错误
4. **组织状态检查**：如果只有组织ID，检查组织状态
   - 如果组织不活跃，返回错误

**使用场景**：
- `UpdateModel`：更新模型前检查组织和项目是否活跃
- `ShareModelRevision`：分享版本前检查源组织和项目，以及目标组织/项目是否活跃
- `UpdateModelRevisionReadme`：更新版本README前检查组织和项目是否活跃

**设计特点**：
- **统一处理**：所有接口的组织/项目活跃状态检查都通过此函数完成
- **管理模式支持**：管理模式时自动跳过检查，与 `checkUserMembership` 保持一致
- **平台模型支持**：平台模型场景（两个ID都为空）自动跳过检查
- **提前返回**：采用 Guard Clauses 模式，优先处理边界条件，提高代码可读性

#### 接口权限分类

**模型管理接口权限**：

| 接口 | 权限模式 | 组织要求 | 项目要求 | 特殊权限 |
|------|----------|----------|----------|----------|
| `ListModels` | 平台级模式 | 可选 | 可选 | 无 |
| `CreateModel` | 项目级模式 | 必需 | 必需 | 无 |
| `GetModel` | 项目级模式 | 必需 | 必需 | 无 |
| `UpdateModel` | 项目级模式 | 必需 | 必需 | 无 |
| `BatchDeleteModels` | 项目级模式 | 必需 | 必需 | 无 |
| `SetModelRecommend` | 管理员模式 | 无 | 无 | 平台管理员 |
| `ListRecommendedModels`（`mode=top` / `general`） | 平台级模式 | 可选 | 可选 | 无 |
| `ListRecommendedModels`（`mode=all`） | 管理员模式 | 无 | 无 | 平台管理员 |
| `BatchGetModelRecommendFlags` | 平台级模式 | 可选 | 可选 | 无 |
| `GetModelStatistics` | 平台级模式 | 可选 | 可选 | 无 |
| `BatchGetModelUnitWithIDs` | 平台级模式 | 可选 | 可选 | 无 |

**版本管理接口权限**：

| 接口 | 权限模式 | 组织要求 | 项目要求 | 特殊权限 |
|------|----------|----------|----------|----------|
| `ListModelRevisions` | 项目级模式 | 必需 | 必需 | 无 |
| `CreateModelRevision` | 项目级模式 | 必需 | 必需 | 无 |
| `GetModelRevision` | 项目级模式 | 必需 | 必需 | 无 |
| `RedownloadRevision` | 项目级模式 | 必需 | 必需 | 无 |
| `BatchDeleteModelRevisions` | 项目级模式 | 必需 | 必需 | 无 |
| `ShareModelRevision` | 组织级模式 | 必需 | 可选 | 无 |
| `UpdateModelRevisionReadme` | 项目级模式 | 必需 | 必需 | 无 |
| `BatchGetModelRevisionQuotaUsages` | 服务密钥模式 | 无 | 无 | 服务密钥 |
| `BatchPreCheckRevisionInfo` | 平台级模式 | 可选 | 可选 | 无 |

#### 权限检查实现策略

**采用包装函数模式**：
- 为每个接口保留专门的权限检查函数
- 所有权限检查函数内部调用通用的 `checkUserMembership` 函数
- 提供语义清晰的函数名和详细的注释说明

**权限检查函数分类**：

1. **模型标准权限检查函数**（调用 `checkUserMembership`）：
   - `checkListModelsPermissions` - 平台级模式（false, false），支持管理模式；亦用于 `ListRecommendedModels`（`mode=top` / `general`）、`BatchGetModelRecommendFlags`
   - `checkCreateModelPermissions` - 项目级模式（true, true），支持管理模式
   - `checkGetModelPermissions` - 平台级模式（false, false），支持管理模式
   - `checkUpdateModelPermissions` - 项目级模式（true, true），支持管理模式
   - `checkBatchDeleteModelsPermissions` - 项目级模式（true, true），支持管理模式
   - `checkGetModelStatisticsPermissions` - 平台级模式（false, false），支持管理模式
   - `checkBatchGetModelUnitWithIDsPermissions` - 平台级模式（false, false），支持管理模式

2. **版本标准权限检查函数**：
   - `checkListModelRevisionsPermissions` - 非管理模式时允许 org/project UUID 为空（支持平台/组织级别），管理模式时跳过检查
   - `checkCreateModelRevisionPermissions` - 项目级模式（true, true），支持管理模式
   - `checkGetModelRevisionPermissions` - 非管理模式时允许 org/project UUID 为空（支持平台/组织级别），管理模式时跳过检查
   - `checkRedownloadRevisionPermissions` - 项目级模式（true, true），支持管理模式
   - `checkBatchDeleteModelRevisionsPermissions` - 项目级模式（true, true），支持管理模式
   - `checkShareModelRevisionSourcePermissions` - 组织级模式（true, false），支持管理模式
   - `checkShareModelRevisionTargetPermissions` - 动态模式（根据目标区域类型），支持管理模式
   - `checkUpdateModelRevisionReadmePermissions` - 项目级模式（true, true），支持管理模式
   - `checkBatchPreCheckRevisionInfoPermissions` - 平台级模式（false, false），支持管理模式

3. **特殊权限检查函数**（独立实现）：
   - `checkSetModelRecommendPermissions` - 管理员模式（平台管理员权限检查）；亦用于 `ListRecommendedModels`（`mode=all`）
   - `checkDeleteWithScopePermissions` - 服务密钥模式（Service key 权限检查）
   - `checkBatchGetModelRevisionQuotaUsagesPermissions` - 服务密钥模式（Service key 权限检查）

#### 权限检查最佳实践

**1. 语义清晰**
- 每个权限检查函数都有明确的命名和注释
- 函数名直接表达权限检查的用途
- 注释详细说明权限要求和检查逻辑

**2. 代码复用**
- 使用通用的 `checkUserMembership` 函数作为底层实现
- 避免重复的权限检查逻辑
- 统一的错误处理和日志记录

**3. 类型安全**
- 使用 `domain.ModelPermission` 类型
- 编译时检查权限常量
- 避免字符串拼写错误

**4. 性能优化**
- 权限检查结果可以缓存
- 批量操作时减少重复检查
- 异步权限验证支持

**5. 错误处理**
- 统一的错误码和错误信息
- 详细的权限检查日志
- 用户友好的错误提示

**6. 扩展性**
- 支持新的权限类型
- 灵活的权限组合
- 插件化的权限检查

#### 权限检查流程

```
用户请求 → 提取用户信息 → 调用具体权限检查函数 → 业务逻辑执行 → 返回结果
    │           │              │                    │
    ▼           ▼              ▼                    ▼
┌─────────┐ ┌─────────┐ ┌─────────────────────┐ ┌─────────┐
│ 解析请求 │ │ 获取ID  │ │ 具体权限检查函数     │ │ 执行业务 │
│ 验证参数 │ │ 验证格式 │ │ - checkListModels... │ │ 处理结果 │
│         │ │         │ │ - checkCreateModel...│ │         │
│         │ │         │ │ - checkGetModel...   │ │         │
│         │ │         │ │ - 其他权限检查函数... │ │         │
└─────────┘ └─────────┘ └─────────────────────┘ └─────────┘
    │           │              │                    │
    ▼           ▼              ▼                    ▼
┌─────────┐ ┌─────────┐ ┌─────────────────────┐ ┌─────────┐
│ 请求解析 │ │ 用户信息 │ │ 通用权限检查函数     │ │ 业务处理 │
│ 参数验证 │ │ 组织项目 │ │ checkUserMembership │ │ 数据转换 │
│ 错误处理 │ │ 管理模式 │ │ - 管理模式：跳过检查 │ │ 响应格式化│
│         │ │ 权限验证 │ │ - 非管理模式：检查  │ │         │
│         │ │         │ │ AuthClient 接口调用  │ │         │
└─────────┘ └─────────┘ └─────────────────────┘ └─────────┘
```

#### 安全考虑

**1. 权限边界**
- 用户只能访问有权限的资源
- 组织隔离和项目隔离
- 平台级权限控制

**2. 权限验证**
- 每次请求都进行权限检查
- 不依赖客户端权限信息
- 服务端权限验证
- **管理模式权限控制**：管理模式时 Service 层跳过快速关系检查，但业务层仍会进行细粒度的权限检查，确保权限安全

**3. 权限审计**
- 记录所有权限检查操作
- 权限变更日志
- 异常权限访问告警

**4. 权限缓存**
- 合理的权限缓存策略
- 权限变更时及时失效缓存
- 避免权限检查性能问题

#### Service 层（服务层）
- **职责**：处理 HTTP/gRPC 请求，参数验证，响应格式化
- **核心文件**：`service/model_handler.go`
- **主要功能**：
  - 接收和解析客户端请求
  - 调用 Business 层执行业务逻辑
  - 处理错误和异常情况
  - 格式化返回结果

#### Business 层（业务层）
- **职责**：实现核心业务逻辑，事务管理，业务规则验证，细粒度权限控制
- **核心文件**：`business/model_business.go`、`business/revision_business.go`、`business/permission_utils.go`
- **主要功能**：
  - 实现复杂的业务流程
  - 管理数据库事务
  - 协调多个 Repository 操作
  - 业务规则验证和状态管理
  - **细粒度权限检查**：基于模型所有权类型和用户上下文的精确权限控制

#### Business 层权限检查架构

Business 层实现了基于模型所有权类型的细粒度权限控制，与 Service 层的基础访问控制形成互补：

**权限检查层次**：
- **模型归属检查**：验证模型是否属于用户当前的组织/项目
- **访问权限检查**：根据模型类型（平台/组织/项目/个人）检查相应的访问权限
- **操作权限检查**：区分查看、更新、删除等不同操作的权限要求
- **分享权限检查**：验证用户是否有权限将模型分享到目标区域

**核心权限检查函数**：

| 函数名 | 功能 | 适用场景 |
|--------|------|----------|
| `CheckModelBelongsTo` | 检查模型归属关系 | 所有模型操作的基础检查 |
| `checkModelAccessPermission` | 检查模型访问权限 | 查看模型详情、列表模型 |
| `checkModelUpdatePermission` | 检查模型更新权限 | 更新模型信息、版本信息 |
| `checkModelDeletePermission` | 检查模型删除权限 | 删除模型、版本 |
| `checkModelShareToRegionPermission` | 检查分享权限 | 模型版本分享操作 |

**`CheckModelBelongsTo` 详细说明**：

`CheckModelBelongsTo` 是模型权限检查的基础函数，用于验证模型是否属于当前用户/组织/项目。该函数根据模型的 `OwnerType` 进行分层归属检查：

- **管理模式处理**：
  - 在管理模式下（`inManagementMode=true`），函数会直接返回 `nil`，跳过所有归属检查
  - 原因：管理模式下 `org/project UUID` 可能为空，无法进行归属比较
  - 注意：管理模式的权限检查应该通过其他权限检查函数（如 `checkModelAccessPermission`）来完成

- **检查逻辑**（非管理模式）：
  - **平台级模型（OwnerTypePlatform）**：无需检查，直接通过
  - **组织级模型（OwnerTypeOrganization）**：只检查组织归属
  - **项目级模型（OwnerTypeProject）**：先检查项目归属，再检查组织归属
  - **个人模型（OwnerTypeUser）**：先检查所有者归属，再检查项目归属，最后检查组织归属

- **错误消息**：
  - `"model does not belong to you"`：个人模型，用户不是所有者
  - `"model does not belong to your project"`：项目不匹配
  - `"model does not belong to your organization"`：组织不匹配

**权限检查逻辑**：

**1. 平台级模型（Ownership=platform）**：
- 访问：无需特殊权限，所有用户可访问
- 更新：需要平台管理员权限
- 删除：需要平台管理员权限

**2. 组织级模型（Ownership=organization）**：
- 访问：需要组织内的 `ViewSharedModel` 权限
- 更新：需要组织内的 `ModifySharedModelMeta` 权限
- 删除：需要组织内的 `DeleteSharedModel` 权限

**3. 项目级模型（Ownership=project）**：
- 访问：需要项目内的 `ViewSharedModel` 权限
- 更新：需要项目内的 `ModifySharedModelMeta` 权限
- 删除：需要项目内的 `DeleteSharedModel` 权限

**4. 个人模型（Ownership=user）**：
- 访问：所有者直接访问，或通过 `ViewUserModel` 权限（管理模式）
- 更新：仅所有者可更新
- 删除：所有者直接删除，或通过 `DeleteUserModel` 权限（管理模式）

**管理模式下的权限检查**：

管理模式（`inManagementMode=true`）下的权限检查使用 `ResolveAdminScope` 来获取用户的管理权限范围：

- **项目级别管理模式**：
  - 权限检查：通过 `adminScope.HasProject(projectID)` 验证用户是否有项目管理员权限
  - 可见范围：当前项目 + 当前组织 + 平台级模型
  - 如果用户没有项目管理员权限，返回权限错误

- **组织级别管理模式**：
  - 权限检查：通过 `adminScope.HasOrganization(orgID)` 验证用户是否有组织管理员权限
  - 可见范围：当前组织 + 组织下有管理权限的项目 + 平台级模型
  - 通过 `adminScope.ProjectsForOrg(orgID)` 获取组织下有管理权限的项目列表
  - 如果用户没有组织管理员权限，返回权限错误

- **平台级别管理模式**：
  - 权限检查：通过 `IsPlatformAdmin` 验证用户是否为平台管理员
  - 可见范围：所有有管理权限的组织和项目 + 平台级模型（如果是平台管理员）
  - 通过 `adminScope.OrganizationIDs()` 和 `adminScope.ProjectIDs()` 获取所有管理范围
  - 如果用户不是平台管理员，返回权限错误

**权限范围保证**：
- 管理模式确保用户只能看到自己有管理权限的项目/组织的模型
- 例如：组织管理员只能看到组织下有管理权限的项目的模型，不会看到没有管理权限的项目的模型

**权限检查特点**：
- **上下文感知**：根据用户当前的组织/项目上下文进行权限检查
- **管理模式支持**：支持管理员模式下的跨用户权限检查，基于管理权限范围而非成员关系
- **权限解耦**：权限检查函数与业务逻辑解耦，支持复用
- **错误处理**：统一的权限错误处理和用户友好的错误信息

#### Repository 层（数据访问层）
- **职责**：数据库操作抽象，SQL 执行，数据持久化
- **核心文件**：`repo/model_repo_impl.go`
- **主要功能**：
  - 封装数据库操作
  - 提供统一的数据访问接口
  - 处理数据库连接和事务
  - 实现数据的 CRUD 操作

#### Domain 层（领域层）
- **职责**：定义领域实体，数据库映射，业务约束
- **核心文件**：`domain/model_revision.go`
- **主要功能**：
  - 定义数据库表结构
  - 实现 GORM 模型映射
  - 定义实体间的关联关系
  - 设置数据验证规则

#### API 层（接口层）
- **职责**：定义数据传输对象，API 契约，参数验证
- **核心文件**：`api/model.go`
- **主要功能**：
  - 定义请求和响应结构
  - 设置参数验证规则
  - 提供 API 文档支持
  - 实现数据转换逻辑

### 关键设计原则

1. **单一职责**：每层只负责特定的功能领域
2. **依赖倒置**：上层依赖下层的抽象接口，而非具体实现
3. **开闭原则**：对扩展开放，对修改封闭
4. **事务一致性**：在 Business 层统一管理数据库事务
5. **错误处理**：分层的错误处理和日志记录机制

## 业务流程

### 模型创建流程（Create Model with First Revision）

这是模型仓库的核心业务流程，涉及创建模型和首个版本的完整过程：

#### 1. Service 层处理（model_handler.go）
```
客户端请求 → 参数验证 → 调用 Business 层 → 返回结果
```

**详细步骤**：
- **接收请求**：解析 HTTP/gRPC 请求，提取 `CreateModelRequest` 参数
- **参数验证**：验证必填字段、格式规范、业务规则
- **权限检查**：验证用户是否有创建模型的权限
- **调用业务层**：调用 `business.CreateModel()` 执行核心逻辑
- **结果处理**：格式化返回结果，处理错误情况
- **日志记录**：记录操作日志和性能指标

#### 2. Business 层处理（model.go）
```
事务开始 → 创建模型 → 创建版本 → 创建版本源 → 提交事务
```

**详细步骤**：
- **事务管理**：开启数据库事务，确保数据一致性
- **数据转换**：将 API 对象转换为 Domain 实体
- **模型创建**：调用 Repository 创建模型记录
- **版本创建**：创建关联的首个版本记录
- **版本源创建**：如果是外部导入，创建版本源记录
- **状态设置**：根据导入方法设置初始状态
- **事务提交**：所有操作成功后提交事务
- **异常处理**：任何步骤失败都会回滚事务

#### 3. Repository 层处理（model_repo_impl.go）
```
数据验证 → SQL 执行 → 结果返回
```

**详细步骤**：
- **参数校验**：验证传入的实体对象
- **唯一性检查**：检查模型名称是否已存在
- **数据插入**：执行 INSERT SQL 语句
- **关联处理**：处理外键关联和索引
- **错误处理**：捕获数据库异常，转换为业务错误
- **日志记录**：记录 SQL 执行日志

#### 4. 完整流程图
```
┌─────────────┐    ┌──────────────┐    ┌───────────────┐    ┌──────────────┐
│ 客户端请求   │───▶│ Service 层   │───▶│ Business 层   │───▶│ Repository 层│
│ (API调用)   │    │ 参数验证     │    │ 业务逻辑      │    │ 数据持久化   │
└─────────────┘    │ 权限检查     │    │ 事务管理      │    │ SQL执行      │
                   │ 结果格式化   │    │ 状态管理      │    │ 错误处理     │
                   └──────────────┘    └───────────────┘    └──────────────┘
                          │                     │                     │
                          ▼                     ▼                     ▼
                   ┌──────────────┐    ┌───────────────┐    ┌──────────────┐
                   │ HTTP响应     │    │ 业务规则验证   │    │ 数据库操作   │
                   │ 错误处理     │    │ 数据转换      │    │ 事务处理     │
                   │ 日志记录     │    │ 异常处理      │    │ 连接管理     │
                   └──────────────┘    └───────────────┘    └──────────────┘
```

### 关键业务规则

1. **原子性保证**：模型和首个版本的创建必须在同一个事务中完成
2. **状态一致性**：模型状态必须与版本状态保持一致
3. **唯一性约束**：同一用户/项目下模型名称不能重复
4. **权限验证**：创建者必须有对应的创建权限
5. **数据完整性**：所有必填字段必须提供有效值
6. **Manual Upload验证**：手动上传场景下，`upload_estimated_size` 必须大于0，`upload_model_id` 必须存在且不为空

### 错误处理策略

1. **分层错误处理**：每层负责处理自己领域的错误
2. **事务回滚**：任何步骤失败都会触发完整的事务回滚
3. **错误传播**：底层错误会被包装后向上传播
4. **用户友好**：向用户返回可理解的错误信息
5. **日志记录**：详细记录错误上下文用于调试

### 版本导入流程
1. **选择导入方法**：
   - **DOWNLOAD**：从外部平台下载
   - **MANUAL_UPLOAD**：手动复制文件，需要提供预估大小和模型ID
   - **SAVE_AS**：从现有版本另存为
2. **创建版本源记录**：记录来源信息和下载状态
3. **参数验证**：
   - **DOWNLOAD**：
     - 验证 `source_website` 和 `source_model_id` 必须存在（在模型信息中设置）
     - 验证 `source_version` 字段：如果设置，必须是有效的版本标识符格式；如果不设置，worker 会自动获取最新版本
     - **注意**：`source_version` 不能用于 `SAVE_AS` 和 `MANUAL_UPLOAD` 方法（验证时会报错）
   - **MANUAL_UPLOAD**：
     - 验证 `upload_estimated_size` 必须大于0
     - 验证 `upload_model_id` 必须存在且不为空
     - 验证 `source_version` 必须为空（不允许设置）
   - **SAVE_AS**：
     - 验证 `saveas_storage_path` 必须存在
     - 验证 `source_version` 必须为空（不允许设置）
4. **执行导入操作**：根据方法执行相应的导入逻辑
5. **文件处理**：验证文件完整性，生成校验和
6. **更新状态**：导入完成后更新版本和源的状态
7. **通知完成**：通过作业状态更新接口通知结果

**source_version 使用说明**：
- **DOWNLOAD 方法**：
  - 可以设置 `source_version` 指定要下载的具体版本（如分支名、标签或 commit hash）
  - 如果不设置 `source_version`，系统会自动获取外部平台的最新版本
  - 示例：`"source_version": "main"` 或 `"source_version": "v1.0"` 或 `"source_version": "abc123def456"`
- **SAVE_AS 方法**：
  - 不允许设置 `source_version`（验证时会返回错误：`"source_version should be empty for save-as import method"`）
- **MANUAL_UPLOAD 方法**：
  - 不允许设置 `source_version`（验证时会返回错误：`"source_version should be empty for manual upload import method"`）

### 模型分享流程
1. **验证权限**：检查用户是否有分享权限
2. **创建新模型**：在目标范围内创建新的模型记录
3. **复制版本**：创建新的版本记录，复制文件引用
4. **设置权限**：根据分享范围设置访问权限
5. **返回结果**：返回新创建的模型和版本 ID

## 设计特点

### 1. 多层次的权限控制
- **平台级**：内置模型，全平台可见
- **组织级**：组织内共享
- **项目级**：项目内使用
- **个人级**：个人私有

### 2. 灵活的导入机制
- **外部下载**：支持主流模型平台的自动下载
- **手动复制**：支持本地文件的手动导入，需要提供预估大小和模型ID标识
- **另存为**：支持从现有版本创建新版本

### 3. 完善的状态管理
- **模型状态**：已创建、已分配、导入中、可用、不可用、正在删除
- **版本状态**：已创建、已分配、导入中、可用、不可用、正在删除
- **版本源状态**：已创建、待处理、运行中、已完成、已取消、失败、正在删除
- **状态流转**：
  - 模型/版本：CREATED → ALLOCATED → IMPORTING → AVAILABLE / UNAVAILABLE → DELETING
  - 版本源：CREATED → PENDING → RUNNING → COMPLETED / CANCELED / FAILED → DELETING

### 4. 丰富的元数据支持
- **技术规格**：针对不同模型类型的专门参数
- **扩展信息**：使用 Struct 支持任意扩展字段
- **文件信息**：详细的文件列表和校验信息

### 5. 强类型验证
- **格式验证**：使用正则表达式确保数据格式正确
- **长度限制**：防止数据过长影响性能
- **枚举约束**：确保状态值的一致性
- **业务规则**：实现复杂的业务逻辑验证

## 使用建议

### 1. 模型命名规范
- 使用有意义的名称，支持中文描述
- 避免特殊字符，使用标准的命名格式
- 考虑版本管理，名称应具有可扩展性

### 2. 版本管理策略
- 使用语义化版本号（如 v1.0、v1.1）
- 为每个版本提供详细的描述和 README
- 及时清理不再使用的旧版本

### 3. 权限设计
- 合理设置模型的拥有者类型
- 使用分享功能实现跨组织协作
- 定期审查和清理权限设置

### 4. 性能优化

#### 查询优化
- 使用分页查询避免一次性加载大量数据
- 合理使用过滤条件减少不必要的数据传输
- 根据需要选择是否包含版本列表

#### 数据库索引优化
- **软删除索引**：所有表都建立了 `deleted_at` 索引，优化软删除过滤性能
- **多租户索引**：为 `cluster_id`、`organization_id`、`project_id` 建立索引，支持高效的多租户查询
- **拥有者索引**：为 `owner_id` 和 `owner_type` 建立索引，优化按拥有者过滤的查询
- **状态索引**：为模型和版本的 `state` 字段建立索引，支持快速状态过滤
- **框架索引**：使用 GIN 索引支持 `frameworks` 数组的高效包含查询
- **标签索引**：使用 GIN 索引支持 `tags` 数组的高效包含查询，支持多值过滤
- **复合索引**：为常用的查询组合建立复合索引，如 `(model_id, state, deleted_at)`
- **外键索引**：为所有外键关系建立索引，优化关联查询性能

### 5. 错误处理
- 充分利用验证规则进行前端校验
- 处理异步导入任务的状态变化
- 实现重试机制处理网络异常

## 扩展性考虑

### 1. 新模型类型支持
- 枚举设计支持新增模型类型
- ModelSpecs 结构可扩展新的技术参数
- 使用 extra_info 字段支持临时扩展

### 2. 新来源平台支持
- SourceWebsite 枚举可新增平台类型
- 版本源结构支持不同平台的特殊需求
- 导入逻辑可插件化扩展

### 3. 新功能集成
- 预留的扩展字段支持新功能开发
- 内部 API 设计支持系统集成
- 状态机设计支持复杂的业务流程

## 代码注释规范

### 注释标准

为了提高代码的可维护性和可读性，模型仓库的所有代码都遵循统一的注释规范：

#### 1. 结构体注释
- **业务说明**：描述结构体的业务用途和应用场景
- **设计特点**：说明结构体的设计理念和特殊考虑
- **使用方式**：提供使用示例和最佳实践
- **字段说明**：详细解释每个字段的含义和约束

#### 2. 方法注释
- **功能描述**：清晰说明方法的主要功能
- **业务流程**：描述方法内部的业务逻辑步骤
- **参数说明**：详细说明每个参数的类型、含义和约束
- **返回值说明**：说明返回值的类型、含义和可能的状态
- **注意事项**：提醒使用者需要注意的特殊情况
- **错误处理**：说明可能出现的错误和处理方式

#### 3. 代码块注释
- **步骤说明**：为复杂的业务逻辑提供分步注释
- **关键操作**：标注重要的数据库操作、状态变更等
- **异常处理**：说明异常情况的处理逻辑
- **性能考虑**：标注性能敏感的代码段

### 维护指南

#### 1. 注释更新原则
- **同步更新**：代码变更时必须同步更新相关注释
- **准确性**：确保注释内容与实际代码逻辑一致
- **完整性**：新增的方法和结构体必须添加完整注释
- **清晰性**：使用简洁明了的语言，避免歧义

#### 2. 代码审查要求
- **注释检查**：代码审查时必须检查注释的完整性和准确性
- **规范遵循**：确保注释格式符合团队规范
- **业务理解**：注释应该帮助审查者理解业务逻辑

#### 3. 文档同步
- **API 文档**：API 变更时同步更新本文档
- **架构文档**：架构调整时更新相关设计说明
- **流程图**：业务流程变更时更新流程图

---

## 文档版本信息

本文档基于模型仓库 v2 版本编写，涵盖以下内容：

### Protobuf API 定义
- `types.proto`：枚举定义、核心消息定义、模型规格定义和可复用信息结构体
- `messages.proto`：API 请求和响应消息定义
- `service.proto`：gRPC 服务定义和 HTTP 路由配置

### 代码实现架构
- `service/model_handler.go`：Service 层接口处理
- `business/model.go`：Business 层业务逻辑
- `repo/model_repo_impl.go`：Repository 层数据访问
- `domain/model_revision.go`：Domain 层实体定义
- `api/model.go`：API 层数据传输对象

### 文件位置
```
proto/aipilot/v2/platformcenter/modelrepo/
├── types.proto
├── messages.proto
└── service.proto

internal/platformcenter/modelrepo/
├── api/
│   └── model.go
├── service/
│   └── model_handler.go
├── business/
│   └── model.go
├── repo/
│   └── model_repo_impl.go
└── domain/
    └── model_revision.go
```

### 更新记录
- **v2.16**：为批量删除模型和版本接口添加 `force` 参数和 in-use 检查功能；当 `force=false`（默认）时，先检查所有模型/版本是否正在被任务使用，如果有任何一个 in-use，返回失败并列出所有 in-use 的项，不删除任何内容（全有或全无原则，保证原子性）；当 `force=true` 时，跳过 in-use 检查，强制删除所有内容；添加 JobManagerClient 集成，实现 CheckModelInUse 和 CheckRevisionInUse 方法；检查范围包括 TRAINING、INFER、BATCH_INFER、TRAINING_FT 等任务类型；更新相关文档和测试用例
- **v2.15**：为 `ListModels` 和 `ListModelsInStatistics` 接口添加管理模式支持；管理模式下的权限检查使用 `ResolveAdminScope` 获取用户管理权限范围，确保用户只能看到自己有管理权限的项目/组织的模型；更新 `GetModelStatistics` 接口支持管理模式
- **v2.14**：增强 `checkOrgUnitActive` 函数支持管理模式和平台模型；添加 `inManagementMode` 参数，管理模式时跳过组织/项目活跃状态检查；当组织ID和项目ID都为空时（平台模型场景）自动跳过检查；简化所有调用方代码，移除重复的条件判断；采用提前返回（Guard Clauses）模式优化代码结构
- **v2.13**：修复 `CheckModelBelongsTo` 在管理模式下的归属检查问题；在管理模式下（`inManagementMode=true`）直接跳过所有归属检查，因为管理模式下 `org/project UUID` 可能为空；简化 `checkOwnerBelonging` 函数，移除 `inManagementMode` 参数，因为该函数只在非管理模式下被调用
- **v2.12**：增强 `checkUserMembership` 函数支持管理模式；添加 `inManagementMode` 参数，管理模式时跳过快速关系检查（因为管理模式 org/project id 可能缺失），实际的权限控制由业务层的权限检查函数来控制；更新所有16个权限检查函数和17个服务接口处理函数以支持管理模式；特别优化 `checkListModelRevisionsPermissions` 和 `checkGetModelRevisionPermissions`，允许非管理模式时 org/project UUID 为空（支持平台/组织级别访问）
- **v2.11**：将模型标签字段从单值 `tag` 改为数组类型 `tags`，支持多个标签（最多20个，每个最大100字符）；更新 `ListModels` 和 `ListModelsInStatistics` 接口支持 `tags` 多值过滤；在数据库中添加 `tags` 字段的 GIN 索引以优化查询性能；更新相关文档说明
- **v2.10**：统一 `ListModels` 和 `ListModelsInStatistics` 的输入输出格式，移除 `ListModelsInStatisticsRequest` 消息定义，直接复用 `ListModelsRequest`；移除 `GetModelStatistics` 和 `ListModelsInStatistics` 的 `scope` 和 `scope_id` 参数，改为通过 header 中的用户信息和权限相关字段确定统计范围；更新相关文档说明
- **v2.9**：新增Business层权限检查架构文档，详细说明基于模型所有权类型的细粒度权限控制机制，包括核心权限检查函数、权限检查逻辑和权限检查特点；完善Business层职责描述
- **v2.8**：重新命名权限检查模式，使用更准确的业务含义：项目级模式、平台级模式、组织级模式、管理员模式、服务密钥模式；更新接口权限分类表格和权限检查函数分类
- **v2.7**：修正Service层权限检查架构文档，根据实际代码实现更新权限检查实现策略、架构图和流程说明；明确采用包装函数模式而非混合方案
- **v2.6**：新增Service层权限检查架构文档，详细说明权限检查设计原则、权限检查模式、接口权限分类、最佳实践和安全考虑；完善权限检查流程和实现细节
- **v2.5**：移除DeleteWithScope和BatchGetModelRevisionQuotaUsages的HTTP路由，将其标记为内部gRPC接口；更新相关文档说明
- **v2.4**：补全API接口文档，新增所有gRPC接口定义和HTTP路由映射；新增批量查询模型版本信息接口；完善内部管理接口文档；清理废弃的DeleteProjectModels和DeleteUserModelsInProjects接口
- **v2.3**：新增模型版本配额占用情况查询接口；新增版本状态 `REVISION_ALLOCATED` 和 `REVISION_DELETING`；更新数据库约束支持新状态；添加 localfvt 测试用例
- **v2.2**：新增版本README更新接口、用户模型删除接口、模型单元查询接口；增强RevisionInfo支持另存为存储路径；JobStatus新增文件总大小字段；移除UpdateModelInfo中的README字段
- **v2.1**：添加详细的代码注释和架构说明
- **v2.0**：初始版本，包含 API 设计和业务流程

如有更新请及时同步文档内容。