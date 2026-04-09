# AI 平台后端

## 项目简介
本项目是 AI 平台的后端服务，基于 Go 语言开发，使用 Protobuf 进行接口定义，支持在 Linux 和 macOS 系统上构建和测试。平台提供完整的 AI 模型管理、训练、推理、数据集管理等功能。

## 环境要求

### 必备工具
- **Go 1.25+**：核心编译环境
- **Python 3.9+**：功能测试依赖
- **golangci-lint v2**：代码静态检查
- **buf**：Protobuf 生成工具
- **Git**：版本控制
- **Docker**：容器化部署
- **PostgreSQL 12+**：数据库服务（用于生产环境）

### 可选工具
- **PostgreSQL Client**：数据库客户端工具
- **Redis**：缓存服务（用于生产环境）

## 快速开始

### 1. 克隆仓库
```bash
git clone ssh://git@gitlab.bjuci.io:222/ai-platform/platform-be.git
cd platform-be
```

### 2. 安装依赖
```bash
make deps  # 更新Go依赖并生成Protobuf文件

make fvt-deps # 安装localfvt需要的pytest测试依赖(带缓存优化)

make tools # 安装代码检查及编译相关的额外Go工具（可选，如grpc-health-probe等）
```

### 3. 构建二进制文件
```bash
make cmd  # 编译所有组件
```

### 4. 打包部署文件
```bash
make pack_bins  # 生成部署包(output/bins.tar)
```

## 数据库部署

### 数据库要求
- **PostgreSQL 12+**：推荐使用 PostgreSQL 13 或更高版本
- **数据库名称**：`ai_platform`（可自定义）
- **用户权限**：需要 CREATE、INSERT、UPDATE、DELETE 权限

### 部署方式

#### 方式一：自动部署（推荐）
使用提供的部署脚本自动完成数据库初始化：

```bash
# 设置数据库连接参数
export DB_HOST=localhost
export DB_PORT=5432
export DB_NAME=ai_platform
export DB_USER=postgres
export DB_PASSWORD=your_password

# 执行自动部署
cd deploy/platform
./deploy_manual.sh
```

#### 方式二：Docker 部署
使用 Docker 快速启动 PostgreSQL 环境：

```bash
# 启动 PostgreSQL 容器
docker run --name ai-platform-db \
  -e POSTGRES_DB=ai_platform \
  -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=your_password \
  -p 5432:5432 \
  -d hub.bjuci.io/ai-platform/aipilot-postgresql:16-amd64

# 等待数据库启动后执行部署
sleep 10
export DB_HOST=localhost
export DB_PORT=5432
export DB_NAME=ai_platform
export DB_USER=postgres
export DB_PASSWORD=your_password
cd deploy/platform
./deploy_manual.sh
```

### 数据库结构说明

| 目录 | 用途 | 执行时机 |
|------|------|----------|
| `deploy/platform/schema/` | 数据库表结构定义 | 系统初始化时 |
| `deploy/platform/init/` | 系统初始化数据 | 表结构创建后 |
| `deploy/platform/testdata/` | 测试环境数据 | 功能测试时 |

报表数据库文件存放于 `deploy/reportdb/`，结构与上述相似。

### 部署验证
部署完成后，验证关键表是否创建成功：

```sql
-- 连接到数据库
psql -h localhost -U postgres -d ai_platform

-- 检查表是否存在
\dt

-- 检查关键表的数据
SELECT COUNT(*) FROM users;
SELECT COUNT(*) FROM organizations;
SELECT COUNT(*) FROM projects;
```

## 测试指南

### 单元测试
```bash
make ut  # 运行所有单元测试
```

### 功能测试（FVT）

#### 安装测试依赖
```bash
make fvt-deps  # 创建虚拟环境并安装依赖
```

#### 测试类型

**冒烟测试**（推荐用于快速验证）：
```bash
make localfvt-smoke  # 编译、安装Python依赖并运行基础功能测试
```

**完整功能测试**（用于全面验证）：
```bash
make localfvt-all  # 编译、安装Python依赖并运行全部功能测试
```

**快速测试**（跳过构建步骤）：
```bash
make localfvt  # 跳过编译、安装Python依赖，仅运行冒烟测试
```

### 测试环境要求
- 已部署的数据库（包含测试数据）
- Redis 服务（用于缓存测试）
- 足够的系统资源（CPU、内存）

## 容器化部署

### Docker 构建

项目支持跨平台构建，可以在 macOS 或 Linux 上构建 amd64 和 arm64 架构的镜像。

```bash
# 构建当前平台镜像
make docker-build

# 构建指定架构镜像
make docker-build arch=amd64
make docker-build arch=arm64
```

**注意**：
- 构建时会自动为镜像打两个标签：
  - 版本标签：`<image-name>:<version>-<build_no>-<arch>`
  - 最新标签：`<image-name>:<version>-<arch>`
- 在 macOS 上构建时，会使用 amd64 的 builder 进行编译，但可以生成任意目标架构的镜像
- 需要 Docker Buildx 支持（Docker Desktop 和 OrbStack 默认已包含）
- 在 macOS 上构建时，需要先拉取目标架构的base镜像 `docker pull --platform=linux/amd64 hub.bjuci.io/common/aipilot-base:3.22`

### Docker 推送
```bash
# 推送到内部镜像仓库（需要先设置认证信息）
make docker-push arch=amd64 REGISTRY_USER=your_username REGISTRY_TOKEN=your_token

# 推送到指定仓库
make docker-push arch=amd64 REGISTRY_URL=hub.bjuci.io/my-project REGISTRY_USER=your_username REGISTRY_TOKEN=your_token
```

**注意**：推送时会同时推送版本标签和最新标签。

### 环境变量配置
```bash
# 镜像仓库配置（可选，默认为 hub.bjuci.io/dev）
export REGISTRY_URL=hub.bjuci.io/ai-platform  # 生产环境
# 或
export REGISTRY_URL=hub.bjuci.io/ai-platform-2.0  # 指定release

# 认证信息（推送时必需）
export REGISTRY_USER=your_username
export REGISTRY_TOKEN=your_token

# 构建配置（可选）
export VERSION=2.6.0
export BUILD_NO=123
```

## 开发指南

### 代码规范
项目使用以下工具进行代码质量检查：
- **golangci-lint**：Go 代码静态分析
- **gofumpt**：代码格式化
- **golines**：长行格式化

```bash
# 运行代码检查
make lint

# 自动修复格式问题
golangci-lint --fix
```

### 开发流程
```bash
# 本地开发全流程
make local  # lint + ut + 冒烟测试

# 提交前检查
make pre-pr  # ut + lint + 完整功能测试
```

### Protobuf 开发
```bash
# 重新生成 Protobuf 文件
make pbgen

# 检查 Protobuf 文件
make lint-protobuf
```

## 清理命令

| 命令                  | 功能说明                          |
|-----------------------|----------------------------------|
| `make clean`          | 清理所有生成文件                  |
| `make clean-build`    | 删除编译缓存和Protobuf生成文件    |
| `make clean-dist`     | 清除打包产物                      |
| `make clean-localfvt` | 清理功能测试生成文件              |

## Makefile 帮助系统
查看完整的 Makefile 命令帮助：
```bash
make help
```

### 常用命令摘要
| 命令          | 功能描述                          |
|---------------|----------------------------------|
| `local`       | 本地开发全流程（lint+ut+冒烟测试）|
| `tools`       | 安装编译/检查相关依赖工具         |
| `lint`        | 运行代码静态检查                  |
| `pbgen`       | 重新生成Protobuf文件             |
| `localfvt`    | 快速运行冒烟测试（不重新构建）    |
| `docker-build`| 构建Docker镜像                   |
| `docker-push` | 推送Docker镜像到仓库             |

## 目录结构说明
```
.
├── build/              # 构建脚本和Docker配置
│   ├── Dockerfile      # 容器镜像构建文件
│   └── package/        # 部署包配置
├── cmd/                # 主程序入口
│   ├── platformcenter/ # 平台中心服务
│   ├── jobmanager/     # 作业管理服务
│   ├── quotamanager/   # 配额管理服务
│   └── imageworker/    # 镜像工作服务
├── configs/            # 配置文件
├── deploy/             # 数据库部署脚本
│   └── platform/       # 平台数据库脚本
│       ├── schema/     # 表结构定义
│       ├── init/       # 初始化数据
│       ├── testdata/   # 测试数据
│       └── deploy_manual.sh # 自动部署脚本
│   └── reportdb/       # 报表数据库脚本
├── internal/           # 内部业务逻辑
│   ├── api/           # API 接口定义
│   ├── common/        # 公共组件
│   └── platformcenter/ # 平台中心业务逻辑
├── output/             # 构建输出目录
│   ├── bins.tar       # 二进制部署包
│   └── platform/      # 平台组件目录
├── proto/              # Protobuf 定义文件
├── test/               # 功能测试用例
└── requirements.txt    # Python 测试依赖
```

## 组件说明

### 核心服务
- **platformcenter**：平台中心服务，提供用户管理、项目管理等核心功能
- **jobmanager**：作业管理服务，负责训练、推理等任务的调度和管理
- **quotamanager**：配额管理服务，管理计算资源和存储配额
- **imageworker**：镜像工作服务，处理镜像构建和管理任务

### 主要功能模块
- **用户认证与授权**：基于 JWT 的身份认证和基于角色的访问控制
- **项目管理**：组织、项目、成员管理
- **模型管理**：模型版本管理、模型仓库
- **数据集管理**：数据集上传、预处理、版本管理
- **训练管理**：分布式训练任务管理
- **推理服务**：模型推理服务部署和管理
- **配额管理**：计算资源、存储资源配额管理

## 故障排除

### 常见问题

**1. 数据库连接失败**
```bash
# 检查数据库服务状态
systemctl status postgresql

# 检查连接参数
psql -h localhost -U postgres -d ai_platform
```

**2. 构建失败**
```bash
# 清理构建缓存
make clean-build

# 重新安装依赖
make deps
```

**3. 测试失败**
```bash
# 检查测试环境
make fvt-deps

# 运行单个测试
venv/bin/python -m pytest test/localfvt/platformcenter/test_user.py -v
```

**4. Docker 构建失败（TLS 证书错误）**
```bash
# 如果遇到 "certificate is not trusted" 错误，需要配置 insecure registry
# macOS (OrbStack/Docker Desktop):
# 1. 打开 Docker 设置
# 2. 进入 Settings → Docker → Insecure Registries
# 3. 添加 hub.bjuci.io
# 4. 重启 Docker

# 或者编辑 ~/.docker/daemon.json
{
  "insecure-registries": ["hub.bjuci.io"]
}
```

**5. Docker 跨平台构建问题**
```bash
# 确保 Docker Buildx 已启用
docker buildx ls

# 如果构建时提示平台不支持，检查目标架构
make docker-build arch=amd64  # 明确指定架构
```

### localfvt的日志查看
```bash
# 失败时查看测试日志
ls output/localfvt-last/fails/*/logs
```

`info`日志里包含的服务的主要日志
`access`日志里有输入的payload
`stdout`日志里有数据库的SQL记录

## 贡献指南

1. **无需Fork 项目**但必须创建功能分支(例如： `dev/user-mod-feat`)
2. **遵循代码规范**，运行 `make lint` 检查
3. **编写测试用例**，确保测试通过
4. **提交前运行** `make pre-pr` 进行完整检查
5. **创建 Pull Request**，详细描述变更内容

## 许可证
本项目采用内部许可证，仅供内部使用。

---

> **注意**：构建产物默认输出到 `output/` 目录，完整部署包为 `output/bins.tar`
>
> **重要**：生产部署由安装operator(platform-ops)实现， 生产环境部署前请仔细阅读数据库部署文档，确保数据安全。
