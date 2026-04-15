import pytest
import uuid
from datetime import datetime, timezone

from test.localfvt.utils import header


class TestWorkspaceManager:
    """Workspace Manager external RESTful API tests"""

    # 全局变量定义
    project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
    organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
    user_id = 10
    queue_id = "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3"
    priority = "low"

    # 创建开发环境
    @pytest.mark.smoke
    def test_create_workspace(self, ctx, platform_auth_headers):
        """Test creating a workspace"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 正常创建开发环境
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "config": {
                "workspace_name": "test-workspace",
                "description": "Test workspace description",
                "env_type": "jupyter",
                "ttl_hours": 24,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
                "datasets_config": [
                    {
                        "id": "2eab4d84-7cfd-b474-4334-80e3447e7f4f",
                        "name": "test-dataset",
                        "rev": "v1"
                    }
                ],
                "model_config": [
                    {
                        "id": "e95bc8dc-625b-4476-83e0-f405cbd76599",
                        "name": "test-model",
                        "rev": "latest"
                    }
                ],
                "runtime_config": {
                    "queue_id": self.queue_id,
                    "priority": self.priority,
                    "envs": {
                        "ENV1": "value1",
                        "ENV2": "value2"
                    },
                    "post_commands": "echo hello && echo world",
                    "save_output": True
                },
                "resource_config": {
                    "resource_groups": {
                        "gpu": {
                            "computing_resource_spec": {
                                "machine_model": "A100-2",
                                "accelerator_count": 1,
                                "cpu_cores": 4,
                                "host_mem_mib": 2048
                            },
                            "replica": 1,
                            "priority": "low"
                        }
                    }
                },
                "storage_config": {
                    "work_directory": "/workspace/test"
                }
            }
        }

        # 测试正常创建开发环境
        status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
        print("创建开发环境响应状态码: {}".format(status))
        print("创建开发环境响应体: {}".format(res_body))
        assert status == 200
        assert hasattr(res_body, 'id')
        assert res_body.id != ""
        print("创建的开发环境ID: {}".format(res_body.id))

        # 测试参数错误情况1: 缺少必填字段workspace_name
        invalid_request1 = create_request.copy()
        invalid_request1["config"] = create_request["config"].copy()
        invalid_request1["config"]["workspace_name"] = ""
        status, _, res_body = client.post("/api/v2/workspaces", body=invalid_request1, headers=headers)
        print("workspace_name为空的响应状态码: {}".format(status))
        print("workspace_name为空的响应体: {}".format(res_body))
        assert status == 400

        # 测试参数错误情况2: ttl_hours为0
        invalid_request2 = create_request.copy()
        invalid_request2["config"] = create_request["config"].copy()
        invalid_request2["config"]["ttl_hours"] = 0
        status, _, res_body = client.post("/api/v2/workspaces", body=invalid_request2, headers=headers)
        print("ttl_hours为0的响应状态码: {}".format(status))
        print("ttl_hours为0的响应体: {}".format(res_body))
        assert status == 400

        # 测试参数错误情况3: ttl_hours为负数
        invalid_request3 = create_request.copy()
        invalid_request3["config"] = create_request["config"].copy()
        invalid_request3["config"]["ttl_hours"] = -1
        status, _, res_body = client.post("/api/v2/workspaces", body=invalid_request3, headers=headers)
        print("ttl_hours为负数的响应状态码: {}".format(status))
        print("ttl_hours为负数的响应体: {}".format(res_body))
        assert status == 400

        # 测试参数错误情况4: config为null
        invalid_request4 = create_request.copy()
        invalid_request4["config"] = None
        status, _, res_body = client.post("/api/v2/workspaces", body=invalid_request4, headers=headers)
        print("config为null的响应状态码: {}".format(status))
        print("config为null的响应体: {}".format(res_body))
        assert status == 400

        # 测试不同env_type创建开发环境
        vscode_request = create_request.copy()
        vscode_request["config"] = create_request["config"].copy()
        vscode_request["config"]["workspace_name"] = "test-vscode-workspace"
        vscode_request["config"]["env_type"] = "vscode"
        status, _, res_body = client.post("/api/v2/workspaces", body=vscode_request, headers=headers)
        print("创建VSCode开发环境响应状态码: {}".format(status))
        print("创建VSCode开发环境响应体: {}".format(res_body))
        assert status == 200
        assert hasattr(res_body, 'id')
        print("创建的VSCode开发环境ID: {}".format(res_body.id))

        # 测试SSH类型开发环境
        ssh_request = create_request.copy()
        ssh_request["config"] = create_request["config"].copy()
        ssh_request["config"]["workspace_name"] = "test-ssh-workspace"
        ssh_request["config"]["env_type"] = "ssh"
        status, _, res_body = client.post("/api/v2/workspaces", body=ssh_request, headers=headers)
        print("创建SSH开发环境响应状态码: {}".format(status))
        print("创建SSH开发环境响应体: {}".format(res_body))
        assert status == 200
        assert hasattr(res_body, 'id')
        print("创建的SSH开发环境ID: {}".format(res_body.id))
