import pytest
import uuid

ORG_ID = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
PROJECT_ID = "f6a7b8c9-d0e1-4f23-abcd-ef1234567890"

class TestPreprocessManager:
    """Preprocess Manager external RESTful API tests"""

    @pytest.mark.smoke
    def test_get_preprocess_job_success(self, ctx, platform_auth_headers):
        """Test getting a specific preprocess job successfully"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        dataset_id = str(uuid.uuid4())
        version_id = str(uuid.uuid4())
        target_version_id = str(uuid.uuid4())
        cluster_id = str(uuid.uuid4())
        organization_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        queue_id = str(uuid.uuid4())
        job_id = str(uuid.uuid4())
        
        # 插入测试预处理任务数据
        db.execute(
            "INSERT INTO preprocess_job (id, name, created_at, updated_at, started_at, completed_at, "
            "creator_id, cluster_id, organization_id, project_id, dataset_id, version_id, target_version_id, "
            "status, category, format, purpose, computing_quota_item, queue_id, input_size_bytes, "
            "total_size_bytes, job_status, preprocess_msg) "
            "VALUES ('{}', 'test_preprocess_job', NOW(), NOW(), NOW(), NOW(), "
            "1, '{}', '{}', '{}', '{}', '{}', '{}', "
            "0, 'LLM_FT', 'ALPACA_FT', 'TRAINING', "
            "'{{\"computing_resource_spec\": {{\"machine_model\": \"A100\", \"accelerator_count\": 8, \"cpu_cores\": 32, \"host_mem_mib\": 128000}}, \"replica\": 1, \"priority\": \"high\"}}', "
            "'{}', 2147483648, 4294967296, 'COMPLETED', 'Preprocessing completed successfully')".format(
                job_id, cluster_id, organization_id, project_id, dataset_id, version_id, target_version_id, queue_id), False)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 获取特定预处理任务详情
        status, _, res_body = client.get("/api/v2/datasets/preprocessing/{}".format(job_id), 
                                       headers=headers)
        print("获取预处理任务详情结果: {}".format(res_body))
        assert status == 200
        assert res_body.preprocess_job_list_item.preprocess_id == job_id
        assert res_body.preprocess_job_list_item.name == "test_preprocess_job"
        assert res_body.preprocess_job_list_item.status == "Init"
        assert res_body.category == "LLM_FT"
        assert res_body.format == "ALPACA_FT"
        assert res_body.preprocess_job_list_item.creator_id == "1"
        assert res_body.preprocess_job_list_item.estimated_size_bytes == "2147483648"
        assert res_body.preprocess_job_list_item.actual_size_bytes == "4294967296"
        assert res_body.job_status == "COMPLETED"
        assert res_body.preprocess_msg == "Preprocessing completed successfully"
        # 验证计算资源配额项
        assert res_body.computing_quota is not None
        assert res_body.queue_id == queue_id

        # 使用一个不存在的 job_id
        non_existent_job_id = str(uuid.uuid4())
        # 尝试获取不存在的预处理任务详情
        status, _, res_body = client.get("/api/v2/datasets/preprocessing/{}".format(non_existent_job_id), 
                                       headers=headers)
        print("获取不存在的预处理任务详情结果: 状态码={}, 响应体={}".format(status, res_body))
        # 验证返回404状态码
        assert status == 404

        # 使用无效的ID格式
        invalid_job_id = "invalid-uuid-format"
        # 尝试获取格式错误的预处理任务详情
        status, _, res_body = client.get("/api/v2/datasets/preprocessing/{}".format(invalid_job_id), 
                                       headers=headers)
        print("获取格式错误的预处理任务详情结果: 状态码={}, 响应体={}".format(status, res_body))
        # 验证返回400状态码（错误的请求）
        assert status == 400