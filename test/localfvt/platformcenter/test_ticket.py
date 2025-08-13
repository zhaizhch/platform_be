import pytest
from test.localfvt.utils import header


class TestTicketManagerSimple:
    """简化的工单管理测试用例 - 展示如何利用现有框架"""

    @pytest.mark.smoke
    def test_ticket_basic_operations(self, ctx, platform_auth_headers):
        """基础工单操作测试 - 使用现有的ctx fixture"""
        # 使用现有的ctx fixture获取服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")

        # 创建数据导入工单
        data_import_ticket = {
            "title": "Test Data Import Ticket",
            "description": "This is a test data import ticket",
            "type": "DATA_IMPORT",
            "comment": "测试数据导入工单",
            "data_import_info": {
                "dataset_id": "550e8400-e29b-41d4-a716-446655440000",
                "version_id": "v1.0-1953654644618346496",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/path",
                "size": 1024000
            }
        }

        # 创建数据导入工单
        status, _, res_body = client.post("/api/v2/tickets", body=data_import_ticket, headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"创建数据导入工单成功: {res_body}")

        ticket_id = res_body.id
        assert ticket_id is not None

    @pytest.mark.smoke
    def test_ticket_model_import(self, ctx, platform_auth_headers):
        """模型导入工单测试"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")

        # 创建模型导入工单
        model_import_ticket = {
            "title": "Test Model Import Ticket",
            "description": "This is a test model import ticket",
            "type": "MODEL_IMPORT",
            "comment": "测试模型导入工单",
            "model_import_info": {
                "model_id": "550e8400-e29b-41d4-a716-446655440001",
                "version_id": "v1.0-1953654644618346496",
                "path": "/test/model/path",
                "size": 2048000
            }
        }

        # 创建模型导入工单
        status, _, res_body = client.post("/api/v2/tickets", body=model_import_ticket, headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"创建模型导入工单成功: {res_body}")
        
        ticket_id = res_body.id
        assert ticket_id is not None
