CREATE TABLE IF NOT EXISTS physical_machine (
                                  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
                                  created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                  updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                  deleted_at TIMESTAMP WITH TIME ZONE,
                                  cluster_id UUID NOT NULL,
                                  machine_model VARCHAR(255),
                                  machine_count INTEGER,
                                  accelerator_resource_name VARCHAR(255),
                                  accelerator_model VARCHAR(255),
                                  accelerator_count INTEGER,
                                  cpu_cores INTEGER,
                                  host_mem_mib INTEGER,
                                  device_mem_gib INTEGER,
                                  cpu_cores_limit INTEGER,
                                  host_mem_mib_limit BIGINT,
                                  creator_id BIGINT NOT NULL,
                                  device_memory_name VARCHAR(255),
                                  device_memory_unit INTEGER,
                                  vendor VARCHAR(255),
                                  arch VARCHAR(255),
                                  rdma_shared_count INTEGER
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_physical_machine_machine_model_unique ON physical_machine(machine_model) WHERE
    deleted_at IS NULL;