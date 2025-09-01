# AI 平台后端

## 项目简介
本项目是 AI 平台的后端服务，基于 Go 语言开发，使用 Protobuf 进行接口定义，支持在 Linux 和 macOS 系统上构建和测试。

## 环境要求

### 必备工具
- **Go 1.24+**：核心编译环境
- **Python 3.9+**：功能测试依赖
- **golangci-lint v2**：代码静态检查
- **buf**：Protobuf 生成工具
- **Git**：版本控制
- **Docker**：容器化部署

## 构建步骤

### 1. 克隆仓库
```bash
git clone ssh://git@gitlab.bjuci.io:222/ai-platform/platform-be.git
cd platform-be
```

### 2. 安装依赖
```bash
make deps  # 安装Go依赖并生成Protobuf文件
```

### 3. 构建二进制文件
```bash
make cmd  # 编译所有组件
```

### 4. 打包部署文件
```bash
make pack_bins  # 生成部署包(output/bins.tar)
```

## 测试指南

### 单元测试
```bash
make ut  # 运行所有单元测试
```

### 功能测试（FVT）
安装Python依赖：
```bash
make fvt-deps  # 创建虚拟环境并安装依赖
```

#### 冒烟测试
```bash
make localfvt-smoke  # 编译、安装Python依赖并运行基础功能测试
```

#### 完整功能测试
```bash
make localfvt-all  # 编译、安装Python依赖并运行全部功能测试
```

#### 仅运行功能测试
```bash
make localfvt  # 跳过编译、安装Python依赖，仅运行冒烟测试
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
| `citest`      | CI全流程（lint+ut+完整功能测试）  |
| `lint`        | 运行代码静态检查                  |
| `pbgen`       | 重新生成Protobuf文件             |
| `localfvt`    | 快速运行冒烟测试（不重新构建）    |

## 目录结构说明
```
.
├── build/          # 部署脚本和配置模板
├── cmd/            # 主程序入口
├── configs/        # 配置文件
├── deploy/         # 数据库初始化脚本
├── output/         # 构建输出目录
│   ├── bins.tar    # 二进制部署包
│   └── platform/   # 平台组件目录
├── proto/          # Protobuf 定义文件
└── tests/          # 功能测试用例
```

> 注意：构建产物默认输出到 `output/` 目录，完整部署包为 `output/bins.tar`