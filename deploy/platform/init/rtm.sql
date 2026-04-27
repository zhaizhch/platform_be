-- ========================================
-- Built-in runtime definition Initialization Script v2
-- Purpose: Initialize system built-in runtime definition
-- ========================================

-- 推理运行时（CUDA）
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.12-infer-cuda',
    'dl-vllm_rt25.2-py3.12-cuda',
    'AI推理运行时25.2, 提供Python 3.12和CUDA12.4环境上的推理框架',
    'dl-inference',
    'UCI',
    true,
    false,
    NULL,
    '{
      "frameworks": ["vllm", "pytorch", "transformer"],
      "machine_type": ["x86_64"],
      "gpu_types": ["nvidia", "NV-H100", "NV-H800"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-rt25.2-py3.12:2.6.0-amd64",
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

-- 推理运行时（天数智芯）
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.10-infer-tianshu',
    'dl-vllm_rt25.2-py3.10-sdk4.2.0-bi150',
    'AI推理运行时25.2, 提供Python 3.10和天数智芯SDK4.2.0环境上的推理框架',
    'dl-inference',
    'UCI',
    false,
    false,
    NULL,
    '{
      "frameworks": ["vllm", "pytorch", "transformer"],
      "machine_type": ["x86_64"],
      "gpu_types": ["iluvatar", "BI-V150"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-customer-qwen3:v1.0",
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
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-ascend-rt25.2-py3.10:2.6.0-arm64",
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
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-cpu-rt25.2-py3.12:2.6.0-amd64",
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
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-cpu-rt25.2-py3.12:2.6.0-arm64",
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


-- 训练运行时（CUDA）
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.12-cuda',
    'dl-training_rt25.2-py3.12-cuda',
    'AI运行时25.2, 提供Python 3.12和CUDA12.4环境上的各种常用的机器/深度学习库和框架',
    'dl-training',
    'UCI',
    true,
    false,
    NULL,
    '{
      "frameworks": ["vllm", "pytorch", "transformer"],
      "machine_type": ["x86_64"],
      "gpu_types": ["nvidia", "NV-H100", "NV-H800"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.2-py3.12:2.6.0-amd64",
      "envs": {},
      "launcher": "/opt/uci/ai-platform/launcher/dlrun.sh",
      "conda_home": "/opt/conda",
      "conda_envname": "dlpy3",
      "resources": {
        "cpu":  1,
        "gpu":  1,
        "memory": 8192
      }
    }'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- 训练运行时（天数智芯）
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.10-tianshu',
    'dl-training_rt25.2-py3.10-sdk4.2.0-bi150',
    'AI推理运行时25.2, 提供Python 3.10和天数智芯SDK4.2.0环境上的训练框架',
    'dl-training',
    'UCI',
    false,
    false,
    NULL,
    '{
      "frameworks": ["vllm", "pytorch", "transformer"],
      "machine_type": ["x86_64"],
      "gpu_types": ["iluvatar", "BI-V150"]
    }'::jsonb,
    '{
      "labels": {},
      "annotations": {},
      "image": "hub.bjuci.io/ai-platform/mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-poc-llm-finetune:v1.3",
      "envs": {},
      "launcher": "/opt/uci/ai-platform/launcher/dlrun.sh",
      "conda_home": "",
      "conda_envname": "",
      "resources": {
        "cpu":  1,
        "gpu":  1,
        "memory": 8192
      }
    }'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- 训练运行时（CPU）
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.12',
    'dl-training_rt25.2-py3.12',
    'AI运行时25.2, 提供Python 3.12和CPU环境上的各种常用的机器/深度学习库和框架',
    'dl-training',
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
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.2-py3.12:2.6.0-amd64",
      "envs": {},
      "launcher": "/opt/uci/ai-platform/launcher/dlrun.sh",
      "conda_home": "/opt/conda",
      "conda_envname": "dlpy3",
      "resources": {
        "cpu":  1,
        "memory": 4096
      }
    }'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- 批量推理运行时（CUDA）
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
    (
        'rt25.2-py3.12-offline-infer-cuda',
        'dl-vllm_rt25.2-py3.12-cuda',
        'AI推理运行时25.2, 提供Python 3.12和CUDA12.4环境上的推理框架',
        'dl-inference',
        'UCI',
        true,
        false,
        NULL,
        '{
          "frameworks": ["vllm", "pytorch", "transformer"],
          "machine_type": ["x86_64"],
          "gpu_types": ["nvidia", "NV-H100", "NV-H800"]
        }'::jsonb,
        '{
          "labels": {},
          "annotations": {},
          "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-rt25.2-py3.12:2.6.0-amd64",
          "envs": {},
          "launcher": "/opt/uci/ai-platform/launcher/dlrun.sh",
          "conda_home": "",
          "conda_envname": "",
          "resources": {
            "cpu":  1,
            "gpu":  1,
            "memory": 8192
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

-- 通用 APP 默认运行时（占位符，用于 generic APP 的自定义后端）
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
