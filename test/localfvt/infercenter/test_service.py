import uuid

import pytest

from test.localfvt.utils import (
    get_basic_auth_header,
    get_queue_info,
    get_request_header,
    pretty_print_json,
    OWNER_TYPE_USER,
    OWNER_TYPE_PROJECT,
    OWNER_TYPE_ORGANIZATION,
    OWNER_TYPE_PLATFORM,
)

# 推理服务 FVT 专用：不在 00-base.sql 中落库，避免影响其它用例
_LFVT_INF_REPORTING_USER_ID = 101
_LFVT_INF_REPORTING_USER = "lfvt_infer_reporting"
_LFVT_INF_REPORTING_PASSWORD = "lfvt_infer_reporting"
# bcrypt(lfvt_infer_reporting), cost 10
_LFVT_INF_REPORTING_PASSWORD_HASH = (
    "$2a$10$rY/6RNDl1xKjlf/ttwUWCuPqCFdpZWqFE95dB66NClJehuXVZG2pK"
)
_LFVT_INF_PEER_ORG = "f0f0f0f0-f0f0-40f0-8a01-000000000001"
_LFVT_INF_PEER_PROJ = "f0f0f0f0-f0f0-40f0-8a02-000000000001"
_LFVT_INF_ROLE_ORG_ROW = "f0f0f0f0-f0f0-40f0-8b01-000000000001"
_LFVT_INF_ROLE_PROJ_ROW = "f0f0f0f0-f0f0-40f0-8b02-000000000001"
_LFVT_INF_ORG1 = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
_LFVT_INF_PROJ_A = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
# IAM: OrganizationReportingAnalyst=5, ProjectReportingAnalyst=8（与 deploy/platform/init/iam.sql 一致）


def _ensure_lfvt_infer_reporting_analyst_user(ctx):
    """在 Platform DB 中创建仅含报表观察员角色的用户（组织1 + 项目A），与 base 数据隔离。"""
    db = ctx.pgsql_database("PlatformPgsqlDB")
    uid = _LFVT_INF_REPORTING_USER_ID
    db.execute(f"DELETE FROM users WHERE id = {uid}", False)
    db.execute(
        f"""
        INSERT INTO users (id, username, display_name, password_hash, email) VALUES (
            {uid},
            '{_LFVT_INF_REPORTING_USER}',
            'FVT推理报表观察员',
            '{_LFVT_INF_REPORTING_PASSWORD_HASH}',
            'lfvt_infer_reporting@test.local'
        )
        """,
        False,
    )
    db.execute(
        f"""
        INSERT INTO user_peer_relations (id, user_id, peer_type, peer_id, status) VALUES
        ('{_LFVT_INF_PEER_ORG}', {uid}, 'organization', '{_LFVT_INF_ORG1}', 'active'),
        ('{_LFVT_INF_PEER_PROJ}', {uid}, 'project', '{_LFVT_INF_PROJ_A}', 'active')
        """,
        False,
    )
    db.execute(
        f"""
        INSERT INTO user_relation_roles (id, user_peer_relation_id, role_id) VALUES
        ('{_LFVT_INF_ROLE_ORG_ROW}', '{_LFVT_INF_PEER_ORG}', 5),
        ('{_LFVT_INF_ROLE_PROJ_ROW}', '{_LFVT_INF_PEER_PROJ}', 8)
        """,
        False,
    )


def _lfvt_infer_reporting_auth_headers():
    h = get_basic_auth_header(_LFVT_INF_REPORTING_USER, _LFVT_INF_REPORTING_PASSWORD)
    h["In-Management-Mode"] = False
    return h


class TestServiceManager:

    @pytest.mark.smoke
    def test_publish_inference_service(
        self,
        ctx,
        platform_auth_headers,
        precreated_orgs_and_projects,
        serving_test_task_template,
    ):
        """测试推理服务发布功能：项目/组织/平台级发布，权限验证，参数验证"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue122", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-5"])

        # 创建一个在线推理任务
        serving_id = _help_creating_task_with_instance(
            ctx, client, headers, queue_id, serving_test_task_template
        )

        # 测试1: 发布项目级服务
        publish_data_project = {
            "name": "test-publish-service-project",
            "description": "测试发布的推理服务（项目级）",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project,
        }

        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id}/publish",
            body=publish_data_project,
            headers=headers,
        )
        assert status == 200, f"发布项目级服务失败, 响应: {res_body}"
        infer_id_project = res_body.id
        print(f"✅ 发布项目级推理服务成功: {infer_id_project}")

        # 查看项目级服务详情，检查项目名、组织名和用户名
        status, _, detail_body = client.get(
            f"/api/v2/inferenceservices/{infer_id_project}", headers=headers
        )
        assert status == 200, f"查询项目级服务详情失败, 响应: {detail_body}"
        assert hasattr(detail_body.service, "organization_name"), "项目级服务详情应该包含organization_name"
        assert detail_body.service.organization_name != "", f"项目级服务详情中organization_name不应该为空: {detail_body.service.organization_name}"
        assert hasattr(detail_body.service, "project_name"), "项目级服务详情应该包含project_name"
        assert detail_body.service.project_name != "", f"项目级服务详情中project_name不应该为空: {detail_body.service.project_name}"
        assert hasattr(detail_body.service, "creator_name"), "项目级服务详情应该包含creator_name"
        assert detail_body.service.creator_name != "", f"项目级服务详情中creator_name不应该为空: {detail_body.service.creator_name}"
        # 校验 health_status 和 endpoint_url 字段（通过_help_creating_task_with_instance创建的服务应该有实例）
        assert hasattr(detail_body.service, "health_status"), "项目级服务详情应该包含health_status"
        assert isinstance(detail_body.service.health_status, int), "health_status应该是整数类型"
        assert 0 <= detail_body.service.health_status <= 3, f"health_status应该在0-3范围内，实际值: {detail_body.service.health_status}"
        assert hasattr(detail_body.service, "endpoint_url"), "项目级服务详情应该包含endpoint_url"
        assert isinstance(detail_body.service.endpoint_url, str), "endpoint_url应该是字符串类型"
        assert detail_body.service.endpoint_url != "", f"项目级服务详情中endpoint_url不应该为空: {detail_body.service.endpoint_url}"
        # 校验模型和版本名称（应该存储在 model.attributes 中）
        assert hasattr(detail_body.service, "model"), "项目级服务详情应该包含model字段"
        assert detail_body.service.model is not None, "项目级服务详情中model不应该为空"
        assert hasattr(detail_body.service.model, "attributes"), "项目级服务详情中model应该包含attributes字段"
        assert detail_body.service.model.attributes is not None, "项目级服务详情中model.attributes不应该为空"
        assert hasattr(detail_body.service.model.attributes,"model_name"), "项目级服务详情中model.attributes应该包含model_name"
        assert hasattr(detail_body.service.model.attributes,"revision_name"), "项目级服务详情中model.attributes应该包含revision_name"
        print(f"✅ 项目级服务详情检查通过 - 组织名: {detail_body.service.organization_name}, 项目名: {detail_body.service.project_name}, 创建者: {detail_body.service.creator_name}, health_status={detail_body.service.health_status}, endpoint_url={detail_body.service.endpoint_url}")

        # 测试2: 发布组织级服务
        serving_id_org = _help_creating_task_with_instance(
            ctx, client, headers, queue_id, serving_test_task_template
        )
        publish_data_org = {
            "name": "test-publish-service-org",
            "description": "测试发布的推理服务（组织级）",
            "scope_type": 3,  # ORGANIZATION scope
            "scope_id": organization,
        }

        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_org}/publish",
            body=publish_data_org,
            headers=headers,
        )
        assert status == 200, f"发布组织级服务失败, 响应: {res_body}"
        infer_id_org = res_body.id
        print(f"✅ 发布组织级推理服务成功: {infer_id_org}")

        # 查看组织级服务详情，检查组织名和用户名
        org_headers = get_request_header(organization=organization)
        org_headers.update(platform_auth_headers["testuser-5"])
        status, _, detail_body = client.get(
            f"/api/v2/inferenceservices/{infer_id_org}", headers=org_headers
        )
        assert status == 200, f"查询组织级服务详情失败, 响应: {detail_body}"
        assert hasattr(detail_body.service, "organization_name"), "组织级服务详情应该包含organization_name"
        assert detail_body.service.organization_name != "", f"组织级服务详情中organization_name不应该为空: {detail_body.service.organization_name}"
        assert hasattr(detail_body.service, "creator_name"), "组织级服务详情应该包含creator_name"
        assert detail_body.service.creator_name != "", f"组织级服务详情中creator_name不应该为空: {detail_body.service.creator_name}"
        # 校验 health_status 和 endpoint_url 字段（通过_help_creating_task_with_instance创建的服务应该有实例）
        assert hasattr(detail_body.service, "health_status"), "组织级服务详情应该包含health_status"
        assert isinstance(detail_body.service.health_status, int), "health_status应该是整数类型"
        assert 0 <= detail_body.service.health_status <= 3, f"health_status应该在0-3范围内，实际值: {detail_body.service.health_status}"
        assert hasattr(detail_body.service, "endpoint_url"), "组织级服务详情应该包含endpoint_url"
        assert isinstance(detail_body.service.endpoint_url, str), "endpoint_url应该是字符串类型"
        assert detail_body.service.endpoint_url != "", f"组织级服务详情中endpoint_url不应该为空: {detail_body.service.endpoint_url}"
        # 校验模型和版本名称（应该存储在 model.attributes 中）
        assert hasattr(detail_body.service, "model"), "组织级服务详情应该包含model字段"
        assert detail_body.service.model is not None, "组织级服务详情中model不应该为空"
        assert hasattr(detail_body.service.model, "attributes"), "组织级服务详情中model应该包含attributes字段"
        assert detail_body.service.model.attributes is not None, "组织级服务详情中model.attributes不应该为空"
        assert hasattr(detail_body.service.model.attributes,"model_name"), "组织级服务详情中model.attributes应该包含model_name"
        assert hasattr(detail_body.service.model.attributes,"revision_name"), "组织级服务详情中model.attributes应该包含revision_name"
        print(f"✅ 组织级服务详情检查通过 - 组织名: {detail_body.service.organization_name}, 创建者: {detail_body.service.creator_name}, health_status={detail_body.service.health_status}, endpoint_url={detail_body.service.endpoint_url}")

        # 测试3: 发布平台级服务
        serving_id_platform = _help_creating_task_with_instance(
            ctx, client, headers, queue_id, serving_test_task_template
        )
        publish_data_platform = {
            "name": "test-publish-service-platform",
            "description": "测试发布的推理服务（平台级）",
            "scope_type": 4,  # PLATFORM scope
        }

        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_platform}/publish",
            body=publish_data_platform,
            headers=headers,
        )
        assert status == 200, f"发布平台级服务失败, 响应: {res_body}"
        infer_id_platform = res_body.id
        print(f"✅ 发布平台级推理服务成功: {infer_id_platform}")

        # 查看平台级服务详情，检查用户名
        platform_headers = get_request_header()
        platform_headers.update(platform_auth_headers["testuser-5"])
        status, _, detail_body = client.get(
            f"/api/v2/inferenceservices/{infer_id_platform}", headers=platform_headers
        )
        assert status == 200, f"查询平台级服务详情失败, 响应: {detail_body}"
        assert hasattr(detail_body.service, "creator_name"), "平台级服务详情应该包含creator_name"
        assert detail_body.service.creator_name != "", f"平台级服务详情中creator_name不应该为空: {detail_body.service.creator_name}"
        # 校验 health_status 和 endpoint_url 字段（通过_help_creating_task_with_instance创建的服务应该有实例）
        assert hasattr(detail_body.service, "health_status"), "平台级服务详情应该包含health_status"
        assert isinstance(detail_body.service.health_status, int), "health_status应该是整数类型"
        assert 0 <= detail_body.service.health_status <= 3, f"health_status应该在0-3范围内，实际值: {detail_body.service.health_status}"
        assert hasattr(detail_body.service, "endpoint_url"), "平台级服务详情应该包含endpoint_url"
        assert isinstance(detail_body.service.endpoint_url, str), "endpoint_url应该是字符串类型"
        assert detail_body.service.endpoint_url != "", f"平台级服务详情中endpoint_url不应该为空: {detail_body.service.endpoint_url}"
        # 校验模型和版本名称（应该存储在 model.attributes 中）
        assert hasattr(detail_body.service, "model"), "平台级服务详情应该包含model字段"
        assert detail_body.service.model is not None, "平台级服务详情中model不应该为空"
        assert hasattr(detail_body.service.model, "attributes"), "平台级服务详情中model应该包含attributes字段"
        assert detail_body.service.model.attributes is not None, "平台级服务详情中model.attributes不应该为空"
        assert hasattr(detail_body.service.model.attributes,"model_name"), "平台级服务详情中model.attributes应该包含model_name"
        assert hasattr(detail_body.service.model.attributes,"revision_name"), "平台级服务详情中model.attributes应该包含revision_name"
        print(f"✅ 平台级服务详情检查通过 - 创建者: {detail_body.service.creator_name}, health_status={detail_body.service.health_status}, endpoint_url={detail_body.service.endpoint_url}")

        # 测试4: 重复发布相同任务（应该失败）
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id}/publish",
            body=publish_data_project,
            headers=headers,
        )
        assert status == 409, f"重复发布应该返回冲突错误，实际状态码: {status}, 响应: {res_body}"
        print(f"✅ 重复发布正确返回冲突错误: {status}")

        # 测试5: 发布不存在的任务（应该失败）
        fake_id = str(uuid.uuid4())
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{fake_id}/publish",
            body=publish_data_project,
            headers=headers,
        )
        assert status == 404, f"发布不存在任务应该返回404, 实际状态码: {status}"
        print(f"✅ 发布不存在任务正确返回404错误: {status}")

        # 测试6: 参数验证（缺少必要参数）
        invalid_publish_data = {"description": "缺少name参数"}
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_org}/publish",
            body=invalid_publish_data,
            headers=headers,
        )
        assert status == 400, f"缺少必要参数应该返回400, 实际状态码: {status}"
        print(f"✅ 参数验证正确返回400错误: {status}")

        # 测试7: 发布未部署的任务（应该失败）
        status, _, res_body = client.post(
            "/api/v2/onlineinference",
            body=serving_test_task_template("undeployed_task", queue_id=queue_id),
            headers=headers,
        )
        assert status == 200
        undeployed_id = res_body.id
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{undeployed_id}/publish",
            body=publish_data_project,
            headers=headers,
        )
        assert status == 409, f"发布未部署任务应该返回冲突错误，实际状态码: {status}"
        print(f"✅ 发布未部署任务正确返回冲突错误: {status}")

        # 测试8: 权限验证 - 用户只能发布自己的任务
        org_for_auth, project_for_auth, queue_id_for_auth = get_queue_info(
            "queue121", precreated_orgs_and_projects
        )

        # 使用 testuser-4 创建任务（用户A的任务）
        headers_user_a = get_request_header(project=project_for_auth, organization=org_for_auth)
        headers_user_a.update(platform_auth_headers["testuser-4"])
        headers_user_a["In-Management-Mode"] = False

        serving_id_user_a = _help_creating_task_with_instance(
            ctx, client, headers_user_a, queue_id_for_auth, serving_test_task_template
        )

        # 使用 testuser-5 创建任务（用户B的任务）
        headers_user_b = get_request_header(project=project_for_auth, organization=org_for_auth)
        headers_user_b.update(platform_auth_headers["testuser-5"])
        headers_user_b["In-Management-Mode"] = False

        serving_id_user_b = _help_creating_task_with_instance(
            ctx, client, headers_user_b, queue_id_for_auth, serving_test_task_template
        )

        # 用户A发布自己的任务 - 应该成功
        publish_data_own = {
            "name": "test-publish-own-service",
            "description": "用户A发布自己的服务",
            "scope_type": 2,
            "scope_id": project_for_auth,
        }
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_user_a}/publish",
            body=publish_data_own,
            headers=headers_user_a,
        )
        assert status == 200, f"用户A发布自己的任务应该成功，状态码: {status}, 响应: {res_body}"
        infer_id_own = res_body.id
        print(f"✅ 用户A成功发布自己的任务: {infer_id_own}")

        # 查看用户A发布的服务详情，检查项目名、组织名和用户名
        status, _, detail_body = client.get(
            f"/api/v2/inferenceservices/{infer_id_own}", headers=headers_user_a
        )
        assert status == 200, f"查询用户A发布的服务详情失败, 响应: {detail_body}"
        assert hasattr(detail_body.service, "organization_name"), "用户发布的服务详情应该包含organization_name"
        assert detail_body.service.organization_name != "", f"服务详情中organization_name不应该为空: {detail_body.service.organization_name}"
        assert hasattr(detail_body.service, "project_name"), "用户发布的服务详情应该包含project_name"
        assert detail_body.service.project_name != "", f"服务详情中project_name不应该为空: {detail_body.service.project_name}"
        assert hasattr(detail_body.service, "creator_name"), "用户发布的服务详情应该包含creator_name"
        assert detail_body.service.creator_name != "", f"服务详情中creator_name不应该为空: {detail_body.service.creator_name}"
        # 校验模型和版本名称（应该存储在 model.attributes 中）
        assert hasattr(detail_body.service, "model"), "用户发布的服务详情应该包含model字段"
        assert detail_body.service.model is not None, "用户发布的服务详情中model不应该为空"
        assert hasattr(detail_body.service.model, "attributes"), "用户发布的服务详情中model应该包含attributes字段"
        assert detail_body.service.model.attributes is not None, "用户发布的服务详情中model.attributes不应该为空"
        assert hasattr(detail_body.service.model.attributes,"model_name"), "用户发布的服务详情中model.attributes应该包含model_name"
        assert hasattr(detail_body.service.model.attributes,"revision_name"), "用户发布的服务详情中model.attributes应该包含revision_name"
        print(f"✅ 用户A发布的服务详情检查通过 - 组织名: {detail_body.service.organization_name}, 项目名: {detail_body.service.project_name}, 创建者: {detail_body.service.creator_name}")

        # 用户A尝试发布用户B的任务 - 应该失败（403）
        publish_data_other = {
            "name": "test-publish-other-service",
            "description": "用户A尝试发布用户B的服务",
            "scope_type": 2,
            "scope_id": project_for_auth,
        }
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_user_b}/publish",
            body=publish_data_other,
            headers=headers_user_a,
        )
        assert status == 403, f"用户A发布其他用户的任务应该返回403，状态码: {status}, 响应: {res_body}"
        print(f"✅ 用户A无法发布其他用户的任务，正确返回403")

        # 测试9: 项目ID不匹配的情况
        org1_project_a, project_a, queue_id_a = get_queue_info("queue111", precreated_orgs_and_projects)
        headers_project_a = get_request_header(project=project_a, organization=org1_project_a)
        headers_project_a.update(platform_auth_headers["testuser-4"])
        headers_project_a["In-Management-Mode"] = False

        serving_id_project_a = _help_creating_task_with_instance(
            ctx, client, headers_project_a, queue_id_a, serving_test_task_template
        )

        # 使用项目B的header来发布项目A中的任务（项目ID不匹配）
        org1_project_b, project_b, _ = get_queue_info("queue121", precreated_orgs_and_projects)
        headers_project_b = get_request_header(project=project_b, organization=org1_project_b)
        headers_project_b.update(platform_auth_headers["testuser-4"])
        headers_project_b["In-Management-Mode"] = False

        publish_data_project_mismatch = {
            "name": "test-publish-project-mismatch",
            "description": "项目ID不匹配的发布测试",
            "scope_type": 2,
            "scope_id": project_b,
        }

        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_project_a}/publish",
            body=publish_data_project_mismatch,
            headers=headers_project_b,
        )
        assert status == 400, f"项目ID不匹配应该返回400，状态码: {status}, 响应: {res_body}"
        print(f"✅ 即使用户是任务owner，项目ID不匹配也不能发布，正确返回400")

        print("\n✅ 发布服务测试全部通过！")

    @pytest.mark.smoke
    def test_list_and_statistics(
        self, ctx, platform_auth_headers, precreated_orgs_and_projects
    ):
        """测试推理服务列表查询和统计功能，利用testdata中预先创建的服务"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        # testdata 中预先创建的服务：
        # - 1个平台共享: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1
        # - 3个组织共享: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2, bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1, cccccccc-cccc-cccc-cccc-ccccccccccc2
        # - 3个项目共享: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3, bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb2, cccccccc-cccc-cccc-cccc-ccccccccccc3
        # - 3个个人私有: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa4 (user=7), bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb3 (user=8), cccccccc-cccc-cccc-cccc-ccccccccccc1 (user=9)

        organization, project, _ = get_queue_info("queue111", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-5"])

        # 测试1: 普通用户查看项目以上所有共享的所有可见服务（包含testdata里的项目B共享）
        # testuser-5 在组织1-项目B，应该能看到：
        # - 1个项目共享（aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3）
        # - 2个组织共享（组织1的2个）
        # - 1个平台共享
        status, _, res_body = client.get("/api/v2/inferenceservices?include_ancestor_shared=true", headers=headers)
        assert status == 200, f"查询推理服务列表失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 4, f"应该看到4个推理服务，实际: {res_body.paging.total}"
        print(f"✅ 查询共享推理服务列表测试通过，组织1项目A向上可见的所有服务共 {res_body.paging.total} 个")

        # 测试2: 普通用户查看用户可见的所有服务
        # 用平台header来查看用户可见的所有服务
        # 相对上面，增加了个人和另一个项目共享
        # - 1个个人私有（aaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa4）
        # - 1个项目共享（bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb2）
        platform_headers = get_request_header()
        platform_headers.update(platform_auth_headers["testuser-5"])
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=platform_headers)
        assert status == 200, f"查询推理服务列表失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 6, f"应该看到6个推理服务，实际: {res_body.paging.total}"
        print(f"✅ 查询平台可见推理服务列表测试通过，用户testuser-5可见的所有服务共 {res_body.paging.total} 个")

        # 测试model类型为LLM的
        status, _, res_body = client.get("/api/v2/inferenceservices?model_type=LLM", headers=platform_headers)
        assert status == 200, f"查询推理服务列表失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 6, f"应该看到6个推理服务，实际: {res_body.paging.total}"
        print(f"✅ 查询平台可见推理服务列表测试通过，用户testuser-5可见的所有服务共 {res_body.paging.total} 个")

        # 测试model类型为EMBEDDING的
        status, _, res_body = client.get("/api/v2/inferenceservices?model_type=EMBEDDING", headers=platform_headers)
        assert status == 200, f"查询推理服务列表失败, 响应: {res_body}"
        paging = getattr(res_body, "paging", None)
        total = getattr(paging, "total", 0) if paging else 0
        assert total == 0, f"应该看到0个推理服务，实际: {res_body.paging}"
        print(f"✅ 查询平台可见推理服务列表测试通过，用户testuser-5可见的所有服务共 {res_body.paging} 个")

        status, _, res_body = client.get(
            f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_PLATFORM}", headers=platform_headers
        )
        assert status == 200, f"按平台级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 1, f"应该看到1个平台级服务"
        print(f"✅ 平台级服务数量: {res_body.paging.total}")

        # 测试3: 按 owner_type 过滤 - 用户级
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_USER}", headers=headers
        )
        assert status == 200, f"按用户级过滤失败, 响应: {res_body}"
        print(f"testuser-5用户级服务数量: {res_body.paging.total}")
        assert int(res_body.paging.total) == 1, f"应该看到1个用户级服务"

        # 测试4: 按 owner_type 过滤 - 项目级
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_PROJECT}", headers=headers
        )
        assert status == 200, f"按项目级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) >= 1, f"应该看到至少1个项目级服务"
        print(f"✅ 项目级服务数量: {res_body.paging.total}")

        # 测试5: 按组织查看
        org_headers = get_request_header(organization=organization)
        org_headers.update(platform_auth_headers["testuser-5"])
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=org_headers)
        assert status == 200, f"按组织查看推理服务列表失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 5, f"应该看到5个组织及以下的服务"
        print(f"✅ 按组织查看推理服务列表，共 {res_body.paging.total} 个组织及以下的服务")

        # 测试6: 按 owner_type 过滤 - 组织级
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_ORGANIZATION}", headers=org_headers
        )
        assert status == 200, f"按组织级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 2, f"应该看到2个组织级服务（组织1的2个）"
        print(f"✅ 组织级服务数量: {res_body.paging.total}")

        # 测试7: 按多个 owner_type 过滤
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_PROJECT}&owner_type={OWNER_TYPE_ORGANIZATION}",
            headers=platform_headers,
        )
        assert status == 200, f"按项目级和组织级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) >= 3, f"应该看到至少3个服务"
        print(f"✅ 项目级和组织级服务总数: {res_body.paging.total}")

        # 测试8: 项目级统计
        status, _, res_body = client.get(
            "/api/v2/inferenceservices/report_by_scope?scope_type=2", headers=headers
        )
        assert status == 200, f"统计推理服务列表失败, 响应: {res_body}"
        print(f"推理服务项目统计数据: {res_body}")
        assert int(res_body.stats.total) >= 1, f"项目级服务总数应该至少为1"
        assert int(res_body.stats.share) >= 1, f"项目级共享服务数应该至少为1"
        print(f"✅ 项目级统计: 总数={res_body.stats.total}, 共享={res_body.stats.share}")

        # 测试9: 组织级统计
        status, _, res_body = client.get(
            "/api/v2/inferenceservices/report_by_scope?scope_type=3", headers=org_headers
        )
        assert status == 200, f"统计推理服务列表失败, 响应: {res_body}"
        print(f"推理服务组织统计数据: {res_body}")
        assert int(res_body.stats.total) >= 2, f"组织级服务总数应该至少为2"
        assert int(res_body.stats.share) >= 2, f"组织级共享服务数应该至少为2"
        print(f"✅ 组织级统计: 总数={res_body.stats.total}, 共享={res_body.stats.share}")

        # 空组织统计
        empty_org_headers = get_request_header(organization="e0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c7")
        empty_org_headers.update(platform_auth_headers["testuser-5"])
        status, _, res_body = client.get(
            "/api/v2/inferenceservices/report_by_scope?scope_type=3", headers=empty_org_headers
        )
        assert status == 200, f"统计推理服务列表失败, 响应: {res_body}"
        print(f"推理服务组织统计数据: {res_body}")
        assert int(res_body.stats.total) == 0, f"组织级服务总数应该为0"
        assert int(res_body.stats.share) == 0, f"组织级共享服务数应该为0"
        print(f"✅ 组织级统计: 总数={res_body.stats.total}, 共享={res_body.stats.share}")

        # 测试10: 使用过滤条件查询
        status, _, res_body = client.get(
            "/api/v2/inferenceservices?name=srv&state=3&health_status=1", headers=headers
        )
        assert status == 200, f"给定过滤条件获取推理服务列表失败, 响应: {res_body}"
        print(f"✅ 给定过滤条件获取推理服务列表: {pretty_print_json(res_body)}")

        print("\n✅ 列表和统计测试全部通过！")

    @pytest.mark.smoke
    def test_reporting_analyst_inference_visibility(
        self, ctx, precreated_orgs_and_projects
    ):
        """仅 SQL 注入报表观察员用户：列表只能看到平台共享，不能看组织/项目共享（不修改 00-base）。"""
        _ensure_lfvt_infer_reporting_analyst_user(ctx)

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")
        auth = _lfvt_infer_reporting_auth_headers()

        platform_shared_id = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1"
        org_shared_id = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"
        project_shared_id = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3"

        platform_headers = get_request_header()
        platform_headers.update(auth)

        organization, project, _ = get_queue_info("queue111", precreated_orgs_and_projects)
        project_headers = get_request_header(project=project, organization=organization)
        project_headers.update(auth)

        org_headers = get_request_header(organization=organization)
        org_headers.update(auth)

        def _list_items(body):
            return getattr(body, "list", None) or []

        def _paging_total(body):
            """列表为空时 API 可能不返回 paging 或不含 total，按 0 处理。"""
            paging = getattr(body, "paging", None)
            if paging is None:
                return 0
            return int(getattr(paging, "total", 0))

        status, _, res_body = client.get("/api/v2/inferenceservices", headers=platform_headers)
        assert status == 200, f"报表观察员查询列表失败: {res_body}"
        assert _paging_total(res_body) == 1, (
            f"报表观察员在平台上下文应只看到 1 个平台级服务，实际 total={_paging_total(res_body)}"
        )
        items = _list_items(res_body)
        assert len(items) == 1, items
        assert items[0].id == platform_shared_id
        assert items[0].owner_type == OWNER_TYPE_PLATFORM

        status, _, res_body = client.get(
            "/api/v2/inferenceservices?include_ancestor_shared=true", headers=project_headers
        )
        assert status == 403, f"报表观察员向上包含共享列表失败: {res_body}"

        status, _, res_body = client.get(
            f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_PLATFORM}", headers=platform_headers
        )
        assert status == 200, res_body
        assert _paging_total(res_body) == 1

        for ot, expect_total in (
            (OWNER_TYPE_ORGANIZATION, 0),
            (OWNER_TYPE_PROJECT, 0),
            (OWNER_TYPE_USER, 0),
        ):
            status, _, res_body = client.get(
                f"/api/v2/inferenceservices?owner_type={ot}", headers=platform_headers
            )
            assert status == 200, res_body
            assert _paging_total(res_body) == expect_total, (
                f"owner_type={ot} 时期望 {expect_total} 条，实际 {_paging_total(res_body)}"
            )

        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{platform_shared_id}", headers=platform_headers
        )
        assert status == 200, res_body
        assert res_body.service.owner_type == OWNER_TYPE_PLATFORM

        for sid, hdr, label in (
            (org_shared_id, org_headers, "组织级共享"),
            (project_shared_id, project_headers, "项目级共享"),
        ):
            status, _, res_body = client.get(f"/api/v2/inferenceservices/{sid}", headers=hdr)
            assert status in (403, 404), (
                f"报表观察员不应能查看{label}服务详情，期望 403/404，实际 {status}: {res_body}"
            )

        print("✅ 报表观察员推理服务可见性测试通过（用户由本用例 SQL 创建）")

    @pytest.mark.smoke
    def test_user_basic_operations(
        self, ctx, platform_auth_headers, precreated_orgs_and_projects
    ):
        """测试普通用户的基本功能：详情查看、编辑、删除（权限验证）"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        # 使用 testdata 中预先创建的服务进行测试
        # testuser-5 在组织1-项目A，可以使用：
        # - 个人私有: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa4 (srvA-user7)
        # - 项目共享: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3 (srvA-projA)
        # - 组织共享: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2 (srvA-org1)
        # - 平台共享: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1 (srvA-global)

        organization, project, _ = get_queue_info("queue111", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-5"])

        # testdata 中的服务ID
        user_private_service_id = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa4"
        project_shared_service_id = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3"
        org_shared_service_id = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"
        platform_shared_service_id = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1"

        # 测试1: 查看个人私有推理服务详情
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{user_private_service_id}", headers=headers
        )
        assert status == 200, f"查询个人私有推理服务详情失败, 响应: {res_body}"
        print(f"个人私有推理服务详情: {pretty_print_json(res_body)}")
        assert res_body.service.owner_type == OWNER_TYPE_USER, f"个人私有推理服务详情中应该包含owner_type: {res_body.service.owner_type}"
        assert hasattr(res_body.service, "organization_name"), f"个人私有推理服务详情中应该包含organization_name"
        assert hasattr(res_body.service, "project_name"), f"个人私有推理服务详情中应该包含project_name"
        assert hasattr(res_body.service, "creator_name"), f"个人私有推理服务详情中应该包含creator_name"
        assert hasattr(res_body.service, "owner_id"), f"个人私有推理服务详情中应该包含owner_id"
        assert hasattr(res_body.service, "owner_name"), f"个人私有推理服务详情中应该包含owner_name"
        print(f"✅ 查看个人私有推理服务详情成功")

        # 测试2: 查看项目级共享推理服务详情
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{project_shared_service_id}", headers=headers
        )
        assert status == 200, f"查询项目级共享推理服务详情失败, 响应: {res_body}"
        print(f"项目级共享推理服务详情: {pretty_print_json(res_body)}")
        assert res_body.service.owner_type == OWNER_TYPE_PROJECT, f"项目共享推理服务详情中应该包含owner_type: {res_body.service.owner_type}"
        assert hasattr(res_body.service, "organization_name"), f"项目共享推理服务详情中应该包含organization_name"
        assert hasattr(res_body.service, "project_name"), f"项目共享推理服务详情中应该包含project_name"
        assert hasattr(res_body.service, "creator_name"), f"项目共享推理服务详情中应该包含creator_name"
        assert not hasattr(res_body.service, "owner_id"), f"项目共享推理服务详情中不应该包含owner_id"
        assert not hasattr(res_body.service, "owner_name"), f"项目共享推理服务详情中不应该包含owner_name"
        print(f"✅ 查看项目级共享推理服务详情成功")

        # 测试3: 查看组织级共享推理服务详情
        org_headers = get_request_header(organization=organization)
        org_headers.update(platform_auth_headers["testuser-5"])
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{org_shared_service_id}", headers=org_headers
        )
        assert status == 200, f"查询组织级共享推理服务详情失败, 响应: {res_body}"
        print(f"组织级共享推理服务详情: {pretty_print_json(res_body)}")
        assert res_body.service.owner_type == OWNER_TYPE_ORGANIZATION, f"组织级共享推理服务详情中应该包含owner_type: {res_body.service.owner_type}"
        assert hasattr(res_body.service, "organization_name"), f"组织级共享推理服务详情中应该包含organization_name"
        assert hasattr(res_body.service, "creator_name"), f"组织级共享推理服务详情中应该包含creator_name"
        assert not hasattr(res_body.service, "project_name"), f"组织级共享推理服务详情中不应该包含project_name"
        assert not hasattr(res_body.service, "owner_id"), f"组织级共享推理服务详情中不应该包含owner_id"
        assert not hasattr(res_body.service, "owner_name"), f"组织级共享推理服务详情中不应该包含owner_name"
        print(f"✅ 查看组织级共享推理服务详情成功")

        # 测试4: 查看平台级共享推理服务详情
        platform_headers = get_request_header()
        platform_headers.update(platform_auth_headers["testuser-5"])
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{platform_shared_service_id}", headers=platform_headers
        )
        assert status == 200, f"查询平台级共享推理服务详情失败, 响应: {res_body}"
        print(f"平台级共享推理服务详情: {pretty_print_json(res_body)}")
        assert res_body.service.owner_type == OWNER_TYPE_PLATFORM, f"平台级共享推理服务详情中应该包含owner_type: {res_body.service.owner_type}"
        assert hasattr(res_body.service, "creator_name"), f"平台级共享推理服务详情中应该包含creator_name"
        assert not hasattr(res_body.service, "organization_name"), f"平台级共享推理服务详情中不应该包含organization_name"
        assert not hasattr(res_body.service, "project_name"), f"平台级共享推理服务详情中不应该包含project_name"
        assert not hasattr(res_body.service, "owner_id"), f"平台级共享推理服务详情中不应该包含owner_id"
        assert not hasattr(res_body.service, "owner_name"), f"平台级共享推理服务详情中不应该包含owner_name"
        print(f"✅ 查看平台级共享推理服务详情成功")

        # 测试5: 普通用户尝试编辑共享服务（应该失败，403）
        update_data = {"name": "test-publish-service-updated", "description": ""}
        status, _, res_body = client.post(
            f"/api/v2/inferenceservices/{project_shared_service_id}",
            body=update_data,
            headers=headers,
        )
        assert status == 403, f"普通用户修改发布服务应该返回403, 响应: {res_body}"
        print(f"✅ 普通用户无法编辑共享服务，正确返回403")

        # 测试6: 普通用户尝试删除共享服务（应该失败，403）
        status, _, res_body = client.delete(
            f"/api/v2/inferenceservices/{project_shared_service_id}", headers=headers
        )
        assert status == 403, f"普通用户删除共享服务应该返回403, 响应: {res_body}"
        print(f"✅ 普通用户无法删除共享服务，正确返回403")

        # 测试7: 普通用户查询不存在的服务（应该失败，404）
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers
        )
        assert status == 404, f"查询不存在推服务应该返回404, 响应: {res_body}"
        print(f"✅ 查询不存在服务正确返回404")

        # 测试8: 普通用户编辑不存在的服务（应该失败，403）
        status, _, res_body = client.post(
            f"/api/v2/inferenceservices/{uuid.uuid4()}", body=update_data, headers=headers
        )
        assert status == 403, f"普通用户编辑不存在推服务应该返回403，状态码: {status}, 响应: {res_body}"
        print(f"✅ 普通用户编辑不存在服务正确返回403")

        # 测试9: 普通用户删除不存在的服务（应该失败，403）
        status, _, res_body = client.delete(f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers)
        assert status == 403, f"普通用户删除不存在推服务应该返回403，状态码: {status}, 响应: {res_body}"
        print(f"✅ 普通用户删除不存在服务正确返回403")

        # 测试10: 访问控制 - 使用不同项目的 header 查询项目级共享服务应该失败
        _, different_project, _ = get_queue_info("queue121", precreated_orgs_and_projects)
        wrong_project_headers = get_request_header(
            project=different_project, organization=organization
        )
        wrong_project_headers.update(platform_auth_headers["testuser-5"])
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{project_shared_service_id}", headers=wrong_project_headers
        )
        assert status in [
            400,
            403,
            404,
        ], f"使用不同项目的 header 查询项目级共享推理服务应该失败，状态码: {status}, 响应: {res_body}"
        print(f"✅ 使用不同项目的 header 查询项目级共享推理服务正确返回错误: {status}")

        # 测试11: 访问控制 - 使用不同项目的 header 查询组织级共享服务应该失败
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{org_shared_service_id}", headers=wrong_project_headers
        )
        assert status in [
            400,
            403,
            404,
        ], f"使用不同项目的 header 查询组织级共享推理服务应该失败，状态码: {status}, 响应: {res_body}"
        print(f"✅ 使用不同项目的 header 查询组织级共享推理服务正确返回错误: {status}")

        # 测试12: 访问控制 - 非项目成员无法访问项目共享服务
        # testuser-7 不是组织1-项目A的成员
        org1_project_a_org, org1_project_a_id, _ = get_queue_info(
            "queue111", precreated_orgs_and_projects
        )
        headers_testuser7 = get_request_header(
            project=org1_project_a_id, organization=org1_project_a_org, in_management_mode=False
        )
        headers_testuser7.update(platform_auth_headers["testuser-7"])
        status, _, res_body = client.get(
            f"/api/v2/inferenceservices/{project_shared_service_id}", headers=headers_testuser7
        )
        assert status == 403, f"非项目成员不应该能够访问项目共享推理服务，状态码: {status}, 响应: {res_body}"
        print(f"✅ 非项目成员无法访问项目共享推理服务，正确返回403")

        print("\n✅ 普通用户基本功能测试全部通过！")

    @pytest.mark.smoke
    def test_admin_management_operations(
        self,
        ctx,
        platform_auth_headers,
        precreated_orgs_and_projects,
        serving_test_task_template,
    ):
        """测试管理员的管理功能：详情查看、编辑、删除、批量删除"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue111", precreated_orgs_and_projects)

        # 测试1: 项目管理员查看项目下所有服务
        headers = get_request_header(project=project, organization=organization)
        headers["In-Management-Mode"] = True
        headers.update(platform_auth_headers["testuser-5"])

        status, _, res_body = client.get("/api/v2/inferenceservices?owner_type=1", headers=headers)
        assert status == 200, f"管理员查询推理服务列表失败, 响应: {res_body}"
        print(f"✅ 项目管理员查看项目下用户私有推理服务，共 {res_body.paging.total} 个")

        status, _, res_body = client.get("/api/v2/inferenceservices", headers=headers)
        assert status == 200, f"管理员查询推理服务列表失败, 响应: {res_body}"
        print(f"✅ 项目管理员查看项目下所有推理服务，共 {res_body.paging.total} 个")

        # 测试2: 项目管理员不支持统计
        status, _, res_body = client.get(
            "/api/v2/inferenceservices/report_by_scope?scope_type=2", headers=headers
        )
        assert status == 400, f"管理员不支持统计推理服务列表, 响应: {res_body}"
        print(f"✅ 项目管理员不支持统计，正确返回400")

        # 测试3: 组织管理员查看组织下所有服务
        org_headers = get_request_header(organization=organization)
        org_headers["In-Management-Mode"] = True
        org_headers.update(platform_auth_headers["testuser-3"])
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=org_headers)
        assert status == 200, f"组织管理员查询推理服务列表失败, 响应: {res_body}"
        print(f"✅ 组织管理员查看组织下所有推理服务，共 {res_body.paging.total} 个")

        # 测试4: 组织管理员查询非自己组织下的服务应该返回403
        org_headers.update(platform_auth_headers["testuser-5"])
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=org_headers)
        assert status == 403, "管理员查询非自己组织下的推理服务列表应该返回403"
        print(f"✅ 组织管理员查询非自己组织下的服务正确返回403")

        # 测试5: 管理员查询不存在的服务（应该返回404）
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers)
        assert status == 404, f"查询不存在推服务应该返回404, 响应: {res_body}"
        print(f"✅ 管理员查询不存在服务正确返回404")

        # 测试6: 管理员编辑和删除功能 - 先创建一个服务用于测试
        headers_creator = get_request_header(project=project, organization=organization)
        headers_creator.update(platform_auth_headers["testuser-4"])
        headers_creator["In-Management-Mode"] = False

        serving_id = _help_creating_task_with_instance(
            ctx, client, headers_creator, queue_id, serving_test_task_template
        )
        publish_data = {
            "name": "test-publish-service-for-admin",
            "description": "用于管理员测试的服务",
            "scope_type": 2,
            "scope_id": project,
        }
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers_creator
        )
        assert status == 200, f"发布服务失败, 响应: {res_body}"
        infer_id = res_body.id
        print(f"✅ 创建用于管理员测试的服务: {infer_id}")

        # 项目管理员更新项目共享服务
        headers["In-Management-Mode"] = True
        headers.update(platform_auth_headers["testuser-5"])
        update_data = {"name": "test-publish-service-updated-by-admin", "description": "管理员更新的服务"}
        status, _, res_body = client.post(
            f"/api/v2/inferenceservices/{infer_id}", body=update_data, headers=headers
        )
        assert status == 200, f"管理员修改发布服务失败, 响应: {res_body}"
        print(f"✅ 项目管理员成功更新服务")

        # 验证更新后的内容
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id}", headers=headers)
        assert status == 200, f"查询更新后的服务失败, 响应: {res_body}"
        assert (
            res_body.service.name == "test-publish-service-updated-by-admin"
        ), f"服务名称更新失败"
        assert res_body.service.description == "管理员更新的服务", f"服务描述更新失败"
        print(f"✅ 验证更新后的服务内容成功")

        # 测试7: 不同级别管理员更新不同级别服务的权限验证
        # 创建项目、组织和平台共享服务
        org_project_a, project_a, queue_id_a = get_queue_info("queue111", precreated_orgs_and_projects)

        headers_creator = get_request_header(project=project_a, organization=org_project_a)
        headers_creator.update(platform_auth_headers["testuser-4"])
        headers_creator["In-Management-Mode"] = False

        # 创建项目共享服务
        serving_id_project_shared = _help_creating_task_with_instance(
            ctx, client, headers_creator, queue_id_a, serving_test_task_template
        )
        publish_data_project_shared = {
            "name": "test-project-shared-for-admin",
            "description": "用于更新测试的项目级共享服务",
            "scope_type": 2,
            "scope_id": project_a,
        }
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_project_shared}/publish",
            body=publish_data_project_shared,
            headers=headers_creator,
        )
        assert status == 200, f"发布项目级共享服务失败, 响应: {res_body}"
        infer_id_project_shared = res_body.id

        # 创建组织共享服务
        serving_id_org_shared = _help_creating_task_with_instance(
            ctx, client, headers_creator, queue_id_a, serving_test_task_template
        )
        publish_data_org_shared = {
            "name": "test-org-shared-for-admin",
            "description": "用于更新测试的组织级共享服务",
            "scope_type": 3,
            "scope_id": org_project_a,
        }
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_org_shared}/publish",
            body=publish_data_org_shared,
            headers=headers_creator,
        )
        assert status == 200, f"发布组织级共享服务失败, 响应: {res_body}"
        infer_id_org_shared = res_body.id

        # 创建平台共享服务
        serving_id_platform_shared = _help_creating_task_with_instance(
            ctx, client, headers_creator, queue_id_a, serving_test_task_template
        )
        publish_data_platform_shared = {
            "name": "test-platform-shared-for-admin",
            "description": "用于更新测试的平台级共享服务",
            "scope_type": 4,
        }
        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_platform_shared}/publish",
            body=publish_data_platform_shared,
            headers=headers_creator,
        )
        assert status == 200, f"发布平台级共享服务失败, 响应: {res_body}"
        infer_id_platform_shared = res_body.id

        # 项目管理员只能更新项目共享服务
        headers_project_a_admin = get_request_header(project=project_a, organization=org_project_a)
        headers_project_a_admin["In-Management-Mode"] = True
        headers_project_a_admin.update(platform_auth_headers["testuser-5"])

        update_data_project = {
            "name": "test-project-shared-updated",
            "description": "项目管理员更新的项目级共享服务",
        }
        status, _, res_body = client.post(
            f"/api/v2/inferenceservices/{infer_id_project_shared}",
            body=update_data_project,
            headers=headers_project_a_admin,
        )
        assert status == 200, f"项目管理员更新项目级共享推理服务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"✅ 项目管理员成功更新项目级共享推理服务")

        # 项目管理员更新组织共享服务 - 应该失败（403）
        update_data_org = {
            "name": "test-org-shared-updated",
            "description": "项目管理员尝试更新的组织级共享服务",
        }
        status, _, res_body = client.post(
            f"/api/v2/inferenceservices/{infer_id_org_shared}",
            body=update_data_org,
            headers=headers_project_a_admin,
        )
        assert status == 403, f"项目管理员更新组织级共享推理服务应该失败（403），状态码: {status}, 响应: {res_body}"
        print(f"✅ 项目管理员无法更新组织级共享推理服务，正确返回403")

        # 组织管理员可以更新组织共享服务
        org_headers_admin = get_request_header(organization=org_project_a)
        org_headers_admin["In-Management-Mode"] = True
        org_headers_admin.update(platform_auth_headers["testuser-3"])

        update_data_org_admin = {
            "name": "test-org-shared-updated-by-org-admin",
            "description": "组织管理员更新的组织级共享服务",
        }
        status, _, res_body = client.post(
            f"/api/v2/inferenceservices/{infer_id_org_shared}",
            body=update_data_org_admin,
            headers=org_headers_admin,
        )
        assert status == 200, f"组织管理员更新组织级共享推理服务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"✅ 组织管理员成功更新组织级共享推理服务")

        # 平台管理员可以更新平台共享服务
        platform_headers_admin = get_request_header()
        platform_headers_admin["In-Management-Mode"] = True
        platform_headers_admin.update(platform_auth_headers["admin"])

        update_data_platform_admin = {
            "name": "test-platform-shared-updated-by-platform-admin",
            "description": "平台管理员更新的平台级共享服务",
        }
        status, _, res_body = client.post(
            f"/api/v2/inferenceservices/{infer_id_platform_shared}",
            body=update_data_platform_admin,
            headers=platform_headers_admin,
        )
        assert status == 200, f"平台管理员更新平台级共享推理服务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"✅ 平台管理员成功更新平台级共享推理服务")

        # 测试8: 管理员删除服务
        status, _, res_body = client.delete(f"/api/v2/inferenceservices/{infer_id}", headers=headers)
        assert status == 200, f"管理员删除服务失败，状态码: {status}, 响应: {res_body}"
        print(f"✅ 项目管理员成功删除服务")

        # 验证服务已被删除
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id}", headers=headers)
        assert status == 404, f"服务应该已被删除，状态码: {status}"
        print(f"✅ 验证服务已被删除")

        # 测试9: 管理员删除不存在的服务（应该返回404）
        status, _, res_body = client.delete(
            f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers
        )
        assert status == 404, f"删除不存在推服务应该返回404，状态码: {status}, 响应: {res_body}"
        print(f"✅ 管理员删除不存在服务正确返回404")

        # 测试10: 批量删除功能
        # 先创建多个服务用于批量删除测试
        batch_service_ids = []
        for i in range(3):
            serving_id_batch = _help_creating_task_with_instance(
                ctx, client, headers_creator, queue_id_a, serving_test_task_template
            )
            publish_data_batch = {
                "name": f"test-batch-service-{i}",
                "description": f"批量删除测试服务-{i}",
                "scope_type": 2,
                "scope_id": project_a,
            }
            status, _, res_body = client.post(
                f"/api/v2/onlineinference/{serving_id_batch}/publish",
                body=publish_data_batch,
                headers=headers_creator,
            )
            assert status == 200, f"创建批量删除测试服务失败, 响应: {res_body}"
            batch_service_ids.append(res_body.id)

        # 批量删除成功（删除2个服务）
        request_ids = batch_service_ids[:2]
        ids_param = "&".join([f"ids={id}" for id in request_ids])
        status, _, res_body = client.delete(
            f"/api/v2/inferenceservices?{ids_param}", headers=headers_project_a_admin
        )
        assert status == 200, f"批量删除成功失败，状态码: {status}, 响应: {res_body}"
        succeeded_ids = getattr(res_body, "succeeded_ids", getattr(res_body, "succeededIds", []))
        assert len(succeeded_ids) == 2, f"应该成功删除2个服务，响应: {res_body}"
        print(f"✅ 批量删除成功，删除了 {len(succeeded_ids)} 个服务")

        # 批量删除部分失败（包含不存在的ID）
        non_existent_id = str(uuid.uuid4())
        request_ids = [batch_service_ids[2], non_existent_id]
        ids_param = "&".join([f"ids={id}" for id in request_ids])
        status, _, res_body = client.delete(
            f"/api/v2/inferenceservices?{ids_param}", headers=headers_project_a_admin
        )
        assert status == 200, f"批量删除部分失败测试失败，状态码: {status}, 响应: {res_body}"
        assert len(res_body.succeeded_ids) == 1, f"应该成功删除1个服务，响应: {res_body}"
        assert res_body.error is not None, f"应该有错误信息，响应: {res_body}"
        print(f"✅ 批量删除部分失败测试通过")

        # 批量删除全部失败（所有ID都不存在）
        non_existent_ids = [str(uuid.uuid4()), str(uuid.uuid4())]
        ids_param = "&".join([f"ids={id}" for id in non_existent_ids])
        status, _, res_body = client.delete(
            f"/api/v2/inferenceservices?{ids_param}", headers=headers_project_a_admin
        )
        assert status == 404, f"批量删除全部失败测试失败，状态码: {status}, 响应: {res_body}"
        print(f"✅ 批量删除全部失败测试通过")

        # 批量删除空列表（应该返回错误）
        status, _, res_body = client.delete("/api/v2/inferenceservices", headers=headers_project_a_admin)
        assert status == 400, f"空列表批量删除应该返回错误，状态码: {status}, 响应: {res_body}"
        print(f"✅ 批量删除空列表正确返回错误")

        # 测试11: 普通用户尝试批量删除（应该被拒绝）
        headers_normal_user = get_request_header(project=project_a, organization=org_project_a)
        headers_normal_user.update(platform_auth_headers["testuser-4"])
        ids_param = f"ids={infer_id_project_shared}"
        status, _, res_body = client.delete(
            f"/api/v2/inferenceservices?{ids_param}", headers=headers_normal_user
        )
        assert status == 400, f"普通用户批量删除应该被拒绝，状态码: {status}, 响应: {res_body}"
        print(f"✅ 普通用户批量删除被拒绝，正确返回400")

        print("\n✅ 管理员管理功能测试全部通过！")


# 不添加装饰器: 本函数不作为单独用例执行，仅用于其他case调用
def _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template):
    # 1. 创建一个在线推理任务
    status, _, res_body = client.post(
        "/api/v2/onlineinference",
        body=serving_test_task_template("serving_task", queue_id=queue_id),
        headers=headers,
    )
    assert status == 200
    serving_id = res_body.id

    # 手动修改数据库，将任务状态设置为已部署（4）并添加运行时实例
    db = ctx.pgsql_database("PlatformPgsqlDB")

    # 创建运行时实例记录
    instance_id = str(uuid.uuid4())
    # 更新任务状态为已部署
    db.execute(
        f"UPDATE infer_serving SET state = 4, job_id = '{instance_id}' WHERE id = '{serving_id}'",
        False,
    )
    runtime_info = '{"model_name": "test-model", "served_model_name": "test-served-model", "engine_version": "v1.0"}'
    db.execute(
        f"""
        INSERT INTO infer_serving_instances (
            id, infer_serving_id, name, actual_replicas, actual_prefill_replicas, actual_decoder_replicas,
            instance_state, health_status, state_reason, runtime_info, endpoint_url,
            started_at, last_health_check, created_at, updated_at
        ) VALUES (
            '{instance_id}', '{serving_id}', 'test-instance', 1, 1, 0,
            'Running', 1, 'healthy', '{runtime_info}', 'http://test-endpoint:8080',
            NOW(), NOW(), NOW(), NOW()
        )
    """,
        False,
    )

    return serving_id
