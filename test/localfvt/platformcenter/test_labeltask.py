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

        labelmanager = ctx.grpc_server("LabelManagerServer")
        labelmanager.start()

        wait_for_services(platformcenter, labelmanager, infercenter, quotamanager)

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
                "tags": {"environment": "test", "project": "dataset_test"},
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

        """查询标注任务列表 - 验证 ListLabelTasks 接口"""
        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks",
            headers=headers,
        )

        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        print(f"查询标注任务列表成功，返回数量: {res_body}")