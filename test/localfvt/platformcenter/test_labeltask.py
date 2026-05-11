import pytest
import uuid
from test.localfvt.utils import header
from test.localfvt.utils.service_utils import wait_for_services

ORG_ID = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
PROJECT_ID = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
QUEUE_ID = "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3"


class TestLabelTaskManager:
    """标注任务管理端到端测试"""

    @pytest.mark.smoke
    def test_basic_label_task(self, ctx, platform_auth_headers):
        """创建标注任务 - 验证 CreateLabelTask 接口"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        labelmanager = ctx.grpc_server("LabelManagerServer")
        labelmanager.start()

        wait_for_services(platformcenter, labelmanager, infercenter, quotamanager, jobmanager)

        client = platformcenter.client(endpoint="restful")

        auth_headers = platform_auth_headers["testuser-8"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 创建SAVEAS数据集请求
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset4",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_test"],
            },
            "version": {
                "name": "v.2",
                "description": "Initial version",
                "import_method": "SAVE_AS",
                "size": 1024,
                "saveas_storage_path": "pvc://batch:/test/data/saveas_source_path",
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建数据集成功: {res_body}")

        task_name = f"fvt-label-task-{uuid.uuid4().hex[:8]}"
        create_body = {
            "name": task_name,
            "description": "FVT 端到端标注任务测试",
            "dataset_id": dataset_id,
            "dataset_version_id": version_id,
            "config": {
                "label_mode": "manual",
                "compute_quota_config": {
                    "computing_resource_spec": {
                        "machine_model": "A100-2",
                        "cpu_cores": 1,
                        "host_mem_mib": 4096,
                        "accelerator_count": 0,
                    },
                    "replica": 1,
                    "priority": "low",
                },
                "ephemeral_storage_limit_gib": 10,
                "queue_id": QUEUE_ID  # 需要指定队列ID
            },
        }

        # 发送创建标注任务请求
        status, _, res_body = client.post(
            "/api/v2/datasets/labeltasks",
            body=create_body,
            headers=headers,
        )

        # 验证响应状态码
        assert status == 200, f"创建标注任务失败，状态码: {status}, 响应: {res_body}"
        
        # 验证返回的响应体包含 label_task_id
        assert hasattr(res_body, 'id'), f"响应缺少id字段: {res_body}"
        task_id = res_body.id
        assert task_id, f"label_task_id为空: {res_body}"
        
        print(f"创建标注任务成功: {res_body}")

        # 测试正常启动标注任务（INIT状态）
        start_url = f"/api/v2/datasets/labeltasks/{task_id}/start"
        status, _, res_body = client.post(start_url, body={}, headers=headers)
        print(f"启动标注任务响应状态码: {status}")
        print(f"启动标注任务响应体: {res_body}")
        assert status in [200]

        # 测试启动不存在的标注任务
        non_existent_id = str(uuid.uuid4())
        start_url_non_existent = f"/api/v2/datasets/labeltasks/{non_existent_id}/start"
        status, _, res_body = client.post(start_url_non_existent, body={}, headers=headers)
        print(f"启动不存在的标注任务响应状态码: {status}")
        print(f"启动不存在的标注任务响应体: {res_body}")
        assert status == 404

        # 测试正常停止标注任务
        stop_url = f"/api/v2/datasets/labeltasks/{task_id}/stop"
        status, _, res_body = client.post(stop_url, body={}, headers=headers)
        print(f"停止标注任务响应状态码: {status}")
        print(f"停止标注任务响应体: {res_body}")
        assert status == 200

        # 测试停止不存在的标注任务
        non_existent_id = str(uuid.uuid4())
        stop_url_non_existent = f"/api/v2/datasets/labeltasks/{non_existent_id}/stop"
        status, _, res_body = client.post(stop_url_non_existent, body={}, headers=headers)
        print(f"停止不存在的标注任务响应状态码: {status}")
        print(f"停止不存在的标注任务响应体: {res_body}")
        assert status == 404


        # 测试正常删除标注任务
        delete_url = f"/api/v2/datasets/labeltasks/{task_id}"
        status, _, res_body = client.delete(delete_url, body={}, headers=headers)
        print(f"删除标注任务响应状态码: {status}")
        print(f"删除标注任务响应体: {res_body}")
        # PENDIGN状态应该不允许删除
        assert status == 409

        # 测试删除不存在的标注任务
        non_existent_id = str(uuid.uuid4())
        delete_url_non_existent = f"/api/v2/datasets/labeltasks/{non_existent_id}"
        status, _, res_body = client.delete(delete_url_non_existent, body={}, headers=headers)
        print(f"删除不存在的标注任务响应状态码: {status}")
        print(f"删除不存在的标注任务响应体: {res_body}")
        assert status == 404

        # 测试不同用户不能删除其他用户的label task
        # 创建一个新的label task
        task_name2 = f"fvt-label-task-delete-2-{uuid.uuid4().hex[:8]}"
        create_body2 = create_body.copy()
        create_body2["name"] = task_name2
        status, _, res_body = client.post(
            "/api/v2/datasets/labeltasks",
            body=create_body2,
            headers=headers,
        )
        assert status == 200
        task_id2 = res_body.id
        print(f"创建的第二个标注任务ID: {task_id2}")

        # 测试正常删除标注任务
        delete_url = f"/api/v2/datasets/labeltasks/{task_id2}"
        status, _, res_body = client.delete(delete_url, body={}, headers=headers)
        print(f"删除标注任务响应状态码: {status}")
        print(f"删除标注任务响应体: {res_body}")
        # PENDIGN状态应该不允许删除
        assert status == 200

        # 使用不同用户尝试删除（testuser-4）
        auth_headers_other = platform_auth_headers["testuser-4"]
        headers_other = {
            **auth_headers_other,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        delete_url_other = f"/api/v2/datasets/labeltasks/{task_id2}"
        status, _, res_body = client.delete(delete_url_other, body={}, headers=headers_other)
        print(f"其他用户删除标注任务响应状态码: {status}")
        print(f"其他用户删除标注任务响应体: {res_body}")
        # 不同用户不能删除，应该返回 403 或 404
        assert status in [403, 404]

        """查询标注任务列表 - 验证 ListLabelTasks 接口"""
        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks",
            headers=headers,
        )

        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        print(f"查询标注任务列表成功，返回数量: {res_body}")

        # 创建标注任务2
        task_name = f"fvt-label-task-{uuid.uuid4().hex[:8]}"
        create_body = {
            "name": task_name,
            "description": "FVT 端到端标注任务测试2",
            "dataset_id": dataset_id,
            "dataset_version_id": version_id,
            "config": {
                "label_mode": "ocr",
                "compute_quota_config": {
                    "computing_resource_spec": {
                        "machine_model": "A100-2",
                        "cpu_cores": 2,
                        "host_mem_mib": 4096,
                        "accelerator_count": 0,
                    },
                    "replica": 1,
                    "priority": "low",
                },
                "ephemeral_storage_limit_gib": 10,
                "queue_id": QUEUE_ID  # 需要指定队列ID
            },
        }

        # 发送创建标注任务请求
        status, _, res_body = client.post(
            "/api/v2/datasets/labeltasks",
            body=create_body,
            headers=headers,
        )

        assert status == 200, f"创建标注任务失败，状态码: {status}, 响应: {res_body}"
        task_id = res_body.id
        assert task_id, f"label_task_id为空: {res_body}"
        print(f"创建标注任务成功: {res_body}")

        # 验证查看标注任务详情
        status, _, res_body = client.get(
            f"/api/v2/datasets/labeltasks/{task_id}",
            headers=headers,
        )
        print(f"查看标注任务详情成功: {res_body}")
        assert status == 200, f"查看标注任务详情失败，HTTP status={status}, body={res_body}"
        assert res_body.label_task_id == task_id, f"返回的id与创建的id不一致: {res_body}"
        assert res_body.name == task_name, f"返回的任务名称与创建的任务名称不一致: {res_body}"
        assert res_body.description == "FVT 端到端标注任务测试2", f"返回的任务描述与创建的任务描述不一致: {res_body}"
        assert res_body.dataset_id == dataset_id, f"返回的数据集id与创建的数据集id不一致: {res_body}"
        assert res_body.dataset_version_id == version_id, f"返回的数据集版本id与创建的数据集版本id不一致: {res_body}"
        assert res_body.status == "INIT", f"返回的任务状态与创建的任务状态不一致: {res_body}"
        assert res_body.config.label_mode == "ocr", f"返回的任务配置与创建的任务配置不一致: {res_body}"
        assert res_body.config.compute_quota_config.computing_resource_spec.machine_model == "A100-2"

        # 验证list label tasks
        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks",
            headers=headers,
        )
        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        print(f"查询标注任务列表成功，返回数量: {res_body}")
        assert len(res_body.list) == 3, f"返回的任务数量不是3个: {res_body}"


        # 普通用户创建数据集的标注任务
        normal_headers = platform_auth_headers["testuser-9"]
        n_headers = {
            **normal_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        #创建数据集
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset5",
                "source_name": "test_source5",
                "description": "This is a test dataset5",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_test5"],
            },
            "version": {
                "name": "v.2",
                "description": "Initial version",
                "import_method": "SAVE_AS",
                "size": 1024,
                "saveas_storage_path": "pvc://batch:/test/data/saveas_source_path",
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=n_headers
        )

        # 验证创建成功
        assert status == 200
        n_dataset_id = res_body.id
        n_version_id = res_body.version_id
        print(f"创建数据集成功: {res_body}")

        # 创建标注任务3
        task_name = f"fvt-label-task-{uuid.uuid4().hex[:8]}"
        create_body = {
            "name": task_name,
            "description": "FVT 端到端标注任务测试3",
            "dataset_id": n_dataset_id,
            "dataset_version_id": n_version_id,
            "config": {
                "label_mode": "ocr",
                "compute_quota_config": {
                    "computing_resource_spec": {
                        "machine_model": "A100-2",
                        "cpu_cores": 3,
                        "host_mem_mib": 4096,
                        "accelerator_count": 0,
                    },
                    "replica": 1,
                    "priority": "low",
                },
                "ephemeral_storage_limit_gib": 10,
                "queue_id": QUEUE_ID  # 需要指定队列ID
            },
        }

        # 发送创建标注任务请求
        status, _, res_body = client.post(
            "/api/v2/datasets/labeltasks",
            body=create_body,
            headers=n_headers,
        )

        assert status == 200, f"创建标注任务失败，状态码: {status}, 响应: {res_body}"
        task_id = res_body.id
        assert task_id, f"label_task_id为空: {res_body}"
        print(f"创建标注任务3成功: {res_body}")

        # 验证list label tasks 普通用户下
        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks",
            headers=n_headers,
        )
        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        print(f"查询标注任务列表成功，返回数量: {res_body}")
        assert len(res_body.list) == 1, f"返回的任务数量不是1个: {res_body}"
        print(f"验证返回的任务数量是1个: {res_body}")

        # 验证list label tasks 管理员的管理模式下
        m_headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            "In-Management-Mode":"true",
        }

        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks",
            headers=m_headers,
        )
        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        print(f"查询标注任务列表成功，返回数量: {res_body}")
        assert len(res_body.list) == 4, f"返回的任务数量不是4个: {res_body}"
        print(f"验证返回的任务数量是3个: {res_body}")

        # 查询标注类型为ocr且优先级为low的标注任务
        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks?label_mode=ocr&priority=low",
            headers=m_headers,
        )
        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        assert len(res_body.list) == 2, f"返回的任务数量不是1个: {res_body}"

        # 查询标注类型为ocr且优先级为high的标注任务
        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks?label_mode=ocr&priority=high",
            headers=m_headers,
        )
        print(f"查询标注任务列表成功，返回数量: {res_body}")
        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        assert len(getattr(res_body, 'list', [])) == 0, f"返回的任务数量不是0个: {res_body}"

        # 查询queue_id为7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3的标注任务
        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks?queue_id=7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3",
            headers=m_headers,
        )
        print(f"查询标注任务列表成功，返回数量: {res_body}")
        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        assert len(res_body.list) == 4, f"返回的任务数量不是1个: {res_body}"


