# ModelRepo 权限校验逻辑分析报告

> 本报告基于 [business/permission_utils.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go)（2086 行）、[domain/permission.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/domain/permission.go) 及 [imagemanager/service/service.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go) 横向对比分析，最后更新于 2026-03-26。

## 一、整体架构

权限逻辑集中在 [business/permission_utils.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go)（2086 行），按职责分为三大模块：

| 模块 | 核心函数 | 作用 |
|------|---------|------|
| **列表 Scope 构建** | [buildScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#106-135) / [buildStatisticsScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#457-501) | 为 ListModels / Statistics 生成 SQL 可见范围条件 |
| **单模型权限校验** | [checkModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1387-1536) / [CheckModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#755-932) / [CheckModelBelongsTo](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#933-1005) | 读/写/删/分享时鉴权 |
| **批量权限校验** | [batchCheckModelPermissionsBasedOnOwnertype](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1206-1279) | 批量操作前的前置鉴权 |

权限体系由三个正交维度叠加：

```
OwnerType（模型归属）× Location（请求上下文层级）× Mode（普通/管理模式）
```

---

## 二、权限常量体系

定义在 [domain/permission.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/domain/permission.go)，共 8 个权限 + 2 个元数据权限：

| 权限常量 | 说明 |
|---------|------|
| `PermissionViewProjectMeta` | 项目成员资格（列表入口鉴权） |
| `PermissionViewOrganizationMeta` | 组织成员资格（列表入口鉴权） |
| `PermissionViewSharedModel` | 查看共享模型（与 *Meta 取交集） |
| `PermissionCreateSharedModel` | 分享/创建共享模型 |
| `PermissionModifySharedModelMeta` | 修改共享模型 |
| `PermissionDeleteSharedModel` | 删除共享模型 |
| `PermissionViewUserModel` | 管理员查看他人私人模型 |
| `PermissionDeleteUserModel` | 管理员删除他人私人模型 |

---

## 三、处理场景与逻辑

### 3.1 列表查询（ListModels / Statistics）

**两阶段鉴权**：

**第一阶段 — 入口鉴权**（service 层）

```
checkListModelsPermissions → checkListModelPermissionBasedOnLocation
```

| Location | 非管理模式 | 管理模式 |
|----------|-----------|---------|
| ProjectLevel | 须通过 `ViewProjectMeta` | 由 [ResolveAdminScope](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/interface.go#417-424) 接管，不单独校验 |
| OrganizationLevel | 须通过 `ViewOrganizationMeta` | 同上 |
| PlatformLevel | 无需校验 | 同上 |

**第二阶段 — Scope 构建**（business 层）

```
buildScopeConditions / buildManagementModeScopeConditions
→ buildProjectScopeConditions / buildOrganizationScopeConditions / buildPlatformScopeConditions
→ enrichScopeSharedModelListVisibility（写入 Visible*ForShared = *Meta ∩ ViewSharedModel）
```

**统计场景（Statistics）** 与列表有意分叉：
- 统计不包含上级共享模型（不向上穿透）
- 平台级统计靠 [GetOrgUnitsUserHasPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#160-172) 而非 authClient 的内存接口，与列表侧口径不同

### 3.2 单模型读取（GetModel / GetRevision）

```
checkModelAccessPermission（小写，内部函数）
```

按 [OwnerType](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#3398-3420) 分支：

| OwnerType | 普通模式 | 管理模式 |
|-----------|---------|---------|
| Platform | ✅ 直接通过 | ✅ 直接通过 |
| Organization | `ViewOrganizationMeta` + `ViewSharedModel` | 同左（透传管理模式 flag） |
| Project | `ViewProjectMeta` + `ViewSharedModel` | 同左 |
| User | owner == currentUserID | `ViewUserModel`（项目→组织→平台管理员） |

### 3.3 写操作（UpdateModel / UpdateRevision）

```
checkModelUpdatePermission
```

| OwnerType | 判断逻辑 |
|-----------|---------|
| Platform | 须为平台管理员（[IsPlatformAdmin](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#319-333)） |
| Organization | `ModifySharedModelMeta`（currentOrg） |
| Project | `ModifySharedModelMeta`（currentProject） |
| User | 必须是 owner（不允许管理员越权改他人私人模型） |

### 3.4 删除操作（DeleteModel / DeleteRevision）

```
checkModelDeletePermission
```

| OwnerType | 普通模式 | 管理模式 |
|-----------|---------|---------|
| Platform | 须为平台管理员 | 须为平台管理员 |
| Organization | `DeleteSharedModel`（currentOrg） | `DeleteSharedModel`（currentOrg） |
| Project | `DeleteSharedModel`（currentProject） | `DeleteSharedModel`（currentProject） |
| User | 必须是 owner | `DeleteUserModel`（项目→组织→平台管理员） |

### 3.5 归属校验（CheckModelBelongsTo）

用于带 Header（OrgID/ProjectID）的请求，校验请求的 scope 与模型的归属是否匹配：

| OwnerType | 校验链 |
|-----------|-------|
| Platform | 无需校验 |
| Organization | 检查 org 归属 |
| Project | 检查 project 归属 + org 归属 |
| User | 检查 owner + project 归属 + org 归属 |

归属校验支持两种路径：
- 当 currentOrgUUID / currentProjectUUID **非空**：直接比对 ID
- 当为**空**：通过 [IsOrganizationMember](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#196-218) / [IsProjectMember](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#173-195) 运行时查询

### 3.6 分享模型（ShareRevision）

两步串行校验：

```
checkModelAccessPermission  ← 先确认用户能读源模型
checkModelOwnership         ← 再确认用户是该模型的所有者/管理员
checkModelShareToRegionPermission ← 最后确认有目标范围的 CreateSharedModel 权限
```

[checkModelOwnership](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1867-2006) 逻辑：

| OwnerType | 判断 |
|-----------|------|
| User | ownerID == userID |
| Project | [IsProjectAdmin](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#334-348) |
| Organization | [IsOrganizationAdmin](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/interface.go#370-380) |
| Platform | [IsPlatformAdmin](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#319-333) |

### 3.7 批量查询（batchCheckModelPermissionsBasedOnOwnertype）

按 OwnerType 分组批量鉴权，内部复用 [checkProjectSharedModelRead](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1188-1205) / [checkOrganizationSharedModelRead](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1170-1187)，平台模型无需检查。

### 3.8 对外暴露的 RPC 接口（CheckModelAccessPermission）

```
service/model_handler.go → business.CheckModelAccessPermission（大写）
```

该接口用于外部服务（如推理服务）查询用户对指定 modelID 是否有访问权，内部也是走 [CheckModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#755-932)（大写，[permission_utils.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go) 中的导出函数），语义与读权限检查基本一致，但不校验 org/project 层级入口。

---

## 四、问题分析

### 4.1 `authClient == nil` 检查漫天散落（高优先级）

在 [checkModelUpdatePermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1537-1679)、[checkModelDeletePermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1680-1866)、[checkModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1387-1536)、[CheckModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#755-932)、[checkModelOwnership](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1867-2006) 中，每个分支都独立重复了相同的 nil guard + 错误返回逻辑，约重复 **15+ 次**。

```go
// 这段逻辑在文件中重复出现 15 次以上
if authClient == nil {
    trace.GetLogger(ctx).Errorf("...: authClient is nil for xxx model - modelID=%s", ...)
    return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "auth client is not configured")
}
```

**风险**：新增 OwnerType 分支时极易遗漏，且日志级别/错误码不一致（有些用 `Errorf`，有些用 `Warnf`）。

### 4.2 两套相似的 Scope 构建函数（中优先级）

[buildScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#106-135) 和 [buildStatisticsScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#457-501) 的内部函数高度平行：

| 列表函数 | 统计函数 | 差异 |
|---------|---------|------|
| [buildProjectScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#223-263) | [buildProjectStatisticsScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#584-624) | 统计不含父级共享 |
| [buildOrganizationScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#296-351) | [buildOrganizationStatisticsScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#625-681) | 逻辑几乎相同，统计省略了 `IncludePlatform` |
| [buildPlatformScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#399-456) | [buildPlatformStatisticsScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#682-737) | 平台统计使用不同的权限查询接口 |
| [buildManagementModeScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#136-194) | [buildManagementModeStatisticsScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#502-583) | 统计版根据 location 过滤，列表版不过滤 |

这导致共有 **8 个 Scope 构建函数**，核心差异仅有 2~3 处（是否包含上级、是否按 location 过滤）。

### 4.3 两个同名函数大小写混用（低优先级）

- [CheckModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#755-932)（大写，导出）：无 OrgID/ProjectID 上下文，用于 RPC 对外接口
- [checkModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1387-1536)（小写，内部）：有完整 OrgID/ProjectID 上下文，用于内部读写流程

两者语义和参数签名不同，但名称高度相似，容易混淆，且内部实现有细微差异（小写版对 Organization/Project 类型要求 currentOrgUUID/currentProjectUUID 非空，大写版通过 [checkOrganizationSharedModelRead](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1170-1187) 转发，使用模型自带的 OrganizationID）。

### 4.4 [enrichScopeSharedModelListVisibility](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#352-395) 与管理模式的耦合（低优先级）

该函数通过 `scope.InManagementMode` 来短路退出，但 [buildManagementModeScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#136-194) 本身从不调用它，逻辑上是对的，但通过 guard flag 来跳过给可读性带来额外认知负担。

---

## 五、重构建议

### 建议一：提取 `requireAuthClient` guard 函数（低风险）

```go
// 建议新增
func requireAuthClient(ctx context.Context, authClient clients.AuthClient, modelID string) error {
    if authClient == nil {
        trace.GetLogger(ctx).Errorf("authClient is nil, modelID=%s", modelID)
        return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "auth client is not configured")
    }
    return nil
}
```

将所有散落的 nil 检查统一替换，约可减少 50~60 行重复代码。

### 建议二：合并 Scope 构建函数（中风险）

通过引入 `ScopeMode` 配置结构体区分列表/统计场景：

```go
type scopeBuildOptions struct {
    includePlatform     bool
    filterByLocation    bool // 管理模式统计时按 location 裁剪
    includeUpperShared  bool // 是否包含上级共享（列表 vs 统计的核心差异）
}
```

将 8 个构建函数合并为 1~2 个参数化函数，消除平行代码，降低未来同步维护成本。

### 建议三：重命名区分大小写函数（低风险）

将内部函数 [checkModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1387-1536) 重命名为 `checkModelReadPermissionWithContext`，与导出的 [CheckModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#755-932)（无上下文版）明确区分语义，降低维护时的认知混淆。

### 建议四：分享鉴权提炼为独立方法（低风险）

分享流程三步校验（访问→所有权→目标范围）目前散落在 [revision_business.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/revision_business.go) 中，可封装为：

```go
func checkShareModelPermission(ctx, sourceModel, userID, shareScope, scopeID, authClient) error
```

统一入口，便于增加 audit log 或未来扩展分享对象类型。

---

## 六、总结

| 维度 | 评估 |
|------|------|
| **正确性** | 权限逻辑语义清晰，覆盖场景完整（4 OwnerType × 3 Location × 2 Mode），测试覆盖率高 |
| **可维护性** | 存在较多重复代码（nil guard、scope 构建的平行函数族），扩展时易出错 |
| **可读性** | 大小写同名函数等命名问题增加理解成本，注释整体质量较好 |
| **重构价值** | 建议一（nil guard）收益最高、风险最低，可立即实施；建议二（合并 scope 构建）收益中等、需谨慎处理统计/列表口径差异 |

---

## 七、与 imagemanager 的对比分析

### 7.1 接口语义化设计（可借鉴★★★）

**imagemanager 的方式**：[IAMPermissionChecker](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#110-172) 接口将每个业务场景包成一个语义化 bool 方法：

```go
CanCreateImageInProject(userID, projectID, inManagementMode, failOnNonActive) (bool, error)
CanViewSharedImage(userID, ownerID, ownerType, inManagementMode, failOnNonActive) (bool, error)
CanDeleteSharedImage(userID, ownerID, ownerType, inManagementMode, failOnNonActive) (bool, error)
CanShareImage(userID, ownerID, ownerType, inManagementMode, failOnNonActive) (bool, error)
CanModifySharedImageMeta(userID, ownerID, ownerType, inManagementMode, failOnNonActive) (bool, error)
```

**modelrepo 的方式**：直接调用底层通用方法并传递权限常量字符串：

```go
authClient.CheckOrganizationPermissions(ctx, inManagementMode, userID, orgID, domain.PermissionViewSharedModel)
authClient.CheckProjectPermissions(ctx, inManagementMode, userID, &orgID, projectID, domain.PermissionModifySharedModelMeta)
```

**差异与影响**：
- imagemanager 的接口封装使得**调用点无需关心底层权限常量**，业务意图一目了然，测试替身更易实现
- modelrepo 的方式更灵活，但权限常量字符串在调用点散布，新增场景时审查成本高
- imagemanager 的 `failOnNonActive` 参数可按场景控制是否对非活跃组织/项目报错，modelrepo 无此控制粒度

**借鉴建议**：可为 [AuthClient](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/interface.go#257-435) 在 modelrepo 层封装一组语义化方法（或抽象出 `ModelPermissionChecker` 接口），如 `CanReadSharedModel`、`CanDeleteModel`，让调用点不再直接传递权限常量。

### 7.2 `ensure*` 函数命名模式（可借鉴★★☆）

Imagemanager 统一用 [ensure](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2605-2676) 前缀命名权限校验函数：

| imagemanager | 说明 |
|---|---|
| [ensureMembership](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2677-2748) | 校验成员资格（创建前置） |
| [ensureOwnership](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2559-2604) | 校验所有权（分享前置） |
| [ensureAdmin](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2605-2676) | 校验管理员身份 |
| [ensureVisibility](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2473-2558) | 校验可见性（读取） |
| [ensureSharePermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2749-2855) | 校验分享权限 |
| [ensureDeletePermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2856-2933) | 校验删除权限 |
| [ensureMetadataUpdatePermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2200-2276) | 校验修改权限 |

Modelrepo 的函数名（[checkModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1387-1536)、[checkModelUpdatePermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1537-1679)、[checkModelDeletePermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1680-1866)）语义相近，但：
1. 大小写混用（导出/非导出同名）造成混淆
2. [CheckModelBelongsTo](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#933-1005)（归属校验）与读权限校验逻辑部分重叠，边界不清

**借鉴建议**：统一采用 [ensure](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#2605-2676) 前缀，并明确区分「归属校验」（`ensureBelongsTo`）与「权限校验」（`ensureCanRead/ensureCanUpdate/ensureCanDelete`）两类职责。

### 7.3 权限不足时的降级策略（可借鉴★★★）

Imagemanager 在**列表场景**引入了 `EmptyResultNoSQL` 机制：

```go
// 权限不足时不报错，仅标记返回空列表，SQL 不执行
if !hasPermission {
    filter.EmptyResultNoSQL = true // 跳过数据库查询，返回空结果
}
```

Modelrepo 的 [enrichScopeSharedModelListVisibility](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#352-395) 也有类似的「静默降级」语义（权限不足时 `VisibleOrgIDsForShared` 为空），但**没有短路 SQL 的机制**，仍会执行数据库查询，只是 WHERE 条件为空集。

**借鉴建议**：对于 scope 构建后若 `VisibleOrgIDs`、`VisibleProjectIDs` 均为空（且不包含平台）的情况，可提前短路返回空列表，避免无意义的 DB 查询。

### 7.4 nil guard 的统一处理方式（可借鉴★★☆）

Imagemanager 在每个 `ensure*` 函数入口集中处理 nil：

```go
func (h *Service) ensureMembership(...) error {
    if h.iamClient == nil || targetID.IsEmpty() {
        return nil // 静默通过（测试/降级场景）
    }
    ...
}

func (h *Service) ensureDeleteSharedImagePermission(...) error {
    if h.iamClient == nil {
        return localerrors.NewRPCError(codes.ImagePermissionDenied, ...) // 严格拒绝
    }
    ...
}
```

关键点：**nil guard 的语义随场景变化**——成员/可见性校验时 nil 视为通过（测试友好），删除/分享权限校验时 nil 视为拒绝（更安全）。

Modelrepo 中 nil guard 在每个 switch 分支中都重复判断，且日志级别、错误码不一致（部分用 `Warnf`，部分用 `Errorf`）。

**借鉴建议**：  
- 将 nil guard 上移到 `ensure*` 函数入口（而非分支内部）  
- 根据业务场景明确 nil 的语义：读权限 nil→通过，写/删/分享→拒绝  
- 统一 nil guard 的错误码（`UnknownInternalError`）和日志级别（`Errorf`）

### 7.5 列表的三模式架构（结构参考★☆☆）

Imagemanager 的 [ListImages](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#674-807) 明确区分三种模式：

```
ListModeUser    → applyUserModeFilters    （必须有 projectID+orgID）
ListModeConsole → applyConsoleModeFilters  （按 header 逐级过滤）
ListModeAdmin   → applyAdminModeFilters   （走 ResolveAdminScope）
```

Modelrepo 的 [buildScopeConditions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#106-135) 通过 `Location × inManagementMode` 组合进行分支，语义相同但**没有显式的 ListMode 枚举**，管理模式的条件分散在各子函数中，入口判断相对隐晦。

**借鉴建议**：考虑引入显式的 `ScopeMode`（User / Admin）枚举，替代函数参数中的 `bool inManagementMode`，使调用链更清晰，同时降低参数传递错误的风险。

### 7.6 小结对比表

| 维度 | imagemanager | modelrepo | 建议 |
|------|-------------|-----------|------|
| IAM 接口 | 语义化 bool 方法（意图清晰） | 通用方法 + 权限常量字符串 | 封装 `ModelPermissionChecker` |
| 函数命名 | `ensure*` 统一前缀 | `check*` / `Check*` 混用 | 统一为 `ensure*` |
| 权限不足时 | 部分场景 EmptyResultNoSQL 降级 | 始终执行 SQL | 空 scope → 提前短路 |
| nil guard | 入口集中，语义分场景 | 分支内重复，语义不一致 | 上移入口，统一语义 |
| 列表模式 | 显式 ListMode 枚举 | bool + Location 组合 | 引入显式 ScopeMode |

---

## 八、IAM 与 ProjectManager 接口分析：可下沉逻辑

### 8.1 现状：底层接口完全相同，封装层次不同

**底层共同调用链**：两模块最终都调用同一套底层函数（[internalapi](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/projectcommon/internalapi)）：

```go
iamAPI.VerifyPermissions(db, userID, []PermissionItem{...}, inManagementMode, failOnNonActive)
projectAPI.NewAdminScopeInfo(db, userID)
iamAPI.GetOrgUnitsUserHasPermission(db, userID, permissionID, inManagementMode, failOnNonActive)
```

**封装层次的本质差异**：

| 层次 | imagemanager | modelrepo |
|------|-------------|----------|
| **clients 层** | 将 `VerifyPermissions` + 具体权限常量封装为 `CanXxx(bool, error)` | [CheckOrganizationPermissions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/interface.go#400-416) / [CheckProjectPermissions](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#388-436) 仅做常量验证+遍历比对，暴露过细 |
| **business 层** | 调用 `iamClient.CanXxx(...)`，无额外组合逻辑 | [checkModelAccessPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1387-1536) 等函数内部含有大量 switch 分支和串行的 authClient 调用 |
| **结果** | business 层薄，权限组合逻辑收敛在 clients | business 层厚，权限组合逻辑散落在业务层 |

### 8.2 可下沉点 1：单次权限校验组合（高收益，P0）

**当前 modelrepo 做法**（business 层 [permission_utils.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go)）：
```go
// checkOrganizationSharedModelRead 中：
authClient.CheckOrganizationPermissions(ctx, inManagementMode, userID, orgID, domain.PermissionViewOrganizationMeta)
authClient.CheckOrganizationPermissions(ctx, inManagementMode, userID, orgID, domain.PermissionViewSharedModel)
// 两次串行调用，两次底层查询
```

**imagemanager 做法**（clients 层 [iam.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/clients/iam.go)）：
```go
// 一次调用直接传入需要校验的权限 ID
func (c *IAMClient) CanViewSharedImage(...) (bool, error) {
    permissions := []VerifyPermissionItem{ { PermissionIDs: []int64{ api.PermissionIDMap[api.PermissionViewSharedImage] } } }
    return verifyPermissionsFn(c.db, userID, permissions, ...)
}
```

**建议在 [AuthClient](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/interface.go#257-435) 中新增的封装接口**（可极大地简化 business 层的代码）：

```go
// 替代 checkOrganizationSharedModelRead/checkProjectSharedModelRead
CanReadSharedModel(userID int64, ownerID UUID, ownerType string, inManagementMode bool) (bool, error)

// 替代 checkOrganizationSharedModelUpdate/checkProjectSharedModelUpdate
CanUpdateSharedModel(userID int64, ownerID UUID, ownerType string, inManagementMode bool) (bool, error)

// 替代 checkOrganizationSharedModelDelete/checkProjectSharedModelDelete
CanDeleteSharedModel(userID int64, ownerID UUID, ownerType string, inManagementMode bool) (bool, error)

// 替代 checkModelShareToRegionPermission
CanShareModel(userID int64, targetID UUID, targetType string) (bool, error)

// 对应 ViewUserModel / DeleteUserModel 等
CanViewUserModel(userID int64, projectID UUID, inManagementMode bool) (bool, error)
CanDeleteUserModel(userID int64, ownerID UUID, ownerType string, inManagementMode bool) (bool, error)
```

**下沉收益**：  
若把如「ViewMeta + ViewSharedModel」合并为对 `VerifyPermissions` 的一次调用（支持多权限 AND 语义），可减少 50% 以上的远程/DB 调用次数。即使维持现有的 `CheckXxxPermissions` 实现，将其合并封装在 clients 层，也可让 business 层各分支代码从 10 行缩减为 1 行（配合 `ensureXxx` 模式）。

### 8.3 可下沉点 2：列表 Scope 的组织单元快速查询（中收益，P1）

**当前 modelrepo 做法**（business 层 [permission_utils.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go)）：
[enrichScopeSharedModelListVisibility](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#352-395) 函数内部：
```go
authClient.GetUserOrganizationsWithPermission(ctx, userID, domain.PermissionViewSharedModel)
authClient.GetUserProjectsWithPermission(ctx, userID, domain.PermissionViewSharedModel)
```
独立调用两次（Org / Project 分开），在业务层处理交集。

**imagemanager 做法**（clients 层 [iam.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/clients/iam.go)）：
[GetOrgUnitIDNameMap](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#160-161) 一次调用 [GetOrgUnitsUserHasPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#160-172) 查出所有可见单元，然后在客户端分类提取使用。

**建议下沉的逻辑**：
将 [GetUserOrganizationsWithPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/interface.go#301-314) / [GetUserProjectsWithPermission](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#246-272) 的组合逻辑下放到 clients 层。

```go
// 提取用户对某种共享权限可见的所有组织与项目
GetOrgUnitsForSharedPermission(
    ctx context.Context, 
    userID int64, 
    permission domain.ModelPermission, 
    inManagementMode bool,
) (orgIDs []UUID, projectIDs []UUID, err error)
```

### 8.4 可下沉点 3：管理员所有权的统分发校验（中收益，P1）

**当前 modelrepo 做法**（business 层）：  
[checkModelOwnership](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#1867-2006) 内手动进行 `switch`，然后调用 [IsProjectAdmin](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#334-348) / [IsOrganizationAdmin](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/interface.go#370-380) / [IsPlatformAdmin](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go#319-333)。

**建议下沉的逻辑**：
与 imagemanager 的 [CanManageImage](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/clients/iam.go#181-235) 类似，在 clients 中封装一个与实体层级类型脱敏的方法。

```go
CanManageModel(ctx context.Context, userID int64, ownerID UUID, ownerType string) (bool, error)
```

### 8.5 不建议下沉的逻辑（边界划分）

以下逻辑属于**领域规则**或**内存计算**，不适合沉淀到 infra clients 中，应原地保留在 business 层：

1. **归属校验**（[CheckModelBelongsTo](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#933-1005)）：这是通过对比 `Model.ProjectID` / `Model.OrganizationID` 和当前请求的 [header](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#174-181)，属于基础领域实体验证逻辑，未调用外部 IAM 服务。
2. **个人模型所有者极速短路**（`OwnerID == header.UserID`）：内存直判规则，无下沉价值。
3. **`VisibleOrgIDsForShared` 的交集逻辑**：这种范围收敛和列表作用域生成的特化逻辑，属于 repo 查询的构建前置准备，紧贴 SQL DAO 层的生命周期。

### 8.6 下沉动作优先级盘点表

| 重构动作 | 涉及的方法 / 改造点 | 代码所在层级 | 优先级 | 核心收益 |
|------|-----------|-----------|------|------|
| **1. 合并单次读写删与分享权限校验** | 提供 `CanReadSharedModel` / `CanUpdateSharedModel` / `CanShareModel` 等业务封装接口（替代 `CheckProjectPermissions/CheckOrganizationPermissions` 的散乱组合）。 | 下沉到 [clients/external_client.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go) | **P0** | 将业务层单个校验点代码量由 `10+` 行缩减至 `1~3` 行，彻底消除权限字符串泄露，降低调用次数 |
| **2. Admin 管理员身份单入口分发** | 封装 `CanManageModel(userID, ownerID, ownerType)` 替代原先在业务层对外挂在外的三种 `IsXxxAdmin` 散步路由。 | 下沉到 [clients/external_client.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go) | **P1** | 对齐 `imagemanager`，抹去业务层面对模型权限 [OwnerType](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#3398-3420) 分支重复撰写的路由判断 |
| **3. List Scope 权限查阅合并** | [enrichScopeSharedModelListVisibility](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/business/permission_utils.go#352-395) 中的两次请求聚合成 `GetOrgUnitsForSharedPermission(...)`。 | 下沉到 [clients/external_client.go](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/modelrepo/infra/clients/external_client.go) | **P2** | 减轻 DB/内部 API RPC 的并发请求及冗余序列化，适度提升列表页接口的聚合速度 |

---

## 九、重构后共用权限代码的可行性分析

如果按照本报告的建议将权限组合逻辑下沉（即提炼出独立功能的语义化接口），**模型仓库（modelrepo）和镜像管理（imagemanager），乃至未来的数据集管理（dataset），是完全有可能并且极其建议共用一套底层权限检查代码的。**

### 9.1 共用的可行性与机制

这两大模块在权限设计上存在**高度的同构性**：
1. **相同的资源从属模型**：都归属于 [OwnerType](file:///Users/zemingz/Documents/Github/ai-platform/zhaozm/platform-be/internal/platformcenter/imagemanager/service/service.go#3398-3420)（User / Project / Organization / Platform）。
2. **相同的基础访问控制**：都依赖平台公共的 `iamAPI.VerifyPermissions`。
3. **相同的行为动作抽象**：都有 View、Create、Update Meta、Delete、Share 这五类标准操作。

唯一的区别仅仅是传递给 IAM 层的 **PermissionID 常量不同**（例如 `PermissionViewSharedModel` vs `PermissionViewSharedImage`）。

### 9.2 共用架构方案：通用资产权限客户端 (`AssetPermissionClient`)

我们可以将业务无关的 `CanReadSharedAsset`、`CanUpdateSharedAsset` 逻辑提取到公共的 `pkg` 或 `projectcommon/clients` 中，实现一个泛化的 **`AssetPermissionClient`**：

```go
// AssetPermissionClient 泛化的系统资产权限校验客户端
type AssetPermissionClient struct {
    db                 *gorm.DB
    permIDViewUser     int64 // 例如 Model 的 PermissionViewUserModel ID
    permIDDeleteUser   int64
    permIDViewShared   int64 // 例如 Model 的 PermissionViewSharedModel ID
    permIDCreateShared int64
    permIDModifyShared int64
    permIDDeleteShared int64
}

// 初始化时，由各个模块注入各自的常量 ID
func NewModelPermissionClient(db *gorm.DB) *AssetPermissionClient {
    return &AssetPermissionClient{
        db:                 db,
        permIDViewShared:   api.PermissionIDMap[api.PermissionViewSharedModel],
        permIDCreateShared: api.PermissionIDMap[api.PermissionCreateSharedModel],
        // ...
    }
}
```

通用客户端提供的接口直接取代现有的细分接口：

```go
// 泛化的共享资源查看校验
func (c *AssetPermissionClient) CanViewSharedAsset(userID int64, ownerID UUID, ownerType string, inManagementMode bool) (bool, error) {
    permissions := []VerifyPermissionItem{
        {
            OrgUnit:       OrgUnit{Type: ownerType, ID: ownerID},
            PermissionIDs: []int64{c.permIDViewShared},
        },
    }
    return verifyPermissionsFn(c.db, userID, permissions, inManagementMode, false)
}
```

### 9.3 边界划分：哪些适合共用，哪些不适合？

| 逻辑层次 | 能否共用 | 代码归属建议 |
|---------|----------|-------------|
| **1. 基础 IAM RPC 调用 (`iamAPI`)** | **已完全共用** | `internal/platformcenter/authmanager/internalapi` |
| **2. `CanXxx` 权限组合封装（如 `CanReadSharedAsset`）** | **建议共用** | 提取到公共包下如 `AssetPermissionClient`。各个领域（Model/Image）初始化时注入自己的权限常量 ID。 |
| **3. `ensureXxx` 业务守卫函数（如 `ensureCanDeleteModel`）** | **不建议共用** | 留在各自的业务层 `service/` 或 `business/` 中。因为这层涉及到各自模块的错误码（如 `codes.ModelPermissionDenied` vs `codes.ImagePermissionDenied`）、日志记录格式、以及特定模块实体的业务校验（如 "平台库内置模型不能删除"）。 |
| **4. 所有者一致性极速校验 (`ownerID == sessionUserID`)** | **不建议共用** | 这是很薄的内存判断，共用反而增加调用复杂度。 |

### 9.4 最终架构收益展望

如果采用泛化的 `AssetPermissionClient`：
- **ModelRepo 和 ImageManager 的 Client 层代码将被清空（减少 500+ 行重复实现）**。
- 两者只需在各自 Domain 层配置好各自对应的 PermissionID，底层所有关于 Admin、Scope 汇总、分享权限请求打包的逻辑全量统一。
- 未来的业务模块（如数据管理、工具链管理）若接入同样的三级所有权架构（User/Project/Org），只需要**零成本**接入这个 Client，即可自带标准化的权限隔离规则。
