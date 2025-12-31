-- 插入工单数据
INSERT INTO ticket (id, title, type, status, creator_id, organization_id, project_id, extra_info, created_at, updated_at) VALUES
-- 对应 'v3.1.0-manual-available' (CALCULATED)
('11111111-1111-1111-1111-111111111111', 'Ticket for v3.1.0-manual-available', 'DATA_IMPORT', 'PROCESSING', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', '{"dataset_id": "317553d1-5d46-43b9-9a3d-b8c42dcef224", "version_id": "dd6f8d00-9e7b-4243-8ff5-8a4d7f7ad02b", "category": "LLM_FT", "format": "ALPACA_FT", "path": "datasets/test2/v3.1.0", "size": 4194304}', NOW(), NOW()),

-- 对应 'v4.0.0-manual-calculating-1' (CALCULATING)
('22222222-2222-2222-2222-222222222222', 'Ticket for v4.0.0-manual-calculating-1', 'DATA_IMPORT', 'PROCESSING', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', '{"dataset_id": "acf9b0c1-1236-30f9-4aed-0ccd35e97216", "version_id": "9c3d5e6f-7f8b-4567-8901-234567890cde", "category": "LLM_FT", "format": "ALPACA_FT", "path": "datasets/test1/v4.0.0", "size": 5120000}', NOW(), NOW()),

-- 对应 'v4.1.0-manual-calculating-2' (CALCULATING)
('33333333-3333-3333-3333-333333333333', 'Ticket for v4.1.0-manual-calculating-2', 'DATA_IMPORT', 'PROCESSING', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', '{"dataset_id": "acf9b0c1-1236-30f9-4aed-0ccd35e97216", "version_id": "9d3e5f6a-7f8c-4567-8901-234567890def", "category": "LLM_FT", "format": "ALPACA_FT", "path": "datasets/test1/v4.1.0", "size": 6144000}', NOW(), NOW());

-- 插入模型工单数据
INSERT INTO ticket (id, title, type, status, creator_id, organization_id, project_id, extra_info, created_at, updated_at) VALUES
-- 对应 'Whisper-Large-v3 v1.0.0' (UNAVAILABLE)
('44444444-4444-4444-4444-444444444444', 'Ticket for Whisper-Large-v3 v1.0.0', 'MODEL_IMPORT', 'CLOSE', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', '{"model_id": "868b23e6-2d63-4ea2-a1fb-a13b962d96c3", "version_id": "5b43ef49-34df-4a43-bbe2-0c895186ed29", "path": "models/whisper-large-v3/1.0.0", "size": 123456789}', NOW(), NOW()),

-- 对应 'GPT-2-Large v1.0.0' (IMPORTING)
('55555555-5555-5555-5555-555555555555', 'Ticket for GPT-2-Large v1.0.0', 'MODEL_IMPORT', 'CLOSE', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', '{"model_id": "e8e77328-f2a1-4895-ad55-7dac8b8cd051", "version_id": "87cb2219-9c87-4a34-a9f1-86b23933e837", "path": "models/gpt-2-large/1.0.0", "size": 234567890}', NOW(), NOW()),

-- 对应 'BGE-M3 v1.0.1' (UNAVAILABLE)
('66666666-6666-6666-6666-666666666666', 'Ticket for BGE-M3 v1.0.1', 'MODEL_IMPORT', 'CLOSE', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', '{"model_id": "26dc0915-25fe-4100-a8d9-73ad1edc36d9", "version_id": "d1111111-2222-4333-8444-555566667777", "path": "models/bge-m3/1.0.1", "size": 345678901}', NOW(), NOW());
