import pytest
import json
import time
from test.localfvt.utils import header
from types import SimpleNamespace
from json import JSONEncoder


ORG_ID = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
PROJECT_ID = "f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
SOURCE_IMAGE = "hub.bjuci.io/library/hello-world:latest"

class TestImageService:
    """Image Service tests"""

    @pytest.mark.smoke
    def test_image_lifecycle_should_succeed(self, ctx, platform_auth_headers):
        """Image Service verification test - full lifecycle"""

        # 初始化服务并打印启动信息
        print("\n🚀 Starting image lifecycle test...\n")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        print("✓ PlatformCenter started successfully")

        # 同时启动 ImageWorker 服务，确保异步导入有 worker 在处理
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        print("✓ ImageWorker started successfully")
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

        # 1. 创建镜像测试
        print("\n=== 创建镜像测试 ===")

        create_url = "/api/v2/images"
        print(f"Sending POST request to: {create_url}")

        # 根据proto定义准备创建镜像的请求体
        create_payload = {
            "name": "test-image-python",
            "tag": "v1.0.0",
            "from": SOURCE_IMAGE,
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
        print(f"✓ Successfully created image with ID: {created_image_id} in database")

        # 轮询直到镜像状态变为 active（超时时间 10s）
        # 异步导入在 CI/本地环境可能较慢，扩大超时时间以减少误报
        timeout_seconds = 10
        poll_interval = 2
        elapsed = 0

        get_url = f"/api/v2/images/{created_image_id}"
        image = None

        while elapsed < timeout_seconds:
            print(f"Polling image status... elapsed {elapsed}s")
            status_field = getattr(image, 'status', None)
            if status_field == 'active':
                break
            time.sleep(poll_interval)
            elapsed += poll_interval
            get_status, _, get_res_body = client.get(get_url, headers=headers)
            assert get_status == 200, f"Expected status 200 while polling get, but got {get_status}"
            image = get_res_body.image

        print("✓ Polling finished, verifying image properties...")

        # 继续验证镜像的关键字段
        assert image is not None, "Image should not be None after polling"
        assert image.status == "active", f"Expected image status to be 'active', but got {image.status}"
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

        print("✓ Image properties verified successfully")

        # 2. 列出镜像测试
        print("\n=== 列出镜像测试 ===")
        list_url = "/api/v2/images"
        print(f"Sending GET request to: {list_url}")

        list_status, _, list_res_body = client.get(list_url, headers=headers)
        print(f"List Response Status: {list_status}")
        assert list_status == 200, f"Expected status 200 for list, but got {list_status}"
        assert hasattr(list_res_body, 'images'), "List response should contain images"
        image_ids = [img.id for img in getattr(list_res_body, 'images', [])]
        assert created_image_id in image_ids, f"Created image id {created_image_id} not found in list response"
        assert len(image_ids) == 6, "Expected 6 images(5 stock images + 1 custom image) in list response"
        print("✓ Stock images found in list response")
        print(f"✓ Created image found in list response: {created_image_id}")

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

        print("✓ Successfully updated image metadata, verifying persistence...")
        get_status, _, get_res_body = client.get(get_url, headers=headers)
        print(f"Second Get Response Status: {get_status}")

        assert get_status == 200, f"Expected status 200 for second get, but got {get_status}"
        assert hasattr(get_res_body, 'image'), "Second get response should contain image object"

        image = get_res_body.image
        assert image.description == "Updated description by Python FVT", (
            f"Expected persisted updated description, but got {image.description}")
        label_keys2 = [label.key for label in image.labels]
        assert "owner" in label_keys2, f"Expected 'owner' label persisted, but got {label_keys2}"

        print("✓ Image metadata update and persistence verified successfully")

        # 4. 验证通过 gRPC 获取镜像 FQIN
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
        assert resp.fqin is not None, f"expected fqin field to be present, got: {resp}"
        print(f"GetImageFQIN returned: '{resp.fqin}'")

        print("✓ Full lifecycle test passed: create, get and GetImageFQIN operations succeeded")


        # 5. 异步删除镜像测试
        print("\n=== 异步删除镜像测试 ===")
        delete_url = f"/api/v2/images/{created_image_id}"
        print(f"Sending DELETE request to: {delete_url}")

        del_status, _, del_res_body = client.delete(delete_url, headers=headers)
        assert del_status == 200, f"Expected status 200 for delete, but got {del_status}"
        assert hasattr(del_res_body, 'operation_id'), "Delete response should contain operation_id"
        operation_id = del_res_body.operation_id
        print(f"✓ Delete operation initiated, operation_id: {operation_id}")

        # 轮询镜像状态，等待异步删除完成
        get_url = f"/api/v2/images/{created_image_id}"
        image = None

        while elapsed < timeout_seconds:
            print(f"Polling image status... elapsed {elapsed}s")
            status_field = getattr(image, 'status', None)
            if status_field == 'deleted':
                break
            time.sleep(poll_interval)
            elapsed += poll_interval
            get_status, _, get_res_body = client.get(get_url, headers=headers)
            assert get_status == 200, f"Expected status 200 while polling get, but got {get_status}"
            image = get_res_body.image

        print("✓ Polling finished, verifying image status...")

        # 再次获取镜像，确认状态为 deleted
        get_status, _, get_res_body = client.get(get_url, headers=headers)
        assert get_status == 200, f"Expected status 200 for get after delete, but got {get_status}"
        assert hasattr(get_res_body, 'image'), "Get response should contain image object after delete"
        assert getattr(get_res_body.image, 'status', None) == "deleted", f"Expected image status 'deleted', got {get_res_body.image.status}"
        print(f"✓ Image deleted asynchronously and status updated: {created_image_id}")

        # 6. gRPC CleanupImages 测试
        print("\n=== gRPC CleanupImages 测试 ===")

        import aipilot.v2.common.pm_delete_pb2 as pm_delete_pb2

        hdr = header_pb2.Header(
            user=header_pb2.User(id=11),
            token=auth_headers.get('Authorization', "Basic YWRtaW46YWRtaW4="),
        )

        cleanup_req = pm_delete_pb2.DeleteWithScopeRequest(
            header=hdr,
            scope_type=pm_delete_pb2.ScopeType.SCOPE_PROJECT,
            scope_id=ORG_ID,
            is_remove_member=False,
            user_id=0
        )
        # TODO: senwang List API PR 合并之后补充具体测试
        cleanup_resp = grpc_client.CleanupImages(cleanup_req)
        assert cleanup_resp is not None, "expected non-nil response from CleanupImages"
        print("✓ CleanupImages gRPC call succeeded")

        # 7. 获取镜像统计信息测试
        print("\n=== 获取镜像统计信息测试 ===")
        stat_url = "/api/v2/images/statistics"
        # 测试 project 统计
        stat_payload_project = {
            "target_type": "project",
            "target_id": PROJECT_ID
        }
        stat_status, _, stat_res_body = client.post(stat_url, headers=headers, body=stat_payload_project)
        print(f"Statistic Response Status (project): {stat_status}")
        assert stat_status == 200, f"Expected status 200 for statistics (project), but got {stat_status}"
        print(stat_res_body)
        my_images = stat_res_body.my_images if hasattr(stat_res_body, 'my_images') else (
            stat_res_body.get('my_images', 0) if isinstance(stat_res_body, dict) else 0
        )
        shared_images = stat_res_body.shared_images if hasattr(stat_res_body, 'shared_images') else (
            stat_res_body.get('shared_images', 0) if isinstance(stat_res_body, dict) else 0
        )
        assert isinstance(my_images, int) and my_images >= 0, "my_images should be a non-negative integer"
        assert isinstance(shared_images, int) and shared_images >= 0, "shared_images should be a non-negative integer"
        print(f"✓ Statistic (project) my_images: {my_images}, shared_images: {shared_images}")

        # 测试 organization 统计
        stat_payload_org = {
            "target_type": "organization",
            "target_id": ORG_ID
        }
        stat_status_org, _, stat_res_body_org = client.post(stat_url, headers=headers, body=stat_payload_org)
        print(f"Statistic Response Status (organization): {stat_status_org}")
        assert stat_status_org == 200, f"Expected status 200 for statistics (organization), but got {stat_status_org}"
        my_images_org = stat_res_body_org.my_images if hasattr(stat_res_body_org, 'my_images') else (
            stat_res_body_org.get('my_images', 0) if isinstance(stat_res_body_org, dict) else 0
        )
        shared_images_org = stat_res_body_org.shared_images if hasattr(stat_res_body_org, 'shared_images') else (
            stat_res_body_org.get('shared_images', 0) if isinstance(stat_res_body_org, dict) else 0
        )
        assert isinstance(my_images_org, int) and my_images_org >= 0, "my_images should be a non-negative integer"
        assert isinstance(shared_images_org, int) and shared_images_org >= 0, "shared_images should be a non-negative integer"
        print(f"✓ Statistic (organization) my_images: {my_images_org}, shared_images: {shared_images_org}")

        print("\n\n✓ Full image lifecycle tests passed")
