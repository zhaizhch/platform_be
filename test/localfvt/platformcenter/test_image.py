import os
import uuid
import time

import pytest

from test.localfvt.utils import get_request_header


ORG_ID = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
PROJECT_ID = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
SOURCE_IMAGE = "hub.bjuci.io/library/hello-world:latest"


def _build_headers(auth_headers):
    headers = get_request_header(project=PROJECT_ID, organization=ORG_ID)
    headers.update(auth_headers)
    return headers

def _poll_image_status(client, url, headers, expect_status, timeout=10, interval=2):
    elapsed = 0
    image = None
    while elapsed < timeout:
        get_status, _, get_res_body = client.get(url, headers=headers)
        assert get_status == 200, f"Expected status 200 while polling get, but got {get_status}"
        image = getattr(get_res_body, 'image', None)
        if image and getattr(image, 'status', None) == expect_status:
            return image
        time.sleep(interval)
        elapsed += interval
    return image

class TestImageService:
    """Image Service tests"""

    @pytest.mark.smoke
    def test_image_lifecycle_should_succeed(self, ctx, platform_auth_headers):
        """Image Service verification test - full lifecycle"""
        print("\n🚀 Starting image lifecycle test...\n")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        print("✓ All services started successfully")

        client = platformcenter.client(endpoint="restful")
        auth_headers = platform_auth_headers["testuser-3"]
        headers = _build_headers(auth_headers)

        created_image_id = self._create_image(client, headers)
        get_url = f"/api/v2/images/{created_image_id}"
        image = self._poll_and_verify_image(client, get_url, headers)
        self._list_image(client, headers, created_image_id)
        self._update_image(client, headers, created_image_id, get_url)
        grpc_client = platformcenter.client(endpoint="grpc", service="ImageService")
        self._get_image_fqin(grpc_client, auth_headers, created_image_id)
        shared_image_id = self._share_image(client, headers, created_image_id)
        self._delete_image(client, headers, created_image_id, get_url)
        self._cleanup_images(grpc_client, auth_headers)
        self._stat_images(client, headers)
        print("\n✓ Full image lifecycle tests passed\n")

    def _create_image(self, client, headers):
        print("\n=== 创建镜像测试 ===")
        create_url = "/api/v2/images"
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
        create_status, _, create_res_body = client.post(create_url, headers=headers, body=create_payload)
        assert create_status == 200, f"Expected status 200 for create, but got {create_status}"
        assert hasattr(create_res_body, 'id')
        assert hasattr(create_res_body, 'operation_id')
        created_image_id = create_res_body.id
        print(f"✓ Created image: {created_image_id}")
        return created_image_id

    def _poll_and_verify_image(self, client, get_url, headers):
        image = _poll_image_status(client, get_url, headers, expect_status="active")
        assert image is not None and image.status == "active"
        assert image.name == "test-image-python"
        assert image.tag == "v1.0.0"
        assert "training" in image.used_for
        assert "inference" in image.used_for
        assert image.type == "custom"
        assert image.source_type == "import"
        assert image.owner_type == "user"
        assert len(image.labels) == 2
        label_keys = [label.key for label in image.labels]
        assert "environment" in label_keys
        assert "framework" in label_keys
        print("✓ Image properties verified")
        return image

    def _list_image(self, client, headers, created_image_id):
        print("\n=== 列出镜像测试 ===")
        list_url = "/api/v2/images"
        list_status, _, list_res_body = client.get(list_url, headers=headers)
        assert list_status == 200
        assert hasattr(list_res_body, 'images')
        image_ids = [img.id for img in getattr(list_res_body, 'images', [])]
        assert created_image_id in image_ids
        assert len(image_ids) > 0
        print(f"✓ Created image found in list: {created_image_id}")

    def _update_image(self, client, headers, created_image_id, get_url):
        print("\n=== 更新镜像描述和标签测试 ===")
        patch_url = f"/api/v2/images/{created_image_id}"
        update_payload = {
            "description": "Updated description by Python FVT",
            "labels": [
                {"key": "environment", "value": "staging"},
                {"key": "framework", "value": "pytorch"},
                {"key": "owner", "value": "ci-test"}
            ]
        }
        patch_status, _, patch_res_body = client.patch(patch_url, headers=headers, body=update_payload)
        assert patch_status == 200
        assert hasattr(patch_res_body, 'id')
        image = client.get(get_url, headers=headers)[2].image
        assert image.description == "Updated description by Python FVT"
        label_keys2 = [label.key for label in image.labels]
        assert "owner" in label_keys2
        print("✓ Image metadata update verified")

    def _get_image_fqin(self, grpc_client, auth_headers, created_image_id):
        print("\n=== 通过 gRPC 获取镜像 FQIN 测试 ===")
        import aipilot.v2.platformcenter.imagemanager.image_pb2 as image_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        hdr = header_pb2.Header(
            user=header_pb2.User(id=11),
            token=auth_headers.get('Authorization', "Basic YWRtaW46YWRtaW4="),
        )
        req = image_pb2.GetImageFQINRequest(header=hdr, id=created_image_id)
        resp = grpc_client.GetImageFQIN(req)
        assert resp is not None and hasattr(resp, 'fqin') and resp.fqin is not None
        print(f"✓ GetImageFQIN returned: '{resp.fqin}'")

    def _share_image(self, client, headers, created_image_id):
        print("\n=== 镜像分享测试 ===")
        share_url = f"/api/v2/images/{created_image_id}/share"
        share_payload = {
            "owner_type": "project",
            "owner_id": PROJECT_ID,
            "name": "shared-image-python",
            "tag": "v2.0.0",
            "description": "Shared image by FVT",
            "labels": [
                {"key": "environment", "value": "prod"},
                {"key": "obsolete", "value": ""}
            ]
        }
        share_status, _, share_res_body = client.post(share_url, headers=headers, body=share_payload)
        assert share_status == 200 and hasattr(share_res_body, 'id')
        shared_image_id = share_res_body.id
        shared_get_url = f"/api/v2/images/{shared_image_id}"
        shared_image = _poll_image_status(client, shared_get_url, headers, expect_status="active")
        assert shared_image is not None and shared_image.status == "active"
        assert shared_image.name == "shared-image-python"
        assert shared_image.tag == "v2.0.0"
        assert shared_image.description == "Shared image by FVT"
        assert shared_image.owner_type == "project"
        assert shared_image.owner_id == PROJECT_ID
        shared_labels = {l.key: l.value for l in shared_image.labels}
        assert shared_labels["environment"] == "prod"
        assert "obsolete" not in shared_labels
        print("✓ ShareImage test passed")
        return shared_image_id

    def _delete_image(self, client, headers, created_image_id, get_url):
        print("\n=== 删除镜像测试 ===")
        delete_url = f"/api/v2/images/{created_image_id}"
        del_status, _, del_res_body = client.delete(delete_url, headers=headers)
        assert del_status == 200 and hasattr(del_res_body, 'operation_id')
        elapsed = 0
        timeout = 10
        interval = 2
        while elapsed < timeout:
            get_status, _, get_res_body = client.get(get_url, headers=headers)
            if get_status == 404:
                print(f"✓ Image deleted and returns 404: {created_image_id}")
                break
            time.sleep(interval)
            elapsed += interval
        else:
            assert False, f"Expected status 404 after delete, but got {get_status}"
        print("✓ DeleteImage test passed")

    def _cleanup_images(self, grpc_client, auth_headers):
        print("\n=== gRPC CleanupImages 测试 ===")
        import aipilot.v2.common.pm_delete_pb2 as pm_delete_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        hdr = header_pb2.Header(
            user=header_pb2.User(id=11),
            token=auth_headers.get('Authorization', "Basic YWRtaW46YWRtaW4="),
        )
        cleanup_req = pm_delete_pb2.DeleteWithScopeRequest(
            header=hdr,
            scope_type=pm_delete_pb2.ScopeType.SCOPE_PROJECT,
            scope_id=PROJECT_ID,
            is_remove_member=False,
            user_id=0
        )
        cleanup_resp = grpc_client.CleanupImages(cleanup_req)
        assert cleanup_resp is not None
        print("✓ CleanupImages gRPC call succeeded")

    def _stat_images(self, client, headers):
        print("\n=== 获取镜像统计信息测试 ===")
        stat_url = "/api/v2/images/statistics"
        stat_payload_project = {"target_type": "project", "target_id": PROJECT_ID}
        stat_status, _, stat_res_body = client.post(stat_url, headers=headers, body=stat_payload_project)
        assert stat_status == 200
        my_images = getattr(stat_res_body, 'my_images', stat_res_body.get('my_images', 0) if isinstance(stat_res_body, dict) else 0)
        shared_images = getattr(stat_res_body, 'shared_images', stat_res_body.get('shared_images', 0) if isinstance(stat_res_body, dict) else 0)
        assert isinstance(my_images, int) and my_images >= 0
        assert isinstance(shared_images, int) and shared_images >= 0
        print(f"✓ Statistic (project) my_images: {my_images}, shared_images: {shared_images}")

        stat_payload_org = {"target_type": "organization", "target_id": ORG_ID}
        stat_status_org, _, stat_res_body_org = client.post(stat_url, headers=headers, body=stat_payload_org)
        assert stat_status_org == 200
        my_images_org = getattr(stat_res_body_org, 'my_images', stat_res_body_org.get('my_images', 0) if isinstance(stat_res_body_org, dict) else 0)
        shared_images_org = getattr(stat_res_body_org, 'shared_images', stat_res_body_org.get('shared_images', 0) if isinstance(stat_res_body_org, dict) else 0)
        assert isinstance(my_images_org, int) and my_images_org >= 0
        assert isinstance(shared_images_org, int) and shared_images_org >= 0
        print(f"✓ Statistic (organization) my_images: {my_images_org}, shared_images: {shared_images_org}")

    @pytest.mark.regression
    def test_image_failover(self, ctx):
        print("\n🚀 Starting image failover test...\n")

        os.environ["FAKE_REGISTRY"] = "true"

        db = ctx.pgsql_database("PlatformPgsqlDB")

        pending_image_id = "3cc25668-1fd3-4e6d-bd7a-6293fdd1c801"
        running_image_id = "f6132bb8-1d1e-4cc7-9dc4-0d23d92bca02"

        pending_suffix = uuid.uuid4().hex[:6]
        running_suffix = uuid.uuid4().hex[:6]

        pending_repo = f"user-11/failover-pending-{pending_suffix}:autotest"
        running_repo = f"user-11/failover-running-{running_suffix}:autotest"

        db.execute(
            f"""
            DELETE FROM image_operations
            WHERE target_id IN ('{pending_image_id}', '{running_image_id}')
            """,
            False,
        )
        print("✓ Cleared historical operations for target images")

        db.execute(
            f"""
            UPDATE images
            SET status = 2,
                source_type = 1,
                source_from = '{SOURCE_IMAGE}',
                name = 'failover-pending-{pending_suffix}',
                tag = 'autotest',
                fqin = '{pending_repo}',
                updated_at = NOW()
            WHERE id = '{pending_image_id}'
            """,
            False,
        )

        db.execute(
            f"""
            UPDATE images
            SET status = 2,
                source_type = 1,
                source_from = '{SOURCE_IMAGE}',
                name = 'failover-running-{running_suffix}',
                tag = 'autotest',
                fqin = '{running_repo}',
                updated_at = NOW()
            WHERE id = '{running_image_id}'
            """,
            False,
        )
        print("✓ Updated image metadata to simulate pending/running states")

        pending_operation_id = str(uuid.uuid4())
        running_operation_id = str(uuid.uuid4())

        db.execute(
            f"""
            INSERT INTO image_operations (
                id, target_id, target_type, operation_type, status,
                message, progress, creator_id, created_at
            ) VALUES (
                '{pending_operation_id}', '{pending_image_id}', 1, 1, 1,
                '', 0, 11, NOW() - INTERVAL '5 minutes'
            )
            """,
            False,
        )
        print(f"✓ Inserted pending operation {pending_operation_id}")

        db.execute(
            f"""
            INSERT INTO image_operations (
                id, target_id, target_type, operation_type, status,
                message, progress, creator_id, created_at, started_at, updated_at
            ) VALUES (
                '{running_operation_id}', '{running_image_id}', 1, 1, 2,
                '', 50, 11,
                NOW() - INTERVAL '10 minutes',
                NOW() - INTERVAL '9 minutes',
                NOW() - INTERVAL '8 minutes'
            )
            """,
            False,
        )
        print(f"✓ Inserted running operation {running_operation_id}")

        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        print("✓ ImageWorker service started for failover verification")

        def _fetch_image_status(image_id):
            rows = db.execute(
                f"SELECT status FROM images WHERE id = '{image_id}'"
            )
            return int(rows[0][0]) if rows else None

        def _fetch_operation(op_id):
            rows = db.execute(
                f"SELECT status, progress FROM image_operations WHERE id = '{op_id}'"
            )
            if not rows:
                return None, None
            status, progress = rows[0]
            return int(status), int(progress)

        def _wait(condition):
            timeout = 5
            deadline = time.time() + timeout
            while time.time() < deadline:
                if condition():
                    return True
                time.sleep(1)
            return False

        assert _wait(lambda: _fetch_image_status(pending_image_id) == 1), "pending image did not reach active status"
        assert _wait(lambda: _fetch_image_status(running_image_id) == 1), "running image did not reach active status"
        print("✓ Both images recovered to active status")

        pending_status, pending_progress = _fetch_operation(pending_operation_id)
        running_status, running_progress = _fetch_operation(running_operation_id)

        assert pending_status == 3 and pending_progress == 100, "pending operation not completed"
        assert running_status == 3 and running_progress == 100, "running operation not completed"
        print("✓ Operations progressed to success with 100% progress")

        print("\n✅ Image failover test completed successfully\n")