CREATE TABLE IF NOT EXISTS jobs (
   id              uuid      PRIMARY KEY      NOT NULL,
   owner_id        INT,
   queue_id        uuid NOT NULL,
   project_id      uuid NOT NULL,
   orgnization_id  uuid NOT NULL,
   workload_type   VARCHAR(63) NOT NULL,
   workload_id     uuid NOT NULL,
   quota_id        uuid NOT NULL,
   priority        VARCHAR(15) NOT NULL,
   state           VARCHAR(63) DEFAULT 'CREATED' NOT NULL,
   created_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   updated_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   deleted_at      TIMESTAMP WITH TIME ZONE
);

CREATE INDEX ecda ON jobs (created_at, deleted_at);