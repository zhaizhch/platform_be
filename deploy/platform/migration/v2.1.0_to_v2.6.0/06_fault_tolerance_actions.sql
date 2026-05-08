-- 容错动作明细（平台容错）
-- 对应模型：internal/platformcenter/faulttolerance/model.FaultToleranceAction

CREATE TABLE IF NOT EXISTS fault_tolerance_actions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at  TIMESTAMPTZ,

    record_id      UUID NOT NULL,
    job_id         VARCHAR(64) NOT NULL,
    workload_type  VARCHAR(64) NOT NULL,
    node_name      VARCHAR(255) NOT NULL,
    pod_name       VARCHAR(255) NOT NULL,

    status      VARCHAR(16) NOT NULL DEFAULT 'PROCESSING',
    error_msg   TEXT
);

CREATE INDEX IF NOT EXISTS idx_fault_tolerance_actions_record_id
    ON fault_tolerance_actions (record_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_fault_tolerance_actions_job_created_at
    ON fault_tolerance_actions (job_id, created_at DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_fault_tolerance_actions_job_node
    ON fault_tolerance_actions (job_id, node_name)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_fault_tolerance_actions_pod_created_at
    ON fault_tolerance_actions (pod_name, created_at DESC)
    WHERE deleted_at IS NULL;

