import pytest
import uuid
from datetime import datetime, timezone

from test.localfvt.utils import header


class TestTrainMetrics:
    """Train Metrics external RESTful API tests"""

    # 全局变量定义
    project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
    organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
    user_id = 9

    @pytest.mark.smoke
    def test_create_metrics(self, ctx, platform_auth_headers):
        """Test creating train metrics"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id = str(uuid.uuid4())

        # 插入训练任务数据以便关联
        current_time = datetime.now(timezone.utc)
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, fine_tune_type, fine_tune_parameter_strategy,
                model, train_datasets, hyper_parameters, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at
            ) VALUES (
                '{}', 'test_task_for_metrics', 'Test task for metrics',
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3", "priority": "high", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                1, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}'
            )
            """.format(
                train_id, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                current_time, current_time
            ), False)

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 正常创建训练指标
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-7"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "list": [
                {
                    "meta": {
                        "project_id": self.project_id,
                        "train_id": train_id,
                        "user_id": self.user_id
                    },
                    "metrics": {
                        "loss": 0.95,
                        "accuracy": 0.75
                    },
                    "step": 100,
                    "timestamp": datetime.now(timezone.utc).isoformat()
                },
                {
                    "meta": {
                        "project_id": self.project_id,
                        "train_id": train_id,
                        "user_id": self.user_id
                    },
                    "metrics": {
                        "loss": 0.85,
                        "accuracy": 0.82
                    },
                    "step": 200,
                    "timestamp": datetime.now(timezone.utc).isoformat()
                }
            ]
        }

        # 发送创建指标请求
        status, _, res_body = client.post("/api/v2/trainings/metrics", body=create_request, headers=headers)
        print("创建训练指标结果: status={}, response={}".format(status, res_body))
        assert status == 200

    @pytest.mark.smoke
    def test_get_train_metrics(self, ctx, platform_auth_headers):
        """Test getting train metrics"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id = str(uuid.uuid4())

        # 插入训练任务数据
        current_time = datetime.now(timezone.utc)
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, fine_tune_type, fine_tune_parameter_strategy,
                model, train_datasets, hyper_parameters, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at
            ) VALUES (
                '{}', 'test_task_for_get_metrics_by_step', 'Test task for get metrics by step',
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3", "priority": "high", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                1, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}'
            )
            """.format(
                train_id, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                current_time, current_time
            ), False)

        # 插入训练指标数据
        timestamp1 = datetime.now(timezone.utc).isoformat()
        timestamp2 = datetime.now(timezone.utc).isoformat()
        db.execute(
            """
            INSERT INTO train_metrics_detail (
                project_id, user_id, train_id, step, metrics_detail, created_at, updated_at
            ) VALUES 
            ('{}', {}, '{}', 100, '{{"loss": 0.95, "accuracy": 0.75}}', '{}', '{}'),
            ('{}', {}, '{}', 200, '{{"loss": 0.85, "accuracy": 0.82}}', '{}', '{}')
            """.format(
                self.project_id, self.user_id, train_id, timestamp1, timestamp1,
                self.project_id, self.user_id, train_id, timestamp2, timestamp2
            ), False)

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 获取训练指标
        status, _, res_body = client.get("/api/v2/trainings/{}/metrics".format(train_id),
                                         headers=headers)
        print("获取训练指标结果: status={}, response={}".format(status, res_body))
        assert status == 200
        assert res_body.total_count == '2'
        assert len(res_body.items) >= 2
        assert res_body.current_max_step == 200

        # 验证返回的数据结构
        for item in res_body.items:
            assert hasattr(item, 'id')
            assert hasattr(item, 'train_id')
            assert hasattr(item, 'step')
            assert hasattr(item, 'metrics_detail')

    @pytest.mark.smoke
    def test_get_train_metrics_by_step(self, ctx, platform_auth_headers):
        """Test getting train metrics by step range"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id = str(uuid.uuid4())

        # 插入训练任务数据
        current_time = datetime.now(timezone.utc)
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, fine_tune_type, fine_tune_parameter_strategy,
                model, train_datasets, hyper_parameters, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at
            ) VALUES (
                '{}', 'test_task_for_get_metrics_by_step', 'Test task for get metrics by step',
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3", "priority": "high", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                1, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}'
            )
            """.format(
                train_id, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                current_time, current_time
            ), False)

        # 插入训练指标数据
        timestamp1 = datetime.now(timezone.utc).isoformat()
        timestamp2 = datetime.now(timezone.utc).isoformat()
        timestamp3 = datetime.now(timezone.utc).isoformat()
        db.execute(
            """
            INSERT INTO train_metrics_detail (
                project_id, user_id, train_id, step, metrics_detail, created_at, updated_at
            ) VALUES 
            ('{}', {}, '{}', 50, '{{"loss": 1.2, "accuracy": 0.6}}', '{}', '{}'),
            ('{}', {}, '{}', 100, '{{"loss": 0.95, "accuracy": 0.75}}', '{}', '{}'),
            ('{}', {}, '{}', 200, '{{"loss": 0.85, "accuracy": 0.82}}', '{}', '{}'),
            ('{}', {}, '{}', 300, '{{"loss": 0.75, "accuracy": 0.88}}', '{}', '{}')
            """.format(
                self.project_id, self.user_id, train_id, timestamp1, timestamp1,
                self.project_id, self.user_id, train_id, timestamp2, timestamp2,
                self.project_id, self.user_id, train_id, timestamp3, timestamp3,
                self.project_id, self.user_id, train_id, timestamp3, timestamp3
            ), False)

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 根据步数范围获取训练指标 (min_step=100, max_step=250)
        status, _, res_body = client.get("/api/v2/trainings/{}/metrics/step?min_step=100&max_step=250".format(train_id),
                                         headers=headers)
        print("根据步数范围获取训练指标结果: status={}, response={}".format(status, res_body))
        assert status == 200
        # 应该只返回step为100和200的数据
        assert len(res_body.items) == 2
        for item in res_body.items:
            assert item.step >= 100 and item.step <= 250

        # 测试获取所有步数大于等于150的指标 (min_step=150, max_step=-1)
        status, _, res_body = client.get("/api/v2/trainings/{}/metrics/step?min_step=150&max_step=300".format(train_id),
                                         headers=headers)
        print("获取步数>=150的训练指标结果: status={}, response={}".format(status, res_body))
        assert status == 200
        # 应该返回step为200和300的数据
        assert len(res_body.items) == 2
        for item in res_body.items:
            assert item.step >= 150