# 路径封装和解析接口梳理

## 概述

本文档梳理了 modelrepo 模块中涉及路径封装和解析的接口和逻辑。

## 路径类型定义

### 路径字段类型

1. **file_mount_path** (挂载路径)
   - 类型：`ModelPathTypeMount`
   - 用途：模型文件在容器中的挂载路径
   - 存储格式：相对路径，如 `models/xxx`
   - 数据库字段：`file_mount_path` (VARCHAR(255))

2. **file_storage_path** (存储路径)
   - 类型：`ModelPathTypeStorage`
   - 用途：模型文件在本地存储的路径
   - 存储格式：相对路径，如 `model_storage/xxx`
   - 数据库字段：`file_storage_path` (VARCHAR(255))

3. **saveas_storage_path** (另存为存储路径)
   - 类型：`ModelPathTypeSaveAs`
   - 用途：另存为操作时的源路径
   - 存储格式：相对路径，如 `development/xxx`
   - 数据库字段：`saveas_storage_path` (VARCHAR(255))
   - 注意：`saveas_storage_path` 一定在 development 目录下

## 核心路径处理函数

### 1. 路径封装函数

#### `FormatProtocolPathForAPI`
- **位置**：`internal/platformcenter/modelrepo/mapper/path_utils.go`
- **功能**：将相对路径格式化为完整路径（用于接口返回）
- **输入**：相对路径 + 路径类型
- **输出**：完整路径（带协议前缀）
- **支持的协议格式**：
  - `hostpath:///sharefs-root/platform-assets/models/...`
  - `/sharefs-root/platform-assets/models/...` (local)
  - `pvc://pvc-name:platform-assets/models/...` (TODO)

#### `FormAbsoluteFromRelativePath`
- **位置**：`internal/platformcenter/modelrepo/mapper/path_utils.go`
- **功能**：根据相对路径和路径类型构建完整路径（不带协议前缀）
- **输入**：相对路径 + 路径类型
- **输出**：绝对路径（不带协议前缀），如 `/public/platform-assets/models/xxx`

### 2. 路径解析函数

#### `ParsePathFromAPI`
- **位置**：`internal/platformcenter/modelrepo/mapper/path_utils.go`
- **功能**：从完整路径解析出相对路径（用于数据库存储）
- **输入**：完整路径（带协议前缀）
- **输出**：相对路径 + 路径类型 + 错误
- **支持的输入格式**：
  - `hostpath:///sharefs-root/platform-assets/models/xxx`
  - `pvc://pvc-name:platform-assets/models/xxx`
  - `/sharefs-root/platform-assets/models/xxx` (local)

#### `parseRelativePath`
- **位置**：`internal/platformcenter/modelrepo/mapper/path_utils.go`
- **功能**：从完整路径中提取相对路径和路径类型（内部函数）
- **处理逻辑**：
  1. 规范化路径格式（统一使用正斜杠）
  2. 去掉 sharefs-root 前缀（如果存在）
  3. 根据路径前缀确定路径类型
  4. 提取相对路径部分

### 3. 路径验证函数

#### `ValidatePathWithRegex`
- **位置**：`internal/platformcenter/modelrepo/api/path_utils_regex.go`
- **功能**：使用正则表达式验证路径格式
- **验证内容**：
  - 路径格式验证（Local Path、HostPath、PVC Path）
  - 路径安全性验证（路径遍历攻击、危险字符）
  - 路径长度限制
  - Kubernetes 命名规范（PVC 名称）

#### `validateSaveAsStoragePath`
- **位置**：`internal/platformcenter/modelrepo/api/utils.go`
- **功能**：验证另存为存储路径格式
- **调用**：`ValidatePathWithRegex`

## 涉及路径处理的接口

### 1. 创建模型版本接口

#### `CreateModelRevision`
- **位置**：`internal/platformcenter/modelrepo/service/revision_handler.go`
- **路径处理逻辑**：
  1. **Save As 方式**：
     - 接收 `saveas_storage_path` 参数（完整路径）
     - 使用 `ValidatePathWithRegex` 验证路径格式
     - 路径存储在数据库的 `saveas_storage_path` 字段（完整路径）
     - 调用 worker 进行文件复制操作
  2. **Download 方式**：
     - 不涉及路径解析，由 worker 生成存储路径
  3. **Manual Upload 方式**：
     - 不涉及路径解析，由 worker 生成存储路径

#### `CreateModel` (创建模型并创建首个版本)
- **位置**：`internal/platformcenter/modelrepo/service/model_handler.go`
- **路径处理逻辑**：同 `CreateModelRevision`

### 2. 获取模型版本接口

#### `GetModelRevision`
- **位置**：`internal/platformcenter/modelrepo/service/revision_handler.go`
- **路径处理逻辑**：
  1. 从数据库读取路径字段（相对路径或完整路径）
  2. 通过 `RevisionMapper.ToAPI` 转换为 API 格式
  3. **file_mount_path**：数据库存储为相对路径，返回时可能需要格式化
  4. **saveas_storage_path**：数据库存储为完整路径，直接返回

#### `GetModel` (获取模型详情，包含版本列表)
- **位置**：`internal/platformcenter/modelrepo/service/model_handler.go`
- **路径处理逻辑**：同 `GetModelRevision`

### 3. 路径字段在 Mapper 层的处理

#### `RevisionMapper.ToEntity` (API -> Domain)
- **位置**：`internal/platformcenter/modelrepo/mapper/revision_mapper.go`
- **处理逻辑**：
  - `FileMountPath`：
    - 如果传入的是完整路径（带协议前缀），使用 `ParsePathFromAPI` 解析为相对路径
    - 如果解析失败，可能是相对路径，直接使用
    - 存储到数据库的相对路径格式：`models/xxx`
  - `SaveAsStoragePath`：
    - 如果传入的是完整路径（带协议前缀），使用 `ParsePathFromAPI` 解析为相对路径
    - 如果解析失败，可能是相对路径，直接使用
    - 存储到数据库的相对路径格式：`development/xxx`
    - 注意：`saveas_storage_path` 一定在 development 目录下

#### `RevisionMapper.ToAPI` (Domain -> API)
- **位置**：`internal/platformcenter/modelrepo/mapper/revision_mapper.go`
- **处理逻辑**：
  - `FileMountPath`：
    - 从数据库读取相对路径（如 `models/xxx`）
    - 使用 `FormatProtocolPathForAPI` 格式化为完整路径（带协议前缀）
    - 返回格式：`hostpath:///public/platform-assets/models/xxx` 或 `/public/platform-assets/models/xxx`
  - `SaveAsStoragePath`：
    - 从数据库读取相对路径（如 `development/xxx`）
    - 使用 `FormatProtocolPathForAPI` 格式化为完整路径（带协议前缀）
    - 返回格式：`hostpath:///public/development/xxx` 或 `/public/development/xxx`

### 4. 业务层的路径处理

#### `generateMountPathFromModel`
- **位置**：`internal/platformcenter/modelrepo/business/revision_business.go`
- **功能**：根据模型实体生成挂载路径（相对路径）
- **处理逻辑**：
  1. 根据模型的归属关系（平台级、组织级、项目级、私人）调用相应的 `Build*ModelMountPath` 函数
  2. 生成绝对路径（如 `/public/platform-assets/models/1/...`）
  3. 从绝对路径中提取相对路径：
     - 去掉 `GetAssetsMountPoint()` 前缀（`/public/platform-assets`）
     - 去掉开头的斜杠
     - 返回相对路径（如 `models/1/...`）
- **返回**：相对路径，如 `models/cluster_id/org_id/proj_id/user_id/model_id/revision_id`

#### `handleSaveAsImportMethod`
- **位置**：`internal/platformcenter/modelrepo/business/revision_business.go`
- **路径处理逻辑**：
  1. 验证 `saveas_storage_path` 必填
  2. 使用 `ValidatePathWithRegex` 验证路径格式
  3. 验证路径类型是否支持（Local、HostPath、PVC）
  4. 调用 worker 获取模型大小
  5. 构造目标路径（使用 `BuildUploadModelStoragePath`）
  6. 调用 worker 进行文件复制

#### `BuildModelMountPath` / `BuildUploadModelStoragePath` / `BuildDownloadModelStoragePath`
- **位置**：`internal/platformcenter/modelrepo/business/utils.go`
- **功能**：构建模型存储路径（用于业务逻辑）
- **返回**：绝对路径（不带协议前缀），如 `/public/platform-assets/models/xxx`

## 路径处理流程

### 创建模型版本（Save As 方式）

```
1. API 层接收请求
   └─ saveas_storage_path: "hostpath:///public/development/existing-model" (完整路径)

2. API 层验证
   └─ ValidatePathWithRegex() 验证路径格式

3. Mapper 层转换
   └─ RevisionMapper.CreateRequestToEntity()
   └─ 调用 ParsePathFromAPI() 解析为相对路径: development/existing-model

4. 业务层处理
   └─ handleSaveAsImportMethod()
   └─ 调用 worker 进行文件复制
   └─ 目标路径：BuildUploadModelStoragePath(revisionID)

5. 数据库存储
   └─ saveas_storage_path: "development/existing-model" (相对路径)
```

### 创建模型版本（自动生成 file_mount_path）

```
1. 业务层生成路径
   └─ generateMountPathFromModel()
   └─ 调用 BuildModelMountPath() 生成绝对路径: /public/platform-assets/models/1/...
   └─ 提取相对路径: models/1/...

2. 数据库存储
   └─ file_mount_path: "models/1/..." (相对路径)
```

### 获取模型版本

```
1. 数据库查询
   └─ file_mount_path: "models/xxx" (相对路径)
   └─ saveas_storage_path: "development/xxx" (相对路径)

2. Mapper 层转换
   └─ RevisionMapper.ToAPI()
   └─ FileMountPath: 使用 FormatProtocolPathForAPI() 格式化为完整路径
   └─ SaveAsStoragePath: 使用 FormatProtocolPathForAPI() 格式化为完整路径

3. API 层返回
   └─ file_mount_path: "hostpath:///public/platform-assets/models/xxx" (完整路径，带协议前缀)
   └─ saveas_storage_path: "hostpath:///public/development/xxx" (完整路径，带协议前缀)
```

## 路径存储策略

### 当前实现

1. **file_mount_path**：
   - **数据库存储**：相对路径（如 `models/1/xxx`）
   - **API 返回**：完整路径（带协议前缀），如 `hostpath:///public/platform-assets/models/1/xxx`
   - **处理流程**：
     - 创建时：通过 `generateMountPathFromModel` 生成相对路径，存储到数据库
     - 获取时：从数据库读取相对路径，通过 `FormatProtocolPathForAPI` 格式化为完整路径返回
   - **优势**：数据库存储相对路径，灵活性高，可以根据配置动态生成完整路径

2. **saveas_storage_path**：
   - **数据库存储**：相对路径（如 `development/xxx`）
   - **API 返回**：完整路径（带协议前缀），如 `hostpath:///public/development/xxx`
   - **处理流程**：
     - 创建时：接收完整路径，使用 `ParsePathFromAPI` 解析为相对路径，存储到数据库
     - 获取时：从数据库读取相对路径，通过 `FormatProtocolPathForAPI` 格式化为完整路径返回
   - **约束**：`saveas_storage_path` 一定在 development 目录下

3. **file_storage_path**（在 ModelRevisionSource 中）：
   - **数据库存储**：绝对路径（如 `/public/platform-assets/model_storage/xxx`）
   - **不涉及协议格式化**：主要用于内部存储，不对外暴露

## 路径更新逻辑总结

### 核心原则

1. **数据库存储相对路径**：`file_mount_path` 和 `saveas_storage_path` 都存储相对路径，便于迁移和配置变更
2. **API 返回完整路径**：`file_mount_path` 和 `saveas_storage_path` 在返回时格式化为完整路径（带协议前缀），便于客户端使用
3. **路径约束**：`saveas_storage_path` 一定在 development 目录下

### 路径处理流程

#### 1. 创建模型版本时的路径处理

**file_mount_path 生成流程**：
```
1. 业务层调用 generateMountPathFromModel()
   ├─ 根据模型归属关系（平台级/组织级/项目级/私人）选择对应的 Build*ModelMountPath 函数
   ├─ 生成绝对路径: /public/platform-assets/models/1/org_id/proj_id/user_id/model_id/revision_id
   └─ 提取相对路径: models/1/org_id/proj_id/user_id/model_id/revision_id

2. 存储到数据库
   └─ file_mount_path: "models/1/org_id/proj_id/user_id/model_id/revision_id" (相对路径)
```

**saveas_storage_path 处理流程**：
```
1. API 层接收请求
   └─ saveas_storage_path: "hostpath:///public/development/existing-model" (完整路径)

2. API 层验证
   └─ ValidatePathWithRegex() 验证路径格式

3. Mapper 层转换
   └─ RevisionMapper.ToEntity()
   └─ 调用 ParsePathFromAPI() 解析为相对路径: development/existing-model

4. 数据库存储
   └─ saveas_storage_path: "development/existing-model" (相对路径)
```

#### 2. 获取模型版本时的路径处理

**file_mount_path 格式化流程**：
```
1. 数据库查询
   └─ file_mount_path: "models/1/org_id/proj_id/user_id/model_id/revision_id" (相对路径)

2. Mapper 层转换
   └─ RevisionMapper.ToAPI()
   └─ 调用 FormatProtocolPathForAPI(relativePath, ModelPathTypeMount)
   └─ 根据 sharefsMethod 配置格式化路径：
      ├─ hostpath: "hostpath:///public/platform-assets/models/1/..."
      └─ local: "/public/platform-assets/models/1/..."

3. API 层返回
   └─ file_mount_path: "hostpath:///public/platform-assets/models/1/..." (完整路径)
```

**saveas_storage_path 返回流程**：
```
1. 数据库查询
   └─ saveas_storage_path: "development/existing-model" (相对路径)

2. Mapper 层转换
   └─ RevisionMapper.ToAPI()
   └─ 调用 FormatProtocolPathForAPI(relativePath, ModelPathTypeSaveAs)
   └─ 根据 sharefsMethod 配置格式化路径：
      ├─ hostpath: "hostpath:///public/development/existing-model"
      └─ local: "/public/development/existing-model"

3. API 层返回
   └─ saveas_storage_path: "hostpath:///public/development/existing-model" (完整路径)
```

### 路径解析和格式化函数

#### `ParsePathFromAPI` - 路径解析
- **用途**：从完整路径（带协议前缀）解析出相对路径，用于数据库存储
- **支持格式**：
  - `hostpath:///public/platform-assets/models/xxx` → `models/xxx`
  - `hostpath:///public/platform-assets/model_storage/xxx` → `model_storage/xxx`
  - `hostpath:///public/development/xxx` → `development/xxx`
  - `pvc://my-pvc:platform-assets/models/xxx` → `models/xxx`
  - `/public/platform-assets/models/xxx` → `models/xxx`
- **处理逻辑**：
  1. 去掉协议前缀（`hostpath://`、`pvc://`）
  2. 去掉 sharefs-root 前缀（`/public`）
  3. 根据路径类型去掉相应前缀：
     - `ModelPathTypeMount` / `ModelPathTypeStorage`：去掉 `platform-assets` 前缀
     - `ModelPathTypeSaveAs`：去掉 `development` 前缀
  4. 提取相对路径部分（包含 `models/`、`model_storage/` 或 `development/` 前缀）
  5. 验证路径类型是否正确

#### `FormatProtocolPathForAPI` - 路径格式化
- **用途**：将相对路径格式化为完整路径（带协议前缀），用于 API 返回
- **输入**：相对路径（如 `models/xxx`、`model_storage/xxx`、`development/xxx`）
- **输出**：完整路径（如 `hostpath:///public/platform-assets/models/xxx`、`hostpath:///public/development/xxx`）
- **处理逻辑**：
  1. 调用 `FormAbsoluteFromRelativePath` 构建绝对路径
  2. 根据 `sharefsMethod` 配置添加协议前缀：
     - `hostpath` → `hostpath://`
     - `local` → 不添加前缀
     - `pvc` → `pvc://` (TODO)

### 路径类型验证

在 `parseRelativePath` 函数中，会对路径类型进行验证：
- **ModelPathTypeMount**：验证路径是否以 `ModelTargetsDir`（`models`）开头
- **ModelPathTypeStorage**：验证路径是否以 `ModelSourcesDir`（`model_storage`）开头
- **ModelPathTypeSaveAs**：验证路径是否以 `PlatformDevelopmentDir`（`development`）开头

如果路径类型不匹配，会返回错误：`path does not match {type} path type`

### 配置依赖

路径处理依赖以下配置（通过 `types` 包获取）：
- `GetSharefsRoot()`：共享文件系统根目录（如 `/public`）
- `GetAssetsMountPoint()`：资产挂载点（如 `/public/platform-assets`）
- `GetPlatformDevelopmentMountPoint()`：平台开发挂载点（如 `/public/development`）
- `GetSharefsMethod()`：共享文件系统方法（`hostpath`、`local`、`pvc`）
- `ModelTargetsDir`：模型目标目录常量（如 `models`）
- `ModelSourcesDir`：模型源目录常量（如 `model_storage`）
- `PlatformAssetsDir`：平台资源目录常量（如 `platform-assets`）
- `PlatformDevelopmentDir`：平台开发目录常量（如 `development`）

## 相关文件清单

### 路径处理核心文件
- `internal/platformcenter/modelrepo/mapper/path_utils.go` - 路径封装和解析函数
- `internal/platformcenter/modelrepo/api/path_utils_regex.go` - 路径验证函数
- `internal/platformcenter/modelrepo/api/utils.go` - 路径验证辅助函数

### 业务逻辑文件
- `internal/platformcenter/modelrepo/business/revision_business.go` - 版本业务逻辑
- `internal/platformcenter/modelrepo/business/utils.go` - 路径构建工具函数

### Mapper 层文件
- `internal/platformcenter/modelrepo/mapper/revision_mapper.go` - 版本数据转换
- `internal/platformcenter/modelrepo/mapper/model_mapper.go` - 模型数据转换

### Service 层文件
- `internal/platformcenter/modelrepo/service/revision_handler.go` - 版本接口处理
- `internal/platformcenter/modelrepo/service/model_handler.go` - 模型接口处理

### Domain 层文件
- `internal/platformcenter/modelrepo/domain/model_revision.go` - 版本实体定义
- `internal/platformcenter/modelrepo/domain/workload.go` - 工作负载实体定义

## 总结

当前代码中涉及路径封装和解析的主要接口包括：

1. **创建模型版本接口**：
   - 自动生成 `file_mount_path`（相对路径）
   - 处理 `saveas_storage_path` 的验证和存储（解析为相对路径）

2. **获取模型版本接口**：
   - 返回 `file_mount_path`（格式化为完整路径，带协议前缀）
   - 返回 `saveas_storage_path`（格式化为完整路径，带协议前缀）

3. **路径验证接口**：在 API 层进行路径格式验证

4. **路径构建接口**：在业务层构建存储路径

### 路径处理核心函数

路径处理的核心函数位于 `mapper/path_utils.go`，**已在代码中实际使用**：

1. **`FormatProtocolPathForAPI`**：
   - 在 `RevisionMapper.ToAPI` 中调用
   - 用于将 `file_mount_path` 和 `saveas_storage_path` 的相对路径格式化为完整路径（带协议前缀）

2. **`ParsePathFromAPI`**：
   - 在 `RevisionMapper.ToEntity` 中调用
   - 用于将 `file_mount_path` 和 `saveas_storage_path` 的完整路径解析为相对路径（如果传入的是完整路径）

3. **`generateMountPathFromModel`**：
   - 在 `createModelRevision` 中调用
   - 用于生成 `file_mount_path` 的相对路径

### 路径处理优势

1. **灵活性**：数据库存储相对路径，可以根据配置动态生成完整路径
2. **可迁移性**：相对路径不依赖具体的部署环境，便于迁移
3. **一致性**：API 返回统一格式的完整路径，便于客户端使用
4. **兼容性**：支持多种协议格式（hostpath、local、pvc）

### 注意事项

1. **路径类型验证**：在解析路径时会验证路径类型是否正确，避免路径类型不匹配
2. **配置依赖**：路径处理依赖配置文件中的 `sharefs_root` 和 `sharefs_method` 配置
3. **saveas_storage_path 约束**：`saveas_storage_path` 一定在 development 目录下，存储相对路径

