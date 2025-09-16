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
    experiment_id UUID,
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
CREATE INDEX IF NOT EXISTS idx_train_detail_train_id ON train_detail (train_id);
CREATE INDEX IF NOT EXISTS idx_train_detail_project_id ON train_detail (project_id);

-- 为 train_status 创建索引
CREATE INDEX IF NOT EXISTS idx_train_detail_train_status ON train_detail (train_status);

