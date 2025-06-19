CREATE TABLE job
(
    id             uuid NOT NULL,
    created_at     TIMESTAMP,
    updated_at     TIMESTAMP,
    deleted_at     TIMESTAMP,
    native_cluster VARCHAR(256) NOT NULL,
    PRIMARY KEY (id)
);

CREATE INDEX ecda ON job (created_at, deleted_at);