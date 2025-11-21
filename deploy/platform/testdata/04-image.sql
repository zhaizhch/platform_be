DO $$
DECLARE
	cluster_id UUID := '00000000-0000-0000-0000-000000000001';
	project_id_1 UUID := 'b2c3d4e5-f6a7-4891-bcde-f23456789012';
	project_id_2 UUID := 'f6a7b8c9-d0e1-4f23-abcd-ef1234567890';
	project_id_3 UUID := '1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7';
	project_id_4 UUID := 'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7';
	organization_id_1 UUID := 'a1b2c3d4-e5f6-4890-abcd-ef1234567890';
	organization_id_2 UUID := 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6';
BEGIN

	-- 自定义镜像测试数据，依赖 deploy/platform/testdata/00-base.sql 中的组织、项目和用户
	INSERT INTO images (
		id, name, tag, description,
		type, size, used_for, source_type, status,
		creator_id, owner_id, owner_type,
		project_id, organization_id, cluster_id,
		source_from, fqin,
		created_at, updated_at
	) VALUES
	(
		'3cc25668-1fd3-4e6d-bd7a-6293fdd1c801',
		'org1-proja-custom-train',
		'2025.09',
		'组织1项目A自定义训练镜像，集成常用深度学习框架与加速库',
		2,
		18923456789,
		B'0000000000000100',
		2,
		1,
		5,
		project_id_1,
		2,
		project_id_1,
		organization_id_1,
		cluster_id,
		'dockerfile://git.example.com/org1/proja/runtime:main',
		'harbor.example.com/org1/proja/custom-train:2025.09',
		'2025-09-18T10:00:00+00:00'::TIMESTAMPTZ,
		'2025-09-19T10:00:00+00:00'::TIMESTAMPTZ
	),
	(
		'f6132bb8-1d1e-4cc7-9dc4-0d23d92bca02',
		'org1-projb-gpu-infer',
		'v1.0.0-gpu',
		'组织1项目B面向GPU推理的自定义镜像，基于CUDA 12.3 与 TensorRT',
		2,
		17654321987,
		B'0000000000000010',
		1,
		1,
		6,
		project_id_2,
		2,
		project_id_2,
		organization_id_1,
		cluster_id,
		'harbor.internal/org1/projb/base:cuda12.3',
		'harbor.example.com/org1/projb/gpu-infer:v1.0.0',
		'2025-09-17T09:30:00+00:00'::TIMESTAMPTZ,
		'2025-09-19T02:45:00+00:00'::TIMESTAMPTZ
	),
	(
		'6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03',
		'org2-proja-notebook',
		'2025.08-dev',
		'组织2项目A自定义开发镜像，预装JupyterLab与研发工具',
		2,
		5632187654,
		B'0000000000010001',
		2,
		1,
		9,
		project_id_3,
		2,
		project_id_3,
		organization_id_2,
		cluster_id,
		'gitlab://org2/proja/docker-images/notebook',
		'registry.org2.local/proja/notebook:2025.08-dev',
		'2025-08-28T08:00:00+00:00'::TIMESTAMPTZ,
		'2025-09-19T03:15:00+00:00'::TIMESTAMPTZ
	),
	(
		'4cf0d7fa-9bf9-4da3-9f7f-192837465a04',
		'org2-projb-data-prep',
		'v0.9.1',
		'组织2项目B用于数据清洗与特征工程的自定义镜像',
		2,
		9023456781,
		B'0000000000001100',
		3,
		4,
		10,
		project_id_4,
		2,
		project_id_4,
		organization_id_2,
		cluster_id,
		'workspace://jobs/finetune-run-4821/output',
		'registry.org2.local/projb/data-prep:v0.9.1',
		'2025-09-10T06:20:00+00:00'::TIMESTAMPTZ,
		'2025-09-18T11:40:00+00:00'::TIMESTAMPTZ
	),
	(
		'9e1c6b20-3c3f-4dd4-9fdc-f8d97c745a05',
		'org1-shared-vision-base',
		'v2.1',
		'组织1共享的视觉推理基础镜像，基于OpenVINO进行部署',
		2,
		14563214563,
		B'0000000000010010',
		4,
		9,
		3,
		organization_id_1,
		3,
		NULL,
		organization_id_1,
		cluster_id,
		'harbor.example.com/public/vision-base:v2.0',
		'harbor.example.com/org1/shared/vision-base:v2.1',
		'2025-07-22T04:00:00+00:00'::TIMESTAMPTZ,
		'2025-09-16T09:10:00+00:00'::TIMESTAMPTZ
	),
	(
		'2f31c814-7041-4565-9d57-248fb02a1a06',
		'user8-experiment-nlp',
		'r0.1',
		'用户testuser-8的实验性NLP训练镜像，包含Gaudi2加速库',
		2,
		7345621890,
		B'0000000000010100',
		2,
		1,
		10,
		'10',
		1,
		project_id_4,
		organization_id_2,
		cluster_id,
		'workspace://users/10/builds/finetune-runtime',
		'registry.org2.local/users/testuser-8/experiment-nlp:r0.1',
		'2025-09-12T12:00:00+00:00'::TIMESTAMPTZ,
		'2025-09-18T08:30:00+00:00'::TIMESTAMPTZ
	)
	ON CONFLICT (id) DO NOTHING;

	-- 自定义镜像标签
	INSERT INTO image_labels (image_id, key, value) VALUES
		('3cc25668-1fd3-4e6d-bd7a-6293fdd1c801', 'system.runtime.Python', '3.11'),
		('3cc25668-1fd3-4e6d-bd7a-6293fdd1c801', 'system.framework.PyTorch', '2.5.1'),
		('3cc25668-1fd3-4e6d-bd7a-6293fdd1c801', 'resource.accelerator', 'NVIDIA-A100'),
		('f6132bb8-1d1e-4cc7-9dc4-0d23d92bca02', 'system.runtime.Python', '3.10'),
		('f6132bb8-1d1e-4cc7-9dc4-0d23d92bca02', 'system.cuda.version', '12.3'),
		('f6132bb8-1d1e-4cc7-9dc4-0d23d92bca02', 'system.framework.TensorRT', '9.1'),
		('6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03', 'system.runtime.Python', '3.12'),
		('6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03', 'system.framework.JupyterLab', '4.2'),
		('6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03', 'system.os.Ubuntu', '22.04'),
		('4cf0d7fa-9bf9-4da3-9f7f-192837465a04', 'system.runtime.Python', '3.11'),
		('4cf0d7fa-9bf9-4da3-9f7f-192837465a04', 'system.tool.Prefect', '2.16'),
		('4cf0d7fa-9bf9-4da3-9f7f-192837465a04', 'system.os.Ubuntu', '20.04'),
		('9e1c6b20-3c3f-4dd4-9fdc-f8d97c745a05', 'system.runtime.Python', '3.10'),
		('9e1c6b20-3c3f-4dd4-9fdc-f8d97c745a05', 'system.framework.OpenVINO', '2024.1'),
		('9e1c6b20-3c3f-4dd4-9fdc-f8d97c745a05', 'system.os.Ubuntu', '22.04'),
		('2f31c814-7041-4565-9d57-248fb02a1a06', 'system.runtime.Python', '3.11'),
		('2f31c814-7041-4565-9d57-248fb02a1a06', 'system.framework.PyTorch', '2.4.0'),
		('2f31c814-7041-4565-9d57-248fb02a1a06', 'resource.accelerator', 'Gaudi2')
	ON CONFLICT (image_id, key) DO NOTHING;

END $$;
