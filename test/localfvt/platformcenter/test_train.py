import pytest
import uuid

ORG_ID = "0198cc42-c677-7928-a767-5b6839c261fc"
PROJECT_ID = "1198cc42-c677-7928-a767-5b6839c261fc"

class TestTrainManager:
    """Train Manager external RESTful API tests"""

    @pytest.mark.smoke
    def test_get_finetune_task(self, ctx, platform_auth_headers):
        """Test getting a specific fine-tune task"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id = str(uuid.uuid4())
        train_id = str(uuid.uuid4())
        
        # 插入测试训练任务数据
        db.execute(
            "INSERT INTO train_detail (id, train_id, name, user_id, project_id, organization_id, "
            "job_type, train_framework, fine_tune_type, fine_tune_parameter_strategy, train_status) "
            "VALUES (1, '{}', 'test_task_detail', 1001, '{}', '{}', 'fine_tuning', 'pytorch', 'sft', 'lora', 1)".format(
                train_id, project_id, str(uuid.uuid4())), False)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 获取特定微调任务详情
        status, _, res_body = client.get("/api/v2/finetunes/{}".format(train_id), 
                                       headers=headers)
        print("获取微调任务详情结果: {}".format(res_body))
        assert status == 200
        assert res_body.train_id == train_id
        assert res_body.train_detail.name == "test_task_detail"