CREATE TABLE IF NOT EXISTS job_pods (
   -- metadata --
   id              uuid      PRIMARY KEY      NOT NULL,
   name            VARCHAR(255) NOT NULL,
   job_id          uuid NOT NULL,
   workload_type   VARCHAR(15) NOT NULL,
   workload_id     uuid NOT NULL,
   created_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   updated_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   deleted_at      TIMESTAMP WITH TIME ZONE,
   -- status --
   state           VARCHAR(63) NOT NULL,
   state_reason    VARCHAR(63),
   containers      JSONB
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_job_pods_unique
ON job_pods (name);