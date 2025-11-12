-- 工单表
CREATE TABLE IF NOT EXISTS ticket (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title VARCHAR(200) NOT NULL,
    description TEXT,
    status VARCHAR(50) NOT NULL, -- TICKET_STATUS: TO_BE_PROCESSED, PROCESSING, TO_BE_ACCEPTED, CLOSE, REJECTED
    type VARCHAR(50) NOT NULL, -- TICKET_TYPE: DATA_IMPORT, MODEL_IMPORT
    creator_id BIGINT NOT NULL,
    organization_id UUID, -- 组织ID
    project_id UUID, -- 项目ID
    admin_operator_id BIGINT,
    extra_info JSONB NOT NULL, -- 存储 DataImportInfo, ModelImportInfo, or general_info
    restart INTEGER DEFAULT 0, -- 表示重启次数（0没有）
    -- duration BIGINT, -- 工单处理时间，单位：秒，非终态为空(最新prd终态工单不展示该字段，废弃)
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP WITH TIME ZONE
);

-- 主表索引 - 基于 deleted_at=null 的查询优化
CREATE INDEX IF NOT EXISTS idx_ticket_organization_id ON ticket (organization_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_ticket_project_id ON ticket (project_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_ticket_created_at ON ticket (created_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_ticket_title ON ticket (title) WHERE deleted_at IS NULL;
-- 防止非终态工单重复创建（仅针对 DATA_IMPORT 和 MODEL_IMPORT 类型）
CREATE UNIQUE INDEX IF NOT EXISTS ux_ticket_nonfinal ON ticket (TYPE, (extra_info ->> 'version_id'))
WHERE
	status IN ('TO_BE_PROCESSED', 'PROCESSING', 'TO_BE_ACCEPTED')
	AND type IN ('DATA_IMPORT', 'MODEL_IMPORT')
	AND deleted_at IS NULL;

-- 复合索引 - 支持列表查询的常见过滤条件组合
CREATE INDEX IF NOT EXISTS idx_ticket_extra_info_dataset_version ON ticket ((extra_info->>'dataset_id'), (extra_info->>'version_id')) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_ticket_org_project_type ON ticket (organization_id, project_id, type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_ticket_org_project_status ON ticket (organization_id, project_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_ticket_org_project_created_at ON ticket (organization_id, project_id, created_at) WHERE deleted_at IS NULL;

-- 工单活动日志表
CREATE TABLE IF NOT EXISTS ticket_log (
    id BIGSERIAL PRIMARY KEY,
    ticket_id UUID NOT NULL,
    operator_id BIGINT NOT NULL,
    action VARCHAR(50) NOT NULL, -- TICKET_ACTION: CREATE, ACCEPT, CANCEL, REJECT, COMPLETE, ACCEPTANCE_PASS, ACCEPTANCE_FAIL
    old_status VARCHAR(50), -- 初始创建时，为空
    new_status VARCHAR(50),
    comment TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP WITH TIME ZONE
);

-- 日志表索引
CREATE INDEX IF NOT EXISTS idx_ticket_log_ticket_id ON ticket_log (ticket_id) WHERE deleted_at IS NULL;