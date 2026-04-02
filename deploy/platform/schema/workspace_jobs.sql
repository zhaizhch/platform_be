-- 创建开发环境作业表（支持 Jupyter、SSH 等多种开发环境类型）
CREATE TABLE IF NOT EXISTS workspace_jobs (
    -- 主键：自增整数
    id SERIAL PRIMARY KEY,
    -- 作业唯一标识（UUID）
    workspace_id UUID NOT NULL DEFAULT gen_random_uuid(),
    -- serving_task_id
    serving_task_id UUID NOT NULL DEFAULT gen_random_uuid(),
    -- 审计字段
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,  -- 软删除
    
    -- 时间记录
    start_time TIMESTAMPTZ,                    -- 开发环境启动时间
    end_time TIMESTAMPTZ,                      -- 开发环境结束时间
    ttl_hours INTEGER DEFAULT 48,              -- 到期释放时间，单位小时
    
    -- 归属信息（统一资源归属）
    user_id BIGINT NOT NULL,                   -- 开发环境所属用户 ID
    project_id UUID NOT NULL,                  -- 所属项目/工作空间 ID
    organization_id UUID NOT NULL,             -- 所属组织 ID
    
    -- 基础信息
    workspace_name VARCHAR(255) NOT NULL,      -- 开发环境名称
    description TEXT,                          -- 开发环境描述
    env_type VARCHAR(64) NOT NULL,             -- 开发环境类型：jupyter, ssh, vscode 等
    
    -- 资源配置（使用 JSONB 保持灵活性）
    runtime_config JSONB NOT NULL,             -- 运行时配置：环境变量、启动命令、端口等
    resource_config JSONB NOT NULL,            -- 资源配置：CPU、内存、GPU、存储等
    image_config JSONB NOT NULL,               -- 镜像配置：基础镜像、自定义镜像等
    datasets_config JSONB,                     -- 数据集配置：挂载的数据集
    model_config JSONB,                        -- 模型配置：挂载的模型
    network_config JSONB,                      -- 网络配置：端口映射、域名等
    storage_config JSONB,                      -- 存储配置：持久化存储、临时存储等
    extra_config JSONB,                        -- 扩展配置：自动停止、监控告警等
    
    -- 连接信息（不同类型环境的访问方式）
    access_info JSONB,                         -- 访问信息：URL、SSH 连接串、端口等
    credentials JSONB,                         -- 凭证信息：token、密码（加密存储）
    
    -- 作业状态
    status SMALLINT NOT NULL DEFAULT 0,        -- 开发环境生命周期状态：pending, running, succeeded, failed 等
    deploy_status SMALLINT NOT NULL DEFAULT 0, -- 部署状态：deploying, deployed, scaling 等

    -- 运行结果与输出
    run_result JSONB,                          -- 执行结果：输出链接、日志链接、统计信息等
    msg VARCHAR(511),                          -- 结果消息（错误信息、状态消息等）
    
    -- 版本管理
    version SMALLINT DEFAULT 1                 -- 版本号，用于乐观锁
);

-- 索引设计（优化查询性能）
-- 单字段索引
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_workspace_id ON workspace_jobs(workspace_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_project_id ON workspace_jobs(project_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_user_id ON workspace_jobs(user_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_status ON workspace_jobs(status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_env_type ON workspace_jobs(env_type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_deploy_status ON workspace_jobs(deploy_status) WHERE deleted_at IS NULL;

-- 组合索引（优化常见查询场景）
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_project_user_name ON workspace_jobs(project_id, user_id, workspace_name) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_project_env_type ON workspace_jobs(project_id, env_type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_user_env_status ON workspace_jobs(user_id, env_type, status) WHERE deleted_at IS NULL;

-- 函数索引（支持对 JSONB 内字段的排序和过滤）
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_priority ON workspace_jobs((runtime_config->>'priority')) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_workspace_jobs_queue_id ON workspace_jobs((runtime_config->>'queue_id')) WHERE deleted_at IS NULL;

-- 唯一约束：确保同一项目下同一用户的作业名称和环境类型唯一（软删除时允许重复）
CREATE UNIQUE INDEX IF NOT EXISTS idx_workspace_jobs_project_user_name_env_type_unique
    ON workspace_jobs (project_id, user_id, workspace_name, env_type)
    WHERE deleted_at IS NULL;