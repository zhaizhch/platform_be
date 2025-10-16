DO $$
DECLARE
    platform_owner_id UUID := '00000000-0000-0000-0000-000000000001';
BEGIN

    -- aipilot-runtime-dl-rt25.1-py3.12:1.6.0-amd64
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        '8e23ff34-0700-4768-8e47-42ac44bb1571',
        'aipilot-runtime-dl-rt25.1-py3.12',
        '1.6.0-amd64',
        'AI运行时25.1, 提供Python 3.12环境上的各种常用的机器/深度学习库和框架',
        1,
        21186046213,
        B'0000000000000100',
        1,
        1,
        1,
        platform_owner_id,
        4,
        'aipilot-runtime-dl-rt25.1-py3.12:1.6.0-amd64',
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '8e23ff34-0700-4768-8e47-42ac44bb1571',
        'system.framework.PyTorch',
        '2.5.1'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '8e23ff34-0700-4768-8e47-42ac44bb1571',
        'system.framework.TensorFlow',
        '2.17.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;


    -- aipilot-runtime-vllm-cpu-rt25.1-py3.12:1.6.0-amd64
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        '4c4e1aa3-28cf-4a72-9282-0286016e4930',
        'aipilot-runtime-vllm-cpu-rt25.1-py3.12',
        '1.6.0-amd64',
        'AI推理运行时25.1, 提供Python 3.12环境上的推理框架',
        1,
        4035172496,
        B'0000000000000010',
        1,
        1,
        1,
        platform_owner_id,
        4,
        'aipilot-runtime-vllm-cpu-rt25.1-py3.12:1.6.0-amd64',
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '4c4e1aa3-28cf-4a72-9282-0286016e4930',
        'system.framework.PyTorch',
        '2.5.1'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '4c4e1aa3-28cf-4a72-9282-0286016e4930',
        'system.framework.TensorFlow',
        '2.17.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;


    -- aipilot-runtime-vllm-rt25.1-py3.12:1.6.0-amd64
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        'd99ab207-0723-4c4c-98d2-ea3fbe86155e',
        'aipilot-runtime-vllm-rt25.1-py3.12',
        '1.6.0-amd64',
        'AI推理运行时25.1, 提供Python 3.12和CUDA12.4环境上的推理框架',
        1,
        17297640789,
        B'0000000000000010',
        1,
        1,
        1,
        platform_owner_id,
        4,
        'aipilot-runtime-vllm-rt25.1-py3.12:1.6.0-amd64',
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'd99ab207-0723-4c4c-98d2-ea3fbe86155e',
        'system.framework.PyTorch',
        '2.5.1'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'd99ab207-0723-4c4c-98d2-ea3fbe86155e',
        'system.framework.TensorFlow',
        '2.17.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;


    -- mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-poc-llm-finetune:v1.3
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-poc-llm-finetune',
        'v1.3',
        'AI推理运行时25.1, 提供Python 3.10和天数智芯SDK4.2.0环境上的训练框架',
        1,
        26243053026,
        B'0000000000000100',
        1,
        1,
        1,
        platform_owner_id,
        4,
        'mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-poc-llm-finetune:v1.3',
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'system.framework.PyTorch',
        '2.5.1'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'system.framework.TensorFlow',
        '2.17.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;


    -- mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-customer-qwen3:v1.0
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        'e94a6a91-8575-4098-8dd7-ef8e5acb0fb4',
        'mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-customer-qwen3',
        'v1.0',
        'AI推理运行时25.1, 提供Python 3.10和天数智芯SDK4.2.0环境上的推理框架',
        1,
        35501923163,
        B'0000000000000010',
        1,
        1,
        1,
        platform_owner_id,
        4,
        'mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-customer-qwen3:v1.0',
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'e94a6a91-8575-4098-8dd7-ef8e5acb0fb4',
        'system.framework.PyTorch',
        '2.5.1'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'e94a6a91-8575-4098-8dd7-ef8e5acb0fb4',
        'system.framework.TensorFlow',
        '2.17.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;

END;
$$;