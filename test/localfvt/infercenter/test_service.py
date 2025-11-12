import uuid

import pytest

from test.localfvt.utils import (get_queue_info, get_request_header, pretty_print_json, OWNER_TYPE_USER,
                                 OWNER_TYPE_PROJECT, OWNER_TYPE_ORGANIZATION, OWNER_TYPE_PLATFORM)

class TestServiceManager:

    @pytest.mark.smoke
    def test_serving_task_publish(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Serving Task Publish function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        #jobmanager = ctx.grpc_server("JobManagerServer")
        #jobmanager.start()

        #quotamanager = ctx.grpc_server("QuotaManagerServer")
        #quotamanager.start()

        infercenter = ctx.grpc_server("InferCenter")
        try:
            infercenter.start()
        except Exception as e:
            # 查看服务日志
            logs, _ = infercenter.info_log()
            print("Service logs:", logs)
            raise e

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue122", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        # 使用testuser-5创建任务，因为他同时在两个项目里
        headers.update(platform_auth_headers["testuser-5"])

        # 创建一个在线推理任务
        serving_id = _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)

        # 测试发布服务（项目范围）
        publish_data = {
            "name": "test-publish-service",
            "description": "测试发布的推理服务",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"
        print(f"发布推理服务成功: {res_body}")

        # 创建第二个任务用于组织级发布测试
        serving_id_org = _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)
        publish_data_org = {
            "name": "test-publish-service-org",
            "description": "测试发布的推理服务（组织级）",
            "scope_type": 3,  # ORGANIZATION scope
            "scope_id": organization
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_org}/publish", body=publish_data_org, headers=headers)
        assert status == 200, f"发布组织级服务失败, 响应: {res_body}"
        print(f"发布组织级推理服务成功: {res_body}")

        # 测试重复发布相同任务（应该失败）
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        print(f"重复发布返回状态码: {status}, 响应体: {res_body}")
        assert status == 409, f"重复发布应该返回冲突错误，实际状态码: {status}, 响应: {res_body}"
        print(f"重复发布正确返回冲突错误: {status}")

        # 测试发布不存在的任务（应该失败）
        fake_id = str(uuid.uuid4())
        status, _, res_body = client.post(f"/api/v2/onlineinference/{fake_id}/publish", body=publish_data, headers=headers)
        assert status == 404, f"发布不存在任务应该返回404, 实际状态码: {status}"
        print(f"发布不存在任务正确返回404错误: {status}")

        # 测试参数验证（缺少必要参数）
        invalid_publish_data = {"description": "缺少name参数"}
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_org}/publish", body=invalid_publish_data, headers=headers)
        assert status == 400, f"缺少必要参数应该返回400, 实际状态码: {status}"
        print(f"参数验证正确返回400错误: {status}")

        status, _, res_body = client.post("/api/v2/onlineinference", body=serving_test_task_template("undeployed_task", queue_id=queue_id), headers=headers)
        assert status == 200
        undeployed_id = res_body.id
        # 测试发布未部署的任务（应该失败）
        status, _, res_body = client.post(f"/api/v2/onlineinference/{undeployed_id}/publish", body=publish_data, headers=headers)
        assert status == 409, f"发布未部署任务应该返回冲突错误，实际状态码: {status}"
        print(f"发布未部署任务正确返回冲突错误: {status}")

        # 测试权限验证：用户只能发布自己的任务
        # 使用 queue121，因为 testuser-4 和 testuser-5 都有权限使用这个队列
        org_for_auth, project_for_auth, queue_id_for_auth = get_queue_info("queue121", precreated_orgs_and_projects)

        # 使用 testuser-4 创建第一个任务（用户A的任务）
        headers_user_a = get_request_header(project=project_for_auth, organization=org_for_auth)
        headers_user_a.update(platform_auth_headers["testuser-4"])
        headers_user_a["In-Management-Mode"] = False

        serving_id_user_a = _help_creating_task_with_instance(ctx, client, headers_user_a, queue_id_for_auth, serving_test_task_template)

        # 使用 testuser-5 创建第二个任务（用户B的任务）
        headers_user_b = get_request_header(project=project_for_auth, organization=org_for_auth)
        headers_user_b.update(platform_auth_headers["testuser-5"])
        headers_user_b["In-Management-Mode"] = False

        serving_id_user_b = _help_creating_task_with_instance(ctx, client, headers_user_b, queue_id_for_auth, serving_test_task_template)

        # 测试：用户A尝试发布自己的任务 - 应该成功
        publish_data_own = {
            "name": "test-publish-own-service",
            "description": "用户A发布自己的服务",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project_for_auth
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_user_a}/publish", body=publish_data_own, headers=headers_user_a)
        assert status == 200, f"用户A发布自己的任务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"✅ 用户A成功发布自己的任务: {res_body.id}")

        # 测试：用户A尝试发布用户B的任务 - 应该失败（403）
        publish_data_other = {
            "name": "test-publish-other-service",
            "description": "用户A尝试发布用户B的服务",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project_for_auth
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_user_b}/publish", body=publish_data_other, headers=headers_user_a)
        assert status == 403, f"用户A发布其他用户的任务应该返回403，状态码: {status}, 响应: {res_body}"
        print(f"✅ 用户A无法发布其他用户的任务，正确返回403")

        # 测试：用户B尝试发布自己的任务 - 应该成功
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_user_b}/publish", body=publish_data_other, headers=headers_user_b)
        assert status == 200, f"用户B发布自己的任务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"✅ 用户B成功发布自己的任务: {res_body.id}")

        # 测试：用户B尝试发布用户A的任务 - 应该失败（403）
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_user_a}/publish", body=publish_data_own, headers=headers_user_b)
        assert status == 403, f"用户B发布其他用户的任务应该返回403，状态码: {status}, 响应: {res_body}"
        print(f"✅ 用户B无法发布其他用户的任务，正确返回403")

        # 测试：项目ID不匹配的情况 - 即使用户是owner，项目ID不一致也不能发布
        # 在项目A中创建一个任务（使用 queue111）
        org1_project_a, project_a, queue_id_a = get_queue_info("queue111", precreated_orgs_and_projects)
        headers_project_a = get_request_header(project=project_a, organization=org1_project_a)
        headers_project_a.update(platform_auth_headers["testuser-4"])
        headers_project_a["In-Management-Mode"] = False

        serving_id_project_a = _help_creating_task_with_instance(ctx, client, headers_project_a, queue_id_a, serving_test_task_template)

        # 尝试用项目B的header来发布项目A中的任务（项目ID不匹配）
        # 注意：testuser-4 是项目A中任务的owner，但使用项目B的header
        org1_project_b, project_b, _ = get_queue_info("queue121", precreated_orgs_and_projects)
        headers_project_b = get_request_header(project=project_b, organization=org1_project_b)
        headers_project_b.update(platform_auth_headers["testuser-4"])
        headers_project_b["In-Management-Mode"] = False

        publish_data_project_mismatch = {
            "name": "test-publish-project-mismatch",
            "description": "项目ID不匹配的发布测试",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project_b
        }

        status, _, res_body = client.post(
            f"/api/v2/onlineinference/{serving_id_project_a}/publish",
            body=publish_data_project_mismatch,
            headers=headers_project_b
        )
        assert status == 400, f"项目ID不匹配应该返回400（验证错误），状态码: {status}, 响应: {res_body}"
        print(f"✅ 即使用户是任务owner，项目ID不匹配也不能发布，正确返回400")

        print("\n✅ 发布服务测试全部通过！")

    @pytest.mark.smoke
    def test_infer_service_basic(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Inference Service Query function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        #jobmanager = ctx.grpc_server("JobManagerServer")
        #jobmanager.start()

        #quotamanager = ctx.grpc_server("QuotaManagerServer")
        #quotamanager.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue121", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        # 创建一个在线推理任务
        serving_id = _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)

        # 测试发布服务（项目范围）
        publish_data = {
            "name": "test-publish-service",
            "description": "项目级共享（组织1-项目B）",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"
        infer_id = res_body.id

        # 查询详情
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id}", headers=headers)
        assert status == 200
        print(f"根据ID获取推理服务详情成功: {pretty_print_json(res_body)}")
        assert res_body.service.owner_type == OWNER_TYPE_PROJECT, f"项目共享推理服务详情中应该包含owner_type: {res_body.service.owner_type}"
        assert hasattr(res_body.service, 'organization_name'), f"项目共享推理服务详情中应该包含organization_name: {res_body.service.organization_name}"
        assert hasattr(res_body.service, 'project_name'), f"项目共享推理服务详情中应该包含project_name: {res_body.service.project_name}"
        assert hasattr(res_body.service, 'creator_name'), f"项目共享推理服务详情中应该包含creator_name: {res_body.service.creator_name}"
        assert not hasattr(res_body.service, 'owner_id'), f"项目共享推理服务详情中不应该包含owner_name: {res_body.service.owner_id}"
        assert not hasattr(res_body.service, 'owner_name'), f"项目共享推理服务详情中不应该包含owner_name: {res_body.service.owner_name}"

        # 测试发布服务（组织范围）
        publish_data = {
            "name": "test-publish-service-org",
            "description": "组织级共享（组织1）",
            "scope_type": 3,  # ORGANIZATION scope
            "scope_id": organization
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"
        infer_id_org = res_body.id

        # 测试发布服务（平台范围）
        publish_data = {
            "name": "test-publish-service-platform",
            "description": "平台级共享",
            "scope_type": 4,  # PLATFORM scope
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"
        infer_id_platform = res_body.id

        # 普通用户查看项目下私有
        status, _, res_body = client.get("/api/v2/inferenceservices?owner_type=1", headers=headers)
        assert status == 200
        assert int(res_body.paging.total) == 1, "普通用户查询推理服务列表失败"
        assert res_body.list[0].owner_type == OWNER_TYPE_USER, f"普通用户查询推理服务列表中应该包含owner_type: {res_body.list[0].owner_type}"

        # 普通用户查看项目下可见(包含testdata里的项目B共享)
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=headers)
        assert status == 200
        assert int(res_body.paging.total) == 3, "普通用户查询推理服务列表失败"

        status, _, res_body = client.get("/api/v2/inferenceservices?owner_type=2&owner_type=3&owner_type=4&include_ancestor_shared=true", headers=headers)
        assert status == 200
        print(f"获取推理服务列表: {pretty_print_json(res_body)}")
        assert int(res_body.paging.total) == 7, "查询项目往上所有可见共享推理服务列表失败"

        status, _, res_body = client.get("/api/v2/inferenceservices/report_by_scope?scope_type=2", headers=headers)
        assert status == 200, f"统计推理服务列表失败, 响应: {res_body}"
        print(f"推理服务项目统计数据: {res_body}")
        assert int(res_body.stats.total) == 3, f"统计推理服务列表失败"
        assert int(res_body.stats.owner) == 1, f"统计推理服务列表失败"
        assert int(res_body.stats.share) == 2, f"统计推理服务列表失败"

        # 按组织查看
        org_headers = get_request_header(organization=organization)
        org_headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=org_headers)
        assert status == 200
        assert int(res_body.paging.total) == 7, "按组织查看推理服务列表失败"

        status, _, res_body = client.get("/api/v2/inferenceservices/report_by_scope?scope_type=3", headers=org_headers)
        assert status == 200, f"统计推理服务列表失败, 响应: {res_body}"
        print(f"推理服务项目统计数据: {res_body}")
        assert int(res_body.stats.total) == 7, f"统计推理服务列表失败"
        assert int(res_body.stats.owner) == 1, f"统计推理服务列表失败"
        assert int(res_body.stats.share) == 6, f"统计推理服务列表失败"

        status, _, res_body = client.get(f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers)
        assert status == 404, f"查询不存在推服务失败, 响应: {res_body}"

        # 测试查询组织级共享推理服务详情
        # 使用组织级别的 header（设置 organization_id，不设置 project_id）
        org_headers_for_detail = get_request_header(organization=organization)
        org_headers_for_detail.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id_org}", headers=org_headers_for_detail)
        assert status == 200, f"查询组织级共享推理服务详情失败, 响应: {res_body}"
        print(f"根据ID获取组织级共享推理服务详情成功: {pretty_print_json(res_body)}")
        assert res_body.service.owner_type == OWNER_TYPE_ORGANIZATION, f"组织级共享推理服务详情中应该包含owner_type: {res_body.service.owner_type}"
        assert hasattr(res_body.service, 'organization_name'), f"组织级共享推理服务详情中应该包含organization_name: {res_body.service.organization_name}"
        assert hasattr(res_body.service, 'creator_name'), f"组织级共享推理服务详情中应该包含creator_name: {res_body.service.creator_name}"
        assert not hasattr(res_body.service, 'project_name'), f"组织级共享推理服务详情中不应该包含project_name"
        assert not hasattr(res_body.service, 'owner_id'), f"组织级共享推理服务详情中不应该包含owner_id"
        assert not hasattr(res_body.service, 'owner_name'), f"组织级共享推理服务详情中不应该包含owner_name"

        # 测试查询组织级共享推理服务时使用不同项目的 header 应该失败
        # 获取同一组织下的不同项目（org1 的 projectA）
        _, different_project, _ = get_queue_info("queue111", precreated_orgs_and_projects)
        wrong_project_headers = get_request_header(project=different_project, organization=organization)
        wrong_project_headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id_org}", headers=wrong_project_headers)
        assert status in [400, 403, 404], f"使用不同项目的 header 查询组织级共享推理服务应该失败，状态码: {status}, 响应: {res_body}"
        print(f"✅ 使用不同项目的 header 查询组织级共享推理服务正确返回错误: {status}")

        # 测试查询平台级共享推理服务详情
        # 使用平台级别的 header（不设置 project_id 和 organization_id）
        platform_headers = get_request_header()
        platform_headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id_platform}", headers=platform_headers)
        assert status == 200, f"查询平台级共享推理服务详情失败, 响应: {res_body}"
        print(f"根据ID获取平台级共享推理服务详情成功: {pretty_print_json(res_body)}")
        assert res_body.service.owner_type == OWNER_TYPE_PLATFORM, f"平台级共享推理服务详情中应该包含owner_type: {res_body.service.owner_type}"
        assert hasattr(res_body.service, 'creator_name'), f"平台级共享推理服务详情中应该包含creator_name: {res_body.service.creator_name}"
        assert not hasattr(res_body.service, 'organization_name'), f"平台级共享推理服务详情中不应该包含organization_name"
        assert not hasattr(res_body.service, 'project_name'), f"平台级共享推理服务详情中不应该包含project_name"
        assert not hasattr(res_body.service, 'owner_id'), f"平台级共享推理服务详情中不应该包含owner_id"
        assert not hasattr(res_body.service, 'owner_name'), f"平台级共享推理服务详情中不应该包含owner_name"

        # 测试查询平台级共享推理服务时使用项目 ID 的 header 应该失败
        wrong_platform_headers = get_request_header(project=project, organization=organization)
        wrong_platform_headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id_platform}", headers=wrong_platform_headers)
        assert status == 200, f"使用项目 ID 的 header 查询平台级共享推理服务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"使用项目 ID 的 header 查询平台级共享推理服务成功: {status}")

        # 测试查询项目级共享推理服务时使用不同项目的 header 应该失败
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id}", headers=wrong_project_headers)
        assert status in [400, 403, 404], f"使用不同项目的 header 查询项目级共享推理服务应该失败，状态码: {status}, 响应: {res_body}"
        print(f"✅ 使用不同项目的 header 查询项目级共享推理服务正确返回错误: {status}")

        status, _, res_body = client.get("/api/v2/inferenceservices?name=test&state=3&health_status=1", headers=headers)
        assert status == 200, f"给定过滤条件获取推理服务列表失败, 响应: {res_body}"
        print(f"给定过滤条件获取推理服务列表: {pretty_print_json(res_body)}")
        #assert int(res_body.paging.total) == 3, "查询共享推理服务列表失败"

        update_data = {
            "name": "test-publish-service-updated",
            "description": ""
        }
        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id}", body=update_data, headers=headers)
        assert status == 403, f"普通用户修改发布服务应该返回403, 响应: {res_body}"

        status, _, res_body = client.post(f"/api/v2/inferenceservices/{uuid.uuid4()}", body=update_data, headers=headers)
        assert status == 403, f"普通用户编辑不存在推服务失败，状态码: {status}, 响应: {res_body}"

        status, _, res_body = client.delete(f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers)
        assert status == 403, f"普通用户删除不存在推服务失败，状态码: {status}, 响应: {res_body}"

        status, _, res_body = client.delete(f"/api/v2/inferenceservices/{infer_id}", headers=headers)
        assert status == 403, f"删除推服务服失败，状态码: {status}, 响应: {res_body}"

    @pytest.mark.smoke
    def test_infer_service_management(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Inference Service Query function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        #jobmanager = ctx.grpc_server("JobManagerServer")
        #jobmanager.start()

        #quotamanager = ctx.grpc_server("QuotaManagerServer")
        #quotamanager.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue111", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        # 创建一个在线推理任务
        serving_id = _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)

        # 测试发布服务（项目范围）
        publish_data = {
            "name": "test-publish-service",
            "description": "项目级共享（组织1-项目B）",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project
        }

        headers["In-Management-Mode"] = True
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 403, f"发布服务失败, 响应: {res_body}"

        headers["In-Management-Mode"] = False
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"
        infer_id = res_body.id

        # 切换到管理员身份
        headers["In-Management-Mode"] = True
        headers.update(platform_auth_headers["testuser-5"])
        # 管理员查看项目下用户私有推理服务
        status, _, res_body = client.get("/api/v2/inferenceservices?owner_type=1", headers=headers)
        assert status == 200
        assert int(res_body.paging.total) == 2, "管理员查询推理服务列表失败"

        # 管理员查看项目下可见(包含testdata里的项目A共享)
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=headers)
        assert status == 200
        assert int(res_body.paging.total) == 4, "管理员查询推理服务列表失败"

        status, _, res_body = client.get("/api/v2/inferenceservices/report_by_scope?scope_type=2", headers=headers)
        assert status == 400, f"管理员不支持统计推理服务列表, 响应: {res_body}"

        # 按组织查看
        org_headers = get_request_header(organization=organization)
        org_headers["In-Management-Mode"] = True
        org_headers.update(platform_auth_headers["testuser-3"])
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=org_headers)
        assert status == 200
        assert int(res_body.paging.total) == 6, "管理员按组织查看推理服务列表失败"

        org_headers.update(platform_auth_headers["testuser-5"])
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=org_headers)
        assert status == 403, "管理员查询非自己组织下的推理服务列表应该返回403"

        del org_headers["Organization-ID"]
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=org_headers)
        assert status == 200
        assert int(res_body.paging.total) == 4, "管理员（非平台）按平台范围查看推理服务列表失败"

        status, _, res_body = client.get(f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers)
        assert status == 404, f"查询不存在推服务失败, 响应: {res_body}"

        update_data = {
            "name": "test-publish-service-updated",
            "description": ""
        }
        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id}", body=update_data, headers=headers)
        assert status == 200, f"修改发布服务失败, 响应: {res_body}"

        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id}", headers=headers)
        assert status == 200
        print(f"修改后的对象: {res_body}")
        assert res_body.service.name == "test-publish-service-updated", f"修改发布服务失败, 名字没有被正确修改"
        assert not hasattr(res_body.service, "description") or res_body.service.description == "", f"修改发布服务失败, 描述没有被正确修改"

        status, _, res_body = client.post(f"/api/v2/inferenceservices/{uuid.uuid4()}", body=update_data, headers=headers)
        assert status == 404, f"编辑不存在推服务失败，状态码: {status}, 响应: {res_body}"

        status, _, res_body = client.delete(f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers)
        assert status == 404, f"删除不存在推服务失败，状态码: {status}, 响应: {res_body}"

        status, _, res_body = client.delete(f"/api/v2/inferenceservices/{infer_id}", headers=headers)
        assert status == 200, f"删除推服务服失败，状态码: {status}, 响应: {res_body}"

        # 管非理员查看项目下（项目B）
        headers["In-Management-Mode"] = True
        headers["Project-ID"] = "f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=headers)
        assert status == 403, "管理员查询非自己项目下的推理服务列表应该返回403"

        # 测试：不同级别管理员更新推理服务资产的权限验证
        # 获取项目A的信息（queue111对应项目A）
        org_project_a, project_a, queue_id_a = get_queue_info("queue111", precreated_orgs_and_projects)

        # 使用项目A的普通用户创建任务并发布为项目、组织和平台共享服务
        headers_creator = get_request_header(project=project_a, organization=org_project_a)
        headers_creator.update(platform_auth_headers["testuser-4"])
        headers_creator["In-Management-Mode"] = False

        # 创建项目共享服务
        serving_id_project_shared = _help_creating_task_with_instance(ctx, client, headers_creator, queue_id_a, serving_test_task_template)
        publish_data_project_shared = {
            "name": "test-project-shared-service-for-update",
            "description": "用于更新测试的项目级共享服务",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project_a
        }
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_project_shared}/publish", body=publish_data_project_shared, headers=headers_creator)
        assert status == 200, f"发布项目级共享服务失败, 响应: {res_body}"
        infer_id_project_shared = res_body.id
        print(f"✅ 创建项目级共享推理服务成功: {infer_id_project_shared}")

        # 创建组织共享服务
        serving_id_org_shared = _help_creating_task_with_instance(ctx, client, headers_creator, queue_id_a, serving_test_task_template)
        publish_data_org_shared = {
            "name": "test-org-shared-service-for-update",
            "description": "用于更新测试的组织级共享服务",
            "scope_type": 3,  # ORGANIZATION scope
            "scope_id": org_project_a
        }
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_org_shared}/publish", body=publish_data_org_shared, headers=headers_creator)
        assert status == 200, f"发布组织级共享服务失败, 响应: {res_body}"
        infer_id_org_shared = res_body.id
        print(f"✅ 创建组织级共享推理服务成功: {infer_id_org_shared}")

        # 创建平台共享服务
        serving_id_platform_shared = _help_creating_task_with_instance(ctx, client, headers_creator, queue_id_a, serving_test_task_template)
        publish_data_platform_shared = {
            "name": "test-platform-shared-service-for-update",
            "description": "用于更新测试的平台级共享服务",
            "scope_type": 4,  # PLATFORM scope
        }
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_platform_shared}/publish", body=publish_data_platform_shared, headers=headers_creator)
        assert status == 200, f"发布平台级共享服务失败, 响应: {res_body}"
        infer_id_platform_shared = res_body.id
        print(f"✅ 创建平台级共享推理服务成功: {infer_id_platform_shared}")

        # 测试1: 项目管理员（testuser-5，非组织管理员）只能更新项目共享推理服务
        headers_project_a_admin = get_request_header(project=project_a, organization=org_project_a)
        headers_project_a_admin["In-Management-Mode"] = True
        headers_project_a_admin.update(platform_auth_headers["testuser-5"])

        # 项目管理员更新项目共享服务 - 应该成功
        update_data_project = {
            "name": "test-project-shared-service-updated",
            "description": "项目管理员更新的项目级共享服务"
        }
        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id_project_shared}", body=update_data_project, headers=headers_project_a_admin)
        assert status == 200, f"项目管理员更新项目级共享推理服务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"✅ 项目管理员成功更新项目级共享推理服务")

        # 项目管理员更新组织共享服务 - 应该失败（403）
        update_data_org = {
            "name": "test-org-shared-service-updated",
            "description": "项目管理员尝试更新的组织级共享服务"
        }
        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id_org_shared}", body=update_data_org, headers=headers_project_a_admin)
        assert status == 403, f"项目管理员更新组织级共享推理服务应该失败（403），状态码: {status}, 响应: {res_body}"
        print(f"✅ 项目管理员无法更新组织级共享推理服务，正确返回403")

        # 项目管理员更新平台共享服务 - 应该失败（403）
        update_data_platform = {
            "name": "test-platform-shared-service-updated",
            "description": "项目管理员尝试更新的平台级共享服务"
        }
        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id_platform_shared}", body=update_data_platform, headers=headers_project_a_admin)
        assert status == 403, f"项目管理员更新平台级共享推理服务应该失败（403），状态码: {status}, 响应: {res_body}"
        print(f"✅ 项目管理员无法更新平台级共享推理服务，正确返回403")

        # 测试2: 组织管理员（testuser-3）可以更新组织共享推理服务
        org_headers_admin = get_request_header(organization=org_project_a)
        org_headers_admin["In-Management-Mode"] = True
        org_headers_admin.update(platform_auth_headers["testuser-3"])

        # 组织管理员更新组织共享服务 - 应该成功
        update_data_org_admin = {
            "name": "test-org-shared-service-updated-by-org-admin",
            "description": "组织管理员更新的组织级共享服务"
        }
        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id_org_shared}", body=update_data_org_admin, headers=org_headers_admin)
        assert status == 200, f"组织管理员更新组织级共享推理服务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"✅ 组织管理员成功更新组织级共享推理服务")

        # 验证更新后的内容
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id_org_shared}", headers=org_headers_admin)
        assert status == 200, f"查询更新后的组织级共享推理服务失败, 响应: {res_body}"
        assert res_body.service.name == "test-org-shared-service-updated-by-org-admin", f"组织级共享推理服务名称更新失败"
        assert res_body.service.description == "组织管理员更新的组织级共享服务", f"组织级共享推理服务描述更新失败"

        # 组织管理员更新平台共享服务 - 应该失败（403）
        update_data_platform_org = {
            "name": "test-platform-shared-service-updated-by-org-admin",
            "description": "组织管理员尝试更新的平台级共享服务"
        }
        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id_platform_shared}", body=update_data_platform_org, headers=org_headers_admin)
        assert status == 403, f"组织管理员更新平台级共享推理服务应该失败（403），状态码: {status}, 响应: {res_body}"
        print(f"✅ 组织管理员无法更新平台级共享推理服务，正确返回403")

        # 测试3: 平台管理员（admin）可以更新平台共享推理服务
        platform_headers_admin = get_request_header()
        platform_headers_admin["In-Management-Mode"] = True
        platform_headers_admin.update(platform_auth_headers["admin"])

        # 平台管理员更新平台共享服务 - 应该成功
        update_data_platform_admin = {
            "name": "test-platform-shared-service-updated-by-platform-admin",
            "description": "平台管理员更新的平台级共享服务"
        }
        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id_platform_shared}", body=update_data_platform_admin, headers=platform_headers_admin)
        assert status == 200, f"平台管理员更新平台级共享推理服务应该成功，状态码: {status}, 响应: {res_body}"
        print(f"✅ 平台管理员成功更新平台级共享推理服务")

        # 验证更新后的内容
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{infer_id_platform_shared}", headers=platform_headers_admin)
        assert status == 200, f"查询更新后的平台级共享推理服务失败, 响应: {res_body}"
        assert res_body.service.name == "test-platform-shared-service-updated-by-platform-admin", f"平台级共享推理服务名称更新失败"
        assert res_body.service.description == "平台管理员更新的平台级共享服务", f"平台级共享推理服务描述更新失败"


    @pytest.mark.smoke
    def test_batch_delete_inference_service(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Inference Service Batch Delete function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue111", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        # 批量删除测试：先创建多个推理服务
        batch_service_ids = []
        for i in range(3):
            # 创建新的推理任务并发布为服务
            serving_id = _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)
            publish_data = {
                "name": f"test-batch-service-{i}",
                "description": f"批量删除测试服务-{i}",
                "scope_type": 2,  # PROJECT scope
                "scope_id": project
            }
            headers["In-Management-Mode"] = False
            status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
            assert status == 200, f"创建批量删除测试服务失败, 响应: {res_body}"
            batch_service_ids.append(res_body.id)

        # 切换回管理员身份进行批量删除测试
        headers["In-Management-Mode"] = True
        headers.update(platform_auth_headers["testuser-5"])

        # 测试1: 批量删除成功（删除2个服务）
        # 使用查询参数传递ID列表
        request_ids = batch_service_ids[:2]
        ids_param = "&".join([f"ids={id}" for id in request_ids])
        status, _, res_body = client.delete(f"/api/v2/inferenceservices?{ids_param}", headers=headers)
        assert status == 200, f"批量删除成功失败，状态码: {status}, 响应: {res_body}"
        # 新的返回格式：succeeded_ids 和 error
        succeeded_ids = getattr(res_body, 'succeeded_ids', getattr(res_body, 'succeededIds', []))
        error = getattr(res_body, 'error', None)

        assert len(succeeded_ids) == 2, f"应该成功删除2个服务，响应: {res_body}"
        assert error is None, f"应该没有错误信息，响应: {res_body}"
        assert set(succeeded_ids) == set(request_ids), f"成功删除的ID应该匹配请求的ID，响应: {res_body}"

        # 验证这些服务确实被删除了
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{batch_service_ids[0]}", headers=headers)
        assert status == 404, f"服务应该已被删除，状态码: {status}"

        # 测试2: 批量删除部分失败（包含不存在的ID）
        non_existent_id = str(uuid.uuid4())
        request_ids = [batch_service_ids[2], non_existent_id]
        ids_param = "&".join([f"ids={id}" for id in request_ids])
        status, _, res_body = client.delete(f"/api/v2/inferenceservices?{ids_param}", headers=headers)
        assert status == 200, f"批量删除部分失败测试失败，状态码: {status}, 响应: {res_body}"
        assert len(res_body.succeeded_ids) == 1, f"应该成功删除1个服务，响应: {res_body}"
        assert res_body.succeeded_ids[0] == batch_service_ids[2], f"成功删除的ID应该是存在的服务ID，响应: {res_body}"
        assert res_body.error is not None, f"应该有错误信息，响应: {res_body}"
        assert res_body.error.code == "PARTIAL_FAILURE", f"错误码应该是PARTIAL_FAILURE，响应: {res_body}"

        # 测试3: 批量删除全部失败（所有ID都不存在）
        non_existent_ids = [str(uuid.uuid4()), str(uuid.uuid4())]
        ids_param = "&".join([f"ids={id}" for id in non_existent_ids])
        status, _, res_body = client.delete(f"/api/v2/inferenceservices?{ids_param}", headers=headers)
        assert status == 404, f"批量删除全部失败测试失败，状态码: {status}, 响应: {res_body}"

        # 测试4: 批量删除权限验证（非管理员用户）
        headers["In-Management-Mode"] = False
        headers.update(platform_auth_headers["testuser-4"])
        # 创建新服务用于权限测试
        serving_id_for_auth = _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)
        publish_data = {
            "name": "test-auth-service",
            "description": "权限测试服务",
            "scope_type": 2,
            "scope_id": project
        }
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id_for_auth}/publish", body=publish_data, headers=headers)
        assert status == 200, f"创建权限测试服务失败, 响应: {res_body}"
        auth_test_id = res_body.id

        # 普通用户尝试批量删除（应该被拒绝）
        ids_param = f"ids={auth_test_id}"
        status, _, res_body = client.delete(f"/api/v2/inferenceservices?{ids_param}", headers=headers)
        assert status == 400, f"普通用户批量删除应该被拒绝，状态码: {status}, 响应: {res_body}"

        # 测试5: 批量删除空列表（应该返回错误）
        status, _, res_body = client.delete("/api/v2/inferenceservices", headers=headers)
        assert status == 400, f"空列表批量删除应该返回错误，状态码: {status}, 响应: {res_body}"

    @pytest.mark.smoke
    def test_infer_service_filter_by_owner_type(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Inference Service Filter by owner_type function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue111", precreated_orgs_and_projects)
        headers = get_request_header(in_management_mode=False)
        headers.update(platform_auth_headers["testuser-5"])

        # 使用 testdata 中已有的推理服务进行测试
        # testdata 包含：1个平台共享、2个组织共享、2个项目共享、1个个人私有（testuser-5）
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=headers)
        assert status == 200, f"查询推理服务列表失败, 响应: {res_body}"
        print(f"查询推理服务列表结果: {pretty_print_json(res_body)}")
        assert int(res_body.paging.total) == 6, f"应该看到6个推理服务"
        print(f"✅ 查询推理服务列表测试通过，共 {res_body.paging.total} 个服务")

        # 测试1: 按单个 owner_type 过滤 - 用户级 (owner_type=user)
        status, _, res_body = client.get(f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_USER}", headers=headers)
        assert status == 200, f"按用户级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 1, f"应该看到1个推理服务"


        # 测试2: 按单个 owner_type 过滤 - 项目级 (owner_type=project)
        status, _, res_body = client.get(f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_PROJECT}", headers=headers)
        assert status == 200, f"按项目级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 2, f"应该看到2个推理服务"

        # 测试3: 按单个 owner_type 过滤 - 组织级 (owner_type=organization)
        status, _, res_body = client.get(f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_ORGANIZATION}", headers=headers)
        assert status == 200, f"按组织级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 2, f"应该看到2个推理服务"

        # 测试4: 按单个 owner_type 过滤 - 平台级 (owner_type=platform)
        status, _, res_body = client.get(f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_PLATFORM}", headers=headers)
        assert status == 200, f"按平台级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 1, f"应该看到1个推理服务"

        # 测试5: 按多个 owner_type 过滤 - 项目级和组织级
        status, _, res_body = client.get(f"/api/v2/inferenceservices?owner_type={OWNER_TYPE_PROJECT}&owner_type={OWNER_TYPE_ORGANIZATION}", headers=headers)
        assert status == 200, f"按项目级和组织级过滤失败, 响应: {res_body}"
        assert int(res_body.paging.total) == 4, f"应该看到4个推理服务"

    @pytest.mark.smoke
    def test_infer_service_access_control(self, ctx, platform_auth_headers, precreated_orgs_and_projects):
        """ Inference Service Access Control - 测试非项目成员无法访问项目共享推理服务 """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        # 获取组织1-项目B的信息（testuser-7 不是这个项目的成员）
        # queue121 对应组织1-项目B
        org1_project_b_org, org1_project_b_id, _ = get_queue_info("queue121", precreated_orgs_and_projects)

        # 获取组织2-项目A的信息（testuser-7 是这个项目的 owner）
        # queue211 对应组织2-项目A
        org2_project_a_org, org2_project_a_id, _ = get_queue_info("queue211", precreated_orgs_and_projects)

        # testdata 中组织1-项目B的共享推理服务ID
        org1_project_b_shared_service_id = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb2"

        # 使用 testuser-7（属于组织2，不是组织1-项目B的成员）
        headers_testuser7 = get_request_header(in_management_mode=False)
        headers_testuser7.update(platform_auth_headers["testuser-7"])

        # 测试1: testuser-7 尝试获取组织1-项目B的共享推理服务详情（不提供 project-id 和 organization-id）
        # 应该失败，因为：
        # - CheckAuth 会走到平台级别分支，直接通过
        # - 但业务层的 validateProjectScope 会要求 project-id，如果为空则返回错误
        # - 或者如果允许通过，也应该验证用户是否有权限访问该项目
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{org1_project_b_shared_service_id}", headers=headers_testuser7)
        assert status in [400, 403], f"testuser-7 不应该能够访问组织1-项目B的共享推理服务（不提供 project-id），状态码: {status}, 响应: {res_body}"
        print(f"✅ testuser-7 无法访问组织1-项目B的共享推理服务（不提供 project-id），正确返回错误: {status}")

        # 测试2: testuser-7 尝试获取组织1-项目B的共享推理服务详情（提供错误的 project-id，使用组织2-项目A的 project-id）
        # 应该失败，因为 project-id 不匹配
        headers_testuser7_wrong_project = get_request_header(project=org2_project_a_id, organization=org2_project_a_org, in_management_mode=False)
        headers_testuser7_wrong_project.update(platform_auth_headers["testuser-7"])
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{org1_project_b_shared_service_id}", headers=headers_testuser7_wrong_project)
        assert status in [400, 403], f"testuser-7 不应该能够访问组织1-项目B的共享推理服务（project-id 不匹配），状态码: {status}, 响应: {res_body}"
        print(f"✅ testuser-7 无法访问组织1-项目B的共享推理服务（project-id 不匹配），正确返回错误: {status}")

        # 测试3: testuser-7 尝试获取组织1-项目B的共享推理服务详情（提供正确的 project-id，但用户不是项目成员）
        # 应该失败，因为 testuser-7 不是组织1-项目B的成员
        # CheckAuth 应该检查用户是否有权限访问该项目，如果没有权限则返回 403
        headers_testuser7_correct_project = get_request_header(project=org1_project_b_id, organization=org1_project_b_org, in_management_mode=False)
        headers_testuser7_correct_project.update(platform_auth_headers["testuser-7"])
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{org1_project_b_shared_service_id}", headers=headers_testuser7_correct_project)
        assert status == 403, f"testuser-7 不应该能够访问组织1-项目B的共享推理服务（不是项目成员），状态码: {status}, 响应: {res_body}"
        print(f"✅ testuser-7 无法访问组织1-项目B的共享推理服务（不是项目成员），正确返回403")

        # 测试4: testuser-7 可以访问自己项目（组织2-项目A）的共享推理服务
        # 组织2-项目A的共享推理服务ID
        org2_project_a_shared_service_id = "cccccccc-cccc-cccc-cccc-ccccccccccc3"
        headers_testuser7_own_project = get_request_header(project=org2_project_a_id, organization=org2_project_a_org, in_management_mode=False)
        headers_testuser7_own_project.update(platform_auth_headers["testuser-7"])
        status, _, res_body = client.get(f"/api/v2/inferenceservices/{org2_project_a_shared_service_id}", headers=headers_testuser7_own_project)
        assert status == 200, f"testuser-7 应该能够访问组织2-项目A的共享推理服务，状态码: {status}, 响应: {res_body}"
        print(f"✅ testuser-7 可以访问组织2-项目A的共享推理服务")

        print("\n✅ 推理服务访问控制测试全部通过！")


# 不添加装饰器: 本函数不作为单独用例执行，仅用于其他case调用
def _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template):
    # 1. 创建一个在线推理任务
    status, _, res_body = client.post("/api/v2/onlineinference", body=serving_test_task_template("serving_task", queue_id=queue_id), headers=headers)
    assert status == 200
    serving_id = res_body.id

    # 手动修改数据库，将任务状态设置为已部署（4）并添加运行时实例
    db = ctx.pgsql_database("PlatformPgsqlDB")

    # 创建运行时实例记录
    instance_id = str(uuid.uuid4())
        # 更新任务状态为已部署
    db.execute(f"UPDATE infer_serving SET state = 4, job_id = '{instance_id}' WHERE id = '{serving_id}'", False)
    runtime_info = '{"model_name": "test-model", "served_model_name": "test-served-model", "engine_version": "v1.0"}'
    db.execute(f"""
        INSERT INTO infer_serving_instances (
            id, infer_serving_id, name, actual_replicas, actual_prefill_replicas, actual_decoder_replicas,
            instance_state, health_status, state_reason, runtime_info, endpoint_url,
            started_at, last_health_check, created_at, updated_at
        ) VALUES (
            '{instance_id}', '{serving_id}', 'test-instance', 1, 1, 0,
            'Running', 1, 'healthy', '{runtime_info}', 'http://test-endpoint:8080',
            NOW(), NOW(), NOW(), NOW()
        )
    """, False)

    return serving_id
