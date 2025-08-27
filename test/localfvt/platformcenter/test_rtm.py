import pytest
from test.localfvt.utils import header


class TestRTManagerSimple:
    """简化的RTM测试用例 - 展示如何利用现有框架"""

    @pytest.mark.smoke
    def test_rtm_basic_operations(self, ctx, platform_auth_headers, rtm_test_runtime_template):
        """基础操作测试 - 使用现有的ctx fixture"""
        # 使用现有的ctx fixture获取服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 测试获取运行时列表
        status, _, res_body = client.get("/api/v2/runtimes", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"获取运行时列表成功: {res_body}")

        # 创建运行时
        runtime = rtm_test_runtime_template(
            "minimal-workflow-runtime",
            runtime_type="dl-training"
        )

        # 创建
        status, _, res_body = client.post("/api/v2/runtimes", body=runtime, headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"创建运行时成功: {res_body}")

        # 从响应中提取runtime ID
        runtime_id = res_body.id
        assert runtime_id is not None, "创建运行时后应该返回ID"
        print(f"获取到运行时ID: {runtime_id}")

        # 根据ID获取runtime对象
        status, _, res_body = client.get(f"/api/v2/runtimes/{runtime_id}", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"根据ID获取运行时成功: {res_body}")

        # 验证返回的runtime信息
        assert res_body.id == runtime_id
        assert res_body.name == runtime['name']
        assert res_body.runtime_type == runtime['runtime_type']

        # 测试获取运行时列表
        status, _, list_body1 = client.get(f"/api/v2/runtimes?name={runtime['name']}", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"按名称查询运行时列表成功: {list_body1}")

        status, _, list_body2 = client.get(f"/api/v2/runtimes?runtime_type={runtime['runtime_type']}", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"按类型查询运行时列表成功: {list_body2}")

        # 比较两个查询结果是否相同
        assert list_body1 == list_body2, f"按名称查询和按类型查询的结果应该相同，但实际不同：\n按名称查询: {list_body1}\n按类型查询: {list_body2}"
        print("验证查询结果一致性成功")

    # 因为还未支持普通用户，先disable掉
    @pytest.mark.smoke
    def DISABLE_test_rtm_normal_user(self, ctx, platform_auth_headers, rtm_test_runtime_template):
        """最小化工作流测试 - 创建、查询、删除"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")

        # 创建运行时
        runtime = rtm_test_runtime_template(
            "minimal-workflow-runtime-1",
            runtime_type="dl-training"
        )
        # 普通用户创建
        status, _, res_body = client.post("/api/v2/runtimes", body=runtime, headers=platform_auth_headers["user1"])
        assert status in [ 403, 401]
        print(f"创建运行时无权限: {res_body}")

        # 创建
        status, _, res_body = client.post("/api/v2/runtimes", body=runtime, headers=platform_auth_headers["admin"])
        assert status == 200

        # 从响应中提取runtime ID
        runtime_id = res_body.id
        assert runtime_id is not None, "创建运行时后应该返回ID"
        print(f"获取到运行时ID: {runtime_id}")

        # 根据ID获取runtime对象
        status, _, res_body = client.get(f"/api/v2/runtimes/{runtime_id}", headers=platform_auth_headers["user1"])
        assert status == 200
        print(f"根据ID获取运行时成功: {res_body}")

        # 验证返回的runtime信息
        assert res_body.id == runtime_id
        assert res_body.name == runtime['name']
        assert res_body.runtime_type == runtime['runtime_type']

        # 删除
        status, _, res_body = client.delete(f"/api/v2/runtimes/{runtime_id}", headers=platform_auth_headers["user1"])
        assert status in [ 403, 401]
        print(f"删除运行时无权限: {res_body}")