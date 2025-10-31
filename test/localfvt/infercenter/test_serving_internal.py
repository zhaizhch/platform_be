import uuid

import pytest

from test.localfvt.utils import get_queue_info, get_request_header, pretty_print_json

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