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
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-rt25.2-py3.12:2.0.0-amd64",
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
    'dl-vllm_rt25.1-py3.10-sdk4.2.0-bi150',
    'AI推理运行时25.1, 提供Python 3.10和天数智芯SDK4.2.0环境上的推理框架',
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

-- 推理运行时（CPU）
INSERT INTO runtime_definitions (
    name, display_name, description, runtime_type, author, builtin, deprecated, project_id, tags, definition
) VALUES
(
    'rt25.2-py3.12-infer',
    'dl-vllm_rt25.2-py3.12',
    'AI推理运行时25.2, 提供Python 3.12和CUDA12.4环境上的推理框架',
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
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-cpu-rt25.2-py3.12:2.0.0-amd64",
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
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.2-py3.12:2.0.0-amd64",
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
    'dl-training_rt25.1-py3.10-sdk4.2.0-bi150',
    'AI推理运行时25.1, 提供Python 3.10和天数智芯SDK4.2.0环境上的训练框架',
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
      "image": "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.2-py3.12:2.0.0-amd64",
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
          "image": "hub.bjuci.io/ai-platform/aipilot-runtime-vllm-rt25.2-py3.12:2.0.0-amd64",
          "envs": {},
          "launcher": "sh -c \"set -e\ncd ${DL_TOP_DIR:-/opt/uci/ai-platform}; cd launcher;\npython3 offline_%s.py \n\"",
          "conda_home": "",
          "conda_envname": "",
          "resources": {
            "cpu":  1,
            "gpu":  1,
            "memory": 8192
          }
        }'::jsonb
    ) ON CONFLICT (name) DO NOTHING;