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
    serving_config JSONB NOT NULL,
    ongoing_status INT DEFAULT 0,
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


-- 在线推理服务实例 （实例启动后才会创建，任务停止后删除）
-- 该表专注于记录推理任务的运行时动态信息，静态配置从infer_serving表获取
CREATE TABLE IF NOT EXISTS infer_serving_instances(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),     -- 实际的底层作业ID，对应K8s/调度系统中的任务

    -- 基础关联信息
    infer_serving_id UUID NOT NULL,                     -- 关联的推理任务ID，外键到infer_serving表
    name VARCHAR(100) NOT NULL,                         -- 实例名称 （vLLM实例, 用于served model name)
    actual_replicas INT NOT NULL DEFAULT 0,             -- 当前实际运行的实例总数
    actual_prefill_replicas INT NOT NULL DEFAULT 0,     -- 当前实际运行的P（Prefill）实例数
    actual_decoder_replicas INT NOT NULL DEFAULT 0,     -- 当前实际运行的D（Decoder）实例数

    -- 运行状态信息（动态变化）
    instance_state VARCHAR(15) NOT NULL,                -- 从JM收到的状态
    health_status INT NOT NULL DEFAULT 0,               -- 健康状态：0=未知，1=健康，2=不健康，3=降级
    state_reason VARCHAR(512),                          -- 状态变更的详细原因或错误信息

    -- 运行配置参数
    runtime_info JSONB,                                 -- 实际运行时参数（内部调用API: /v1/model）

    -- 性能监控指标（动态数据）
    metrics JSONB,                                      -- 性能指标（QPS、延迟、吞吐量、GPU利用率等）

    -- 网络访问信息（运行时分配）
    endpoint_url VARCHAR(500),                          -- 推理服务的实际访问端点URL
    internal_endpoints JSONB,                           -- 内部服务端点（管理端口、监控端口等）

    -- 时间戳
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    started_at TIMESTAMP WITH TIME ZONE,                -- 实例实际启动时间
    last_health_check TIMESTAMP WITH TIME ZONE,         -- 最后一次健康检查时间

    -- 软删除（任务停止时删除记录，但支持临时保留用于审计）
    deleted_at TIMESTAMP WITH TIME ZONE
);

-- 索引设计：针对常见查询场景优化性能
CREATE INDEX IF NOT EXISTS idx_infer_serving_instances_serving_id ON infer_serving_instances (infer_serving_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_instances_state ON infer_serving_instances (instance_state) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_instances_health ON infer_serving_instances (health_status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_instances_updated ON infer_serving_instances (updated_at) WHERE deleted_at IS NULL;

-- 在线推理服务资产
CREATE TABLE IF NOT EXISTS infer_serving_services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    infer_serving_id UUID NOT NULL,
    scope_type INT NOT NULL, -- 1: 个人, 2: 项目, 3: 组织, 4: global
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
