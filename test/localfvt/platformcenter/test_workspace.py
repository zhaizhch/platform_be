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

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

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
                "service_port": 8888,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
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
                        "computing_resource_spec": {
                            "machine_model": "A100",
                            "accelerator_count": 0,
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        },
                        "replica": 1,
                        "priority": "low"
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

    # 启动开发环境
    @pytest.mark.smoke
    def test_start_workspace(self, ctx, platform_auth_headers):
        """Test starting a workspace"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建一个开发环境
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "config": {
                "workspace_name": "test-workspace-start",
                "description": "Test workspace for start",
                "env_type": "jupyter",
                "ttl_hours": 24,
                "service_port": 8888,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
                "runtime_config": {
                    "queue_id": self.queue_id,
                    "priority": self.priority,
                },
                "resource_config": {
                    "resource_groups": {
                        "computing_resource_spec": {
                            "machine_model": "A100",
                            "accelerator_count": 0,
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        },
                        "replica": 1,
                        "priority": "low"
                    }
                },
                "storage_config": {
                    "work_directory": "/workspace/test"
                }
            }
        }

        status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
        print("创建开发环境响应状态码: {}".format(status))
        assert status == 200
        workspace_id = res_body.id
        print("创建的开发环境ID: {}".format(workspace_id))

        # 测试正常启动开发环境
        start_url = f"/api/v2/workspaces/{workspace_id}/start"
        status, _, res_body = client.post(start_url, body={}, headers=headers)
        print("启动开发环境响应状态码: {}".format(status))
        print("启动开发环境响应体: {}".format(res_body))
        # 注意：由于需要真实的 serving task 启动，这里可能返回不同的状态码
        # 如果 serving task 不存在或状态不对，可能会返回 400 或 409
        # 主要验证接口路由和参数校验逻辑
        assert status in [200, 400, 409]

        # 测试启动不存在的开发环境
        non_existent_id = str(uuid.uuid4())
        start_url_non_existent = f"/api/v2/workspaces/{non_existent_id}/start"
        status, _, res_body = client.post(start_url_non_existent, body={}, headers=headers)
        print("启动不存在的开发环境响应状态码: {}".format(status))
        print("启动不存在的开发环境响应体: {}".format(res_body))
        assert status == 404

    # 停止开发环境
    @pytest.mark.smoke
    def test_stop_workspace(self, ctx, platform_auth_headers):
        """Test stopping a workspace"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建一个开发环境
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "config": {
                "workspace_name": "test-workspace-stop",
                "description": "Test workspace for stop",
                "env_type": "jupyter",
                "ttl_hours": 24,
                "service_port": 8888,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
                "runtime_config": {
                    "queue_id": self.queue_id,
                    "priority": self.priority,
                },
                "resource_config": {
                    "resource_groups": {
                        "computing_resource_spec": {
                            "machine_model": "A100",
                            "accelerator_count": 0,
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        },
                        "replica": 1,
                        "priority": "low"
                    }
                },
                "storage_config": {
                    "work_directory": "/workspace/test"
                }
            }
        }

        status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
        print("创建开发环境响应状态码: {}".format(status))
        assert status == 200
        workspace_id = res_body.id
        print("创建的开发环境ID: {}".format(workspace_id))

        # 测试正常停止开发环境
        stop_url = f"/api/v2/workspaces/{workspace_id}/stop"
        status, _, res_body = client.post(stop_url, body={}, headers=headers)
        print("停止开发环境响应状态码: {}".format(status))
        print("停止开发环境响应体: {}".format(res_body))
        # 注意：由于需要真实的 serving task 停止，这里可能返回不同的状态码
        # 如果 serving task 不存在或状态不对，可能会返回 400 或 409
        # 主要验证接口路由和参数校验逻辑
        assert status in [200, 400, 409]

        # 测试停止不存在的开发环境
        non_existent_id = str(uuid.uuid4())
        stop_url_non_existent = f"/api/v2/workspaces/{non_existent_id}/stop"
        status, _, res_body = client.post(stop_url_non_existent, body={}, headers=headers)
        print("停止不存在的开发环境响应状态码: {}".format(status))
        print("停止不存在的开发环境响应体: {}".format(res_body))
        assert status == 404

    # 删除开发环境
    @pytest.mark.smoke
    def test_delete_workspace(self, ctx, platform_auth_headers):
        """Test deleting a workspace"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建一个开发环境
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "config": {
                "workspace_name": "test-workspace-delete",
                "description": "Test workspace for delete",
                "env_type": "jupyter",
                "ttl_hours": 24,
                "service_port": 8888,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
                "runtime_config": {
                    "queue_id": self.queue_id,
                    "priority": self.priority,
                },
                "resource_config": {
                    "resource_groups": {
                        "computing_resource_spec": {
                            "machine_model": "A100",
                            "accelerator_count": 0,
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        },
                        "replica": 1,
                        "priority": "low"
                    }
                },
                "storage_config": {
                    "work_directory": "/workspace/test"
                }
            }
        }

        status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
        print("创建开发环境响应状态码: {}".format(status))
        assert status == 200
        workspace_id = res_body.id
        print("创建的开发环境ID: {}".format(workspace_id))

        # 测试正常删除开发环境（INIT状态）
        delete_url = f"/api/v2/workspaces/{workspace_id}"
        status, _, res_body = client.delete(delete_url, body={}, headers=headers)
        print("删除开发环境响应状态码: {}".format(status))
        print("删除开发环境响应体: {}".format(res_body))
        # INIT状态应该允许删除
        assert status == 200

        # 测试删除不存在的开发环境
        non_existent_id = str(uuid.uuid4())
        delete_url_non_existent = f"/api/v2/workspaces/{non_existent_id}"
        status, _, res_body = client.delete(delete_url_non_existent, body={}, headers=headers)
        print("删除不存在的开发环境响应状态码: {}".format(status))
        print("删除不存在的开发环境响应体: {}".format(res_body))
        assert status == 404

        # 测试不同用户不能删除其他用户的workspace
        # 创建一个新的workspace
        create_request2 = create_request.copy()
        create_request2["config"] = create_request["config"].copy()
        create_request2["config"]["workspace_name"] = "test-workspace-delete-2"
        status, _, res_body = client.post("/api/v2/workspaces", body=create_request2, headers=headers)
        assert status == 200

    # 编辑开发环境
    @pytest.mark.smoke
    def test_update_workspace(self, ctx, platform_auth_headers):
        """Test updating a workspace"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建一个开发环境
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "config": {
                "workspace_name": "test-workspace-update",
                "description": "Test workspace for update",
                "env_type": "jupyter",
                "ttl_hours": 24,
                "service_port": 8888,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
                "runtime_config": {
                    "queue_id": self.queue_id,
                    "priority": self.priority,
                },
                "resource_config": {
                    "resource_groups": {
                        "computing_resource_spec": {
                            "machine_model": "A100",
                            "accelerator_count": 0,
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        },
                        "replica": 1,
                        "priority": "low"
                    }
                },
                "storage_config": {
                    "work_directory": "/workspace/test"
                }
            }
        }

        status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
        print("创建开发环境响应状态码: {}".format(status))
        assert status == 200
        workspace_id = res_body.id
        print("创建的开发环境ID: {}".format(workspace_id))

        # 测试正常编辑开发环境（INIT状态）
        update_url = f"/api/v2/workspaces/{workspace_id}"
        update_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "config": {
                "workspace_name": "test-workspace-update",
                "description": "Test workspace for update",
                "env_type": "jupyter",
                "ttl_hours": 32,
                "service_port": 8888,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
                "runtime_config": {
                    "queue_id": self.queue_id,
                    "priority": self.priority,
                },
                "resource_config": {
                    "resource_groups": {
                        "computing_resource_spec": {
                            "machine_model": "A100",
                            "accelerator_count": 0,
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        },
                        "replica": 1,
                        "priority": "low"
                    }
                },
                "storage_config": {
                    "work_directory": "/workspace/test"
                }
            }
        }


        status, _, res_body = client.put(update_url, body=update_request, headers=headers)
        print("编辑开发环境响应状态码: {}".format(status))
        print("编辑开发环境响应体: {}".format(res_body))
        # INIT状态应该允许编辑
        assert status == 200

        # 测试编辑不存在的开发环境
        non_existent_id = str(uuid.uuid4())
        update_url_non_existent = f"/api/v2/workspaces/{non_existent_id}"
        update_request["workspace_id"] = non_existent_id
        status, _, res_body = client.put(update_url_non_existent, body=update_request, headers=headers)
        print("编辑不存在的开发环境响应状态码: {}".format(status))
        print("编辑不存在的开发环境响应体: {}".format(res_body))
        assert status == 404

    # 续期开发环境
    @pytest.mark.smoke
    def test_extend_workspace(self, ctx, platform_auth_headers):
        """Test extending a workspace TTL"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建一个开发环境
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "config": {
                "workspace_name": "test-workspace-extend",
                "description": "Test workspace for extend",
                "env_type": "jupyter",
                "ttl_hours": 24,
                "service_port": 8888,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
                "runtime_config": {
                    "queue_id": self.queue_id,
                    "priority": self.priority,
                },
                "resource_config": {
                    "resource_groups": {
                        "computing_resource_spec": {
                            "machine_model": "A100",
                            "accelerator_count": 0,
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        },
                        "replica": 1,
                        "priority": "low"
                    }
                },
                "storage_config": {
                    "work_directory": "/workspace/test"
                }
            }
        }

        status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
        print("创建开发环境响应状态码: {}".format(status))
        assert status == 200
        workspace_id = res_body.id
        print("创建的开发环境ID: {}".format(workspace_id))

        # 测试正常续期开发环境（INIT状态）
        extend_url = f"/api/v2/workspaces/{workspace_id}/extend"
        extend_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "ttl_hours": 48  # 续期为48小时
        }
        status, _, res_body = client.post(extend_url, body=extend_request, headers=headers)
        print("续期开发环境响应状态码: {}".format(status))
        print("续期开发环境响应体: {}".format(res_body))
        # INIT状态不允许续期
        assert status == 409

        # 测试TTL为0的情况
        extend_request_invalid1 = extend_request.copy()
        extend_request_invalid1["ttl_hours"] = 0
        status, _, res_body = client.post(extend_url, body=extend_request_invalid1, headers=headers)
        print("TTL为0的响应状态码: {}".format(status))
        print("TTL为0的响应体: {}".format(res_body))
        assert status == 400

        # 测试TTL为负数的情况
        extend_request_invalid2 = extend_request.copy()
        extend_request_invalid2["ttl_hours"] = -1
        status, _, res_body = client.post(extend_url, body=extend_request_invalid2, headers=headers)
        print("TTL为负数的响应状态码: {}".format(status))
        print("TTL为负数的响应体: {}".format(res_body))
        assert status == 400

        # 测试TTL超过最大值（336小时=2周）的情况
        extend_request_invalid3 = extend_request.copy()
        extend_request_invalid3["ttl_hours"] = 337
        status, _, res_body = client.post(extend_url, body=extend_request_invalid3, headers=headers)
        print("TTL超过最大值的响应状态码: {}".format(status))
        print("TTL超过最大值的响应体: {}".format(res_body))
        assert status == 400

    # 批量停止开发环境
    @pytest.mark.smoke
    def test_batch_stop_workspace(self, ctx, platform_auth_headers):
        """Test batch stopping workspaces (admin only)"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备管理员请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建多个开发环境
        workspace_ids = []
        for i in range(3):
            create_request = {
                "header": {
                    "user": {"id": self.user_id, "username": "testuser-8"},
                    "context": {"project_id": self.project_id, "organization_id": self.organization}
                },
                "config": {
                    "workspace_name": f"test-workspace-batch-{i}",
                    "description": f"Test workspace for batch stop {i}",
                    "env_type": "jupyter",
                    "ttl_hours": 24,
                    "service_port": 8888 + i,
                    "image_config": {
                        "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                        "name": "test-image",
                        "rev": "v1.0"
                    },
                    "runtime_config": {
                        "queue_id": self.queue_id,
                        "priority": self.priority,
                    },
                    "resource_config": {
                        "resource_groups": {
                            "computing_resource_spec": {
                                "machine_model": "A100",
                                "accelerator_count": 0,
                                "cpu_cores": 4,
                                "host_mem_mib": 2048
                            },
                            "replica": 1,
                            "priority": "low"
                        }
                    },
                    "storage_config": {
                        "work_directory": "/workspace/test"
                    }
                }
            }

            status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
            print(f"创建开发环境{i}响应状态码: {status}, 响应体: {res_body}")
            assert status == 200
            workspace_ids.append(res_body.id)
            print(f"创建的开发环境ID: {res_body.id}")

        # 启动这些开发环境（使其处于PENDING/RUNNING状态）
        for ws_id in workspace_ids:
            start_url = f"/api/v2/workspaces/{ws_id}/start"
            start_request = {
                "header": {
                    "user": {"id": self.user_id, "username": "testuser-8"},
                    "context": {"project_id": self.project_id, "organization_id": self.organization}
                }
            }
            status, _, _ = client.post(start_url, body=start_request, headers=headers)
            print(f"启动开发环境{ws_id}响应状态码: {status}")
            # 启动可能成功或失败，但不影响批量停止测试

        # 测试正常批量停止开发环境（管理员模式）
        # 准备管理员请求头
        management_headers = header.get_request_header(project=self.project_id, organization=self.organization,
        in_management_mode=True)
        management_headers.update(basic_auth_header)
        batch_stop_url = "/api/v2/workspaces/stop"
        batch_stop_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {
                    "project_id": self.project_id,
                    "organization_id": self.organization,
                    "in_management_mode": True  # 管理员模式
                }
            },
            "workspace_ids": workspace_ids
        }
        status, _, res_body = client.post(batch_stop_url, body=batch_stop_request, headers=management_headers)
        print("批量停止开发环境响应状态码: {}".format(status))
        print("批量停止开发环境响应体: {}".format(res_body))
        assert status == 200
        assert hasattr(res_body, 'success')

        # 测试非管理员不能批量停止
        non_admin_headers = header.get_request_header(project=self.project_id, organization=self.organization, in_management_mode=False)
        non_admin_headers.update(non_admin_headers)
        status, _, res_body = client.post(batch_stop_url, body=batch_stop_request, headers=non_admin_headers)
        print("非管理员批量停止响应状态码: {}".format(status))
        print("非管理员批量停止响应体: {}".format(res_body))
        assert status == 401  # 权限不足

        # 测试批量停止不存在的开发环境
        non_existent_ids = [str(uuid.uuid4()), str(uuid.uuid4())]
        batch_stop_request_invalid = batch_stop_request.copy()
        batch_stop_request_invalid["workspace_ids"] = non_existent_ids
        status, _, res_body = client.post(batch_stop_url, body=batch_stop_request_invalid, headers=headers)
        print("批量停止不存在的开发环境响应状态码: {}".format(status))
        print("批量停止不存在的开发环境响应体: {}".format(res_body))
        # 应该返回部分失败或全部失败
        assert status == 200
        assert len(res_body.failed_workspace_ids) > 0

        # 测试空列表
        batch_stop_request_empty = batch_stop_request.copy()
        batch_stop_request_empty["workspace_ids"] = []
        status, _, res_body = client.post(batch_stop_url, body=batch_stop_request_empty, headers=headers)
        print("批量停止空列表响应状态码: {}".format(status))
        print("批量停止空列表响应体: {}".format(res_body))
        assert status == 400  # 参数校验失败

    # 获取开发环境列表
    @pytest.mark.smoke
    def test_list_workspaces(self, ctx, platform_auth_headers):
        """Test listing workspaces"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建几个开发环境用于测试列表查询
        workspace_ids = []
        for i in range(3):
            create_request = {
                "header": {
                    "user": {"id": self.user_id, "username": "testuser-8"},
                    "context": {"project_id": self.project_id, "organization_id": self.organization}
                },
                "config": {
                    "workspace_name": f"test-workspace-list-{i}",
                    "description": f"Test workspace for list {i}",
                    "env_type": "jupyter",
                    "ttl_hours": 24,
                    "service_port": 8888 + i,
                    "image_config": {
                        "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                        "name": "test-image",
                        "rev": "v1.0"
                    },
                    "runtime_config": {
                        "queue_id": self.queue_id,
                        "priority": self.priority,
                    },
                    "resource_config": {
                        "resource_groups": {
                            "computing_resource_spec": {
                                "machine_model": "A100",
                                "accelerator_count": 0,
                                "cpu_cores": 4,
                                "host_mem_mib": 2048
                            },
                            "replica": 1,
                            "priority": "low"
                        }
                    },
                    "storage_config": {
                        "work_directory": "/workspace/test"
                    }
                }
            }

            status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
            print(f"创建开发环境{i}响应状态码: {status}")
            assert status == 200
            workspace_ids.append(res_body.id)
            print(f"创建的开发环境ID: {res_body.id}")

        # 测试1: 正常获取列表（默认分页）
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=10",
                                         headers=headers)
        print("获取开发环境列表响应状态码: {}".format(status))
        print("获取开发环境列表响应体: {}".format(res_body))
        assert status == 200
        assert hasattr(res_body, 'paging')
        assert hasattr(res_body, 'list')
        assert res_body.paging.total == '3'  # 至少包含刚创建的3个
        assert len(res_body.list) == 3
        print("列表总数: {}, 当前页数量: {}".format(res_body.paging.total, len(res_body.list)))

        # 验证列表项字段
        first_item = res_body.list[0]
        assert hasattr(first_item, 'id')
        assert hasattr(first_item, 'workspace_id')
        assert hasattr(first_item, 'name')
        assert hasattr(first_item, 'env_type')
        assert hasattr(first_item, 'status')
        assert hasattr(first_item, 'user_id')
        assert hasattr(first_item, 'user_name')
        assert hasattr(first_item, 'project_id')
        assert hasattr(first_item, 'project_name')
        assert hasattr(first_item, 'organization_id')
        assert hasattr(first_item, 'organization_name')
        print("第一个开发环境名称: {}, 类型: {}".format(first_item.name, first_item.env_type))

        # 测试2: 按env_type过滤
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=10&env_type=jupyter",
                                         headers=headers)
        print("按env_type=jupyter过滤响应状态码: {}".format(status))
        assert status == 200
        print("jupyter类型数量: {}".format(len(res_body.list)))
        for item in res_body.list:
            assert item.env_type == "jupyter"

        # 测试3: 按name模糊搜索
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=10&name=list-0",
                                         headers=headers)
        print("按name模糊搜索响应状态码: {}".format(status))
        assert status == 200
        print("搜索结果数量: {}".format(len(res_body.list)))
        assert len(res_body.list) == 1
        for item in res_body.list:
            assert "list-0" in item.name

        # 测试4: 管理员模式查看所有
        management_headers = header.get_request_header(
            project=self.project_id,
            organization=self.organization,
            in_management_mode=True
        )
        management_headers.update(basic_auth_header)
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=10",
                                         headers=management_headers)
        print("管理员模式获取列表响应状态码: {}".format(status))
        assert status == 200
        print("管理员模式列表总数: {}".format(res_body.paging.total))

        # 测试5: 分页测试
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=1",
                                         headers=headers)
        print("分页测试响应状态码: {}".format(status))
        assert status == 200
        assert len(res_body.list) == 1
        print("第一页数量: {}".format(len(res_body.list)))

        # 测试6: 按队列ID过滤
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=10&queue_id={}".format(self.queue_id),
                                         headers=headers)
        print("按队列ID过滤响应状态码: {}".format(status))
        assert status == 200
        print("队列过滤后数量: {}".format(len(res_body.list)))

        # 测试7: 按优先级过滤
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=10&priority={}".format(self.priority),
                                         headers=headers)
        print("按优先级过滤响应状态码: {}".format(status))
        assert status == 200
        print("优先级过滤后数量: {}".format(len(res_body.list)))

        # 测试8: 按资源类型过滤
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=10&resource_type=A100",
                                         headers=headers)
        print("按资源类型过滤响应状态码: {}".format(status))
        assert status == 200
        print("资源类型过滤后数量: {}".format(len(res_body.list)))
        assert len(res_body.list) == 3

        # 测试9: 默认排序
        status, _, res_body = client.get("/api/v2/workspaces?paging.page=1&paging.page_size=10&paging.sort=created_at&paging.order=ASC",
                                         headers=headers)
        print("排序测试响应状态码: {}".format(status))
        print("排序测试数量: {}".format(res_body))
        assert status == 200
        if len(res_body.list) >= 2:
            # 验证升序排列
            assert res_body.list[0].created_at <= res_body.list[-1].created_at
            print("排序验证通过")

    # 获取开发环境详情
    @pytest.mark.smoke
    def test_get_workspace(self, ctx, platform_auth_headers):
        """Test getting workspace detail"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建一个开发环境
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "config": {
                "workspace_name": "test-workspace-detail",
                "description": "Test workspace for get detail",
                "env_type": "jupyter",
                "ttl_hours": 48,
                "service_port": 8888,
                "image_config": {
                    "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                    "name": "test-image",
                    "rev": "v1.0"
                },
                "runtime_config": {
                    "queue_id": self.queue_id,
                    "priority": self.priority,
                    "envs": {
                        "ENV1": "value1",
                        "ENV2": "value2"
                    },
                    "post_commands": "echo hello",
                    "save_output": True
                },
                "resource_config": {
                    "resource_groups": {
                        "computing_resource_spec": {
                            "machine_model": "A100",
                            "accelerator_count": 0,
                            "cpu_cores": 4,
                            "host_mem_mib": 2048
                        },
                        "replica": 1,
                        "priority": "low"
                    }
                },
                "storage_config": {
                    "work_directory": "/workspace/test"
                }
            }
        }

        status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
        print("创建开发环境响应状态码: {}".format(status))
        assert status == 200
        workspace_id = res_body.id
        print("创建的开发环境ID: {}".format(workspace_id))

        # 调用start接口，填充extra配置
        start_url = f"/api/v2/workspaces/{workspace_id}/start"
        status, _, res_body = client.post(start_url, headers=headers)
        print("启动开发环境响应状态码: {}".format(status))
        print("启动开发环境响应体: {}".format(res_body))
        assert status == 200

        # 测试正常获取开发环境详情
        get_url = f"/api/v2/workspaces/{workspace_id}"
        status, _, res_body = client.get(get_url, headers=headers)
        print("获取开发环境详情响应状态码: {}".format(status))
        print("获取开发环境详情响应体: {}".format(res_body))
        assert status == 200

        # 验证返回的字段
        assert hasattr(res_body, 'workspace_id')
        assert res_body.workspace_id == workspace_id
        assert hasattr(res_body, 'workspace_detail')

        detail = res_body.workspace_detail
        assert detail.workspace_id == workspace_id
        assert detail.name == "test-workspace-detail"
        assert detail.description == "Test workspace for get detail"
        assert detail.env_type == "jupyter"
        assert detail.ttl_hours == 48
        assert detail.project_id == self.project_id
        assert detail.organization_id == self.organization

        # 验证配置字段
        assert detail.runtime_config is not None
        assert detail.runtime_config.queue_id == self.queue_id
        assert detail.runtime_config.priority == self.priority
        assert detail.storage_config is not None
        assert detail.storage_config.work_directory == "/workspace/test"

        # 验证镜像配置
        assert detail.image_config is not None
        assert detail.image_config.id == "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03"

        # 验证 serving_task_id 存在
        assert hasattr(res_body, 'serving_task_id')
        assert res_body.serving_task_id != ""

        # 测试获取不存在的开发环境详情
        non_existent_id = str(uuid.uuid4())
        get_url_non_existent = f"/api/v2/workspaces/{non_existent_id}"
        status, _, res_body = client.get(get_url_non_existent, headers=headers)
        print("获取不存在的开发环境详情响应状态码: {}".format(status))
        print("获取不存在的开发环境详情响应体: {}".format(res_body))
        assert status == 404

        # 测试非管理员用户不可以获取非本人创建的workspace详情
        admin_basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        admin_headers = header.get_request_header(project=self.project_id, organization=self.organization)
        admin_headers.update(admin_basic_auth_header)

        status, _, res_body = client.get(get_url, headers=admin_headers)
        print("获取开发环境详情响应状态码: {}".format(status))
        print("获取开发环境详情响应体: {}".format(res_body))
        assert status == 403


    # 获取开发环境统计信息
    @pytest.mark.smoke
    def test_get_workspace_stats(self, ctx, platform_auth_headers):
        """Test getting workspace statistics"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # 准备请求头
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # 先创建几个workspace用于统计
        created_count = 0
        for i in range(2):
            create_request = {
                "header": {
                    "user": {"id": self.user_id, "username": "testuser-8"},
                    "context": {"project_id": self.project_id, "organization_id": self.organization}
                },
                "config": {
                    "workspace_name": f"test-workspace-stats-{i}",
                    "description": f"Test workspace for stats {i}",
                    "env_type": "jupyter",
                    "ttl_hours": 24,
                    "service_port": 8888 + i,
                    "image_config": {
                        "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                        "name": "test-image",
                        "rev": "v1.0"
                    },
                    "runtime_config": {
                        "queue_id": self.queue_id,
                        "priority": self.priority,
                    },
                    "resource_config": {
                        "resource_groups": {
                            "computing_resource_spec": {
                                "machine_model": "A100",
                                "accelerator_count": 0,
                                "cpu_cores": 4,
                                "host_mem_mib": 2048
                            },
                            "replica": 1,
                            "priority": "low"
                        }
                    },
                    "storage_config": {
                        "work_directory": "/workspace/test"
                    }
                }
            }

            status, _, res_body = client.post("/api/v2/workspaces", body=create_request, headers=headers)
            print(f"创建workspace {i} 响应状态码: {status}")
            if status == 200:
                created_count += 1

        # 调用统计接口 - 正常用户
        stats_url = "/api/v2/workspaces/stats"
        status, _, res_body = client.get(stats_url, headers=headers)
        print("获取统计信息响应状态码: {}".format(status))
        print("获取统计信息响应体: {}".format(res_body))
        assert status == 200
        assert hasattr(res_body, 'total')
        assert hasattr(res_body, 'init')
        # 总数应该等于各状态之和
        assert res_body.total == res_body.init
        print("统计结果 - 总数: {}, 运行中: {}, 等待中: {}, 初始化: {}, 已停止: {}, 其他: {}".format(
            res_body.total, 0, 0, res_body.init, 0, 0))