CREATE TABLE IF NOT EXISTS quota_computing_item (
                                      id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
                                      created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                      updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                      deleted_at TIMESTAMP WITH TIME ZONE,
                                      quota_id UUID NOT NULL,
                                      priority VARCHAR(255),
                                      machine_model VARCHAR(255),
                                      accelerator_count INTEGER,
                                      cpu_cores INTEGER,
                                      host_mem_mib BIGINT,
                                      creator_id BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_quota_computing_item_mpq ON quota_computing_item (machine_model, priority, quota_id);