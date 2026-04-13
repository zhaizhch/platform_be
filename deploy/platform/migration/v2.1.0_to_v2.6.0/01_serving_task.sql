-- 升级 infer_serving 表：新增 task_type 列及索引
-- task_type 范围编码：
--   0:   向后兼容（代码层等同 100）
--   100: INFERENCE/LLM（大模型推理，默认）
--   101: INFERENCE_FUNCTION（带模型函数推理，预留）
--   300: APP_GENERAL（通用自定义应用）
--   301: APP_AGENT（AI Agent）
--   302: APP_MCP_SERVER（MCP 协议服务器）
ALTER TABLE infer_serving
    ADD COLUMN IF NOT EXISTS task_type SMALLINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_infer_serving_task_type
    ON infer_serving (task_type) WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS udx_infer_serving_custom_hostname_active
ON infer_serving ((serving_config #>> '{custom_backend,custom_hostname}'))
WHERE deleted_at IS NULL
  AND (serving_config #>> '{custom_backend,custom_hostname}') IS NOT NULL
  AND (serving_config #>> '{custom_backend,custom_hostname}') <> '';

-- 新增通用 APP 默认运行时定义
-- 当 serving_config.runtime_name = "app-default" 时使用此运行时定义
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
    (
        'app-default',
        'Application Default Runtime',
        '通用 APP 自定义运行时，用户需要提供自定义镜像和启动命令/entrypoint',
        'application',
        'UCI',
        true,
        false,
        NULL,
        '{
          "frameworks": [],
          "machine_type": ["x86_64", "aarch64"]
        }'::jsonb,
        '{
          "labels": {},
          "annotations": {},
          "image": "",
          "envs": {},
          "launcher": "",
          "conda_home": "",
          "conda_envname": "",
          "resources": {
            "cpu":  1,
            "memory": 4096
          }
        }'::jsonb
    ) ON CONFLICT (name) DO NOTHING;

UPDATE infer_serving
SET job_id = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE deleted_at IS NULL
  AND job_id = '00000000-0000-0000-0000-000000000000'::uuid;

-- infer_serving 领域事件（状态快照 + 操作审计）；STATE 行参与 Outbox（published_at），ACTION 不投递 MQ
CREATE TABLE IF NOT EXISTS infer_serving_event (
    id BIGSERIAL PRIMARY KEY,
    task_id UUID NOT NULL,
    occurred_at TIMESTAMPTZ(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    event_category SMALLINT NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    state INT,
    ongoing_status INT,
    job_id UUID,
    epoch INT,
    prev_state INT,
    prev_ongoing_status INT,
    actor_type VARCHAR(32),
    actor_id BIGINT,
    source VARCHAR(32),
    correlation_id VARCHAR(64),
    payload JSONB,
    published_at TIMESTAMPTZ(3)
);

CREATE INDEX IF NOT EXISTS idx_infer_serving_event_task_id ON infer_serving_event (task_id, id);
CREATE INDEX IF NOT EXISTS idx_infer_serving_event_outbox ON infer_serving_event (event_category, published_at, id);
CREATE INDEX IF NOT EXISTS idx_infer_serving_event_purge ON infer_serving_event (occurred_at);

-- Outbox 唤醒：插入待投递 STATE 行时通知监听方（InferCenter leader LISTEN），避免大表下依赖高频轮询
CREATE OR REPLACE FUNCTION infer_serving_event_notify_outbox() RETURNS TRIGGER AS $$
BEGIN
  IF NEW.event_category = 1 AND NEW.published_at IS NULL THEN
    PERFORM pg_notify('infer_serving_event_outbox', '');
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_infer_serving_event_outbox_notify ON infer_serving_event;
CREATE TRIGGER trg_infer_serving_event_outbox_notify
  AFTER INSERT ON infer_serving_event
  FOR EACH ROW
  EXECUTE PROCEDURE infer_serving_event_notify_outbox();