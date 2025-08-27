import pytest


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

        # 创建数据集
        status, _, res_body = client.post("/api/v2/datasets", 
                                        body=create_dataset_request, 
                                        headers=platform_auth_headers["admin"])
        
        # 验证创建成功
        assert status == 200
        print(f"创建数据集成功: {res_body}")