import os
import time
import uuid

import pytest

from urllib.parse import urlencode
from test.localfvt.utils import (get_request_header, SORT_ORDER_ASC, SORT_ORDER_DESC, SORT_FIELD_CREATED_AT,
                                 OWNER_TYPE_USER, OWNER_TYPE_PROJECT, OWNER_TYPE_ORGANIZATION, OWNER_TYPE_PLATFORM)


ORG_ID = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
PROJECT_ID = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
SOURCE_IMAGE = "hub.bjuci.io/library/hello-world:latest"
CREATOR_NAME = "测试用户3"
PROJECT_NAME = "项目A"
ORGANIZATION_NAME = "组织1"
SAVE_SOURCE_IMAGE_ID = "3cc25668-1fd3-4e6d-bd7a-6293fdd1c801"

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


def _make_step_logger(prefix="Step"):
    counter = {"value": 1}
    reset = "\033[0m"
    step_color = "\033[36m"
    result_color = "\033[32m"

    def log_step(message):
        print(
            f"\n{step_color}➡️  [{prefix} {counter['value']}] {message}{reset}"
        )
        counter["value"] += 1

    def log_result(message):
        print(f"{result_color}✅ [Result] {message}{reset}")

    return log_step, log_result

class TestImageService:
    """Image Service tests"""

    @pytest.mark.smoke
    @pytest.mark.regression
    def test_image_lifecycle_should_succeed(self, ctx, platform_auth_headers):
        """Image Service verification test - full lifecycle"""
        log_step, log_result = _make_step_logger()

        print("\n🚀 Starting image lifecycle test...\n")
        log_step("Start PlatformCenter, QuotaManagerServer, and ImageWorker services")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        log_result("All core services are running")

        log_step("Prepare client and authorization headers")
        client = platformcenter.client(endpoint="restful")
        auth_headers = platform_auth_headers["testuser-3"]
        headers = _build_headers(auth_headers)
        log_result("REST client and headers ready")

        log_step("Create custom image and verify lifecycle operations")
        created_image_id = self._create_image(client, headers)
        get_url = f"/api/v2/images/{created_image_id}"
        image = self._poll_and_verify_image(client, get_url, headers)
        self._list_image(client, headers, created_image_id)
        self._update_image(client, headers, created_image_id, get_url)
        grpc_client = platformcenter.client(endpoint="grpc", service="ImageService")
        self._get_image_fqin(grpc_client, auth_headers, created_image_id)
        shared_image_id = self._share_image(client, headers, created_image_id)
        self._delete_image(client, headers, created_image_id, get_url)
        log_result("Image create, query, update, share, and delete flow completed")

    # Use project admin credentials for cleanup per testdata/00-base.sql permissions
        log_step("Run gRPC cleanup and verify statistics")
        cleanup_headers = platform_auth_headers["testuser-3"]
        self._cleanup_images(grpc_client, cleanup_headers)
        self._stat_images(client, headers)
        log_result("Cleanup and statistics APIs behaved as expected")
        print("\n✓ Full image lifecycle tests passed\n")

    def _create_image(self, client, headers):
        print("\n=== Image creation test ===")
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
        assert image.owner_type == OWNER_TYPE_USER
        assert len(image.labels) == 2
        label_keys = [label.key for label in image.labels]
        assert "environment" in label_keys
        assert "framework" in label_keys
        creator_name = getattr(image, "creator_name", None)
        project_name = getattr(image, "project_name", None)
        organization_name = getattr(image, "organization_name", None)
        assert creator_name == CREATOR_NAME, f"Unexpected creator_name: {creator_name}"
        assert project_name == PROJECT_NAME, f"Unexpected project_name: {project_name}"
        assert organization_name == ORGANIZATION_NAME, f"Unexpected organization_name: {organization_name}"
        print("✓ Image properties verified")
        return image

    def _list_image(self, client, headers, created_image_id):
        print("\n=== Image listing test ===")
        list_url = "/api/v2/images"
        list_status, _, list_res_body = client.get(list_url, headers=headers)
        assert list_status == 200
        assert hasattr(list_res_body, 'images')
        image_ids = [img.id for img in getattr(list_res_body, 'images', [])]
        assert created_image_id in image_ids
        assert len(image_ids) > 0
        print(f"✓ Created image found in list: {created_image_id}")

        # Add check for "copying" status filter
        print("\n=== Image listing with status 'copying' test ===")
        list_url_copying = "/api/v2/images?status=copying"
        list_status_copying, _, _ = client.get(list_url_copying, headers=headers)
        assert list_status_copying == 200
        print("✓ List images with status 'copying' returned 200 OK")

    def _update_image(self, client, headers, created_image_id, get_url):
        print("\n=== Image update test ===")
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
        print("\n=== gRPC GetImageFQIN test ===")
        import aipilot.v2.platformcenter.imagemanager.image_pb2 as image_pb2  # type: ignore[import]
        import aipilot.v2.common.header_pb2 as header_pb2  # type: ignore[import]
        hdr = header_pb2.Header(
            user=header_pb2.User(id=11),
            token=auth_headers.get('Authorization', "Basic YWRtaW46YWRtaW4="),
        )
        req = image_pb2.GetImageFQINRequest(header=hdr, id=created_image_id)
        resp = grpc_client.GetImageFQIN(req)
        assert resp is not None and hasattr(resp, 'fqin') and resp.fqin is not None
        assert hasattr(resp, 'type') and resp.type == "custom"
        print(f"✓ GetImageFQIN returned: '{resp.fqin}'")

    def _share_image(self, client, headers, created_image_id):
        print("\n=== Image share test ===")
        share_url = f"/api/v2/images/{created_image_id}/share"
        share_payload = {
            "owner_type": OWNER_TYPE_PROJECT,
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
        assert shared_image.owner_type == OWNER_TYPE_PROJECT
        assert shared_image.owner_id == PROJECT_ID
        shared_labels = {l.key: l.value for l in shared_image.labels}
        assert shared_labels["environment"] == "prod"
        assert "obsolete" not in shared_labels
        print("✓ ShareImage test passed")
        return shared_image_id

    def _delete_image(self, client, headers, created_image_id, get_url):
        print("\n=== Image delete test ===")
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
        print("\n=== gRPC CleanupImages test ===")
        import aipilot.v2.common.pm_delete_pb2 as pm_delete_pb2  # type: ignore[import]
        import aipilot.v2.common.header_pb2 as header_pb2  # type: ignore[import]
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
        print("\n=== Image statistics test ===")
        stat_url = "/api/v2/images/statistics"
        def _parse_counts(body):
            my = getattr(body, "my_images", None)
            shared = getattr(body, "shared_images", None)
            if my is None and isinstance(body, dict):
                my = body.get("my_images", 0)
            if shared is None and isinstance(body, dict):
                shared = body.get("shared_images", 0)
            my = my if isinstance(my, int) else 0
            shared = shared if isinstance(shared, int) else 0
            return my, shared

        stat_status, _, stat_res_body = client.get(stat_url, headers=headers)
        assert stat_status == 200
        my_images, shared_images = _parse_counts(stat_res_body)
        assert my_images >= 0 and shared_images >= 0
        print(f"✓ Statistic (project) my_images: {my_images}, shared_images: {shared_images}")

        org_headers = dict(headers)
        org_headers.pop("Project-ID", None)
        org_headers["X-Request-ID"] = str(uuid.uuid4())

        stat_status_org, _, stat_res_body_org = client.get(stat_url, headers=org_headers)
        assert stat_status_org == 200
        my_images_org, shared_images_org = _parse_counts(stat_res_body_org)
        assert my_images_org >= 0 and shared_images_org >= 0
        print(f"✓ Statistic (organization) my_images: {my_images_org}, shared_images: {shared_images_org}")

    @pytest.mark.regression
    def test_image_failover(self, ctx):
        log_step, log_result = _make_step_logger()

        print("\n🚀 Starting image failover test...\n")

        log_step("Enable FAKE_REGISTRY and obtain database connection")
        os.environ["FAKE_REGISTRY"] = "true"

        db = ctx.pgsql_database("PlatformPgsqlDB")
        log_result("Environment flag set and database connection ready")

        pending_image_id = "3cc25668-1fd3-4e6d-bd7a-6293fdd1c801"
        running_image_id = "f6132bb8-1d1e-4cc7-9dc4-0d23d92bca02"

        pending_suffix = uuid.uuid4().hex[:6]
        running_suffix = uuid.uuid4().hex[:6]

        pending_repo = f"user-11/failover-pending-{pending_suffix}:autotest"
        running_repo = f"user-11/failover-running-{running_suffix}:autotest"

        log_step("Clean stale operations and reset image state")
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

        log_step("Insert simulated operation records")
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

        log_step("Start ImageWorker service and watch for recovery")
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        log_result("ImageWorker is running, awaiting self-healing")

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

        def _wait(condition, timeout=5, interval=1):
            deadline = time.time() + timeout
            while time.time() < deadline:
                if condition():
                    return True
                time.sleep(interval)
            return False

        assert _wait(lambda: _fetch_image_status(pending_image_id) == 1), "pending image did not reach active status"
        assert _wait(lambda: _fetch_image_status(running_image_id) == 1), "running image did not reach active status"
        log_result("Both recovering images returned to Active status")

        assert _wait(
            lambda: _fetch_operation(pending_operation_id) == (3, 100),
            timeout=30,
            interval=2,
        ), "pending operation not completed"
        assert _wait(
            lambda: _fetch_operation(running_operation_id) == (3, 100),
            timeout=30,
            interval=2,
        ), "running operation not completed"

        pending_status, pending_progress = _fetch_operation(pending_operation_id)
        running_status, running_progress = _fetch_operation(running_operation_id)

        log_result("Operations completed successfully with 100% progress")

        print("\n✅ Image failover test completed successfully\n")

    @pytest.mark.regression
    def test_image_api_authorization(self, ctx, platform_auth_headers):
        """Verify image APIs enforce authorization across owner scopes."""
        log_step, log_result = _make_step_logger()

        print("\n🚀 Starting IAM integration test...\n")

        log_step("Start required services and create clients")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()

        client = platformcenter.client(endpoint="restful")
        log_result("PlatformCenter, QuotaManagerServer, and ImageWorker are ready; REST client initialized")

        log_step("Prepare request headers for different identities")
        owner_headers = _build_headers(platform_auth_headers["testuser-3"])
        project_member_headers = _build_headers(platform_auth_headers["testuser-4"])
        outsider_headers = _build_headers(platform_auth_headers["testuser-7"])
        log_result("Owner, project member, and external user headers ready")

        def _create_image_unique(headers, name_hint):
            image_name = f"auth-{name_hint}-{uuid.uuid4().hex[:6]}"
            image_tag = f"v{uuid.uuid4().hex[:4]}"
            payload = {
                "name": image_name,
                "tag": image_tag,
                "from": SOURCE_IMAGE,
                "used_for": ["training"],
                "description": f"Authorization test image {name_hint}",
                "labels": [{"key": "suite", "value": "auth"}],
                "source_type": "import",
            }
            status, _, body = client.post("/api/v2/images", headers=headers, body=payload)
            assert status == 200, f"expected create success for {name_hint}, got {status}"
            assert hasattr(body, "id"), "create response missing image id"
            return body.id

        def _wait_active(image_id, headers, expect_status="active"):
            url = f"/api/v2/images/{image_id}"
            image = _poll_image_status(client, url, headers, expect_status, timeout=60, interval=5)
            assert image is not None, f"image {image_id} did not reach {expect_status}"
            return url

        def _expect_status(method, url, headers, expected, **kwargs):
            status, _, _ = method(url, headers=headers, **kwargs)
            assert status == expected, f"expected {expected} for {url}, got {status}"

        def _list_image_ids(headers, params=None):
            query_params = {"paging.page_size": 50}
            if params:
                for key, value in params.items():
                    query_params[key] = value
            query = urlencode(query_params, doseq=True)
            path = "/api/v2/images"
            if query:
                path = f"{path}?{query}"
            status, _, body = client.get(path, headers=headers)
            assert status == 200, f"expected 200 for list images, got {status}"
            images = getattr(body, "images", None)
            if images is None and isinstance(body, dict):
                images = body.get("images", [])
            images = images or []
            return [getattr(img, "id", None) for img in images if getattr(img, "id", None)]

        log_step("Create a user image and wait for Active status")
        user_image_id = _create_image_unique(owner_headers, OWNER_TYPE_USER)
        user_image_url = _wait_active(user_image_id, owner_headers)
        log_result(f"User image {user_image_id} activated successfully")

        unauth_payload = {
            "name": f"auth-deny-{uuid.uuid4().hex[:6]}",
            "tag": "vdenied",
            "from": SOURCE_IMAGE,
            "used_for": ["training"],
            "description": "Should be denied",
            "labels": [{"key": "suite", "value": "auth"}],
            "source_type": "import",
        }
        log_step("Verify unauthorized users cannot create images")
        status, _, _ = client.post("/api/v2/images", headers=outsider_headers, body=unauth_payload)
        assert status == 403, f"outsider create expected 403, got {status}"
        log_result("External user create request returned 403 as expected")

        log_step("Check access control: deny outsiders, allow owner")
        status, _, _ = client.get(user_image_url, headers=outsider_headers)
        assert status == 403, f"outsider view user image expected 403, got {status}"
        status, _, user_get_body = client.get(user_image_url, headers=owner_headers)
        assert status == 200, f"project owner should view user image, got {status}"
        assert getattr(user_get_body, "image", None) is not None, "expected image payload"
        log_result("Access control validated: outsider 403, owner 200")

        share_url = f"/api/v2/images/{user_image_id}/share"
        project_share_payload = {
            "owner_type": OWNER_TYPE_PROJECT,
            "owner_id": PROJECT_ID,
            "name": f"auth-shared-project-{uuid.uuid4().hex[:4]}",
            "tag": f"v{uuid.uuid4().hex[:4]}",
            "description": "shared to project",
        }
        log_step("Validate project-level sharing permissions")
        status, _, _ = client.post(share_url, headers=project_member_headers, body=project_share_payload)
        assert status == 403, f"non-owner share should be forbidden, got {status}"

        status, _, project_share_body = client.post(share_url, headers=owner_headers, body=project_share_payload)
        assert status == 200, f"owner share to project should succeed, got {status}"
        assert hasattr(project_share_body, "id"), "project share missing id"
        project_image_id = project_share_body.id
        project_image_url = _wait_active(project_image_id, owner_headers)
        log_result(f"Project image {project_image_id} shared successfully")

        org_share_payload = {
            "owner_type": OWNER_TYPE_ORGANIZATION,
            "owner_id": ORG_ID,
            "name": f"auth-shared-org-{uuid.uuid4().hex[:4]}",
            "tag": f"v{uuid.uuid4().hex[:4]}",
            "description": "shared to org",
        }
        log_step("Validate organization-level sharing permissions")
        status, _, org_share_body = client.post(share_url, headers=owner_headers, body=org_share_payload)
        assert status == 200, f"owner share to organization should succeed, got {status}"
        assert hasattr(org_share_body, "id"), "organization share missing id"
        org_image_id = org_share_body.id
        org_image_url = _wait_active(org_image_id, owner_headers)
        log_result(f"Organization image {org_image_id} shared successfully")

        admin_headers = dict(owner_headers)
        admin_headers["In-Management-Mode"] = True

        log_step("Confirm owner list responses include shared project and organization images")
        owner_project_ids = _list_image_ids(owner_headers, {"owner_type": [OWNER_TYPE_PROJECT]})
        owner_org_ids = _list_image_ids(owner_headers, {"owner_type": [OWNER_TYPE_ORGANIZATION]})
        assert project_image_id in owner_project_ids, "owner should list project shared image"
        assert org_image_id in owner_org_ids, "owner should list organization shared image"
        log_result("Owner listing covers project and organization images")

        log_step("Ensure outsider cannot list shared images in user mode")
        outsider_project_ids = _list_image_ids(outsider_headers, {"owner_type": [OWNER_TYPE_PROJECT]})
        outsider_org_ids = _list_image_ids(outsider_headers, {"owner_type": [OWNER_TYPE_ORGANIZATION]})
        assert project_image_id not in outsider_project_ids, "outsider must not list project shared image in user mode"
        assert org_image_id not in outsider_org_ids, "outsider must not list organization shared image in user mode"
        log_result("User mode listings exclude unauthorized shared images")

        log_step("Ensure outsider cannot list shared images in console mode")
        outsider_console_project_ids = _list_image_ids(
            outsider_headers,
            {"owner_type": [OWNER_TYPE_PROJECT], "mode": "console"},
        )
        outsider_console_org_ids = _list_image_ids(
            outsider_headers,
            {"owner_type": [OWNER_TYPE_ORGANIZATION], "mode": "console"},
        )
        assert len(outsider_console_org_ids) == 0, "outsider console listing should be empty for organization scope"
        assert project_image_id not in outsider_console_project_ids, "outsider must not list project image in console mode"
        assert org_image_id not in outsider_console_org_ids, "outsider must not list organization image in console mode"
        log_result("Console mode listings exclude unauthorized shared images")

        log_step("Validate share target restrictions for project images")
        same_project_payload = {
            "owner_type": OWNER_TYPE_PROJECT,
            "owner_id": PROJECT_ID,
            "name": f"invalid-project-share-{uuid.uuid4().hex[:6]}",
            "tag": f"v{uuid.uuid4().hex[:4]}",
            "description": "should fail sharing to same project",
        }
        status, _, _ = client.post(
            f"/api/v2/images/{project_image_id}/share",
            headers=admin_headers,
            body=same_project_payload,
        )
        assert status == 400, f"expected 400 when sharing project image to same project, got {status}"

        project_to_user_payload = {
            "owner_type": OWNER_TYPE_USER,
            "owner_id": "11",
            "name": f"invalid-project-user-{uuid.uuid4().hex[:6]}",
            "tag": f"v{uuid.uuid4().hex[:4]}",
            "description": "should fail sharing project image to user",
        }
        status, _, _ = client.post(
            f"/api/v2/images/{project_image_id}/share",
            headers=admin_headers,
            body=project_to_user_payload,
        )
        assert status == 400, f"expected 400 when sharing project image to user, got {status}"
        log_result("Project image share rejected same-scope and user targets")

        log_step("Validate share target restrictions for organization images")
        same_org_payload = {
            "owner_type": OWNER_TYPE_ORGANIZATION,
            "owner_id": ORG_ID,
            "name": f"invalid-org-share-{uuid.uuid4().hex[:6]}",
            "tag": f"v{uuid.uuid4().hex[:4]}",
            "description": "should fail sharing to same organization",
        }
        status, _, _ = client.post(
            f"/api/v2/images/{org_image_id}/share",
            headers=admin_headers,
            body=same_org_payload,
        )
        assert status == 400, f"expected 400 when sharing org image to same org, got {status}"

        org_to_project_payload = {
            "owner_type": OWNER_TYPE_PROJECT,
            "owner_id": PROJECT_ID,
            "name": f"invalid-org-project-{uuid.uuid4().hex[:6]}",
            "tag": f"v{uuid.uuid4().hex[:4]}",
            "description": "should fail sharing organization image to project",
        }
        status, _, _ = client.post(
            f"/api/v2/images/{org_image_id}/share",
            headers=admin_headers,
            body=org_to_project_payload,
        )
        assert status == 400, f"expected 400 when sharing org image to project, got {status}"

        org_to_user_payload = {
            "owner_type": OWNER_TYPE_USER,
            "owner_id": "11",
            "name": f"invalid-org-user-{uuid.uuid4().hex[:6]}",
            "tag": f"v{uuid.uuid4().hex[:4]}",
            "description": "should fail sharing organization image to user",
        }
        status, _, _ = client.post(
            f"/api/v2/images/{org_image_id}/share",
            headers=admin_headers,
            body=org_to_user_payload,
        )
        assert status == 400, f"expected 400 when sharing org image to user, got {status}"
        log_result("Organization image share rejected same-scope and down-scope targets")

        platform_share_payload = {
            "owner_type": OWNER_TYPE_PLATFORM,
            "owner_id": "platform",
            "name": f"auth-shared-platform-{uuid.uuid4().hex[:4]}",
            "tag": f"v{uuid.uuid4().hex[:4]}",
            "description": "shared to platform",
        }
        log_step("Validate platform-level sharing restrictions")
        status, _, _ = client.post(share_url, headers=owner_headers, body=platform_share_payload)
        assert status == 200, f"share to platform expected 200, got {status}"
        log_result("Platform-level share succeeded as expected")

        log_step("Confirm project sharing access rules")
        status, _, _ = client.get(project_image_url, headers=project_member_headers)
        assert status == 200, "project member should view shared project image"
        status, _, _ = client.get(project_image_url, headers=outsider_headers)
        assert status == 403, "outsider should not view shared project image"
        log_result("Project member succeeded, outsider denied")

        log_step("Confirm organization sharing access rules")
        status, _, _ = client.get(org_image_url, headers=owner_headers)
        assert status == 200, "organization admin should view shared org image"
        status, _, _ = client.get(org_image_url, headers=outsider_headers)
        assert status == 403, "outsider should not view shared org image"
        log_result("Organization admin succeeded, outsider denied")

        user_update_payload = {
            "description": "updated by owner",
            "labels": [{"key": "suite", "value": "auth-owner"}],
        }
        log_step("Check image update permissions")
        status, _, _ = client.patch(user_image_url, headers=owner_headers, body=user_update_payload)
        assert status == 200, "owner should update user image"
        deny_update_payload = {
            "description": "unauthorized update",
            "labels": [{"key": "suite", "value": "denied"}],
        }
        status, _, _ = client.patch(user_image_url, headers=project_member_headers, body=deny_update_payload)
        assert status == 403, "non-owner should not update user image"
        log_result("Update permissions validated: owner 200, member 403")

        project_update_payload = {
            "description": "project share updated",
            "labels": [{"key": "suite", "value": "project"}],
        }
        log_step("Validate shared project image updates under management mode")
        status, _, _ = client.patch(project_image_url, headers=admin_headers, body=project_update_payload)
        assert status == 200, "project admin should update shared project image"
        status, _, _ = client.patch(project_image_url, headers=project_member_headers, body=deny_update_payload)
        assert status == 403, "project normal user should not update shared project image"
        log_result("Project shared image update permissions confirmed")

        org_update_payload = {
            "description": "organization share updated",
            "labels": [{"key": "suite", "value": "organization"}],
        }
        log_step("Validate shared organization image update permissions")
        status, _, _ = client.patch(org_image_url, headers=admin_headers, body=org_update_payload)
        assert status == 200, "organization admin should update shared org image"
        status, _, _ = client.patch(org_image_url, headers=project_member_headers, body=deny_update_payload)
        assert status == 403, "organization normal user should not update shared org image"
        log_result("Organization shared image update permissions confirmed")

        log_step("Verify project admin can delete member's image in management mode")
        member_image_id = _create_image_unique(project_member_headers, "member-img")
        member_image_url = _wait_active(member_image_id, project_member_headers)

        # Admin (who is not owner) cannot delete in normal mode
        _expect_status(client.delete, member_image_url, owner_headers, 403)

        # Admin can delete in management mode
        status, _, del_body = client.delete(member_image_url, headers=admin_headers)
        assert status == 200, "project admin should delete member image in management mode"

        # Wait for deletion
        elapsed = 0
        delete_timeout = 20
        delete_interval = 2
        while elapsed < delete_timeout:
            get_status, _, _ = client.get(member_image_url, headers=project_member_headers)
            if get_status == 404:
                break
            time.sleep(delete_interval)
            elapsed += delete_interval
        else:
            raise AssertionError("member image not deleted by admin within timeout")
        log_result("Project admin deleted member image in management mode")

        _expect_status(client.delete, user_image_url, project_member_headers, 403)

        delete_timeout = 20
        delete_interval = 2

        log_step("Delete user image and wait for cleanup")
        status, _, delete_body = client.delete(user_image_url, headers=owner_headers)
        assert status == 200, "owner delete user image should succeed"
        assert hasattr(delete_body, "operation_id"), "delete user image missing operation id"
        elapsed = 0
        while elapsed < delete_timeout:
            get_status, _, _ = client.get(user_image_url, headers=owner_headers)
            if get_status == 404:
                break
            time.sleep(delete_interval)
            elapsed += delete_interval
        else:
            raise AssertionError("user image not deleted within timeout")
        log_result("User image deletion and 404 verification succeeded")

        _expect_status(client.delete, project_image_url, project_member_headers, 403)
        log_step("Delete shared project image and wait for 404")
        status, _, delete_body = client.delete(project_image_url, headers=admin_headers)
        assert status == 200, "project admin should delete shared project image"
        assert hasattr(delete_body, "operation_id"), "delete project image missing operation id"
        elapsed = 0
        while elapsed < delete_timeout:
            get_status, _, _ = client.get(project_image_url, headers=owner_headers)
            if get_status == 404:
                break
            time.sleep(delete_interval)
            elapsed += delete_interval
        else:
            raise AssertionError("project image not deleted within timeout")
        log_result("Shared project image deletion verified")

        _expect_status(client.delete, org_image_url, project_member_headers, 403)
        log_step("Delete shared organization image and wait for 404")
        status, _, delete_body = client.delete(org_image_url, headers=admin_headers)
        assert status == 200, "organization admin should delete shared org image"
        assert hasattr(delete_body, "operation_id"), "delete org image missing operation id"
        elapsed = 0
        while elapsed < delete_timeout:
            get_status, _, _ = client.get(org_image_url, headers=owner_headers)
            if get_status == 404:
                break
            time.sleep(delete_interval)
            elapsed += delete_interval
        else:
            raise AssertionError("organization image not deleted within timeout")
        log_result("Shared organization image deletion verified")

        print("\n✅ Image API authorization tests completed successfully\n")

    @pytest.mark.regression
    def test_image_quota_enforcement(self, ctx, platform_auth_headers):
        """Verify image creation enforces quota limits."""
        log_step, log_result = _make_step_logger()

        print("\n🚀 Starting image quota enforcement test...\n")

        log_step("Enable FAKE_REGISTRY and start required services")
        original_fake_registry = os.environ.get("FAKE_REGISTRY")
        os.environ["FAKE_REGISTRY"] = "true"

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()

        client = platformcenter.client(endpoint="restful")
        log_result("PlatformCenter, QuotaManagerServer, and ImageWorker are ready")

        log_step("Prepare headers for different roles and connect to the database")
        user_headers = _build_headers(platform_auth_headers["testuser-5"])
        elevated_headers = dict(user_headers)
        elevated_headers["In-Management-Mode"] = True
        admin_headers = dict(platform_auth_headers["admin"])
        admin_headers["In-Management-Mode"] = True

        db = ctx.pgsql_database("PlatformPgsqlDB")
        user_id = 7
        user_owner_id = str(user_id)
        USER_OWNER_TYPE = 1
        PROJECT_OWNER_TYPE = 2
        log_result("REST client, Postgres connection, and headers ready")

        log_step("Adjust and record baseline quota and usage if needed")

        def _sum_usage(owner_type, owner_id):
            rows = db.execute(
                f"""
                SELECT COALESCE(SUM(size), 0)
                FROM images
                WHERE owner_type = {owner_type}
                  AND owner_id = '{owner_id}'
                  AND deleted_at IS NULL
                  AND status = 1
                """
            )
            value = rows[0][0] if rows and rows[0][0] is not None else 0
            return int(value)

        def _wait_usage(owner_type, owner_id, expected, timeout=5):
            deadline = time.time() + timeout
            last = None
            while time.time() < deadline:
                current = _sum_usage(owner_type, owner_id)
                last = current
                if current == expected:
                    return current
                time.sleep(1)
            assert last == expected, (
                f"expected usage {expected} for owner {owner_id}, got {last}"
            )

        def _get_image_size(image_id):
            rows = db.execute(
                f"SELECT size FROM images WHERE id = '{image_id}'"
            )
            assert rows, f"image {image_id} has no size record"
            size = rows[0][0]
            assert size is not None, f"image {image_id} size is NULL"
            return int(size)

        created_image_id = None
        shared_image_id = None
        quota_updated = False
        orig_asset_quota_gib = 0
        orig_dev_quota_gib = 0
        try:
            qm_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")
            import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2  # type: ignore[import]
            import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2  # type: ignore[import]

            quota_req = quota_manager_pb2.ListStorageQuotaRequest(
                user_storage_info_list=[
                    quota_meta_pb2.UserStorageInfo(
                        user_id=user_id,
                        project_id=PROJECT_ID,
                    )
                ]
            )
            quota_resp = qm_client.ListUserStorageQuota(quota_req)
            if user_id in quota_resp.storage_quota_map[PROJECT_ID].user_storage_quota_map:
                user_quota = quota_resp.storage_quota_map[PROJECT_ID].user_storage_quota_map[user_id]
                orig_asset_quota_gib = int(user_quota.asset_storage_quota_gib)
                orig_dev_quota_gib = int(user_quota.development_storage_quota_gib)

            target_asset_quota = max(orig_asset_quota_gib, 1)
            target_dev_quota = max(orig_dev_quota_gib, 1)
            if (
                target_asset_quota != orig_asset_quota_gib
                or target_dev_quota != orig_dev_quota_gib
            ):
                quota_payload = {
                    "user_storage_quota": {
                        "user_id": user_id,
                        "project_id": PROJECT_ID,
                        "organization_id": ORG_ID,
                        "development_storage_quota_gib": target_dev_quota,
                        "asset_storage_quota_gib": target_asset_quota,
                    }
                }
                status, _, _ = client.post(
                    "/api/v2/storage_quota",
                    headers=admin_headers,
                    body=quota_payload,
                )
                assert status == 200, f"failed to adjust user quota: {status}"
                quota_updated = True

            base_user_usage = _sum_usage(USER_OWNER_TYPE, user_owner_id)
            base_project_usage = _sum_usage(PROJECT_OWNER_TYPE, PROJECT_ID)
            log_result(
                "Baseline usage captured and quotas raised when necessary"
            )

            log_step("Create a user image and verify quota increase")
            image_name = f"quota-user-{uuid.uuid4().hex[:8]}"
            image_tag = f"v{uuid.uuid4().hex[:6]}"
            create_payload = {
                "name": image_name,
                "tag": image_tag,
                "from": SOURCE_IMAGE,
                "used_for": ["training"],
                "description": "Quota enforcement image",
                "labels": [{"key": "suite", "value": "quota"}],
                "source_type": "import",
            }
            status, _, create_res_body = client.post(
                "/api/v2/images",
                headers=user_headers,
                body=create_payload,
            )
            assert status == 200, f"create image failed: {status}"
            created_image_id = create_res_body.id
            create_get_url = f"/api/v2/images/{created_image_id}"
            _poll_image_status(
                client,
                create_get_url,
                user_headers,
                expect_status="active",
                timeout=60,
                interval=5,
            )

            created_size = _get_image_size(created_image_id)
            assert created_size > 0
            _wait_usage(
                USER_OWNER_TYPE,
                user_owner_id,
                base_user_usage + created_size,
            )
            log_result("User image creation succeeded and usage increased")

            log_step("Share the image to the project and validate usage increase")
            project_share_payload = {
                "owner_type": OWNER_TYPE_PROJECT,
                "owner_id": PROJECT_ID,
                "name": f"quota-share-{uuid.uuid4().hex[:6]}",
                "tag": f"v{uuid.uuid4().hex[:4]}",
                "description": "shared for quota test",
            }
            share_status, _, share_res_body = client.post(
                f"/api/v2/images/{created_image_id}/share",
                headers=user_headers,
                body=project_share_payload,
            )
            assert share_status == 200, f"share image failed: {share_status}"
            shared_image_id = share_res_body.id
            share_get_url = f"/api/v2/images/{shared_image_id}"
            _poll_image_status(
                client,
                share_get_url,
                user_headers,
                expect_status="active",
                timeout=60,
                interval=5,
            )

            shared_size = _get_image_size(shared_image_id)
            assert shared_size == created_size
            _wait_usage(
                PROJECT_OWNER_TYPE,
                PROJECT_ID,
                base_project_usage + shared_size,
            )
            _wait_usage(
                USER_OWNER_TYPE,
                user_owner_id,
                base_user_usage + created_size,
            )
            log_result("Project and user usage reflect the shared image size")

            log_step("Delete shared image and confirm project usage restored")
            del_status, _, _ = client.delete(
                share_get_url,
                headers=elevated_headers,
            )
            assert del_status == 200, f"delete shared image failed: {del_status}"
            delete_deadline = time.time() + 30
            last_status = None
            while time.time() < delete_deadline:
                last_status, _, _ = client.get(share_get_url, headers=user_headers)
                if last_status == 404:
                    break
                time.sleep(2)
            assert last_status == 404, "shared image not deleted in time"
            _wait_usage(PROJECT_OWNER_TYPE, PROJECT_ID, base_project_usage)
            log_result("Project usage returned to baseline after shared image deletion")

            log_step("Delete user image and confirm usage restored")
            del_status, _, _ = client.delete(
                create_get_url,
                headers=user_headers,
            )
            assert del_status == 200, f"delete image failed: {del_status}"
            delete_deadline = time.time() + 30
            last_status = None
            while time.time() < delete_deadline:
                last_status, _, _ = client.get(create_get_url, headers=user_headers)
                if last_status == 404:
                    break
                time.sleep(2)
            assert last_status == 404, "user image not deleted in time"
            _wait_usage(USER_OWNER_TYPE, user_owner_id, base_user_usage)
            log_result("User usage returned to baseline after image deletion")
        finally:
            if shared_image_id:
                try:
                    client.delete(f"/api/v2/images/{shared_image_id}", headers=elevated_headers)
                except Exception:  # noqa: BLE001
                    pass
            if created_image_id:
                try:
                    client.delete(f"/api/v2/images/{created_image_id}", headers=user_headers)
                except Exception:  # noqa: BLE001
                    pass
            if quota_updated:
                log_step("Restore original user quota values")
                revert_payload = {
                    "user_storage_quota": {
                        "user_id": user_id,
                        "project_id": PROJECT_ID,
                        "organization_id": ORG_ID,
                        "development_storage_quota_gib": orig_dev_quota_gib,
                        "asset_storage_quota_gib": orig_asset_quota_gib,
                    }
                }
                client.post(
                    "/api/v2/storage_quota",
                    headers=admin_headers,
                    body=revert_payload,
                )
                log_result("User quota restored to initial values")
            if original_fake_registry is None:
                os.environ.pop("FAKE_REGISTRY", None)
            else:
                os.environ["FAKE_REGISTRY"] = original_fake_registry

        print("\n✅ Image quota enforcement test completed successfully\n")

    @pytest.mark.regression
    def test_image_list_filters(self, ctx, platform_auth_headers):
        log_step, log_result = _make_step_logger()

        print("\n🚀 Starting image list filters test...\n")

        log_step("Start core services for list filters scenario")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        client = platformcenter.client(endpoint="restful")
        log_result("PlatformCenter, QuotaManager, and ImageWorker are running")

        owner_headers = _build_headers(platform_auth_headers["testuser-3"])
        admin_headers = dict(owner_headers)
        admin_headers["In-Management-Mode"] = True

        created_image_ids = []
        shared_image_ids = []
        records = {}

        def _create_test_image(name_suffix, used_for, source_type="import"):
            image_name = f"list-{name_suffix}-{uuid.uuid4().hex[:8]}"
            image_tag = f"v{uuid.uuid4().hex[:6]}"
            payload = {
                "name": image_name,
                "tag": image_tag,
                "from": SOURCE_IMAGE,
                "used_for": used_for,
                "description": f"List filter fixture {name_suffix}",
                "labels": [
                    {"key": "suite", "value": "list"},
                    {"key": "variant", "value": name_suffix},
                ],
                "source_type": source_type,
            }
            status, _, body = client.post("/api/v2/images", headers=owner_headers, body=payload)
            assert status == 200, f"expected 200 when creating {name_suffix}, got {status}"
            image_id = body.id
            created_image_ids.append(image_id)
            image_url = f"/api/v2/images/{image_id}"
            _poll_image_status(client, image_url, owner_headers, expect_status="active", timeout=60, interval=5)
            return image_id, image_name

        def _list_images(params=None):
            query_params = {"paging.page_size": 50}
            if params:
                for key, value in params.items():
                    query_params[key] = value
            query = urlencode(query_params, doseq=True)
            path = "/api/v2/images"
            if query:
                path = f"{path}?{query}"
            status, _, res_body = client.get(path, headers=owner_headers)
            assert status == 200, f"list images {path} failed with status {status}"
            return getattr(res_body, "images", []), getattr(res_body, "paging", None)

        def _ids(images):
            return [img.id for img in images]

        try:
            log_step("Create baseline user images for filter verification")
            primary_id, primary_name = _create_test_image("training", ["training"])
            time.sleep(1)
            secondary_id, secondary_name = _create_test_image("development", ["inference", "development"])
            records["user_primary"] = {"id": primary_id, "name": primary_name}
            records["user_secondary"] = {"id": secondary_id, "name": secondary_name}
            log_result(f"Created user images {primary_id} and {secondary_id}")

            log_step("Share primary image to project to obtain copy variant")
            share_payload = {
                "owner_type": OWNER_TYPE_PROJECT,
                "owner_id": PROJECT_ID,
                "name": f"list-shared",
                "tag": f"s{uuid.uuid4().hex[:6]}",
                "description": "Shared for filter tests",
            }
            share_status, _, share_body = client.post(
                f"/api/v2/images/{primary_id}/share",
                headers=owner_headers,
                body=share_payload,
            )
            assert share_status == 200, f"expected 200 when sharing image, got {share_status}"
            shared_id = share_body.id
            shared_image_ids.append(shared_id)
            records["project_shared"] = {"id": shared_id, "name": share_payload["name"]}
            shared_url = f"/api/v2/images/{shared_id}"
            _poll_image_status(client, shared_url, owner_headers, expect_status="active", timeout=60, interval=5)
            log_result(f"Project shared image {shared_id} is active")

            log_step("Filter images by exact name")
            images, _ = _list_images({"name": primary_name})
            assert _ids(images) == [primary_id], "Name filter should return only the matching image"
            log_result("Name filter returned the expected image")

            log_step("Filter images by used_for=training")
            images, _ = _list_images({"used_for": "training"})
            training_ids = {img.id for img in images}
            assert primary_id in training_ids, "training filter should include primary image"
            assert secondary_id not in training_ids, "training filter should exclude development-only image"
            log_result("Used_for=training filter behaved correctly")

            log_step("Filter images by used_for=development")
            images, _ = _list_images({"used_for": "development"})
            development_ids = {img.id for img in images}
            assert secondary_id in development_ids, "development filter should include secondary image"
            assert primary_id not in development_ids, "development filter should exclude training-only image"
            log_result("Used_for=development filter isolated the secondary image")

            log_step("Filter images by used_for multi-select")
            images, _ = _list_images({"used_for": ["training", "development"]})
            multi_used_ids = {img.id for img in images if img.id in {primary_id, secondary_id}}
            assert multi_used_ids == {primary_id, secondary_id}, "multi used_for filter should include both images"
            log_result("Used_for multi-select filter returned both images")

            log_step("Filter images by source_type")
            import_images, _ = _list_images({"source_type": "import"})
            import_ids = {img.id for img in import_images}
            assert primary_id in import_ids and secondary_id in import_ids, "import filter should include user images"
            assert records["project_shared"]["id"] not in import_ids, "import filter should exclude copied image"

            copy_images, _ = _list_images({"source_type": "copy"})
            copy_ids = {img.id for img in copy_images}
            assert records["project_shared"]["id"] in copy_ids, "copy filter should include shared image"
            log_result("Source_type filters distinguished import and copy images")

            multi_source_images, _ = _list_images({"source_type": ["import", "copy"]})
            multi_source_ids = {
                img.id
                for img in multi_source_images
                if img.id in {primary_id, secondary_id, records["project_shared"]["id"]}
            }
            assert multi_source_ids == {
                primary_id,
                secondary_id,
                records["project_shared"]["id"],
            }, "multi source_type filter should include import and copy images"

            log_step("Filter images by type and status")
            custom_images, _ = _list_images({"type": "custom", "name": primary_name})
            assert _ids(custom_images) == [primary_id], "type=custom filter should return the custom image"
            stock_images, _ = _list_images({"type": "stock", "name": primary_name})
            assert not stock_images, "type=stock should not match a custom image"
            active_images, _ = _list_images({"status": "active", "name": secondary_name})
            assert _ids(active_images) == [secondary_id], "status=active should include active image"
            deleted_images, _ = _list_images({"status": "deleted", "name": secondary_name})
            assert not deleted_images, "status=deleted should not match active image"
            log_result("Type and status filters returned expected results")

            log_step("Filter images by owner_type")
            user_images, _ = _list_images({"owner_type": OWNER_TYPE_USER})
            user_ids = {img.id for img in user_images}
            assert primary_id in user_ids and secondary_id in user_ids, "user filter should include user-owned images"
            assert records["project_shared"]["id"] not in user_ids, "user filter should exclude project image"

            project_images, _ = _list_images({"owner_type": OWNER_TYPE_PROJECT})
            project_ids = {img.id for img in project_images}
            assert records["project_shared"]["id"] in project_ids, "project filter should include shared image"
            assert primary_id not in project_ids, "project filter should not list user image"

            combined_images, _ = _list_images({"owner_type": [OWNER_TYPE_USER, OWNER_TYPE_PROJECT]})
            combined_ids = {
                img.id
                for img in combined_images
                if img.id in {primary_id, records["project_shared"]["id"]}
            }
            assert combined_ids == {primary_id, records["project_shared"]["id"]}, "multi owner_type filter should include both"
            log_result("Owner_type filters covered user, project, and combined scopes")

            log_step("Validate created_at sorting for user images")
            asc_images, _ = _list_images({
                "owner_type": OWNER_TYPE_USER,
                "paging.sort": SORT_FIELD_CREATED_AT,
                "paging.order": SORT_ORDER_ASC,
            })
            asc_order = [img.id for img in asc_images if img.id in {primary_id, secondary_id}]
            assert asc_order == [primary_id, secondary_id], "ascending order should list primary before secondary"

            desc_images, _ = _list_images({
                "owner_type": OWNER_TYPE_USER,
                "paging.sort": SORT_FIELD_CREATED_AT,
                "paging.order": SORT_ORDER_DESC,
            })
            desc_order = [img.id for img in desc_images if img.id in {primary_id, secondary_id}]
            assert desc_order == [secondary_id, primary_id], "descending order should list secondary before primary"
            log_result("Sorting by created_at honored asc and desc order")

            log_result("List images filters responded correctly to all scenarios")

        finally:
            for image_id in shared_image_ids:
                try:
                    client.delete(f"/api/v2/images/{image_id}", headers=admin_headers)
                except Exception:  # noqa: BLE001
                    pass
            for image_id in created_image_ids:
                try:
                    client.delete(f"/api/v2/images/{image_id}", headers=owner_headers)
                except Exception:  # noqa: BLE001
                    pass

        print("\n✅ Image list filters test completed successfully\n")

    @pytest.mark.regression
    def test_image_list_statistics(self, ctx, platform_auth_headers):
        log_step, log_result = _make_step_logger(prefix="Statistics")

        print("\n📊 Starting image list statistics test...\n")

        log_step("Start PlatformCenter, QuotaManager, and ImageWorker services")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        client = platformcenter.client(endpoint="restful")
        log_result("Core services are running for statistics scenario")

        owner_headers = _build_headers(platform_auth_headers["testuser-3"])
        admin_headers = dict(owner_headers)
        admin_headers["In-Management-Mode"] = True

        created_image_ids = []
        shared_image_ids = []
        name_prefix = f"stats-{uuid.uuid4().hex[:8]}"

        def _create_stat_image(name_suffix, labels):
            image_name = f"{name_prefix}-{name_suffix}"
            payload = {
                "name": image_name,
                "tag": f"v{uuid.uuid4().hex[:6]}",
                "from": SOURCE_IMAGE,
                "used_for": ["training"],
                "description": f"Statistics fixture {name_suffix}",
                "labels": labels,
                "source_type": "import",
            }
            status, _, body = client.post("/api/v2/images", headers=owner_headers, body=payload)
            assert status == 200, f"create image {name_suffix} failed: {status}"
            image_id = body.id
            created_image_ids.append(image_id)
            image_url = f"/api/v2/images/{image_id}"
            _poll_image_status(client, image_url, owner_headers, expect_status="active", timeout=60, interval=5)
            return image_id

        def _share_stat_image(image_id, name_suffix, labels):
            payload = {
                "owner_type": OWNER_TYPE_PROJECT,
                "owner_id": PROJECT_ID,
                "name": f"{name_prefix}-{name_suffix}",
                "tag": f"s{uuid.uuid4().hex[:6]}",
                "description": f"Shared statistics fixture {name_suffix}",
                "labels": labels,
            }
            status, _, body = client.post(
                f"/api/v2/images/{image_id}/share",
                headers=owner_headers,
                body=payload,
            )
            assert status == 200, f"share image {image_id} failed: {status}"
            shared_id = body.id
            shared_image_ids.append(shared_id)
            shared_url = f"/api/v2/images/{shared_id}"
            _poll_image_status(client, shared_url, owner_headers, expect_status="active", timeout=60, interval=5)
            return shared_id

        def _list_for_stats(statistics=False, page_size=50, extra_params=None):
            query_params = {
                "paging.page_size": page_size,
                "name": name_prefix,
            }
            if statistics:
                query_params["statistics"] = "true"
            if extra_params:
                query_params.update(extra_params)
            query = urlencode(query_params, doseq=True)
            path = f"/api/v2/images?{query}"
            status, _, body = client.get(path, headers=owner_headers)
            assert status == 200, f"list images {path} failed: {status}"
            return body

        try:
            log_step("Create user images for statistics validation")
            first_id = _create_stat_image(
                "user-a",
                [
                    {"key": "suite", "value": "stats"},
                    {"key": "feature", "value": "alpha"},
                ],
            )
            second_id = _create_stat_image(
                "user-b",
                [
                    {"key": "suite", "value": "stats"},
                    {"key": "role", "value": "worker"},
                ],
            )
            log_result(f"Created user images {first_id} and {second_id}")

            log_step("Share primary image to project for owner_type diversification")
            shared_id = _share_stat_image(
                first_id,
                "shared",
                [
                    {"key": "suite", "value": "stats"},
                    {"key": "shared", "value": "true"},
                ],
            )
            log_result(f"Shared image created with id {shared_id}")

            log_step("Verify statistics field is absent without explicit request")
            body_without_stats = _list_for_stats(statistics=False)
            has_field_checker = getattr(body_without_stats, "HasField", None)
            if callable(has_field_checker):
                assert not body_without_stats.HasField("statistics"), "statistics should be omitted when not requested"
            else:
                stats_field = getattr(body_without_stats, "statistics", None)
                assert not stats_field, "statistics should be omitted when not requested"
            log_result("Statistics field omitted when statistics=false")

            log_step("Fetch statistics with pagination to validate totals")
            body_with_stats = _list_for_stats(statistics=True, page_size=1)
            images_page = getattr(body_with_stats, "images", [])
            paging_info = getattr(body_with_stats, "paging", None)
            statistics_message = getattr(body_with_stats, "statistics", None)

            assert paging_info is not None, "paging info should be present"
            total_value = getattr(paging_info, "total", 0)
            try:
                total_value = int(total_value)
            except (TypeError, ValueError):
                total_value = 0
            assert total_value == 3, "paging.total should reflect all images"
            assert statistics_message is not None, "statistics should be returned when requested"
            assert len(images_page) == 1, "pagination should limit data set while statistics use full dataset"

            returned_ids = {getattr(img, "id", None) for img in images_page if getattr(img, "id", None)}
            expected_ids = {first_id, second_id, shared_id}
            assert returned_ids.issubset(expected_ids), "paged images should be subset of expected results"

            owner_types_raw = getattr(statistics_message, "owner_types", {})
            if isinstance(owner_types_raw, dict):
                owner_types = owner_types_raw
            elif hasattr(owner_types_raw, "items"):
                owner_types = dict(owner_types_raw)
            elif hasattr(owner_types_raw, "__dict__"):
                owner_types = {
                    key: value
                    for key, value in owner_types_raw.__dict__.items()
                    if not key.startswith("_")
                }
            else:
                owner_types = {}

            owner_types = {str(key): int(value) for key, value in owner_types.items()}
            assert set(owner_types.keys()).issubset({OWNER_TYPE_USER, OWNER_TYPE_PROJECT}), f"unexpected owner_type keys: {owner_types}"
            assert owner_types.get(OWNER_TYPE_USER) == 2, f"expected 2 user images, got {owner_types}"
            assert owner_types.get(OWNER_TYPE_PROJECT) == 1, f"expected 1 project image, got {owner_types}"

            label_stats = getattr(statistics_message, "labels", [])
            label_counts = {}
            for entry in label_stats:
                key = getattr(entry, "key", None)
                count = getattr(entry, "count", None)
                if key is None:
                    continue
                try:
                    count = int(count)
                except (TypeError, ValueError):
                    continue
                label_counts[key] = count
            assert label_counts.get("suite") == 3, f"suite label should appear on all images, got {label_counts}"
            assert label_counts.get("feature") == 2, "feature label should include shared image copy"
            assert label_counts.get("role") == 1, "role label should appear once"
            assert label_counts.get("shared") == 1, "shared label should appear once"
            log_result("Statistics reported expected owner_type and label distributions")

        finally:
            for image_id in shared_image_ids:
                try:
                    client.delete(f"/api/v2/images/{image_id}", headers=admin_headers)
                except Exception:  # noqa: BLE001
                    pass
            for image_id in created_image_ids:
                try:
                    client.delete(f"/api/v2/images/{image_id}", headers=owner_headers)
                except Exception:  # noqa: BLE001
                    pass

        print("\n✅ Image list statistics test completed successfully\n")

    @pytest.mark.regression
    def test_image_label_filter(self, ctx, platform_auth_headers):
        log_step, log_result = _make_step_logger(prefix="LabelFilter")

        print("\n🏷️  Starting image label filter test...\n")

        log_step("Start PlatformCenter, QuotaManager, and ImageWorker services")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        client = platformcenter.client(endpoint="restful")
        log_result("Core services are running for label filter scenario")

        owner_headers = _build_headers(platform_auth_headers["testuser-3"])

        created_image_ids = []

        def _create_label_fixture(name_suffix, labels):
            image_name = f"label-{name_suffix}-{uuid.uuid4().hex[:8]}"
            payload = {
                "name": image_name,
                "tag": f"v{uuid.uuid4().hex[:6]}",
                "from": SOURCE_IMAGE,
                "used_for": ["training"],
                "description": f"Label filter fixture {name_suffix}",
                "labels": labels,
                "source_type": "import",
            }
            status, _, body = client.post("/api/v2/images", headers=owner_headers, body=payload)
            assert status == 200, f"Failed to create {name_suffix} image, got status {status}"
            image_id = body.id
            created_image_ids.append(image_id)
            image_url = f"/api/v2/images/{image_id}"
            _poll_image_status(client, image_url, owner_headers, expect_status="active", timeout=60, interval=5)
            return image_id

        def _list_with_params(raw_params):
            query = urlencode(raw_params, doseq=True)
            path = "/api/v2/images"
            if query:
                path = f"{path}?{query}"
            status, _, body = client.get(path, headers=owner_headers)
            assert status == 200, f"List images {path} failed with status {status}"
            return getattr(body, "images", [])

        def _ids(images):
            return {getattr(img, "id", None) for img in images if getattr(img, "id", None)}

        try:
            log_step("Create label fixtures with distinct combinations")
            primary_id = _create_label_fixture(
                "primary",
                [
                    {"key": "suite", "value": "labels"},
                    {"key": "role", "value": "primary"},
                    {"key": "tier", "value": "gold"},
                    {"key": "region", "value": "cn"},
                ],
            )
            secondary_id = _create_label_fixture(
                "secondary",
                [
                    {"key": "suite", "value": "labels"},
                    {"key": "role", "value": "secondary"},
                    {"key": "tier", "value": "silver"},
                ],
            )
            tertiary_id = _create_label_fixture(
                "tertiary",
                [
                    {"key": "suite", "value": "labels"},
                    {"key": "tier", "value": "gold"},
                    {"key": "region", "value": "eu"},
                ],
            )
            log_result("Label fixtures created and became active")

            log_step("Filter by label_keys=role (EXISTS) to match role-bearing images")
            images = _list_with_params([("label_keys", "role")])
            assert _ids(images) == {primary_id, secondary_id}, "label_keys=role should return role-labelled images"
            log_result("label_keys=role matched primary and secondary images")

            log_step("Filter by label_keys role+region to enforce AND semantics")
            images = _list_with_params([
                ("label_keys", "role"),
                ("label_keys", "region"),
            ])
            assert _ids(images) == {primary_id}, "label_keys role+region should keep only images with both labels"
            log_result("label_keys role+region returned only the primary fixture")

            log_step("Filter by label_exact[role]=primary (EXACT) to match primary image")
            images = _list_with_params([
                ("label_exact[role]", "primary"),
            ])
            assert _ids(images) == {primary_id}, "label_exact role=primary should return the primary image"
            log_result("label_exact role=primary isolated the primary fixture")

            log_step("Filter by label_exact[tier]=gold to match all gold-tier images")
            images = _list_with_params([
                ("label_exact[tier]", "gold"),
            ])
            assert _ids(images) == {primary_id, tertiary_id}, "label_exact tier=gold should return gold-tier images"
            log_result("label_exact tier=gold returned primary and tertiary fixtures")

            log_step("Combine label_keys=role with label_exact[tier]=gold for cross-AND")
            images = _list_with_params([
                ("label_keys", "role"),
                ("label_exact[tier]", "gold"),
            ])
            assert _ids(images) == {primary_id}, "Combined filter should keep only primary image"
            log_result("Combined label_keys and label_exact filters behaved as logical AND")

            log_step("Use multiple label_exact entries to validate map AND semantics")
            images = _list_with_params([
                ("label_exact[suite]", "labels"),
                ("label_exact[region]", "eu"),
            ])
            assert _ids(images) == {tertiary_id}, "Multiple label_exact filters should intersect on shared image"

            images = _list_with_params([
                ("label_exact[suite]", "labels"),
                ("label_exact[region]", "apac"),
            ])
            assert not images, "Mismatched label_exact combination should yield empty result"
            log_result("label_exact map entries enforced AND semantics and rejected mismatches")

            print("\n✅ Image label filter test completed successfully\n")

        finally:
            for image_id in created_image_ids:
                try:
                    client.delete(f"/api/v2/images/{image_id}", headers=owner_headers)
                except Exception:  # noqa: BLE001
                    pass

    @pytest.mark.regression
    def test_image_i18n_error_message_zh(self, ctx, platform_auth_headers):
        """Verify service returns Chinese error message when Accept-Language='zh' header is set"""
        log_step, log_result = _make_step_logger()

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()

        client = platformcenter.client(endpoint="restful")

        # create an image as owner
        owner_headers = get_request_header(project=PROJECT_ID, organization=ORG_ID)
        owner_headers.update(platform_auth_headers["testuser-3"])
        payload = {
            "name": f"i18n-test-{uuid.uuid4().hex[:6]}",
            "tag": "v1",
            "from": SOURCE_IMAGE,
            "used_for": ["training"],
            "description": "i18n test image",
            "labels": [],
            "source_type": "import",
        }
        status, _, body = client.post("/api/v2/images", headers=owner_headers, body=payload)
        assert status == 200
        created_image_id = body.id
        image_url = f"/api/v2/images/{created_image_id}"
        _poll_image_status(client, image_url, owner_headers, expect_status="active", timeout=60, interval=5)

        # outsider tries to GET the image with Chinese language header
        outsider_headers = get_request_header(project=PROJECT_ID, organization=ORG_ID)
        outsider_headers["Accept-Language"] = "zh"
        outsider_headers.update(platform_auth_headers["testuser-7"])

        status, _, res_body = client.get(image_url, headers=outsider_headers)
        assert status == 403
        msg = getattr(res_body, 'message', None)
        if msg is None and isinstance(res_body, dict):
            msg = res_body.get('message')
        assert msg == "无权限访问镜像"
        log_result("i18n Chinese error message returned as expected for unauthorized access")

    @pytest.mark.regression
    def test_image_save(self, ctx, platform_auth_headers):
        log_step, log_result = _make_step_logger(prefix="SaveImage")

        print("\n💾 Starting image save test...\n")

        log_step("Start PlatformCenter, QuotaManagerServer, and ImageWorker services")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        client = platformcenter.client(endpoint="restful")
        log_result("Core services are running for image save scenario")

        headers = _build_headers(platform_auth_headers["testuser-3"])
        image_name = f"fs-save-{uuid.uuid4().hex[:8]}"
        image_tag = f"v{uuid.uuid4().hex[:6]}"
        image_url = None

        try:
            log_step("Create a save-type image request with source image and exclude paths")
            payload = {
                "name": image_name,
                "tag": image_tag,
                "source_type": "save",
                "from": "00000000-0000-0000-0000-000000000000",
                "source_image_id": SAVE_SOURCE_IMAGE_ID,
                "exclude_paths": ["/data", "/tmp"],
                "used_for": ["training", "inference"],
                "description": "Image save FVT created from running instance",
            }

            status, _, res_body = client.post("/api/v2/images", body=payload, headers=headers)
            assert status == 200, f"Expected 200, got {status}. Body: {res_body}"

            image_id = getattr(res_body, "id", None)
            operation_id = getattr(res_body, "operation_id", None)
            assert image_id, "id should not be empty"
            assert operation_id, "operation id should not be empty"
            image_url = f"/api/v2/images/{image_id}"
            log_result(f"Save request accepted with image id {image_id}")

            log_step("Verify the image first enters saving status before async completion")
            get_status, _, get_body = client.get(image_url, headers=headers)
            assert get_status == 200, f"Expected 200 on first get, got {get_status}"
            saving_image = getattr(get_body, "image", None)
            assert saving_image is not None, "image payload should exist after create"
            assert saving_image.status == "saving", f"Expected saving, got {saving_image.status}"
            assert saving_image.source_type == "save", f"Expected save source_type, got {saving_image.source_type}"
            assert saving_image.name == image_name
            assert saving_image.tag == image_tag
            assert "training" in saving_image.used_for
            assert "inference" in saving_image.used_for
            log_result("Initial image state matches save-image design")

            log_step("Poll until ImageWorker finalizes the save operation")
            image = _poll_image_status(client, image_url, headers, "active", timeout=60, interval=5)
            assert image is not None, "Image was not activated in time"
            assert image.status == "active"
            assert image.source_type == "save"
            assert int(image.size) == 100 * 1024 * 1024
            log_result("Image transitioned from saving to active with finalized size")

        finally:
            if image_url is not None:
                log_step("Delete the saved image and wait for cleanup")
                delete_status, _, delete_body = client.delete(image_url, headers=headers)
                assert delete_status == 200, f"Expected 200 on delete, got {delete_status}"
                assert hasattr(delete_body, "operation_id"), "delete response should include operation_id"

                elapsed = 0
                timeout = 20
                interval = 2
                while elapsed < timeout:
                    get_status, _, _ = client.get(image_url, headers=headers)
                    if get_status == 404:
                        break
                    time.sleep(interval)
                    elapsed += interval
                else:
                    raise AssertionError("saved image was not deleted within timeout")

                log_result("Saved image cleanup completed successfully")