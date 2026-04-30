-- 智能体元数据表
CREATE TABLE IF NOT EXISTS agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), -- 智能体唯一标识符
    name VARCHAR (255) NOT NULL, -- 智能体名称
    status INT NOT NULL, -- 智能体状态
    health_status INT NOT NULL, -- 智能体健康状态
    category INT NOT NULL, -- 智能体广场分类，如：轨道交通/政务等
    auth_mode INT NOT NULL, -- 智能体鉴权模式
    build_type INT NOT NULL, -- 智能体构建类型，如：APP/DIFY
    publish_score INT NOT NULL, -- 智能体发布范围，如：platform/orgnization/project
    creator_id BIGINT NOT NULL, -- 创建者用户ID
    organization_id UUID, -- 组织ID
    project_id UUID, -- 项目ID
    has_web_ui BOOLEAN NOT NULL DEFAULT FALSE, -- 智能体是否有web ui
    web_url VARCHAR (255) NOT NULL, -- 智能体web ui地址
    is_recommend BOOLEAN NOT NULL DEFAULT FALSE, -- 是否推荐
    version BIGINT default 0, -- 版本ID
    current_cluster_id UUID,  -- 集群ID
    tags TEXT[], -- 智能体标签，字符串数组
    description TEXT, -- 智能体描述信息
    info JSONB NOT NULL, -- 智能体扩展信息，如：视频信息、swagger信息、帮助文档信息等
    recommend_at  TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 推荐时间
    deleted_at  TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 删除时间
    created_at  TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
-- 智能体元数据索引
-- 0. 先安装 pg_trgm：pg_trgm 是 PostgreSQL 官方扩展，支持相似文本快速搜索
CREATE EXTENSION IF NOT EXISTS pg_trgm;
-- 1. name 唯一约束
CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_name ON agents (name) WHERE deleted_at IS NULL;
-- 2. name 模糊查询：新增 trigram 表达式索引
CREATE INDEX IF NOT EXISTS idx_agent_name_trgm ON agents USING GIN (lower(name) gin_trgm_ops) WHERE deleted_at IS NULL;
-- 3. tags 精确查询
CREATE INDEX IF NOT EXISTS idx_agent_tags ON agents USING GIN(tags) WHERE deleted_at IS NULL;
-- 4. category 精确查询
CREATE INDEX IF NOT EXISTS idx_agent_category ON agents (category) WHERE deleted_at IS NULL;

-- 智能体路由表
CREATE TABLE IF NOT EXISTS agent_routings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL, -- 智能体ID
    host VARCHAR (255) NOT NULL, -- 智能体域名
    info JSONB NOT NULL, -- 智能体路由扩展，如：Service/EndpointSlice/HTTPRoute/BackendTLSPolicy配置
    deleted_at  TIMESTAMP WITH TIME ZONE DEFAULT NULL,
    created_at  TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
-- 智能体路由索引
CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_id ON agent_routings (agent_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_host ON agent_routings (host) WHERE deleted_at IS NULL;

-- 智能体健康检查表
CREATE TABLE IF NOT EXISTS agent_health_check (
    id UUID PRIMARY KEY,
    agent_id UUID NOT NULL,
    build_type INT NOT NULL, -- 智能体构建类型，如：APP/DIFY
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    timeout_seconds INT NOT NULL DEFAULT 2,
    health_status SMALLINT NOT NULL DEFAULT 0, -- 0: unknown, 1: healthy, 2: unhealthy
    last_check_at TIMESTAMPTZ NULL,
    next_check_at TIMESTAMPTZ NULL,
    consecutive_failures INT NOT NULL DEFAULT 0,
    last_error TEXT NULL,
    lock_owner VARCHAR(128) NULL, -- 分布式抢占锁
    lock_until TIMESTAMPTZ NULL,
    info JSONB NOT NULL, -- 智能体扩展信息，如：app_id, check_url
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);
-- 智能体健康检查表索引
CREATE UNIQUE INDEX IF NOT EXISTS uk_agent_health_check_agent_id
    ON agent_health_check (agent_id)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_agent_health_check_pick
    ON agent_health_check (enabled, next_check_at, lock_until)
    WHERE deleted_at IS NULL;
