CREATE TABLE quota_package (
                               id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
                               created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                               updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                               deleted_at TIMESTAMP WITH TIME ZONE,
                               package_model INTEGER,
                               machine_model VARCHAR(255),
                               accelerator_count INTEGER,
                               cpu_cores INTEGER,
                               host_mem_mib BIGINT,
                               creator_id BIGINT NOT NULL
);
CREATE INDEX quota_package_m ON quota_package (machine_model);