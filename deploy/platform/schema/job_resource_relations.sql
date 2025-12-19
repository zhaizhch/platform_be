CREATE TABLE IF NOT EXISTS job_resource_relations (
   id                    uuid      PRIMARY KEY      NOT NULL,
   job_id                uuid NOT NULL,
   resource_id           uuid NOT NULL,
   version_id            uuid NOT NULL,
   resource_type         VARCHAR(15) NOT NULL,
   model_type            VARCHAR(15),
   owner_type            INTEGER,
   created_at            TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   updated_at            TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
   deleted_at            TIMESTAMP WITH TIME ZONE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_job_resource_unique
ON job_resource_relations (job_id, resource_id, version_id);

CREATE INDEX IF NOT EXISTS idx_job_resource_id ON job_resource_relations (resource_id);

CREATE INDEX IF NOT EXISTS idx_job_resource_version_id ON job_resource_relations (version_id);