CREATE TABLE IF NOT EXISTS jobs (
   -- metadata --
   id              uuid      PRIMARY KEY      NOT NULL,
   owner_id        BIGINT,
   queue_id        uuid NOT NULL,
   project_id      uuid NOT NULL,
   organization_id uuid NOT NULL,
   workload_type   VARCHAR(15) NOT NULL,
   workload_id     uuid NOT NULL,
   quota_id        uuid NOT NULL,
   priority        VARCHAR(15) NOT NULL,
   model_refs      JSONB,
   dataset_refs    JSONB,
   created_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   updated_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   deleted_at      TIMESTAMP WITH TIME ZONE,
   -- status --
   state           VARCHAR(15) DEFAULT 'PENDING' NOT NULL,
   state_reason    VARCHAR(63),
   state_message   TEXT,
   display_state   VARCHAR(15) DEFAULT 'PENDING' NOT NULL,
   started_at      TIMESTAMP WITH TIME ZONE,
   finished_at     TIMESTAMP WITH TIME ZONE,
   latest_op_id    uuid NOT NULL,
   latest_op_type  VARCHAR(15) NOT NULL,
   latest_op_phase VARCHAR(15) NOT NULL,
   -- spec --
   k8s_objects              JSONB,
   job_quota_request_detail JSONB
);

CREATE INDEX IF NOT EXISTS idx_job_del_created ON jobs (deleted_at, created_at);
CREATE INDEX IF NOT EXISTS idx_job_del_proj ON jobs (deleted_at, project_id);