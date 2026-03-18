# 自有数据库手工部署示例

## 快速开始

### 1. 环境准备

确保已安装 PostgreSQL 客户端工具：

```bash
# Ubuntu/Debian
sudo apt-get install postgresql-client

# CentOS/RHEL
sudo yum install postgresql

# macOS
brew install postgresql
```

### 2. 数据库准备

创建数据库和用户：

```sql
-- 连接到 PostgreSQL
psql -U postgres

-- 创建数据库
CREATE DATABASE ai_platform;

-- 创建用户（可选）
CREATE USER platform_admin WITH PASSWORD 'your_password';
GRANT ALL PRIVILEGES ON DATABASE ai_platform TO platform_admin;
```

### 3. 执行部署

#### 基本部署（推荐）

```bash
# 设置数据库连接参数
export DB_HOST=localhost
export DB_PORT=5432
export DB_NAME=ai_platform
export DB_USER=platform_admin
export DB_PASSWORD=your_password

# 执行部署脚本
./deploy_manual.sh
```

#### 仅部署表结构

```bash
./deploy_manual.sh --schema-only
```

#### 包含测试数据

```bash
export DEPLOY_TEST_DATA=true
./deploy_manual.sh
```

## 脚本特性

### 1. 自动文件排序
- 脚本会自动扫描 `schema/`、`init/`、`testdata/` 目录
- 按文件名自然排序执行SQL文件
- 无需手动维护执行顺序

### 2. 智能重试机制
- Schema部署失败时自动重试（最多2轮）
- 第一轮执行所有文件，记录失败的文件
- 重试阶段只执行之前失败的文件
- 提供详细的成功/失败统计

### 3. 详细日志输出
- 彩色日志输出，便于识别不同级别的信息
- 显示每个文件的执行状态
- 提供整体部署统计信息

### 4. 灵活的执行选项
- `--schema-only`: 仅部署表结构
- `--init-only`: 仅部署初始化数据
- `--test-data`: 包含测试数据部署
- `--skip-verify`: 跳过部署验证

## 手动执行示例

如果不想使用脚本，也可以手动执行：

### 1. 部署表结构

```bash
# 按文件名顺序执行 schema 文件
for file in schema/*.sql; do
    echo "执行: $file"
    psql -h localhost -U postgres -d ai_platform -f "$file"
done
```

### 2. 部署初始化数据

```bash
# 按文件名顺序执行 init 文件
for file in init/*.sql; do
    echo "执行: $file"
    psql -h localhost -U postgres -d ai_platform -f "$file"
done
```

### 3. 部署测试数据（可选）

```bash
# 按文件名顺序执行 testdata 文件
for file in testdata/*.sql; do
    echo "执行: $file"
    psql -h localhost -U postgres -d ai_platform -f "$file"
done
```

## 验证部署

检查关键表是否创建成功：

```sql
-- 连接到数据库
psql -h localhost -U postgres -d ai_platform

-- 检查表是否存在
\dt

-- 检查特定表的数据
SELECT COUNT(*) FROM users;
SELECT COUNT(*) FROM organizations;
SELECT COUNT(*) FROM projects;
```

## 常见问题

### 1. 连接失败

```
psql: error: connection to server at "localhost" (127.0.0.1), port 5432 failed: FATAL: password authentication failed for user "postgres"
```

**解决方案**：
- 检查用户名和密码是否正确
- 确认 PostgreSQL 服务是否运行
- 检查 `pg_hba.conf` 配置

### 2. 权限不足

```
ERROR: permission denied for database ai_platform
```

**解决方案**：
- 确保用户有数据库的创建权限
- 使用超级用户执行部署
- 检查数据库权限设置

### 3. 表已存在

```
ERROR: relation "users" already exists
```

**解决方案**：
- 这是正常情况，schema 文件具有幂等性
- 可以安全地重复执行
- 如果需要重新创建，先删除现有表

### 4. 依赖关系错误

```
ERROR: relation "organizations" does not exist
```

**解决方案**：
- 检查SQL文件中的外键引用
- 确保被引用的表已经创建
- 使用脚本的重试机制，通常能解决依赖问题

## 环境变量说明

| 变量名 | 默认值 | 说明 |
|--------|--------|------|
| DB_HOST | localhost | 数据库主机地址 |
| DB_PORT | 5432 | 数据库端口 |
| DB_NAME | ai_platform | 数据库名称 |
| DB_USER | postgres | 数据库用户名 |
| DB_PASSWORD | - | 数据库密码 |
| DEPLOY_TEST_DATA | false | 是否部署测试数据 |

## 脚本执行示例

### 基本部署输出示例

```
[INFO] 开始 platform 数据库手工部署
[INFO] 数据库: localhost:5432/ai_platform
[INFO] 用户: postgres
[INFO] 检查依赖...
[SUCCESS] 依赖检查通过
[INFO] 测试数据库连接...
[SUCCESS] 数据库连接成功
[INFO] 开始部署数据库表结构...
[INFO] 第一轮执行 schema 文件...
[INFO] 执行: 表结构: iam.sql
[INFO] 文件: schema/iam.sql
[SUCCESS] 执行成功: 表结构: iam.sql
[INFO] 执行: 表结构: project.sql
[INFO] 文件: schema/project.sql
[SUCCESS] 执行成功: 表结构: project.sql
...
[INFO] 第一轮执行完成: 18/19 成功
[INFO] 开始重试失败的 schema 文件...
[INFO] 第 2 轮重试...
[INFO] 执行: 表结构重试: quota.sql
[INFO] 文件: schema/quota.sql
[SUCCESS] 执行成功: 表结构重试: quota.sql
[SUCCESS] 重试成功: quota.sql
[SUCCESS] 数据库表结构部署完成: 19/19 成功
[INFO] 开始部署初始化数据...
[SUCCESS] 初始化数据部署完成: 4/4 成功
[INFO] 跳过测试数据部署（设置 DEPLOY_TEST_DATA=true 来启用）
[INFO] 验证部署结果...
[SUCCESS] 表 users 存在
[SUCCESS] 表 organizations 存在
...
[SUCCESS] 部署验证完成: 9/9 个关键表存在
[SUCCESS] Platform 数据库部署完成！
```

## 注意事项

1. **文件命名**：建议使用有意义的文件名，脚本会按文件名排序执行
2. **依赖关系**：如果存在表依赖关系，建议在文件名中使用数字前缀（如：01_iam.sql, 02_project.sql）
3. **幂等性**：确保SQL文件可以重复执行而不产生副作用
4. **权限要求**：需要数据库的 CREATE、INSERT、UPDATE 权限
5. **备份建议**：生产环境部署前请做好数据备份
6. **测试验证**：部署完成后建议运行基本功能测试
7. **版本兼容**：确保 SQL 文件与当前代码版本兼容
