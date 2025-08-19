CREATE TABLE IF NOT EXISTS quota_package (
                               id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
                               created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                               updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                               deleted_at TIMESTAMP WITH TIME ZONE,
                               package_model VARCHAR(255) NOT NULL,
                               machine_model VARCHAR(255) NOT NULL,
                               accelerator_count INTEGER NOT NULL,
                               cpu_cores INTEGER NOT NULL,
                               host_mem_mib BIGINT NOT NULL,
                               creator_id BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_quota_package_m ON quota_package (machine_model);