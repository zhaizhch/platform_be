-- 节点故障处理记录（平台容错）
-- 对应模型：internal/platformcenter/faulttolerance/model.NodeFaultRecord
CREATE TABLE IF NOT EXISTS node_fault_records (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at       TIMESTAMPTZ,

    node_name        VARCHAR(255) NOT NULL,
    fault_type       VARCHAR(255) NOT NULL,
    fault_level      VARCHAR(255) NOT NULL,
    remediation_scope VARCHAR(32) NOT NULL,
    alert_timestamp  BIGINT NOT NULL,
    detail_message   TEXT,
    status                   VARCHAR(32) NOT NULL DEFAULT 'PENDING',
    processing_claimed_at    TIMESTAMPTZ,
    error_msg                TEXT
);

-- 防抖核心查询：
-- WHERE node_name = ? AND fault_type = ? ORDER BY created_at DESC LIMIT 1
CREATE INDEX IF NOT EXISTS idx_node_fault
    ON node_fault_records (node_name, fault_type, created_at DESC)
    WHERE deleted_at IS NULL;

-- 同一节点 + 告警时刻唯一（仅未删除行）；防监控重复上报落多条有效记录
CREATE UNIQUE INDEX IF NOT EXISTS idx_node_fault_records_node_alert_ts_unique
    ON node_fault_records (node_name, alert_timestamp)
    WHERE deleted_at IS NULL;

-- 便于按状态拉取处理队列/审计查询
CREATE INDEX IF NOT EXISTS idx_node_fault_records_status_created_at
    ON node_fault_records (status, created_at DESC)
    WHERE deleted_at IS NULL;
