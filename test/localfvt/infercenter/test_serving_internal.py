import uuid

import pytest
from test.localfvt.infercenter.test_service import _help_creating_task_with_instance

from test.localfvt.utils import get_queue_info, get_request_header, pretty_print_json
from google.protobuf.json_format import MessageToDict

class TestServingInternalManager:

    @pytest.mark.regression
    def test_infer_service_cleanup(self, ctx, platform_auth_headers, precreated_orgs_and_projects):
        """ Inference Service Cleanup function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="grpc", service="InferService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.pm_delete_pb2 as pm_delete_pb2

        # 后续通过数据库增加一些假数据

        service_token = platform_auth_headers["admin"]['Authorization']

        # 项目删除用户成员
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=2,
            scope_id=precreated_orgs_and_projects["org1"]["projects"]["projectA"]["id"],
            is_remove_member=True,
            user_id=6
        )

        response = client.DeleteScopedInferenceService(request)
        assert type(response).__name__ == 'SuccessResponse', str(response)

        # 组织删除用户成员
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=3,
            scope_id=precreated_orgs_and_projects["org1"]["id"],
            is_remove_member=True,
            user_id=6
        )

        response = client.DeleteScopedInferenceService(request)
        assert type(response).__name__ == 'SuccessResponse', str(response)

        # 删除项目
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=2,
            scope_id=precreated_orgs_and_projects["org1"]["projects"]["projectA"]["id"],
        )

        response = client.DeleteScopedInferenceService(request)
        assert type(response).__name__ == 'SuccessResponse', str(response)

        # 删除组织
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=3,
            scope_id=precreated_orgs_and_projects["org1"]["id"],
        )

        response = client.DeleteScopedInferenceService(request)
        assert type(response).__name__ == 'SuccessResponse', str(response)

        # 平台删除用户
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=1,
            is_remove_member=True,
            scope_id=str(uuid.uuid4()), #随便给个ID、因为删用户是平台级，没有scope_id
            user_id=6
        )

        response = client.DeleteScopedInferenceService(request)
        assert type(response).__name__ == 'SuccessResponse', str(response)

        # 负向case
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token=service_token,
            ),
            scope_type=4,
            scope_id=precreated_orgs_and_projects["org1"]["id"],
        )

        try:
            response = client.DeleteScopedInferenceService(request)
            # 如果没有抛出异常，说明测试失败
            assert False, f"Expected an exception but got response: {response}"
        except Exception as e:
            # 验证异常类型和错误信息
            assert "RPCException" in str(type(e).__name__) or "InvalidArguments" in str(e), f"Expected RPCException with InvalidArguments, but got: {type(e).__name__}: {e}"
            print(f"负向测试通过，正确捕获到异常: {type(e).__name__}: {e}")

    @pytest.mark.regression
    def test_serving_task_recover(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Serving Task Recover function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        # 创建3个在线推理任务, 模拟恢复过程中3种不同场景

        # 模拟一个推理任务存在， 但JM也存在，并且job id一致
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
                                          body=serving_test_task_template("serving_task", queue_id=queue_id))
        assert status == 200, f"创建单机在线推理任务失败, 响应: {res_body}"
        task_id1 = res_body.id
        status, _, result = client.post(f"/api/v2/onlineinference/{task_id1}/start", headers=headers)
        assert status == 200, f"启动在线推理任务失败: {result}"

        # 模拟一个推理任务存在， 但JM中不存在
        status, _, res_body = client.post("/api/v2/onlineinference", body=serving_test_task_template("serving_task", queue_id=queue_id), headers=headers)
        assert status == 200
        task_id2 = res_body.id

        # 手动修改数据库，将任务状态设置为已部署（4）并添加运行时实例
        db = ctx.pgsql_database("PlatformPgsqlDB")

        # 创建运行时实例记录
        instance_id = str(uuid.uuid4())
            # 更新任务状态为已部署
        db.execute(f"UPDATE infer_serving SET state = 4, job_id = '{instance_id}' WHERE id = '{task_id2}'", False)
        runtime_info = '{"model_name": "test-model", "served_model_name": "test-served-model", "engine_version": "v1.0"}'
        db.execute(f"""
            INSERT INTO infer_serving_instances (
                id, infer_serving_id, name, actual_replicas, actual_prefill_replicas, actual_decoder_replicas,
                instance_state, health_status, state_reason, runtime_info, endpoint_url,
                started_at, last_health_check, created_at, updated_at
            ) VALUES (
                '{instance_id}', '{task_id2}', 'test-instance', 1, 1, 0,
                'Running', 1, 'healthy', '{runtime_info}', 'http://test-endpoint:8080',
                NOW(), NOW(), NOW(), NOW()
            )
        """, False)

        # 模拟一个推理任务中job id不存在， 但JM中存在
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
                                          body=serving_test_task_template("serving_task", queue_id=queue_id))
        assert status == 200, f"创建单机在线推理任务失败, 响应: {res_body}"
        task_id3 = res_body.id
        status, _, result = client.post(f"/api/v2/onlineinference/{task_id3}/start", headers=headers)
        assert status == 200, f"启动在线推理任务失败: {result}"

        db.execute(f"UPDATE infer_serving SET job_id = NULL WHERE id = '{task_id3}'", False)

        # 重启在线推理进程， 测试failover
        infercenter.stop()
        infercenter.start()

        # 重新建立client连接
        client = infercenter.client(endpoint="restful")

        status, _, result = client.get(f"/api/v2/onlineinference/{task_id1}", headers=headers)
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 3 and result.task.ongoing_status == 2, f"恢复在线推理任务1失败: {result}"
        assert result.task.job_id, f"启动在线推理任务失败: {result}"

        status, _, result = client.get(f"/api/v2/onlineinference/{task_id2}", headers=headers)
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 1, f"恢复在线推理任务2失败: {result}"
        assert not hasattr(result.task, 'job_id'), f"恢复在线推理任务2失败: {result}"
        assert not hasattr(result.task, 'runtime_instance'), f"恢复在线推理任务2失败: {result}"

        status, _, result = client.get(f"/api/v2/onlineinference/{task_id3}", headers=headers)
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 3 and result.task.ongoing_status == 2, f"恢复在线推理任务3失败: {result}"
        assert result.task.job_id, f"恢复在线推理任务3失败: {result}"

    @pytest.mark.smoke
    def test_listinferenceservicebyopenai_basic(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ activeinferenceservices api test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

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
            "name": "test-publish-service-project",
            "description": "项目级共享（组织1-项目B）",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"

        # 测试发布服务（组织范围）
        publish_data = {
            "name": "test-publish-service-org",
            "description": "组织级共享（组织1）",
            "scope_type": 3,  # ORGANIZATION scope
            "scope_id": organization
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"

        # 测试发布服务（平台范围）
        publish_data = {
            "name": "test-publish-service-platform",
            "description": "平台级共享",
            "scope_type": 4,  # PLATFORM scope
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.platformcenter.serving.service_message_pb2 as serving_pb2
        rpc_client = infercenter.client(endpoint="grpc", service="InferService")

        # 普通用户查看项目下私有
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    organization_id=headers['Organization-ID'],
                    project_id=headers['Project-ID'],
                ),
            ),
            owner_type=[1],
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 0, f"管理员查询推理服务列表失败: {response}"

        # 普通用户查看项目下可见(包含testdata里的项目B共享)
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    organization_id=headers['Organization-ID'],
                    project_id=headers['Project-ID'],
                ),
            ),
            details_mode=True,
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 1, f"管理员查询推理服务列表失败: {response}"
        assert response.data[0].inference_service_id == serving_id, f"普通用户查询推理服务列表id错误, 应该是{serving_id}: {response}"
        print(pretty_print_json(MessageToDict(response)))

        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    organization_id=headers['Organization-ID'],
                    project_id=headers['Project-ID'],
                ),
            ),
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 1, f"管理员查询推理服务列表失败: {response}"
        print(pretty_print_json(MessageToDict(response)))

        status, _, res_body = client.get(f"/api/v2/inferenceservices/byopenai?details_mode=true", headers=headers)
        assert status == 200, f"查询推理服务列表失败, 响应: {pretty_print_json(res_body)}"
        assert len(res_body.data) == 1, f"应该看到1个推理服务，实际: {pretty_print_json(res_body)}"
        print(f"✅ 查询平台可见推理服务列表测试通过，用户testuser-4可见的所有服务:{pretty_print_json(res_body)}")

        status, _, res_body = client.get(f"/api/v2/inferenceservices/byopenai?details_mode=false", headers=headers)
        assert status == 200, f"查询推理服务列表失败, 响应: {pretty_print_json(res_body)}"
        assert len(res_body.data) == 1, f"应该看到1个推理服务，实际: {pretty_print_json(res_body)}"
        print(f"✅ 查询平台可见推理服务列表测试通过，用户testuser-4可见的所有服务:{pretty_print_json(res_body)}")

        # 简略模式去重，普通用户查看项目/组织/平台
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    organization_id=headers['Organization-ID'],
                    project_id=headers['Project-ID'],
                ),
            ),
            owner_type=[2,3,4],
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 1, f"查询推理服务列表失败: {response}"

        # 简略模式去重，按组织查看，
        org_headers = get_request_header(organization=organization)
        org_headers.update(platform_auth_headers["testuser-4"])
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    organization_id=org_headers['Organization-ID'],
                ),
            ),
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 1, f"查询推理服务列表失败: {response}"

        # 详情模式不去重，返回全部数据，按组织查看
        org_headers = get_request_header(organization=organization)
        org_headers.update(platform_auth_headers["testuser-4"])
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    organization_id=org_headers['Organization-ID'],
                ),
            ),
            details_mode=True,
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 2, f"查询推理服务列表失败: {response}"

        # 按照平台查看
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-5"]['Authorization'],
                user=header_pb2.User(id=7),
            ),
            details_mode=True,
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 3, f"查询推理服务列表失败: {request}\n{response}"
        assert response.data[0].model != None, f"查询推理服务列表失败: {request}\n{response}"
        assert response.data[1].model != None, f"查询推理服务列表失败: {request}\n{response}"
        assert response.data[2].model != None, f"查询推理服务列表失败: {request}\n{response}"

        # 按照平台查看LLM
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-5"]['Authorization'],
                user=header_pb2.User(id=7),
            ),
            details_mode=True,
            model_type=[1],
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 3, f"查询推理服务列表失败: {request}\n{response}"

        # 按照平台查看EMBEDDING
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-5"]['Authorization'],
                user=header_pb2.User(id=7),
            ),
            details_mode=True,
            model_type=[2],
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 0, f"查询推理服务列表失败: {request}\n{response}"

        # --- 协议过滤专项测试 ---
        print("\n--- 开始协议过滤专项测试 ---")
        
        # 1. 创建另外一个在线推理任务，并手动注入为 custom 协议
        custom_serving_id = _help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)
        custom_publish_data = {
            "name": "custom-protocol-service",
            "description": "自定义协议服务（应被过滤）",
            "scope_type": 4,  # PLATFORM scope
        }
        status, _, res_body = client.post(f"/api/v2/onlineinference/{custom_serving_id}/publish", body=custom_publish_data, headers=headers)
        assert status == 200

        # 手动更新该实例的 runtime_info，添加 protocol: custom
        db = ctx.pgsql_database("PlatformPgsqlDB")
        custom_runtime_info = '{"protocol": "custom", "model_name": "custom-model"}'
        db.execute(f"UPDATE infer_serving_instances SET runtime_info = '{custom_runtime_info}' WHERE infer_serving_id = '{custom_serving_id}'", False)

        # 2. 验证 ListInferenceServiceByOpenai 不会返回该服务
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-5"]['Authorization'],
                user=header_pb2.User(id=7),
            ),
            details_mode=True,
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        # 之前是有3个平台级服务，现在多了一个 custom 的，如果不生效则是4个，生效则还是3个
        # 注意：serving_id 创建的服务也是平台级的
        assert len(response.data) == 3, f"协议过滤失败，不应返回 custom 协议的服务: {response}"
        for svc in response.data:
            assert svc.name != "custom-protocol-service", "不应包含 custom 协议的服务"

        # 3. 验证老版本兼容性：手动清除一个服务的 protocol 字段
        # 将 serving_id 对应的实例 runtime_info 清空 protocol
        legacy_runtime_info = '{"model_name": "legacy-model"}'
        db.execute(f"UPDATE infer_serving_instances SET runtime_info = '{legacy_runtime_info}' WHERE infer_serving_id = '{serving_id}'", False)
        
        response = rpc_client.ListInferenceServiceByOpenai(request)
        # 缺少 protocol 字段应默认视为 openai，所以仍应返回 serving_id 对应的服务
        found_legacy = False
        for svc in response.data:
            if svc.inference_service_id == serving_id:
                found_legacy = True
                break
        assert found_legacy, "缺少 protocol 字段的服务应默认为 openai 并返回"
        
        print("✅ 协议过滤专项测试（包含老版本兼容性）通过！")

    @pytest.mark.smoke
    def test_listinferenceservicebyopenai_management(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ activeinferenceservices api test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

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
            "name": "test-publish-service-project",
            "description": "项目级共享（组织1-项目B）",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project
        }

        headers["In-Management-Mode"] = False
        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"

        # 测试发布服务（组织范围）
        publish_data = {
            "name": "test-publish-service-org",
            "description": "组织级共享（组织1）",
            "scope_type": 3,  # ORGANIZATION scope
            "scope_id": organization
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"

        # 测试发布服务（平台范围）
        publish_data = {
            "name": "test-publish-service-platform",
            "description": "平台级共享",
            "scope_type": 4,  # PLATFORM scope
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"

        # 切换到管理员身份
        headers["In-Management-Mode"] = True
        headers.update(platform_auth_headers["testuser-5"])

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.platformcenter.serving.service_message_pb2 as serving_pb2
        rpc_client = infercenter.client(endpoint="grpc", service="InferService")

        service_token = platform_auth_headers["testuser-5"]['Authorization']
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=service_token,
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    organization_id=headers['Organization-ID'],
                    project_id=headers['Project-ID'],
                    in_management_mode=True,
                ),
            ),
            owner_type=[1],
        )

        # 管理员查看项目下用户私有推理服务
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 0, f"管理员查询推理服务列表失败: {response}"

        # 管理员查看项目下可见(包含testdata里的项目B共享)
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=service_token,
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    organization_id=headers['Organization-ID'],
                    project_id=headers['Project-ID'],
                    in_management_mode=True,
                ),
            ),
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 1, f"管理员查询推理服务列表失败: {request}\n{response}"
        assert response.data[0].health_status == 1, f"管理员查询推理服务列表失败: {request}\n{response}"

        # 按组织查看
        org_headers = get_request_header(organization=organization)
        org_headers.update(platform_auth_headers["testuser-5"])
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-5"]['Authorization'],
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    organization_id=org_headers['Organization-ID'],
                    in_management_mode=True,
                ),
            ),
            details_mode=True,
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 1, f"管理员查询推理服务列表失败: {request}\n{response}"
        assert response.data[0].model != None, f"管理员查询推理服务列表失败: {request}\n{response}"

        # 按照平台查看
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-5"]['Authorization'],
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    in_management_mode=True,
                ),
            ),
            details_mode=True,
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 1, f"管理员查询推理服务列表失败: {request}\n{response}"
        assert response.data[0].model != None, f"管理员查询推理服务列表失败: {request}\n{response}"

        # 按照平台查看LLM
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-5"]['Authorization'],
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    in_management_mode=True,
                ),
            ),
            details_mode=True,
            model_type=[1],
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 1, f"管理员查询推理服务列表失败: {request}\n{response}"
        assert response.data[0].model != None, f"管理员查询推理服务列表失败: {request}\n{response}"

        # 按照平台查看EMBEDDING
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-5"]['Authorization'],
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    in_management_mode=True,
                ),
            ),
            details_mode=True,
            model_type=[2],
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 0, f"管理员查询推理服务列表失败: {request}\n{response}"

        # 管理员按照平台查看
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["admin"]['Authorization'],
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    in_management_mode=True,
                ),
            ),
            details_mode=True,
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 3, f"管理员查询推理服务列表失败: {request}\n{response}"
        assert response.data[0].model != None, f"管理员查询推理服务列表失败: {request}\n{response}"

        # 管理员按照平台查看LLM
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["admin"]['Authorization'],
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    in_management_mode=True,
                ),
            ),
            details_mode=True,
            model_type=[1],
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 3, f"管理员查询推理服务列表失败: {request}\n{response}"
        assert response.data[0].model != None, f"管理员查询推理服务列表失败: {request}\n{response}"

        # 管理员按照平台查看EMBEDDING
        request = serving_pb2.ListInferenceServiceByOpenaiRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["admin"]['Authorization'],
                user=header_pb2.User(id=7),
                context=header_pb2.Context(
                    in_management_mode=True,
                ),
            ),
            details_mode=True,
            model_type=[2],
        )
        response = rpc_client.ListInferenceServiceByOpenai(request)
        assert type(response).__name__ == 'ListInferenceServiceByOpenaiResponse', str(response)
        assert len(response.data) == 0, f"管理员查询推理服务列表失败: {request}\n{response}"

    @pytest.mark.smoke
    def test_infer_service_permission_verify(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Inference Service Permission verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()


        client = infercenter.client(endpoint="restful")
        rpc_client = infercenter.client(endpoint="grpc", service="InferService")

        organization, project, queue_id = get_queue_info("queue121", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        # 创建一个在线推理任务
        serving_id = _help_creating_pd_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)

        # 测试发布服务（项目范围）
        publish_data = {
            "name": "test-publish-service-project",
            "description": "项目级共享（组织1-项目B）",
            "scope_type": 2,  # PROJECT scope
            "scope_id": project
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"
        print(pretty_print_json(res_body))

        status, _, res_body = client.get(f"/api/v2/inferenceservices/{res_body.id}", headers=headers)
        assert status == 200, f"查询更新后的服务失败, 响应: {res_body}"
        print(pretty_print_json(res_body))
        print(pretty_print_json(res_body.service.model.served_name))

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.platformcenter.serving.service_message_pb2 as serving_pb2
        served_name = res_body.service.model.served_name
        # 项目验证模型服务的访问权限
        request = serving_pb2.AuthorizeInferenceServiceRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    project_id=headers['Project-ID'],
                    organization_id=headers['Organization-ID'],
                ),
            ),
            model_id = served_name
        )
        response = rpc_client.AuthorizeInferenceService(request)
        assert type(response).__name__ == 'AuthorizeInferenceServiceResponse', str(response)
        assert response.success == True, f"管理员查询推理服务列表失败: ({response})"
        assert len(response.default_headers) == 2, f"管理员查询推理服务列表失败: ({response})"
        userid = ''
        routing = ''
        for header in response.default_headers:
            if header.key == 'user':
                userid = header.value
            if header.key == 'routing-strategy':
                routing = header.value
        assert userid == '6', f"管理员查询推理服务列表失败: ({response})"
        assert routing == 'pd', f"管理员查询推理服务列表失败: ({response})"

        # 组织验证模型服务的访问权限
        request = serving_pb2.AuthorizeInferenceServiceRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    organization_id=headers['Organization-ID'],
                ),
            ),
            model_id = served_name
        )
        response = rpc_client.AuthorizeInferenceService(request)
        assert type(response).__name__ == 'AuthorizeInferenceServiceResponse', str(response)
        assert response.success == True, f"管理员查询推理服务列表失败: ({response})"
        assert len(response.default_headers) == 2, f"管理员查询推理服务列表失败: ({response})"
        userid = ''
        routing = ''
        for header in response.default_headers:
            if header.key == 'user':
                userid = header.value
            if header.key == 'routing-strategy':
                routing = header.value
        assert userid == '6', f"管理员查询推理服务列表失败: ({response})"
        assert routing == 'pd', f"管理员查询推理服务列表失败: ({response})"

        # 平台验证模型服务的访问权限
        request = serving_pb2.AuthorizeInferenceServiceRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
            ),
            model_id = served_name
        )
        response = rpc_client.AuthorizeInferenceService(request)
        assert type(response).__name__ == 'AuthorizeInferenceServiceResponse', str(response)
        assert response.success == True, f"管理员查询推理服务列表失败: ({response})"
        assert len(response.default_headers) == 2, f"管理员查询推理服务列表失败: ({response})"
        userid = ''
        routing = ''
        for header in response.default_headers:
            if header.key == 'user':
                userid = header.value
            if header.key == 'routing-strategy':
                routing = header.value
        assert userid == '6', f"管理员查询推理服务列表失败: ({response})"
        assert routing == 'pd', f"管理员查询推理服务列表失败: ({response})"

        print(response)
        # 普通用户验证不存在的模型服务的访问权限
        request = serving_pb2.AuthorizeInferenceServiceRequest(
            header=header_pb2.Header(
                token=platform_auth_headers["testuser-4"]['Authorization'],
                user=header_pb2.User(id=6),
                context=header_pb2.Context(
                    project_id=headers['Project-ID'],
                    organization_id=headers['Organization-ID'],
                ),
            ),
            model_id = "13105-183-4005"
        )
        response = rpc_client.AuthorizeInferenceService(request)
        assert type(response).__name__ == 'AuthorizeInferenceServiceResponse', str(response)
        assert response.success == False, f"管理员查询推理服务列表失败: ({response})"

        # 管理员模式
        try:
            request = serving_pb2.AuthorizeInferenceServiceRequest(
                header=header_pb2.Header(
                    token=platform_auth_headers["testuser-4"]['Authorization'],
                    user=header_pb2.User(id=6),
                    context=header_pb2.Context(
                        project_id=headers['Project-ID'],
                        organization_id=headers['Organization-ID'],
                        in_management_mode=True,
                    ),
                ),
                model_id = served_name
            )
            response = rpc_client.AuthorizeInferenceService(request)
            # 如果没有抛出异常，说明测试失败
            assert False, f"Expected an exception but got response: {response}"
        except Exception as e:
            # 验证异常类型和错误信息
            assert "RPCException" in str(type(e).__name__) or "InvalidArguments" in str(e), f"Expected RPCException with InvalidArguments, but got: {type(e).__name__}: {e}"
            print(f"负向测试通过，正确捕获到异常: {type(e).__name__}: {e}")

    @pytest.mark.smoke
    def test_label_studio_200_uses_builtin_labelstudio_runtime_definition(
        self, ctx, platform_auth_headers, precreated_orgs_and_projects, app_test_task_template
    ):
        """ task_type=200(Label Studio) 使用 init/rtm.sql 已预置的 app-rt26.1-labelstudio-amd64；
        镜像从 DB definition 来故可不传 runtime_image；definition 中 launcher 为空，仍须保留 user_command。"""

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        # deploy/platform/init/rtm.sql 已插入
        rt_name = "app-rt26.1-labelstudio-amd64"

        client = infercenter.client(endpoint="restful")
        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        task_body = app_test_task_template("labelstudio_own_rtm", queue_id=queue_id)
        task_body["task_type"] = 200
        task_body["serving_config"]["runtime_name"] = rt_name
        cb = task_body["serving_config"]["custom_backend"]
        cb.pop("runtime_image", None)
        cb.pop("config_file_content", None)
        cb.pop("config_mount_path", None)

        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=task_body)
        assert status == 200, f"创建 200(Label Studio)+预置 {rt_name} 失败, 状态={status}, 响应: {res_body}"
        app_id = res_body.id

        status, _, detail = client.get(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 200, f"查询 Label Studio 任务失败, 响应: {detail}"
        assert detail.task.task_type == 200, f"应 task_type=200, 实际: {detail.task.task_type}"
        assert detail.serving_config.runtime_name == rt_name, (
            f"应回显预置 runtime 名称 {rt_name}，实际: {detail.serving_config.runtime_name}"
        )
        out_img = ""
        if hasattr(detail.serving_config, "custom_backend") and detail.serving_config.custom_backend is not None:
            out_img = getattr(detail.serving_config.custom_backend, "runtime_image", None) or ""
        assert not out_img, f"本 case 不填平台镜像，回读应无 runtime_image，实际: {out_img!r}"

# 不添加装饰器: 本函数不作为单独用例执行，仅用于其他case调用
def _help_creating_pd_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template):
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
        f"UPDATE infer_serving SET state = 4, deploy_mode = 4, job_id = '{instance_id}' WHERE id = '{serving_id}'",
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