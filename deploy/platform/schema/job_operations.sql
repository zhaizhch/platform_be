CREATE TABLE IF NOT EXISTS job_operations (
   -- metadata --
   id              uuid      PRIMARY KEY      NOT NULL,
   job_id          uuid NOT NULL,
--    owner_id        INT,
--    queue_id        uuid NOT NULL,
--    project_id      uuid NOT NULL,
--    organization_id  uuid NOT NULL,
--    workload_type   VARCHAR(15) NOT NULL,
--    workload_id     uuid NOT NULL,
--    quota_id        uuid NOT NULL,
--    priority        VARCHAR(15) NOT NULL,
   created_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   updated_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   deleted_at      TIMESTAMP WITH TIME ZONE,
   
   -- status --
   phase           VARCHAR(15) DEFAULT 'OP_RECEIVED' NOT NULL,
   phase_reason    VARCHAR(63),
   phase_message   TEXT,
   executed        BOOLEAN DEFAULT FALSE,
   scheduled       BOOLEAN DEFAULT FALSE,
   scheduled_at    TIMESTAMP WITH TIME ZONE,
   executed_at     TIMESTAMP WITH TIME ZONE,
   -- spec --
   description              VARCHAR(63),    
   type                     VARCHAR(15) NOT NULL,
   k8s_objects              JSONB,
   job_quota_request_detail JSONB
);

CREATE INDEX IF NOT EXISTS idx_job_op_job_id ON job_operations (job_id);