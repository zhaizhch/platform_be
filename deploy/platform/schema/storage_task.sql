-- storage_task stores the state of async directory create/delete operations
-- served by the storage manager module. Callers enqueue a task via grpc; a
-- worker pool picks the task up, invokes the underlying filesystem and
-- persists the resulting status. On service failover, all rows not in a
-- terminal status are re-enqueued to continue processing.
CREATE TABLE IF NOT EXISTS storage_task (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at      TIMESTAMP WITH TIME ZONE,
    -- target directory path, relative to the filesystem host root
    path            VARCHAR(1024) NOT NULL,
    -- operation type: "create" | "delete"
    op              VARCHAR(16)   NOT NULL,
    -- state machine: "pending" | "processing" | "succeeded" | "failed" | "cancelled"
    status          VARCHAR(16)   NOT NULL DEFAULT 'pending',
    -- retry bookkeeping
    retry_count     INTEGER       NOT NULL DEFAULT 0,
    max_retries     INTEGER       NOT NULL DEFAULT 10,
    -- latest error message on failure (may be empty)
    last_error      TEXT          NOT NULL DEFAULT '',
    -- populated once the task reaches a terminal status
    completed_at    TIMESTAMP WITH TIME ZONE,
    -- requester metadata, optional, used for troubleshooting only
    requester       VARCHAR(255)  NOT NULL DEFAULT ''
);

-- index on status so the failover scan and the inflight count queries are cheap
CREATE INDEX IF NOT EXISTS idx_storage_task_status ON storage_task (status);
-- index on path to help debugging / deduplication
CREATE INDEX IF NOT EXISTS idx_storage_task_path ON storage_task (path);
