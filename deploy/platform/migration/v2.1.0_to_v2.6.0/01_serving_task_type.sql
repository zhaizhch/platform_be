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
