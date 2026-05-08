# 万悟（WanWu）平台架构分析

> 项目仓库：`github.com/UnicomAI/wanwu` | Go 1.24 + Vue 2

---

## 一、整体架构概览

万悟平台是一个 **AI 中台产品**，采用**前后端分离 + Go 微服务**架构，通过 Nginx 统一对外暴露，后端各服务间通过 **gRPC** 通信，与外部 AI 推理服务则通过 **OpenAI 兼容 HTTP API** 对接。

```mermaid
graph TB
    subgraph 用户侧
        Browser["浏览器 / 外部 API 调用方"]
    end

    subgraph Nginx["Nginx（前端镜像 · 端口 8081）"]
        Static["静态文件 Vue SPA"]
        Proxy["反向代理 /v1, /openapi, /minio 等"]
    end

    Browser --> Nginx

    subgraph GoBackend["Go 后端（同一镜像，多进程）"]
        BFF["bff-service :6668\n（API 网关 / 聚合层）"]
        IAM["iam-service :8888\n（身份认证）"]
        Model["model-service :8989\n（模型管理）"]
        Knowledge["knowledge-service :8889\n（知识库）"]
        Assistant["assistant-service :8890\n（智能助手）"]
        Agent["agent-service :8990\n（Agent 引擎）"]
        RAGSvc["rag-service :9640\n（RAG 协调）"]
        MCP["mcp-service :9898\n（MCP 工具）"]
        App["app-service :9988\n（应用空间）"]
        Operate["operate-service :9797\n（运营统计）"]
    end

    Proxy --> BFF
    BFF <-->|gRPC| IAM
    BFF <-->|gRPC| Model
    BFF <-->|gRPC| Knowledge
    BFF <-->|gRPC| Assistant
    BFF <-->|gRPC| Agent
    BFF <-->|gRPC| RAGSvc
    BFF <-->|gRPC| MCP
    BFF <-->|gRPC| App
    BFF <-->|gRPC| Operate

    subgraph Python服务
        RAGCore["rag-wanwu（Python）\n文档解析 / 向量检索\n:8613/:8681/:10891"]
        Callback["callback-wanwu（Python）\n文件生成 / URL转Base64\n:8669"]
        Workflow["workflow-wanwu（Go）\n工作流引擎\n:8998/:8999"]
    end

    BFF <-->|HTTP| RAGCore
    BFF <-->|HTTP| Callback
    BFF <-->|HTTP| Workflow
    Agent <-->|HTTP| Workflow

    subgraph 中间件
        MySQL[("MySQL\n主数据库")]
        Redis[("Redis\n缓存/会话")]
        MinIO[("MinIO\n对象存储")]
        Kafka[("Kafka\n消息队列")]
        ES[("Elasticsearch\n全文检索")]
    end

    GoBackend --> MySQL
    GoBackend --> Redis
    GoBackend --> MinIO
    Knowledge --> Kafka
    RAGCore --> Kafka
    RAGCore --> ES
    Assistant --> ES

    subgraph 外部AI
        LLM["外部 LLM 推理服务\n（OpenAI 兼容 API）"]
    end

    BFF -->|HTTP OpenAI API| LLM
```

---

## 二、前端技术栈

### 核心框架

| 技术 | 版本 | 用途 |
|------|------|------|
| **Vue 2** | 2.6.x | 核心 UI 框架 |
| **Vue Router 3** | 3.2.x | 客户端路由 |
| **Vuex 3** | 3.4.x | 全局状态管理（+ vuex-persist 持久化） |
| **Element UI** | 2.15.x | 企业级 UI 组件库 |
| **Vue CLI** | 5.0.x | 脚手架与 Webpack 构建 |
| **Vue I18n** | 8.28.x | 国际化（中/英/繁体） |

### 关键能力库

| 库 | 用途 |
|----|------|
| `@antv/x6` + `@antv/g6` | 工作流可视化编辑器（节点/连线图） |
| `@antv/layout` | 图布局算法 |
| `monaco-editor` | 内嵌代码编辑器（代码节点） |
| `markdown-it` + `highlight.js` + `katex` | Markdown 渲染 + 数学公式 |
| `@microsoft/fetch-event-source` | SSE（Server-Sent Events）流式消息接收 |
| `echarts` | 统计图表（运营看板） |
| `@wangeditor/editor` | 富文本编辑器 |
| `@vue-office/*` | docx / xlsx / pptx 文件预览 |
| `axios` | HTTP 请求 |
| `crypto-js` | 前端加密 |
| `qiankun` | 微前端框架（预留/注释中） |
| `mammoth` | Word 文档转 HTML |
| `xlsx` | Excel 读写 |

### 前端目录结构

```
web/src/
├── main.js          # 应用入口，注册插件
├── App.vue          # 根组件
├── router/          # 路由 & 权限守卫
├── store/           # Vuex 状态管理
├── lang/            # i18n 语言包
├── api/             # HTTP API 调用封装
├── sse/             # SSE 流式消息客户端
├── components/      # 全局通用组件
├── views/           # 页面视图（26个模块）
│   ├── agent/           # Agent 配置
│   ├── aiAssistant/     # AI 智能助手对话
│   ├── appSpace/        # 应用空间
│   ├── workflowNew/     # 工作流设计器
│   ├── knowledge/       # 知识库管理
│   ├── modelAccess/     # 模型接入管理
│   ├── statisticsDashboard/ # 运营统计
│   ├── safety/          # 内容安全
│   ├── permission/      # 权限管理
│   └── ...（共 26 个页面模块）
├── mixins/          # Vue mixin 复用逻辑
├── utils/           # 工具函数
└── style/           # 全局 SCSS 样式
```

### SSE 流式通信

前端通过 `src/sse/` 模块处理 SSE 流，配合 `@microsoft/fetch-event-source` 实现：
- 支持 POST 请求触发 SSE（解决浏览器原生 EventSource 只支持 GET 的限制）
- 处理 AI 对话的流式 Token 输出
- 处理 Agent 子会话嵌套消息流（父子 session 递归渲染）

---

## 三、后端技术栈

### 语言与框架

| 技术 | 版本 | 用途 |
|------|------|------|
| **Go** | 1.24 | 主后端语言 |
| **Gin** | 1.10.x | HTTP Web 框架（BFF 层） |
| **gRPC** | 1.67.x | 微服务间 RPC 通信 |
| **Protocol Buffers** | v3 | 服务接口定义 |
| **GORM** | 1.25.x | ORM 框架 |
| **Viper** | 1.20.x | 配置管理 |
| **Zap** | 1.27.x | 结构化日志 |
| **Swag** | 1.16.x | Swagger API 文档生成 |

### AI / Agent 核心库

| 库 | 用途 |
|----|------|
| `cloudwego/eino` | 字节跳动开源 AI 应用框架（LLM 编排） |
| `cloudwego/eino-ext/model/openai` | OpenAI 兼容模型接入 |
| `cloudwego/eino-ext/tool/mcp` | MCP 工具集成 |
| `ThinkInAIXYZ/go-mcp` | MCP 协议 Go 实现 |
| `mark3labs/mcp-go` | MCP Go SDK |
| `ag-ui-protocol/ag-ui` | AG-UI 协议（Agent 流式 UI 更新） |
| `meguminnnnnnnnn/go-openai` | OpenAI API 客户端 |
| `coze-dev/cozeloop-go` | CozeLoop 可观测性回调 |

### 数据访问层

| 库 | 用途 |
|----|------|
| `gorm.io/driver/mysql` | MySQL 驱动 |
| `gorm.io/driver/postgres` | PostgreSQL 驱动 |
| `gorm.io/driver/sqlserver` | SQL Server 驱动（可选） |
| `glebarez/sqlite` | SQLite（测试/嵌入） |
| `go-sql-driver/mysql` | 底层 MySQL 驱动 |
| `jackc/pgx/v5` | PostgreSQL 底层驱动 |
| `redis/go-redis/v9` | Redis 客户端 |
| `minio/minio-go/v7` | MinIO 对象存储 SDK |
| `IBM/sarama` | Kafka Go 客户端 |
| `elastic/go-elasticsearch/v8` | Elasticsearch 客户端 |

### 其他核心工具库

| 库 | 用途 |
|----|------|
| `casbin/casbin/v2` | RBAC 权限控制 |
| `bwmarrin/snowflake` | 雪花 ID 生成 |
| `gorilla/websocket` | WebSocket 支持 |
| `gin-contrib/sse` | Gin SSE 中间件 |
| `robfig/cron/v3` | 定时任务 |
| `go-resty/resty/v2` | HTTP 客户端 |
| `yuin/goldmark` | Markdown 解析 |
| `mojocn/base64Captcha` | 验证码生成 |
| `xuri/excelize/v2` | Excel 文件生成 |
| `samber/lo` | 函数式工具库 |
| `gromitlee/access` | 访问控制 |
| `joho/godotenv` | .env 文件加载 |
| `dgrijalva/jwt-go` | JWT 签发/验证 |
| `gomail.v2` | 邮件发送（注册/重置密码） |

---

## 四、微服务拆分详解

所有 Go 微服务共享**同一 Docker 镜像**（`Dockerfile.backend` 多阶段构建），以不同的启动命令运行。

```mermaid
graph LR
    subgraph "BFF 聚合层"
        BFF["bff-service\n:6668\nGin HTTP Server\n对外 REST API + SSE"]
    end

    subgraph "业务微服务（gRPC）"
        IAM["iam-service :8888\n用户/组织/角色\nJWT/OAuth/邮箱注册\nSMTP邮件"]
        Model["model-service :8989\n模型厂商管理\n模型接入配置\n多协议支持"]
        Knowledge["knowledge-service :8889\n知识库 CRUD\n文档管理\nKafka异步处理"]
        RAGSvc["rag-service :9640\nRAG检索配置\n与Python rag协调"]
        Assistant["assistant-service :8890\n智能助手配置\nES全文检索"]
        Agent["agent-service :8990\nAgent执行引擎\n工具调用\nMCP客户端\n单/多Agent"]
        MCP["mcp-service :9898\nMCP Server管理\nMCP工具广场"]
        App["app-service :9988\n应用发布\n应用版本管理\nApp OpenAPI"]
        Operate["operate-service :9797\n运营统计\nAPI Key使用量\n模型调用统计"]
    end

    BFF --> IAM
    BFF --> Model
    BFF --> Knowledge
    BFF --> RAGSvc
    BFF --> Assistant
    BFF --> Agent
    BFF --> MCP
    BFF --> App
    BFF --> Operate
```

### 各服务职责

| 服务 | 端口 | 核心职责 | 主要依赖 |
|------|------|---------|---------|
| **bff-service** | 6668 | API 聚合网关、JWT 鉴权、SSE 转发、Callback 路由、OpenAPI 对外暴露 | Redis, MinIO |
| **iam-service** | 8888 | 用户注册登录、组织管理、角色权限(Casbin)、OAuth2.0、邮箱验证码 | MySQL, Redis, SMTP |
| **model-service** | 8989 | 模型厂商/模型配置 CRUD、模型标签、模型体验 | MySQL, Redis |
| **knowledge-service** | 8889 | 知识库创建管理、文档上传解析调度、分词/QA/关键词/标签子模块、权限控制 | MySQL, Redis, MinIO, Kafka |
| **rag-service** | 9640 | RAG 检索策略配置（稀疏/稠密/混合）、与 Python rag-core 协作 | MySQL, Redis |
| **assistant-service** | 8890 | AI 助手配置（绑定模型/知识库/工具）、对话历史、ES 搜索集成 | MySQL, Redis, MinIO, ES |
| **agent-service** | 8990 | Agent 对话执行、工具调用编排、MCP 工具集成、单/多 Agent 模式、Eino 框架 | MinIO |
| **mcp-service** | 9898 | MCP Server 注册管理、MCP 工具广场、SSE/HTTP 双协议 MCP | MySQL, Redis |
| **app-service** | 9988 | 应用空间（AppSpace）管理、应用发布/版本控制、App OpenAPI | MySQL, Redis, MinIO |
| **operate-service** | 9797 | 使用量统计、API Key 管理与计量、模型调用报表 | MySQL |

---

## 五、Python 微服务

### rag-wanwu（独立镜像）

- **技术栈**：Python + FastAPI/Gunicorn
- **核心功能**：
  - 文档解析（PDF、Word、PPT、Excel 等格式）
  - 文本向量化（Embedding）
  - ES 向量/全文混合检索
  - Kafka 消费文档处理任务
  - 图谱 RAG（graph/data）
- **对外端口**：`:8613`（向量服务）、`:8681`（文档解析）、`:10891`（图谱）、`:15000`

### callback-wanwu（独立镜像）

- **技术栈**：Python + Gunicorn（多进程，2 worker × 4 线程）
- **核心功能**：
  - 文件生成（Word/PDF/Excel 格式输出）
  - URL 转 Base64（供工作流图片处理）
  - 回调各下游 bff-service 接口
- **对外端口**：`:8669`

---

## 六、工作流引擎（workflow-wanwu）

- **技术栈**：Go（独立镜像，非本仓库代码）
- **架构模式**：独立工作流编排引擎，通过 Callback 机制与 bff-service 双向通信
- **能力**：
  - 可视化节点编排（前端用 AntV X6 绘制）
  - 支持 LLM 节点、代码节点（Python/沙箱运行）、知识库节点、HTTP 节点
  - Chatflow（对话式工作流）
  - OpenAPI 运行模式
- **端口**：`:8998`（工作流执行）、`:8999`（Schema 查询）

---

## 七、API 层设计

BFF 采用 **Gin** 框架，路由分 4 组：

```
/v1/...          → 前端调用（JWT 鉴权）
/openapi/v1/...  → 对外开放 API（API Key 鉴权）
/callback/v1/... → 内部服务回调（Python rag/workflow 回调 bff）
/openurl/v1/...  → 公开无需鉴权 URL（Agent 分享链接等）
```

**Proto 定义**位于 `api/proto/` 和 `proto/`，通过 gRPC 代码生成确保类型安全。

---

## 八、数据库支持矩阵

GORM + 多驱动设计，支持以下数据库（通过环境变量 `DB_NAME` 切换）：

| 数据库 | 状态 | 说明 |
|-------|------|------|
| **MySQL** | 默认主选 | 开发/生产推荐 |
| **TiDB** | 支持 | MySQL 协议兼容 |
| **OceanBase** | 支持 | 企业级分布式 |
| **PostgreSQL** | 驱动已引入 | 可用 |
| **SQL Server** | 驱动已引入 | 可用 |

---

## 九、中间件依赖

```mermaid
graph LR
    subgraph 中间件
        MySQL[("MySQL\n结构化数据\n用户/模型/知识库等")]
        Redis[("Redis\n会话缓存\n限流/分布式锁\nSSE 消息暂存")]
        MinIO[("MinIO S3\n文件存储\n文档/图片/导出文件")]
        Kafka[("Kafka KRaft\n文档处理异步队列\n知识库索引任务")]
        ES[("Elasticsearch\n助手对话全文检索\nRAG 向量+稀疏检索")]
    end
```

| 中间件 | 用途 | 哪些服务使用 |
|-------|------|------------|
| MySQL | 主业务数据持久化 | 除 agent-service 外全部 |
| Redis | 缓存、JWT Token 黑名单、验证码、限流 | bff, iam, model, knowledge, rag, assistant, mcp, app |
| MinIO | 文档、图片、导出文件存储 | bff, knowledge, assistant, agent, app, rag |
| Kafka | 知识库文档解析异步处理 | knowledge-service → rag-wanwu |
| Elasticsearch | 助手全文检索 + RAG 向量/混合检索 | assistant-service, rag-wanwu |

---

## 十、通信协议总结

| 链路 | 协议 | 说明 |
|------|------|------|
| 浏览器 → Nginx | HTTPS | 由运维层配置 TLS |
| Nginx → bff-service | HTTP | 内网反代 |
| 前端 → bff-service（对话） | **HTTP SSE** | `@microsoft/fetch-event-source` POST+SSE |
| bff-service → Go 微服务 | **gRPC (HTTP/2)** | Proto 定义，强类型 |
| bff-service → Python 服务 | **REST HTTP** | go-resty 调用 |
| bff-service → 外部 LLM | **OpenAI 兼容 HTTP API** | 流式 SSE |
| knowledge ↔ rag | **Kafka** | 异步消息，解耦文档处理 |
| Agent → MCP 工具 | **MCP 协议（SSE/HTTP）** | go-mcp / mark3labs/mcp-go |

---

## 十一、部署架构

```
外部用户
    │ HTTPS
    ▼
Nginx (wanwu-frontend 镜像)
    │ 静态文件 + 反向代理
    ├─→ /v1/*         → bff-service:6668
    ├─→ /openapi/*    → bff-service:6668
    ├─→ /minio/*      → MinIO:9000
    └─→ /workflow/*   → workflow-wanwu:8998

bff-service (wanwu-backend 镜像)
    ├─→ iam-service:8888       (gRPC)
    ├─→ model-service:8989     (gRPC)
    ├─→ knowledge-service:8889 (gRPC)
    ├─→ rag-service:9640       (gRPC)
    ├─→ assistant-service:8890 (gRPC)
    ├─→ agent-service:8990     (gRPC)
    ├─→ mcp-service:9898       (gRPC)
    ├─→ app-service:9988       (gRPC)
    ├─→ operate-service:9797   (gRPC)
    ├─→ rag-wanwu:8681         (HTTP)
    ├─→ callback-wanwu:8669    (HTTP)
    └─→ workflow-wanwu:8998    (HTTP)
```

### 镜像体系

| 镜像 | 内容 |
|------|------|
| `wanwu-frontend` | Nginx + Vue SPA 静态文件 |
| `wanwu-backend` | 所有 Go 微服务二进制（单镜像多进程） |
| `wanwu-rag` | Python rag-wanwu 服务 |
| `wanwu-callback` | Python callback-wanwu 服务 |
| `wanwu-workflow` | Go workflow-wanwu（外部仓库） |

---

## 十二、代码组织规范

后端遵循 **DDD 分层**，每个微服务内部结构一致：

```
internal/<service-name>/
├── config/     # 配置读取（Viper）
├── model/      # 数据模型（GORM Entity）
├── server/     # 启动入口（HTTP/gRPC Server）
│   └── http/handler/
│       ├── router/v1/    # v1 路由注册
│       ├── router/openapi/
│       ├── router/callback/
│       └── v1/           # Handler 实现
├── service/    # 业务逻辑层（最厚，85+ 文件）
└── pkg/        # 服务私有工具包
```

`pkg/` 目录存放跨服务共用工具（日志、gRPC 客户端池、Gin 工具、MinIO 封装等）。

---

## 十三、核心功能模块

| 模块 | 技术亮点 |
|------|---------|
| **Agent 引擎** | 基于 Eino 框架，支持单 Agent / 多 Agent（ReAct/Plan-Execute），集成 MCP 工具协议 |
| **RAG 知识库** | 多路检索（稀疏 BM25 + 稠密向量 + 混合），Kafka 异步文档处理流水线，ES 存储 |
| **工作流** | AntV X6 可视化编排，代码节点沙箱执行（Python），支持 Chatflow |
| **流式对话** | SSE 多层嵌套（助手/Agent/工作流三种场景），前端自研 SSE 解析器 |
| **多数据库** | GORM 多驱动，支持 MySQL/TiDB/OceanBase/PG，企业级容灾能力 |
| **权限体系** | Casbin RBAC，组织/角色/用户三级，API Key 粒度的访问控制 |
| **内容安全** | 独立 safety-service 接入，覆盖对话输入/输出审核 |
| **可观测性** | CozeLoop 回调集成，OpenTelemetry Trace |
