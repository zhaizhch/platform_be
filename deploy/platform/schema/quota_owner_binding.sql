CREATE TABLE IF NOT EXISTS quota_owner_binding (
                                         id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
                                         created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                         updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                         deleted_at TIMESTAMP WITH TIME ZONE,
                                         quota_id UUID NOT NULL,
                                         owner_id UUID NOT NULL,
                                         owner_type VARCHAR(255),
                                         organization_id UUID,
                                         project_id UUID,
                                         queue_id UUID,
                                         creator_id BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_quota_owner_binding_q ON quota_owner_binding (quota_id);
CREATE INDEX IF NOT EXISTS idx_quota_owner_binding_oo ON quota_owner_binding (owner_type, owner_id);
CREATE INDEX IF NOT EXISTS idx_quota_owner_binding_op ON quota_owner_binding (organization_id, project_id);
