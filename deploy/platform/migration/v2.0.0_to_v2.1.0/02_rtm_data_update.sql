-- 将以下 4 个 runtime 的镜像 tag 从 2.0.0 升级为 2.1.0（逐条更新，避免单条大批量更新导致连接/服务异常）
UPDATE runtime_definitions
SET definition = jsonb_set(definition, '{image}', '"hub.bjuci.io/ai-platform/aipilot-runtime-vllm-rt25.2-py3.12:2.1.0-amd64"')
WHERE name = 'rt25.2-py3.12-infer-cuda';

UPDATE runtime_definitions
SET definition = jsonb_set(definition, '{image}', '"hub.bjuci.io/ai-platform/aipilot-runtime-vllm-cpu-rt25.2-py3.12:2.1.0-amd64"')
WHERE name = 'rt25.2-py3.12-infer';

UPDATE runtime_definitions
SET definition = jsonb_set(definition, '{image}', '"hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.2-py3.12:2.1.0-amd64"')
WHERE name = 'rt25.2-py3.12-cuda';

UPDATE runtime_definitions
SET definition = jsonb_set(definition, '{image}', '"hub.bjuci.io/ai-platform/aipilot-runtime-vllm-rt25.2-py3.12:2.1.0-amd64"')
WHERE name = 'rt25.2-py3.12-offline-infer-cuda';

-- 推理运行时（华为Ascend）
-- source: quay.io/ascend/vllm-ascend:v0.11.0
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.10-infer-huawei',
    'dl-vllm_rt25.2-py3.10-ascend',
    'AI推理运行时25.2, 提供Python 3.10和华为升腾CANN8.1环境上的vLLM推理框架',
    'dl-inference',
    'UCI',
    false,
    false,
    NULL,
    '{
      "frameworks": ["vllm", "pytorch", "transformer"],
      "machine_type": ["aarch64"],
      "gpu_types": ["ascend", "910b", "920b"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-ascend-rt25.2-py3.10:2.1.0-arm64",
      "envs": {},
      "launcher": "/opt/uci/ai-platform/launcher/dlserv.sh",
      "conda_home": "",
      "conda_envname": "",
      "resources": {
        "cpu":  1,
        "gpu":  1,
        "memory": 8192
      }
    }'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- 推理运行时（CPU-amd64）
-- source: public.ecr.aws/q9t5s3a7/vllm-cpu-release-repo:v0.12.0
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.12-infer-cpu',
    'dl-vllm_rt25.2-py3.12-cpu',
    'AI推理运行时25.2, 提供Python 3.12和amd64架构CPU环境上的vLLM推理框架',
    'dl-inference',
    'UCI',
    true,
    false,
    NULL,
    '{
      "frameworks": ["vllm", "pytorch", "transformer"],
      "machine_type": ["x86_64"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-cpu-rt25.2-py3.12:2.1.0-amd64",
      "envs": {},
      "launcher": "/opt/uci/ai-platform/launcher/dlserv.sh",
      "conda_home": "",
      "conda_envname": "",
      "resources": {
        "cpu":  1,
        "memory": 4096
      }
    }'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- 推理运行时（CPU-arm64）
-- source: public.ecr.aws/q9t5s3a7/vllm-arm64-cpu-release-repo:v0.12.0
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.12-infer-cpu-arm64',
    'dl-vllm_rt25.2-py3.12-cpu-arm64',
    'AI推理运行时25.2, 提供Python 3.12和arm64架构CPU环境上的vLLM推理框架',
    'dl-inference',
    'UCI',
    true,
    false,
    NULL,
    '{
      "frameworks": ["vllm", "pytorch", "transformer"],
      "machine_type": ["aarch64"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-cpu-rt25.2-py3.12:2.1.0-arm64",
      "envs": {},
      "launcher": "/opt/uci/ai-platform/launcher/dlserv.sh",
      "conda_home": "",
      "conda_envname": "",
      "resources": {
        "cpu":  1,
        "memory": 4096
      }
    }'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- 自定义推理运行时（占位符，用于用户自定义后端）
-- 当 serving_config.runtime_name = "custom" 时使用此运行时定义
-- 用户必须提供 runtime_image 和 custom_backend.command
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
    (
        'custom',
        'Custom Inference Runtime',
        '自定义推理运行时，用户需要提供自定义镜像和启动命令',
        'dl-inference',
        'UCI',
        true,
        false,
        NULL,
        '{
          "frameworks": ["custom"],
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