-- 数据集基本数据
INSERT INTO dataset (id, owner_type, name, creator_id, cluster_id, organization_id, project_id, owner_id, description, category, format, purpose, tags, source_name, available_at, status) VALUES
-- 1. 私有数据
('acf9b0c1-1236-30f9-4aed-0ccd35e97216', 1, 'test-llm-alpaca-training-1', 5, NULL, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 5, '测试LLM数据集，ALPACA格式，用于训练', 'LLM_FT', 'ALPACA_FT', 'TRAINING', '{"tag1": "value1", "tag2": "value2"}', 'test-source-1', '2023-01-01 13:00:00', 'AVAILABLE'),
('ef5731d8-0f57-21e1-472a-bbc66031c8fa', 1, 'test-llm-sharegpt-inference-1', 9, NULL, 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', 9, '测试LLM数据集，SHAREGPT格式，用于推理', 'LLM_FT', 'SHAREGPT_FT', 'BATCH_INFER', '{"tag3": "value3"}', 'test-source-2', '2023-01-02 12:00:00', 'AVAILABLE'),
('8a02ddcf-1741-3fa4-e729-8c771430c6eb', 1,  'test-others-training-1', 6, NULL, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'f6a7b8c9-d0e1-4f23-abcd-ef1234567890', 6, '测试OTHERS数据集，用于训练', 'CAT_OTHERS', 'FMT_OTHERS', 'TRAINING
', '{}', 'test-source-3', '2023-01-03 12:00:00', 'AVAILABLE'),
('2eab4d84-7cfd-b474-4334-80e3447e7f4f', 1, 'test-llm-openai-training-2', 10, NULL, 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', 'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7', 10, '测试LLM数据集，OPENAI格式，cluster_id为空', 'LLM_FT', 'OPENAI_FT', 'TRAINING', '{"env": "test"}', 'test-source-4', '2023-01-04 12:00:00', 'AVAILABLE'),
('317553d1-5d46-43b9-9a3d-b8c42dcef224', 1, 'test-llm-alpaca-ticket-1', 5, NULL, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 5, '测试LLM数据集，ALPACA格式，用于训练', 'LLM_FT', 'ALPACA_FT', 'TRAINING', '{"tag1": "value1", "tag2": "value2"}', 'test-source-1', '2023-01-01 13:00:00', 'AVAILABLE'),

-- 2. 项目共享
('73fc50bc-49c7-742d-a1b1-f280f7e75fee', 2, 'test-llm-alpaca-training-2', 8, NULL, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', NULL, '测试LLM数据集，project_id为空', 'LLM_FT', 'ALPACA_FT', 'TRAINING', '{"version": "1.0"}', 'test-source-6', '2023-01-05 13:00:00', 'AVAILABLE'),
('114b1e0c-9fa4-6d6f-5c16-8139e7d09a92', 2, 'project-shared-llm-sharegpt', 5, NULL, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', NULL, '项目A共享LLM数据集，SHAREGPT格式', 'LLM_FT', 'SHAREGPT_FT', 'TRAINING_JOB', '{"shared": "project", "org": "org1", "project": "projectA"}', 'project-source-1', '2023-01-06 13:00:00', 'AVAILABLE'),
('6985e2f4-4d89-6360-9796-f1590206857e', 2, 'project-shared-others', 7, NULL, 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7', NULL, '项目A共享OTHERS数据集', 'CAT_OTHERS', 'FMT_OTHERS', 'INFERENCE_SERVICE', '{"shared": "project", "org": "org2", "project": "projectA"}', 'project-source-2', '2023-01-07 13:00:00', 'AVAILABLE'),
('ade75bfe-9da1-fa68-7961-bf056bd223cc', 2, 'project-shared-llm-openai', 6, NULL, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'f6a7b8c9-d0e1-4f23-abcd-ef1234567890', NULL, '项目B共享LLM数据集，OPENAI格式', 'LLM_FT', 'OPENAI_FT', 'TRAINING_JOB', '{"shared": "project", "org": "org1", "project": "projectB"}', 'project-source-3', '2023-01-08 13:00:00', 'AVAILABLE'),

-- 3. 组织共享
('299a6d57-d79a-5a0e-45a5-db0bf469b1e9', 3, 'test-others-inference-2', 7, NULL, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', NULL, NULL, '测试OTHERS数据集，organization_id为空', 'CAT_OTHERS', 'FMT_OTHERS', 'BATCH_INFER', '{}', 'test-source-5', '2023-01-09 13:00:00', 'AVAILABLE'),
('885c2605-b41e-75df-b3d4-e1209b75ab7c', 3, 'org-shared-llm-openai', 3, NULL, 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', NULL, NULL, '组织1共享LLM数据集，OPENAI格式', 'LLM_FT', 'OPENAI_FT', 'TRAINING_JOB', '{"shared": "organization", "org": "org1"}', 'org-source-1', '2023-01-10 13:00:00', 'AVAILABLE'),
('b2c3d4e5-f6a7-4891-bcde-f23456789013', 3, 'org-shared-others-training', 4, NULL, 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', NULL, NULL, '组织2共享OTHERS数据集，用于训练', 'CAT_OTHERS', 'FMT_OTHERS', 'TRAINING_JOB', '{"shared": "organization", "org": "org2"}', 'org-source-2', '2023-01-11 13:00:00', 'AVAILABLE'),
('c3d4e5f6-a7b8-4901-cdef-345678901235', 3, 'org-shared-llm-alpaca', 3, NULL, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', NULL, NULL, '组织1共享LLM数据集，ALPACA格式', 'LLM_FT', 'ALPACA_FT', 'INFERENCE_SERVICE', '{"shared": "organization", "org": "org1"}', 'org-source-3', '2023-01-12 13:00:00', 'AVAILABLE'),

-- 4. 平台共享
('d4e5f6a7-b8c9-4012-d3e4-f5a6b7c8d9e1', 4, 'test-llm-sharegpt-training-3', 3, NULL, NULL, NULL, NULL, '测试LLM数据集，所有关联ID为空', 'LLM_FT', 'SHAREGPT_FT', 'TRAINING', '{}', 'test-source-7', '2023-01-13 13:00:00', 'AVAILABLE'),
('e5f6a7b8-c9d0-4123-e4f5-a6b7c8d9e0f2', 4, 'platform-shared-llm-alpaca', 1, NULL, NULL, NULL, NULL, '平台共享LLM数据集，ALPACA格式', 'LLM_FT', 'ALPACA_FT', 'TRAINING_JOB', '{"shared": "platform", "type": "llm"}', 'platform-source-1', '2023-01-14 13:00:00', 'AVAILABLE'),
('f6a7b8c9-d0e1-4234-f5a6-b7c8d9e0f1a3', 4, 'platform-shared-llm-sharegpt', 1, NULL, NULL, NULL, NULL, '平台共享LLM数据集，SHAREGPT格式', 'LLM_FT', 'SHAREGPT_FT', 'INFERENCE_SERVICE', '{"shared": "platform", "type": "llm"}', 'platform-source-2', '2023-01-15 13:00:00', 'AVAILABLE'),
('a7b8c9d0-e1f2-4345-a6b7-c8d9e0f1a2b4', 4, 'platform-shared-others', 1, NULL, NULL, NULL, NULL, '平台共享OTHERS数据集', 'CAT_OTHERS', 'FMT_OTHERS', 'TRAINING_JOB', '{"shared": "platform", "type": "others"}', 'platform-source-3', '2023-01-16 13:00:00', 'AVAILABLE')
ON CONFLICT (id) DO NOTHING;

-- 数据集版本数据

INSERT INTO dataset_version (id, dataset_id, name, description, input_size_bytes, total_size_bytes, available_at, status, import_method, source_id, storage_path) VALUES
-- 为 'test-llm-alpaca-training-1' 数据集生成4个版本
('1a2b3c4d-5e6f-7890-1234-567890123456', 'acf9b0c1-1236-30f9-4aed-0ccd35e97216', 'v1.0.0', '第一个版本', 1024000, 2048000, '2023-01-01 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '1a2b3c4d-5e6f-7890-1234-567890123457', 'datasets/test1/v1.0.0'),
('2b3c4d5e-6f78-9012-3456-789012345678', 'acf9b0c1-1236-30f9-4aed-0ccd35e97216', 'v1.1.0', '第二个版本', 1536000, 3072000, '2023-01-01 11:00:00', 'AVAILABLE', 'UPLOAD', '2b3c4d5e-6f78-9012-3456-789012345679', 'datasets/test1/v1.1.0'),
('3c4d5e6f-7890-1234-5678-901234567890', 'acf9b0c1-1236-30f9-4aed-0ccd35e97216', 'v1.2.0', '第三个版本', 2048000, 4096000, '2023-01-01 12:00:00', 'AVAILABLE', 'PREPROCESS', '3c4d5e6f-7890-1234-5678-901234567891', 'datasets/test1/v1.2.0'),
('4d5e6f78-9012-3456-7890-123456789012', 'acf9b0c1-1236-30f9-4aed-0ccd35e97216', 'v2.0.0', '第四个版本', 2560000, 5120000, '2023-01-01 13:00:00', 'AVAILABLE', 'SAVE_AS', '4d5e6f78-9012-3456-7890-123456789013', 'datasets/test1/v2.0.0'),

-- 为 'test-llm-alpaca-training-1' 数据集生成4个版本，状态分别为PREPROCESS_FAILED和CALCULATING
('9a3b5c6d-7e8f-4567-8901-234567890abc', 'acf9b0c1-1236-30f9-4aed-0ccd35e97216', 'v3.0.0-preprocess-failed-1', 'PREPROCESS版本-预处理失败1', 3072000, NULL, NULL, 'PREPROCESS_FAILED', 'PREPROCESS', '9a3b5c6d-7e8f-4567-8901-234567890abd', 'datasets/test1/v3.0.0'),
('9b3c5d6e-7f8a-4567-8901-234567890bcd', 'acf9b0c1-1236-30f9-4aed-0ccd35e97216', 'v3.1.0-preprocess-failed-2', 'PREPROCESS版本-预处理失败2', 4096000, NULL, NULL, 'PREPROCESS_FAILED', 'PREPROCESS', '9b3c5d6e-7f8a-4567-8901-234567890bce', 'datasets/test1/v3.1.0'),
('9c3d5e6f-7f8b-4567-8901-234567890cde', 'acf9b0c1-1236-30f9-4aed-0ccd35e97216', 'v4.0.0-manual-calculating-1', 'MANUAL_UPLOAD版本-计算中1', 5120000, NULL, NULL, 'CALCULATING', 'MANUAL_UPLOAD', '9c3d5e6f-7f8b-4567-8901-234567890cdf', 'datasets/test1/v4.0.0'),
('9d3e5f6a-7f8c-4567-8901-234567890def', 'acf9b0c1-1236-30f9-4aed-0ccd35e97216', 'v4.1.0-manual-calculating-2', 'MANUAL_UPLOAD版本-计算中2', 6144000, NULL, NULL, 'CALCULATING', 'MANUAL_UPLOAD', '9d3e5f6a-7f8c-4567-8901-234567890de0', 'datasets/test1/v4.1.0'),

-- 为 'test-llm-alpaca-ticket-1' 数据集生成两个版本
('920872dc-c50c-4b23-be0c-390b280d86d9', '317553d1-5d46-43b9-9a3d-b8c42dcef224', 'v3.0.0-manual-calculating', 'MANUAL_UPLOAD版本-计算中', 3145728, NULL, NULL, 'AVAILABLE', 'MANUAL_UPLOAD', '95598c09-0394-4cfe-aea1-0e4f0c32ef91', 'datasets/test2/v3.0.0'),
('dd6f8d00-9e7b-4243-8ff5-8a4d7f7ad02b', '317553d1-5d46-43b9-9a3d-b8c42dcef224', 'v3.1.0-manual-available', 'MANUAL_UPLOAD版本-已计算可用', 4194304, 100, NULL, 'CALCULATED', 'MANUAL_UPLOAD', 'bc77e1c2-8751-4991-a91d-981dd3a9c669', 'datasets/test2/v3.1.0'),

-- 为 'test-llm-sharegpt-inference-1' 数据集生成4个版本
('5e6f7890-1234-5678-9012-345678901234', 'ef5731d8-0f57-21e1-472a-bbc66031c8fa', 'v1.0.0', '第一个版本', 2048000, 4096000, '2023-01-02 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '5e6f7890-1234-5678-9012-345678901235', 'datasets/test2/v1.0.0'),
('6f789012-3456-7890-1234-567890123456', 'ef5731d8-0f57-21e1-472a-bbc66031c8fa', 'v1.1.0', '第二个版本', 3072000, 6144000, '2023-01-02 11:00:00', 'AVAILABLE', 'UPLOAD', '6f789012-3456-7890-1234-567890123457', 'datasets/test2/v1.1.0'),
('3443fd9c-2659-799c-d0f7-ec16b12d45a6', 'ef5731d8-0f57-21e1-472a-bbc66031c8fa', 'v1.2.0', '第三个版本', 4096000, 8192000, '2023-01-02 12:00:00', 'AVAILABLE', 'PREPROCESS', '78901234-5678-9012-3456-789012345679', 'datasets/test2/v1.2.0'),
('f8a27b19-33c0-99c7-9178-c92b1374037c', 'ef5731d8-0f57-21e1-472a-bbc66031c8fa', 'v2.0.0', '第四个版本', 5120000, 10240000, NULL, 'UPLOADING', 'SAVE_AS', '89012345-6789-0123-4567-890123456790', 'datasets/test2/v2.0.0'),

-- 为 'test-others-training-1' 数据集生成4个版本
('90123456-7890-1234-5678-901234567890', '8a02ddcf-1741-3fa4-e729-8c771430c6eb', 'v1.0.0', '第一个版本', 1024000, 2048000, '2023-01-03 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '90123456-7890-1234-5678-901234567891', 'datasets/test3/v1.0.0'),
('a1b2c3d4-e5f6-7890-1234-567890123457', '8a02ddcf-1741-3fa4-e729-8c771430c6eb', 'v1.1.0', '第二个版本', 1536000, 3072000, '2023-01-03 11:00:00', 'AVAILABLE', 'UPLOAD', '01234567-8901-2345-6789-012345678902', 'datasets/test3/v1.1.0'),
('b1c2d3e4-f5a6-7890-1234-567890123458', '8a02ddcf-1741-3fa4-e729-8c771430c6eb', 'v1.2.0', '第三个版本', 2048000, 4096000, '2023-01-03 12:00:00', 'AVAILABLE', 'PREPROCESS', '12345678-9012-3456-7890-123456789013', 'datasets/test3/v1.2.0'),
('c1d2e3f4-a5b6-7890-1234-567890123459', '8a02ddcf-1741-3fa4-e729-8c771430c6eb', 'v2.0.0', '第四个版本', 2560000, 5120000, NULL, 'UPLOADing', 'SAVE_AS', '23456789-0123-4567-8901-234567890124', 'datasets/test3/v2.0.0'),

-- 为 'test-llm-openai-training-2' 数据集生成4个版本
('b0fbceb5-e7b2-4e5e-aa14-36fc5a1090e5', '2eab4d84-7cfd-b474-4334-80e3447e7f4f', 'v1.0.0', '第一个版本', 3072000, 6144000, '2023-01-04 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '34567890-1234-5678-9012-345678901235', 'datasets/test4/v1.0.0'),
('d1e2f3a4-b5c6-7890-1234-567890123450', '2eab4d84-7cfd-b474-4334-80e3447e7f4f', 'v1.1.0', '第二个版本', 4096000, 8192000, '2023-01-04 11:00:00', 'AVAILABLE', 'UPLOAD', '45678901-2345-6789-0123-456789012346', 'datasets/test4/v1.1.0'),
('e1f2a3b4-c5d6-7890-1234-567890123451', '2eab4d84-7cfd-b474-4334-80e3447e7f4f', 'v1.2.0', '第三个版本', 5120000, 10240000, '2023-01-04 12:00:00', 'AVAILABLE', 'PREPROCESS', '56789012-3456-7890-1234-567890123457', 'datasets/test4/v1.2.0'),
('f1a2b3c4-d5e6-7890-1234-567890123452', '2eab4d84-7cfd-b474-4334-80e3447e7f4f', 'v2.0.0', '第四个版本', 6144000, 12288000, NULL, 'COMPLETE_FAILED', 'SAVE_AS', '67890123-4567-8901-2345-678901234568', 'datasets/test4/v2.0.0'),

-- 为 'test-llm-alpaca-training-2' 数据集生成4个版本
('a2b3c4d5-e6f7-8901-2345-678901234568', '73fc50bc-49c7-742d-a1b1-f280f7e75fee', 'v1.0.0', '第一个版本', 1024000, 2048000, '2023-01-05 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '78901234-5678-9012-3456-789012345679', 'datasets/test5/v1.0.0'),
('b2c3d4e5-f6a7-8901-2345-678901234569', '73fc50bc-49c7-742d-a1b1-f280f7e75fee', 'v1.1.0', '第二个版本', 1536000, 3072000, '2023-01-05 11:00:00', 'AVAILABLE', 'UPLOAD', '89012345-6789-0123-4567-890123456790', 'datasets/test5/v1.1.0'),
('01308919-3d55-4a0c-9c8a-8b36d68e2665', '73fc50bc-49c7-742d-a1b1-f280f7e75fee', 'v1.2.0', '第三个版本', 2048000, 4096000, '2023-01-05 12:00:00', 'AVAILABLE', 'PREPROCESS', '90123456-7890-1234-5678-901234567891', 'datasets/test5/v1.2.0'),
('c2d3e4f5-a6b7-8901-2345-678901234560', '73fc50bc-49c7-742d-a1b1-f280f7e75fee', 'v2.0.0', '第四个版本', 2560000, 5120000, '2023-01-05 13:00:00', 'AVAILABLE', 'SAVE_AS', '01234567-8901-2345-6789-012345678902', 'datasets/test5/v2.0.0'),

-- 为 'project-shared-llm-sharegpt' 数据集生成4个版本
('d2e3f4a5-b6c7-8901-2345-678901234561', '114b1e0c-9fa4-6d6f-5c16-8139e7d09a92', 'v1.0.0', '第一个版本', 2048000, 4096000, '2023-01-06 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '12345678-9012-3456-7890-123456789013', 'datasets/projectA/sharegpt/v1.0.0'),
('e2f3a4b5-c6d7-8901-2345-678901234562', '114b1e0c-9fa4-6d6f-5c16-8139e7d09a92', 'v1.1.0', '第二个版本', 3072000, 6144000, '2023-01-06 11:00:00', 'AVAILABLE', 'UPLOAD', '23456789-0123-4567-8901-234567890124', 'datasets/projectA/sharegpt/v1.1.0'),
('759e5bac-16f8-4295-b745-161ead1f6287', '114b1e0c-9fa4-6d6f-5c16-8139e7d09a92', 'v1.2.0', '第三个版本', 4096000, 8192000, '2023-01-06 12:00:00', 'AVAILABLE', 'PREPROCESS', '34567890-1234-5678-9012-345678901235', 'datasets/projectA/sharegpt/v1.2.0'),
('f2a3b4c5-d6e7-8901-2345-678901234563', '114b1e0c-9fa4-6d6f-5c16-8139e7d09a92', 'v2.0.0', '第四个版本', 5120000, 10240000, '2023-01-06 13:00:00', 'AVAILABLE', 'SAVE_AS', '45678901-2345-6789-0123-456789012346', 'datasets/projectA/sharegpt/v2.0.0'),

-- 为 'project-shared-others' 数据集生成4个版本
('a3b4c5d6-e7f8-9012-3456-789012345679', '6985e2f4-4d89-6360-9796-f1590206857e', 'v1.0.0', '第一个版本', 1024000, 2048000, '2023-01-07 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '56789012-3456-7890-1234-567890123457', 'datasets/projectA/others/v1.0.0'),
('b3c4d5e6-f7a8-9012-3456-789012345670', '6985e2f4-4d89-6360-9796-f1590206857e', 'v1.1.0', '第二个版本', 1536000, 3072000, '2023-01-07 11:00:00', 'AVAILABLE', 'UPLOAD', '67890123-4567-8901-2345-678901234568', 'datasets/projectA/others/v1.1.0'),
('c3d4e5f6-a7b8-9012-3456-789012345671', '6985e2f4-4d89-6360-9796-f1590206857e', 'v1.2.0', '第三个版本', 2048000, 4096000, '2023-01-07 12:00:00', 'AVAILABLE', 'PREPROCESS', '78901234-5678-9012-3456-789012345679', 'datasets/projectA/others/v1.2.0'),
('d3e4f5a6-b7c8-9012-3456-789012345672', '6985e2f4-4d89-6360-9796-f1590206857e', 'v2.0.0', '第四个版本', 2560000, 5120000, '2023-01-07 13:00:00', 'AVAILABLE', 'SAVE_AS', '89012345-6789-0123-4567-890123456790', 'datasets/projectA/others/v2.0.0'),

-- 为 'project-shared-llm-openai' 数据集生成4个版本
('b2e0c550-a4db-46a1-85b9-d3a3402067d8', 'ade75bfe-9da1-fa68-7961-bf056bd223cc', 'v1.0.0', '第一个版本', 3072000, 6144000, '2023-01-08 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '90123456-7890-1234-5678-901234567891', 'datasets/projectB/openai/v1.0.0'),
('e3f4a5b6-c7d8-9012-3456-789012345673', 'ade75bfe-9da1-fa68-7961-bf056bd223cc', 'v1.1.0', '第二个版本', 4096000, 8192000, '2023-01-08 11:00:00', 'AVAILABLE', 'UPLOAD', '01234567-8901-2345-6789-012345678902', 'datasets/projectB/openai/v1.1.0'),
('f3a4b5c6-d7e8-9012-3456-789012345674', 'ade75bfe-9da1-fa68-7961-bf056bd223cc', 'v1.2.0', '第三个版本', 5120000, 10240000, '2023-01-08 12:00:00', 'AVAILABLE', 'PREPROCESS', '12345678-9012-3456-7890-123456789013', 'datasets/projectB/openai/v1.2.0'),
('a4b5c6d7-e8f9-0123-4567-890123456780', 'ade75bfe-9da1-fa68-7961-bf056bd223cc', 'v2.0.0', '第四个版本', 6144000, 12288000, '2023-01-08 13:00:00', 'AVAILABLE', 'SAVE_AS', '23456789-0123-4567-8901-234567890124', 'datasets/projectB/openai/v2.0.0'),

-- 为 'test-others-inference-2' 数据集生成4个版本
('304a2497-99a1-497a-8655-dc34319cbec6', '299a6d57-d79a-5a0e-45a5-db0bf469b1e9', 'v1.0.0', '第一个版本', 1024000, 2048000, '2023-01-09 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '34567890-1234-5678-9012-345678901235', 'datasets/test5/v1.0.0'),
('b4c5d6e7-f8a9-0123-4567-890123456781', '299a6d57-d79a-5a0e-45a5-db0bf469b1e9', 'v1.1.0', '第二个版本', 1536000, 3072000, '2023-01-09 11:00:00', 'AVAILABLE', 'UPLOAD', '45678901-2345-6789-0123-456789012346', 'datasets/test5/v1.1.0'),
('c4d5e6f7-a8b9-0123-4567-890123456782', '299a6d57-d79a-5a0e-45a5-db0bf469b1e9', 'v1.2.0', '第三个版本', 2048000, 4096000, '2023-01-09 12:00:00', 'AVAILABLE', 'PREPROCESS', '56789012-3456-7890-1234-567890123457', 'datasets/test5/v1.2.0'),
('d4e5f6a7-b8c9-0123-4567-890123456783', '299a6d57-d79a-5a0e-45a5-db0bf469b1e9', 'v2.0.0', '第四个版本', 2560000, 5120000, '2023-01-09 13:00:00', 'AVAILABLE', 'SAVE_AS', '67890123-4567-8901-2345-678901234568', 'datasets/test5/v2.0.0'),

-- 为 'org-shared-llm-openai' 数据集生成4个版本
('e4f5a6b7-c8d9-0123-4567-890123456784', '885c2605-b41e-75df-b3d4-e1209b75ab7c', 'v1.0.0', '第一个版本', 3072000, 6144000, '2023-01-10 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '78901234-5678-9012-3456-789012345679', 'datasets/org1/openai/v1.0.0'),
('f4a5b6c7-d8e9-0123-4567-890123456785', '885c2605-b41e-75df-b3d4-e1209b75ab7c', 'v1.1.0', '第二个版本', 4096000, 8192000, '2023-01-10 11:00:00', 'AVAILABLE', 'UPLOAD', '89012345-6789-0123-4567-890123456790', 'datasets/org1/openai/v1.1.0'),
('561c5418-861b-403a-8cc5-35b0b9915b4f', '885c2605-b41e-75df-b3d4-e1209b75ab7c', 'v1.2.0', '第三个版本', 5120000, 10240000, '2023-01-10 12:00:00', 'AVAILABLE', 'PREPROCESS', '90123456-7890-1234-5678-901234567891', 'datasets/org1/openai/v1.2.0'),
('a5b6c7d8-e9f0-1234-5678-901234567896', '885c2605-b41e-75df-b3d4-e1209b75ab7c', 'v2.0.0', '第四个版本', 6144000, 12288000, '2023-01-10 13:00:00', 'AVAILABLE', 'SAVE_AS', '01234567-8901-2345-6789-012345678902', 'datasets/org1/openai/v2.0.0'),

-- 为 'org-shared-others-training' 数据集生成4个版本
('b5c6d7e8-f9a0-1234-5678-901234567897', 'b2c3d4e5-f6a7-4891-bcde-f23456789013', 'v1.0.0', '第一个版本', 1024000, 2048000, '2023-01-11 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '12345678-9012-3456-7890-123456789014', 'datasets/org2/others/v1.0.0'),
('c5d6e7f8-a9b0-1234-5678-901234567898', 'b2c3d4e5-f6a7-4891-bcde-f23456789013', 'v1.1.0', '第二个版本', 1536000, 3072000, '2023-01-11 11:00:00', 'AVAILABLE', 'UPLOAD', '23456789-0123-4567-8901-234567890125', 'datasets/org2/others/v1.1.0'),
('34567890-1234-5678-9012-345678901235', 'b2c3d4e5-f6a7-4891-bcde-f23456789013', 'v1.2.0', '第三个版本', 2048000, 4096000, '2023-01-11 12:00:00', 'AVAILABLE', 'PREPROCESS', '34567890-1234-5678-9012-345678901236', 'datasets/org2/others/v1.2.0'),
('d5e6f7a8-b9c0-1234-5678-901234567899', 'b2c3d4e5-f6a7-4891-bcde-f23456789013', 'v2.0.0', '第四个版本', 2560000, 5120000, '2023-01-11 13:00:00', 'AVAILABLE', 'SAVE_AS', '45678901-2345-6789-0123-456789012347', 'datasets/org2/others/v2.0.0'),

-- 为 'org-shared-llm-alpaca' 数据集生成4个版本
('e5f6a7b8-c9d0-1234-5678-901234567890', 'c3d4e5f6-a7b8-4901-cdef-345678901235', 'v1.0.0', '第一个版本', 2048000, 4096000, '2023-01-12 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '56789012-3456-7890-1234-567890123458', 'datasets/org1/alpaca/v1.0.0'),
('f5a6b7c8-d9e0-1234-5678-901234567891', 'c3d4e5f6-a7b8-4901-cdef-345678901235', 'v1.1.0', '第二个版本', 3072000, 6144000, '2023-01-12 11:00:00', 'AVAILABLE', 'UPLOAD', '67890123-4567-8901-2345-678901234569', 'datasets/org1/alpaca/v1.1.0'),
('a6b7c8d9-e0f1-2345-6789-012345678912', 'c3d4e5f6-a7b8-4901-cdef-345678901235', 'v1.2.0', '第三个版本', 4096000, 8192000, '2023-01-12 12:00:00', 'AVAILABLE', 'PREPROCESS', '78901234-5678-9012-3456-789012345680', 'datasets/org1/alpaca/v1.2.0'),
('b6c7d8e9-f0a1-2345-6789-012345678913', 'c3d4e5f6-a7b8-4901-cdef-345678901235', 'v2.0.0', '第四个版本', 5120000, 10240000, '2023-01-12 13:00:00', 'AVAILABLE', 'SAVE_AS', '89012345-6789-0123-4567-890123456791', 'datasets/org1/alpaca/v2.0.0'),

-- 为 'test-llm-sharegpt-training-3' 数据集生成4个版本
('f19972d9-594a-44bd-987b-fe2fe8ac61b8', 'd4e5f6a7-b8c9-4012-d3e4-f5a6b7c8d9e1', 'v1.0.0', '第一个版本', 2048000, 4096000, '2023-01-13 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '90123456-7890-1234-5678-901234567892', 'datasets/test6/v1.0.0'),
('c6d7e8f9-a0b1-2345-6789-012345678914', 'd4e5f6a7-b8c9-4012-d3e4-f5a6b7c8d9e1', 'v1.1.0', '第二个版本', 3072000, 6144000, '2023-01-13 11:00:00', 'AVAILABLE', 'UPLOAD', '01234567-8901-2345-6789-012345678903', 'datasets/test6/v1.1.0'),
('d6e7f8a9-b0c1-2345-6789-012345678915', 'd4e5f6a7-b8c9-4012-d3e4-f5a6b7c8d9e1', 'v1.2.0', '第三个版本', 4096000, 8192000, '2023-01-13 12:00:00', 'AVAILABLE', 'PREPROCESS', '12345678-9012-3456-7890-123456789014', 'datasets/test6/v1.2.0'),
('e6f7a8b9-c0d1-2345-6789-012345678916', 'd4e5f6a7-b8c9-4012-d3e4-f5a6b7c8d9e1', 'v2.0.0', '第四个版本', 5120000, 10240000, '2023-01-13 13:00:00', 'AVAILABLE', 'SAVE_AS', '23456789-0123-4567-8901-234567890125', 'datasets/test6/v2.0.0'),

-- 为 'platform-shared-llm-alpaca' 数据集生成4个版本
('34567890-1234-5678-9012-345678901238', 'e5f6a7b8-c9d0-4123-e4f5-a6b7c8d9e0f2', 'v1.0.0', '第一个版本', 2048000, 4096000, '2023-01-14 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '34567890-1234-5678-9012-345678901236', 'datasets/platform/alpaca/v1.0.0'),
('f6a7b8c9-d0e1-2345-6789-012345678917', 'e5f6a7b8-c9d0-4123-e4f5-a6b7c8d9e0f2', 'v1.1.0', '第二个版本', 3072000, 6144000, '2023-01-14 11:00:00', 'AVAILABLE', 'UPLOAD', '45678901-2345-6789-0123-456789012347', 'datasets/platform/alpaca/v1.1.0'),
('a7b8c9d0-e1f2-3456-7890-123456789128', 'e5f6a7b8-c9d0-4123-e4f5-a6b7c8d9e0f2', 'v1.2.0', '第三个版本', 4096000, 8192000, '2023-01-14 12:00:00', 'AVAILABLE', 'PREPROCESS', '56789012-3456-7890-1234-567890123458', 'datasets/platform/alpaca/v1.2.0'),
('b7c8d9e0-f1a2-3456-7890-123456789129', 'e5f6a7b8-c9d0-4123-e4f5-a6b7c8d9e0f2', 'v2.0.0', '第四个版本', 5120000, 10240000, '2023-01-14 13:00:00', 'AVAILABLE', 'SAVE_AS', '67890123-4567-8901-2345-678901234569', 'datasets/platform/alpaca/v2.0.0'),

-- 为 'platform-shared-llm-sharegpt' 数据集生成4个版本
('c7d8e9f0-a1b2-3456-7890-123456789120', 'f6a7b8c9-d0e1-4234-f5a6-b7c8d9e0f1a3', 'v1.0.0', '第一个版本', 2048000, 4096000, '2023-01-15 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '78901234-5678-9012-3456-789012345680', 'datasets/platform/sharegpt/v1.0.0'),
('d7e8f9a0-b1c2-3456-7890-123456789121', 'f6a7b8c9-d0e1-4234-f5a6-b7c8d9e0f1a3', 'v1.1.0', '第二个版本', 3072000, 6144000, '2023-01-15 11:00:00', 'AVAILABLE', 'UPLOAD', '89012345-6789-0123-4567-890123456791', 'datasets/platform/sharegpt/v1.1.0'),
('963c12c2-f1c6-4e95-8b4f-0a0df7357ce3', 'f6a7b8c9-d0e1-4234-f5a6-b7c8d9e0f1a3', 'v1.2.0', '第三个版本', 4096000, 8192000, '2023-01-15 12:00:00', 'AVAILABLE', 'PREPROCESS', '90123456-7890-1234-5678-901234567892', 'datasets/platform/sharegpt/v1.2.0'),
('e7f8a9b0-c1d2-3456-7890-123456789122', 'f6a7b8c9-d0e1-4234-f5a6-b7c8d9e0f1a3', 'v2.0.0', '第四个版本', 5120000, 10240000, '2023-01-15 13:00:00', 'AVAILABLE', 'SAVE_AS', '01234567-8901-2345-6789-012345678903', 'datasets/platform/sharegpt/v2.0.0'),

-- 为 'platform-shared-others' 数据集生成4个版本
('f7a8b9c0-d1e2-3456-7890-123456789123', 'a7b8c9d0-e1f2-4345-a6b7-c8d9e0f1a2b4', 'v1.0.0', '第一个版本', 1024000, 2048000, '2023-01-16 10:00:00', 'AVAILABLE', 'MANUAL_UPLOAD', '12345678-9012-3456-7890-123456789014', 'datasets/platform/others/v1.0.0'),
('a8b9c0d1-e2f3-4567-8901-234567891234', 'a7b8c9d0-e1f2-4345-a6b7-c8d9e0f1a2b4', 'v1.1.0', '第二个版本', 1536000, 3072000, '2023-01-16 11:00:00', 'AVAILABLE', 'UPLOAD', '23456789-0123-4567-8901-234567890125', 'datasets/platform/others/v1.1.0'),
('34567890-1234-5678-9012-345678901236', 'a7b8c9d0-e1f2-4345-a6b7-c8d9e0f1a2b4', 'v1.2.0', '第三个版本', 2048000, 4096000, '2023-01-16 12:00:00', 'AVAILABLE', 'PREPROCESS', '34567890-1234-5678-9012-345678901236', 'datasets/platform/others/v1.2.0'),
('45678901-2345-6789-0123-456789012346', 'a7b8c9d0-e1f2-4345-a6b7-c8d9e0f1a2b4', 'v2.0.0', '第四个版本', 2560000, 5120000, '2023-01-16 13:00:00', 'AVAILABLE', 'SAVE_AS', '45678901-2345-6789-0123-456789012347', 'datasets/platform/others/v2.0.0')
ON CONFLICT (id) DO NOTHING;


-- 数据集版本源数据
INSERT INTO dataset_version_source (id, file_storage_path) VALUES
('1a2b3c4d-5e6f-7890-1234-567890123457', 'dataset_storage/test1/v1.0.0'),
('2b3c4d5e-6f78-9012-3456-789012345679', 'dataset_storage/test1/v1.1.0'),
('3c4d5e6f-7890-1234-5678-901234567891', 'dataset_storage/test1/v1.2.0'),
('4d5e6f78-9012-3456-7890-123456789013', 'dataset_storage/test1/v2.0.0'),
('9a3b5c6d-7e8f-4567-8901-234567890abd', 'dataset_storage/test1/v3.0.0'),
('9b3c5d6e-7f8a-4567-8901-234567890bce', 'dataset_storage/test1/v3.1.0'),
('9c3d5e6f-7f8b-4567-8901-234567890cdf', 'dataset_storage/test1/v4.0.0'),
('9d3e5f6a-7f8c-4567-8901-234567890de0', 'dataset_storage/test1/v4.1.0'),
('5e6f7890-1234-5678-9012-345678901235', 'dataset_storage/test2/v1.0.0'),
('6f789012-3456-7890-1234-567890123457', 'dataset_storage/test2/v1.1.0'),
('78901234-5678-9012-3456-789012345679', 'dataset_storage/test2/v1.2.0'),
('89012345-6789-0123-4567-890123456790', 'dataset_storage/test2/v2.0.0'),
('90123456-7890-1234-5678-901234567891', 'dataset_storage/test3/v1.0.0'),
('a1b2c3d4-e5f6-7890-1234-567890123456', 'dataset_storage/test3/v1.1.0'),
('b2c3d4e5-f6a7-8901-2345-678901234567', 'dataset_storage/test3/v1.2.0'),
('c3d4e5f6-a7b8-9012-3456-789012345678', 'dataset_storage/test3/v2.0.0'),
('d4e5f6a7-b8c9-0123-4567-890123456780', 'dataset_storage/test4/v1.0.0'),
('e5f6a7b8-c9d0-1234-5678-901234567890', 'dataset_storage/test4/v1.1.0'),
('f6a7b8c9-d0e1-2345-6789-012345678901', 'dataset_storage/test4/v1.2.0'),
('07b8c9d0-e1f2-3456-7890-123456789012', 'dataset_storage/test4/v2.0.0'),
('18c9d0e1-f234-5678-9012-345678901234', 'dataset_storage/test5/v1.0.0'),
('29d0e1f2-3456-7890-1234-567890123456', 'dataset_storage/test5/v1.1.0'),
('3ae1f234-5678-9012-3456-789012345678', 'dataset_storage/test5/v1.2.0'),
('4bf23456-7890-1234-5678-901234567890', 'dataset_storage/test5/v2.0.0'),
('5c034567-8901-2345-6789-012345678901', 'dataset_storage/projectA/sharegpt/v1.0.0'),
('6d145678-9012-3456-7890-123456789012', 'dataset_storage/projectA/sharegpt/v1.1.0'),
('7e256789-0123-4567-8901-234567890123', 'dataset_storage/projectA/sharegpt/v1.2.0'),
('8f367890-1234-5678-9012-345678901234', 'dataset_storage/projectA/sharegpt/v2.0.0'),
('90478901-2345-6789-0123-456789012345', 'dataset_storage/projectA/others/v1.0.0'),
('a1589012-3456-7890-1234-567890123456', 'dataset_storage/projectA/others/v1.1.0'),
('b2690123-4567-8901-2345-678901234567', 'dataset_storage/projectA/others/v1.2.0'),
('c37a1234-5678-9012-3456-789012345678', 'dataset_storage/projectA/others/v2.0.0'),
('d48b2345-6789-0123-4567-890123456789', 'dataset_storage/projectB/openai/v1.0.0'),
('e59c3456-7890-1234-5678-901234567890', 'dataset_storage/projectB/openai/v1.1.0'),
('f6ad4567-8901-2345-6789-012345678901', 'dataset_storage/projectB/openai/v1.2.0'),
('07be5678-9012-3456-7890-123456789012', 'dataset_storage/projectB/openai/v2.0.0'),
('18cf6789-0123-4567-8901-234567890123', 'dataset_storage/test5/v1.0.0'),
('29d07890-1234-5678-9012-345678901234', 'dataset_storage/test5/v1.1.0'),
('3ae18901-2345-6789-0123-456789012345', 'dataset_storage/test5/v1.2.0'),
('4bf29012-3456-7890-1234-567890123456', 'dataset_storage/test5/v2.0.0'),
('5c03a123-4567-8901-2345-678901234567', 'dataset_storage/org1/openai/v1.0.0'),
('6d14b234-5678-9012-3456-789012345678', 'dataset_storage/org1/openai/v1.1.0'),
('7e25c345-6789-0123-4567-890123456789', 'dataset_storage/org1/openai/v1.2.0'),
('8f36d456-7890-1234-5678-901234567890', 'dataset_storage/org1/openai/v2.0.0'),
('9047e567-8901-2345-6789-012345678901', 'dataset_storage/org2/others/v1.0.0'),
('a158f678-9012-3456-7890-123456789012', 'dataset_storage/org2/others/v1.1.0'),
('b2690789-0123-4567-8901-234567890123', 'dataset_storage/org2/others/v1.2.0'),
('c37a1890-1234-5678-9012-345678901234', 'dataset_storage/org2/others/v2.0.0'),
('d48b2901-2345-6789-0123-456789012345', 'dataset_storage/org1/alpaca/v1.0.0'),
('e59c3a12-3456-7890-1234-567890123456', 'dataset_storage/org1/alpaca/v1.1.0'),
('f6ad4b23-4567-8901-2345-678901234567', 'dataset_storage/org1/alpaca/v1.2.0'),
('07be5c34-5678-9012-3456-789012345678', 'dataset_storage/org1/alpaca/v2.0.0'),
('18cf6d45-6789-0123-4567-890123456789', 'dataset_storage/test6/v1.0.0'),
('29d07e56-7890-1234-5678-901234567890', 'dataset_storage/test6/v1.1.0'),
('3ae18f67-8901-2345-6789-012345678901', 'dataset_storage/test6/v1.2.0'),
('4bf29078-9012-3456-7890-123456789012', 'dataset_storage/test6/v2.0.0'),
('5c03b189-0123-4567-8901-234567890123', 'dataset_storage/platform/alpaca/v1.0.0'),
('6d14c290-1234-5678-9012-345678901234', 'dataset_storage/platform/alpaca/v1.1.0'),
('7e25d3a1-2345-6789-0123-456789012345', 'dataset_storage/platform/alpaca/v1.2.0'),
('8f36e4b2-3456-7890-1234-567890123456', 'dataset_storage/platform/alpaca/v2.0.0'),
('9047f5c3-4567-8901-2345-678901234567', 'dataset_storage/platform/sharegpt/v1.0.0'),
('a15806d4-5678-9012-3456-789012345678', 'dataset_storage/platform/sharegpt/v1.1.0'),
('b26917e5-6789-0123-4567-890123456789', 'dataset_storage/platform/sharegpt/v1.2.0'),
('c37a28f6-7890-1234-5678-901234567890', 'dataset_storage/platform/sharegpt/v2.0.0'),
('d48b3907-8901-2345-6789-012345678901', 'dataset_storage/platform/others/v1.0.0'),
('e59c4a18-9012-3456-7890-123456789012', 'dataset_storage/platform/others/v1.1.0'),
('f6ad5b29-0123-4567-8901-234567890123', 'dataset_storage/platform/others/v1.2.0'),
('07be6c3a-1234-5678-9012-345678901234', 'dataset_storage/platform/others/v2.0.0'),
('07be6c3a-1234-5678-9012-345678901235', 'dataset_storage/platform/others/v2.0.0'),
('95598c09-0394-4cfe-aea1-0e4f0c32ef91', 'dataset_storage/test2/v3.0.0'),
('bc77e1c2-8751-4991-a91d-981dd3a9c669', 'dataset_storage/test2/v3.1.0')
ON CONFLICT (id) DO NOTHING;

-- 工单localfvt测试数据
-- 对应的工单数据（状态为TO_BE_ACCEPTED）
INSERT INTO ticket (id, title, description, status, type, creator_id, organization_id, project_id, admin_operator_id, extra_info) VALUES
    ('6a4addf5-a672-4164-9f2f-ff7e532732ef', '数据集导入工单-v3.0.0', 'MANUAL_UPLOAD方式导入数据集版本v3.0.0，待验收', 'TO_BE_ACCEPTED', 'DATA_IMPORT', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 1, '{"datasetId": "317553d1-5d46-43b9-9a3d-b8c42dcef224", "versionId": "920872dc-c50c-4b23-be0c-390b280d86d9", "category": "LLM_FT", "format": "SHAREGPT_FT", "path": "datasets/test2/v3.0.0", "size": "3145728"}'),
    ('3dda2717-4ca1-4ac5-89aa-ff14900ece69', '数据集导入工单-v3.1.0', 'MANUAL_UPLOAD方式导入数据集版本v3.1.0，待验收', 'TO_BE_ACCEPTED', 'DATA_IMPORT', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 1, '{"datasetId": "317553d1-5d46-43b9-9a3d-b8c42dcef224", "versionId": "dd6f8d00-9e7b-4243-8ff5-8a4d7f7ad02b", "category": "LLM_FT", "format": "SHAREGPT_FT", "path": "datasets/test2/v3.1.0", "size": "4194304"}')
ON CONFLICT (id) DO NOTHING;

-- 对应的工单日志数据
INSERT INTO ticket_log (ticket_id, operator_id, action, old_status, new_status, comment, created_at)
SELECT v.ticket_id, v.operator_id, v.action, v.old_status, v.new_status, v.comment, v.created_at
FROM (VALUES
('6a4addf5-a672-4164-9f2f-ff7e532732ef'::uuid, 5, 'CREATE', NULL, 'TO_BE_PROCESSED', '创建数据集导入工单', NOW() - INTERVAL '10 minutes'),
('6a4addf5-a672-4164-9f2f-ff7e532732ef'::uuid, 1, 'ACCEPT', 'TO_BE_PROCESSED', 'PROCESSING', '管理员接受工单', NOW() - INTERVAL '8 minutes'),
('6a4addf5-a672-4164-9f2f-ff7e532732ef'::uuid, 1, 'COMPLETE', 'PROCESSING', 'TO_BE_ACCEPTED', '工单处理完成，待用户验收', NOW() - INTERVAL '5 minutes'),
('3dda2717-4ca1-4ac5-89aa-ff14900ece69'::uuid, 5, 'CREATE', NULL, 'TO_BE_PROCESSED', '创建数据集导入工单', NOW() - INTERVAL '7 minutes'),
('3dda2717-4ca1-4ac5-89aa-ff14900ece69'::uuid, 1, 'ACCEPT', 'TO_BE_PROCESSED', 'PROCESSING', '管理员接受工单', NOW() - INTERVAL '4 minutes'),
('3dda2717-4ca1-4ac5-89aa-ff14900ece69'::uuid, 1, 'COMPLETE', 'PROCESSING', 'TO_BE_ACCEPTED', '工单处理完成，待用户验收', NOW() - INTERVAL '2 minutes')
) AS v(ticket_id, operator_id, action, old_status, new_status, comment, created_at)
WHERE NOT EXISTS (
    SELECT 1 FROM ticket_log tl
    WHERE tl.ticket_id = v.ticket_id
    AND tl.action = v.action
    AND tl.new_status = v.new_status
);
