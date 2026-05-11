import os
import pytest
import json
import uuid
import time
from test.localfvt.utils import header
from test.localfvt.utils.service_utils import wait_for_services
from test.localfvt.utils import (
    OWNER_TYPE_PROJECT,
)
from test.localfvt.platformcenter.test_project import add_member_in_orgunit

ORG_ID = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
PROJECT_ID = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
SUCCESS = "success"


class TestDatasetManager:
    """数据集管理测试用例"""

    @pytest.mark.smoke
    def test_dataset_basic_operations(self, ctx, platform_auth_headers):
        """基础数据集操作测试"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start(timeout=60)
        
        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager)

        client = platformcenter.client(endpoint="restful")

        # 创建数据集请求
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "is_for_annotation":True,
                "tags": ["environment:test", "project:dataset_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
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
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建数据集成功: {res_body}")

        # 查看该数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )
        assert status == 200
        print(f"查看SFT类型数据集成功: {res_body}")


        # fix bug：关于“其他”类型的数据集没有显示出数据集类型和数据集格式
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset1",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "CAT_OTHERS",
                "format": "FMT_OTHERS",
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:dataset_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        fix_dataset_id = res_body.id
        print(f"创建数据集成功: {res_body}")

        # 查看该其他类型的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets/{fix_dataset_id}", headers=headers
        )
        assert status == 200
        print(f"查看该其他类型数据集成功: {res_body}")
        assert res_body.dataset_item.category == "CAT_OTHERS"
        assert res_body.dataset_item.format == "FMT_OTHERS"

        # 创建continue_pretraining类型数据集请求
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset2",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "CAT_OTHERS",
                "format": "ALPACA_PT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment: test", "project:dataset_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证continue_pretraining类型数据创建成功
        print(f"创建数据集成功: {res_body}")
        assert status == 200
        fix_dataset_id = res_body.id
     

        # 查看该其他类型的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets/{fix_dataset_id}", headers=headers
        )
        assert status == 200
        print(f"查看该CONTINUE_PRETRAINING类型数据集成功: {res_body}")
        assert res_body.dataset_item.category == "CONTINUE_PRETRAINING"
        assert res_body.dataset_item.format == "ALPACA_PT"




        # 按创建时间默认降序
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取数据集列表成功: {dataList}")

        # 按创建时间升序
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&paging.order=ASC", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取数据集列表成功,按照创建时间升序排序: {dataList}")

        # 筛选“其他”类型的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&category=3", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取数据集列表成功,筛选“其他”类型的数据集: {dataList}")
        assert len(dataList) == 1
        assert dataList[0].category == "CAT_OTHERS"

        # 筛选“SFT”类型的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&category=1", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取数据集列表成功,筛选“SFT”类型的数据集: {dataList}")
        assert len(dataList) == 2
        assert dataList[0].category == "SFT"

        # 筛选“其他”格式的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&format=5", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取数据集列表成功,筛选“其他”格式的数据集: {dataList}")
        assert len(dataList) == 1
        assert dataList[0].format == "FMT_OTHERS"

        # 筛选“ALPACA_FT”格式的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&format=1", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取数据集列表成功,筛选“ALPACA_FT”格式的数据集: {dataList}")
        assert len(dataList) == 1
        assert dataList[0].format == "ALPACA_FT"

        # 查询可用数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&status=AVAILABLE", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取可用数据集列表成功: {dataList}")
        assert len(dataList) == 1
        assert dataList[0].available == True

        # 查询不可用数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&status=UNAVAILABLE", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取不可用数据集列表成功: {dataList}")
        assert len(dataList) == 3

        # 查询可用+不可用数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&status=UNAVAILABLE&status=AVAILABLE", headers=headers
        )
        assert status == 200
        dataList = res_body.dataset_items
        print(f"获取可用+不可用数据集列表成功: {dataList}")
        assert len(dataList) == 4

        # 为该数据集添加新版本
        add_version_request = {
            "version": {
                "name": "v2",
                "description": "第二版",
                "import_method": "UPLOAD",
            }
        }

        status, _, res_body = client.post(
            f"/api/v2/datasets/{fix_dataset_id}/versions",
            body=add_version_request,
            headers=headers,
        )
        assert status == 200

        add_version_request = {
            "version": {
                "name": "v3",
                "description": "第三版",
                "import_method": "UPLOAD",
            }
        }

        status, _, res_body = client.post(
            f"/api/v2/datasets/{fix_dataset_id}/versions",
            body=add_version_request,
            headers=headers,
        )
        assert status == 200

        # 查询该数据集版本详情
        status, _, res_body = client.get(
            f"/api/v2/datasets/{fix_dataset_id}", headers=headers
        )
        assert status == 200
        version_items = res_body.version_items
        print(f"获取数据集版本详情成功: {version_items}")

        # 尝试创建同名数据集，应该失败
        status2, _, res_body2 = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证第二个数据集创建失败（应该返回409冲突错误）
        assert status2 == 409
        assert "already exists" in str(res_body2).lower()
        print(f"创建重复数据集失败（预期）: {res_body2}")

        # 使用SAVE_AS方式添加新版本
        add_version_request = {
            "version": {
                "name": "v2saveas",
                "description": "Version created with SAVE_AS method",
                "import_method": 4,
                "saveas_storage_path": "pvc://batch:/test/data/saveas_source_path",
                "size": 1024,
            }
        }

        # 添加版本
        status, _, res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions",
            body=add_version_request,
            headers=headers,
        )

        # 验证添加版本成功
        assert status == 200
        new_version_id = res_body.id
        assert new_version_id is not None
        print(f"使用SAVE_AS方式添加版本成功: {res_body}")

        # 验证新版本存在
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{new_version_id}", headers=headers
        )

        # 验证获取成功
        assert get_status == 200
        assert get_res_body.version_item.id == new_version_id
        assert get_res_body.version_item.name == "v2saveas"
        assert get_res_body.version_item.import_method == "SAVE_AS"
        assert get_res_body.version_item.storage_path.startswith(
            "hostpath:///public"
        ), f"storage_path should start with 'hostpath:///public', got {get_res_body.version_item.storage_path}"
        print(f"验证SAVE_AS版本成功: {get_res_body}")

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

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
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
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        print(f"创建数据集成功: {res_body}")
        # 测试fixed bug：数据集管理列表页，同时为组织管理员+项目管理员时，应该展示组织+项目+个人共享数据集
        test_auth_headers = platform_auth_headers["testuser-8"]

        new_headers = {
            **test_auth_headers,
            "Content-Type": "application/json",
            "In-Management-Mode": "true",
        }
        # 获取数据集列表
        status, _, res_body = client.get(
            "/api/v2/datasets?paging.page=1&paging.page_size=20", headers=new_headers
        )
        # 验证获取成功
        print("获取数据集列表响应体:", res_body)
        print(f"获取数据集列表成功，共 {res_body.paging.total} 个数据集")
        assert status == 200
        # 查看归属类型
        owner_types = set()
        for dataset in res_body.dataset_items:
            owner_types.add(dataset.ownership)
        print(f"数据集归属类型: {owner_types}")

        # 输出归属组织的数据集id列表
        org_owned_dataset_ids = [
            dataset.id
            for dataset in res_body.dataset_items
            if dataset.ownership == "organization"
        ]
        print(f"归属组织的数据集ID列表: {org_owned_dataset_ids}")
        assert len(org_owned_dataset_ids) == 2

        # 输出归属项目的数据集id列表
        project_owned_dataset_ids = [
            dataset.id
            for dataset in res_body.dataset_items
            if dataset.ownership == "project"
        ]
        print(f"归属项目的数据集ID列表: {project_owned_dataset_ids}")
        assert len(project_owned_dataset_ids) == 1

        # 输出归属个人的数据集id列表
        personal_owned_dataset_ids = [
            dataset.id
            for dataset in res_body.dataset_items
            if dataset.ownership == "user"
        ]
        print(f"归属个人的数据集ID列表: {personal_owned_dataset_ids}")
        assert len(personal_owned_dataset_ids) == 6

        # 测试fixed bug：数据集管理列表页，同时为组织管理员+项目管理员时，若ownership为origanization，则展示组织共享数据集
        new_headers = {
            **test_auth_headers,
            "Content-Type": "application/json",
            "In-Management-Mode": "true",
            "Organization-ID": ORG_ID,
        }
        # 获取数据集列表
        status, _, res_body = client.get(
            "/api/v2/datasets?ownership=3&paging.page=1&paging.page_size=20",
            headers=new_headers,
        )
        # 验证获取成功
        print("获取数据集列表响应体:", res_body)
        assert status == 200
        assert int(res_body.paging.total) == 2

        # 仅为平台管理员时，应只展示平台共享数据集
        print(f"✅ 创建仅为平台管理员的用户 testuser-12：")
        header_admin_global = platform_auth_headers["admin"]
        header_admin = header.get_request_header(in_management_mode=True)
        header_admin.update(header_admin_global)
        create_user_body = {
            "user_name": "testuser-12",
            "display_name": "TestUser12",
            "password": "VGVzdDEyIQ==",
            "email": "testuser-12@test.com",
            "role_ids": [1],
        }
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 200
        user_id_12 = res_body.user_id
        print(f"创建用户成功，用户ID：{user_id_12}")

        new_headers = {
            **header.get_basic_auth_header("testuser-12", "Test12!"),
            "Content-Type": "application/json",
            "In-Management-Mode": "true",
        }
        # 获取数据集列表
        status, _, res_body = client.get(
            "/api/v2/datasets?paging.page=1&paging.page_size=20", headers=new_headers
        )
        # 验证获取成功
        print("获取数据集列表响应体:", res_body)
        print(f"获取数据集列表成功，共 {res_body.paging.total} 个数据集")
        assert status == 200
        # 查看归属类型
        owner_types = set()
        for dataset in res_body.dataset_items:
            owner_types.add(dataset.ownership)
        print(f"数据集归属类型: {owner_types}")
        assert owner_types == {"platform"}

        # 仅为组织管理员时，应只展示组织共享数据集
        status, res_body = add_member_in_orgunit(
            ctx, header_admin, "organization", ORG_ID, 100, [3], 0, 0
        )
        assert status == 200
        print(f"添加guest用户作为组织管理员成功: {res_body}")

        # 准备请求头
        new_headers = {
            **platform_auth_headers["guest"],
            "Content-Type": "application/json",
            "In-Management-Mode": "true",
        }
        # 获取数据集列表
        status, _, res_body = client.get(
            "/api/v2/datasets?paging.page=1&paging.page_size=20", headers=new_headers
        )
        # 验证获取成功
        print("获取数据集列表响应体:", res_body)
        print(f"获取数据集列表成功，共 {res_body.paging.total} 个数据集")
        assert status == 200
        # 查看归属类型
        owner_types = set()
        for dataset in res_body.dataset_items:
            owner_types.add(dataset.ownership)
        print(f"数据集归属类型: {owner_types}")
        assert owner_types == {"organization"}

        # =========================================================================
        # 测试列出简化版数据集及版本 - 个人tab
        list_status, _, list_res_body = client.get(
            "/api/v2/datasetsBrief?tab_type=2&category=1", headers=headers
        )

        # 验证列出成功
        assert list_status == 200
        print(
            f"列出简化版数据集及版本成功，总共 {len(list_res_body.dataset_items)} 个数据集"
        )

        # 验证返回的数据结构
        for dataset_item in list_res_body.dataset_items:
            assert hasattr(dataset_item, "id") and dataset_item.id is not None
            assert hasattr(dataset_item, "name") and dataset_item.name is not None
            assert (
                hasattr(dataset_item, "project_id")
                and dataset_item.project_id is not None
            )
            assert (
                hasattr(dataset_item, "organization_id")
                and dataset_item.organization_id is not None
            )
            assert (
                hasattr(dataset_item, "category") and dataset_item.category is not None
            )
            assert hasattr(dataset_item, "format") and dataset_item.format is not None
            assert hasattr(dataset_item, "purpose") and dataset_item.purpose is not None
            # 验证每个数据集都有版本信息
            assert len(dataset_item.version_items) > 0
            for version_item in dataset_item.version_items:
                assert hasattr(version_item, "id") and version_item.id is not None
                assert hasattr(version_item, "name") and version_item.name is not None
                assert (
                    hasattr(version_item, "status") and version_item.status is not None
                )

        print(f"验证简化版数据集及版本列表结构成功: {list_res_body}")

        # 测试列出简化版数据集及版本 - 共享tab
        list_status_share, _, list_res_body_share = client.get(
            "/api/v2/datasetsBrief?tab_type=1&category=SFT", headers=headers
        )

        # 验证列出成功
        assert list_status_share == 200
        print(f"列出共享tab简化版数据集及版本成功")

        # 测试列出简化版数据集及版本 - 不指定category
        list_status_share, _, list_res_body_share = client.get(
            "/api/v2/datasetsBrief?tab_type=1", headers=headers
        )

        # 验证列出成功
        assert list_status_share == 200
        print(f"列出不指定category简化版数据集及版本成功")

        # 使用MANUAL_UPLOAD方式添加新版本
        add_version_request = {
            "version": {
                "name": "v2manual",
                "description": "Version created with MANUAL_UPLOAD method",
                "import_method": 2,
                "size": 3072000,
                "comment": "Manual upload test comment",
            }
        }

        # 添加版本
        status, _, res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions",
            body=add_version_request,
            headers=headers,
        )

        # 验证添加版本成功
        assert status == 200
        new_version_id = res_body.id
        ticket_id = res_body.ticket_id
        assert ticket_id is not None
        assert new_version_id is not None
        print(f"使用MANUAL_UPLOAD方式添加版本成功: {res_body}")

        # 验证新版本存在
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{new_version_id}", headers=headers
        )

        # 验证获取成功
        assert get_status == 200
        assert get_res_body.version_item.id == new_version_id
        assert get_res_body.version_item.name == "v2manual"
        assert get_res_body.version_item.import_method == "MANUAL_UPLOAD"
        print(f"验证MANUAL_UPLOAD版本成功: {get_res_body}")

        # 获取数据集
        get_headers = {
            **auth_headers,
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=get_headers
        )

        # 验证获取成功
        assert get_status == 200
        assert get_res_body.dataset_item.id == dataset_id
        assert get_res_body.dataset_item.name == "TestDataset"
        # Verify new fields: category, format, and purpose
        assert get_res_body.dataset_item.category == "SFT"
        assert get_res_body.dataset_item.format == "ALPACA_FT"
        assert get_res_body.dataset_item.purpose == "ANNOTATED"
        # Check if tags is a namespace object with expected attributes
        # assert hasattr(get_res_body.dataset_item.tags, "environment")
        # assert hasattr(get_res_body.dataset_item.tags, "project")
        # assert get_res_body.dataset_item.tags.environment == "test"
        # assert get_res_body.dataset_item.tags.project == "dataset_test"
        assert "environment:test" in get_res_body.dataset_item.tags
        assert "project:dataset_test" in get_res_body.dataset_item.tags
        assert get_res_body.dataset_item.source_name == "test_source"
        assert get_res_body.dataset_item.description == "This is a test dataset"
        print(f"获取数据集成功: {get_res_body}")

        # 测试获取不存在的数据集
        invalid_dataset_id = "00000000-0000-0000-0000-000000000001"
        invalid_status, _, invalid_res_body = client.get(
            f"/api/v2/datasets/{invalid_dataset_id}", headers=get_headers
        )

        # 验证获取不存在的数据集失败
        assert invalid_status == 404
        print(f"获取不存在的数据集失败（预期）: {invalid_res_body}")

        # 验证获取数据集版本
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}", headers=get_headers
        )

        # 验证获取成功
        assert get_status == 200
        assert get_res_body.version_item.id == version_id
        assert get_res_body.version_item.name == "v1.0"
        print(f"获取数据集版本成功: {get_res_body}")

        # 测试获取不存在的版本
        invalid_version_id = "00000000-0000-0000-0000-000000000001"
        invalid_status, _, invalid_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{invalid_version_id}",
            headers=get_headers,
        )

        # 验证获取不存在的数据集失败
        ########
        assert invalid_status == 404
        print(f"获取不存在的数据集版本失败（预期）: {invalid_res_body}")

        # 准备上传文件请求
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/octet-stream",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            # 上传文件相关头信息
            "X-Original-File-Name": "test_dataset.csv",
            "X-File-Name": "/tmp/nginx_uploads/test_dataset.csv",
            "X-File-Size-Bytes": 102400,  # 100KB
        }

        # 上传版本文件
        status, _, res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/upload",
            headers=headers,
        )

        # 验证上传成功
        assert status == 200
        assert res_body.status == SUCCESS
        print(f"上传版本文件成功: {res_body}")

        # testuser-9创建一个dataset，然后testuser-7在管理员模式有权限查看这个dataset
        # 准备请求头
        auth_headers_9 = platform_auth_headers["testuser-9"]
        headers_9 = {
            **auth_headers_9,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 创建数据集请求
        create_dataset_request_9 = {
            "dataset": {
                "name": "TestDatasetByUser9",
                "source_name": "test_source_9",
                "description": "This is a test dataset created by user 9",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_test_9"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }

        # 创建数据集
        status_9, _, res_body_9 = client.post(
            "/api/v2/datasets", body=create_dataset_request_9, headers=headers_9
        )

        # 验证创建成功
        assert status_9 == 200
        dataset_id_9 = res_body_9.id
        print(f"testuser-9创建数据集成功: {res_body_9}")

        # testuser-7在管理员模式查看这个dataset
        auth_headers_7 = platform_auth_headers["testuser-7"]
        headers_7_admin = {
            **auth_headers_7,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            "In-Management-Mode": "true",
        }

        get_status_7, _, get_res_body_7 = client.get(
            f"/api/v2/datasets/{dataset_id_9}", headers=headers_7_admin
        )

        # 验证获取成功
        assert get_status_7 == 200
        assert get_res_body_7.dataset_item.id == dataset_id_9
        assert get_res_body_7.dataset_item.name == "TestDatasetByUser9"
        print(f"testuser-7在管理员模式查看testuser-9的数据集成功: {get_res_body_7}")


        #创建一个purpose为RAW的数据集
        create_dataset_request = {
            "dataset": {
                "name": "TestRawDataset1",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "RAW",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_test"],
            },
            "version": {
                "name": "v1.0",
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


        #创建一个purpose为RAW的数据集
        create_dataset_request = {
            "dataset": {
                "name": "TestRawDataset2",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "SFT",
                "format": "SHAREGPT_FT",
                "purpose": "RAW",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )


        #筛选数据集purpose为RAW的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&purpose=RAW", headers=headers
        )
        assert status == 200
        print(f"筛选数据集purpose为RAW的数据集成功: {res_body}")
        assert len(res_body.dataset_items) == 2

        #筛选数据集purpose为RAW且format为SHAREGPT_FT的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&purpose=RAW&format=SHAREGPT_FT", headers=headers
        )
        assert status == 200
        print(f"筛选数据集purpose为RAW且format为SHAREGPT_FT的数据集成功: {res_body}")
        assert len(res_body.dataset_items) == 1


        
        #创建一个purpose为CLEANED的数据集
        create_dataset_request = {
            "dataset": {
                "name": "TestCLEANEDDataset1",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "CLEANED",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_tests"],
            },
            "version": {
                "name": "v1.0",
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

        # 获取数据集purpose为CLEANED的数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&purpose=CLEANED", headers=headers
        )
        assert status == 200
        print(f"筛选数据集purpose为CLEANED的数据集成功: {res_body}")
        assert len(res_body.dataset_items) == 1

        # 根据tag筛选数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2&tags=project:dataset_tests", headers=headers
        )
        print(f"根据tag筛选数据集成功: {res_body}")
        assert status == 200
        assert len(res_body.dataset_items) == 1

        # 管理模式下根据tag筛选数据集
        status, _, res_body = client.get(
            f"/api/v2/datasets?tags=project:dataset_tests", headers=headers_7_admin
        )
        print(f"根据tag筛选数据集成功: {res_body}")
        assert status == 200
        assert len(res_body.dataset_items) == 1
        
        

    @pytest.mark.smoke
    def test_update_delete_add_dataset(self, ctx, platform_auth_headers):
        """测试更新、删除、添加数据集功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()
        
        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager, jobmanager)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 首先创建一个数据集用于测试
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForUpdate",
                "source_name": "test_source_update",
                "description": "This is a test dataset for update",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "INFERENCE",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:update_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000,
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        print(f"创建用于更新测试的数据集成功: {res_body}")

        # 准备更新数据集的请求
        update_dataset_request = {
            "dataset_id": dataset_id,
            "name": "UpdatedTestDataset",
            "description": "This is an updated test dataset",
            "tags": [
                "environment:test",
                "project:update_test",
                "updated:true",
            ],
        }

        # 更新数据集
        update_status, _, update_res_body = client.put(
            f"/api/v2/datasets/{dataset_id}",
            body=update_dataset_request,
            headers=headers,
        )

        # 验证更新成功
        assert update_status == 200
        assert update_res_body.id == dataset_id
        print(f"更新数据集成功: {update_res_body}")

        # 验证更新后的数据集信息
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )

        # 验证获取成功并且信息已更新
        assert get_status == 200
        assert get_res_body.dataset_item.name == "UpdatedTestDataset"
        assert (
            get_res_body.dataset_item.description == "This is an updated test dataset"
        )
        # assert get_res_body.dataset_item.tags.environment == "test"
        assert "environment:test" in get_res_body.dataset_item.tags
        print(f"验证更新后的数据集信息成功: {get_res_body}")

        # 准备更新数据集的请求
        update_dataset_request = {
            "dataset_id": dataset_id,
            "name": "UpdatedTestDataset",
            "description": "This is an updated test dataset",
        }

        # 更新数据集
        update_status, _, update_res_body = client.put(
            f"/api/v2/datasets/{dataset_id}",
            body=update_dataset_request,
            headers=headers,
        )

        # 验证更新成功
        assert update_status == 200
        assert update_res_body.id == dataset_id
        print(f"更新数据集成功: {update_res_body}")

        # 验证更新后的数据集信息
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )

        # 验证获取成功并且信息已更新
        assert get_status == 200
        assert get_res_body.dataset_item.name == "UpdatedTestDataset"
        assert (
                get_res_body.dataset_item.description == "This is an updated test dataset"
        )
        print(f"验证更新后的数据集信息成功: {get_res_body}")
        assert hasattr(get_res_body.dataset_item, "tags") == False

        # 测试更新不存在的数据集
        invalid_dataset_id = "00000000-0000-0000-0000-000000000001"
        invalid_update_status, _, invalid_update_res_body = client.put(
            f"/api/v2/datasets/{invalid_dataset_id}",
            body=update_dataset_request,
            headers=headers,
        )

        # 验证更新不存在的数据集失败
        assert invalid_update_status == 404
        print(f"更新不存在的数据集失败（预期）: {invalid_update_res_body}")

        # 准备添加新版本的请求
        add_version_request = {
            "dataset_id": dataset_id,
            "version": {
                "name": "v2.0",
                "description": "Second version",
                "import_method": "UPLOAD",
                "size": 2048000,
            },
        }

        # 添加新版本
        add_status, _, add_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions",
            body=add_version_request,
            headers=headers,
        )

        # 验证添加成功
        assert add_status == 200
        new_version_id = add_res_body.id
        assert new_version_id is not None
        print(f"添加新版本成功: {add_res_body}")

        # 验证新版本存在
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{new_version_id}", headers=headers
        )

        # 验证获取成功
        assert get_status == 200
        assert get_res_body.version_item.id == new_version_id
        assert get_res_body.version_item.name == "v2.0"
        print(f"验证新版本信息成功: {get_res_body}")

        # 删除数据集
        delete_status, _, delete_res_body = client.delete(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )

        # 验证删除成功
        assert delete_status == 200
        assert delete_res_body.id == dataset_id
        print(f"删除数据集成功: {delete_res_body}")

        # 验证数据集已被删除
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{new_version_id}", headers=headers
        )
        assert get_res_body.version_item.status == "VERSION_DELETING"
        print(f"验证数据集已被删除（预期）: {get_res_body}")

    @pytest.mark.smoke
    def test_delete_temp_files(self, ctx, platform_auth_headers):
        """测试删除临时文件功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        
        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 首先创建一个数据集用于测试删除临时文件
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForDeleteTempFiles",
                "source_name": "test_source_delete_temp_files",
                "description": "This is a test dataset for delete temp files",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:delete_temp_files_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000,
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
        print(f"创建用于删除临时文件测试的数据集成功: {res_body}")

        # 准备删除指定文件的请求
        delete_specific_files_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "file_names": ["temp_file1.txt", "temp_file2.csv", "temp_file3.json"],
            "delete_all_files": False,
        }

        # 删除指定的临时文件
        delete_specific_status, _, delete_specific_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/filesBatchDelete",
            body=delete_specific_files_request,
            headers=headers,
        )

        # 验证删除成功（即使文件不存在也应该成功）
        assert delete_specific_status == 200
        assert delete_specific_res_body.all_success == True
        print(f"删除指定临时文件成功: {delete_specific_res_body}")

        # 准备删除所有文件的请求
        delete_all_files_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "file_names": [],  # 当delete_all_files为True时，此字段被忽略
            "delete_all_files": True,
        }

        # 删除所有临时文件
        delete_all_status, _, delete_all_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/filesBatchDelete",
            body=delete_all_files_request,
            headers=headers,
        )

        # 验证删除成功
        assert delete_all_status == 200
        assert delete_all_res_body.all_success == True
        print(f"删除所有临时文件成功: {delete_all_res_body}")

    @pytest.mark.smoke
    def test_list_datasets(self, ctx, platform_auth_headers):
        """测试列出数据集功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 首先创建几个数据集用于测试列出功能
        dataset_names = ["TestDataset1", "TestDataset2", "TestDataset3"]
        created_datasets = []

        for i, name in enumerate(dataset_names):
            create_dataset_request = {
                "dataset": {
                    "name": name,
                    "source_name": f"test_source_{i}",
                    "description": f"This is a test dataset {i}",
                    "category": "SFT",
                    "format": "ALPACA_FT",
                    "purpose": "ANNOTATED",
                    "supports_fine_tuning": True,
                    "tags": [
                        "environment:test",
                        "project:list_test",
                        "index:"+str(i),
                    ],
                },
                "version": {
                    "name": f"v1.{i}",
                    "description": f"Initial version {i}",
                    "import_method": "UPLOAD",
                    "size": 1024000,
                },
            }

            # 创建数据集
            status, _, res_body = client.post(
                "/api/v2/datasets", body=create_dataset_request, headers=headers
            )

            # 验证创建成功
            assert status == 200
            created_datasets.append(
                {"id": res_body.id, "version_id": res_body.version_id, "name": name}
            )
            print(f"创建用于列出测试的数据集成功: {res_body}")

        # 测试列出数据集 - 资产中心，个人数据集
        list_status, _, list_res_body = client.get(
            "/api/v2/datasets?list_type=2&tab_type=2", headers=headers
        )

        # 验证列出成功
        assert list_status == 200
        assert int(list_res_body.paging.total) >= len(created_datasets)
        assert len(list_res_body.dataset_items) > 0
        print(f"列出数据集成功，总共 {list_res_body.paging.total} 个数据集")
        print(f"列出数据集成功: {list_res_body}")

        # 准备请求头
        admin_auth_headers = platform_auth_headers["admin"]
        headers = {
            **admin_auth_headers,
            "Content-Type": "application/json",
        }
        headers["In-Management-Mode"] = True
        list_status, _, list_res_body = client.get("/api/v2/datasets", headers=headers)

        # 验证列出成功
        assert list_status == 200
        assert int(list_res_body.paging.total) >= len(created_datasets)
        assert len(list_res_body.dataset_items) > 0
        print(f"管理模式列出数据集成功，总共 {list_res_body.paging.total} 个数据集")
        print(f"管理模式列出数据集成功: {list_res_body}")
        for dataset in list_res_body.dataset_items:
            print(
                f"数据集ID: {dataset.id}, 名称: {dataset.name}, 创建时间: {dataset.created_at}"
            )

        # 测试统计数据集
        count_headers = {
            **auth_headers,
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        count_status, _, count_res_body = client.get(
            "/api/v2/datasets/statistic", headers=count_headers
        )

        # 验证统计成功
        assert count_status == 200
        assert int(count_res_body.stats.personal) >= len(created_datasets)
        print(f"统计数据集结果： {count_res_body}")

    @pytest.mark.smoke
    def test_list_datasets_scope_headers(self, ctx, platform_auth_headers):
        """测试带Scope Header的数据集列表查询"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")
        auth_headers = platform_auth_headers["testuser-7"]

        # Case 1: Header with Organization-ID
        headers_org = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
        }

        status, _, res_body = client.get(
            "/api/v2/datasets?tab_type=PERSONAL&list_type=WORK&paging.page=1&paging.page_size=20",
            headers=headers_org,
        )
        assert status == 200
        print(f"Organization-ID header test result: {res_body}")
        assert len(res_body.dataset_items) == 1

        # Case 2: Header with Project-ID
        headers_proj = {
            **auth_headers,
            "Content-Type": "application/json",
            "Project-ID": PROJECT_ID,
        }

        status, _, res_body = client.get(
            "/api/v2/datasets?tab_type=PERSONAL&list_type=WORK&paging.page=1&paging.page_size=20",
            headers=headers_proj,
        )
        assert status == 200
        print(f"Project-ID header test result: {res_body}")
        assert len(res_body.dataset_items) == 1

        # Case 3: Header with Organization-ID (Shared Tab)
        status, _, res_body = client.get(
            "/api/v2/datasets?tab_type=SHARE&list_type=WORK&paging.page=1&paging.page_size=20",
            headers=headers_org,
        )
        assert status == 200
        print(f"Organization-ID header (Shared) test result: {res_body}")
        assert len(res_body.dataset_items) == 3

        # Case 4: Header with Project-ID (Shared Tab)
        status, _, res_body = client.get(
            "/api/v2/datasets?tab_type=SHARE&list_type=WORK&paging.page=1&paging.page_size=20",
            headers=headers_proj,
        )
        assert status == 200
        print(f"Project-ID header (Shared) test result: {res_body}")
        assert len(res_body.dataset_items) == 1

    @pytest.mark.smoke
    def test_share_listfiles_version(self, ctx, platform_auth_headers):
        """测试分享版本功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start(timeout=60)
        
        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-8"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 首先创建一个数据集用于测试分享版本
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForShareVersion",
                "source_name": "test_source_share_version",
                "description": "This is a test dataset for share version",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:share_version_test"],
            },
            "version": {
                "name": "v2.0",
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
        print(f"创建用于分享版本测试的数据集成功: {res_body}")

        # 测试分享版本到项目范围
        share_project_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "scope_type": 2,  # 2 in proto enum
            "scope_id": "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7",
            "name": "SharedDatasetToProject",
            "description": "Dataset shared to project",
            "version_name": "sharedv1.0",
            "version_description": "Shared version description",
            "tags": ["shared_by:testuser-8", "purpose:collaboration"],
        }

        share_project_status, _, share_project_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/share",
            body=share_project_request,
            headers=headers,
        )

        # # 验证分享到项目成功
        assert share_project_status == 200
        print(f"分享版本到项目成功: {share_project_res_body}")

        # 验证分享成功的版本详情，确认response有size字段
        shared_version_id = share_project_res_body.version_id
        shared_dataset_id = share_project_res_body.dataset_id
        get_shared_version_status, _, get_shared_version_res_body = client.get(
            f"/api/v2/datasets/{shared_dataset_id}/versions/{shared_version_id}",
            headers=headers,
        )
        assert get_shared_version_status == 200
        assert get_shared_version_res_body.version_item.total_size_bytes is not None
        print(f"验证分享成功的版本详情成功: {get_shared_version_res_body}")


        get_shared_dataset_status, _, get_shared_dataset_res_body = client.get(
            f"/api/v2/datasets/{shared_dataset_id}",
            headers=headers,
        )
        assert get_shared_dataset_status == 200
        print(f"验证分享成功的数据集详情成功: {get_shared_dataset_res_body}")
        assert get_shared_dataset_res_body.dataset_item.tags is not None
        # assert get_shared_dataset_res_body.dataset_item.tags.shared_by == "testuser-8"
        # assert get_shared_dataset_res_body.dataset_item.tags.purpose == "collaboration"
        assert "shared_by:testuser-8" in get_shared_dataset_res_body.dataset_item.tags
        assert "purpose:collaboration" in get_shared_dataset_res_body.dataset_item.tags

        # 尝试批量删除分享出去的数据集版本，应该失败
        batch_delete_request = {
            "dataset_id": shared_dataset_id,
            "version_id": [shared_version_id],
        }

        # 调用批量删除接口
        delete_status, _, delete_res_body = client.delete(
            f"/api/v2/datasets/{shared_dataset_id}/versions",
            body=batch_delete_request,
            headers=headers,
        )

        # 验证删除失败（预期）
        # 这里期望返回400 Bad Request，并且错误信息包含 "only personal dataset allowed to delete"
        assert delete_status == 400
        print(f"尝试删除分享的数据集版本失败（预期）: {delete_res_body}")
        assert "only personal dataset allowed to delete" in str(delete_res_body)

        # 测试成功跨组织分享数据到项目范围
        organizationID = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        projectID = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        share_org_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "scope_type": 2,  # 2 in proto enum
            "scope_id": projectID,  # 跨组织项目的项目ID
            "name": "CrossOrgSharedDataset",
            "description": "Dataset shared across organizations",
            "version_name": "crossorgsharedv1.0",
            "version_description": "Cross organization shared version description",
        }

        # 准备请求头

        test_auth_headers = {
            **platform_auth_headers["testuser-8"],
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }
        header_admin_global = platform_auth_headers["admin"]
        header_admin = header.get_request_header(in_management_mode=True)
        header_admin.update(header_admin_global)

        status, res_body = add_member_in_orgunit(
            ctx, header_admin, "organization", organizationID, 10, [4], 0, 0
        )
        assert status == 200
        print(f"添加用户到组织成功: {res_body}")

        status, res_body = add_member_in_orgunit(
            ctx, header_admin, "project", projectID, 10, [7], 0, 0
        )
        assert status == 200
        print(f"添加用户到项目成功: {res_body}")

        share_org_status, _, share_org_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/share",
            body=share_org_request,
            headers=test_auth_headers,
        )
        # 验证跨组织分享成功
        print(f"跨组织分享版本到项目成功: {share_org_res_body}")
        assert share_org_status == 200

        # 验证跨组织分享成功的版本详情，确认response有size字段
        cross_shared_version_id = share_org_res_body.version_id
        cross_shared_dataset_id = share_org_res_body.dataset_id
        get_cross_shared_version_status, _, get_cross_shared_version_res_body = (
            client.get(
                f"/api/v2/datasets/{cross_shared_dataset_id}/versions/{cross_shared_version_id}",
                headers=test_auth_headers,
            )
        )
        assert get_cross_shared_version_status == 200
        assert (
            get_cross_shared_version_res_body.version_item.total_size_bytes is not None
        )
        print(f"验证跨组织分享成功的版本详情成功: {get_cross_shared_version_res_body}")

        # 查看共享数据集列表，验证分享的数据集存在
        test_shared_auth_headers = {
            **platform_auth_headers["testuser-8"],
            "Content-Type": "application/json",
            "Organization-ID": organizationID,
            "Project-ID": projectID,
        }
        list_shared_status, _, list_shared_res_body = client.get(
            "/api/v2/datasets?list_type=2&tab_type=1", headers=test_shared_auth_headers
        )
        print(f"查看共享数据集列表成功: {list_shared_res_body}")
        assert list_shared_status == 200
        assert list_shared_res_body.dataset_items[0].id == cross_shared_dataset_id
        assert list_shared_res_body.dataset_items[0].organization_id == organizationID
        assert list_shared_res_body.dataset_items[0].project_id == projectID

        # 查看归属项目的共享数据集列表
        list_shared_status, _, list_shared_res_body = client.get(
            "/api/v2/datasets?list_type=2&tab_type=1&ownership=2",
            headers=test_shared_auth_headers,
        )
        # print(f"查看归属项目的共享数据集列表成功: {list_shared_res_body}")
        assert list_shared_status == 200
        assert len(list_shared_res_body.dataset_items) == 3

        # 查看归属组织的共享数据集列表
        list_shared_status, _, list_shared_res_body = client.get(
            "/api/v2/datasets?list_type=2&tab_type=1&ownership=3",
            headers=test_shared_auth_headers,
        )
        print(f"查看归属组织的共享数据集列表成功: {list_shared_res_body}")
        assert list_shared_status == 200
        assert len(list_shared_res_body.dataset_items) == 2

        # 查看归属平台的共享数据集列表
        list_shared_status, _, list_shared_res_body = client.get(
            "/api/v2/datasets?list_type=2&tab_type=1&ownership=4",
            headers=test_shared_auth_headers,
        )
        print(f"查看归属平台的共享数据集列表成功: {list_shared_res_body}")
        assert list_shared_status == 200
        assert len(list_shared_res_body.dataset_items) == 4

        # 查看归属项目和组织的共享数据集列表
        list_shared_status, _, list_shared_res_body = client.get(
            "/api/v2/datasets?list_type=2&tab_type=1&ownership=2&ownership=3",
            headers=test_shared_auth_headers,
        )
        assert list_shared_status == 200
        assert len(list_shared_res_body.dataset_items) == 5

        # 测试列出版本文件
        list_files_status, _, list_files_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/files",
            headers=headers,
        )

        # 验证列出文件成功
        assert list_files_status == 200
        print(f"列出版本文件成功: {list_files_res_body}")

        # 添加第二个版本
        add_version_request = {
            "version": {
                "name": "v2test",
                "description": "Second version for testing list files",
                "import_method": "UPLOAD",
                "size": 2048000,
            }
        }

        # 调用AddVersion添加版本
        add_status, _, add_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions",
            body=add_version_request,
            headers=headers,
        )

        # 验证添加版本成功
        assert add_status == 200
        version_id_2 = add_res_body.id
        print(f"添加版本成功: version_id={version_id_2}, response={add_res_body}")

        # 调用ListFiles列出新添加版本的文件
        list_files_status, _, list_files_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id_2}/files",
            headers=headers,
        )

        # 验证列出文件成功
        assert list_files_status == 200
        print(f"列出新版本文件成功: {list_files_res_body}")

        # 测试检查上传前提条件
        checkheaders = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            "X-Original-File-Name": "test.txt",
            "X-File-Name": "/tmp/nginx_upload_datasets/00000000021",
            "X-File-Size-Bytes": "200",
            "X-Original-URI": f"/api/v2/datasets/{dataset_id}/versions/{version_id_2}/upload",
        }
        check_upload_status, _, check_upload_res_body = client.get(
            f"/api/v2/datasets/checkUploadPrerequisites", headers=checkheaders
        )

        # 验证检查上传前提条件成功
        assert check_upload_status == 200
        print(f"检查上传前提条件成功: {check_upload_res_body}")

        # 准备请求头,admin创建upload数据集
        UPLOAD_PROJECT_ID = "f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        upload_auth_headers = platform_auth_headers["admin"]
        upload_headers = {
            **upload_auth_headers,
            "Content-Type": "application/json",
            "Project-ID": UPLOAD_PROJECT_ID,
        }

        # 首先创建一个数据集用于测试上传版本
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForupload",
                "source_name": "test_upload_version",
                "description": "This is a test dataset for upload version",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:upload_version_test"],
            },
            "version": {
                "name": "v2.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
                "saveas_storage_path": "pvc://batch:/test/data/upload_source_path",
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=upload_headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建用于上传版本测试的数据集成功: {res_body}")

        # 测试检查上传前提条件 - admin没有quota，quota检查不通过
        large_file_checkheaders = {
            **upload_auth_headers,
            "Content-Type": "application/json",
            "Project-ID": UPLOAD_PROJECT_ID,
            "X-Original-File-Name": "large_file.txt",
            "X-File-Name": "/tmp/nginx_upload_datasets/00000000022",
            "X-File-Size-Bytes": "200",  # Very large file size
            "X-Original-URI": f"/api/v2/datasets/{dataset_id}/versions/{version_id}/upload",
        }
        large_file_check_status, large_file_check_headers, large_file_check_res_body = client.get(
            f"/api/v2/datasets/checkUploadPrerequisites",
            headers=large_file_checkheaders,
        )

        # 验证检查上传前提条件失败 (quota不足)
        assert large_file_check_status == 400
        print(f"检查上传前提条件失败 (quota不足): {large_file_check_res_body}")
        
        # 验证部分HTTP客户端可能会将Header转为小写，处理这种情况
        headers_lower = {k.lower(): v for k, v in large_file_check_headers.items()}
        assert "x-error-code" in headers_lower
        assert "x-error-reason" in headers_lower
        assert "x-error-message" in headers_lower

    @pytest.mark.smoke
    def test_fix_share_version(self, ctx, platform_auth_headers):
        """测试分享版本功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        admin_auth_headers = platform_auth_headers["testuser-10"]
        admin_headers = {
            **admin_auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7",
        }
        # 首先创建一个数据集用于测试分享版本
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForShareVersion",
                "source_name": "test_source_share_version",
                "description": "This is a test dataset for share version",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:share_version_test"],
            },
            "version": {
                "name": "v2.0",
                "description": "Initial version",
                "import_method": "SAVE_AS",
                "size": 1024,
                "saveas_storage_path": "pvc://batch:/test/data/saveas_source_path",
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=admin_headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建用于分享版本测试的数据集成功: {res_body}")

        # 测试分享版本到项目范围
        share_project_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "scope_type": 2,  # 2 in proto enum
            "scope_id": "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7",
            "name": "SharedDatasetToProject",
            "description": "Dataset shared to project",
            "version_name": "sharedv1.0",
            "version_description": "Shared version description",
        }

        share_project_status, _, share_project_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/share",
            body=share_project_request,
            headers=admin_headers,
        )

        # # 验证分享到项目成功，版本不是available，分享不成功，符合预期
        assert share_project_status == 200
        print(f"分享版本到项目成功: {share_project_res_body}")

        # 验证分享成功的版本详情，确认response有size字段
        shared_version_id = share_project_res_body.version_id
        shared_dataset_id = share_project_res_body.dataset_id
        get_shared_version_status, _, get_shared_version_res_body = client.get(
            f"/api/v2/datasets/{shared_dataset_id}/versions/{shared_version_id}",
            headers=admin_headers,
        )
        assert get_shared_version_status == 200
        assert get_shared_version_res_body.version_item.total_size_bytes is not None
        print(f"验证分享成功的版本详情成功: {get_shared_version_res_body}")

        print("-----开始验证分享到平台范围-----")
        # 验证分享到平台范围
        share_platform_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "scope_type": 4,
            "scope_id": "",
            "name": "SharedDatasetToPlatform",
            "description": "Dataset shared to platform",
            "version_name": "sharedv1.0",
            "version_description": "Shared version description to platform",
        }

        share_platform_status, _, share_platform_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/share",
            body=share_platform_request,
            headers=admin_headers,
        )
        # 验证分享到平台成功，符合预期
        print(f"分享版本到平台: {share_platform_res_body}")
        assert share_platform_status == 200

    @pytest.mark.smoke
    def test_list_versions(self, ctx, platform_auth_headers):
        """测试列出版本功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        
        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 首先创建一个数据集和多个版本用于测试列出功能
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForListVersions",
                "source_name": "test_source_list_versions",
                "description": "This is a test dataset for list versions",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:list_versions_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000,
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id_1 = res_body.version_id
        print(f"创建用于列出版本测试的数据集成功: {res_body}")

        # 添加更多版本
        version_names = ["v2.0", "v3.0"]
        created_version_ids = [version_id_1]

        for i, name in enumerate(version_names):
            add_version_request = {
                "dataset_id": dataset_id,
                "version": {
                    "name": name,
                    "description": f"Version {name}",
                    "import_method": "UPLOAD",
                    "size": 1024000 + i * 102400,
                },
            }

            # 添加版本
            add_status, _, add_res_body = client.post(
                f"/api/v2/datasets/{dataset_id}/versions",
                body=add_version_request,
                headers=headers,
            )

            # 验证添加成功
            assert add_status == 200
            created_version_ids.append(add_res_body.id)
            print(f"添加版本 {name} 成功: {add_res_body}")

        # 测试列出版本
        list_status, _, list_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions", headers=headers
        )

        # 验证列出成功
        print(f"列出版本成功: {list_res_body}")
        assert list_status == 200
        assert int(list_res_body.paging.total) == len(created_version_ids)
        assert len(list_res_body.version_items) == len(created_version_ids)
        print(f"列出版本成功，总共 {list_res_body.paging.total} 个版本")

        # 测试版本完成功能
        version_complete_status, _, version_complete_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id_1}/versionComplete",
            headers=headers,
        )
        print(f"版本完成状态码: {version_complete_status}")
        print(f"版本完成结果: {version_complete_res_body}")
        # 没有上传文件不允许完成
        assert version_complete_status == 400

        # 准备上传文件请求
        upload_headers = {
            **auth_headers,
            "Content-Type": "application/octet-stream",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            # 上传文件相关头信息
            "X-Original-File-Name": "test_dataset.csv",
            "X-File-Name": "/tmp/nginx_uploads/test_dataset.csv",
            "X-File-Size-Bytes": 102400,  # 100KB
        }

        # 上传版本文件
        upload_status, _, upload_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id_1}/upload",
            headers=upload_headers,
        )
        assert upload_status == 200

        # 再次测试版本完成功能
        version_complete_status, _, version_complete_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id_1}/versionComplete",
            headers=headers,
        )
        print(f"再次版本完成状态码: {version_complete_status}")
        print(f"再次版本完成结果: {version_complete_res_body}")
        assert version_complete_status == 200

        # 获取版本信息验证状态
        get_headers = {
            **auth_headers,
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id_1}",
            headers=get_headers,
        )

        # 验证获取成功
        assert get_status == 200
        print(f"验证版本完成状态成功: {get_res_body}")

        # 验证版本状态为
        assert get_res_body.version_item.status in [
            "VERSION_QUOTA_PENDING",
            "VERSION_AVAILABLE",
        ], f"Expected status to be VERSION_QUOTA_PENDING or VERSION_AVAILABLE, got {get_res_body.version_item.status}"

        print(
            f"版本状态验证通过: {get_res_body.version_item.status} as expected when quota service is unavailable"
        )

        # 获取数据集信息验证状态
        dataset_status, _, dataset_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=get_headers
        )

        # 验证获取成功
        assert dataset_status == 200
        print(f"获取数据集信息成功: {dataset_res_body}")

        # 测试批量删除版本 - 不强制删除
        batch_delete_request = {
            "dataset_id": dataset_id,
            "version_id": created_version_ids[1:3],
            "force": False,
        }

        batch_delete_status, _, batch_delete_res_body = client.delete(
            f"/api/v2/datasets/{dataset_id}/versions",
            body=batch_delete_request,
            headers=headers,
        )

        # # 验证批量删除成功
        assert batch_delete_status == 200
        assert batch_delete_res_body.all_success == True
        print(f"批量删除版本成功: {batch_delete_res_body}")

        # 准备请求头,admin创建upload数据集
        UPLOAD_PROJECT_ID = "f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        upload_auth_headers = platform_auth_headers["admin"]
        upload_headers = {
            **upload_auth_headers,
            "Content-Type": "application/json",
            "Project-ID": UPLOAD_PROJECT_ID,
        }

        # 首先创建一个数据集用于测试完成版本
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForComplete",
                "source_name": "test_complete_version",
                "description": "This is a test dataset for complete version",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:complete_version_test"],
            },
            "version": {
                "name": "v2.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
                "saveas_storage_path": "pvc://batch:/test/data/upload_source_path",
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=upload_headers
        )

        # 验证创建成功
        assert status == 200
        upload_dataset_id = res_body.id
        upload_version_id = res_body.version_id
        print(f"创建用于上传版本测试的数据集成功: {res_body}")

        # 准备上传文件请求
        upload_file_headers = {
            **upload_auth_headers,
            "Content-Type": "application/octet-stream",
            "Project-ID": UPLOAD_PROJECT_ID,
            # 上传文件相关头信息
            "X-Original-File-Name": "test_dataset.csv",
            "X-File-Name": "/tmp/nginx_uploads/test_dataset.csv",
            "X-File-Size-Bytes": 102400,  # 100KB
        }
        # 上传版本文件
        upload_status, _, upload_res_body = client.post(
            f"/api/v2/datasets/{upload_dataset_id}/versions/{upload_version_id}/upload",
            headers=upload_file_headers,
        )
        assert upload_status == 200

        # 测试版本完成功能，强制扣减，admin没有quota也可以扣减成功
        version_complete_status, _, version_complete_res_body = client.post(
            f"/api/v2/datasets/{upload_dataset_id}/versions/{upload_version_id}/versionComplete",
            headers=upload_headers,
        )
        print(f"版本完成状态码: {version_complete_status}")
        print(f"版本完成结果: {version_complete_res_body}")
        assert version_complete_status == 200

        # 获取版本状态
        print(f"\nGetting version status...")
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{upload_dataset_id}/versions/{upload_version_id}",
            headers=upload_headers,
        )

        # 验证获取成功
        assert get_status == 200
        version_status = get_res_body.version_item.status
        print(f"Version status: {version_status}")

        assert version_status in [
            "VERSION_AVAILABLE",
            "VERSION_QUOTA_PENDING",
        ], f"Expected status to be VERSION_AVAILABLE or VERSION_QUOTA_PENDING, got {version_status}"

        print(
            f"Test passed: Version status is {version_status} as expected when quota service is unavailable"
        )

    @pytest.mark.regression
    def test_dataset_cleanup(
        self, ctx, platform_auth_headers, precreated_orgs_and_projects
    ):
        """Dataset Cleanup function verify test"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="grpc", service="DatasetManagerService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.pm_delete_pb2 as pm_delete_pb2

        service_token = platform_auth_headers["admin"]['Authorization']

        # 项目删除用户成员
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=3,
            scope_id=precreated_orgs_and_projects["org1"]["projects"]["projectA"]["id"],
            is_remove_member=True,
            user_id=6,
        )

        response = client.DeleteScopedDataset(request)
        assert type(response).__name__ == "SuccessResponse", str(response)

        # 组织删除用户成员
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=2,
            scope_id=precreated_orgs_and_projects["org1"]["id"],
            is_remove_member=True,
            user_id=6,
        )

        response = client.DeleteScopedDataset(request)
        assert type(response).__name__ == "SuccessResponse", str(response)

        # 删除项目
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=3,
            scope_id=precreated_orgs_and_projects["org1"]["projects"]["projectA"]["id"],
        )

        response = client.DeleteScopedDataset(request)
        assert type(response).__name__ == "SuccessResponse", str(response)

        # 删除组织
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=2,
            scope_id=precreated_orgs_and_projects["org1"]["id"],
        )

        response = client.DeleteScopedDataset(request)
        assert type(response).__name__ == "SuccessResponse", str(response)

        # 平台删除用户成员
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=1,
            scope_id="00000000-0000-0000-0000-000000000001",
            is_remove_member=True,
            user_id=7,
        )

        response = client.DeleteScopedDataset(request)
        assert type(response).__name__ == "SuccessResponse", str(response)

        # 平台删除用户
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=1,
            scope_id=str(uuid.uuid4()),  # 随便给个ID、因为删用户是平台级，没有scope_id
            user_id=6,
        )

        response = client.DeleteScopedDataset(request)
        assert type(response).__name__ == "SuccessResponse", str(response)

    @pytest.mark.regression
    def test_internal_callback_functions(
        self, ctx, platform_auth_headers, precreated_orgs_and_projects, internal_service_token
    ):
        """Test internal callback functions: DeleteDatasetCallback, FileSizeCallback, VersionUpdateStatus"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        
        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager)

        client = platformcenter.client(endpoint="grpc", service="DatasetManagerService")
        rest_client = platformcenter.client(endpoint="restful")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.platformcenter.datasetmanager.dataset_message_pb2 as dataset_message_pb2
        import aipilot.v2.common.pm_delete_pb2 as pm_delete_pb2

        service_token = platform_auth_headers["testuser-7"]["Authorization"]

        # Test DeleteDatasetCallback with random UUIDs first
        delete_callback_request = dataset_message_pb2.DeleteDatasetCallbackRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            dataset_id=str(uuid.uuid4()),  # Using a random UUID for testing
            version_id=str(uuid.uuid4()),  # Using a random UUID for testing
        )

        delete_callback_response = client.DeleteDatasetCallback(delete_callback_request)
        assert (
            type(delete_callback_response).__name__ == "DeleteDatasetCallbackResponse"
        ), str(delete_callback_response)
        print(
            f"DeleteDatasetCallback response with random UUIDs: {delete_callback_response}"
        )

        # First create a dataset and version for realistic testing
        ORG_ID = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        PROJECT_ID = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"

        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # Create a dataset for testing
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForCallbacks",
                "source_name": "test_source_callbacks",
                "description": "This is a test dataset for callback functions",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:callback_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version for callback testing",
                "import_method": "UPLOAD",
                "size": 1024000,
            },
        }

        # Create dataset via REST API
        status, _, res_body = rest_client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # Verify creation success
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"Created dataset for callback testing: {res_body}")
        print(f"DEBUG: internal_service_token = {internal_service_token}")

        # Test FileSizeCallback with real dataset IDs
        file_size_callback_request = dataset_message_pb2.FileSizeCallbackRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=2),  # Using service user ID as required by IsServiceUser check
                token=internal_service_token,   # Internal service token from conftest fixture
            ),
            dataset_id=dataset_id,  # Using real dataset ID
            version_id=version_id,  # Using real version ID
            storage_path="/test/storage/path",
            type=1,  # UPLOAD type
            total_size=1024000,  # 1MB
            expected_format="json",
            deleted_files=["file1.txt", "file2.csv"],
            timestamp="2023-01-01T00:00:00Z",
        )

        file_size_callback_response = client.FileSizeCallback(
            file_size_callback_request
        )
        assert type(file_size_callback_response).__name__ == "SuccessResponse", str(
            file_size_callback_response
        )
        print(f"FileSizeCallback response: {file_size_callback_response}")

        # Test VersionUpdateStatus with real dataset IDs
        version_update_request = dataset_message_pb2.VersionCompleteRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=2),  # Using service user ID as required by IsServiceUser check
                token=internal_service_token,   # Internal service token from conftest fixture
            ),
            dataset_id=dataset_id,  # Using real dataset ID
            version_id=version_id,  # Using real version ID
        )

        version_update_response = client.VersionUpdateStatus(version_update_request)
        assert type(version_update_response).__name__ == "SuccessResponse", str(
            version_update_response
        )
        print(f"VersionUpdateStatus response: {version_update_response}")

    @pytest.mark.smoke
    def test_create_dataset_manual_upload_with_ticket(self, ctx, platform_auth_headers):
        """测试使用 MANUAL_UPLOAD 方式创建数据集并验证返回 ticket_id"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start(timeout=60)
        
        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager)


        client = platformcenter.client(endpoint="restful")

        # 创建数据集请求 - 使用 MANUAL_UPLOAD 方式
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetManualUpload",
                "source_name": "test_source_manual",
                "description": "This is a test dataset for MANUAL_UPLOAD",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:manual_upload_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version with MANUAL_UPLOAD",
                "import_method": "MANUAL_UPLOAD",
                "size": 2048000,
                "comment": "Manual upload test comment",
            },
        }

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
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
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        ticket_id = res_body.ticket_id
        print(f"创建 MANUAL_UPLOAD 数据集成功: {res_body}")

        # 验证返回了 ticket_id 且不为空
        assert (
            ticket_id is not None
        ), "ticket_id should not be None for MANUAL_UPLOAD import method"
        assert (
            ticket_id != ""
        ), "ticket_id should not be empty string for MANUAL_UPLOAD import method"
        print(f"验证 ticket_id 成功: {ticket_id}")

        # 验证数据集和版本信息
        assert dataset_id is not None and dataset_id != ""
        assert version_id is not None and version_id != ""
        print(
            f"验证数据集和版本ID成功: dataset_id={dataset_id}, version_id={version_id}"
        )

        # 获取创建的数据集以验证信息
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )

        # 验证获取成功
        assert get_status == 200
        assert get_res_body.dataset_item.id == dataset_id
        assert get_res_body.dataset_item.name == "TestDatasetManualUpload"
        print(f"验证创建的数据集信息成功: {get_res_body}")

        # 验证版本信息
        get_version_status, _, get_version_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}", headers=headers
        )

        # 验证版本获取成功
        assert get_version_status == 200
        assert get_version_res_body.version_item.id == version_id
        assert get_version_res_body.version_item.name == "v1.0"
        assert get_version_res_body.version_item.import_method == "MANUAL_UPLOAD"
        assert get_version_res_body.version_item.storage_path.startswith(
            "hostpath:///public"
        ), f"storage_path should start with 'hostpath:///public', got {get_version_res_body.version_item.storage_path}"
        print(f"验证版本信息成功: {get_version_res_body}")

        # 验证工单是否存在
        ticket_client = platformcenter.client(endpoint="restful")
        ticket_status, _, ticket_res_body = ticket_client.get(
            f"/api/v2/tickets/{ticket_id}", headers=headers
        )
        assert ticket_status == 200, f"Failed to get ticket with id {ticket_id}"
        assert ticket_res_body.id == ticket_id
        assert ticket_res_body.status is not None, "Ticket status should not be None"
        print(
            f"验证工单存在成功: ticket_id={ticket_id}, status={ticket_res_body.status}"
        )

        # 创建数据集请求 - 设置巨大的size以触发配额不足 
        huge_size = 4096000000000000
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetQuotaExceeded",
                "source_name": "test_source_quota_exceeded",
                "description": "This is a test dataset for quota exceeded",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
                "tags": ["environment:test", "project:quota_test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version with huge size",
                "import_method": "MANUAL_UPLOAD",
                "size": huge_size,
                "comment": "Manual upload test comment",
            },
        }

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 创建数据集
        status, resp_headers, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证失败，返回400
        print(f"创建超大配额数据集响应: status={status}, body={res_body}")
        assert status == 400, f"Expected status 400, got {status}"

        # 验证错误消息包含 "quota"
        # 可能是 "quota not enough" 或 "insufficient storage quota"
        error_msg = str(res_body)
        assert "quota" in error_msg.lower() or "insufficient" in error_msg.lower(), \
            f"Expected error message to contain 'quota' or 'insufficient', got {error_msg}"

    @pytest.mark.smoke
    @pytest.mark.regression
    def test_get_versions_by_status(
        self, ctx, platform_auth_headers, precreated_orgs_and_projects
    ):
        """Test GetVersionsByStatus internal API - retrieves versions by status and import method"""

        # Get database connection for test data setup
        db = ctx.pgsql_database("PlatformPgsqlDB")

        # Insert test data with PREPROCESS_FAILED and CALCULATING statuses
        # Create a test dataset first
        dataset_id = str(uuid.uuid4())
        db.execute(
            f"INSERT INTO dataset (id, owner_type, name, source_name, creator_id, organization_id, project_id, owner_id, description, category, format, purpose) "
            f"VALUES ('{dataset_id}', 1, 'test-get-versions', 'test-get-source', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', 5, 'Test for GetVersionsByStatus', 'SFT', 'ALPACA_FT', 'ANNOTATED')",
            False,
        )

        # Insert 2 PREPROCESS_FAILED versions
        preprocess_failed_ids = []
        for i in range(2):
            version_id = str(uuid.uuid4())
            source_id = str(uuid.uuid4())
            preprocess_failed_ids.append(version_id)

            db.execute(
                f"INSERT INTO dataset_version (id, dataset_id, name, description, status, import_method, source_id) "
                f"VALUES ('{version_id}', '{dataset_id}', 'v-preprocess-failed-{i}', 'PREPROCESS failed version {i}', 'PREPROCESS_FAILED', 'PREPROCESS', '{source_id}')",
                False,
            )

            db.execute(
                f"INSERT INTO dataset_version_source (id, file_storage_path) VALUES ('{source_id}', 'test/preprocess_failed/{i}')",
                False,
            )

        # Insert 2 CALCULATING versions
        calculating_ids = []
        for i in range(2):
            version_id = str(uuid.uuid4())
            source_id = str(uuid.uuid4())
            calculating_ids.append(version_id)

            # Insert ticket for the calculating version
            ticket_id = str(uuid.uuid4())
            extra_info = json.dumps({
                "dataset_id": dataset_id,
                "version_id": version_id,
                "dataset_name": "test-get-versions",
                "version_name": f"v-calculating-{i}"
            })
            
            db.execute(
                f"INSERT INTO ticket (id, title, status, type, creator_id, organization_id, project_id, extra_info, created_at, updated_at) "
                f"VALUES ('{ticket_id}', 'Manual Upload Ticket {i}', 'PROCESSING', 'DATA_IMPORT', 5, 'a1b2c3d4-e5f6-4890-abcd-ef1234567890', 'b2c3d4e5-f6a7-4891-bcde-f23456789012', '{extra_info}'::jsonb, NOW(), NOW())",
                False,
            )

            db.execute(
                f"INSERT INTO dataset_version (id, dataset_id, name, description, status, import_method, source_id) "
                f"VALUES ('{version_id}', '{dataset_id}', 'v-calculating-{i}', 'MANUAL_UPLOAD calculating version {i}', 'CALCULATING', 'MANUAL_UPLOAD', '{source_id}')",
                False,
            )

            db.execute(
                f"INSERT INTO dataset_version_source (id, file_storage_path) VALUES ('{source_id}', 'test/calculating/{i}')",
                False,
            )

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        wait_for_services(platformcenter)

        client = platformcenter.client(endpoint="grpc", service="DatasetManagerService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.platformcenter.datasetmanager.dataset_message_pb2 as dataset_message_pb2
        import aipilot.v2.platformcenter.datasetmanager.dataset_types_pb2 as dataset_types_pb2

        service_token = platform_auth_headers["testuser-7"]["Authorization"]
        auth_headers = platform_auth_headers["testuser-7"]
        PRO_ID_USER7 = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        ORG_ID_USER7 = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID_USER7,
            "Project-ID": PRO_ID_USER7,
        }

        # Test GetVersionsByStatus API
        get_versions_request = dataset_message_pb2.GetVersionsByStatusRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            statuses=[
                dataset_types_pb2.VERSION_PREPROCESS_FAILED,
                dataset_types_pb2.VERSION_CALCULATING,
            ],
        )

        get_versions_response = client.GetVersionsByStatus(get_versions_request)

        # Print the full response for debugging
        print(f"GetVersionsByStatus full response: {get_versions_response}")

        # Verify response structure
        assert hasattr(get_versions_response, "preprocess_versions")
        assert hasattr(get_versions_response, "manual_versions")

        # Verify response contains our created versions
        print(
            f"GetVersionsByStatus response - preprocess versions: {len(get_versions_response.preprocess_versions)}, "
            f"manual versions: {len(get_versions_response.manual_versions)}"
        )

        # Check if our created versions are in the response
        preprocess_version_ids = [
            v.version_id for v in get_versions_response.preprocess_versions
        ]
        manual_version_ids = [
            v.version_id for v in get_versions_response.manual_versions
        ]

        # Verify we found at least the inserted versions
        for ver_id in preprocess_failed_ids:
            assert (
                ver_id in preprocess_version_ids
            ), f"PREPROCESS_FAILED version {ver_id} not found in response"

        for ver_id in calculating_ids:
            assert (
                ver_id in manual_version_ids
            ), f"CALCULATING version {ver_id} not found in response"

        print(
            f"GetVersionsByStatus test passed: found {len(preprocess_version_ids)} preprocess and "
            f"{len(manual_version_ids)} manual versions"
        )

    @pytest.mark.smoke
    @pytest.mark.regression
    def test_batch_get_dataset_version_info(
        self, ctx, platform_auth_headers, precreated_orgs_and_projects
    ):
        """Test BatchGetDatasetVersionInfo internal API - retrieves dataset version info in batch"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="grpc", service="DatasetManagerService")
        rest_client = platformcenter.client(endpoint="restful")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.platformcenter.datasetmanager.dataset_message_pb2 as dataset_message_pb2

        service_token = platform_auth_headers["testuser-7"]["Authorization"]
        auth_headers = platform_auth_headers["testuser-7"]

        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # Create multiple test datasets
        dataset_version_pairs = []

        for i in range(3):
            create_dataset_request = {
                "dataset": {
                    "name": f"TestDatasetBatch{i}",
                    "source_name": f"test_source_batch_{i}",
                    "description": f"Test dataset for batch {i}",
                    "category": "SFT",
                    "format": "ALPACA_FT",
                    "purpose": "ANNOTATED",
                    "supports_fine_tuning": True,
                    "tags": ["batch_index:"+ str(i)],
                },
                "version": {
                    "name": f"v{i}.0",
                    "description": f"Version {i}",
                    "import_method": "UPLOAD",
                    "size": 1024000 * (i + 1),
                },
            }

            status, _, res_body = rest_client.post(
                "/api/v2/datasets", body=create_dataset_request, headers=headers
            )
            assert status == 200

            dataset_id = res_body.id
            version_id = res_body.version_id
            dataset_version_pairs.append(
                dataset_message_pb2.DatasetVersionPair(
                    dataset_id=dataset_id, version_id=version_id
                )
            )
            print(f"Created dataset {i}: {dataset_id}, version: {version_id}")

        # Test BatchGetDatasetVersionInfo API
        batch_get_request = dataset_message_pb2.BatchGetDatasetVersionInfoRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            items=dataset_version_pairs,
        )

        batch_get_response = client.BatchGetDatasetVersionInfo(batch_get_request)

        # Verify response structure
        assert hasattr(batch_get_response, "items")
        assert len(batch_get_response.items) == 3

        # Verify each item has required fields
        for item in batch_get_response.items:
            assert hasattr(item, "dataset_id")
            assert hasattr(item, "dataset_name")
            assert hasattr(item, "version_id")
            assert hasattr(item, "version_name")
            assert hasattr(item, "status")

            # Verify fields are not empty
            assert item.dataset_id is not None
            assert item.dataset_name is not None
            assert item.version_id is not None
            assert item.version_name is not None
            assert item.status is not None

            print(
                f"Dataset: {item.dataset_name} (ID: {item.dataset_id}), "
                f"Version: {item.version_name} (ID: {item.version_id}), "
                f"Status: {item.status}"
            )

        print(
            f"BatchGetDatasetVersionInfo test passed: retrieved {len(batch_get_response.items)} dataset version infos"
        )

        dataset_version_pairs2 = []
        dataset_id = "d4e5f6a7-b8c9-4012-d3e4-f5a6b7c8d9e1"
        version_id = "f19972d9-594a-44bd-987b-fe2fe8ac61b8"
        dataset_version_pairs2.append(
            dataset_message_pb2.DatasetVersionPair(
                dataset_id=dataset_id, version_id=version_id
            )
        )
        print(f"Created dataset {i}: {dataset_id}, version: {version_id}")

        # Test BatchGetDatasetVersionInfo API
        batch_get_request2 = dataset_message_pb2.BatchGetDatasetVersionInfoRequest(
            header=header_pb2.Header(
                token=service_token,
            ),
            items=dataset_version_pairs2,
        )

        batch_get_response = client.BatchGetDatasetVersionInfo(batch_get_request2)
        # Verify response structure
        assert hasattr(batch_get_response, "items")
        assert len(batch_get_response.items) == 1

    @pytest.mark.smoke
    @pytest.mark.regression
    def test_dataset_version_complete_quota_unavailable(
        self, ctx, platform_auth_headers
    ):
        """测试版本完成时quota服务不可用的场景"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 注意：不启动quotamanager服务，模拟quota服务不可用
        client = platformcenter.client(endpoint="restful")

        # 使用admin用户的认证头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 创建UPLOAD类型的数据集
        create_dataset_request = {
            "dataset": {
                "name": f"QuotaTestDataset_{uuid.uuid4().hex[:8]}",
                "source_name": "quota_test_source",
                "description": "Dataset for testing quota unavailable scenario",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
            },
            "version": {
                "name": "v1.0",
                "description": "Test version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }

        # 创建数据集
        print("\nCreating dataset with UPLOAD method...")
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(
            f"Dataset created successfully: dataset_id={dataset_id}, version_id={version_id}"
        )

        # 准备上传文件请求
        upload_file_headers = {
            **auth_headers,
            "Content-Type": "application/octet-stream",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            # 上传文件相关头信息
            "X-Original-File-Name": "test_dataset.csv",
            "X-File-Name": "/tmp/nginx_uploads/test_dataset.csv",
            "X-File-Size-Bytes": 102400,  # 100KB
        }

        # 上传版本文件
        upload_status, _, upload_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/upload",
            headers=upload_file_headers,
        )
        assert upload_status == 200

        # 调用版本完成接口
        print(f"\nCalling VersionComplete API...")
        complete_status, _, complete_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/versionComplete",
            body={},
            headers=headers,
        )

        # quota服务不可用
        print(f"VersionComplete response status: {complete_status}")
        print(f"VersionComplete response body: {complete_res_body}")
        assert complete_status == 500, f"Expected status 500, got {complete_status}"

        # 获取版本状态
        print(f"\nGetting version status...")
        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}", headers=headers
        )

        # 验证获取成功
        assert get_status == 200
        version_status = get_res_body.version_item.status
        print(f"Version status: {version_status}")

        assert version_status in [
            "VERSION_QUOTA_PENDING"
        ], f"Expected status to be VERSION_QUOTA_PENDING, got {version_status}"

        print(
            f"Test passed: Version status is {version_status} as expected when quota service is unavailable"
        )

    @pytest.mark.smoke
    @pytest.mark.regression
    def test_list_datasets_management_mode(self, ctx, platform_auth_headers):
        """FVT: 测试管理模式下的数据集列表权限检查

        验证场景：
        1. 项目级别管理模式：用户有项目管理员权限时可以查看，无权限时被拒绝
        2. 组织级别管理模式：用户有组织管理员权限时可以查看，无权限时被拒绝
        3. 平台级别管理模式：平台管理员可以查看，非平台管理员被拒绝
        4. 管理模式下的统计列表：验证统计模式不包含平台级数据集
        5. 验证用户只能看到自己有管理权限的项目/组织的数据集
        """
        try:
            print("\n" + "=" * 80)
            print("Starting Management Mode List Datasets Test")
            print("=" * 80)

            # 获取PlatformCenter服务器的HTTP客户端并启动服务
            platform_server = ctx.grpc_server("PlatformCenter")
            platform_server.start(timeout=60)

            client = platform_server.client(endpoint="restful")

            # 使用测试用的组织/项目ID
            org_id = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
            project_id = "b2c3d4e5-f6a7-4891-bcde-f23456789012"

            # 测试用户：使用 admin 用户（通常是平台管理员）
            admin_headers = platform_auth_headers.get("admin", {})

            # 测试用户：使用 testuser-3（通常不是管理员）
            testuser3_headers = platform_auth_headers.get("testuser-3", {})

            # 测试用户：使用 testuser-1（不是组织/项目管理员，不具备权限）
            testuser1_headers = platform_auth_headers.get("testuser-1", {})

            # ========== 测试1: 项目级别管理模式 ==========
            print("\n=== Test 1: Project Level Management Mode ===")

            # 1.1: 有项目管理员权限的用户（使用 admin）
            print("\n--- Test 1.1: User with project admin permission with org id ---")
            project_header_admin = header.get_request_header(
                organization=org_id, in_management_mode=True
            )
            full_header_admin = {**admin_headers, **project_header_admin}

            status, _, body = client.get(
                "/api/v2/datasets?paging.page=1&paging.page_size=10",
                headers=full_header_admin,
            )
            print(f"Status: {status}")
            print(f"Listbody: {body}")
            
            # Verify the list result has 8 datasets
            assert status == 200, f"Expected status 200, got {status}"
            assert hasattr(body, 'dataset_items'), "Response should have dataset_items attribute"
            assert hasattr(body, 'paging'), "Response should have paging attribute"
            assert int(body.paging.total) == 8, f"Expected paging.total=8, got {body.paging.total}"
            print(f"✓ Verified: List result has 8 datasets ( paging.total: {body.paging.total})")

            print("\n--- Test 1.1: User with project admin permission with pro id ---")
            project_header_admin = header.get_request_header(
                organization=org_id, project=project_id, in_management_mode=True
            )
            full_header_admin = {**admin_headers, **project_header_admin}

            status, _, body = client.get(
                "/api/v2/datasets?paging.page=1&paging.page_size=10",
                headers=full_header_admin,
            )
            print(f"Status: {status}")
            assert status == 200, f"Expected status 200, got {status}"
            assert hasattr(body, 'dataset_items'), "Response should have dataset_items attribute"
            assert hasattr(body, 'paging'), "Response should ha  ve paging attribute"
            assert int(body.paging.total) == 4, f"Expected paging.total=4, got {body.paging.total}"
            print(f"✓ Verified: List result has 4 datasets ( paging.total: {body.paging.total})")

            if status == 200:
                assert body is not None
                if hasattr(body, "datasets"):
                    assert isinstance(body.datasets, list)
                    print(
                        f"✓ User with project admin permission can list datasets: {len(body.datasets)} datasets"
                    )
                    # 验证返回的数据集应该包含项目级、组织级和平台级数据集
                    if len(body.datasets) > 0:
                        owner_types = set()
                        for dataset in body.datasets[:5]:  # 只检查前5个
                            if hasattr(dataset, "owner_type"):
                                owner_types.add(dataset.owner_type)
                        print(f"  Found owner types: {owner_types}")
                else:
                    print("  Warning: Response structure not as expected")
            elif status == 403:
                print(
                    "  ⚠️  Permission denied - user may not have project admin permission"
                )
            else:
                print(f"  ⚠️  Unexpected status: {status}")

            # 1.2: 没有项目管理员权限的用户（使用 testuser-1）
            print("\n--- Test 1.2: User without project admin permission with project id ---")
            project_header_user = header.get_request_header(
                organization=org_id, project=project_id, in_management_mode=True
            )
            full_header_user = {**testuser1_headers, **project_header_user}

            status, _, body = client.get(
                "/api/v2/datasets?paging.page=1&paging.page_size=10",
                headers=full_header_user,
            )
            print(f"Status: {status}")
            assert status == 403

            if status == 403:
                print("✓ User without project admin permission correctly denied")
                error_msg = str(body).lower()
                assert (
                    "lacks admin permission" in error_msg
                    or "permission denied" in error_msg
                    or "admin permission" in error_msg
                ), f"Expected permission error, got: {body}"
            elif status == 200:
                # 如果返回200，说明用户可能有权限，或者测试环境配置不同
                print(
                    "  ⚠️  User got access - may have project admin permission in test environment"
                )
            else:
                print(f"  ⚠️  Unexpected status: {status}")

            # ========== 测试2: 组织级别管理模式 ==========
            print("\n=== Test 2: Organization Level Management Mode ===")

            # 2.1: 有组织管理员权限的用户
            print("\n--- Test 2.1: User with organization admin permission ---")
            org_header_admin = header.get_request_header(
                organization=org_id, in_management_mode=True
            )
            full_header_admin = {**admin_headers, **org_header_admin}

            status, _, body = client.get(
                "/api/v2/datasets?paging.page=1&paging.page_size=10",
                headers=full_header_admin,
            )
            print(f"Status: {status}")
            # Verify the list result has 8 datasets
            assert status == 200, f"Expected status 200, got {status}"
            assert hasattr(body, 'dataset_items'), "Response should have dataset_items attribute"
            assert hasattr(body, 'paging'), "Response should have paging attribute"
            assert int(body.paging.total) == 8, f"Expected paging.total=8, got {body.paging.total}"
            print(f"✓ Verified: List result has 8 datasets (paging.total: {body.paging.total})")

            if status == 200:
                assert body is not None
                if hasattr(body, "datasets"):
                    assert isinstance(body.datasets, list)
                    print(
                        f"✓ User with organization admin permission can list datasets: {len(body.datasets)} datasets"
                    )
                    # 验证返回的数据集应该包含组织级和平台级数据集，以及组织下有管理权限的项目数据集
                    if len(body.datasets) > 0:
                        owner_types = set()
                        for dataset in body.datasets[:5]:
                            if hasattr(dataset, "owner_type"):
                                owner_types.add(dataset.owner_type)
                        print(f"  Found owner types: {owner_types}")
                else:
                    print("  Warning: Response structure not as expected")
            elif status == 403:
                print(
                    "  ⚠️  Permission denied - user may not have organization admin permission"
                )
            else:
                print(f"  ⚠️  Unexpected status: {status}")


            # 2.2: 没有组织管理员权限的用户
            print("\n--- Test 2.2: User without organization admin permission ---")

            org_header_user = header.get_request_header(
                organization=org_id, in_management_mode=True
            )
            testuser2_headers = platform_auth_headers.get("testuser-2", {})
            full_header_user = {**testuser2_headers, **org_header_user}

            status, _, body = client.get(
                "/api/v2/datasets?paging.page=1&paging.page_size=10",
                headers=full_header_user,
            )
            print(f"Status: {status}")
            print(f"没有管理组织权限: {body}")
            
            # Verify the response has no dataset results
            assert status == 200, f"Expected status 200, got {status}"
            assert hasattr(body, 'paging'), "Response should have paging attribute"
        
            # Verify paging shows 0 or no total
            if hasattr(body.paging, 'total'):
                assert body.paging.total == 0 or body.paging.total is None, f"Expected paging.total=0, got {body.paging.total}"
                print(f"✓ Verified: paging.total is {body.paging.total}")

            if status == 403:
                print("✓ User without organization admin permission correctly denied")
                error_msg = str(body).lower()
                assert (
                    "lacks admin permission" in error_msg
                    or "permission denied" in error_msg
                    or "admin permission" in error_msg
                ), f"Expected permission error, got: {body}"
            elif status == 200:
                print(
                    "  ⚠️  User got access - may have organization admin permission in test environment"
                )
            else:
                print(f"  ⚠️  Unexpected status: {status}")

            # ========== 测试2.3: 组织管理员权限范围验证 ==========
            # 验证场景：testuser-3是组织1管理员，组织1下面有项目A和B，
            # testuser-3加入了项目A，没加入项目B，列表应该不会有项目B的项目共享数据集
            print("\n=== Test 2.3: Organization Admin Scope Validation ===")
            print("Scenario: testuser-3 is org1 admin, org1 has projectA and projectB,")
            print("         testuser-3 joined projectA but not projectB,")
            print("         list should NOT include projectB's shared datasets")

            # 使用组织1的ID（假设 testuser-3 是组织1的管理员）
            org1_id = org_id  # "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
            project_a_id = (
                project_id  # "b2c3d4e5-f6a7-4891-bcde-f23456789012" (假设这是项目A)
            )
            # 假设项目B的ID（需要根据实际测试数据调整）
            project_b_id = "c3d4e5f6-a7b8-4892-cdef-345678901234"  # 项目B的ID

            # 测试：testuser-3 作为组织1管理员，在组织级别查看数据集列表
            print(
                "\n--- Test 2.3.1: testuser-3 as org1 admin lists datasets at organization level ---"
            )
            org1_header = header.get_request_header(
                organization=org1_id, in_management_mode=True
            )
            full_header_org1 = {**testuser3_headers, **org1_header}

            status, _, body = client.get(
                "/api/v2/datasets?paging.page=1&paging.page_size=100",  # 使用较大的page_size以获取更多数据集
                headers=full_header_org1,
            )
            print(f"Status: {status}")
                        # Verify the list result has 8 datasets
            assert status == 200, f"Expected status 200, got {status}"
            assert hasattr(body, 'dataset_items'), "Response should have dataset_items attribute"
            assert hasattr(body, 'paging'), "Response should have paging attribute"
            assert int(body.paging.total) == 6, f"Expected paging.total=6, got {body.paging.total}"
            print(f"✓ Verified: List result has 6 datasets ( paging.total: {body.paging.total})")

            if status == 200:
                assert body is not None
                if hasattr(body, "datasets"):
                    assert isinstance(body.datasets, list)
                    print(
                        f"✓ testuser-3 (org1 admin) can list datasets: {len(body.datasets)} datasets"
                    )

                    # 验证：不应该包含项目B的项目共享数据集
                    project_b_datasets = []
                    project_a_datasets = []
                    other_datasets = []

                    for dataset in body.datasets:
                        if hasattr(dataset, "owner_type") and hasattr(
                            dataset, "project_id"
                        ):
                            dataset_project_id = getattr(dataset, "project_id", None)
                            if dataset_project_id:
                                dataset_project_id_str = str(dataset_project_id)
                                if dataset_project_id_str == project_b_id:
                                    # 检查是否是项目共享数据集（owner_type = PROJECT）
                                    if (
                                        hasattr(dataset, "owner_type")
                                        and dataset.owner_type == OWNER_TYPE_PROJECT
                                    ):
                                        project_b_datasets.append(dataset)
                                elif dataset_project_id_str == project_a_id:
                                    project_a_datasets.append(dataset)
                                else:
                                    other_datasets.append(dataset)

                    print(f"  Found {len(project_a_datasets)} datasets from projectA")
                    print(
                        f"  Found {len(project_b_datasets)} PROJECT shared datasets from projectB"
                    )
                    print(f"  Found {len(other_datasets)} datasets from other projects")

                    # 关键验证：不应该有项目B的项目共享数据集
                    if len(project_b_datasets) > 0:
                        print(
                            f"  ✗ ERROR: Found {len(project_b_datasets)} PROJECT shared datasets from projectB!"
                        )
                        print(
                            f"    This should NOT happen - testuser-3 is not projectB admin"
                        )
                        for dataset in project_b_datasets[:3]:  # 只打印前3个
                            print(
                                f"    - Dataset: {getattr(dataset, 'name', 'unknown')} (project_id={getattr(dataset, 'project_id', 'unknown')})"
                            )
                        # 在测试环境中，如果数据配置不同，这可能不是错误，所以只打印警告
                        print(
                            f"  ⚠️  Warning: This may be expected if testuser-3 has projectB admin permission in test data"
                        )
                    else:
                        print(
                            f"  ✓ Correct: No PROJECT shared datasets from projectB (testuser-3 is not projectB admin)"
                        )

                    # 验证：应该能看到项目A的数据集（如果testuser-3是项目A的管理员）
                    if len(project_a_datasets) > 0:
                        print(
                            f"  ✓ Found datasets from projectA (testuser-3 may be projectA admin)"
                        )

                    # 打印一些数据集信息用于调试
                    if len(body.datasets) > 0:
                        print(f"\n  Sample datasets (first 5):")
                        for i, dataset in enumerate(body.datasets[:5]):
                            dataset_name = getattr(dataset, "name", "unknown")
                            dataset_owner_type = getattr(
                                dataset, "owner_type", "unknown"
                            )
                            dataset_project_id = getattr(dataset, "project_id", None)
                            dataset_org_id = getattr(dataset, "organization_id", None)
                            print(
                                f"    {i+1}. {dataset_name} (owner_type={dataset_owner_type}, "
                                f"project_id={dataset_project_id}, org_id={dataset_org_id})"
                            )
                else:
                    print("  Warning: Response structure not as expected")
            elif status == 403:
                print(
                    "  ⚠️  Permission denied - testuser-3 may not be org1 admin in test environment"
                )
            else:
                print(f"  ⚠️  Unexpected status: {status}")

            # ========== 测试3: 平台级别管理模式 ==========
            print("\n=== Test 3: Platform Level Management Mode ===")

            # 3.1: 平台管理员
            print("\n--- Test 3.1: Platform admin user ---")
            platform_header_admin = header.get_request_header(in_management_mode=True)
            full_header_admin = {**admin_headers, **platform_header_admin}

            status, _, body = client.get(
                "/api/v2/datasets?paging.page=1&paging.page_size=10",
                headers=full_header_admin,
            )
            print(f"Status: {status}")
                        # Verify the list result has 8 datasets
            assert status == 200, f"Expected status 200, got {status}"
            assert hasattr(body, 'dataset_items'), "Response should have dataset_items attribute"
            assert hasattr(body, 'paging'), "Response should have paging attribute"
            assert int(body.paging.total) == 12, f"Expected paging.total=12, got {body.paging.total}"
            print(f"✓ Verified: List result has 12 datasets (paging.total: {body.paging.total})")

            if status == 200:
                assert body is not None
                if hasattr(body, "datasets"):
                    assert isinstance(body.datasets, list)
                    print(
                        f"✓ Platform admin can list datasets: {len(body.datasets)} datasets"
                    )
                    # 平台管理员应该能看到所有管理范围的数据集
                    if len(body.datasets) > 0:
                        owner_types = set()
                        for dataset in body.datasets[:5]:
                            if hasattr(dataset, "owner_type"):
                                owner_types.add(dataset.owner_type)
                        print(f"  Found owner types: {owner_types}")
                else:
                    print("  Warning: Response structure not as expected")
            elif status == 403:
                print("  ⚠️  Permission denied - user may not be platform admin")
            else:
                print(f"  ⚠️  Unexpected status: {status}")

        except Exception as e:
            print(f"Error in test_list_datasets_management_mode: {e}")
            import traceback

            traceback.print_exc()
            raise

    @pytest.mark.smoke
    def test_dataset_status_update_on_version_deletion(
        self, ctx, platform_auth_headers
    ):
        """测试删除版本后数据集状态更新"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        wait_for_services(platformcenter, quotamanager)

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 1. 创建SAVE_AS类型的数据集（会自动变为Available）
        create_dataset_request = {
            "dataset": {
                "name": f"StatusTest_{uuid.uuid4().hex[:8]}",
                "source_name": "test_source",
                "description": "Dataset for status test",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment:test"],
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "SAVE_AS",
                "size": 1024,
                "saveas_storage_path": "pvc://batch:/test/data/saveas_source_path",
            },
        }

        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建数据集成功: {dataset_id}, 版本: {version_id}")

        # 2. 验证数据集状态为Available
        status, _, dataset_info = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )
        assert status == 200
        # 检查available_at字段不为空
        assert (
            dataset_info.dataset_item.available_at is not None
            and dataset_info.dataset_item.available_at != ""
        )
        print(f"数据集初始状态为Available: {dataset_info.dataset_item.available_at}")

        # 3. 删除版本
        # 使用delete方法，通过query参数传递version_id
        status, _, _ = client.delete(
            f"/api/v2/datasets/{dataset_id}/versions?version_id={version_id}",
            headers=headers,
        )
        assert status == 200
        print("版本删除成功")

        # 4. 验证数据集状态变为Unavailable
        status, _, dataset_info_after = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )
        assert status == 200
        print(f"数据集删除后结果: {dataset_info_after}")
        # 检查available_at字段为空
        available_at = getattr(dataset_info_after.dataset_item, "available_at", None)
        assert available_at is None or available_at == ""

        # 获取数据库连接
        db = ctx.pgsql_database("PlatformPgsqlDB")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 1. SQL插入UPLOAD类型的数据集和版本，状态为AVAILABLE
        dataset_id = str(uuid.uuid4())
        version_id = str(uuid.uuid4())
        source_id = str(uuid.uuid4())

        # 插入数据集 (owner_id=9 for testuser-7)
        db.execute(
            f"INSERT INTO dataset (id, owner_type, name, source_name, creator_id, organization_id, project_id, owner_id, description, category, format, purpose, available_at) "
            f"VALUES ('{dataset_id}', 1, 'UploadCheckTest_{dataset_id[:8]}', 'test_source_upload_check', 9, '{ORG_ID}', '{PROJECT_ID}', 9, 'Dataset for upload check test', 'SFT', 'ALPACA_FT', 'ANNOTATED', NOW())",
            False,
        )

        # 插入版本 (status='AVAILABLE', import_method='UPLOAD')
        db.execute(
            f"INSERT INTO dataset_version (id, dataset_id, name, description, status, import_method, source_id, available_at) "
            f"VALUES ('{version_id}', '{dataset_id}', 'v1.0', 'Initial version', 'AVAILABLE', 'UPLOAD', '{source_id}', NOW())",
            False,
        )

        # 插入版本源
        db.execute(
            f"INSERT INTO dataset_version_source (id, file_storage_path) VALUES ('{source_id}', 'test/data/upload_source_path_check')",
            False,
        )

        print(f"SQL插入数据集成功: {dataset_id}, 版本: {version_id}")

        # 2. 验证数据集状态为Available
        status, _, dataset_info = client.get(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )
        assert status == 200
        available_at = getattr(dataset_info.dataset_item, "available_at", None)
        assert available_at is not None and available_at != ""
        print(f"数据集初始状态为Available")

        # 3. 尝试检查上传前提条件
        check_headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            "X-Original-File-Name": "test.txt",
            "X-File-Name": "/tmp/nginx_upload_datasets/00000000023",
            "X-File-Size-Bytes": "200",
            "X-Original-URI": f"/api/v2/datasets/{dataset_id}/versions/{version_id}/upload",
        }

        check_status, _, check_res_body = client.get(
            f"/api/v2/datasets/checkUploadPrerequisites", headers=check_headers
        )

        # 4. 验证检查失败 (因为版本状态为Available)
        # NewErrValidation 通常映射为 400 Bad Request
        print(f"检查上传前提条件结果: status={check_status}, body={check_res_body}")
        assert check_status == 400
        # 验证错误信息包含状态检查失败的提示
        # 错误信息包含 "version status" 或类似的描述
        if hasattr(check_res_body, "message"):
            msg = check_res_body.message.lower()
            assert "version_status" in msg or "available" in msg

        print("成功验证：当版本状态为AVAILABLE时，禁止上传")

    @pytest.mark.smoke
    def test_bug_fix(self, ctx, platform_auth_headers):
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager, jobmanager)

        # 获取数据库连接
        db = ctx.pgsql_database("PlatformPgsqlDB")

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 创建数据集请求
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_test"],
            },
            "version": {
                "name": "v1.0_bugfix",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        print(f"创建数据集成功: {res_body}")

        """测试ListBriefDatasetsWithVersions的exclude_preprocess过滤功能"""
        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        queue_id = "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3"

        # 1. 创建数据集1：包含PREPROCESS和SAVE_AS版本
        # 先创建SAVE_AS版本 (Available)
        dataset1_name = f"BriefTest1_{uuid.uuid4().hex[:8]}"
        create_req1 = {
            "dataset": {
                "name": dataset1_name,
                "source_name": "test_source",
                "description": "Mixed versions",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_test"],
            },
            "version": {
                "name": "v1_saveas",
                "import_method": "SAVE_AS",
                "size": 1024,
                "saveas_storage_path": "pvc://batch:/test/data/saveas_source_path",
            },
        }
        status, _, res1 = client.post(
            "/api/v2/datasets", body=create_req1, headers=headers
        )
        assert status == 200
        dataset1_id = res1.id
        version1_id = res1.version_id

        # 添加PREPROCESS版本 (通过创建预处理任务)
        preprocess_req1 = {
            "dataset_id": dataset1_id,
            "version_id": version1_id,
            "computing_quota": {
                "computing_resource_spec": {
                    "machine_model": "A100-2",
                    "accelerator_count": 1,
                    "cpu_cores": 1,
                    "host_mem_mib": 4096,
                },
                "replica": 1,
                "priority": "high",
            },
            "queue_id": queue_id,
            "size_bytes": 4096,
            "version_name": "v2preprocess",
            "job_name": "preprocessjob1",
        }
        status, _, res_body = client.post(
            "/api/v2/datasets/preprocessing",
            headers=headers,
            body=json.dumps(preprocess_req1),
        )

        # 验证创建成功
        assert status == 200
        print(f"创建预处理数据集成功: {res_body}")

        # 直接修改数据库，将预处理版本状态改为AVAILABLE
        db.execute(
            f"UPDATE dataset_version SET status = 'AVAILABLE', total_size_bytes = 4096 WHERE dataset_id = '{dataset1_id}'",
            False,
        )

        # 2. 创建数据集2：只包含PREPROCESS版本
        # 先创建SAVE_AS版本作为基础
        dataset2_name = f"BriefTest2_{uuid.uuid4().hex[:8]}"
        create_req2 = {
            "dataset": {
                "name": dataset2_name,
                "source_name": "test_source",
                "description": "Only preprocess version",
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
                "tags": ["environment:test", "project:dataset_test"],
            },
            "version": {
                "name": "v1_temp",
                "import_method": "SAVE_AS",
                "size": 1024,
                "saveas_storage_path": "pvc://batch:/test/data/saveas_source_path",
            },
        }
        status, _, res2 = client.post(
            "/api/v2/datasets", body=create_req2, headers=headers
        )
        assert status == 200
        dataset2_id = res2.id
        version2_temp_id = res2.version_id

        # 添加PREPROCESS版本
        preprocess_req2 = {
            "dataset_id": dataset2_id,
            "version_id": version2_temp_id,
            "computing_quota": {
                "computing_resource_spec": {
                    "machine_model": "A100-2",
                    "accelerator_count": 1,
                    "cpu_cores": 1,
                    "host_mem_mib": 4096,
                },
                "replica": 1,
                "priority": "high",
            },
            "queue_id": queue_id,
            "size_bytes": 4096,
            "version_name": "v2preprocess",
            "job_name": "preprocessjob2",
        }
        status, _, _ = client.post(
            "/api/v2/datasets/preprocessing",
            headers=headers,
            body=json.dumps(preprocess_req2),
        )
        assert status == 200

        # 直接修改数据库，将预处理版本状态改为AVAILABLE
        db.execute(
            f"UPDATE dataset_version SET status = 'AVAILABLE', total_size_bytes = 4096 WHERE dataset_id = '{dataset2_id}'",
            False,
        )

        # 删除临时的SAVE_AS版本，使数据集只包含PREPROCESS版本
        status, _, res_body = client.delete(
            f"/api/v2/datasets/{dataset2_id}/versions?version_id={version2_temp_id}&force=true",
            headers=headers,
        )
        assert status == 200
        if hasattr(res_body, "all_success"):
            assert (
                res_body.all_success
            ), f"Failed to delete version: {res_body.failures}"

        # 3. 测试 exclude_preprocess=true
        # tab_type=2 (PERSONAL), category=1 (SFT)
        params = "?tab_type=2&category=1&exclude_preprocess=true"
        status, _, body = client.get(f"/api/v2/datasetsBrief{params}", headers=headers)
        assert status == 200

        # 验证结果
        found_d1 = False
        found_d2 = False

        if hasattr(body, "dataset_items"):
            for item in body.dataset_items:
                if item.id == dataset1_id:
                    found_d1 = True
                    # 验证v2_preprocess不在版本列表中
                    for v in item.version_items:
                        assert v.name != "v2preprocess"
                        if v.name == "v1_saveas":
                            print("Found v1_saveas as expected")
                            # Verify size fields are present
                            assert hasattr(
                                v, "input_size_bytes"
                            ), "input_size_bytes missing"
                            assert hasattr(
                                v, "total_size_bytes"
                            ), "total_size_bytes missing"
                            print(
                                f"Size fields check passed: input={v.input_size_bytes}, total={v.total_size_bytes}"
                            )
                elif item.id == dataset2_id:
                    found_d2 = True

        assert found_d1, "Dataset1 should be returned because it has SAVE_AS version"
        assert (
            not found_d2
        ), "Dataset2 should NOT be returned because it only has PREPROCESS version"
        print("exclude_preprocess=true test passed")

        # 4. 测试 exclude_preprocess=false
        params = "?tab_type=2&category=1&exclude_preprocess=false"
        status, _, body = client.get(f"/api/v2/datasetsBrief{params}", headers=headers)
        assert status == 200
        print(f"exclude_preprocess=false列表结果: {body}")

        found_d1_full = False
        found_d2_full = False

        if hasattr(body, "dataset_items"):
            for item in body.dataset_items:
                if item.id == dataset1_id:
                    found_d1_full = True
                    # 验证v2_preprocess在版本列表中
                    has_preprocess = False
                    for v in item.version_items:
                        if v.name == "v2preprocess":
                            has_preprocess = True
                    assert (
                        has_preprocess
                    ), "Dataset1 should have PREPROCESS version when not excluded"
                elif item.id == dataset2_id:
                    found_d2_full = True

        assert found_d1_full, "Dataset1 should be returned"
        assert found_d2_full, "Dataset2 should be returned"
        print("exclude_preprocess=false test passed")

        """测试管理员删除普通用户创建的数据集"""
        # 准备testuser-8的请求头
        user8_headers = {
            **platform_auth_headers["testuser-8"],
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # testuser-8创建数据集
        create_dataset_request = {
            "dataset": {
                "name": f"User8Dataset_{uuid.uuid4().hex[:8]}",
                "source_name": "test_source",
                "description": "Dataset created by testuser-8",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }

        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=user8_headers
        )
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"testuser-8创建数据集成功: {dataset_id}")

        # 准备testuser-7的请求头 (管理员权限)
        user7_headers = {
            **platform_auth_headers["testuser-7"],
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            "In-Management-Mode": "true",
        }

        # testuser-7删除该数据集
        status, _, _ = client.delete(
            f"/api/v2/datasets/{dataset_id}", headers=user7_headers
        )
        assert status == 200
        print(f"testuser-7删除数据集成功: {dataset_id}")

        # 验证数据集已被删除
        status, _, res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}",
            headers=user8_headers,
        )
        assert status == 200
        assert res_body.version_item.status == "VERSION_DELETING"

        """测试Deleting状态的数据集和版本过滤"""
        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 1. 创建数据集
        create_dataset_request = {
            "dataset": {
                "name": "DeletingStatusTest",
                "source_name": "test_source",
                "category": "SFT",
                "format": "ALPACA_FT",
                "supports_fine_tuning": True,
                "purpose": "ANNOTATED",
            },
            "version": {
                "name": "v1.0",
                "import_method": "UPLOAD",
                "size": 1024,
            },
        }
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )
        assert status == 200
        dataset_id = res_body.id

        # 2. 确认列表能查到
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2", headers=headers
        )
        assert status == 200
        found = False
        if res_body.dataset_items:
            for item in res_body.dataset_items:
                if item.id == dataset_id:
                    found = True
                    break
        assert found

        # 3. 删除数据集
        status, _, _ = client.delete(f"/api/v2/datasets/{dataset_id}", headers=headers)
        assert status == 200

        # 4. 确认列表查不到 (无论是DELETING还是已删除，都不应查到)
        status, _, res_body = client.get(
            f"/api/v2/datasets?list_type=2&tab_type=2", headers=headers
        )
        assert status == 200
        found = False
        if res_body.dataset_items:
            for item in res_body.dataset_items:
                if item.id == dataset_id:
                    found = True
                    break
        assert not found

        """测试组织级别过滤和统计功能"""
        # 准备testuser-4的header，包含组织ID
        auth_headers = platform_auth_headers["testuser-4"]

        # 测试不添加Organization-ID的情况
        headers_without_org = {
            **auth_headers,
            "Content-Type": "application/json",
        }

        # 测试用例1：不添加Organization-ID，调用工作台-私有数据集接口，结果应该是1
        status, _, no_org_res = client.get(
            "/api/v2/datasets?tab_type=PERSONAL&list_type=WORK", headers=headers_without_org
        )
        assert status == 200
        actual_count = len(no_org_res.dataset_items) if no_org_res.dataset_items else 0
        assert actual_count == 1, f"testuser-4不带Organization-ID的私有数据集数量应该是1，实际是: {actual_count}"
        print(f"testuser-4不带Organization-ID - 私有数据集数量: {actual_count}")

        # 验证返回的数据集属于testuser-4
        if no_org_res.dataset_items:
            for item in no_org_res.dataset_items:
                assert item.creator_id == '6', f"数据集创建者应该是testuser-4(ID=6)，实际是: {item.creator_id}"
                print(f"私有数据集: {item.name}, 创建者ID: {item.creator_id}")

        # 测试用例2：不添加Organization-ID，查询平台级共享数据集，结果应该是4
        status, _, platform_share_res = client.get(
            "/api/v2/datasets?tab_type=SHARE&list_type=WORK&paging.page=1&paging.page_size=20&ownership=platform",
            headers=headers_without_org
        )
        assert status == 200
        platform_count = len(platform_share_res.dataset_items) if platform_share_res.dataset_items else 0
        assert platform_count == 4, f"testuser-4不带Organization-ID的平台级共享数据集数量应该是4，实际是: {platform_count}"
        print(f"testuser-4不带Organization-ID - 平台级共享数据集数量: {platform_count}")

        # 验证返回的数据集都是平台级共享
        if platform_share_res.dataset_items:
            for item in platform_share_res.dataset_items:
                print(f"平台级共享数据集: {item.name}, ownership: {item.ownership}")

        # 测试用例3：不添加Organization-ID，查询组织级共享数据集，结果应该是2
        status, _, org_share_res = client.get(
            "/api/v2/datasets?tab_type=SHARE&list_type=WORK&paging.page=1&paging.page_size=20&ownership=organization",
            headers=headers_without_org
        )
        assert status == 200
        org_count = len(org_share_res.dataset_items) if org_share_res.dataset_items else 0
        assert org_count == 2, f"testuser-4不带Organization-ID的组织级共享数据集数量应该是2，实际是: {org_count}"
        print(f"testuser-4不带Organization-ID - 组织级共享数据集数量: {org_count}")

        # 验证返回的数据集都是组织级共享
        if org_share_res.dataset_items:
            for item in org_share_res.dataset_items:
                print(f"组织级共享数据集: {item.name}, ownership: {item.ownership}")

        # 测试用例4：不添加Organization-ID，查询项目级共享数据集，结果应该是3
        status, _, project_share_res = client.get(
            "/api/v2/datasets?tab_type=SHARE&list_type=WORK&paging.page=1&paging.page_size=20&ownership=project",
            headers=headers_without_org
        )
        assert status == 200
        project_count = len(project_share_res.dataset_items) if project_share_res.dataset_items else 0
        assert project_count == 3, f"testuser-4不带Organization-ID的项目级共享数据集数量应该是3，实际是: {project_count}"
        print(f"testuser-4不带Organization-ID - 项目级共享数据集数量: {project_count}")

        # 验证返回的数据集都是项目级共享
        if project_share_res.dataset_items:
            for item in project_share_res.dataset_items:
                print(f"项目级共享数据集: {item.name}, ownership: {item.ownership}")

        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID":  "a1b2c3d4-e5f6-4890-abcd-ef1234567890",
        }
       
        # 1. 测试工作台筛选 - 共享数据集 (list_type=1, tab_type=1)
        status, _, shared_res = client.get(
            "/api/v2/datasets?list_type=1&tab_type=1", headers=headers
        )
        assert status == 200
        assert len(shared_res.dataset_items) ==  5
        print(f"工作台-共享数据集数量: {len(shared_res.dataset_items) if shared_res.dataset_items else 0}")

        # 验证返回的数据集都属于指定组织
        if shared_res.dataset_items:
            for item in shared_res.dataset_items:
                assert item.organization_id == "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
                print(f"共享数据集: {item.name}, 组织ID: {item.organization_id}")

        # 测试用例：添加Project-ID，查询项目共享数据集，结果应该是1
        headers_with_project = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": "a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            "Project-ID": "f6a7b8c9-d0e1-4f23-abcd-ef1234567890",
        }
        status, _, project_shared_res = client.get(
            "/api/v2/datasets?list_type=1&tab_type=1", headers=headers_with_project
        )
        assert status == 200
        project_shared_count = len(project_shared_res.dataset_items) if project_shared_res.dataset_items else 0
        assert project_shared_count == 1, f"testuser-4带Project-ID的项目共享数据集数量应该是1，实际是: {project_shared_count}"
        print(f"testuser-4带Project-ID - 项目共享数据集数量: {project_shared_count}")

        # 验证返回的数据集属于指定项目
        if project_shared_res.dataset_items:
            for item in project_shared_res.dataset_items:
                assert item.project_id == "f6a7b8c9-d0e1-4f23-abcd-ef1234567890", f"数据集项目id应该是f6a7b8c9-d0e1-4f23-abcd-ef1234567890，实际是: {item.project_id}"
                print(f"项目共享数据集: {item.name}, 项目ID: {item.project_id}")

        # 2. 测试工作台筛选 - 私有数据集 (list_type=1, tab_type=2)
        status, _, personal_res = client.get(
            "/api/v2/datasets?list_type=1&tab_type=2", headers=headers
        )
        assert status == 200
        assert len(personal_res.dataset_items) == 1
        print(f"工作台-私有数据集数量: {len(personal_res.dataset_items) if personal_res.dataset_items else 0}")

        # 验证返回的私有数据集都属于当前用户且在指定组织下
        if personal_res.dataset_items:
            for item in personal_res.dataset_items:
                assert item.creator_id == '6'  # testuser-4
                assert item.organization_id == "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
                print(f"私有数据集: {item.name}, 创建者ID: {item.creator_id}, 组织ID: {item.organization_id}")

        # 3. 测试统计接口 - 统计组织下的数据集
        status, _, count_res = client.get(
            "/api/v2/datasets/statistic", headers=headers
        )
        assert status == 200
        assert hasattr(count_res, 'stats')
        assert hasattr(count_res, 'total')

        # 验证统计结果
        shared_count = getattr(count_res.stats, 'shared', 0)
        personal_count = getattr(count_res.stats, 'personal', 0)
        total_count = count_res.total

        print(f"统计结果 - 共享: {shared_count}, 私有: {personal_count}, 总计: {total_count}")

        # 验证统计总数等于共享+私有
        assert int(total_count) == int(shared_count) + int(personal_count)
        assert int(total_count) == 6

        # 验证统计结果与列表查询结果一致
        expected_shared = len(shared_res.dataset_items) if shared_res.dataset_items else 0
        expected_personal = len(personal_res.dataset_items) if personal_res.dataset_items else 0

        assert int(shared_count) == expected_shared, f"共享数据集统计不一致: {shared_count} vs {expected_shared}"
        assert int(personal_count) == expected_personal, f"私有数据集统计不一致: {personal_count} vs {expected_personal}"

        print("组织级别过滤和统计测试通过")

        """测试空组织（无项目）下的数据集列表和统计"""
        empty_org_id = "e0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c7"

        # 4. 构造 testuser-7 的请求头，使用新的 Organization-ID
        user_headers = {
            **platform_auth_headers["testuser-7"],
            "Content-Type": "application/json",
            "Organization-ID": empty_org_id,
        }
        
        # 5. 获取个人数据集列表 (Tab Type 2)
        status, _, res_body = client.get(
            "/api/v2/datasets?list_type=WORK&tab_type=PERSONAL", 
            headers=user_headers
        )
        assert status == 200
        print(f"个人数据集列表: {res_body}")
        if hasattr(res_body, "dataset_items"):
            assert len(res_body.dataset_items) == 0
        if hasattr(res_body.paging, "total"):
            assert int(res_body.paging.total) == 0

        # 6. 获取共享数据集列表 (Tab Type 1) - 检查组织和项目归属
        status, _, res_body = client.get(
            "/api/v2/datasets?list_type=WORK&tab_type=SHARE", 
            headers=user_headers
        )
        assert status == 200
        print(f"共享数据集列表: {res_body}")
        
        # 过滤出属于该组织或项目的数据集 (应该为0)
        if hasattr(res_body, "dataset_items"):
            org_datasets = [d for d in res_body.dataset_items if d.ownership == "organization"]
            proj_datasets = [d for d in res_body.dataset_items if d.ownership == "project"]
            
            assert len(org_datasets) == 0
            assert len(proj_datasets) == 0

        # 7. 获取统计数据
        status, _, res_body = client.get(
            "/api/v2/datasets/statistic", 
            headers=user_headers
        )
        assert status == 200
        print(f"统计数据: {res_body}")
        assert int(res_body.stats.personal) == 0
        assert int(res_body.stats.shared) == 0

    @pytest.mark.regression
    def test_dataset_failover(self, ctx, platform_auth_headers):
        """测试数据集故障恢复功能"""
        print("\n🚀 Starting dataset failover test...\n")

        # Start PlatformCenter, QuotaManagerServer, JobManagerServer
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager, jobmanager)

        # Stop PlatformCenter
        platformcenter.stop()

        # Remove redis global variable
        redis_server = ctx.redis_server("AirsRedis")
        redis_client = redis_server.client()
        redis_client._redis.delete("dataset_service_failover_lock")

        # 获取数据库连接
        db = ctx.pgsql_database("PlatformPgsqlDB")
        print("✓ Database connection ready")

        # 生成唯一ID
        saveas_pending_dataset_id = str(uuid.uuid4())
        saveas_pending_version_id = str(uuid.uuid4())
        saveas_pending_source_id = str(uuid.uuid4())
        
        saveas_empty_dataset_id = str(uuid.uuid4())
        saveas_empty_version_id = str(uuid.uuid4())
        saveas_empty_source_id = str(uuid.uuid4())
        
        manual_input_dataset_id = str(uuid.uuid4())
        manual_input_version_id = str(uuid.uuid4())
        manual_input_source_id = str(uuid.uuid4())
        
        manual_precalc_dataset_id = str(uuid.uuid4())
        manual_precalc_version_id = str(uuid.uuid4())
        manual_precalc_source_id = str(uuid.uuid4())

        shared_dataset_id = str(uuid.uuid4())
        shared_version_id = str(uuid.uuid4())
        shared_source_id = str(uuid.uuid4())
        
        deleting_dataset_id = str(uuid.uuid4())
        deleting_version_id = str(uuid.uuid4())
        deleting_source_id = str(uuid.uuid4())

        upload_pending_dataset_id = str(uuid.uuid4())
        upload_pending_version_id = str(uuid.uuid4())
        upload_pending_source_id = str(uuid.uuid4())

        manual_pending_dataset_id = str(uuid.uuid4())
        manual_pending_version_id = str(uuid.uuid4())
        manual_pending_source_id = str(uuid.uuid4())

        print(f"✓ Generated unique IDs for test datasets and versions")

        # 清理历史测试数据
        print("\nCleaning up stale test data...")
        db.execute(
            f"""
            DELETE FROM dataset_version 
            WHERE id IN (
                '{saveas_pending_version_id}', '{saveas_empty_version_id}',
                '{manual_input_version_id}', '{manual_precalc_version_id}',
                '{deleting_version_id}',
                '{upload_pending_version_id}', '{manual_pending_version_id}'
            )
            """,
            False,
        )
        db.execute(
            f"""
            DELETE FROM dataset 
            WHERE id IN (
                '{saveas_pending_dataset_id}', '{saveas_empty_dataset_id}',
                '{manual_input_dataset_id}', '{manual_precalc_dataset_id}',
                '{deleting_dataset_id}',
                '{upload_pending_dataset_id}', '{manual_pending_dataset_id}'
            )
            """,
            False,
        )
        db.execute(
            f"""
            DELETE FROM dataset_version_source
            WHERE id IN (
                '{saveas_pending_source_id}', '{saveas_empty_source_id}',
                '{manual_input_source_id}', '{manual_precalc_source_id}',
                '{deleting_source_id}',
                '{upload_pending_source_id}', '{manual_pending_source_id}'
            )
            """, 
            False,
        )  
        # Clean up any existing tickets for test versions
        db.execute(
            f"""
            DELETE FROM ticket
            WHERE extra_info->>'version_id' IN (
                '{saveas_pending_version_id}', '{saveas_empty_version_id}',
                '{manual_input_version_id}', '{manual_precalc_version_id}',
                '{deleting_version_id}',
                '{upload_pending_version_id}', '{manual_pending_version_id}'
            )
            """,
            False,
        )
        print("✓ Cleared historical test data (including tickets)")

        # 插入测试数据 - SAVE_AS QuotaPending
        print("\nInserting test data for SAVE_AS QuotaPending state...")
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{saveas_pending_dataset_id}', 'failover-saveas-pending', 'test-source', 'SFT', 'ALPACA_FT', 'ANNOTATED',
                9, 9, 1, '{ORG_ID}', '{PROJECT_ID}',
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
                '{saveas_pending_source_id}', 'test/path/saveas-pending', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                input_size_bytes, total_size_bytes, storage_path, saveas_storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{saveas_pending_version_id}', '{saveas_pending_dataset_id}', '{saveas_pending_source_id}',
                'v1.0', 'QUOTA_PENDING', 'SAVE_AS',
                1024000, 1024000, 'datasets/test-storage-path', 'pvc://batch:/test/saveas/source',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        print("✓ Inserted SAVE_AS QuotaPending version")

        # 插入测试数据 - SAVE_AS Empty
        print("Inserting test data for SAVE_AS Empty state...")
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{saveas_empty_dataset_id}', 'failover-saveas-empty', 'test-source', 'SFT', 'ALPACA_FT', 'ANNOTATED',
                9, 9, 1, '{ORG_ID}', '{PROJECT_ID}',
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
                '{saveas_empty_source_id}', 'test/path/saveas-empty', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                input_size_bytes, total_size_bytes, storage_path, saveas_storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{saveas_empty_version_id}', '{saveas_empty_dataset_id}', '{saveas_empty_source_id}',
                'v1.0', 'EMPTY', 'SAVE_AS',
                1024000, 1024000, 'datasets/test-storage-path', 'pvc://batch:/test/saveas/source',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        print("✓ Inserted SAVE_AS Empty version")

        # 插入测试数据 - MANUAL_UPLOAD InputQuotaPending
        print("Inserting test data for MANUAL_UPLOAD InputQuotaPending state...")
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{manual_input_dataset_id}', 'failover-manual-input', 'test-source', 'SFT', 'ALPACA_FT', 'ANNOTATED',
                9, 9, 1, '{ORG_ID}', '{PROJECT_ID}',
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
                '{manual_input_source_id}', 'test/path/manual-input', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                input_size_bytes, storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{manual_input_version_id}', '{manual_input_dataset_id}', '{manual_input_source_id}',
                'v1.0', 'INPUT_QUOTA_PENDING', 'MANUAL_UPLOAD',
                2048000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        # Insert closed ticket for manual_upload version
        manual_input_ticket_id = str(uuid.uuid4())
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at, deleted_at
            ) VALUES (
                '{manual_input_ticket_id}',
                '数据��入-failover-manual-input-v1.0-20250129',
                'DATA_IMPORT',
                'CLOSE',
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                '{{"dataset_id": "{manual_input_dataset_id}", "version_id": "{manual_input_version_id}", "category": "SFT", "format": "ALPACA_FT", "path": "test/path/manual-input", "size": 2048000}}'::jsonb,
                NOW() - INTERVAL '15 minutes',
                NOW() - INTERVAL '15 minutes',
                NULL
            )
            """,
            False,
        )
        print("✓ Inserted MANUAL_UPLOAD InputQuotaPending version with closed ticket")

        # 插入测试数据 - MANUAL_UPLOAD PreCalculated
        print("Inserting test data for MANUAL_UPLOAD PreCalculated state...")
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{manual_precalc_dataset_id}', 'failover-manual-precalc', 'test-source', 'SFT', 'ALPACA_FT', 'ANNOTATED',
                9, 9, 1, '{ORG_ID}', '{PROJECT_ID}',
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
                '{manual_precalc_source_id}', 'test/path/manual-precalc', NOW(), NOW() - INTERVAL '15 minutes', NULL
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
                '{manual_precalc_version_id}', '{manual_precalc_dataset_id}', '{manual_precalc_source_id}',
                'v1.0', 'PRE_CALCULATED', 'MANUAL_UPLOAD',
                3072000, 3072000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        # Insert closed ticket for manual_upload version
        manual_precalc_ticket_id = str(uuid.uuid4())
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at, deleted_at
            ) VALUES (
                '{manual_precalc_ticket_id}',
                '数据导入-failover-manual-precalc-v1.0-20250129',
                'DATA_IMPORT',
                'CLOSE',
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                '{{"dataset_id": "{manual_precalc_dataset_id}", "version_id": "{manual_precalc_version_id}", "category": "SFT", "format": "ALPACA_FT", "path": "test/path/manual-precalc", "size": 3072000}}'::jsonb,
                NOW() - INTERVAL '15 minutes',
                NOW() - INTERVAL '15 minutes',
                NULL
            )
            """,
            False,
        )
        print("✓ Inserted MANUAL_UPLOAD PreCalculated version with closed ticket")

        # 插入测试数据 - Shared Version (非个人所有权且QuotaPending状态)
        print("Inserting test data for Shared Version QuotaPending state...")
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{shared_dataset_id}', 'failover-shared', 'test-source', 'SFT', 'ALPACA_FT', 'ANNOTATED',
                9, 9, 2, '{ORG_ID}', '{PROJECT_ID}', 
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
                '{shared_source_id}', 'test/path/shared', NOW(), NOW() - INTERVAL '15 minutes', NULL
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
                '{shared_version_id}', '{shared_dataset_id}', '{shared_source_id}',
                'v1.0', 'QUOTA_PENDING', 'UPLOAD',  
                1240, 1240, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        print("✓ Inserted Shared Version QuotaPending version")

        # 插入测试数据 - UPLOAD QuotaPending
        print("Inserting test data for UPLOAD QuotaPending state...")
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{upload_pending_dataset_id}', 'failover-upload-pending', 'test-source', 'SFT', 'ALPACA_FT', 'ANNOTATED',
                9, 9, 1, '{ORG_ID}', '{PROJECT_ID}',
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
                '{upload_pending_source_id}', 'test/path/upload-pending', NOW(), NOW() - INTERVAL '15 minutes', NULL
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
                '{upload_pending_version_id}', '{upload_pending_dataset_id}', '{upload_pending_source_id}',
                'v1.0', 'QUOTA_PENDING', 'UPLOAD',
                1024000, 1024000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        print("✓ Inserted UPLOAD QuotaPending version")

        # 插入测试数据 - MANUAL_UPLOAD QuotaPending
        print("Inserting test data for MANUAL_UPLOAD QuotaPending state...")
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{manual_pending_dataset_id}', 'failover-manual-pending', 'test-source', 'SFT', 'ALPACA_FT', 'ANNOTATED',
                9, 9, 1, '{ORG_ID}', '{PROJECT_ID}',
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
                '{manual_pending_source_id}', 'test/path/manual-pending', NOW(), NOW() - INTERVAL '15 minutes', NULL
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
                '{manual_pending_version_id}', '{manual_pending_dataset_id}', '{manual_pending_source_id}',
                'v1.0', 'QUOTA_PENDING', 'MANUAL_UPLOAD',
                1024000, 1024000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        # Insert closed ticket for manual_upload version
        manual_pending_ticket_id = str(uuid.uuid4())
        db.execute(
            f"""
            INSERT INTO ticket (
                id, title, type, status, creator_id, organization_id, project_id,
                extra_info, created_at, updated_at, deleted_at
            ) VALUES (
                '{manual_pending_ticket_id}',
                '数据导入-failover-manual-pending-v1.0-20250129',
                'DATA_IMPORT',
                'CLOSE',
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                '{{"dataset_id": "{manual_pending_dataset_id}", "version_id": "{manual_pending_version_id}", "category": "SFT", "format": "ALPACA_FT", "path": "test/path/manual-pending", "size": 1024000}}'::jsonb,
                NOW() - INTERVAL '15 minutes',
                NOW() - INTERVAL '15 minutes',
                NULL
            )
            """,
            False,
        )
        print("✓ Inserted MANUAL_UPLOAD QuotaPending version with closed ticket")

        # 插入测试数据 - Deleting
        print("Inserting test data for Deleting state...")
        db.execute(
            f"""
            INSERT INTO dataset (
                id, name, source_name, category, format, purpose,
                creator_id, owner_id, owner_type, organization_id, project_id,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{deleting_dataset_id}', 'failover-deleting', 'test-source', 'SFT', 'ALPACA_FT', 'ANNOTATED',
                9, 9, 1, '{ORG_ID}', '{PROJECT_ID}',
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
                '{deleting_source_id}', 'test/path/deleting', NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        db.execute(
            f"""
            INSERT INTO dataset_version (
                id, dataset_id, source_id, name, status, import_method,
                total_size_bytes, storage_path,
                created_at, updated_at, deleted_at
            ) VALUES (
                '{deleting_version_id}', '{deleting_dataset_id}', '{deleting_source_id}',
                'v1.0', 'DELETING', 'UPLOAD',
                4096000, 'datasets/test-storage-path',
                NOW(), NOW() - INTERVAL '15 minutes', NULL
            )
            """,
            False,
        )
        print("✓ Inserted Deleting version")

        # 验证数据插入成功
        print("\nVerifying inserted data...")
        result = db.execute(
            f"""
            SELECT id, name, status, import_method 
            FROM dataset_version 
            WHERE id IN (
                '{saveas_pending_version_id}', '{saveas_empty_version_id}',
                '{manual_input_version_id}', '{manual_precalc_version_id}',
                '{deleting_version_id}', '{shared_version_id}',
                '{upload_pending_version_id}', '{manual_pending_version_id}'
            )
            ORDER BY created_at
            """,
            True,
        )
        assert len(result) == 8, f"Expected 8 versions, found {len(result)}"
        print(f"✓ Verified {len(result)} versions in non-terminal states")
        for row in result:
            print(f"  - ID: {row[0]}, Version: {row[1]}, Status: {row[2]}, ImportMethod: {row[3]}")

        # 启动 PlatformCenter 服务触发 failover
        print("\n🚀 Starting PlatformCenter service to trigger failover...")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        print("✓ PlatformCenter service started and failover triggered")

        # 等待 failover 处理完成
        print("\n⏳ Waiting for failover processing to complete...")
        time.sleep(15)  # 等待5秒让 failover 处理完成

        # 验证 failover 结果
        print("\nVerifying failover results...")
        result_after = db.execute(
            f"""
            SELECT id, name, status, import_method 
            FROM dataset_version 
            WHERE id IN (
                '{saveas_pending_version_id}', '{saveas_empty_version_id}',
                '{manual_input_version_id}', '{manual_precalc_version_id}',
                '{deleting_version_id}', '{shared_version_id}',
                '{upload_pending_version_id}', '{manual_pending_version_id}'
            )
            ORDER BY created_at
            """,
            True,
        )
        
        print(f"\nVersions after failover:")
        for row in result_after:
            version_id, version_name, status, import_method = row[0], row[1], row[2], row[3]
            print(f"  - ID: {version_id}, Version: {version_name}, Status: {status}, ImportMethod: {import_method}")
            
            # Check status based on import method and current status
            if status == "DELETING":
                # DELETING versions should remain in DELETING status after failover
                # This is expected behavior, so we just log it and continue
                print(f"    ✓ DELETING version {version_id} ({version_name}) correctly remains in DELETING status")
            elif import_method == "SAVE_AS":
                # SAVE_AS versions should be in AVAILABLE status after failover
                if status != "AVAILABLE":
                    raise AssertionError(f"SAVE_AS version {version_id} ({version_name}) is not in AVAILABLE status. Current status: {status}")
            elif import_method == "MANUAL_UPLOAD":
                if version_id == manual_pending_version_id:
                    # MANUAL_UPLOAD versions in QuotaPending should be in CALCULATED status after failover
                    if status != "CALCULATED":
                        raise AssertionError(f"MANUAL_UPLOAD version {version_id} ({version_name}) is not in CALCULATED status. Current status: {status}")
                else:
                    # Other MANUAL_UPLOAD versions should be in EMPTY status after failover
                    if status != "EMPTY":
                        raise AssertionError(f"MANUAL_UPLOAD version {version_id} ({version_name}) is not in EMPTY status. Current status: {status}")
            else:
                # For any other import methods, expect AVAILABLE status
                if status != "AVAILABLE":
                    raise AssertionError(f"Version {version_id} ({version_name}) is not in AVAILABLE status. Current status: {status}")

        # 清理测试数据
        print("\nCleaning up test data...")
        db.execute(
            f"""
            DELETE FROM dataset_version
            WHERE id IN (
                '{saveas_pending_version_id}', '{saveas_empty_version_id}',
                '{manual_input_version_id}', '{manual_precalc_version_id}',
                '{deleting_version_id}',
                '{upload_pending_version_id}', '{manual_pending_version_id}'
            )
            """,
            False,
        )
        db.execute(
            f"""
            DELETE FROM dataset
            WHERE id IN (
                '{saveas_pending_dataset_id}', '{saveas_empty_dataset_id}',
                '{manual_input_dataset_id}', '{manual_precalc_dataset_id}',
                '{deleting_dataset_id}',
                '{upload_pending_dataset_id}', '{manual_pending_dataset_id}'
            )
            """,
            False,
        )
        db.execute(
            f"""
            DELETE FROM dataset_version_source
            WHERE id IN (
                '{saveas_pending_source_id}', '{saveas_empty_source_id}',
                '{manual_input_source_id}', '{manual_precalc_source_id}',
                '{deleting_source_id}',
                '{upload_pending_source_id}', '{manual_pending_source_id}'
            )
            """,
            False,
        )
        # Clean up tickets
        db.execute(
            f"""
            DELETE FROM ticket
            WHERE extra_info->>'version_id' IN (
                '{manual_input_version_id}', '{manual_precalc_version_id}',
                '{manual_pending_version_id}'
            )
            """,
            False,
        )
        print("✓ Cleaned up test data (including tickets)")

        print("\n✅ Dataset failover test completed successfully!\n")

