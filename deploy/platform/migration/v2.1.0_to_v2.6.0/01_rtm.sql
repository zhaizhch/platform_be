-- Label Studio 标注平台运行时（CPU）
-- 包含：Label Studio 主服务 + Label Studio Agent + Nginx 反向代理
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'app-rt26.1-labelstudio-amd64',
    'labelstudio_rt26.1-py3.12-cpu-amd64',
    'Label Studio 数据标注平台运行时，包含标注服务和Agent服务',
    'application',
    'UCI',
    true,
    false,
    NULL,
    '{
      "frameworks": ["labelstudio"],
      "machine_type": ["x86_64"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/aipilot-labelstudio:2.6.0-amd64",
      "envs": {
        "LOG_LEVEL": "INFO",
        "CSRF_COOKIE_SECURE": "1",
        "SESSION_COOKIE_SECURE": "1",
        "CSRF_COOKIE_HTTPONLY": "0",
        "SESSION_COOKIE_HTTPONLY": "1",
        "CSRF_COOKIE_SAMESITE": "Lax",
        "SESSION_COOKIE_SAMESITE": "Lax"
      },
      "launcher": "",
      "conda_home": "",
      "conda_envname": "",
      "resources": {
        "cpu":  1,
        "memory": 4096
      }
    }'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- Label Studio 标注平台运行时（CPU-arm64）
-- 包含：Label Studio 主服务 + Label Studio Agent + Nginx 反向代理
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'app-rt26.1-labelstudio-arm64',
    'labelstudio_rt26.1-py3.12-cpu-arm64',
    'Label Studio 数据标注平台运行时（arm64架构），包含标注服务和Agent服务',
    'application',
    'UCI',
    true,
    false,
    NULL,
    '{
      "frameworks": ["labelstudio"],
      "machine_type": ["aarch64"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/aipilot-labelstudio:2.6.0-arm64",
      "envs": {
        "LOG_LEVEL": "INFO",
        "CSRF_COOKIE_SECURE": "1",
        "SESSION_COOKIE_SECURE": "1",
        "CSRF_COOKIE_HTTPONLY": "0",
        "SESSION_COOKIE_HTTPONLY": "1",
        "CSRF_COOKIE_SAMESITE": "Lax",
        "SESSION_COOKIE_SAMESITE": "Lax"
      },
      "launcher": "",
      "conda_home": "",
      "conda_envname": "",
      "resources": {
        "cpu":  1,
        "memory": 4096
      }
    }'::jsonb
) ON CONFLICT (name) DO NOTHING;
