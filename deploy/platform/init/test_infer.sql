-- ================================================
-- Purpose: 仅用于推理服务的localfvt测试记录，不要上生产
-- ================================================

INSERT INTO infer_serving (
    id, name, version, organization_id, project_id, creator_id, state, job_id,
    desired_replicas, created_at, updated_at, started_at, deploy_mode, model_info,
    resources, service_config, ongoing_status, dataplane_info, last_replicas, description, epoch
) VALUES (
    '12345678-abcd-7890-abcd-1234567890ab'::uuid,
    'qwen-7b-chat-service',
    'v1',
    'a1b2c3d4-e5f6-7890-abcd-1234567890ab'::uuid,
    'b2c3d4e5-f6a7-8901-bcde-2345678901bc'::uuid,
    1001,
    2, -- Running
    'c3d4e5f6-a7b8-9012-cdef-3456789012cd'::uuid,
    2,
    NOW() - INTERVAL '1 hour',
    NOW(),
    NOW() - INTERVAL '50 minutes',
    0,
    '{"id": "550e8400-e29b-41d4-a716-446655440001", "revision": "v1.0.3", "type": "vllm", "served_name": "qwen-7b", "attributes": {"quantization": "awq", "max_model_len": "4096"}}'::jsonb,
    '{"queue_id": "default", "priority": "high", "resource": {"nodes": 1, "resource_per_node": {"cpu": 8, "memory": "32Gi", "gpu": 1, "gpu_memory": "24Gi"}}}'::jsonb,
    '{"runtime_name": "vllm", "runtime_image": "vllm/vllm:v0.5.0", "user_launcher": "python -m vllm.entrypoints.openai.api_server", "user_args": ["--model", "/models/qwen-7b-chat", "--served-model-name", "qwen-7b", "--max-model-len", "4096"], "user_envs": {"CUDA_VISIBLE_DEVICES": "0"}, "vllm_params": {"tensor_parallel_size": 1, "max_num_seqs": 256}}'::jsonb,
    1,
    '{"endpoint": "http://10.0.0.101:8000", "status": 2}'::jsonb,
    '{"replicas": 2, "p_replicas": 0, "d_replicas": 0, "min_replicas": 1, "min_p_replicas": 0, "min_d_replicas": 0}'::jsonb,
    'Qwen 7B Chat 模型在线推理服务，单卡部署，支持 OpenAI API',
    1
);

INSERT INTO infer_serving (
    id, name, version, organization_id, project_id, creator_id, state, job_id,
    desired_replicas, created_at, updated_at, started_at, deploy_mode, model_info,
    resources, service_config, ongoing_status, dataplane_info, last_replicas, description, epoch
) VALUES (
    gen_random_uuid(),
    'llama3-70b-pd-service',
    'v2',
    'a1b2c3d4-e5f6-7890-abcd-1234567890ab'::uuid,
    'b2c3d4e5-f6a7-8901-bcde-2345678901bc'::uuid,
    7,
    3, -- Scaling
    'd4e5f6a7-b8c9-0123-defa-4567890123de'::uuid,
    4,
    NOW() - INTERVAL '2 hours',
    NOW(),
    NOW() - INTERVAL '1 hour 30 minutes',
    1001,
    '{"id": "550e8400-e29b-41d4-a716-446655440001", "revision": "meta-llama3-70b-instruct-hf", "type": "transformers", "served_name": "llama3-70b", "attributes": {"quantization": "fp16", "max_model_len": "8192"}}'::jsonb,
    '{"queue_id": "high-priority", "priority": "critical", "roleset": {"p_replicas": 2, "prefill": {"nodes": 1, "resource_per_node": {"cpu": 16, "memory": "128Gi", "gpu": 4, "gpu_memory": "80Gi"}}, "d_replicas": 2, "decoder": {"nodes": 1, "resource_per_node": {"cpu": 8, "memory": "64Gi", "gpu": 2, "gpu_memory": "40Gi"}}}}'::jsonb,
    '{"runtime_name": "trt-llm", "runtime_image": "nvcr.io/nvidia/tritonserver:24.05-trtllm-python-py3", "user_launcher": "tritonserver", "user_args": ["--model-repository=/models/llama3-70b-pd", "--allow-grpc=true", "--allow-http=true"], "user_envs": {"TRITON_MODEL_OVERRIDE_GPU_MEMORY_FRACTION": "0.9"}, "vllm_params": null}'::jsonb,
    2,
    '{"endpoint": "http://10.0.0.102:8001", "status": 2}'::jsonb,
    '{"replicas": 4, "p_replicas": 2, "d_replicas": 2, "min_replicas": 2, "min_p_replicas": 1, "min_d_replicas": 1}'::jsonb,
    'Llama3 70B P/D 分离部署，Prefill 与 Decoder 独立扩缩容',
    3
);

INSERT INTO infer_serving (
    id, name, version, organization_id, project_id, creator_id, state, job_id,
    desired_replicas, created_at, updated_at, deploy_mode, model_info,
    resources, service_config, ongoing_status, last_replicas, description, epoch
) VALUES (
    gen_random_uuid(),
    'bge-small-zh-embedding',
    'v1',
    'a1b2c3d4-e5f6-7890-abcd-1234567890ab'::uuid,
    'b2c3d4e5-f6a7-8901-bcde-2345678901bc'::uuid,
    10002,
    1, -- Pending
    null,
    1,
    NOW() - INTERVAL '30 minutes',
    NOW(),
    0,
    '{"id": "550e8400-e29b-41d4-a716-446655440004", "revision": "v1.5", "type": "sentence-transformers", "served_name": "bge-small-zh", "attributes": {"max_seq_length": "512"}}'::jsonb,
    '{"queue_id": "cpu-queue", "priority": "low", "resource": {"nodes": 1, "resource_per_node": {"cpu": 2, "memory": "4Gi"}}}'::jsonb,
    '{"runtime_name": "sentence-transformers", "runtime_image": "python:3.10-slim", "user_launcher": "python app.py", "user_args": ["--model-name", "bge-small-zh"], "user_envs": {"MODEL_PATH": "/models/bge-small-zh"}, "vllm_params": null}'::jsonb,
    0,
    '{"replicas": 1, "p_replicas": 0, "d_replicas": 0, "min_replicas": 1, "min_p_replicas": 0, "min_d_replicas": 0}'::jsonb,
    '中文句向量模型 BGE-Small，纯 CPU 推理，测试用途',
    0
);
