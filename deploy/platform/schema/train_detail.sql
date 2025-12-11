CREATE TABLE IF NOT EXISTS train_detail (
    id SERIAL PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP WITH TIME ZONE,

    train_id UUID NOT NULL,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    begin_time TIMESTAMP WITH TIME ZONE,
    end_time TIMESTAMP WITH TIME ZONE,
    user_id BIGINT NOT NULL,
    project_id UUID NOT NULL,
    organization_id UUID NOT NULL,
    job_type VARCHAR(63) NOT NULL,
    train_framework VARCHAR(63),
    fine_tune_type VARCHAR(63),
    fine_tune_parameter_strategy VARCHAR(63),
    model JSONB,
    train_datasets JSONB,
    hyper_parameters JSONB,
    train_code JSONB,
    runtime_config JSONB,
    scheduling_config JSONB,
    train_results JSONB,
    train_status SMALLINT NOT NULL DEFAULT 0,
    retry_context TEXT,
    token VARCHAR(511),
    version INTEGER NOT NULL DEFAULT 1,
    retry_count INTEGER NOT NULL DEFAULT 0,
    train_msg VARCHAR(511)
);

-- 为 train_id 创建索引
CREATE INDEX IF NOT EXISTS idx_train_detail_train_id ON train_detail (train_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_train_detail_project_id ON train_detail (project_id) WHERE deleted_at IS NULL;

-- 为 train_status 创建索引
CREATE INDEX IF NOT EXISTS idx_train_detail_train_status ON train_detail (train_status) WHERE deleted_at IS NULL;

-- 添加组合索引以支持PRD中的排序需求
-- 按状态和创建时间排序
CREATE INDEX IF NOT EXISTS idx_train_detail_train_status_created_at ON train_detail (train_status, created_at) WHERE
    deleted_at IS NULL;
-- 按状态和开始时间排序
CREATE INDEX IF NOT EXISTS idx_train_detail_train_status_begin_time ON train_detail (train_status, begin_time) WHERE deleted_at IS NULL;
-- 按微调类型和状态排序
CREATE INDEX IF NOT EXISTS idx_train_detail_fine_tune_type_train_status ON train_detail (fine_tune_type, train_status) WHERE deleted_at IS NULL;
-- 按微调策略和状态排序
CREATE INDEX IF NOT EXISTS idx_train_detail_fine_tune_parameter_strategy_train_status ON train_detail
    (fine_tune_parameter_strategy, train_status) WHERE deleted_at IS NULL;
-- 按项目和状态排序
CREATE INDEX IF NOT EXISTS idx_train_detail_project_id_train_status ON train_detail (project_id, train_status) WHERE deleted_at IS NULL;
-- 按用户和状态排序
CREATE INDEX IF NOT EXISTS idx_train_detail_user_id_train_status ON train_detail (user_id, train_status) WHERE deleted_at IS NULL;
-- 按任务类型和状态排序
CREATE INDEX IF NOT EXISTS idx_train_detail_job_type_train_status ON train_detail (job_type, train_status) WHERE deleted_at IS NULL;
-- 函数索引以支持对JSON字段中的优先级排序
CREATE INDEX IF NOT EXISTS idx_train_detail_priority ON train_detail((runtime_config->>'priority')) WHERE deleted_at IS NULL;

-- 添加project_id、user_id和name 3个字段的联合唯一索引
-- 确保在同一个项目下同一用户的作业名称唯一
CREATE UNIQUE INDEX IF NOT EXISTS idx_train_detail_project_user_name ON train_detail (project_id, user_id, name) WHERE deleted_at IS NULL;
