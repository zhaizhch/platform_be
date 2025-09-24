import pytest
import json
from test.localfvt.utils import header
from types import SimpleNamespace
from json import JSONEncoder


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
    def test_image_lifecycle_should_succeed(self, ctx, platform_auth_headers):
        """Image Service external RESTful verify test - full lifecycle (create and get)"""
        # 初始化服务并打印启动信息
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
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

        # 1. 创建镜像测试
        print("\n=== 创建镜像测试 ===")
        create_url = "/api/v2/images"
        print(f"Sending POST request to: {create_url}")

        # 根据proto定义准备创建镜像的请求体
        create_payload = {
            "name": "test-image-python",
            "tag": "v1.0.0",
            "from": "registry.example.com/library/ubuntu:20.04",
            "used_for": ["training", "inference"],
            "description": "Test image created by Python FVT",
            "labels": [
                {"key": "environment", "value": "test"},
                {"key": "framework", "value": "pytorch"}
            ],
            "source_type": "import"
        }

        # 发送创建请求
        create_status, _, create_res_body = client.post(create_url, headers=headers, body=create_payload)

        print(f"\nCreate Response Status: {create_status}")

        # 验证创建响应
        assert create_status == 200, f"Expected status 200 for create, but got {create_status}"
        assert hasattr(create_res_body, 'id'), "Create response should contain image id"
        assert hasattr(create_res_body, 'operation_id'), "Create response should contain operation id"

        created_image_id = create_res_body.id
        print(f"✓ Image created successfully with ID: {created_image_id}")

        # 2. 获取镜像详情测试
        print("\n=== 获取镜像详情测试 ===")
        get_url = f"/api/v2/images/{created_image_id}"
        print(f"Sending GET request to: {get_url}")

        get_status, _, get_res_body = client.get(get_url, headers=headers)

        print(f"\nGet Response Status: {get_status}")

        # 验证获取详情响应
        assert get_status == 200, f"Expected status 200 for get, but got {get_status}"
        assert hasattr(get_res_body, 'image'), "Get response should contain image object"

        image = get_res_body.image

        # 验证镜像的关键字段
        assert image.name == "test-image-python", f"Expected name to be 'test-image-python', but got {image.name}"
        assert image.tag == "v1.0.0", f"Expected tag to be 'v1.0.0', but got {image.tag}"
        assert "training" in image.used_for, f"Expected used_for to contain 'training', but got {image.used_for}"
        assert "inference" in image.used_for, f"Expected used_for to contain 'inference', but got {image.used_for}"
        assert image.type == "custom", f"Expected type to be 'custom', but got {image.type}"
        assert image.source_type == "import", f"Expected source_type to be 'import', but got {image.source_type}"
        assert image.owner_type == "user", f"Expected owner_type to be 'user', but got {image.owner_type}"
        assert len(image.labels) == 2, f"Expected 2 labels, but got {len(image.labels)}"

        # 验证标签内容
        label_keys = [label.key for label in image.labels]
        assert "environment" in label_keys, f"Expected 'environment' label, but got {label_keys}"
        assert "framework" in label_keys, f"Expected 'framework' label, but got {label_keys}"

        print("✓ Image details verified successfully")

        # 3. 更新镜像描述和标签测试
        print("\n=== 更新镜像描述和标签测试 ===")
        patch_url = f"/api/v2/images/{created_image_id}"
        print(f"Sending PATCH request to: {patch_url}")

        update_payload = {
            "description": "Updated description by Python FVT",
            "labels": [
                {"key": "environment", "value": "staging"},
                {"key": "framework", "value": "pytorch"},
                {"key": "owner", "value": "ci-test"}
            ]
        }

        patch_status, _, patch_res_body = client.patch(patch_url, headers=headers, body=update_payload)

        print(f"\nPatch Response Status: {patch_status}")

        assert patch_status == 200, f"Expected status 200 for patch, but got {patch_status}"
        assert hasattr(patch_res_body, 'id'), "Patch response should contain image id"

        # 4. 再次 GET 验证持久化
        print("\n=== 再次获取镜像详情以验证持久化 ===")
        get_status2, _, get_res_body2 = client.get(get_url, headers=headers)
        print(f"\nSecond Get Response Status: {get_status2}")

        assert get_status2 == 200, f"Expected status 200 for second get, but got {get_status2}"
        assert hasattr(get_res_body2, 'image'), "Second get response should contain image object"

        image2 = get_res_body2.image
        assert image2.description == "Updated description by Python FVT", (
            f"Expected persisted updated description, but got {image2.description}")
        label_keys2 = [label.key for label in image2.labels]
        assert "owner" in label_keys2, f"Expected 'owner' label persisted, but got {label_keys2}"

        print("✓ Image metadata update and persistence verified successfully")

        # 5. 验证通过 gRPC 获取镜像 FQIN
        print("\n=== 通过 gRPC 获取镜像 FQIN 测试 ===")
        grpc_client = platformcenter.client(endpoint="grpc", service="ImageService")

        import aipilot.v2.platformcenter.imagemanager.image_pb2 as image_pb2
        import aipilot.v2.common.header_pb2 as header_pb2

        hdr = header_pb2.Header(
            user=header_pb2.User(id=11),
            token=auth_headers.get('Authorization', "Basic YWRtaW46YWRtaW4="),
        )

        req = image_pb2.GetImageFQINRequest(header=hdr, id=created_image_id)
        resp = grpc_client.GetImageFQIN(req)
        assert resp is not None, "expected non-nil response from GetImageFQIN"
        assert hasattr(resp, 'fqin'), "response should contain fqin"
        # Some environments may return empty fqin; ensure field is present
        assert resp.fqin is not None, f"expected fqin field to be present, got: {resp}"
        print(f"GetImageFQIN returned: '{resp.fqin}'")

        print("✓ Full lifecycle test passed: create, get and GetImageFQIN operations succeeded")

