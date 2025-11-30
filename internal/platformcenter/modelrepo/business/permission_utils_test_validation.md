# 管理模式单元测试验证逻辑说明

本文档详细说明管理模式相关单元测试的验证逻辑。

## 一、TestCheckListModelPermissionBasedOnLocation_ManagementMode

### 测试目标
验证管理模式下 `checkListModelPermissionBasedOnLocation` 函数的权限检查逻辑。

### 验证逻辑

#### 1. 项目级别权限检查

**Case 1: 项目级别_有项目管理员权限_应该通过**
- **输入条件**:
  - `location = ProjectLevel`
  - `projectID` 不为空
  - `adminScope.HasProject(projectID) = true` (用户有该项目的管理权限)
- **验证逻辑**:
  - 调用 `authClient.ResolveAdminScope(userID)` 获取管理员范围
  - 调用 `adminScope.HasProject(projectID)` 检查项目权限
  - **期望结果**: `err == nil` (权限检查通过)

**Case 2: 项目级别_没有项目管理员权限_应该拒绝**
- **输入条件**:
  - `location = ProjectLevel`
  - `projectID` 不为空
  - `adminScope.HasProject(projectID) = false` (用户没有该项目的管理权限)
- **验证逻辑**:
  - 调用 `adminScope.HasProject(projectID)` 返回 false
  - **期望结果**: `err != nil` 且错误消息包含 "lacks admin permission for project"

**Case 3: 项目级别_空项目ID_应该通过**
- **输入条件**:
  - `location = ProjectLevel`
  - `projectID` 为空 UUID
- **验证逻辑**:
  - 由于 `projectID.IsEmpty() = true`，跳过项目权限检查
  - **期望结果**: `err == nil` (空项目ID时允许通过)

#### 2. 组织级别权限检查

**Case 4: 组织级别_有组织管理员权限_应该通过**
- **输入条件**:
  - `location = OrganizationLevel`
  - `orgID` 不为空
  - `adminScope.HasOrganization(orgID) = true` (用户有该组织的管理权限)
- **验证逻辑**:
  - 调用 `adminScope.HasOrganization(orgID)` 检查组织权限
  - **期望结果**: `err == nil` (权限检查通过)

**Case 5: 组织级别_没有组织管理员权限_应该拒绝**
- **输入条件**:
  - `location = OrganizationLevel`
  - `orgID` 不为空
  - `adminScope.HasOrganization(orgID) = false` (用户没有该组织的管理权限)
- **验证逻辑**:
  - 调用 `adminScope.HasOrganization(orgID)` 返回 false
  - **期望结果**: `err != nil` 且错误消息包含 "lacks admin permission for organization"

**Case 6: 组织级别_空组织ID_应该通过**
- **输入条件**:
  - `location = OrganizationLevel`
  - `orgID` 为空 UUID
- **验证逻辑**:
  - 由于 `orgID.IsEmpty() = true`，跳过组织权限检查
  - **期望结果**: `err == nil` (空组织ID时允许通过)

#### 3. 平台级别权限检查

**Case 7: 平台级别_是平台管理员_应该通过**
- **输入条件**:
  - `location = PlatformLevel`
  - `authClient.IsPlatformAdmin(ctx, userID) = true` (用户是平台管理员)
- **验证逻辑**:
  - 调用 `authClient.IsPlatformAdmin(ctx, userID)` 检查平台管理员权限
  - **期望结果**: `err == nil` (权限检查通过)

**Case 8: 平台级别_不是平台管理员_应该拒绝**
- **输入条件**:
  - `location = PlatformLevel`
  - `authClient.IsPlatformAdmin(ctx, userID) = false` (用户不是平台管理员)
- **验证逻辑**:
  - 调用 `authClient.IsPlatformAdmin(ctx, userID)` 返回 false
  - **期望结果**: `err != nil` 且错误消息包含 "platform admin permission required"

**Case 9: 平台级别_检查平台管理员权限失败_应该返回错误**
- **输入条件**:
  - `location = PlatformLevel`
  - `authClient.IsPlatformAdmin(ctx, userID)` 返回错误
- **验证逻辑**:
  - 捕获 `IsPlatformAdmin` 返回的错误
  - **期望结果**: `err != nil` 且错误消息包含 "failed to check platform admin permission"

#### 4. 错误场景

**Case 10: ResolveAdminScope失败_应该返回错误**
- **输入条件**:
  - `authClient.ResolveAdminScope(userID)` 返回错误
- **验证逻辑**:
  - 捕获 `ResolveAdminScope` 返回的错误
  - **期望结果**: `err != nil` 且错误消息包含 "failed to resolve admin scope"

**Case 11: 未知的Location_应该返回错误**
- **输入条件**:
  - `location = "unknown"` (无效的 Location 值)
- **验证逻辑**:
  - switch 语句无法匹配到任何 case
  - **期望结果**: `err != nil` 且错误消息包含 "unknown location"

---

## 二、TestBuildManagementModeScopeConditions

### 测试目标
验证管理模式下 `buildManagementModeScopeConditions` 函数构建 scope conditions 的逻辑。

### 验证逻辑

#### 1. 项目级别 Scope 构建

**Case 1: 项目级别_有项目管理员权限_应该包含项目和平台级**
- **输入条件**:
  - `location = ProjectLevel`
  - `projectID` 不为空
  - `adminScope.HasProject(projectID) = true`
  - `orgID` 不为空
- **验证逻辑**:
  1. 调用 `adminScope.HasProject(projectID)` 返回 true
  2. 将 `projectID` 添加到 `VisibleProjectIDs`
  3. 将 `orgID` 添加到 `VisibleOrgIDs`
  4. 设置 `IncludePlatform = true` (项目级别包含平台级模型)
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   true,
      VisibleOrgIDs:      [orgID],
      VisibleProjectIDs: [projectID],
      OwnerID:            nil,
  }
  ```

**Case 2: 项目级别_没有项目管理员权限_应该返回空范围**
- **输入条件**:
  - `location = ProjectLevel`
  - `projectID` 不为空
  - `adminScope.HasProject(projectID) = false`
- **验证逻辑**:
  1. 调用 `adminScope.HasProject(projectID)` 返回 false
  2. 直接返回空的 `ScopeConditions`
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   false,
      VisibleOrgIDs:      [],
      VisibleProjectIDs:  [],
      OwnerID:            nil,
  }
  ```

#### 2. 组织级别 Scope 构建

**Case 3: 组织级别_有组织管理员权限_应该包含组织和其下项目**
- **输入条件**:
  - `location = OrganizationLevel`
  - `orgID` 不为空
  - `adminScope.HasOrganization(orgID) = true`
  - `adminScope.ProjectsForOrg(orgID) = [projectID, projectID2]`
- **验证逻辑**:
  1. 调用 `adminScope.HasOrganization(orgID)` 返回 true
  2. 将 `orgID` 添加到 `VisibleOrgIDs`
  3. 调用 `adminScope.ProjectsForOrg(orgID)` 获取组织下的项目列表
  4. 将所有项目ID添加到 `VisibleProjectIDs`
  5. 设置 `IncludePlatform = true` (组织级别包含平台级模型)
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   true,
      VisibleOrgIDs:      [orgID],
      VisibleProjectIDs:  [projectID, projectID2],
      OwnerID:            nil,
  }
  ```

**Case 4: 组织级别_没有组织管理员权限_应该返回空范围**
- **输入条件**:
  - `location = OrganizationLevel`
  - `orgID` 不为空
  - `adminScope.HasOrganization(orgID) = false`
- **验证逻辑**:
  1. 调用 `adminScope.HasOrganization(orgID)` 返回 false
  2. 直接返回空的 `ScopeConditions`
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   false,
      VisibleOrgIDs:      [],
      VisibleProjectIDs:  [],
      OwnerID:            nil,
  }
  ```

#### 3. 平台级别 Scope 构建

**Case 5: 平台级别_是平台管理员_应该包含平台级和所有管理范围**
- **输入条件**:
  - `location = PlatformLevel`
  - `authClient.IsPlatformAdmin(ctx, userID) = true`
  - `adminScope.OrganizationIDs() = [orgID, orgID2]`
  - `adminScope.ProjectIDs() = [projectID, projectID2]`
- **验证逻辑**:
  1. 调用 `authClient.IsPlatformAdmin(ctx, userID)` 返回 true
  2. 设置 `IncludePlatform = true`
  3. 调用 `adminScope.OrganizationIDs()` 获取所有组织ID
  4. 调用 `adminScope.ProjectIDs()` 获取所有项目ID
  5. 将所有组织ID和项目ID添加到对应的列表中
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   true,
      VisibleOrgIDs:      [orgID, orgID2],
      VisibleProjectIDs:  [projectID, projectID2],
      OwnerID:            nil,
  }
  ```

**Case 6: 平台级别_不是平台管理员_应该只包含管理范围**
- **输入条件**:
  - `location = PlatformLevel`
  - `authClient.IsPlatformAdmin(ctx, userID) = false`
  - `adminScope.OrganizationIDs() = [orgID]`
  - `adminScope.ProjectIDs() = [projectID]`
- **验证逻辑**:
  1. 调用 `authClient.IsPlatformAdmin(ctx, userID)` 返回 false
  2. 设置 `IncludePlatform = true` (平台级别默认包含平台级)
  3. 调用 `adminScope.OrganizationIDs()` 和 `adminScope.ProjectIDs()` 获取管理范围
  4. 将管理范围添加到对应的列表中
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   true,
      VisibleOrgIDs:      [orgID],
      VisibleProjectIDs:  [projectID],
      OwnerID:            nil,
  }
  ```

**Case 7: 平台级别_检查平台管理员权限失败_应该返回错误**
- **输入条件**:
  - `location = PlatformLevel`
  - `authClient.IsPlatformAdmin(ctx, userID)` 返回错误
- **验证逻辑**:
  1. 调用 `authClient.IsPlatformAdmin(ctx, userID)` 返回错误
  2. 捕获错误并返回
- **期望结果**: `err != nil` 且错误消息包含 "failed to check platform admin"

#### 4. 错误场景

**Case 8: ResolveAdminScope失败_应该返回错误**
- **输入条件**:
  - `authClient.ResolveAdminScope(userID)` 返回错误
- **验证逻辑**:
  1. 调用 `authClient.ResolveAdminScope(userID)` 返回错误
  2. 捕获错误并返回
- **期望结果**: `err != nil` 且错误消息包含 "failed to resolve admin scope"

**Case 9: authClient为nil_应该返回错误**
- **输入条件**:
  - `authClient = nil`
- **验证逻辑**:
  1. 函数开始检查 `authClient == nil`
  2. 直接返回错误
- **期望结果**: `err != nil` 且错误消息包含 "auth client is not configured"

**Case 10: 未知的Location_应该返回错误**
- **输入条件**:
  - `location = "unknown"` (无效的 Location 值)
- **验证逻辑**:
  1. switch 语句无法匹配到任何 case
  2. 返回错误
- **期望结果**: `err != nil` 且错误消息包含 "unknown location"

---

## 三、TestBuildManagementModeStatisticsScopeConditions

### 测试目标
验证管理模式下 `buildManagementModeStatisticsScopeConditions` 函数构建统计 scope conditions 的逻辑。

### 验证逻辑

#### 1. 项目级别统计 Scope 构建

**Case 1: 项目级别统计_有项目管理员权限_应该只包含项目**
- **输入条件**:
  - `location = ProjectLevel`
  - `projectID` 不为空
  - `adminScope.HasProject(projectID) = true`
- **验证逻辑**:
  1. 调用 `adminScope.HasProject(projectID)` 返回 true
  2. 将 `projectID` 添加到 `VisibleProjectIDs`
  3. **关键差异**: 设置 `IncludePlatform = false` (统计不包含平台级模型)
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   false,  // 统计不包含平台级
      VisibleOrgIDs:      [],
      VisibleProjectIDs:  [projectID],
      OwnerID:            nil,
  }
  ```

#### 2. 组织级别统计 Scope 构建

**Case 2: 组织级别统计_有组织管理员权限_应该包含组织和其下项目**
- **输入条件**:
  - `location = OrganizationLevel`
  - `orgID` 不为空
  - `adminScope.HasOrganization(orgID) = true`
  - `adminScope.ProjectsForOrg(orgID) = [projectID, projectID2]`
- **验证逻辑**:
  1. 调用 `adminScope.HasOrganization(orgID)` 返回 true
  2. 将 `orgID` 添加到 `VisibleOrgIDs`
  3. 调用 `adminScope.ProjectsForOrg(orgID)` 获取组织下的项目列表
  4. 将所有项目ID添加到 `VisibleProjectIDs`
  5. **关键差异**: 设置 `IncludePlatform = false` (统计不包含平台级模型)
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   false,  // 统计不包含平台级
      VisibleOrgIDs:      [orgID],
      VisibleProjectIDs:  [projectID, projectID2],
      OwnerID:            nil,
  }
  ```

#### 3. 平台级别统计 Scope 构建

**Case 3: 平台级别统计_应该包含所有管理范围但不包含平台级**
- **输入条件**:
  - `location = PlatformLevel`
  - `adminScope.OrganizationIDs() = [orgID]`
  - `adminScope.ProjectIDs() = [projectID, projectID2]`
- **验证逻辑**:
  1. **关键差异**: 不调用 `IsPlatformAdmin` (统计不需要平台管理员权限)
  2. 调用 `adminScope.OrganizationIDs()` 获取所有组织ID
  3. 调用 `adminScope.ProjectIDs()` 获取所有项目ID
  4. 将所有组织ID和项目ID添加到对应的列表中
  5. **关键差异**: 设置 `IncludePlatform = false` (统计不包含平台级模型)
- **期望结果**:
  ```go
  ScopeConditions{
      IncludePlatform:   false,  // 统计不包含平台级
      VisibleOrgIDs:      [orgID],
      VisibleProjectIDs:  [projectID, projectID2],
      OwnerID:            nil,
  }
  ```

#### 4. 错误场景

**Case 4: ResolveAdminScope失败_应该返回错误**
- **输入条件**:
  - `authClient.ResolveAdminScope(userID)` 返回错误
- **验证逻辑**:
  1. 调用 `authClient.ResolveAdminScope(userID)` 返回错误
  2. 捕获错误并返回
- **期望结果**: `err != nil` 且错误消息包含 "failed to resolve admin scope"

**Case 5: authClient为nil_应该返回错误**
- **输入条件**:
  - `authClient = nil`
- **验证逻辑**:
  1. 函数开始检查 `authClient == nil`
  2. 直接返回错误
- **期望结果**: `err != nil` 且错误消息包含 "auth client is not configured"

---

## 四、关键验证点总结

### 1. 权限检查验证点
- ✅ 项目级别：通过 `adminScope.HasProject(projectID)` 验证项目管理员权限
- ✅ 组织级别：通过 `adminScope.HasOrganization(orgID)` 验证组织管理员权限
- ✅ 平台级别：通过 `authClient.IsPlatformAdmin(ctx, userID)` 验证平台管理员权限
- ✅ 空ID处理：空项目ID或组织ID时跳过权限检查，允许通过

### 2. Scope 构建验证点
- ✅ 项目级别：包含当前项目和平台级模型 (`IncludePlatform = true`)
- ✅ 组织级别：包含组织和其下用户有管理权限的项目，以及平台级模型
- ✅ 平台级别：包含所有用户有管理权限的组织和项目，以及平台级模型（如果是平台管理员）
- ✅ 统计模式：**不包含平台级模型** (`IncludePlatform = false`)

### 3. 错误处理验证点
- ✅ `ResolveAdminScope` 失败时正确返回错误
- ✅ `IsPlatformAdmin` 失败时正确返回错误
- ✅ `authClient` 为 nil 时正确返回错误
- ✅ 未知 `Location` 时正确返回错误

### 4. 边界情况验证点
- ✅ 没有管理权限时返回空范围（不返回错误）
- ✅ 空项目ID/组织ID时的处理逻辑
- ✅ 多个项目/组织时的列表构建逻辑
- ✅ `VisibleProjectIDs` 顺序无关性（使用 `ElementsMatch` 比较）

---

## 五、测试覆盖场景

### 正常场景
1. ✅ 项目管理员查看项目级别模型列表
2. ✅ 组织管理员查看组织级别模型列表
3. ✅ 平台管理员查看平台级别模型列表
4. ✅ 组织管理员查看组织下多个项目的模型
5. ✅ 平台管理员查看所有管理范围的模型

### 权限不足场景
1. ✅ 非项目管理员尝试查看项目级别模型
2. ✅ 非组织管理员尝试查看组织级别模型
3. ✅ 非平台管理员尝试查看平台级别模型

### 统计场景
1. ✅ 项目级别统计（不包含平台级模型）
2. ✅ 组织级别统计（不包含平台级模型）
3. ✅ 平台级别统计（不包含平台级模型）

### 错误场景
1. ✅ 数据库查询失败
2. ✅ 权限检查服务不可用
3. ✅ 无效的输入参数

---

## 六、测试验证方法

### 断言方法
1. **错误断言**: 使用 `require.Error()` 和 `assert.Contains()` 验证错误消息
2. **成功断言**: 使用 `require.NoError()` 和 `require.NotNil()` 验证成功情况
3. **数据断言**: 使用 `assert.Equal()` 验证单个字段，使用 `assert.ElementsMatch()` 验证列表（顺序无关）

### Mock 对象
1. **mockAdminScope**: 模拟 `AdminScope` 接口，控制用户的管理权限范围
2. **mockAuthClientForManagement**: 模拟 `AuthClient` 接口，控制权限检查结果

### 测试数据
- 使用 `types.NewUUID()` 生成唯一的测试UUID
- 使用匿名函数初始化复杂的 mock 对象
- 使用表格驱动测试（table-driven tests）组织测试用例

