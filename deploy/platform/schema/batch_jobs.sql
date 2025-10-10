CREATE TABLE IF NOT EXISTS batch_jobs (
    -- 主键改为自增整数
    id SERIAL PRIMARY KEY,
    -- 任务ID改为UUID格式
    job_id UUID NOT NULL DEFAULT gen_random_uuid(),
    -- 审计字段
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    -- 时间记录
    start_time TIMESTAMPTZ,
    end_time TIMESTAMPTZ,
    -- 训练作业的用户 ID，不能为空
    user_id BIGINT NOT NULL,
    -- 训练作业所属的项目 ID
    project_id UUID NOT NULL,
    -- 组织id
    organization_id UUID NOT NULL,
    -- 基础信息
    job_name VARCHAR(255) NOT NULL,
    description TEXT,
    -- job类型
    job_type VARCHAR(255) NOT NULL,
    -- 路径配置
    path_config JSONB,
    -- 数据
    datasets_config JSONB,
    -- 模型信息
    model_config JSONB,
    -- 镜像信息
    image_config JSONB,
    -- 运行时信息
    runtime_config JSONB NOT NULL,
    -- resource相关
    resource_config JSONB NOT NULL,
    -- 其他配置
    extra_config JSONB,
    -- 状态管理
    status SMALLINT NOT NULL DEFAULT 0,
    -- 运行结果
    run_result JSONB,
    -- 作业的版本
    version SMALLINT DEFAULT 1,
    -- 作业的结果消息
    msg VARCHAR(511)
);

-- 创建索引优化查询
-- 单字段索引
CREATE INDEX IF NOT EXISTS idx_batch_jobs_job_id ON batch_jobs(job_id);
CREATE INDEX IF NOT EXISTS idx_batch_jobs_project_id ON batch_jobs(project_id);
CREATE INDEX IF NOT EXISTS idx_batch_jobs_user_id ON batch_jobs(user_id);
CREATE INDEX IF NOT EXISTS idx_batch_jobs_organization_id ON batch_jobs(organization_id);
CREATE INDEX IF NOT EXISTS idx_batch_jobs_job_type ON batch_jobs(job_type);
CREATE INDEX IF NOT EXISTS idx_batch_jobs_status ON batch_jobs(status);
CREATE INDEX IF NOT EXISTS idx_batch_jobs_created_at ON batch_jobs(created_at);
CREATE INDEX IF NOT EXISTS idx_batch_jobs_start_time ON batch_jobs(start_time);

-- 组合索引以支持PRD中的排序需求
-- 按状态和创建时间排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_status_created_at ON batch_jobs(status, created_at);
-- 按状态和启动时间排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_status_start_time ON batch_jobs(status, start_time);
-- 按项目和状态排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_project_status ON batch_jobs(project_id, status);
-- 按用户和状态排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_user_status ON batch_jobs(user_id, status);
-- 按任务类型和状态排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_type_status ON batch_jobs(job_type, status);

-- 函数索引以支持对JSON字段中的优先级排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_priority ON batch_jobs((runtime_config->>'priority'));