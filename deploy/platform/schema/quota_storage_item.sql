CREATE TABLE IF NOT EXISTS quota_storage_item (
                                    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
                                    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                    deleted_at TIMESTAMP WITH TIME ZONE,
                                    organization_id UUID,
                                    project_id UUID,
                                    user_id BIGINT,
                                    storage_quota_gib BIGINT,
                                    owner_type VARCHAR(255),
                                    owner_id VARCHAR(255),
                                    storage_quota_type VARCHAR(255),
                                    creator_id BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_quota_storage_item_oos ON quota_storage_item (owner_type, owner_id, storage_quota_type);