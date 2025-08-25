-- 在线推理服务任务（真实的任务负载）
CREATE TABLE IF NOT EXISTS infer_serving
(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    version VARCHAR(32) DEFAULT 'v1' NOT NULL,
    organization_id UUID NOT NULL,
    project_id UUID NOT NULL,
    creator_id BIGINT NOT NULL,
    state INT NOT NULL,
    job_id UUID,
    desired_replicas INT NOT NULL DEFAULT 1,
    created_at  TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    started_at  TIMESTAMP WITH TIME ZONE,
    stopped_at  TIMESTAMP WITH TIME ZONE,
    deploy_mode INT NOT NULL DEFAULT 0,
    model_info JSONB NOT NULL,
    resources JSONB NOT NULL,
    service_config JSONB NOT NULL,
    ongoing_status INT DEFAULT 0,
    dataplane_info JSONB,
    last_replicas JSONB,
    description TEXT,
    epoch INT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMP WITH TIME ZONE
);

-- 使用部分唯一索引替代唯一约束，只对未删除的记录生效
CREATE UNIQUE INDEX IF NOT EXISTS infer_serving_unique_active
ON infer_serving (project_id, creator_id, name)
WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_infer_serving_proj_creator ON infer_serving (project_id, creator_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_proj ON infer_serving (project_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_state ON infer_serving (state) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_creator ON infer_serving (creator_id) WHERE deleted_at IS NULL;


-- 在线推理服务实例 （目前metrics还没有，没有太大意义，先不考虑）
CREATE TABLE IF NOT EXISTS infer_serving_instances(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    epoch INT NOT NULL,
    infer_serving_id UUID NOT NULL,
    state INT NOT NULL,
    state_reason VARCHAR(255),
    crash_count INT NOT NULL DEFAULT 0,
    metrics JSONB,
    created_at  TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at  TIMESTAMP WITH TIME ZONE
);

-- 在线推理服务资产
CREATE TABLE IF NOT EXISTS infer_serving_services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    infer_serving_id UUID NOT NULL,
    scope_type INT NOT NULL, -- 1: global, 2: org, 3: project, 4: user
    scope_id VARCHAR(36), -- 需要兼容 UUID 和 user id
    state INT NOT NULL,
    creator_id BIGINT NOT NULL,
    created_at  TIMESTAMP WITH TIME ZONE,
    updated_at  TIMESTAMP WITH TIME ZONE,
    -- quota_info JSONB, -- 暂时不考虑
    -- rate_limit_info JSONB,
    description TEXT,
    deleted_at  TIMESTAMP WITH TIME ZONE
);

-- 使用部分唯一索引替代唯一约束，只对未删除的记录生效
CREATE UNIQUE INDEX IF NOT EXISTS infer_serving_services_unique_scope_service
ON infer_serving_services (scope_type, scope_id, infer_serving_id)
WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS infer_serving_services_unique_scope_name
ON infer_serving_services (scope_type, scope_id, name)
WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_infer_serving_services_infer_serving ON infer_serving_services (infer_serving_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_services_scope ON infer_serving_services (scope_type, scope_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_services_infer_serving_scope ON infer_serving_services (infer_serving_id, scope_type, scope_id) WHERE deleted_at IS NULL;
