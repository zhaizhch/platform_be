DO $$
DECLARE
    platform_owner_id UUID := '00000000-0000-0000-0000-000000000001';
BEGIN

    -- aipilot-runtime-dl-rt25.2-py3.12:2.6.0-amd64
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',  -- id
        'aipilot-runtime-dl-rt25.2-py3.12',  -- name
        '2.6.0-amd64',  -- tag
        'AI运行时25.2, 提供Python 3.12环境上的各种常用的机器/深度学习库和框架', -- description
        1, -- type, stock
        11381663334, -- size, 10.60GiB
        B'0000000000000100', -- used_for,
        5, -- source_type, stock 内置镜像
        1, -- status, active
        1, -- creator_id, admin
        platform_owner_id, -- owner_id, 平台所有者
        4, -- owner_type, platform
        'aipilot-runtime-dl-rt25.2-py3.12:2.6.0-amd64', -- fqin
        CURRENT_TIMESTAMP, -- created_at
        CURRENT_TIMESTAMP  -- updated_at
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.framework.PyTorch',
        '2.6.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.framework.TensorFlow',
        '2.17.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.framework.OpenMPI',
        '5.0.3'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.framework.DeepSpeed',
        '0.16.9'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.language.Python',
        '3.12.7'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.cuda',
        '12.4'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.os.name',
        'ubuntu'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.os.version',
        '22.04'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.accelerator_type.GPU',
        'true'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.accelerator_manufacturer',
        'Nvidia'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        '7ee0b59e-0568-11f1-9c0c-2fc0c92d3fc9',
        'system.accelerator',
        'NV-H100'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    -- aipilot-runtime-vllm-cpu-rt25.2-py3.12:2.6.0-amd64
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        'ad3ebf62-0568-11f1-ad99-0b258b785aae',  -- id
        'aipilot-runtime-vllm-cpu-rt25.2-py3.12',  -- name
        '2.6.0-amd64', -- tag
        'AI推理运行时25.2, 提供Python 3.12环境上的vLLM推理框架',  -- description
        1,  -- type, stock
        1256277934,  --size, 1.17GiB
        B'0000000000000010',  -- used_for, inference
        5,  -- source_type, stock 内置镜像
        1,  -- status, active
        1,  -- creator_id, admin
        platform_owner_id,  -- owner_id, 平台所有者
        4,  -- owner_type, platform
        'aipilot-runtime-vllm-cpu-rt25.2-py3.12:2.6.0-amd64',
        CURRENT_TIMESTAMP, -- created_at
        CURRENT_TIMESTAMP  -- updated_at
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ad3ebf62-0568-11f1-ad99-0b258b785aae',
        'system.framework.PyTorch',
        '2.6.0+cpu'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ad3ebf62-0568-11f1-ad99-0b258b785aae',
        'system.language.Python',
        '3.12.10'
    ) ON CONFLICT (image_id, key) DO NOTHING;


    -- aipilot-runtime-vllm-rt25.2-py3.12:2.6.0-amd64
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb', -- id
        'aipilot-runtime-vllm-rt25.2-py3.12', -- name
        '2.6.0-amd64', -- tag
        'AI推理运行时25.2, 提供Python 3.12和CUDA12.4环境上的vLLM推理框架', -- description
        1, -- type, stock
        14667313316, -- size, 13.66GiB
        B'0000000000000010', -- used_for, inference
        5, -- source_type, stock 内置镜像
        1, -- status, active
        1, -- creator_id, admin
        platform_owner_id,
        4, -- owner_type, platform
        'aipilot-runtime-vllm-rt25.2-py3.12:2.6.0-amd64',
        CURRENT_TIMESTAMP, -- created_at
        CURRENT_TIMESTAMP  -- updated_at
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.framework.PyTorch',
        '2.9.0+cu129'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.framework.vLLM',
        '0.11.2+cu129'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.framework.NIXL',
        '0.7.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.framework.Ray',
        '2.51.1'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.language.Python',
        '3.12.11'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.language.LMCACHE',
        '0.3.9.post2'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.cuda',
        '12.8'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.os.name',
        'ubuntu'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.os.version',
        '22.04'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.accelerator_type.GPU',
        'true'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.accelerator_manufacturer',
        'Nvidia'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'ca099b26-0568-11f1-940b-33b7482b60bb',
        'system.accelerator',
        'NV-H100'
    ) ON CONFLICT (image_id, key) DO NOTHING;


    -- mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-poc-llm-finetune:v1.3
    INSERT INTO images (
        id, name, tag, description, type, size,
        used_for, source_type, status, creator_id,
        owner_id, owner_type,
        fqin, created_at, updated_at
    ) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',  -- id
        'mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-poc-llm-finetune',  -- name
        'v1.3',  -- tag
        'AI推理运行时25.2, 提供Python 3.10和天数智芯SDK4.2.0环境上的训练框架',  -- description
        1,  -- type, stock
        11113227878,  -- size, 10.35GiB
        B'0000000000000100',  -- used_for, training
        5,  -- source_type， stock 内置镜像
        1,  -- status, active
        1,  -- creator_id, admin
        platform_owner_id,  -- owner_id, 平台所有者
        4,  -- owner_type, platform
        'mr-bi150-4.2.0-x86-ubuntu20.04-py3.10-poc-llm-finetune:v1.3',  -- fqin
        CURRENT_TIMESTAMP,  -- created_at
        CURRENT_TIMESTAMP   -- updated_at
    ) ON CONFLICT (id) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'system.framework.PyTorch',
        '2.4.1'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'system.framework.TensorFlow',
        '2.12.0'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'system.language.Python',
        '3.10.12'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'system.accelerator_type.GPU',
        'true'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'system.accelerator_manufacturer',
        'Iluvatar'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'dace89a3-ed40-43f9-96b7-ee07e96119cf',
        'system.accelerator',
        'BI-V150'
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
        'AI推理运行时25.2, 提供Python 3.10和天数智芯SDK4.2.0环境上的推理框架',
        1,
        13368085709,  -- size, 12.45GiB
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
        '2.4.1'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'e94a6a91-8575-4098-8dd7-ef8e5acb0fb4',
        'system.framework.vLLM',
        '0.7.3'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'e94a6a91-8575-4098-8dd7-ef8e5acb0fb4',
        'system.language.Python',
        '3.10.12'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'e94a6a91-8575-4098-8dd7-ef8e5acb0fb4',
        'system.accelerator_type.GPU',
        'true'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'e94a6a91-8575-4098-8dd7-ef8e5acb0fb4',
        'system.accelerator_manufacturer',
        'Iluvatar'
    ) ON CONFLICT (image_id, key) DO NOTHING;

    INSERT INTO image_labels (image_id, key, value) VALUES
    (
        'e94a6a91-8575-4098-8dd7-ef8e5acb0fb4',
        'system.accelerator',
        'BI-V150'
    ) ON CONFLICT (image_id, key) DO NOTHING;

END;
$$;