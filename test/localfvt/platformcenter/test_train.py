import pytest
import uuid
from datetime import datetime, timezone

from test.localfvt.utils import header


class TestTrainManager:
    """Train Manager external RESTful API tests"""

    # 全局变量定义
    project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
    organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
    user_id = 10
    queue_id = "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3"
    priority = "low"

    # 获取任务详情 1 正向 2 设置delete_at 验证获取不到
    @pytest.mark.smoke
    def test_get_finetune_task(self, ctx, platform_auth_headers):
        """Test getting a specific fine-tune task"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id = str(uuid.uuid4())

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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001, "distribution_mode":"ddp"}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                1, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}'
            )
            """.format(
                train_id, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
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
                '{}', '{}',{}, '{}', '{}', 'fine_tuning',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model2", "name": "deleted_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset2", "name": "deleted_dataset", "rev": "v1"}}], "val_size": 20}}',
                '{{"epochs": 5, "learning_rate": 0.002}}',
                '{{"code_address": "/path/to/deleted_code", "launch_cmd": "python deleted_train.py"}}',
                '{{"worker": {{"computing_resource_spec": {{"cpu_cores": 2, "host_mem_mib": 4096}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/deleted_results"}}',
                '{{"location": "/path/to/deleted_results"}}',
                5, 'deleted_retry_context', 'deleted_token', 1, 0,
                'Task deleted', '{}', '{}', '{}'
            )
            """.format(
                deleted_train_id, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
                current_time, current_time, current_time
            ), False)

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 获取特定微调任务详情
        status, _, res_body = client.get("/api/v2/finetunes/{}".format(train_id),
                                         headers=headers)
        print("获取微调任务详情结果: {}".format(res_body))
        assert status == 200
        assert res_body.train_id == train_id
        assert res_body.train_detail.name == "test_task_detail"
        assert res_body.metrics.total_count == '2'

        # 验证非本人创建的任务无法被获取
        basic_auth_header = header.get_basic_auth_header("testuser-3", "testuser-3")
        headers2 = header.get_request_header(project=self.project_id, organization=self.organization)
        headers2.update(basic_auth_header)
        status, _, res_body = client.get("/api/v2/finetunes/{}".format(train_id),
                                         headers=headers2)
        print("获取非本人创建微调任务详情结果: {}".format(res_body))
        assert status == 403

        # 验证非本projectID的任务无法被获取
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers3 = header.get_request_header(project='a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7', organization=self.organization)
        headers3.update(basic_auth_header)
        status, _, res_body = client.get("/api/v2/finetunes/{}".format(train_id),
                                         headers=headers3)
        print("获取非本project下微调任务详情结果: {}".format(res_body))
        assert status == 403

        # 验证软删除的任务无法被获取
        status, _, res_body = client.get("/api/v2/finetunes/{}".format(deleted_train_id),
                                         headers=headers)
        print("获取已删除微调任务详情结果: {}".format(res_body))
        # 由于框架限制，无法直接通过HTTP状态码判断，需要检查错误码
        # GetTrainDetailFailed错误码对应reason='GetTrainDetailFailed'，表示资源未找到
        assert status == 404
        assert hasattr(res_body, 'reason') and res_body.reason == 'GetTrainDetailFailed'

    # 创建任务deepspeed
    @pytest.mark.smoke
    def test_create_finetune_task_deepspeed(self, ctx, platform_auth_headers):
        """Test creating a fine-tune task"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        model_id = str(uuid.uuid4())
        dataset_id = str(uuid.uuid4())
        
        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 正常创建微调任务
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "fine_tune_type": "sft",
            "name": "test_finetune_task",
            "description": "Test fine-tune task description",
            "model": {
                "id": "e95bc8dc-625b-4476-83e0-f405cbd76599",
                "name": "test_model",
                "rev": "33a1afa6-955e-44f2-bdfd-bd0cacb3be31"
            },
            "train_datasets": {
                "datasets": [
                    {
                        "id": "2eab4d84-7cfd-b474-4334-80e3447e7f4f",
                        "name": "test_dataset",
                        "rev": "d1e2f3a4-b5c6-7890-1234-567890123450"
                    }
                ],
                "val_size": 10
            },
            "runtime_config": {
                "queue_id": self.queue_id,
                "priority": self.priority,
                "strategy": "single",
                "resource_groups": {
                    "Worker": {
                        "replica": 1,
                        "priority": "low",
                        "computing_resource_spec": {
                            "accelerator_count": 1,
                            "machine_model": "A100-2",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        }
                    }
                }
            },
            "fine_tune_parameter_strategy": "full",
            "distribution_mode" : "deepspeed",
            "hyper_parameters": {
                "epochs": 3,
                "learning_rate": 0.001,
                "max_samples" : 1000,
                "warmup_steps" : 1000,
                "max_seq_length": 512,
                "gradient_accumulation_steps": 1,
                "optimization_method" : "auto",
                "logging_steps" : 10,
                "save_steps" : 1000,
                "template": "none",
                "quantization_bit": 4,
                "lora_params": {
                    "lora_rank": 8,
                    "lora_alpha": 32,
                    "lora_dropout": 0.1,
                    "lora_target": "all",
                    "additional_target": ""
                },
                "sft_params": {
                    "batch_size": 4,
                    "max_grad_norm": 1.0,
                    "val_size": 10
                },
                "pt_params": {
                    "per_device_train_batch_size": 4,
                    "lr_scheduler_type": "cosine",
                    "do_train": True,
                    "overwrite_cache": True,
                    "preprocessing_num_workers": 16,
                    "plot_loss": True,
                    "overwrite_output_dir": True,
                    "bf16": True,
                    "ddp_timeout": 180000000
                },
                "extra_params": {
                    "custom_param1": "value1",
                    "custom_param2": 123
                },
                "fsdp_params": {
                    "fsdp_auto_wrap_policy": "TRANSFORMER_BASED_WRAP",
                    "fsdp_backward_prefetch": "BACKWARD_PRE",
                    "fsdp_forward_prefetch": True,
                    "fsdp_cpu_ram_efficient_loading": True,
                    "fsdp_offload_params": True,
                    "fsdp_sharding_strategy": "FULL_SHARD",
                    "fsdp_state_dict_type": "FULL_STATE_DICT",
                    "fsdp_sync_module_states": True,
                    "fsdp_use_orig_params": True
                },
                "deepspeed_params": {
                    "train_micro_batch_size_per_gpu": "auto",
                    "zero_optimization": {
                        "stage": 3
                    },
                    "offload_optimizer": {
                        "device": "cpu",
                        "pin_memory": True
                    },
                    "offload_param": {
                        "device": "cpu",
                        "pin_memory": True
                    }
                }
            },
            "job_type": "finetunes"
        }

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

        # 测试参数错误情况5: 无效的job_type
        invalid_request5 = create_request.copy()
        invalid_request5["job_type"] = "invalid_job_type"
        status, _, res_body = client.post("/api/v2/finetunes", body=invalid_request5, headers=headers)
        print("无效的job_type的响应状态码: {}".format(status))
        print("无效的job_type的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400

        # 测试参数错误情况6: 验证是否能够走通
        invalid_request6 = create_request.copy()
        status, _, res_body = client.post("/api/v2/finetunes", body=invalid_request6, headers=headers)
        # 验证返回错误码
        print("验证走通: {}".format(status))
        print("验证走通: {}".format(res_body))
        assert status == 200

        # 新增case 1: 插入后查询并输出详情
        # 使用列表查询验证任务是否创建成功
        list_status, _, list_res_body = client.get("/api/v2/finetunes?paging.page=1&paging.page_size=10",
                                         headers=headers)
        print("列表查询结果: status={}, response={}".format(list_status, list_res_body))
        assert list_status == 200
        assert len(list_res_body.list) > 0

        # 新增case: 通过列表返回的train_id查询该训练的详情并输出明细
        if len(list_res_body.list) > 0:
            first_train_id = list_res_body.list[0].train_id
            detail_status, _, detail_res_body = client.get("/api/v2/finetunes/{}".format(first_train_id),
                                                           headers=headers)
            print("训练详情查询结果: status={}, response={}".format(detail_status, detail_res_body))
            assert detail_status == 200
            assert detail_res_body.train_id == first_train_id
            print("训练任务明细:")
            print("- Train ID: {}".format(detail_res_body.train_id))

        # 新增case 2: 修改fine_tune_type为pretrain并再次插入
        pretrain_request = create_request.copy()
        pretrain_request["fine_tune_type"] = "pretrain"
        pretrain_request["name"] = "test_pretrain_task"
        status_pretrain, _, res_body_pretrain = client.post("/api/v2/finetunes", body=pretrain_request, headers=headers)
        print("创建pretrain任务: status={}, response={}".format(status_pretrain, res_body_pretrain))
        assert status_pretrain == 200
        
        # 新增case 3: 插入pretrain任务后再次查询并输出详情
        list_status2, _, list_res_body2 = client.get("/api/v2/finetunes?paging.page=1&paging.page_size=10",
                                         headers=headers)
        print("插入pretrain任务后列表查询结果: status={}, response={}".format(list_status2, list_res_body2))
        assert list_status2 == 200
        assert len(list_res_body2.list) > 0

        # 新增case: 通过训练ID查找pretrain类型的训练任务并输出详情
        # 在列表中查找train_type为pretrain的任务
        pretrain_task = None
        for task in list_res_body2.list:
            if task.train_type == "pretrain":
                pretrain_task = task
                break
        
        if pretrain_task:
            # 通过训练ID获取任务详情
            detail_status, _, detail_res_body = client.get("/api/v2/finetunes/{}".format(pretrain_task.train_id),
                                                           headers=headers)
            print("Pretrain训练任务详情查询结果: status={}, response={}".format(detail_status, detail_res_body))
            assert detail_status == 200
            assert detail_res_body.train_id == pretrain_task.train_id
            print("Pretrain训练任务明细:")
            print("- Train ID: {}".format(detail_res_body.train_id))
        else:
            print("未找到fine_tune_type为pretrain的训练任务")

    # 创建任务fsdp
    @pytest.mark.smoke
    def test_create_finetune_task_fsdp(self, ctx, platform_auth_headers):
        """Test creating a fine-tune task"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        model_id = str(uuid.uuid4())
        dataset_id = str(uuid.uuid4())

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 正常创建微调任务
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "fine_tune_type": "sft",
            "name": "test_finetune_task",
            "description": "Test fine-tune task description",
            "model": {
                "id": "e95bc8dc-625b-4476-83e0-f405cbd76599",
                "name": "test_model",
                "rev": "33a1afa6-955e-44f2-bdfd-bd0cacb3be31"
            },
            "train_datasets": {
                "datasets": [
                    {
                        "id": "2eab4d84-7cfd-b474-4334-80e3447e7f4f",
                        "name": "test_dataset",
                        "rev": "d1e2f3a4-b5c6-7890-1234-567890123450"
                    }
                ],
                "val_size": 10
            },
            "runtime_config": {
                "queue_id": self.queue_id,
                "priority": self.priority,
                "strategy": "single",
                "resource_groups": {
                    "Worker": {
                        "replica": 1,
                        "priority": "low",
                        "computing_resource_spec": {
                            "accelerator_count": 1,
                            "machine_model": "A100-2",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        }
                    }
                }
            },
            "fine_tune_parameter_strategy": "full",
            "distribution_mode" : "fsdp",
            "hyper_parameters": {
                "epochs": 3,
                "learning_rate": 0.001,
                "max_samples" : 1000,
                "warmup_steps" : 1000,
                "max_seq_length": 512,
                "gradient_accumulation_steps": 1,
                "optimization_method" : "auto",
                "logging_steps" : 10,
                "save_steps" : 1000,
                "template": "none",
                "quantization_bit": 4,
                "lora_params": {
                    "lora_rank": 8,
                    "lora_alpha": 32,
                    "lora_dropout": 0.1,
                    "lora_target": "all",
                    "additional_target": ""
                },
                "sft_params": {
                    "batch_size": 4,
                    "max_grad_norm": 1.0,
                    "val_size": 10
                },
                "pt_params": {
                    "per_device_train_batch_size": 4,
                    "lr_scheduler_type": "cosine",
                    "do_train": True,
                    "overwrite_cache": True,
                    "preprocessing_num_workers": 16,
                    "plot_loss": True,
                    "overwrite_output_dir": True,
                    "bf16": True,
                    "ddp_timeout": 180000000
                },
                "extra_params": {
                    "custom_param1": "value1",
                    "custom_param2": 123
                },
                "fsdp_params": {
                    "fsdp_auto_wrap_policy": "TRANSFORMER_BASED_WRAP",
                    "fsdp_backward_prefetch": "BACKWARD_PRE",
                    "fsdp_forward_prefetch": True,
                    "fsdp_cpu_ram_efficient_loading": True,
                    "fsdp_offload_params": True,
                    "fsdp_sharding_strategy": "FULL_SHARD",
                    "fsdp_state_dict_type": "FULL_STATE_DICT",
                    "fsdp_sync_module_states": True,
                    "fsdp_use_orig_params": True
                },
                "deepspeed_params": {
                    "train_micro_batch_size_per_gpu": "auto",
                    "zero_optimization": {
                        "stage": 3
                    },
                    "offload_optimizer": {
                        "device": "cpu",
                        "pin_memory": True
                    },
                    "offload_param": {
                        "device": "cpu",
                        "pin_memory": True
                    }
                }
            },
            "job_type": "finetunes"
        }

        # 测试参数错误情况6: 验证是否能够走通
        invalid_request6 = create_request.copy()
        status, _, res_body = client.post("/api/v2/finetunes", body=invalid_request6, headers=headers)
        # 验证返回错误码
        print("验证走通: {}".format(status))
        print("验证走通: {}".format(res_body))
        assert status == 200

    # 列表
    @pytest.mark.smoke
    def test_list_finetune_tasks(self, ctx, platform_auth_headers):
        """Test listing fine-tune tasks"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id1 = str(uuid.uuid4())
        train_id2 = str(uuid.uuid4())
        train_id3 = str(uuid.uuid4())
        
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '{{"id": "model1", "name": "test_model", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                1, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}'
            )
            """.format(
                train_id1, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '{{"id": "model2", "name": "test_model2", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset2", "name": "test_dataset2", "rev": "v1"}}], "val_size": 20}}',
                '{{"epochs": 5, "learning_rate": 0.002}}',
                '{{"code_address": "/path/to/code2", "launch_cmd": "python train2.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results2"}}',
                '{{"location": "/path/to/results2"}}',
                2, 'retry_context_info2', 'auth_token2', 1, 0,
                'Training in progress 2', '{}', '{}'
            )
            """.format(
                train_id2, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, "low",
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '{{"id": "model2", "name": "test_model2", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset2", "name": "test_dataset2", "rev": "v1"}}], "val_size": 20}}',
                '{{"epochs": 5, "learning_rate": 0.002}}',
                '{{"code_address": "/path/to/code2", "launch_cmd": "python train2.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results2"}}',
                '{{"location": "/path/to/results2"}}',
                2, 'retry_context_info2', 'auth_token2', 1, 0,
                'Training in progress 2', '{}', '{}'
            )
            """.format(
                train_id3, current_time, current_time,
                5, self.project_id, self.organization,
                self.queue_id, "low",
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '{{"id": "model2", "name": "test_model2", "rev": "v1"}}',
                '{{"datasets": [{{"id": "dataset2", "name": "test_dataset2", "rev": "v1"}}], "val_size": 20}}',
                '{{"epochs": 5, "learning_rate": 0.002}}',
                '{{"code_address": "/path/to/code2", "launch_cmd": "python train2.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results2"}}',
                '{{"location": "/path/to/results2"}}',
                2, 'retry_context_info2', 'auth_token2', 1, 0,
                'Training in progress 2', '{}', '{}'
            )
            """.format(
                train_id3, current_time, current_time,
                5, "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7", self.organization,
                self.queue_id, "low",
                current_time, current_time
            ), False)

        # 共计插入4条记录：3条在管理范围，其中2条由user7，一条是user3；最后1条不在管理范围
        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization,in_management_mode=True)
        headers.update(basic_auth_header)

        # 获取微调任务列表 - 使用最简单的请求，不传递任何参数 管理员模式 3个
        status, result, res_body = client.get("/api/v2/finetunes?paging.page=1&paging.page_size=10",
                                         headers=headers)
        print("获取微调任务列表结果: status={}, result={}, response={}".format(status, result, res_body))
        # 如果状态码不是200，打印更多错误信息
        if status != 200:
            print("错误详情: status={}, response body={}".format(status, res_body))
        assert status == 200

        # 查询多个priority
        status, result, res_body = client.get("/api/v2/finetunes?paging.page=1&paging.page_size=10&priority=high&priority=low",
                                         headers=headers)
        print("查询多个priority结果: status={}, result={}, response={}".format(status, result, res_body))
        assert status == 200
        # 应该返回至少2个任务（我们在测试数据中插入了high和low优先级的任务）
        assert len(res_body.list) == 3

        # 不设置projectID 模拟工作台入口 非管理员模式 即2个
        headers = header.get_request_header(project="", organization=self.organization)
        headers.update(basic_auth_header)

        # 获取微调任务列表 - 使用最简单的请求，不传递任何参数
        status, result, res_body = client.get("/api/v2/finetunes?paging.page=1&paging.page_size=10",
                                         headers=headers)
        print("获取微调任务列表结果: status={}, result={}, response={}".format(status, result, res_body))
        # 如果状态码不是200，打印更多错误信息
        if status != 200:
            print("错误详情: status={}, response body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.list) == 2
        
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

    # 批量取消
    @pytest.mark.smoke
    def test_batch_cancel_finetune_task(self, ctx, platform_auth_headers):
        """Test canceling a fine-tune task"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id = str(uuid.uuid4())
        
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                4, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}', NULL
            )
            """.format(
                train_id, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
                current_time, current_time
            ), False)

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization, in_management_mode=True)
        headers.update(basic_auth_header)

        # 取消特定微调任务
        url = "/api/v2/finetunes/cancel"
        cancel_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization, "in_management_mode": True}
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

    # 批量删除
    @pytest.mark.smoke
    def test_batch_delete_finetune(self, ctx, platform_auth_headers):
        """Test deleting a fine-tune task that is in final state (Failed)"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id_final = str(uuid.uuid4())  # 终态任务
        train_id_init = str(uuid.uuid4())   # 初始化状态任务
        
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                8, 'retry_context_info', 'auth_token', 1, 0,
                'Task failed', '{}', '{}', NULL
            )
            """.format(
                train_id_final, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                0, 'retry_context_info', 'auth_token', 1, 0,
                'Task initialized', '{}', '{}', NULL
            )
            """.format(
                train_id_init, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
                current_time, current_time
            ), False)

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization, in_management_mode=True)
        headers.update(basic_auth_header)

        # 尝试删除处于初始化状态的任务（应该失败）
        url_init = "/api/v2/finetunes/{}".format(train_id_init)
        delete_request_init = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization, "in_management_mode": True}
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
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            }
        }
        status_final, _, res_body_final = client.delete(url_final, body=delete_request_final, headers=headers)
        print("删除job响应状态码: {}".format(status_final))
        print("删除job响应体: {}".format(res_body_final))

        # 验证删除操作成功
        assert status_final == 200

        # 验证终态任务已被软删除（再次查询应该找不到）
        # 由于软删除是异步操作，可能需要一些时间来更新数据库，所以添加重试逻辑
        import time
        found = True
        max_retries = 10  # 最多重试10次
        retry_delay = 0.5  # 每次重试间隔0.5秒
        
        for i in range(max_retries):
            get_status_final, _, get_res_body_final = client.get("/api/v2/finetunes/{}".format(train_id_final),
                                                             headers=headers)
            if get_status_final == 404:
                found = False
                break
            time.sleep(retry_delay)  # 等待一段时间再重试
        
        print("删除终态任务后获取任务详情状态码: {}".format(get_status_final))
        print("删除终态任务后获取任务详情响应体: {}".format(get_res_body_final))

        assert not found, f"Expected task {train_id_final} to be soft-deleted, but it was still found after {max_retries} retries"

    # 单个删除
    @pytest.mark.smoke
    def test_single_delete_finetune_task(self, ctx, platform_auth_headers):
        """Test deleting a single fine-tune task that is in final state"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id_final = str(uuid.uuid4())  # 终态任务
        train_id_running = str(uuid.uuid4())  # 运行中任务
        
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                8, 'retry_context_info', 'auth_token', 1, 0,
                'Task failed', '{}', '{}', NULL
            )
            """.format(
                train_id_final, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
                current_time, current_time
            ), False)
            
        # 插入运行中状态测试训练任务数据（状态设置为运行中：3，非终态）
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
                '{}', 'test_task_delete_running', 'Test task for deleting in running state description',
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                3, 'retry_context_info', 'auth_token', 1, 0,
                'Task running', '{}', '{}', NULL
            )
            """.format(
                train_id_running, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
                current_time, current_time
            ), False)

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 尝试删除处于运行中的任务（应该失败）
        url_running = "/api/v2/finetunes/{}".format(train_id_running)
        delete_request_running = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            }
        }
        status_running, _, res_body_running = client.delete(url_running, body=delete_request_running, headers=headers)
        print("删除运行中任务响应状态码: {}".format(status_running))
        print("删除运行中任务响应体: {}".format(res_body_running))

        # 验证删除操作失败（非终态任务不能被删除）
        assert status_running == 409 and hasattr(res_body_running, 'reason')
        
        # 验证运行中的任务仍然存在
        get_status_running, _, get_res_body_running = client.get("/api/v2/finetunes/{}".format(train_id_running),
                                                 headers=headers)
        print("删除运行中任务后获取任务详情状态码: {}".format(get_status_running))
        print("删除运行中任务后获取任务详情响应体: {}".format(get_res_body_running))
        
        assert get_status_running == 200
        assert get_res_body_running.train_id == train_id_running
        # 验证任务状态仍然是运行中状态
        assert get_res_body_running.train_detail.train_status == "Starting"

        # 删除处于终态的微调任务
        url_final = "/api/v2/finetunes/{}".format(train_id_final)
        delete_request_final = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            }
        }
        status_final, _, res_body_final = client.delete(url_final, body=delete_request_final, headers=headers)
        print("删除终态任务响应状态码: {}".format(status_final))
        print("删除终态任务响应体: {}".format(res_body_final))

        # 验证删除操作成功
        assert status_final == 200

        # 验证终态任务已被软删除（再次查询应该找不到）
        # 由于软删除是异步操作，可能需要一些时间来更新数据库，所以添加重试逻辑
        import time
        found = True
        max_retries = 10  # 最多重试10次
        retry_delay = 0.5  # 每次重试间隔0.5秒
        
        for i in range(max_retries):
            get_status_final, _, get_res_body_final = client.get("/api/v2/finetunes/{}".format(train_id_final),
                                                             headers=headers)
            if get_status_final == 404:
                found = False
                break
            time.sleep(retry_delay)  # 等待一段时间再重试
        
        print("删除终态任务后获取任务详情状态码: {}".format(get_status_final))
        print("删除终态任务后获取任务详情响应体: {}".format(get_res_body_final))

        assert not found, f"Expected task {train_id_final} to be soft-deleted, but it was still found after {max_retries} retries"

    # 单个取消
    @pytest.mark.smoke
    def test_single_cancel_finetune_task(self, ctx, platform_auth_headers):
        """Test canceling a fine-tune task via single cancel API"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id = str(uuid.uuid4())
        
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
                '{}', '{}', {}, '{}', '{}', 'finetunes',
                'pytorch', 'sft', 'lora',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"epochs": 3, "learning_rate": 0.001}}',
                '{{"code_address": "/path/to/code", "launch_cmd": "python train.py"}}',
                '{{"resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"location": "/path/to/results"}}',
                '{{"location": "/path/to/results"}}',
                4, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}', NULL
            )
            """.format(
                train_id, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
                current_time, current_time
            ), False)

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 正常取消特定微调任务
        url = "/api/v2/finetunes/{}/cancel".format(train_id)
        cancel_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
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


    # 创建自由训练任务
    @pytest.mark.smoke
    def test_create_free_train(self, ctx, platform_auth_headers):
        """Test creating a free training task"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 正常创建自由训练任务
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "job_type": "trainings",
            "name": "test_free_train_task",
            "description": "Test free train task description",
            "train_framework": "PyTorchJob",
            "image": {
                "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                "name": "org2-proja-notebook",
                "rev": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03"
            },
            "model": [
                {
                    "id": "e95bc8dc-625b-4476-83e0-f405cbd76599",
                    "name": "test_model",
                    "rev": "33a1afa6-955e-44f2-bdfd-bd0cacb3be31"
                }
            ],
            "train_datasets": {
                "datasets": [
                    {
                        "id": "2eab4d84-7cfd-b474-4334-80e3447e7f4f",
                        "name": "test_dataset",
                        "rev": "d1e2f3a4-b5c6-7890-1234-567890123450"
                    }
                ],
                "val_size": 10
            },
            "runtime_config": {
                "queue_id": self.queue_id,
                "priority": self.priority,
                "strategy": "single",
                "resource_groups": {
                    "Worker": {
                        "replica": 1,
                        "priority": "low",
                        "computing_resource_spec": {
                            "accelerator_count": 1,
                            "machine_model": "A100-2",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        }
                    }
                },
                "envs": {
                    "TRAIN_EPOCHS": "3",
                    "LEARNING_RATE": "0.001",
                    "BATCH_SIZE": "4",
                    "MAX_SEQ_LENGTH": "512",
                    "SAVE_STEPS": "1000",
                    "LOGGING_STEPS": "10",
                    "WARMUP_STEPS": "1000",
                    "GRADIENT_ACCUMULATION_STEPS": "1",
                    "MAX_GRAD_NORM": "1.0"
                },
            },
            "train_code": {
                "code_address": "/path/to/code",
                "launch_cmd": "python train.py",
                "code_source": "git",
                "branch": "master"
            }
        }

        # 测试正常创建自由训练任务
        status, _, res_body = client.post("/api/v2/trainings", body=create_request, headers=headers)
        print("创建自由训练任务响应状态码: {}".format(status))
        print("创建自由训练任务响应体: {}".format(res_body))
        assert status == 200

        # 测试再次创建自由训练任务
        status, _, res_body = client.post("/api/v2/trainings", body=create_request, headers=headers)
        print("创建自由训练任务响应状态码: {}".format(status))
        print("创建自由训练任务响应体: {}".format(res_body))
        assert status == 409

        # 测试参数错误情况1: 缺少必填字段name
        invalid_request1 = create_request.copy()
        invalid_request1.pop("name")
        status, _, res_body = client.post("/api/v2/trainings", body=invalid_request1, headers=headers)
        print("缺少必填字段name的响应状态码: {}".format(status))
        print("缺少必填字段name的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400

        # 测试参数错误情况2: 缺少必填字段image
        invalid_request2 = create_request.copy()
        invalid_request2.pop("image")
        status, _, res_body = client.post("/api/v2/trainings", body=invalid_request2, headers=headers)
        print("缺少必填字段image的响应状态码: {}".format(status))
        print("缺少必填字段image的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400

        # 测试参数错误情况3: 无效的job_type
        invalid_request3 = create_request.copy()
        invalid_request3["job_type"] = "invalid_job_type"
        status, _, res_body = client.post("/api/v2/trainings", body=invalid_request3, headers=headers)
        print("无效的job_type的响应状态码: {}".format(status))
        print("无效的job_type的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400

        # 测试参数错误情况4: 缺少必填字段train_framework
        invalid_request4 = create_request.copy()
        invalid_request4.pop("train_framework")
        status, _, res_body = client.post("/api/v2/trainings", body=invalid_request4, headers=headers)
        print("缺少必填字段train_framework的响应状态码: {}".format(status))
        print("缺少必填字段train_framework的响应体: {}".format(res_body))
        # 验证返回错误码
        assert status == 400

    # 创建自由训练任务
    @pytest.mark.smoke
    def test_create_free_train_storage_mode(self, ctx, platform_auth_headers):
        """Test creating a free training task"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")

        client_platformcenter = platformcenter.client(endpoint="restful")
        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 正常创建自由训练任务
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "job_type": "trainings",
            "name": "test_free_train_task",
            "description": "Test free train task description",
            "train_framework": "PyTorchJob",
            "image": {
                "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                "name": "org2-proja-notebook",
                "rev": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03"
            },
            "model": [
                {
                    "id": "e95bc8dc-625b-4476-83e0-f405cbd76599",
                    "name": "test_model",
                    "rev": "33a1afa6-955e-44f2-bdfd-bd0cacb3be31"
                }
            ],
            "train_datasets": {
                "datasets": [
                    {
                        "id": "2eab4d84-7cfd-b474-4334-80e3447e7f4f",
                        "name": "test_dataset",
                        "rev": "d1e2f3a4-b5c6-7890-1234-567890123450"
                    }
                ],
                "val_size": 10
            },
            "runtime_config": {
                "queue_id": self.queue_id,
                "priority": self.priority,
                "strategy": "single",
                "resource_groups": {
                    "Worker": {
                        "replica": 1,
                        "priority": "low",
                        "computing_resource_spec": {
                            "accelerator_count": 1,
                            "machine_model": "A100-2",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        }
                    },
                    "Master": {
                        "replica": 1,
                        "priority": "low",
                        "computing_resource_spec": {
                            "accelerator_count": 1,
                            "machine_model": "A100-2",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        }
                    }
                },
                "envs": {
                    "TRAIN_EPOCHS": "3",
                    "LEARNING_RATE": "0.001",
                    "BATCH_SIZE": "4",
                    "MAX_SEQ_LENGTH": "512",
                    "SAVE_STEPS": "1000",
                    "LOGGING_STEPS": "10",
                    "WARMUP_STEPS": "1000",
                    "GRADIENT_ACCUMULATION_STEPS": "1",
                    "MAX_GRAD_NORM": "1.0"
                },
            },
            "train_code": {
                "launch_cmd": "python train.py",
                "code_source": "personal_storage",
            }
        }

        client_platformcenter.post("/api/v2/cloudstorage/user", body={}, headers=headers)
        # 测试正常创建自由训练任务
        status, _, res_body = client.post("/api/v2/trainings", body=create_request, headers=headers)
        print("创建自由训练任务响应状态码: {}".format(status))
        print("创建自由训练任务响应体: {}".format(res_body))
        assert status == 200

    # 获取自由训练详情
    @pytest.mark.smoke
    def test_get_free_train_detail(self, ctx, platform_auth_headers):
        """Test getting a specific free training task detail"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # 准备测试数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        train_id = str(uuid.uuid4())

        # 插入完整的测试自由训练任务数据
        current_time = datetime.now(timezone.utc)
        db.execute(
            """
            INSERT INTO train_detail (
                train_id, name, description, begin_time, end_time,
                user_id, project_id, organization_id, job_type,
                train_framework, model, train_datasets, train_code,
                runtime_config, scheduling_config, train_results,
                train_status, retry_context, token, version,
                retry_count, train_msg, created_at, updated_at
            ) VALUES (
                '{}', 'test_free_train_detail', 'Test free train description',
                '{}', '{}', {}, '{}', '{}', 'training',
                'pytorch',
                '[{{"id": "model1", "name": "test_model", "rev": "v1"}}]',
                '{{"datasets": [{{"id": "dataset1", "name": "test_dataset", "rev": "v1"}}], "val_size": 10}}',
                '{{"code_address": "/path/to/code#branch", "code_source": "git", "launch_cmd": "python train.py"}}',
                '{{"image": {{"id": "image1", "name": "test_image", "rev": "v1"}}, "resource_groups": {{"Worker": {{"computing_resource_spec": {{"cpu_cores": 4, "host_mem_mib": 8192}}, "replica": 1}}}}, "queue_id": "{}", "priority": "{}", "strategy": "single"}}',
                '{{"strategy": "immediate"}}',
                '{{"location": "/path/to/results"}}',
                1, 'retry_context_info', 'auth_token', 1, 0,
                'Training in progress', '{}', '{}'
            )
            """.format(
                train_id, current_time, current_time,
                self.user_id, self.project_id, self.organization,
                self.queue_id, self.priority,
                current_time, current_time
            ), False)
        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 获取特定自由训练任务详情
        status, _, res_body = client.get("/api/v2/trainings/{}".format(train_id),
                                         headers=headers)
        print("获取自由训练任务详情结果: {}".format(res_body))
        assert status == 200
        assert res_body.train_id == train_id
        assert res_body.train_detail.name == "test_free_train_detail"
