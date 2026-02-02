from operator import contains
import time
import pytest
import uuid
from test.localfvt.utils import header
from test.localfvt.utils.service_utils import wait_for_services


class TestTicketManagerCreate:
    """工单创建功能测试用例"""

    @pytest.mark.smoke
    def test_create_data_import_ticket_without_ticket_id(
        self, ctx, platform_auth_headers
    ):
        """创建数据导入工单 - 不指定参考工单ID"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 创建数据导入工单，不指定ticket_id
        data_import_ticket = {
            "title": "Data Import Without Ref Ticket",
            "description": "Test data import ticket creation without reference ticket ID",
            "type": "DATA_IMPORT",
            "comment": "数据导入工单测试 - 无参考工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/without_ref",
                "size": 1024000,
            },
        }

        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        headers.update(basic_auth_header)

        status, _, res_body = client.post(
            "/api/v2/tickets", body=data_import_ticket, headers=headers
        )
        assert status == 200
        assert res_body.id is not None
        print(f"创建数据导入工单成功（无参考工单） - ID: {res_body.id}")

    @pytest.mark.smoke
    def test_create_data_import_ticket_with_ticket_id(self, ctx, platform_auth_headers):
        """创建数据导入工单 - 指定参考工单ID和restart标记"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 首先创建一个基础工单作为参考
        base_ticket = {
            "title": "Base Data Import Ticket",
            "description": "Base ticket for reference",
            "type": "DATA_IMPORT",
            "comment": "基础数据导入工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/base",
                "size": 512000,
            },
        }

        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        headers.update(basic_auth_header)

        status, _, base_res = client.post(
            "/api/v2/tickets", body=base_ticket, headers=headers
        )
        assert status == 200
        base_ticket_id = base_res.id
        print(f"创建基础工单成功 - ID: {base_ticket_id}")

        # 获取基础工单详情
        status, _, ticket_detail = client.get(
            f"/api/v2/tickets/{base_ticket_id}", headers=headers
        )
        assert status == 200
        assert ticket_detail.id == base_ticket_id
        print(f"ticket_detail: {ticket_detail}")
        assert ticket_detail.data_import_info.allowed_extensions[0] == "json"

        # 创建引用基础工单的新工单，并设置restart为true
        ref_ticket = {
            "title": "Data Import With Ref Ticket and Restart",
            "description": "Test data import ticket creation with reference ticket ID and restart flag",
            "type": "DATA_IMPORT",
            "comment": "数据导入工单测试 - 有参考工单和restart标记",
            "ticket_id": base_ticket_id,  # 指定参考工单ID
            "restart": True,  # 设置restart标记为true
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/with_ref",
                "size": 2048000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=ref_ticket, headers=headers
        )
        assert status == 409, f"Expected status 409, got {status}: {res_body}"

        # 获取工单详情，验证返回的字段
        status, _, ticket_detail = client.get(
            f"/api/v2/tickets/{base_ticket_id}", headers=headers
        )
        assert status == 200
        print(f"获取工单详情成功 - Status: {status}")

        # 验证响应包含所有必需字段
        assert ticket_detail.id == base_ticket_id, "Ticket ID mismatch"
        assert ticket_detail.project_id, "project_id should not be empty"
        assert ticket_detail.project_name, "project_name should not be empty"
        assert ticket_detail.organization_id, "organization_id should not be empty"
        assert ticket_detail.organization_name, "organization_name should not be empty"

        print(f"工单详情验证成功:")
        print(f"  - project_id: {ticket_detail.project_id}")
        print(f"  - project_name: {ticket_detail.project_name}")
        print(f"  - organization_id: {ticket_detail.organization_id}")
        print(f"  - organization_name: {ticket_detail.organization_name}")

    @pytest.mark.smoke
    def test_create_model_import_ticket_without_ticket_id(
        self, ctx, platform_auth_headers
    ):
        """创建模型导入工单 - 不指定参考工单ID"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 创建模型导入工单，不指定ticket_id
        model_import_ticket = {
            "title": "Model Import Without Ref Ticket",
            "description": "Test model import ticket creation without reference ticket ID",
            "type": "MODEL_IMPORT",
            "comment": "模型导入工单测试 - 无参考工单",
            "model_import_info": {
                "model_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "path": "/test/model/import/without_ref",
                "size": 5120000,
            },
        }

        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        headers.update(basic_auth_header)

        status, _, res_body = client.post(
            "/api/v2/tickets", body=model_import_ticket, headers=headers
        )
        assert status == 200
        assert res_body.id is not None
        print(f"创建模型导入工单成功（无参考工单） - ID: {res_body.id}")

    @pytest.mark.smoke
    def test_create_duplicate_non_final_data_import_ticket(
        self, ctx, platform_auth_headers
    ):
        """测试重复创建非终态版本的数据导入工单 - 应该失败"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 使用固定的dataset_id和version_id来测试重复创建
        dataset_id = str(uuid.uuid4())
        version_id = str(uuid.uuid4())

        # 第一次创建工单
        first_ticket = {
            "title": "First Data Import Ticket",
            "description": "First ticket with specific dataset and version",
            "type": "DATA_IMPORT",
            "comment": "第一个数据导入工单",
            "data_import_info": {
                "dataset_id": dataset_id,
                "version_id": version_id,
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/duplicate/first",
                "size": 1024000,
            },
        }

        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        headers.update(basic_auth_header)

        status, _, first_res = client.post(
            "/api/v2/tickets", body=first_ticket, headers=headers
        )
        assert status == 200
        first_ticket_id = first_res.id
        print(f"第一个工单创建成功 - ID: {first_ticket_id}")

        # 尝试创建相同dataset_id和version_id的第二个工单（应该失败）
        duplicate_ticket = {
            "title": "Duplicate Data Import Ticket",
            "description": "Attempt to create duplicate ticket with same dataset and version",
            "type": "DATA_IMPORT",
            "comment": "尝试重复创建工单",
            "data_import_info": {
                "dataset_id": dataset_id,  # 相同的dataset_id
                "version_id": version_id,  # 相同的version_id
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/duplicate/second",
                "size": 2048000,
            },
        }

        status, _, duplicate_res = client.post(
            "/api/v2/tickets", body=duplicate_ticket, headers=headers
        )
        # 应该返回错误状态码，表示不能重复创建非终态版本的工单
        assert status == 409
        print(f"重复创建工单正确被拒绝 - Status: {status}, Response: {duplicate_res}")

    @pytest.mark.smoke
    def test_fix_bug1(self, ctx, platform_auth_headers):
        """创建数据导入工单 - 不指定参考工单ID"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        iam = ctx.grpc_server("QuotaManagerServer")
        iam.start()

        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        headers.update(basic_auth_header)

        # 创建数据集
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {"environment": "test", "project": "dataset_test"},
            },
            "version": {
                "name": "v1.0_bugfix",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        print(f"创建数据集成功: {res_body}")
        datasetID = res_body.id
        versionID = res_body.version_id

        # 创建数据导入工单，不指定ticket_id
        data_import_ticket = {
            "title": "Data Import Without Ref Ticket",
            "description": "Test data import ticket creation without reference ticket ID",
            "type": "DATA_IMPORT",
            "comment": "数据导入工单测试 - 无参考工单",
            "data_import_info": {
                "dataset_id": datasetID,
                "version_id": versionID,
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/without_ref",
                "size": 1024000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=data_import_ticket, headers=headers
        )
        assert status == 200
        assert res_body.id is not None
        print(f"创建数据导入工单成功（无参考工单） - ID: {res_body.id}")
        ticket_id = res_body.id

        # 创建一个管理员用户
        create_user_body = {
            "user_name": "testuser-11",
            "display_name": "TestUser11",
            "password": "VGVzdDExIQ==",
            "email": "testuser-11@test.com",
            "role_ids": [1],  # 管理员角色ID
            "phone": "",
        }
        header_admin = platform_auth_headers["admin"]
        header_admin["In-Management-Mode"] = True
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        print(f"创建用户响应: {res_body}")
        assert status == 200
        user_id_11 = res_body.user_id
        print(f"创建用户成功，用户ID：{user_id_11}")

        header_new_admin = header.get_basic_auth_header("testuser-11", "Test11!")
        header_new_admin["In-Management-Mode"] = "true"
        # 查看平台所有用户
        status, _, users_list = client.get(
            "/api/v2/iam/users", headers=header_new_admin
        )
        print(f"获取用户列表成功1: {users_list}")
        assert status == 200



        # 查看工单详情
        status, _, ticket_detail = client.get(
            f"/api/v2/tickets/{ticket_id}", headers=header_new_admin
        )
        print(f"获取工单详情成功: {ticket_detail}")
        assert status == 200
        assert ticket_detail.data_import_info.dataset_name == "TestDataset"
        assert ticket_detail.data_import_info.version_name == "v1.0_bugfix"



class TestTicketManagerList:
    """工单管理列表功能测试用例,普通用户视角"""

    @pytest.mark.smoke
    def test_list_tickets(self, ctx, platform_auth_headers):
        """测试列出所有工单"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 先创建一些测试工单
        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        # 创建数据导入工单
        data_import_ticket = {
            "title": "Test Data Import Ticket for List",
            "description": "Test data import ticket for list functionality",
            "type": "DATA_IMPORT",
            "comment": "用于列表测试的数据导入工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/list_test",
                "size": 1024000,
            },
        }

        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(project=project_id, organization=org_id)
        headers.update(basic_auth_header)

        # 创建第一个工单
        status1, _, res_body1 = client.post(
            "/api/v2/tickets", body=data_import_ticket, headers=headers
        )
        assert status1 == 200
        assert res_body1.id is not None

        # 创建模型导入工单
        model_import_ticket = {
            "title": "Test Model Import Ticket for List",
            "description": "Test model import ticket for list functionality",
            "type": "MODEL_IMPORT",
            "comment": "用于列表测试的模型导入工单",
            "model_import_info": {
                "model_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "path": "/test/model/import/list_test",
            },
        }

        # 创建第二个工单
        status2, _, res_body2 = client.post(
            "/api/v2/tickets", body=model_import_ticket, headers=headers
        )
        assert status2 == 200
        assert res_body2.id is not None

        # 查询所有工单
        status, _, res_body = client.get("/api/v2/tickets", headers=headers)
        print(f"查询所有工单 - Status: {status}, Response: {res_body}")
        assert status == 200
        assert res_body.paging is not None
        assert res_body.tickets is not None
        # 验证我们刚刚创建的两个工单
        assert len(res_body.tickets) == 2
        print(f"查询到 {len(res_body.tickets)} 个工单")

        # 验证工单列表中有项目状态和组织状态字段
        for ticket in res_body.tickets:
            assert ticket.project_status is not None
            assert ticket.project_status != ""
            assert ticket.organization_status is not None
            assert ticket.organization_status != ""

        # Verify each ticket has project-related fields
        for ticket in res_body.tickets:
            assert ticket.project_id, f"Ticket {ticket.id} should have project_id"
            assert ticket.project_name, f"Ticket {ticket.id} should have project_name"
            assert (
                ticket.organization_id
            ), f"Ticket {ticket.id} should have organization_id"
            assert (
                ticket.organization_name
            ), f"Ticket {ticket.id} should have organization_name"

            # Verify extra info based on ticket type
            if ticket.type == 1:  # DATA_IMPORT type
                assert ticket.HasField(
                    "data_import_info"
                ), f"DATA_IMPORT ticket {ticket.id} should have data_import_info"
                assert (
                    ticket.data_import_info.dataset_id
                ), f"DATA_IMPORT ticket {ticket.id} should have dataset_id"
                assert (
                    ticket.data_import_info.version_id
                ), f"DATA_IMPORT ticket {ticket.id} should have version_id"
                print(
                    f"Ticket {ticket.id}: dataset_id={ticket.data_import_info.dataset_id}, version_id={ticket.data_import_info.version_id}"
                )
            elif ticket.type == 2:  # MODEL_IMPORT type
                assert ticket.HasField(
                    "model_import_info"
                ), f"MODEL_IMPORT ticket {ticket.id} should have model_import_info"
                assert (
                    ticket.model_import_info.model_id
                ), f"MODEL_IMPORT ticket {ticket.id} should have model_id"
                assert (
                    ticket.model_import_info.version_id
                ), f"MODEL_IMPORT ticket {ticket.id} should have version_id"
                print(
                    f"Ticket {ticket.id}: model_id={ticket.model_import_info.model_id}, version_id={ticket.model_import_info.version_id}"
                )

        """测试按类型过滤工单"""

        # 查询数据导入类型的工单
        status, _, res_body = client.get(
            "/api/v2/tickets?type=DATA_IMPORT", headers=headers
        )
        assert status == 200
        assert res_body.tickets is not None
        # 验证返回的工单都是DATA_IMPORT类型
        for ticket in res_body.tickets:
            assert ticket.type == "DATA_IMPORT"
        print(f"查询到 {len(res_body.tickets)} 个数据导入类型工单")

        # 查询模型导入类型的工单
        status, _, res_body = client.get(
            "/api/v2/tickets?type=MODEL_IMPORT", headers=headers
        )
        assert status == 200
        assert res_body.tickets is not None
        # 验证返回的工单都是MODEL_IMPORT类型
        for ticket in res_body.tickets:
            assert ticket.type == "MODEL_IMPORT"
        print(f"查询到 {len(res_body.tickets)} 个模型导入类型工单")

        # 查询待处理状态的工单
        status, _, res_body = client.get(
            "/api/v2/tickets?status=TO_BE_PROCESSED", headers=headers
        )
        assert status == 200
        assert res_body.tickets is not None
        # 验证返回的工单都是TO_BE_PROCESSED状态
        for ticket in res_body.tickets:
            assert ticket.status == "TO_BE_PROCESSED"
        print(f"查询到 {len(res_body.tickets)} 个待处理工单")

        # title模糊查询工单
        status, _, res_body = client.get("/api/v2/tickets?title=Model", headers=headers)
        assert status == 200
        assert res_body.tickets is not None
        # 验证返回的工单都是TO_BE_PROCESSED状态
        for ticket in res_body.tickets:
            assert ticket.status == "TO_BE_PROCESSED"
        print(f"查询到 {len(res_body.tickets)} 个待处理工单")

    @pytest.mark.smoke
    def test_list_tickets_pagination(self, ctx, platform_auth_headers):
        """测试工单分页功能"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 先创建测试数据
        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        # 创建多个工单用于分页测试
        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(project=project_id, organization=org_id)
        headers.update(basic_auth_header)

        ticket_ids = []
        for i in range(5):
            ticket_data = {
                "title": f"Test Ticket for Pagination {i+1}",
                "description": f"Test ticket {i+1} for pagination functionality",
                "type": "DATA_IMPORT",
                "comment": f"用于分页测试的工单 {i+1}",
                "data_import_info": {
                    "dataset_id": str(uuid.uuid4()),
                    "version_id": str(uuid.uuid4()),
                    "category": "LLM_FT",
                    "format": "ALPACA_FT",
                    "path": f"/test/data/import/pagination_test_{i+1}",
                    "size": 1024000 * (i + 1),
                },
            }

            status, _, res_body = client.post(
                "/api/v2/tickets", body=ticket_data, headers=headers
            )
            assert status == 200
            assert res_body.id is not None
            ticket_ids.append(res_body.id)
            print(f"创建工单成功 - ID: {res_body.id}")

        # 查询第一页，每页2个工单
        status, _, res_body = client.get(
            "/api/v2/tickets?paging.page=1&paging.page_size=2", headers=headers
        )
        assert status == 200
        assert res_body.tickets is not None
        assert len(res_body.tickets) <= 2
        assert res_body.paging is not None
        assert res_body.paging.page == 1
        assert res_body.paging.page_size == 2
        print(f"第一页查询到 {len(res_body.tickets)} 个工单")

        # 查询第二页
        status, _, res_body = client.get(
            "/api/v2/tickets?paging.page=2&paging.page_size=2", headers=headers
        )
        assert status == 200
        assert res_body.tickets is not None
        assert len(res_body.tickets) <= 2
        assert res_body.paging is not None
        assert res_body.paging.page == 2
        assert res_body.paging.page_size == 2
        print(f"第二页查询到 {len(res_body.tickets)} 个工单")

    @pytest.mark.smoke
    def test_list_tickets_by_project(self, ctx, platform_auth_headers):
        """测试按组织过滤工单"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 创建测试数据
        pro_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"  # 使用固定的项目ID

        # 创建属于指定组织的工单
        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project=pro_id, organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        )
        headers.update(basic_auth_header)

        ticket_data = {
            "title": "Test Ticket for Project Filter",
            "description": "Test ticket belonging to specific organization",
            "type": "DATA_IMPORT",
            "comment": "用于组织过滤测试的工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/org_test",
                "size": 1024000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=ticket_data, headers=headers
        )
        assert status == 200
        assert res_body.id is not None

        # 按特定项目ID查询工单
        status, _, res_body = client.get("/api/v2/tickets", headers=headers)
        assert status == 200
        assert res_body.tickets is not None
        # 验证返回的工单都属于指定项目
        for ticket in res_body.tickets:
            assert ticket.project_id == "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        print(f"查询到 {len(res_body.tickets)} 个属于指定组织的工单")

    @pytest.mark.smoke
    def test_list_tickets_combined_filters(self, ctx, platform_auth_headers):
        """测试组合条件过滤工单"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 先创建测试数据
        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        # 创建数据导入类型且为待处理状态的工单
        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(project=project_id, organization=org_id)
        headers.update(basic_auth_header)

        ticket_data = {
            "title": "Combined Filter Test Ticket",
            "description": "Test ticket for combined filters: DATA_IMPORT + TO_BE_PROCESSED",
            "type": "DATA_IMPORT",
            "comment": "用于组合条件过滤测试的工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/combined_filter_test",
                "size": 1024000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=ticket_data, headers=headers
        )
        assert status == 200
        assert res_body.id is not None

        # 组合条件：数据导入类型 + 待处理状态
        status, _, res_body = client.get(
            "/api/v2/tickets?type=DATA_IMPORT&status=TO_BE_PROCESSED", headers=headers
        )
        assert status == 200
        assert res_body.tickets is not None
        # 验证返回的工单都是数据导入类型且为待处理状态
        for ticket in res_body.tickets:
            assert ticket.type == "DATA_IMPORT"
            assert ticket.status == "TO_BE_PROCESSED"
        print(f"查询到 {len(res_body.tickets)} 个数据导入类型且待处理的工单")

    @pytest.mark.smoke
    def test_fix_bug(self, ctx, platform_auth_headers):
        """创建数据导入工单 - 指定参考工单ID和restart标记"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 首先创建一个基础工单作为参考
        base_ticket = {
            "title": "data_import_base_ticket",
            "description": "Base ticket for reference",
            "type": "DATA_IMPORT",
            "comment": "基础数据导入工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/base",
                "size": 512000,
            },
        }

        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        headers.update(basic_auth_header)

        status, _, base_res = client.post(
            "/api/v2/tickets", body=base_ticket, headers=headers
        )
        assert status == 200
        base_ticket_id = base_res.id
        print(f"创建基础工单成功 - ID: {base_ticket_id}")

        # 根据title查询工单
        status, _, list_res = client.get(
            f"/api/v2/tickets?title={base_ticket['title']}", headers=headers
        )
        assert status == 200
        print("list_res:", list_res)
        assert list_res.tickets[0].id == base_ticket_id
        print(f"根据标题查询工单成功，找到工单ID: {list_res.tickets[0].id}")

        # 根据ID查询工单
        status, _, get_res = client.get(
            f"/api/v2/tickets?title={base_ticket_id}", headers=headers
        )
        assert status == 200
        assert get_res.tickets[0].id == base_ticket_id
        print("根据ID查询工单成功，找到工单ID:", get_res.tickets[0].id)


class TestTicketManagerGetByID:
    """工单查询详情功能测试用例"""

    @pytest.mark.smoke
    def test_get_ticket_by_id(self, ctx, platform_auth_headers):
        """工单详情查询功能测试"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")
        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
        }

        # 禁止打印敏感信息
        print_headers = {**headers, "Authorization": "Basic *********"}

        # 1. 创建测试工单
        test_ticket = {
            "title": "Test Ticket for GetByID",
            "description": "Test ticket for detail retrieval functionality",
            "type": "DATA_IMPORT",
            "comment": "用于详情查询测试的工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/get_by_id_test",
                "size": 1024000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=test_ticket, headers=headers
        )
        assert status == 200
        ticket_id = res_body.id
        print(f"创建测试工单成功 - ID: {ticket_id}")

        # 2. 测试正常获取工单详情
        status, _, res_body = client.get(
            f"/api/v2/tickets/{ticket_id}", headers=headers
        )
        assert status == 200
        assert res_body.id == ticket_id
        assert res_body.title == "Test Ticket for GetByID"
        assert res_body.type == "DATA_IMPORT"
        assert res_body.status == "TO_BE_PROCESSED"
        assert res_body.data_import_info is not None
        assert  contains(res_body.data_import_info.path, "hostpath")
        assert res_body.activity_logs is not None
        print(
            f"成功获取工单详情: {res_body.title}, 活动日志数: {len(res_body.activity_logs)}"
        )

        # 3. 测试获取不存在的工单ID（应该返回404）
        fake_ticket_id = str(uuid.uuid4())
        status, _, res_body = client.get(
            f"/api/v2/tickets/{fake_ticket_id}", headers=headers
        )
        assert status == 404
        print(f"获取不存在工单正确返回404错误: {status}")

        # 4. 测试无效的工单ID格式（应该返回400）
        invalid_ticket_id = "invalid-uuid-format"
        status, _, res_body = client.get(
            f"/api/v2/tickets/{invalid_ticket_id}", headers=headers
        )
        assert status == 400
        print(f"无效工单ID格式正确返回400错误: {status}")

        print("\n✅ 工单详情查询测试全部通过！")


class TestTicketManagerUpdate:
    """工单更新功能测试用例"""

    @pytest.mark.smoke
    def test_update_ticket(self, ctx, platform_auth_headers):
        """工单更新功能综合测试"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")
        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
        }

        # 1. 创建测试工单
        test_ticket = {
            "title": "Update Test Ticket",
            "description": "Test ticket for update functionality",
            "type": "DATA_IMPORT",
            "comment": "用于更新测试的工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/update_test",
                "size": 1024000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=test_ticket, headers=headers
        )
        assert status == 200
        ticket_id = res_body.id
        print(f"创建测试工单成功 - ID: {ticket_id}")

        # 更新不存在的工单
        fake_id = str(uuid.uuid4())
        status, _, _ = client.put(
            f"/api/v2/tickets/{fake_id}",
            body={"action": "ACCEPT", "comment": "测试"},
            headers=headers,
        )
        assert status == 404
        print("更新不存在工单正确返回404错误")

        # 无效动作

        status, _, _ = client.put(
            f"/api/v2/tickets/{ticket_id}",
            body={"action": "INVALID_ACTION"},
            headers=headers,
        )
        assert status == 400
        print("无效动作正确返回400错误")

    @pytest.mark.smoke
    def test_update_ticket_user_mode(self, ctx, platform_auth_headers):
        """普通用户模式下工单更新功能测试"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager)

        client = platformcenter.client(endpoint="restful")
        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        # 普通用户头信息
        user_headers = platform_auth_headers["testuser-7"]
        headers = {
            **user_headers,
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
        }

        # 管理员用户头信息，启用管理模式
        admin_headers = platform_auth_headers["admin"]
        admin_headers["In-Management-Mode"] = True
        admin_request_headers = {
            **admin_headers,
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
        }

        # 4. 创建一个新的工单用于验收测试
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetManualUpload",
                "source_name": "test_source_manual",
                "description": "This is a test dataset for MANUAL_UPLOAD",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {"environment": "test", "project": "manual_upload_test"},
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version with MANUAL_UPLOAD",
                "import_method": "MANUAL_UPLOAD",
                "size": 2048000,
                "comment": "Manual upload test comment",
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
        ticket_id = res_body.ticket_id
        print(f"创建 MANUAL_UPLOAD 数据集成功: {res_body}")

        # 2. 用户撤销操作 (CANCEL)
        cancel_body = {"action": "CANCEL", "comment": "用户撤销工单"}
        status, _, cancel_res = client.put(
            f"/api/v2/tickets/{ticket_id}", body=cancel_body, headers=headers
        )
        assert status == 200
        print(f"用户撤销操作成功: {cancel_res}")

        # 3. 验证工单状态已更新为CANCELED
        status, _, ticket_res = client.get(
            f"/api/v2/tickets/{ticket_id}", headers=headers
        )
        assert status == 200
        assert ticket_res.status == "CANCELED"
        print(f"工单状态已更新为CANCELED: {ticket_res.status}")

        # 4. 创建一个新的工单用于验收测试
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetManualUpload1",
                "source_name": "test_source_manual",
                "description": "This is a test dataset for MANUAL_UPLOAD",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {"environment": "test", "project": "manual_upload_test"},
            },
            "version": {
                "name": "v2.0",
                "description": "Initial version with MANUAL_UPLOAD",
                "import_method": "MANUAL_UPLOAD",
                "size": 2048000,
                "comment": "Manual upload test comment",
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
        acceptance_ticket_id = res_body.ticket_id
        print(f"创建 MANUAL_UPLOAD 数据集成功: {res_body}")

        # 5. 管理员接单并完成，使工单进入TO_BE_ACCEPTED状态
        # 管理员接单
        accept_body = {"action": "ACCEPT", "comment": "管理员接单"}
        status, _, accept_res = client.put(
            f"/api/v2/tickets/{acceptance_ticket_id}",
            body=accept_body,
            headers=admin_request_headers,
        )
        assert status == 200

        # 管理员完成
        complete_body = {"action": "COMPLETE", "comment": "管理员完成处理"}
        status, _, complete_res = client.put(
            f"/api/v2/tickets/{acceptance_ticket_id}",
            body=complete_body,
            headers=admin_request_headers,
        )
        assert status == 200

    @pytest.mark.smoke
    def test_acceptance_pass_with_testdata(self, ctx, platform_auth_headers):
        """测试基于测试数据的工单验收通过操作"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")
        project_id = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        org_id = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"

        # 使用testuser-9的headers (creator_id=9)
        user_auth_headers = {
            **platform_auth_headers["testuser-3"],
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
        }

        # 测试数据1: 工单ID 6a4addf5-a672-4164-9f2f-ff7e532732ef (v3.0.0)
        ticket_id_1 = "6a4addf5-a672-4164-9f2f-ff7e532732ef"

        # 测试数据2: 工单ID 3dda2717-4ca1-4ac5-89aa-ff14900ece69 (v3.1.0)
        ticket_id_2 = "3dda2717-4ca1-4ac5-89aa-ff14900ece69"

        # 1. 获取第一个工单详情，确认状态为TO_BE_ACCEPTED
        status, _, ticket1_detail = client.get(
            f"/api/v2/tickets/{ticket_id_1}", headers=user_auth_headers
        )
        assert status == 200
        assert ticket1_detail.status == "TO_BE_ACCEPTED"
        assert ticket1_detail.type == "DATA_IMPORT"

        # 验证data_import_info包含必要字段
        assert ticket1_detail.data_import_info is not None
        assert ticket1_detail.data_import_info.dataset_name is not None
        assert ticket1_detail.data_import_info.dataset_name != ""
        assert ticket1_detail.data_import_info.version_name is not None
        assert ticket1_detail.data_import_info.version_name != ""
        assert ticket1_detail.data_import_info.recommend_command is not None
        assert ticket1_detail.data_import_info.recommend_command != ""
        assert ticket1_detail.data_import_info.allowed_extensions is not None
        assert len(ticket1_detail.data_import_info.allowed_extensions) > 0

        # 验证项目状态和组织状态字段
        assert ticket1_detail.project_status is not None
        assert ticket1_detail.project_status != ""
        assert ticket1_detail.organization_status is not None
        assert ticket1_detail.organization_status != ""

        print(
            f"工单1详情 - ID: {ticket_id_1}, 状态: {ticket1_detail.status}, 标题: {ticket1_detail.title}"
        )
        print(f"  数据集名称: {ticket1_detail.data_import_info.dataset_name}")
        print(f"  版本名称: {ticket1_detail.data_import_info.version_name}")
        print(f"  推荐命令: {ticket1_detail.data_import_info.recommend_command}")
        print(
            f"  允许的文件扩展名: {ticket1_detail.data_import_info.allowed_extensions}"
        )

        # 2. 执行验收通过操作 (ACCEPTANCE_PASS)
        acceptance_pass_body_1 = {
            "action": "ACCEPTANCE_PASS",
            "comment": "数据集导入验收通过-v3.0.0",
        }
        status, _, pass_res_1 = client.put(
            f"/api/v2/tickets/{ticket_id_1}",
            body=acceptance_pass_body_1,
            headers=user_auth_headers,
        )
        assert status == 400
        print(f"工单1验收通过失败，状态不符合要求 - ID: {ticket_id_1}")

        # 3. 获取第二个工单详情
        status, _, ticket2_detail = client.get(
            f"/api/v2/tickets/{ticket_id_2}", headers=user_auth_headers
        )
        assert status == 200
        assert ticket2_detail.status == "TO_BE_ACCEPTED"
        assert ticket2_detail.type == "DATA_IMPORT"

        # 验证data_import_info包含必要字段
        assert ticket2_detail.data_import_info is not None
        assert ticket2_detail.data_import_info.dataset_name is not None
        assert ticket2_detail.data_import_info.dataset_name != ""
        assert ticket2_detail.data_import_info.version_name is not None
        assert ticket2_detail.data_import_info.version_name != ""
        assert ticket2_detail.data_import_info.recommend_command is not None
        assert ticket2_detail.data_import_info.recommend_command != ""
        assert ticket2_detail.data_import_info.allowed_extensions is not None
        assert len(ticket2_detail.data_import_info.allowed_extensions) > 0

        print(
            f"工单2详情 - ID: {ticket_id_2}, 状态: {ticket2_detail.status}, 标题: {ticket2_detail.title}"
        )
        print(f"  数据集名称: {ticket2_detail.data_import_info.dataset_name}")
        print(f"  版本名称: {ticket2_detail.data_import_info.version_name}")
        print(f"  推荐命令: {ticket2_detail.data_import_info.recommend_command}")
        print(
            f"  允许的文件扩展名: {ticket2_detail.data_import_info.allowed_extensions}"
        )

        # 5. 执行第二个工单的验收通过操作
        acceptance_pass_body_2 = {
            "action": "ACCEPTANCE_PASS",
            "comment": "数据集导入验收通过-v3.1.0",
        }
        status, _, pass_res_2 = client.put(
            f"/api/v2/tickets/{ticket_id_2}",
            body=acceptance_pass_body_2,
            headers=user_auth_headers,
        )
        assert status == 200
        print(f"工单2验收通过成功 - ID: {ticket_id_2}")

        # 6. 验证第二个工单状态变更为CLOSE
        status, _, updated_ticket2 = client.get(
            f"/api/v2/tickets/{ticket_id_2}", headers=user_auth_headers
        )
        assert status == 200
        assert updated_ticket2.status == "CLOSE"
        print(f"工单2状态已更新为: {updated_ticket2.status}")

        # 7. 验证活动日志记录
        assert len(updated_ticket2.activity_logs) > 0

        # 查找验收通过的日志记录
        acceptance_log_2 = next(
            (
                log
                for log in updated_ticket2.activity_logs
                if log.action == "ACCEPTANCE_PASS"
            ),
            None,
        )

        assert acceptance_log_2 is not None
        assert acceptance_log_2.new_status == "CLOSE"
        assert acceptance_log_2.comment == "数据集导入验收通过-v3.1.0"

        print(f"验收通过测试完成")


class TestTicketManagerStats:
    """工单统计功能测试用例"""

    @pytest.mark.smoke
    def test_get_ticket_stats(self, ctx, platform_auth_headers):
        """测试获取工单统计数据"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")
        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        auth_headers = {
            **platform_auth_headers["testuser-7"],
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
        }

        # 1. 先创建一些测试工单以确保有数据可以统计
        # 创建数据导入工单 (TO_BE_PROCESSED状态)
        data_ticket = {
            "title": "Data Import Ticket for Stats",
            "description": "Test data import ticket for statistics",
            "type": "DATA_IMPORT",
            "comment": "用于统计测试的数据导入工单",
            "data_import_info": {
                "dataset_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/stats_test",
                "size": 1024000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=data_ticket, headers=auth_headers
        )
        assert status == 200
        data_ticket_id = res_body.id
        print(f"创建数据导入工单成功 - ID: {data_ticket_id}")

        # 创建模型导入工单 (TO_BE_PROCESSED状态)
        model_ticket = {
            "title": "Model Import Ticket for Stats",
            "description": "Test model import ticket for statistics",
            "type": "MODEL_IMPORT",
            "comment": "用于统计测试的模型导入工单",
            "model_import_info": {
                "model_id": str(uuid.uuid4()),
                "version_id": str(uuid.uuid4()),
                "path": "/test/model/import/stats_test",
                "size": 5120000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=model_ticket, headers=auth_headers
        )
        assert status == 200
        model_ticket_id = res_body.id
        print(f"创建模型导入工单成功 - ID: {model_ticket_id}")

        # 2. 获取工单统计数据
        status, _, stats_res = client.get("/api/v2/tickets/stats", headers=auth_headers)
        print(f"获取工单统计数据成功: {stats_res}")
        assert status == 200
        assert stats_res.total is not None
        assert stats_res.by_type is not None
        assert stats_res.by_status is not None

        # 3. 验证统计结果
        # 验证总数量
        assert int(stats_res.total) >= 2  # 至少包含我们创建的两个工单

        # 验证按类型统计
        assert int(stats_res.by_type.DATA_IMPORT) >= 1
        assert int(stats_res.by_type.MODEL_IMPORT) >= 1

        # 验证按状态统计 (根据需求应该有三类状态: NEW, INTERMEDIATE, FINAL)
        assert (
            int(stats_res.by_status.NEW) >= 2
        )  # 我们创建的两个工单都是TO_BE_PROCESSED状态
        # 新创建的工单不会处于中间状态或终态，所以这些值可能为0

        print(
            f"工单统计结果 - 总数: {stats_res.total}, 按类型: {stats_res.by_type}, 按状态: {stats_res.by_status}"
        )

    @pytest.mark.smoke
    def test_create_model_import_ticket_with_ticket_id(
        self, ctx, platform_auth_headers
    ):
        """创建模型导入工单 - 指定参考工单ID和restart标记"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        time.sleep(2)

        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        headers.update(basic_auth_header)

        print("\n=== Step 1: Create Manual Upload Model ===")
        manual_upload_request_body = {
            "model_info": {
                "name": "test-ticket-model-scenario1",
                "type": "LLM",
                "usage": "USAGE_CHAT",
                "language": "CN_EN",
                "frameworks": ["pytorch"],
                "description": "测试场景1：创建模型时创建工单",
                "readme": "# 测试模型",
                "specs": {"max_context_length": 4096, "model_family": "DEEPSEEK"},
            },
            "revision_info": {
                "name": "v1.0",
                "description": "测试场景1的版本",
                "import_method": "MANUAL_UPLOAD",
                "readme": "# 版本说明",
                "upload_estimated_size": 1073741824,  # 1GB
                "upload_model_id": "test-org/test-model-1",
            },
        }

        status, _, body = client.post(
            "/api/v2/models", body=manual_upload_request_body, headers=headers
        )

        print(f"Create Model Status: {status}")
        print(f"Create Model Response: {body}")

        # 步骤2: 验证创建模型的返回值
        print("\n=== Step 2: Verify Create Model Response ===")
        assert status in [
            200,
            201,
        ], f"Expected 200 or 201, got {status}. Response: {body}"

        # 获取模型ID、版本ID和工单ID
        model_id_1 = getattr(body, "model_id", None)
        revision_id_1 = getattr(body, "revision_id", None)
        ticket_id_1 = getattr(body, "ticket_id", None)
        base_ticket_id = ticket_id_1
        print(f"创建基础模型工单成功 - ID: {ticket_id_1}")

        # 查看基础模型工单的详情
        status, _, ticket_detail = client.get(
            f"/api/v2/tickets/{ticket_id_1}", headers=headers
        )
        assert status == 200
        print(f"基础模型工单详情: {ticket_detail}")

        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"

        # User headers
        user_headers = {
            **platform_auth_headers["testuser-7"],
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
        }

        # Admin headers
        admin_headers = {
            **platform_auth_headers["admin"],
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
            "In-Management-Mode": "true",
        }

        # 2. Admin Accept
        accept_body = {"action": "ACCEPT", "comment": "Admin accepting ticket"}
        status, _, _ = client.put(
            f"/api/v2/tickets/{base_ticket_id}", body=accept_body, headers=admin_headers
        )
        assert status == 200
        print("管理员接单成功")

        # 3. Freeze the project before completing
        freeze_body = {"operation": "freeze"}
        status, _, _ = client.put(
            f"/api/v2/org-units/projects/{project_id}/freeze",
            headers=admin_headers,
        )
        assert status == 200
        print("✅项目冻结成功")

        # 4. Try to complete - should fail because project is frozen
        complete_body = {"action": "COMPLETE", "comment": "Admin completing ticket"}
        status, _, complete_res = client.put(
            f"/api/v2/tickets/{base_ticket_id}",
            body=complete_body,
            headers=admin_headers,
        )
        assert status == 403
        print("❌项目冻结后，管理员完成工单失败（符合预期）")

        # 5. Unfreeze the project
        unfreeze_body = {"operation": "unfreeze"}
        status, _, _ = client.put(
            f"/api/v2/org-units/projects/{project_id}/unfreeze",
            headers=admin_headers,
        )
        assert status == 200
        print("✅项目解冻成功")

        # 6. Complete again - should succeed after unfreeze
        complete_body = {"action": "COMPLETE", "comment": "Admin completing ticket"}
        status, _, _ = client.put(
            f"/api/v2/tickets/{base_ticket_id}",
            body=complete_body,
            headers=admin_headers,
        )
        assert status == 200
        print("✅项目解冻后，管理员完成工单成功")

        # 4. Verify status is TO_BE_ACCEPTED
        status, _, ticket_detail = client.get(
            f"/api/v2/tickets/{base_ticket_id}", headers=user_headers
        )
        assert status == 200
        assert ticket_detail.status == "TO_BE_ACCEPTED"
        assert ticket_detail.type == "MODEL_IMPORT"
        assert ticket_detail.model_import_info is not None
        assert ticket_detail.model_import_info.model_id is not None
        print(ticket_detail)
        assert ticket_detail.model_import_info.model_details.specs is not None
        assert ticket_detail.model_import_info.model_details.usage is not None
        print(f"工单状态确认: {ticket_detail.status}")

        # 2. 取消工单使其进入终态
        cancel_body = {"action": "CANCEL", "comment": "Cancel to allow restart"}
        status, _, _ = client.put(
            f"/api/v2/tickets/{base_ticket_id}", body=cancel_body, headers=headers
        )
        assert status == 200

        # 3. 重启工单
        ref_ticket = {
            "title": "Model Import With Ref Ticket and Restart",
            "description": "Test model import ticket creation with reference ticket ID and restart flag",
            "type": "MODEL_IMPORT",
            "comment": "模型导入工单测试 - 有参考工单和restart标记",
            "ticket_id": base_ticket_id,
            "restart": True,
            "model_import_info": {
                "model_id": model_id_1,
                "version_id": revision_id_1,
                "path": "/test/model/restart",
                "size": 5120000,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/tickets", body=ref_ticket, headers=headers
        )
        assert status == 200
        print(f"重启工单返回体: {res_body}")

        # 查看工单详情，验证重启工单时description是否正确
        status, _, ticket_detail = client.get(
            f"/api/v2/tickets/{res_body.id}", headers=headers
        )
        print(f"工单详情: {ticket_detail}")
        assert status == 200
        

        # 测试fixed bug: 平台管理员，非admin 账号，触发工单完成操作，报错
        header_admin = platform_auth_headers["admin"]
        header_admin["In-Management-Mode"] = True
        # 1. 创建一个非admin的平台管理员账号 testuser-admin
        create_user_body = {
            "user_name": "testuser-admin",
            "display_name": "testuser-admin",
            "password": "dGVzdHVzZXItYWRtaW4=",  # base64 for "testuser-admin"
            "email": "testuser-admin@test.com",
            "role_ids": [1],
            "phone": "",
        }

        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 200
        user_id = res_body.user_id
        print(f"创建管理员用户成功，用户ID：{user_id}")

        # 2. 创建数据集
        basic_auth_header = header.get_basic_auth_header("testuser-7", "testuser-7")
        headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        headers.update(basic_auth_header)
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {"environment": "test", "project": "dataset_test"},
            },
            "version": {
                "name": "v1.0_bugfix",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        print(f"创建数据集成功: {res_body}")
        datasetID = res_body.id
        versionID = res_body.version_id

        # 3. 创建数据导入工单，不指定ticket_id
        data_import_ticket = {
            "title": "Data Import Without Ref Ticket",
            "description": "Test data import ticket creation without reference ticket ID",
            "type": "DATA_IMPORT",
            "comment": "数据导入工单测试 - 无参考工单",
            "data_import_info": {
                "dataset_id": datasetID,
                "version_id": versionID,
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "path": "/test/data/import/without_ref",
                "size": 1024000,
            },
        }

        status, _, first_res = client.post(
            "/api/v2/tickets", body=data_import_ticket, headers=headers
        )
        assert status == 200
        first_ticket_id = first_res.id
        print(f"第一个工单创建成功 - ID: {first_ticket_id}")

        # 4. testuser-admin接收工单
        admin_auth_header = header.get_basic_auth_header(
            "testuser-admin", "testuser-admin"
        )
        admin_headers = header.get_request_header(
            project="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
            organization="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
        )
        admin_headers.update(admin_auth_header)
        admin_headers["In-Management-Mode"] = "true"
        accept_body = {"action": "ACCEPT", "comment": "管理员接单"}
        status, _, _res_body = client.put(
            f"/api/v2/tickets/{first_ticket_id}",
            body=accept_body,
            headers=admin_headers,
        )
        print("管理员接单成功:", res_body)
        assert status == 200

        # 5. 管理员testuser-admin完成工单
        complete_body = {"action": "COMPLETE", "comment": "已导入"}
        status, _, res_body = client.put(
            f"/api/v2/tickets/{first_ticket_id}",
            body=complete_body,
            headers=admin_headers,
        )
        print("管理员完成工单成功：", res_body)
        assert status == 200


    @pytest.mark.smoke
    def test_model_import_acceptance_workflow(self, ctx, platform_auth_headers):
        """测试模型导入工单验收流程：
        1. 构造数据：IMPORTED状态的模型版本 + TO_BE_ACCEPTED状态的工单
        2. 验证工单详情包含模型和版本详情
        3. 验收通过 -> 检查模型版本状态变为 AVAILABLE
        4. 验收不通过 -> 检查模型版本状态变为 IMPORTING
        """
        # 获取 service token 并设置环境变量
        import os
        import time
        platformctl = ctx.platformctl("PlatformctlTool")
        current_dir = os.getcwd()
        tmp_file = os.path.join(current_dir, "platformctl.stdout")
        platformctl.set_stdout(tmp_file)
        platformctl.start()
        
        # 等待 platformctl 输出 service token
        start_time = time.time()
        api_key = None
        while time.time() - start_time < 30:
            if os.path.exists(tmp_file):
                file_size = os.path.getsize(tmp_file)
                if file_size > 0:
                    with open(tmp_file, 'r', encoding='utf-8') as f:
                        content = f.read()
                    if "APIKey:" in content:
                        key_part = content.split("APIKey:")[1]
                        api_key = key_part.split('\n', 1)[0].strip()
                        if len(api_key) > 0:
                            break
            time.sleep(0.5)
        else:
            raise Exception("Failed to get service token from platformctl")
        
        os.remove(tmp_file)
        
        # 设置 SERVICE_TOKEN 环境变量给 PlatformCenter
        platformcenter = ctx.grpc_server("PlatformCenter")
        new_env_vars = {
            'SERVICE_TOKEN': api_key
        }
        platformcenter.update_env(new_env_vars)
        platformcenter.start()
        time.sleep(2)  # 等待服务完全启动
        
        # 启动 QuotaManagerServer，AcceptRevision 需要连接配额服务扣减配额
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager_env_vars = {
            'SERVICE_TOKEN': api_key
        }
        quotamanager.update_env(quotamanager_env_vars)
        quotamanager.start(timeout=60)
        time.sleep(2)  # 等待配额服务完全启动，确保 gRPC 连接可用
        
        client = platformcenter.client(endpoint="restful")
        db = ctx.pgsql_database("PlatformPgsqlDB")

        # 准备基础数据
        project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        org_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        creator_id = 9  # testuser-7

        # 场景1: 验收通过
        model_id_1 = str(uuid.uuid4())
        revision_id_1 = str(uuid.uuid4())
        ticket_id_1 = str(uuid.uuid4())

        # 插入模型 (IMPORTED state = 4)
        # 注意：cluster_id 是必填字段，需要提供有效的 UUID
        cluster_id = "00000000-0000-0000-0000-000000000001"
        db.execute(
            f"""
            INSERT INTO models (id, name, type, usage, language, creator_id, owner_id, owner_type, state, created_at, updated_at, extra_info, frameworks, tags, cluster_id, readme, project_id, organization_id)
            VALUES ('{model_id_1}', 'test-model-accept-pass', 'LLM', 'CHAT', 'EN', {creator_id}, {creator_id}, 1, 'IMPORTED', NOW(), NOW(), '{{}}', '[]', '[]', '{cluster_id}', '# Test Model', '{project_id}', '{org_id}')
        """,
            fetch=False,
        )

        # 插入版本 (IMPORTED state = 4)
        # 注意：total_size 必须 > 0，AcceptRevision 需要此字段进行配额扣减
        db.execute(
            f"""
            INSERT INTO model_revisions (id, model_id, name, state, import_method, created_at, updated_at, extra_info, files, readme, total_size)
            VALUES ('{revision_id_1}', '{model_id_1}', 'v1.0', 'IMPORTED', 'MANUAL_UPLOAD', NOW(), NOW(), '{{}}', '{{}}', '# Test Revision', 100)
        """,
            fetch=False,
        )

        # 插入工单 (TO_BE_ACCEPTED state = 3, MODEL_IMPORT type = 2)
        extra_info_1 = f'{{"model_id": "{model_id_1}", "version_id": "{revision_id_1}", "path": "/tmp", "size": 100}}'
        db.execute(
            f"""
            INSERT INTO ticket (id, title, type, status, creator_id, organization_id, project_id, extra_info, created_at, updated_at)
            VALUES ('{ticket_id_1}', 'Ticket for Acceptance Pass', 'MODEL_IMPORT', 'TO_BE_ACCEPTED', {creator_id}, '{org_id}', '{project_id}', '{extra_info_1}', NOW(), NOW())
        """,
            fetch=False,
        )

        # 验证工单详情
        headers = {
            **platform_auth_headers["testuser-7"],
            "Content-Type": "application/json",
            "Organization-ID": org_id,
            "Project-ID": project_id,
        }

        status, _, ticket_detail = client.get(
            f"/api/v2/tickets/{ticket_id_1}", headers=headers
        )
        assert status == 200
        assert ticket_detail.model_import_info.model_details.id == model_id_1
        assert ticket_detail.model_import_info.revision_details.id == revision_id_1
        print("工单详情验证成功：包含模型和版本详情")

        # 执行验收通过
        status, _, response_body = client.put(
            f"/api/v2/tickets/{ticket_id_1}",
            body={"action": "ACCEPTANCE_PASS", "comment": "Pass"},
            headers=headers,
        )
        if status != 200:
            import sys
            import json
            error_msg = f"验收通过失败，状态码: {status}"
            if response_body:
                try:
                    error_msg += f", 响应: {json.dumps(response_body, indent=2, ensure_ascii=False)}"
                except:
                    error_msg += f", 响应: {response_body}"
            print(error_msg, file=sys.stderr)
            print(error_msg)
        assert status == 200, f"Expected status 200, got {status}. Response: {response_body}"

        # 检查版本状态变为 AVAILABLE (5)
        status, _, revision_detail = client.get(
            f"/api/v2/models/{model_id_1}/revisions/{revision_id_1}", headers=headers
        )
        assert status == 200
        assert revision_detail.revision.state == "REVISION_AVAILABLE"
        print("验收通过验证成功：版本状态变为 REVISION_AVAILABLE")

        # 场景2: 验收不通过
        model_id_2 = str(uuid.uuid4())
        revision_id_2 = str(uuid.uuid4())
        ticket_id_2 = str(uuid.uuid4())

        # 插入模型 (IMPORTED state = 4)
        # 注意：cluster_id 是必填字段，需要提供有效的 UUID
        db.execute(
            f"""
            INSERT INTO models (id, name, type, usage, language, creator_id, owner_id, owner_type, state, created_at, updated_at, extra_info, frameworks, tags, cluster_id, readme, project_id, organization_id)
            VALUES ('{model_id_2}', 'test-model-accept-fail', 'LLM', 'CHAT', 'EN', {creator_id}, {creator_id}, 1, 'IMPORTED', NOW(), NOW(), '{{}}', '[]', '[]', '{cluster_id}', '# Test Model', '{project_id}', '{org_id}')
        """,
            fetch=False,
        )

        # 插入版本 (IMPORTED state = 4)
        # 注意：total_size 必须 > 0，AcceptRevision 需要此字段进行配额扣减
        db.execute(
            f"""
            INSERT INTO model_revisions (id, model_id, name, state, import_method, created_at, updated_at, extra_info, files, readme, total_size)
            VALUES ('{revision_id_2}', '{model_id_2}', 'v1.0', 'IMPORTED', 'MANUAL_UPLOAD', NOW(), NOW(), '{{}}', '{{}}', '# Test Revision', 100)
        """,
            fetch=False,
        )

        # 插入工单 (TO_BE_ACCEPTED state = 3)
        extra_info_2 = f'{{"model_id": "{model_id_2}", "version_id": "{revision_id_2}", "path": "/tmp", "size": 100}}'
        db.execute(
            f"""
            INSERT INTO ticket (id, title, type, status, creator_id, organization_id, project_id, extra_info, created_at, updated_at)
            VALUES ('{ticket_id_2}', 'Ticket for Acceptance Fail', 'MODEL_IMPORT', 'TO_BE_ACCEPTED', {creator_id}, '{org_id}', '{project_id}', '{extra_info_2}', NOW(), NOW())
        """,
            fetch=False,
        )

        # 执行验收不通过 (REJECT)
        status, _, _ = client.put(
            f"/api/v2/tickets/{ticket_id_2}",
            body={"action": "ACCEPTANCE_FAIL", "comment": "Fail"},
            headers=headers,
        )
        assert status == 200

        # 检查版本状态变为 IMPORTING (3)
        status, _, revision_detail = client.get(
            f"/api/v2/models/{model_id_2}/revisions/{revision_id_2}", headers=headers
        )
        assert status == 200
        assert revision_detail.revision.state == "REVISION_IMPORTING"
        print("验收不通过验证成功：版本状态变为 REVISION_IMPORTING")

    @pytest.mark.regression
    def test_ticket_failover(self, ctx, platform_auth_headers):
        """测试工单故障恢复功能
        
        测试场景：
        1. VERSION_AVAILABLE状态的版本 + 非终态工单 -> 工单应该被关闭(CLOSE)
        2. VERSION_CALCULATING状态的版本 + 非TO_BE_ACCEPTED状态的工单 -> 工单应该变为TO_BE_ACCEPTED
        3. VERSION_QUOTA_PENDING状态的版本 + 非TO_BE_ACCEPTED状态的工单 -> 工单应该变为TO_BE_ACCEPTED
        4. VERSION_CALCULATED状态的版本 + 非TO_BE_ACCEPTED状态的工单 -> 工单应该变为TO_BE_ACCEPTED
        5. VERSION_CALCULATE_FAILED状态的版本 + 非TO_BE_ACCEPTED状态的工单 -> 工单应该变为TO_BE_ACCEPTED
        """
        print("\n🚀 Starting ticket failover test...\n")

        db = ctx.pgsql_database("PlatformPgsqlDB")

        print("✓ Platform-be service started")
        print("✓ Database connection ready")

        # 准备基础数据
        ORG_ID = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        PROJECT_ID = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        CREATOR_ID = 9  # testuser-7

        # 生成测试用的UUID
        # Scenario 1: AVAILABLE + non-final ticket -> should CLOSE
        dataset_id_1 = str(uuid.uuid4())
        version_id_1 = str(uuid.uuid4())
        source_id_1 = str(uuid.uuid4())
        ticket_id_1 = str(uuid.uuid4())

        # Scenario 2: CALCULATING + non-TO_BE_ACCEPTED ticket -> should become TO_BE_ACCEPTED
        dataset_id_2 = str(uuid.uuid4())
        version_id_2 = str(uuid.uuid4())
        source_id_2 = str(uuid.uuid4())
        ticket_id_2 = str(uuid.uuid4())

        # Scenario 3: QUOTA_PENDING + non-TO_BE_ACCEPTED ticket -> should become TO_BE_ACCEPTED
        dataset_id_3 = str(uuid.uuid4())
        version_id_3 = str(uuid.uuid4())
        source_id_3 = str(uuid.uuid4())
        ticket_id_3 = str(uuid.uuid4())

        # Scenario 4: CALCULATED + non-TO_BE_ACCEPTED ticket -> should become TO_BE_ACCEPTED
        dataset_id_4 = str(uuid.uuid4())
        version_id_4 = str(uuid.uuid4())
        source_id_4 = str(uuid.uuid4())
        ticket_id_4 = str(uuid.uuid4())

        # Scenario 5: CALCULATE_FAILED + non-TO_BE_ACCEPTED ticket -> should become TO_BE_ACCEPTED
        dataset_id_5 = str(uuid.uuid4())
        version_id_5 = str(uuid.uuid4())
        source_id_5 = str(uuid.uuid4())
        ticket_id_5 = str(uuid.uuid4())

        # ============================================================
        # Scenario 1: VERSION_AVAILABLE (1) + PROCESSING (2) -> CLOSE
        # ============================================================
        print("\n插入测试数据 - Scenario 1: AVAILABLE version with PROCESSING ticket...")
        
        # Insert dataset
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{dataset_id_1}', 'failover-ticket-available', 'test-source', 'LLM_FT', 'ALPACA_FT', 'TRAINING',
                {CREATOR_ID}, {CREATOR_ID}, 1, '{ORG_ID}', '{PROJECT_ID}',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        # Insert version source
        db.execute(
            f"""
            INSERT INTO dataset_version_source (
                id, file_storage_path, created_at, updated_at, deleted_at
            ) VALUES (
                '{source_id_1}', 'test/path/available', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        # Insert version with AVAILABLE status (1)
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                input_size_bytes, total_size_bytes, storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{version_id_1}', '{dataset_id_1}', '{source_id_1}',
                'v1.0', 'AVAILABLE', 'MANUAL_UPLOAD',
                1024000, 1024000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        # Insert ticket with PROCESSING status (should be closed by failover)
        extra_info_1 = f'{{"dataset_id": "{dataset_id_1}", "version_id": "{version_id_1}", "category": "LLM_FT", "format": "ALPACA_FT", "path": "/test", "size": 1024000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_1}', 'Failover Test Ticket 1', 'DATA_IMPORT', 'PROCESSING',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_1}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 1 data")

        # ============================================================
        # Scenario 2: VERSION_CALCULATING (2) + PROCESSING -> TO_BE_ACCEPTED
        # ============================================================
        print("\nInserting test data - Scenario 2: CALCULATING version with PROCESSING ticket...")
        
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{dataset_id_2}', 'failover-ticket-calculating', 'test-source', 'LLM_FT', 'ALPACA_FT', 'TRAINING',
                {CREATOR_ID}, {CREATOR_ID}, 1, '{ORG_ID}', '{PROJECT_ID}',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        db.execute(
            f"""
            INSERT INTO dataset_version_source (
                id, file_storage_path, created_at, updated_at, deleted_at
            ) VALUES (
                '{source_id_2}', 'test/path/calculating', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                input_size_bytes, total_size_bytes, storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{version_id_2}', '{dataset_id_2}', '{source_id_2}',
                'v1.0', 'CALCULATING', 'MANUAL_UPLOAD',
                2048000, 2048000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        extra_info_2 = f'{{"dataset_id": "{dataset_id_2}", "version_id": "{version_id_2}", "category": "LLM_FT", "format": "ALPACA_FT", "path": "/test", "size": 2048000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_2}', 'Failover Test Ticket 2', 'DATA_IMPORT', 'PROCESSING',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_2}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 2 data")

        # ============================================================
        # Scenario 3: VERSION_QUOTA_PENDING (3) + PROCESSING -> TO_BE_ACCEPTED
        # ============================================================
        print("\nInserting test data - Scenario 3: QUOTA_PENDING version with PROCESSING ticket...")
        
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{dataset_id_3}', 'failover-ticket-quota-pending', 'test-source', 'LLM_FT', 'ALPACA_FT', 'TRAINING',
                {CREATOR_ID}, {CREATOR_ID}, 1, '{ORG_ID}', '{PROJECT_ID}',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        db.execute(
            f"""
            INSERT INTO dataset_version_source (
                id, file_storage_path, created_at, updated_at, deleted_at
            ) VALUES (
                '{source_id_3}', 'test/path/quota-pending', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                input_size_bytes, total_size_bytes, storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{version_id_3}', '{dataset_id_3}', '{source_id_3}',
                'v1.0', 'QUOTA_PENDING', 'MANUAL_UPLOAD',
                3072000, 3072000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        extra_info_3 = f'{{"dataset_id": "{dataset_id_3}", "version_id": "{version_id_3}", "category": "LLM_FT", "format": "ALPACA_FT", "path": "/test", "size": 3072000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_3}', 'Failover Test Ticket 3', 'DATA_IMPORT', 'PROCESSING',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_3}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 3 data")

        # ============================================================
        # Scenario 4: VERSION_CALCULATED (4) + PROCESSING -> TO_BE_ACCEPTED
        # ============================================================
        print("\nInserting test data - Scenario 4: CALCULATED version with PROCESSING ticket...")
        
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{dataset_id_4}', 'failover-ticket-calculated', 'test-source', 'LLM_FT', 'ALPACA_FT', 'TRAINING',
                {CREATOR_ID}, {CREATOR_ID}, 1, '{ORG_ID}', '{PROJECT_ID}',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        db.execute(
            f"""
            INSERT INTO dataset_version_source (
                id, file_storage_path, created_at, updated_at, deleted_at
            ) VALUES (
                '{source_id_4}', 'test/path/calculated', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                input_size_bytes, total_size_bytes, storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{version_id_4}', '{dataset_id_4}', '{source_id_4}',
                'v1.0', 'CALCULATED', 'MANUAL_UPLOAD',
                4096000, 4096000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        extra_info_4 = f'{{"dataset_id": "{dataset_id_4}", "version_id": "{version_id_4}", "category": "LLM_FT", "format": "ALPACA_FT", "path": "/test", "size": 4096000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_4}', 'Failover Test Ticket 4', 'DATA_IMPORT', 'PROCESSING',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_4}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 4 data")

        # ============================================================
        # Scenario 5: VERSION_CALCULATE_FAILED (5) + PROCESSING -> TO_BE_ACCEPTED
        # ============================================================
        print("\nInserting test data - Scenario 5: CALCULATE_FAILED version with PROCESSING ticket...")
        
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{dataset_id_5}', 'failover-ticket-calc-failed', 'test-source', 'LLM_FT', 'ALPACA_FT', 'TRAINING',
                {CREATOR_ID}, {CREATOR_ID}, 1, '{ORG_ID}', '{PROJECT_ID}',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        db.execute(
            f"""
            INSERT INTO dataset_version_source (
                id, file_storage_path, created_at, updated_at, deleted_at
            ) VALUES (
                '{source_id_5}', 'test/path/calc-failed', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                input_size_bytes, total_size_bytes, storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{version_id_5}', '{dataset_id_5}', '{source_id_5}',
                'v1.0', 'CALCULATE_FAILED', 'MANUAL_UPLOAD',
                5120000, 5120000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        
        extra_info_5 = f'{{"dataset_id": "{dataset_id_5}", "version_id": "{version_id_5}", "category": "LLM_FT", "format": "ALPACA_FT", "path": "/test", "size": 5120000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_5}', 'Failover Test Ticket 5', 'DATA_IMPORT', 'PROCESSING',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_5}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 5 data")
        print("\n✅ All test data inserted successfully")
        print("\n⏳ Waiting for failover daemon to process (may take up to 10 minutes based on scan interval)...")
        print("Note: In production, the failover daemon runs every 10 minutes.")
        print("For testing, you may need to trigger failover manually or adjust the scan interval.\n")

        # Start platform-be service (which includes PlatformCenter and all other services)
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # Prepare headers for API calls
        headers = {
            **platform_auth_headers["testuser-7"],
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        time.sleep(20)
        
        # Verify Scenario 1 ticket exists
        status, _, ticket_1 = client.get(f"/api/v2/tickets/{ticket_id_1}", headers=headers)
        assert status == 200
        assert ticket_1.status == "CLOSE"
        print(f"✓ Scenario 1 ticket initial state verified: {ticket_1.status}")

        # Verify Scenario 2 ticket exists
        status, _, ticket_2 = client.get(f"/api/v2/tickets/{ticket_id_2}", headers=headers)
        assert status == 200
        assert ticket_2.status == "TO_BE_ACCEPTED"
        print(f"✓ Scenario 2 ticket initial state verified: {ticket_2.status}")

        # Verify Scenario 3 ticket exists
        status, _, ticket_3 = client.get(f"/api/v2/tickets/{ticket_id_3}", headers=headers)
        assert status == 200
        assert ticket_3.status == "TO_BE_ACCEPTED"
        print(f"✓ Scenario 3 ticket initial state verified: {ticket_3.status}")

        # Verify Scenario 4 ticket exists
        status, _, ticket_4 = client.get(f"/api/v2/tickets/{ticket_id_4}", headers=headers)
        assert status == 200
        assert ticket_4.status == "TO_BE_ACCEPTED"
        print(f"✓ Scenario 4 ticket initial state verified: {ticket_4.status}")

        # Verify Scenario 5 ticket exists
        status, _, ticket_5 = client.get(f"/api/v2/tickets/{ticket_id_5}", headers=headers)
        assert status == 200
        assert ticket_5.status == "TO_BE_ACCEPTED"
        print(f"✓ Scenario 5 ticket initial state verified: {ticket_5.status}")

        print("\n✅ Ticket failover test data setup completed!")
        print("\nAfter failover runs, expected outcomes:")
        print(f"  - Ticket 1 ({ticket_id_1}): PROCESSING -> CLOSE")
        print(f"  - Ticket 2 ({ticket_id_2}): PROCESSING -> TO_BE_ACCEPTED")
        print(f"  - Ticket 3 ({ticket_id_3}): PROCESSING -> TO_BE_ACCEPTED")
        print(f"  - Ticket 4 ({ticket_id_4}): PROCESSING -> TO_BE_ACCEPTED")
        print(f"  - Ticket 5 ({ticket_id_5}): PROCESSING -> TO_BE_ACCEPTED")


    @pytest.mark.regression
    def test_model_ticket_failover(self, ctx, platform_auth_headers):
        """测试模型工单故障恢复功能

        测试场景：
        1. REVISION_AVAILABLE状态的版本 + 非终态工单 -> 工单应该被关闭(CLOSE)
        2. REVISION_UNAVAILABLE状态的版本 + 非终态工单 -> 工单应该被关闭(CLOSE)
        3. REVISION_IMPORTED状态的版本 + 非TO_BE_ACCEPTED状态的工单 -> 工单应该变为TO_BE_ACCEPTED
        4. REVISION_IMPORTING状态的版本 + 非PROCESSING状态的工单 -> 工单应该变为PROCESSING
        """
        print("\n🚀 Starting model ticket failover test...\n")

        db = ctx.pgsql_database("PlatformPgsqlDB")
        # platformcenter = ctx.grpc_server("PlatformCenter")
        # platformcenter.start()

        # client = platformcenter.client(endpoint="restful")

        print("✓ Platform-be service started")
        print("✓ Database connection ready")

        # 准备基础数据
        ORG_ID = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        PROJECT_ID = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        CREATOR_ID = 9  # testuser-7
        CLUSTER_ID = "00000000-0000-0000-0000-000000000001"

        # Scenario 1: REVISION_AVAILABLE + PROCESSING -> CLOSE
        model_id_1 = str(uuid.uuid4())
        revision_id_1 = str(uuid.uuid4())
        ticket_id_1 = str(uuid.uuid4())

        # Scenario 2: REVISION_UNAVAILABLE + PROCESSING -> CLOSE
        model_id_2 = str(uuid.uuid4())
        revision_id_2 = str(uuid.uuid4())
        ticket_id_2 = str(uuid.uuid4())

        # Scenario 3: REVISION_IMPORTED + PROCESSING -> TO_BE_ACCEPTED
        model_id_3 = str(uuid.uuid4())
        revision_id_3 = str(uuid.uuid4())
        ticket_id_3 = str(uuid.uuid4())

        # Scenario 4: REVISION_IMPORTING + TO_BE_PROCESSED -> PROCESSING
        model_id_4 = str(uuid.uuid4())
        revision_id_4 = str(uuid.uuid4())
        ticket_id_4 = str(uuid.uuid4())

        # ============================================================
        # Scenario 1: REVISION_AVAILABLE + PROCESSING -> CLOSE
        # ============================================================
        print("\n插入测试数据 - Scenario 1: AVAILABLE revision with PROCESSING ticket...")

        db.execute(
            f"""
            INSERT INTO models (
                id, name, type, usage, language, creator_id, owner_id, owner_type, state,
                created_at, updated_at, extra_info, frameworks, tags, cluster_id, readme,
                project_id, organization_id
            ) VALUES (
                '{model_id_1}', 'failover-model-available', 'LLM', 'CHAT', 'EN',
                {CREATOR_ID}, {CREATOR_ID}, 1, 'AVAILABLE',
                NOW(), NOW() - INTERVAL '15 minutes', '{{}}', '[]', '[]',
                '{CLUSTER_ID}', '# Test Model', '{PROJECT_ID}', '{ORG_ID}'
            )
            """,
            False,
        )

        db.execute(
            f"""
            INSERT INTO model_revisions (
                id, model_id, name, state, import_method, created_at, updated_at,
                extra_info, files, readme, total_size
            ) VALUES (
                '{revision_id_1}', '{model_id_1}', 'v1.0', 'AVAILABLE', 'MANUAL_UPLOAD',
                NOW(), NOW() - INTERVAL '15 minutes', '{{}}', '{{}}', '# Test Revision', 1024000
            )
            """,
            False,
        )

        extra_info_1 = f'{{"model_id": "{model_id_1}", "version_id": "{revision_id_1}", "path": "/test", "size": 1024000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_1}', 'Failover Model Test Ticket 1', 'MODEL_IMPORT', 'PROCESSING',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_1}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 1 data")
        print(f"Scenario 1 IDs: ticket_id={ticket_id_1}, model_id={model_id_1}, revision_id={revision_id_1}")

        # ============================================================
        # Scenario 2: REVISION_UNAVAILABLE + PROCESSING -> CLOSE
        # ============================================================
        print("\n插入测试数据 - Scenario 2: UNAVAILABLE revision with PROCESSING ticket...")

        db.execute(
            f"""
            INSERT INTO models (
                id, name, type, usage, language, creator_id, owner_id, owner_type, state,
                created_at, updated_at, extra_info, frameworks, tags, cluster_id, readme,
                project_id, organization_id
            ) VALUES (
                '{model_id_2}', 'failover-model-unavailable', 'LLM', 'CHAT', 'EN',
                {CREATOR_ID}, {CREATOR_ID}, 1, 'UNAVAILABLE',
                NOW(), NOW() - INTERVAL '15 minutes', '{{}}', '[]', '[]',
                '{CLUSTER_ID}', '# Test Model', '{PROJECT_ID}', '{ORG_ID}'
            )
            """,
            False,
        )

        db.execute(
            f"""
            INSERT INTO model_revisions (
                id, model_id, name, state, import_method, created_at, updated_at,
                extra_info, files, readme, total_size
            ) VALUES (
                '{revision_id_2}', '{model_id_2}', 'v1.0', 'UNAVAILABLE', 'MANUAL_UPLOAD',
                NOW(), NOW() - INTERVAL '15 minutes', '{{}}', '{{}}', '# Test Revision', 2048000
            )
            """,
            False,
        )

        extra_info_2 = f'{{"model_id": "{model_id_2}", "version_id": "{revision_id_2}", "path": "/test", "size": 2048000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_2}', 'Failover Model Test Ticket 2', 'MODEL_IMPORT', 'PROCESSING',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_2}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 2 data")
        print(f"Scenario 2 IDs: ticket_id={ticket_id_2}, model_id={model_id_2}, revision_id={revision_id_2}")

        # ============================================================
        # Scenario 3: REVISION_IMPORTED + PROCESSING -> TO_BE_ACCEPTED
        # ============================================================
        print("\n插入测试数据 - Scenario 3: IMPORTED revision with PROCESSING ticket...")

        db.execute(
            f"""
            INSERT INTO models (
                id, name, type, usage, language, creator_id, owner_id, owner_type, state,
                created_at, updated_at, extra_info, frameworks, tags, cluster_id, readme,
                project_id, organization_id
            ) VALUES (
                '{model_id_3}', 'failover-model-imported', 'LLM', 'CHAT', 'EN',
                {CREATOR_ID}, {CREATOR_ID}, 1, 'IMPORTED',
                NOW(), NOW() - INTERVAL '15 minutes', '{{}}', '[]', '[]',
                '{CLUSTER_ID}', '# Test Model', '{PROJECT_ID}', '{ORG_ID}'
            )
            """,
            False,
        )

        db.execute(
            f"""
            INSERT INTO model_revisions (
                id, model_id, name, state, import_method, created_at, updated_at,
                extra_info, files, readme, total_size
            ) VALUES (
                '{revision_id_3}', '{model_id_3}', 'v1.0', 'IMPORTED', 'MANUAL_UPLOAD',
                NOW(), NOW() - INTERVAL '15 minutes', '{{}}', '{{}}', '# Test Revision', 3072000
            )
            """,
            False,
        )

        extra_info_3 = f'{{"model_id": "{model_id_3}", "version_id": "{revision_id_3}", "path": "/test", "size": 3072000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_3}', 'Failover Model Test Ticket 3', 'MODEL_IMPORT', 'PROCESSING',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_3}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 3 data")
        print(f"Scenario 3 IDs: ticket_id={ticket_id_3}, model_id={model_id_3}, revision_id={revision_id_3}")

        # ============================================================
        # Scenario 4: REVISION_IMPORTING + TO_BE_PROCESSED -> PROCESSING
        # ============================================================
        print("\n插入测试数据 - Scenario 4: IMPORTING revision with TO_BE_PROCESSED ticket...")

        db.execute(
            f"""
            INSERT INTO models (
                id, name, type, usage, language, creator_id, owner_id, owner_type, state,
                created_at, updated_at, extra_info, frameworks, tags, cluster_id, readme,
                project_id, organization_id
            ) VALUES (
                '{model_id_4}', 'failover-model-importing', 'LLM', 'CHAT', 'EN',
                {CREATOR_ID}, {CREATOR_ID}, 1, 'IMPORTING',
                NOW(), NOW() - INTERVAL '3 minutes', '{{}}', '[]', '[]',
                '{CLUSTER_ID}', '# Test Model', '{PROJECT_ID}', '{ORG_ID}'
            )
            """,
            False,
        )

        db.execute(
            f"""
            INSERT INTO model_revisions (
                id, model_id, name, state, import_method, created_at, updated_at,
                extra_info, files, readme, total_size
            ) VALUES (
                '{revision_id_4}', '{model_id_4}', 'v1.0', 'IMPORTING', 'MANUAL_UPLOAD',
                NOW(), NOW() - INTERVAL '3 minutes', '{{}}', '{{}}', '# Test Revision', 4096000
            )
            """,
            False,
        )

        extra_info_4 = f'{{"model_id": "{model_id_4}", "version_id": "{revision_id_4}", "path": "/test", "size": 4096000}}'
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at
            ) VALUES (
                '{ticket_id_4}', 'Failover Model Test Ticket 4', 'MODEL_IMPORT', 'TO_BE_PROCESSED',
                {CREATOR_ID}, '{ORG_ID}', '{PROJECT_ID}',
                '{extra_info_4}', NOW(), NOW() - INTERVAL '15 minutes'
            )
            """,
            False,
        )
        print("✓ Inserted Scenario 4 data")
        print(f"Scenario 4 IDs: ticket_id={ticket_id_4}, model_id={model_id_4}, revision_id={revision_id_4}")

        print("\n✅ All model ticket failover test data inserted successfully")
        print("\n⏳ Waiting for failover daemon to process...")

        # Prepare headers for API calls
        headers = {
            **platform_auth_headers["testuser-7"],
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # Start platform-be service (which includes PlatformCenter and all other services)
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")
        time.sleep(20)

        # Verify Scenario 1: AVAILABLE -> CLOSE
        status, _, ticket_1 = client.get(f"/api/v2/tickets/{ticket_id_1}", headers=headers)
        assert status == 200
        assert ticket_1.status == "CLOSE"
        print(f"✓ Scenario 1 ticket verified: {ticket_1.status} (expected: CLOSE)")

        # Verify Scenario 2: UNAVAILABLE -> CLOSE
        status, _, ticket_2 = client.get(f"/api/v2/tickets/{ticket_id_2}", headers=headers)
        assert status == 200
        assert ticket_2.status == "CLOSE"
        print(f"✓ Scenario 2 ticket verified: {ticket_2.status} (expected: CLOSE)")

        # Verify Scenario 3: IMPORTED -> TO_BE_ACCEPTED
        status, _, ticket_3 = client.get(f"/api/v2/tickets/{ticket_id_3}", headers=headers)
        assert status == 200
        assert ticket_3.status == "TO_BE_ACCEPTED"
        print(f"✓ Scenario 3 ticket verified: {ticket_3.status} (expected: TO_BE_ACCEPTED)")

        # Verify Scenario 4: IMPORTING -> PROCESSING
        status, _, ticket_4 = client.get(f"/api/v2/tickets/{ticket_id_4}", headers=headers)
        assert status == 200
        assert ticket_4.status == "PROCESSING"
        print(f"✓ Scenario 4 ticket verified: {ticket_4.status} (expected: PROCESSING)")

        print("\n✅ Model ticket failover test completed successfully!")
        print("\nSummary of model ticket failover scenarios:")
        print(f"  - Scenario 1: AVAILABLE + PROCESSING -> CLOSE ✓")
        print(f"  - Scenario 2: UNAVAILABLE + PROCESSING -> CLOSE ✓")
        print(f"  - Scenario 3: IMPORTED + PROCESSING -> TO_BE_ACCEPTED ✓")
        print(f"  - Scenario 4: IMPORTING + TO_BE_PROCESSED -> PROCESSING ✓")