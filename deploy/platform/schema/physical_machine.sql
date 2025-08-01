CREATE TABLE physical_machine (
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
                                  cpu_cores_limit INTEGER,
                                  host_mem_mib_limit BIGINT,
                                  creator_id BIGINT NOT NULL,
                                  device_memory_name VARCHAR(255),
                                  device_memory_unit INTEGER
);