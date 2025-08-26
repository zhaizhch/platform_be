import pytest
import json
from test.localfvt.utils import header
from types import SimpleNamespace
from json import JSONEncoder


# To-Do: 创建镜像API完成后替换为真正的ID
IMAGE_ID = "8e23ff34-0700-4768-8e47-42ac44bb1571"
ORG_ID = "0198cc42-c677-7928-a767-5b6839c261fc"
PROJECT_ID = "1198cc42-c677-7928-a767-5b6839c261fc"


class SimpleNamespaceEncoder(JSONEncoder):
    def default(self, obj):
        if isinstance(obj, SimpleNamespace):
            return obj.__dict__
        return super().default(obj)


class TestImageService:
    """Image Service tests"""

    @pytest.mark.smoke
    def test_get_image_should_succeed(self, ctx, platform_auth_headers):
        """Image Service external RESTful verify test"""
        # 初始化服务并打印启动信息
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()
        print("✓ All services started successfully")

        client = platformcenter.client(endpoint="restful")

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

        # 发送请求并获取响应
        url = f"/api/v2/images/{IMAGE_ID}"
        print(f"\nSending GET request to: {url}")
        status, _, res_body = client.get(url, headers=headers)

        # 处理并打印响应
        print(f"\nResponse Status: {status}")
        print("Response Body:")
        json_data = json.dumps(res_body, cls=SimpleNamespaceEncoder, indent=2)
        print(json_data)

        # 验证镜像的关键字段
        assert res_body.image.used_for == ["training"], f"Expected used_for to be ['training'], but got {res_body.image.used_for}"
        assert res_body.image.type == "stock", f"Expected type to be 'stock', but got {res_body.image.type}"
        assert res_body.image.status == "active", f"Expected status to be 'active', but got {res_body.image.status}"
        assert res_body.image.source_type == "import", f"Expected source_type to be 'import', but got {res_body.image.source_type}"
        assert res_body.image.owner_type == "platform", f"Expected owner_type to be 'user', but got {res_body.image.owner_type}"
        assert len(res_body.image.labels) == 2, "Expected at least two labels"
        print("✓ Key fields verified successfully")

        # 断言验证
        assert status == 200, f"Expected status 200, but got {status}"
        print("✓ Test passed: Status code is 200")
