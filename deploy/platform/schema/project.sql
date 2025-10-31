
-- 对于组织/项目/队列，使用其id作为对应的volcano queue的name, 其name加为volcano queue的annotation；
-- 不再在表中增设volcano queue name相关字段

-- 组织表
CREATE TABLE IF NOT EXISTS organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL UNIQUE,
    creator BIGINT NOT NULL,
    owner BIGINT NOT NULL,
    -- keep_storage_on_delete 用于标记用户是否选择保留正处于删除过程中的项目的存储
    keep_storage_on_delete BOOLEAN NOT NULL DEFAULT FALSE,
    description TEXT,
    status VARCHAR(63) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_organization_status ON organizations (status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_organization_creator ON organizations (creator) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_organization_owner ON organizations (owner) WHERE deleted_at IS NULL;
-- 用于查询已经删除但存储未删除的记录
CREATE INDEX IF NOT EXISTS idx_organization_deleted ON organizations (status) WHERE deleted_at IS NOT NULL;


-- 项目表
CREATE TABLE IF NOT EXISTS projects (
    id UUID PRIMARY KEY  DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    -- name组织内唯一
    name VARCHAR(255) NOT NULL,
    creator BIGINT NOT NULL,
    owner BIGINT NOT NULL,
    keep_storage_on_delete BOOLEAN NOT NULL DEFAULT FALSE,
    description TEXT,
    status VARCHAR(63) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_project_status ON projects (status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_project_creator ON projects (creator) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_project_owner ON projects (owner) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_project_organization ON projects (organization_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_name_organization_deleted ON projects (name,organization_id) WHERE deleted_at IS NULL;
-- 用于查询已经删除但存储未删除的记录
CREATE INDEX IF NOT EXISTS idx_project_deleted ON projects (status) WHERE deleted_at IS NOT NULL;



-- 队列表
CREATE TABLE IF NOT EXISTS queues (
    id UUID PRIMARY KEY  DEFAULT gen_random_uuid(),
    -- 由于所有业务逻辑删除目前均为软删，ON DELETE CASCADE在业务逻辑执中不起实际作用
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    -- queue name项目内唯一
    name VARCHAR(255) NOT NULL,
    creator BIGINT NOT NULL,
    description TEXT,
    status VARCHAR(63) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_queue_status ON queues (status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_queue_creator ON queues (creator) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_queue_project ON queues (project_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_name_project_deleted ON queues (name,project_id) WHERE deleted_at IS NULL;

-- 用户与所在组织/项目/队列关系表
-- 注意：此表依赖于 iam.sql 中的 users 表，需确保 iam.sql 先执行
CREATE TABLE IF NOT EXISTS user_peer_relations (
    id UUID PRIMARY KEY  DEFAULT gen_random_uuid(),
    -- 由于所有业务逻辑删除目前均为软删，ON DELETE CASCADE在业务逻辑执中不起实际作用
    -- 延迟外键约束，避免执行顺序问题
    user_id BIGINT NOT NULL,
    peer_type VARCHAR(127) NOT NULL,
    peer_id UUID NOT NULL,
    status VARCHAR(63) NOT NULL, -- 用户在该组织/项目/队列中的状态
    keep_storage_on_delete BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    UNIQUE (user_id, peer_type, peer_id)
);

-- 用于查询用户和指定组织/项目的关系
CREATE INDEX IF NOT EXISTS idx_user_peer ON user_peer_relations(user_id, peer_id, peer_type) WHERE deleted_at IS NULL;
-- 用于查询用户所在的所有组织&项目
CREATE INDEX IF NOT EXISTS idx_user ON user_peer_relations(user_id) WHERE deleted_at IS NULL;
-- 用于查询用户所在的所有组织/项目
CREATE INDEX IF NOT EXISTS idx_user_peertype ON user_peer_relations(user_id, peer_type) WHERE deleted_at IS NULL;
-- 用于查询用于处于指定状态的所有组织&项目
CREATE INDEX IF NOT EXISTS idx_user_status ON user_peer_relations(user_id, status) WHERE deleted_at IS NULL;
-- 用于查询指定组织/项目中处于指定状态的所有用户
CREATE INDEX IF NOT EXISTS idx_peer_status ON user_peer_relations(peer_id, status) WHERE deleted_at IS NULL;
-- 用于查询所有组织/项目中处于指定状态的所有用户
CREATE INDEX IF NOT EXISTS idx_peertype_status ON user_peer_relations(peer_type, status) WHERE deleted_at IS NULL;
-- 用于查询指定组织/项目中已经删除但存储未删除的用户
CREATE INDEX IF NOT EXISTS idx_peer_status_deleted ON user_peer_relations (peer_id, status) WHERE deleted_at IS NOT NULL;
-- 用于查询所有关系中已经删除但存储未删除的用户
CREATE INDEX IF NOT EXISTS idx_status_deleted ON user_peer_relations (status) WHERE deleted_at IS NOT NULL;

-- 用户在关系中的角色，由于一个用户可在同一个组织/项目中有多个role, 因此分拆出该表;
-- 此表总是和user_peer_relations一起使用
CREATE TABLE IF NOT EXISTS user_relation_roles (
    id UUID PRIMARY KEY  DEFAULT gen_random_uuid(),
    -- 由于所有业务逻辑删除目前均为软删，ON DELETE CASCADE在业务逻辑执中不起实际作用
    user_peer_relation_id UUID NOT NULL REFERENCES user_peer_relations(id) ON DELETE CASCADE,
    role_id BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    UNIQUE (user_peer_relation_id, role_id)
);

CREATE INDEX IF NOT EXISTS idx_role ON user_relation_roles(role_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_relation_id ON user_relation_roles(user_peer_relation_id) WHERE deleted_at IS NULL;

-- 添加外键约束（延迟添加，确保 users 表已存在）
-- 如果 users 表不存在，此约束会失败，但测试框架会重试
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'users') THEN
        -- 检查外键约束是否已存在
        IF NOT EXISTS (
            SELECT 1 FROM information_schema.table_constraints 
            WHERE constraint_name = 'user_peer_relations_user_id_fkey'
        ) THEN
            ALTER TABLE user_peer_relations 
            ADD CONSTRAINT user_peer_relations_user_id_fkey 
            FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
        END IF;
    END IF;
END $$;