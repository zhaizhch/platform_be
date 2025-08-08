
-- 对于组织/项目/队列，使用其id作为对应的volcano queue的name, 其name加为volcano queue的annotation；
-- 不再在表中增设volcano queue name相关字段

-- 组织表
CREATE TABLE IF NOT EXISTS organization (
    id UUID PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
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

CREATE INDEX IF NOT EXISTS idx_organization_status ON organization (status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_organization_creator ON organization (creator) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_organization_owner ON organization (owner) WHERE deleted_at IS NULL;
-- 用于查询已经删除但存储未删除的记录
CREATE INDEX IF NOT EXISTS idx_organization_deleted ON organization (status) WHERE deleted_at IS NOT NULL;


-- 项目表
CREATE TABLE IF NOT EXISTS project (
    id UUID PRIMARY KEY,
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

CREATE INDEX IF NOT EXISTS idx_project_status ON project (status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_project_creator ON project (creator) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_project_owner ON project (owner) WHERE deleted_at IS NULL;
-- 用于查询已经删除但存储未删除的记录
CREATE INDEX IF NOT EXISTS idx_project_deleted ON project (status) WHERE deleted_at IS NOT NULL;


-- 队列表
CREATE TABLE IF NOT EXISTS queue (
    id UUID PRIMARY KEY,
    -- queue name项目内唯一
    name VARCHAR(255) NOT NULL,
    creator BIGINT NOT NULL,
    keep_storage_on_delete BOOLEAN NOT NULL DEFAULT FALSE,
    description TEXT,
    status VARCHAR(63) NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_queue_status ON queue (status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_queue_creator ON queue (creator) WHERE deleted_at IS NULL;

-- 组织项目关系表
CREATE TABLE IF NOT EXISTS organization_project (
    id UUID PRIMARY KEY,
    -- 由于所有业务逻辑删除目前均为软删，ON DELETE CASCADE暂时对通过业务逻辑执行的不起实际作用
    organization_id UUID NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    UNIQUE (organization_id, project_id)
);

CREATE INDEX IF NOT EXISTS idx_organization_id ON organization_project (organization_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_project_id ON organization_project (project_id) WHERE deleted_at IS NULL;

-- 项目队列关系表
CREATE TABLE IF NOT EXISTS project_queue (
    id UUID PRIMARY KEY,
    -- 由于所有业务逻辑删除目前均为软删，ON DELETE CASCADE暂时对通过业务逻辑执行的不起实际作用
    project_id UUID NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    queue_id UUID NOT NULL REFERENCES queue(id) ON DELETE CASCADE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    UNIQUE (project_id, queue_id)
);

CREATE INDEX IF NOT EXISTS idx_project_queue_project ON project_queue (project_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_project_queue_queue ON project_queue (queue_id) WHERE deleted_at IS NULL;

-- 用户与所在组织/项目/队列关系表
CREATE TABLE IF NOT EXISTS user_peer_relations (
    id UUID PRIMARY KEY,
    -- 由于所有业务逻辑删除目前均为软删，ON DELETE CASCADE暂时对通过业务逻辑执行的不起实际作用
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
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
CREATE INDEX IF NOT EXISTS idx_user_peer ON user_peer_relations(user_id, peer_id) WHERE deleted_at IS NULL;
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
CREATE TABLE  IF NOT EXISTS user_relation_roles (
    id UUID PRIMARY KEY,
    -- 由于所有业务逻辑删除目前均为软删，ON DELETE CASCADE暂时对通过业务逻辑执行的不起实际作用
    user_peer_relation_id UUID NOT NULL REFERENCES user_peer_relations(id) ON DELETE CASCADE,
    role_id BIGINT NOT NULL REFERENCES roles(id),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    UNIQUE (user_peer_relation_id, role_id)
);

CREATE INDEX IF NOT EXISTS idx_role ON user_relation_roles(role_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_relation_id ON user_relation_roles(user_peer_relation_id) WHERE deleted_at IS NULL;