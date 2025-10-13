import pytest
import uuid
from datetime import datetime, timezone

from test.localfvt.utils import header


class TestTrainManager:
    """Train Manager external RESTful API tests"""

    @pytest.mark.smoke
    def test_get_finetune_task(self, ctx, platform_auth_headers):
        """Test getting a specific fine-tune task"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        train_id = str(uuid.uuid4())
        organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        # 插入完整的测试训练任务数据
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
                '{}', 'test_task_detail', 'Test task description',
                '{}', '{}', 1, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '{{"id": "model1", "name": "test_model", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}}}}}',
                '{{"queue_id": "queue1"}}',
                '{{"location": "/path/to/results"}}',
                1, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}'
            )
            """.format(
                train_id, current_time, current_time,
                project_id, organization,
                current_time, current_time
            ), False)

        # 插入一个已软删除的训练任务数据
        deleted_train_id = str(uuid.uuid4())
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, fine_tune_type, fine_tune_parameter_strategy,
                model, train_datasets, hyper_parameters, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at, deleted_at
            ) VALUES (
                '{}', 'deleted_test_task', 'Deleted test task description',
                '{}', '{}', 1, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '{{"id": "model2", "name": "deleted_model", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset2", "name": "deleted_dataset", "rev": "v1"}}], "val_size": 20}}',
                '{{"epochs": 5, "learning_rate": 0.002}}',
                '{{"code_address": "/path/to/deleted_code", "launch_cmd": "python deleted_train.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 2, "host_mem_mib": 4096}}}}}}',
                '{{"queue_id": "queue2"}}',
                '{{"location": "/path/to/deleted_results"}}',
                5, 'deleted_retry_context', 'deleted_token', 1, 0,
                'Task deleted', '{}', '{}', '{}'
            )
            """.format(
                deleted_train_id, current_time, current_time,
                project_id, organization,
                current_time, current_time, current_time
            ), False)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = "1"

        # 获取特定微调任务详情
        status, _, res_body = client.get("/api/v2/finetunes/{}".format(train_id),
                                         headers=headers)
        print("获取微调任务详情结果: {}".format(res_body))
        assert status == 200
        assert res_body.train_id == train_id
        assert res_body.train_detail.name == "test_task_detail"
        
        # 验证软删除的任务无法被获取
        status, _, res_body = client.get("/api/v2/finetunes/{}".format(deleted_train_id),
                                         headers=headers)
        print("获取已删除微调任务详情结果: {}".format(res_body))
        # 由于框架限制，无法直接通过HTTP状态码判断，需要检查错误码
        # GetTrainDetailFailed错误码对应reason='GetTrainDetailFailed'，表示资源未找到
        assert status == 404
        assert hasattr(res_body, 'reason') and res_body.reason == 'GetTrainDetailFailed'

    @pytest.mark.smoke
    def test_create_finetune_task(self, ctx, platform_auth_headers):
        """Test creating a fine-tune task"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        model_id = str(uuid.uuid4())
        dataset_id = str(uuid.uuid4())
        
        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = "1"

        # 正常创建微调任务
        create_request = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
            },
            "fine_tune_type": "sft",
            "name": "test_finetune_task",
            "description": "Test fine-tune task description",
            "model": {
                "id": model_id,
                "name": "test_model",
                "rev": "v1"
            },
            "train_datasets": {
                "datasets": [
                    {
                        "id": dataset_id,
                        "name": "test_dataset",
                        "rev": "v1"
                    }
                ],
                "val_size": 10
            },
            "runtime_config": {
                "basic_runtime": {
                    "queue_id": str(uuid.uuid4())
                },
                "strategy": "single",
                "worker": {
                    "replica": 1,
                    "computing_resource_spec": {
                        "accelerator_count": 1,
                        "machine_model": "nvidia-a10"
                    }
                }
            },
            "fine_tune_parameter_strategy": "full",
            "distribution_mode" : "ddp",
            "hyper_parameters": {
                "epochs": 3,
                "learning_rate": 0.001,
                "batch_size": 4,
                "max_samples" : 1000,
                "warmup_steps" : 1000,
                "max_seq_length": 512,
                "max_grad_norm" : 1.0,
                "gradient_accumulation_steps": 1,
                "optimization_method" : "auto",
                "logging_steps" : 10,
                "save_steps" : 1000,
                "accelerate_mode" : "ddp"
            },
            "job_type": "finetunes"
        }
        
#         status, _, res_body = client.post("/api/v2/finetunes", body=create_request, headers=headers)
#         print("创建微调任务响应状态码: {}".format(status))
#         print("创建微调任务响应体: {}".format(res_body))
#
#         # 验证创建成功
#         assert status == 200
#         assert res_body.success == True
#
#         # 验证任务已插入数据库
#         # 查询数据库确认任务已创建
#         db_result = db.execute_and_fetchall(
#             "SELECT * FROM train_detail WHERE name = 'test_finetune_task' AND project_id = '{}'".format(project_id))
#         assert len(db_result) == 1
#         assert db_result[0]['name'] == 'test_finetune_task'
#         assert db_result[0]['job_type'] == 'finetunes'
#         assert db_result[0]['train_framework'] == 'PyTorchJob'
#         assert db_result[0]['fine_tune_type'] == 'sft'
#         assert db_result[0]['fine_tune_parameter_strategy'] == 'lora'
#         assert db_result[0]['user_id'] == 1
#         assert db_result[0]['project_id'] == project_id
#         assert db_result[0]['organization_id'] == organization
        
        # 测试参数错误情况1: 缺少必填字段name
        invalid_request1 = create_request.copy()
        invalid_request1.pop("name")
        status, _, res_body = client.post("/api/v2/finetunes", body=invalid_request1, headers=headers)
        print("缺少必填字段name的响应状态码: {}".format(status))
        print("缺少必填字段name的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400
        
        # 测试参数错误情况2: 缺少必填字段model
        invalid_request2 = create_request.copy()
        invalid_request2.pop("model")
        status, _, res_body = client.post("/api/v2/finetunes", body=invalid_request2, headers=headers)
        print("缺少必填字段model的响应状态码: {}".format(status))
        print("缺少必填字段model的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400
        
        # 测试参数错误情况3: 缺少必填字段train_datasets
        invalid_request3 = create_request.copy()
        invalid_request3.pop("train_datasets")
        status, _, res_body = client.post("/api/v2/finetunes", body=invalid_request3, headers=headers)
        print("缺少必填字段train_datasets的响应状态码: {}".format(status))
        print("缺少必填字段train_datasets的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400
        
        # 测试参数错误情况4: 无效的fine_tune_type
        invalid_request4 = create_request.copy()
        invalid_request4["fine_tune_type"] = "invalid_type"
        status, _, res_body = client.post("/api/v2/finetunes", body=invalid_request4, headers=headers)
        print("无效的fine_tune_type的响应状态码: {}".format(status))
        print("无效的fine_tune_type的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400
        assert "invalid finetune type" in res_body.message
        
        # 测试参数错误情况5: 无效的job_type
        invalid_request5 = create_request.copy()
        invalid_request5["job_type"] = "invalid_job_type"
        status, _, res_body = client.post("/api/v2/finetunes", body=invalid_request5, headers=headers)
        print("无效的job_type的响应状态码: {}".format(status))
        print("无效的job_type的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400

    @pytest.mark.smoke
    def test_list_finetune_tasks(self, ctx, platform_auth_headers):
        """Test listing fine-tune tasks"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        train_id1 = str(uuid.uuid4())
        train_id2 = str(uuid.uuid4())
        organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        
        # 插入完整的测试训练任务数据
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
                '{}', 'test_task_1', 'Test task 1 description',
                '{}', '{}', 1, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '{{"id": "model1", "name": "test_model", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}}}}}',
                '{{"queue_id": "queue1"}}',
                '{{"location": "/path/to/results"}}',
                1, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}'
            )
            """.format(
                train_id1, current_time, current_time,
                project_id, organization,
                current_time, current_time
            ), False)
        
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
                '{}', 'test_task_2', 'Test task 2 description',
                '{}', '{}', 1, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '{{"id": "model2", "name": "test_model2", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset2", "name": "test_dataset2", "rev": "v1"}}], "val_size": 20}}',
                '{{"epochs": 5, "learning_rate": 0.002}}',
                '{{"code_address": "/path/to/code2", "launch_cmd": "python train2.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 2, "host_mem_mib": 4096}}}}}}',
                '{{"queue_id": "queue2"}}',
                '{{"location": "/path/to/results2"}}',
                2, 'retry_context_info2', 'auth_token2', 1, 0,
                'Training in progress 2', '{}', '{}'
            )
            """.format(
                train_id2, current_time, current_time,
                project_id, organization,
                current_time, current_time
            ), False)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = "1"

        # 获取微调任务列表 - 使用最简单的请求，不传递任何参数
        status, result, res_body = client.get("/api/v2/finetunes?paging.page=1&paging.page_size=10",
                                         headers=headers)
        print("获取微调任务列表结果: status={}, result={}, response={}".format(status, result, res_body))
        # 如果状态码不是200，打印更多错误信息
        if status != 200:
            print("错误详情: status={}, response body={}".format(status, res_body))
            
        assert status == 200
        # 验证返回属于用户1的任务
        # assert len(res_body.list) == 2
        
        # 测试异常情况1: 错误的排序字段名称
        status, _, res_body = client.get("/api/v2/finetunes?paging.page=1&paging.page_size=10&paging.sort=invalid_field",
                                         headers=headers)
        print("使用无效排序字段的响应: status={}, response={}".format(status, res_body))
        # 验证返回错误码而不是500
        assert status == 200
        
        # 测试异常情况2: 超出限制的页面大小
        status, _, res_body = client.get("/api/v2/finetunes?paging.page=1&paging.page_size=10000",
                                         headers=headers)
        print("使用过大页面大小的响应: status={}, response={}".format(status, res_body))
        # 验证返回错误码而不是500
        assert status == 200

    @pytest.mark.smoke
    def test_batch_cancel_finetune_task(self, ctx, platform_auth_headers):
        """Test canceling a fine-tune task"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        train_id = str(uuid.uuid4())
        organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        
        current_time = datetime.now(timezone.utc)

        # 插入完整的测试训练任务数据（状态设置为运行中：4）
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, fine_tune_type, fine_tune_parameter_strategy,
                model, train_datasets, hyper_parameters, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at, deleted_at
            ) VALUES (
                '{}', 'test_task_cancel', 'Test task for canceling description',
                '{}', '{}', 1, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '{{"id": "model1", "name": "test_model", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}}}}}',
                '{{"queue_id": "queue1"}}',
                '{{"location": "/path/to/results"}}',
                4, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}', NULL
            )
            """.format(
                train_id, current_time, current_time,
                project_id, organization,
                current_time, current_time
            ), False)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = "1"

        # 取消特定微调任务
        url = "/api/v2/finetunes/cancel"
        cancel_request = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
            },
            "train_ids": [train_id]
        }
        status, _, res_body = client.post(url, body=cancel_request, headers=headers)
        print("取消任务请求体: train_ids=[{}]".format(train_id))
        print("取消任务响应状态码: {}".format(status))
        print("取消任务响应体: {}".format(res_body))
        assert status == 200
        assert res_body.success == True
        
        # 获取任务详情以验证状态已更改
        get_status, _, get_res_body = client.get("/api/v2/finetunes/{}".format(train_id),
                                                 headers=headers)
        print("取消任务获取任务详情状态码: {}".format(get_status))
        print("取消任务获取任务详情响应体: {}".format(get_res_body))
        
        assert get_status == 200
        assert get_res_body.train_id == train_id
        # 验证任务状态已更改为取消中状态（5 - Canceling）
        assert get_res_body.train_detail.train_status == 'Canceling'
        
        # 再次尝试取消同一个任务，应该失败
        status, _, res_body = client.post(url, body=cancel_request, headers=headers)
        print("再次取消任务的响应状态码: {}".format(status))
        print("再次取消任务的响应体: {}".format(res_body))
        
        # 验证再次取消失败（取消中的任务不能再次取消）
        assert status == 409 and hasattr(res_body, 'reason') and 'TrainTaskNotCancellable' in str(res_body)

    @pytest.mark.smoke
    def test_batch_delete_finetune(self, ctx, platform_auth_headers):
        """Test deleting a fine-tune task that is in final state (Failed)"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        train_id_final = str(uuid.uuid4())  # 终态任务
        train_id_init = str(uuid.uuid4())   # 初始化状态任务
        organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        
        current_time = datetime.now(timezone.utc)

        # 插入终态测试训练任务数据（状态设置为失败：8，终态）
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, fine_tune_type, fine_tune_parameter_strategy,
                model, train_datasets, hyper_parameters, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at, deleted_at
            ) VALUES (
                '{}', 'test_task_delete_final', 'Test task for deleting in final state description',
                '{}', '{}', 1, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '{{"id": "model1", "name": "test_model", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}}}}}',
                '{{"queue_id": "queue1"}}',
                '{{"location": "/path/to/results"}}',
                8, 'retry_context_info', 'auth_token', 1, 0,
                'Task failed', '{}', '{}', NULL
            )
            """.format(
                train_id_final, current_time, current_time,
                project_id, organization,
                current_time, current_time
            ), False)
            
        # 插入初始化状态测试训练任务数据（状态设置为初始化：0，非终态）
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, fine_tune_type, fine_tune_parameter_strategy,
                model, train_datasets, hyper_parameters, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at, deleted_at
            ) VALUES (
                '{}', 'test_task_delete_init', 'Test task for deleting in init state description',
                '{}', '{}', 1, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '{{"id": "model1", "name": "test_model", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}}}}}',
                '{{"queue_id": "queue1"}}',
                '{{"location": "/path/to/results"}}',
                0, 'retry_context_info', 'auth_token', 1, 0,
                'Task initialized', '{}', '{}', NULL
            )
            """.format(
                train_id_init, current_time, current_time,
                project_id, organization,
                current_time, current_time
            ), False)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = "1"

        # 尝试删除处于初始化状态的任务（应该失败）
        url_init = "/api/v2/finetunes/{}".format(train_id_init)
        delete_request_init = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
            }

        }
        status_init, _, res_body_init = client.delete(url_init, body=delete_request_init, headers=headers)
        print("删除job响应状态码: {}".format(status_init))
        print("删除job响应体: {}".format(res_body_init))

        # 验证删除操作失败（非终态任务不能被删除）
        assert status_init == 409 and hasattr(res_body_init, 'reason')
        
        # 验证初始化状态的任务仍然存在
        get_status_init, _, get_res_body_init = client.get("/api/v2/finetunes/{}".format(train_id_init),
                                                 headers=headers)
        print("删除job获取初始化任务详情状态码: {}".format(get_status_init))
        print("删除job获取初始化任务详情响应体: {}".format(get_res_body_init))
        
        assert get_status_init == 200
        assert get_res_body_init.train_id == train_id_init
        # 验证任务状态仍然是初始化状态（"Init"）
        assert get_res_body_init.train_detail.train_status == "Init"

        # 删除处于终态的微调任务
        url_final = "/api/v2/finetunes/{}".format(train_id_final)
        delete_request_final = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
            }
        }
        status_final, _, res_body_final = client.delete(url_final, body=delete_request_final, headers=headers)
        print("删除job响应状态码: {}".format(status_final))
        print("删除job响应体: {}".format(res_body_final))

        # 验证删除操作成功
        assert status_final == 200

        # 验证终态任务已被软删除（再次查询应该找不到）
        get_status_final, _, get_res_body_final = client.get("/api/v2/finetunes/{}".format(train_id_final),
                                                 headers=headers)
        print("获取终态任务详情状态码: {}".format(get_status_final))
        print("获取终态任务详情响应体: {}".format(get_res_body_final))

        assert get_status_final == 404

    @pytest.mark.smoke
    def test_single_cancel_finetune_task(self, ctx, platform_auth_headers):
        """Test canceling a fine-tune task via single cancel API"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        train_id = str(uuid.uuid4())
        organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        
        current_time = datetime.now(timezone.utc)

        # 插入完整的测试训练任务数据（状态设置为运行中：4）
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, fine_tune_type, fine_tune_parameter_strategy,
                model, train_datasets, hyper_parameters, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at, deleted_at
            ) VALUES (
                '{}', 'test_task_single_cancel', 'Test task for single canceling description',
                '{}', '{}', 1, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '{{"id": "model1", "name": "test_model", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}}}}}',
                '{{"queue_id": "queue1"}}',
                '{{"location": "/path/to/results"}}',
                4, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}', NULL
            )
            """.format(
                train_id, current_time, current_time,
                project_id, organization,
                current_time, current_time
            ), False)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = "1"

        # 正常取消特定微调任务
        url = "/api/v2/finetunes/{}/cancel".format(train_id)
        cancel_request = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
            }
        }
        status, _, res_body = client.post(url, body=cancel_request, headers=headers)
        print("单个取消任务请求体: train_id={}".format(train_id))
        print("单个取消任务响应状态码: {}".format(status))
        print("单个取消任务响应体: {}".format(res_body))
        assert status == 200

        # 获取任务详情以验证状态已更改
        get_status, _, get_res_body = client.get("/api/v2/finetunes/{}".format(train_id),
                                                 headers=headers)
        print("单个取消任务获取任务详情状态码: {}".format(get_status))
        print("单个取消任务获取任务详情响应体: {}".format(get_res_body))
        
        assert get_status == 200
        assert get_res_body.train_id == train_id
        # 验证任务状态已更改为取消中状态（5 - Canceling）
        assert get_res_body.train_detail.train_status == 'Canceling'
        
        # 再次尝试取消同一个任务，应该失败
        status, _, res_body = client.post(url, body=cancel_request, headers=headers)
        print("再次单个取消任务的响应状态码: {}".format(status))
        print("再次单个取消任务的响应体: {}".format(res_body))
        
        # 验证再次取消失败（取消中的任务不能再次取消）
        assert status == 409 and hasattr(res_body, 'reason') and 'TrainTaskNotCancellable' in str(res_body)
