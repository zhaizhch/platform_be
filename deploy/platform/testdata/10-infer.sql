-- 推理服务资产（覆盖 平台/组织/项目/个人 四种层级）
-- 1个平台共享
-- 3个组织共享 （2个组织1， 1个组织2）
-- 3个项目共享 （组织1-项目A， 组织1-项目B， 组织2-项目A）
-- 3个个人私有 （user=7，来自 组织1-项目A， user=8，来自 组织1-项目B， user=9，来自 组织2-项目A）
DO $$
DECLARE
    model_info_llm_qwen CONSTANT jsonb :=
        '{"id": "5d6367c2-17a8-4d2a-b9ce-dd070229e442",
          "type": "LLM",
          "revision": "8b9e3ce1-68ac-4a85-80f7-1df6285d2cc2",
          "attributes": {
              "usage": "CHAT",
              "language": "CN_EN",
              "model_family": "Qwen",
              "support_thinking": "true",
              "max_context_length": "32768"
          },
          "served_name": "Qwen2.5-7B-Instruct-f55b858d"}';
BEGIN
    INSERT INTO infer_serving_services (
        id, name, infer_serving_id, scope_type, owner_id, project_id,
        organization_id, state, creator_id, model_info, description
    ) VALUES
    ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1','srvA-global','11111111-1111-1111-1111-111111111111',4,NULL,NULL,NULL,3,7,model_info_llm_qwen,'平台级共享'),
    ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2','srvA-org1','11111111-1111-1111-1111-111111111111',3,NULL,NULL,'a1b2c3d4-e5f6-4890-abcd-ef1234567890',3,7,model_info_llm_qwen,'组织1级共享（组织1）'),
    ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3','srvA-projA','11111111-1111-1111-1111-111111111111',2,NULL,'b2c3d4e5-f6a7-4891-bcde-f23456789012','a1b2c3d4-e5f6-4890-abcd-ef1234567890',3,7,model_info_llm_qwen,'项目级共享（组织1-项目A）'),
    ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa4','srvA-user7','11111111-1111-1111-1111-111111111111',1,7,'b2c3d4e5-f6a7-4891-bcde-f23456789012','a1b2c3d4-e5f6-4890-abcd-ef1234567890',3,7,model_info_llm_qwen,'个人私有（testuser-5，来自 组织1-项目A）'),
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1','srvB-org1','22222222-2222-2222-2222-222222222222',3,NULL,NULL,'a1b2c3d4-e5f6-4890-abcd-ef1234567890',3,8,model_info_llm_qwen,'组织1级共享（组织1）'),
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb2','srvB-projB','22222222-2222-2222-2222-222222222222',2,NULL,'f6a7b8c9-d0e1-4f23-abcd-ef1234567890','a1b2c3d4-e5f6-4890-abcd-ef1234567890',3,8,model_info_llm_qwen,'项目级共享（组织1-项目B）'),
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb3','srvB-user8','22222222-2222-2222-2222-222222222222',1,8,'f6a7b8c9-d0e1-4f23-abcd-ef1234567890','a1b2c3d4-e5f6-4890-abcd-ef1234567890',3,8,model_info_llm_qwen,'个人私有（testuser-6，来自 组织1-项目B）'),
    ('cccccccc-cccc-cccc-cccc-ccccccccccc1','srvC-user9','33333333-3333-3333-3333-333333333333',1,9,'1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7','f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6',3,9,model_info_llm_qwen,'个人私有（testuser-7（组织2-项目A）'),
    ('cccccccc-cccc-cccc-cccc-ccccccccccc2','srvC-org2','33333333-3333-3333-3333-333333333333',3,NULL,NULL,'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6',3,9,model_info_llm_qwen,'组织2级共享（组织2）'),
    ('cccccccc-cccc-cccc-cccc-ccccccccccc3','srvC-projA2','33333333-3333-3333-3333-333333333333',2,NULL,'1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7','f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6',3,9,model_info_llm_qwen,'项目级共享（组织2-项目A）') ON CONFLICT (id) DO NOTHING;

    INSERT INTO infer_serving (
        id, name, version,
        organization_id, project_id, creator_id,
        state, job_id, desired_replicas, deploy_mode,
        model_info,
        resources,
        serving_config, epoch
    ) VALUES
    ('019a6b67-3750-7cda-b233-0734c9006899', 'test-serving', 'v1',
    'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 6,
    4, '019a6b67-4733-7194-8591-ec405bb4bcd9', 1, 2,
    '{
        "id": "5d6367c2-17a8-4d2a-b9ce-dd070229e442",
        "type": "LLM",
        "revision": "8b9e3ce1-68ac-4a85-80f7-1df6285d2cc2",
        "attributes": {
            "usage": "CHAT",
            "language": "CN_EN",
            "model_family": "Qwen",
            "storage_path": "hostpath:///public/platform-assets/hostPath:/data/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0",
            "support_thinking": "true",
            "max_context_length": "32768"
        },
        "served_name": "qwen2-5-7b-instruct-f16649b4"
    }',
    '{
        "priority": "low",
        "queue_id": "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0",
        "resource": {
            "nodes": 1,
            "resource_per_node": {
                "cpu_cores": 1,
                "host_mem_mib": 2048,
                "machine_model": "V100-1",
                "accelerator_count": 1
            }
        },
        "queue_name": "queue112"
    }',
    '{
        "user_args": null,
        "user_envs": null,
        "vllm_params": null,
        "runtime_name": "rt25.2-py3.12-infer-cpu",
        "runtime_image": "",
        "user_launcher": ""
    }', 1) ON CONFLICT (id) DO NOTHING;
END $$;