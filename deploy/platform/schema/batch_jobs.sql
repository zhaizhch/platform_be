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
    -- 代码配置
    job_code JSONB,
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
CREATE INDEX IF NOT EXISTS idx_batch_jobs_job_id ON batch_jobs(job_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_batch_jobs_project_id ON batch_jobs(project_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_batch_jobs_user_id ON batch_jobs(user_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_batch_jobs_organization_id ON batch_jobs(organization_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_batch_jobs_job_type ON batch_jobs(job_type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_batch_jobs_status ON batch_jobs(status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_batch_jobs_created_at ON batch_jobs(created_at) WHERE deleted_at IS NULL;

-- 组合索引以支持PRD中的排序需求
-- 按项目和状态排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_project_status ON batch_jobs(project_id, status) WHERE deleted_at IS NULL;
-- 按用户和状态排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_user_status ON batch_jobs(user_id, status) WHERE deleted_at IS NULL;
-- 按任务类型和状态排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_type_status ON batch_jobs(job_type, status) WHERE deleted_at IS NULL;

-- 函数索引以支持对JSON字段中的优先级排序
CREATE INDEX IF NOT EXISTS idx_batch_jobs_priority ON batch_jobs((runtime_config->>'priority')) WHERE deleted_at IS NULL;

-- 添加project_id、user_id和job_name 3个字段的联合唯一索引
-- 确保在同一个项目下同一用户的作业名称唯一
CREATE UNIQUE INDEX IF NOT EXISTS idx_batch_jobs_project_user_job_name ON batch_jobs (project_id, user_id, job_name) WHERE deleted_at IS NULL;
