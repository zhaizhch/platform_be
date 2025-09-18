import pytest
import json

ORG_ID = "0198cc42-c677-7928-a767-5b6839c261fc"
PROJECT_ID = "1198cc42-c677-7928-a767-5b6839c261fc"

class TestDatasetManager:
    """数据集管理测试用例"""

    @pytest.mark.smoke
    def test_dataset_basic_operations(self, ctx, platform_auth_headers):
        """基础数据集操作测试"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 创建数据集请求
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {
                    "environment": "test",
                    "project": "dataset_test"
                }
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000
            }
        }

         # 准备请求头
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 禁止打印敏感信息
        print_headers = {**headers, "Authorization": "Basic *********"}

        # 打印格式化请求头
        print("\nRequest Headers:")
        print(json.dumps(print_headers, indent=4, ensure_ascii=False, sort_keys=True))

        # 创建数据集
        status, _, res_body = client.post("/api/v2/datasets", 
                                        body=create_dataset_request, 
                                        headers=headers)
        
        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建数据集成功: {res_body}")

        # 尝试创建同名数据集，应该失败
        status2, _, res_body2 = client.post("/api/v2/datasets",
                                          body=create_dataset_request,
                                          headers=headers)

        # 验证第二个数据集创建失败（应该返回409冲突错误）
        assert status2 == 409
        assert "already exists" in str(res_body2).lower()
        print(f"创建重复数据集失败（预期）: {res_body2}")