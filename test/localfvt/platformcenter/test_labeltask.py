import pytest
import uuid
from test.localfvt.utils import header
from test.localfvt.utils.service_utils import wait_for_services

# 使用 conftest.py 中预置的 org1/projectA 数据
ORG_ID = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
PROJECT_ID = "b2c3d4e5-f6a7-4891-bcde-f23456789012"

# 使用占位 UUID，实际测试中需替换为真实的数据集 ID
DATASET_ID = "550e8400-e29b-41d4-a716-446655440000"
DATASET_VERSION_ID = "550e8400-e29b-41d4-a716-446655440001"

SUCCESS = "success"


class TestLabelTaskManager:
    """标注任务管理端到端测试"""

    @pytest.mark.smoke
    def test_basic_label_task(self, ctx, platform_auth_headers):
        """创建标注任务 - 验证 CreateLabelTask 接口"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        labelmanager = ctx.grpc_server("LabelManagerServer")
        labelmanager.start()

        wait_for_services(platformcenter, labelmanager)

        client = platformcenter.client(endpoint="restful")

        auth_headers = platform_auth_headers["testuser-3"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        task_name = f"fvt-label-task-{uuid.uuid4().hex[:8]}"
        create_body = {
            "name": task_name,
            "description": "FVT 端到端标注任务测试",
            "dataset_id": DATASET_ID,
            "dataset_version_id": DATASET_VERSION_ID,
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
            },
        }

        status, _, res_body = client.post(
            "/api/v2/datasets/labeltasks",
            body=create_body,
            headers=headers,
        )

        assert status == 200, f"创建标注任务失败，HTTP status={status}, body={res_body}"
        print(f"创建标注任务成功: {res_body}")

        """查询标注任务列表 - 验证 ListLabelTasks 接口"""
        status, _, res_body = client.get(
            "/api/v2/datasets/labeltasks",
            headers=headers,
        )

        assert status == 200, f"查询标注任务列表失败，HTTP status={status}, body={res_body}"
        print(f"查询标注任务列表成功，返回数量: {res_body}")