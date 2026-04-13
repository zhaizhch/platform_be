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
    task_type SMALLINT NOT NULL DEFAULT 0,  -- 任务类型+子类型（范围编码: 0=兼容旧值, 100=LLM推理, 300=App, 301=Agent, 302=MCPServer）
    deleted_at  TIMESTAMP WITH TIME ZONE
);

-- 使用部分唯一索引替代唯一约束，只对未删除的记录生效
CREATE UNIQUE INDEX IF NOT EXISTS infer_serving_unique_active
ON infer_serving (project_id, creator_id, name)
WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_infer_serving_proj_creator ON infer_serving (project_id, creator_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_org_proj_creator ON infer_serving (organization_id, project_id, creator_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_state ON infer_serving (state) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_name ON infer_serving (name) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_infer_serving_task_type ON infer_serving (task_type) WHERE deleted_at IS NULL;

-- APP custom_hostname 全局唯一（与入库值精确一致，不做 trim/lower）
CREATE UNIQUE INDEX IF NOT EXISTS udx_infer_serving_custom_hostname_active
ON infer_serving ((serving_config #>> '{custom_backend,custom_hostname}'))
WHERE deleted_at IS NULL
  AND (serving_config #>> '{custom_backend,custom_hostname}') IS NOT NULL
  AND (serving_config #>> '{custom_backend,custom_hostname}') <> '';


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
    owner_id BIGINT, -- 所属用户的ID （仅当类型为个人时有效）
    project_id UUID,  -- 所属项目ID
    organization_id UUID,  -- 所属组织ID
    cluster_id UUID,  -- 集群ID （reserved）
    state INT NOT NULL,
    creator_id BIGINT NOT NULL,
    created_at  TIMESTAMP WITH TIME ZONE,
    updated_at  TIMESTAMP WITH TIME ZONE,
    model_info JSONB NOT NULL, -- 冗余的模型信息, 以便推理任务被删除后，还能查询
    -- quota_info JSONB, -- 暂时不考虑
    -- rate_limit_info JSONB,
    description TEXT,
    deleted_at  TIMESTAMP WITH TIME ZONE
);

-- 根据scope_type的不同，构建不同的唯一约束
-- 1. Global scope (scope_type = 4): 全局唯一，只需要检查name
CREATE UNIQUE INDEX IF NOT EXISTS udx_infer_serving_services_unique_global_name
ON infer_serving_services (name)
WHERE deleted_at IS NULL AND scope_type = 4;

-- 2. Organization scope (scope_type = 3): 组织内唯一，检查organization_id + name
CREATE UNIQUE INDEX IF NOT EXISTS udx_infer_serving_services_unique_org_name
ON infer_serving_services (organization_id, name)
WHERE deleted_at IS NULL AND scope_type = 3;

-- 3. Project scope (scope_type = 2): 项目内唯一，检查project_id + name
CREATE UNIQUE INDEX IF NOT EXISTS udx_infer_serving_services_unique_project_name
ON infer_serving_services (project_id, name)
WHERE deleted_at IS NULL AND scope_type = 2;

-- 4. Global scope (scope_type = 4): 全局唯一，只需要检查任务ID
CREATE UNIQUE INDEX IF NOT EXISTS udx_infer_serving_services_unique_global_serving
ON infer_serving_services (infer_serving_id)
WHERE deleted_at IS NULL AND scope_type = 4;

-- 5. Organization scope (scope_type = 3): 组织内唯一，检查组合和任务ID
CREATE UNIQUE INDEX IF NOT EXISTS udx_infer_serving_services_unique_org_serving
ON infer_serving_services (organization_id, infer_serving_id)
WHERE deleted_at IS NULL AND scope_type = 3;

-- 6. Project scope (scope_type = 2): 项目内唯一，检查项目和任务ID
CREATE UNIQUE INDEX IF NOT EXISTS udx_infer_serving_services_unique_project_serving
ON infer_serving_services (project_id, infer_serving_id)
WHERE deleted_at IS NULL AND scope_type = 2;

-- 查询优化索引 (满足不同的典型查询需求)
-- 1. 核心按scope查询索引
CREATE INDEX IF NOT EXISTS idx_infer_serving_services_core
ON infer_serving_services (scope_type, organization_id, project_id, owner_id)
WHERE deleted_at IS NULL;

-- 2. 按状态统计
CREATE INDEX IF NOT EXISTS idx_infer_serving_services_scope_type
ON infer_serving_services (scope_type, state)
WHERE deleted_at IS NULL;

-- 3. 按任务ID查询（按任务同步修改服务状态）：支持通过infer_serving_id快速查找
CREATE INDEX IF NOT EXISTS idx_infer_serving_services_infer_serving
ON infer_serving_services (infer_serving_id)
WHERE deleted_at IS NULL;

-- 4. 按名称排序查询：支持按名称排序的场景
CREATE INDEX IF NOT EXISTS idx_infer_serving_services_name
ON infer_serving_services (name)
WHERE deleted_at IS NULL;

-- infer_serving 领域事件（状态快照 + 操作审计）；STATE 行参与 Outbox（published_at），ACTION 不投递 MQ
CREATE TABLE IF NOT EXISTS infer_serving_event (
    id BIGSERIAL PRIMARY KEY,
    task_id UUID NOT NULL,
    occurred_at TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    event_category SMALLINT NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    state INT,
    ongoing_status INT,
    job_id UUID,
    epoch INT,
    prev_state INT,
    prev_ongoing_status INT,
    actor_type VARCHAR(32),
    actor_id BIGINT,
    source VARCHAR(32),
    correlation_id VARCHAR(64),
    payload JSONB,
    published_at TIMESTAMPTZ(3)
);

CREATE INDEX IF NOT EXISTS idx_infer_serving_event_task_id ON infer_serving_event (task_id, id);
CREATE INDEX IF NOT EXISTS idx_infer_serving_event_outbox ON infer_serving_event (event_category, published_at, id);
CREATE INDEX IF NOT EXISTS idx_infer_serving_event_purge ON infer_serving_event (occurred_at);

-- Outbox 唤醒：插入待投递 STATE 行时通知监听方（InferCenter leader LISTEN），避免大表下依赖高频轮询
CREATE OR REPLACE FUNCTION infer_serving_event_notify_outbox() RETURNS TRIGGER AS $$
BEGIN
  IF NEW.event_category = 1 AND NEW.published_at IS NULL THEN
    PERFORM pg_notify('infer_serving_event_outbox', '');
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_infer_serving_event_outbox_notify ON infer_serving_event;
CREATE TRIGGER trg_infer_serving_event_outbox_notify
  AFTER INSERT ON infer_serving_event
  FOR EACH ROW
  EXECUTE PROCEDURE infer_serving_event_notify_outbox();
