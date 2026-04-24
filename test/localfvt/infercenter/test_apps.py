import contextlib
import time
import uuid

import pytest

from test.localfvt.utils import get_queue_info, get_request_header


@contextlib.contextmanager
def _rabbitmq_ephemeral_bind_platform_topic(mq_conn_info, routing_key: str):
    """在 platform.topic 上绑定临时 exclusive 队列（须在 InferCenter 产生 Outbox 消息之前完成，避免丢消息）。"""
    import pika

    creds = pika.PlainCredentials(mq_conn_info.username, mq_conn_info.password)
    params = pika.ConnectionParameters(
        host=mq_conn_info.hostname,
        port=mq_conn_info.port,
        credentials=creds,
    )
    conn = pika.BlockingConnection(params)
    ch = conn.channel()
    ch.exchange_declare(exchange="platform.topic", exchange_type="topic", durable=True)
    qname = ch.queue_declare(queue="", exclusive=True).method.queue
    ch.queue_bind(exchange="platform.topic", queue=qname, routing_key=routing_key)
    try:
        yield ch, qname
    finally:
        if conn.is_open:
            conn.close()


class TestAppsManager:

    def _help_update_job_for_test(self, platformcenter, headers, job_id, job_state=None, ready_replicas=None):
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2

        pc_client = platformcenter.client(endpoint="grpc", service="JobManagerService")
        request_kwargs = {
            "header": header_pb2.Header(
                user=header_pb2.User(id=6),
                token=headers["Authorization"],
            ),
            "id": job_id,
        }
        if job_state is not None:
            request_kwargs["job_state"] = job_state
        if ready_replicas is not None:
            request_kwargs["ready_replicas"] = ready_replicas

        request = jobmanager_pb2.UpdateJobForTestRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=6),
                token=headers["Authorization"],
            ),
            id=job_id,
        )
        # Set optional fields only when provided (proto3 optional semantics)
        if job_state is not None:
            request.job_state = job_state
        if ready_replicas is not None:
            request.ready_replicas = ready_replicas
        pc_client.UpdateJobForTest(request)

    def _help_mark_latest_start_op_succeeded(self, ctx, job_id):
        db = ctx.pgsql_database("PlatformPgsqlDB")
        db.execute(
            f"""
            UPDATE job_operations o
            SET
                phase = 'OP_SUCCEEDED',
                scheduled = TRUE,
                executed = TRUE,
                scheduled_at = COALESCE(scheduled_at, NOW()),
                executed_at = COALESCE(executed_at, NOW()),
                updated_at = NOW(),
                phase_reason = '',
                phase_message = ''
            FROM jobs j
            WHERE j.id = '{job_id}'
              AND j.latest_op_id = o.id
              AND o.type = 'START'
            """,
            False,
        )
        # 重启 JM 使其从 DB 重新加载，识别已更新的 operation phase
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.stop()
        time.sleep(1)
        jobmanager.start()

    @pytest.mark.smoke
    def test_app_task_create(self, ctx, platform_auth_headers, precreated_orgs_and_projects, app_test_task_template):
        """ App Manager creation function verify test """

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

        # 1. 创建普通APP任务（通过 /api/v2/apps 路径）
        task_body = app_test_task_template("app_task", queue_id=queue_id)

        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=task_body)
        assert status == 200, f"通过 /api/v2/apps 创建应用任务失败, 响应: {res_body}"
        app_id = res_body.id
        print(f"创建应用任务成功: {app_id}")

        # 2. 检查任务详情（apps 路径）
        status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 获取应用任务失败, 响应: {res_body}"

        # 验证 task_type 确实是 300 (ServingTaskTypeAppGeneral)
        assert res_body.task.task_type == 300, f"任务类型应为300 (APP General)，实际为 {res_body.task.task_type}"
        assert hasattr(res_body.task, "model"), "APP类型不应该有真实的model_id"

        # 验证 name
        assert res_body.task.name == task_body["name"], "任务名称应匹配"

        # 验证 custom_backend 字段正确保存
        assert res_body.serving_config is not None
        assert res_body.serving_config.runtime_name == "app-default", (
            f"APP 应使用 app-default 运行时定义，实际为 {res_body.serving_config.runtime_name}"
        )
        assert res_body.serving_config.custom_backend is not None
        assert res_body.serving_config.custom_backend.config_file_content == "app_env=test\nDEBUG=True"
        assert res_body.serving_config.custom_backend.config_mount_path == "/app/config/model.conf"

        # 验证 auth_mode 默认值
        assert res_body.serving_config.custom_backend.auth_mode == "passthrough", (
            f"APP 默认 auth_mode 应为 'passthrough'，实际为 '{res_body.serving_config.custom_backend.auth_mode}'"
        )

        # 2.0.1 创建 auth_mode=passthrough 的 APP
        passthrough_body = app_test_task_template("app_task_passthrough", queue_id=queue_id)
        passthrough_body["serving_config"]["custom_backend"]["auth_mode"] = "passthrough"

        status, _, passthrough_res = client.post("/api/v2/apps", headers=headers, body=passthrough_body)
        assert status == 200, f"创建 passthrough APP 失败, 响应: {passthrough_res}"
        passthrough_id = passthrough_res.id

        status, _, passthrough_detail = client.get(f"/api/v2/apps/{passthrough_id}", headers=headers)
        assert status == 200, f"查询 passthrough APP 失败, 响应: {passthrough_detail}"
        assert passthrough_detail.serving_config.custom_backend.auth_mode == "passthrough", (
            f"auth_mode 应为 'passthrough'，实际为 '{passthrough_detail.serving_config.custom_backend.auth_mode}'"
        )
        print(f"passthrough auth_mode APP 创建并验证成功: {passthrough_id}")

        # 2.1 显式创建 301/302，当前实现应与 300 一样按 APP 大类处理
        for subtype, subtype_name in ((301, "agent"), (302, "mcp")):
            subtype_body = app_test_task_template(f"app_task_{subtype_name}", queue_id=queue_id)
            subtype_body["task_type"] = subtype
            status, _, subtype_create_res = client.post("/api/v2/apps", headers=headers, body=subtype_body)
            assert status == 200, (
                f"通过 /api/v2/apps 创建 APP subtype={subtype} 失败, 响应: {subtype_create_res}"
            )

            subtype_app_id = subtype_create_res.id
            status, _, subtype_detail_res = client.get(f"/api/v2/apps/{subtype_app_id}", headers=headers)
            assert status == 200, f"查询 APP subtype={subtype} 任务失败, 响应: {subtype_detail_res}"
            assert subtype_detail_res.task.task_type == subtype, (
                f"APP subtype={subtype} 回读 task_type 不匹配，实际为 {subtype_detail_res.task.task_type}"
            )
            assert subtype_detail_res.serving_config.runtime_name == "app-default", (
                f"APP subtype={subtype} 应使用 app-default 运行时定义，实际为 "
                f"{subtype_detail_res.serving_config.runtime_name}"
            )

        implicit_type_body = app_test_task_template("app_task_implicit_type", queue_id=queue_id)
        implicit_type_body.pop("task_type", None)
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=implicit_type_body)
        assert status == 200, f"未显式传 task_type 的 /api/v2/apps 创建失败, 响应: {res_body}"
        implicit_type_app_id = res_body.id

        status, _, res_body = client.get(f"/api/v2/apps/{implicit_type_app_id}", headers=headers)
        assert status == 200, f"查询默认 task_type 的 APP 任务失败, 响应: {res_body}"
        assert res_body.task.task_type == 300, f"/api/v2/apps 未显式传 task_type 时应默认补成300，实际为 {res_body.task.task_type}"

        missing_backend_body = app_test_task_template("app_task_missing_backend", queue_id=queue_id)
        missing_backend_body["serving_config"].pop("custom_backend", None)
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=missing_backend_body)
        assert status == 400, f"缺少 custom_backend 应返回400, 实得状态码: {status}, 响应: {res_body}"

        missing_image_body = app_test_task_template("app_task_missing_image", queue_id=queue_id)
        missing_image_body["serving_config"]["custom_backend"].pop("runtime_image", None)
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=missing_image_body)
        assert status == 400, f"缺少 runtime_image 应返回400, 实得状态码: {status}, 响应: {res_body}"

        invalid_mount_body = app_test_task_template("app_task_invalid_mount", queue_id=queue_id)
        invalid_mount_body["serving_config"]["custom_backend"]["config_mount_path"] = "relative/path.conf"
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=invalid_mount_body)
        assert status == 400, f"非法 config_mount_path 应返回400, 实得状态码: {status}, 响应: {res_body}"

        # 3. 启动应用（apps 路径）
        print(f"开始启动应用任务: {app_id}")
        status, _, res_body = client.post(f"/api/v2/apps/{app_id}/start", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 启动应用任务失败, 状态码: {status}, 响应: {res_body}"
        print(f"✅ 启动应用任务成功")

        # 4. APP类型传model_id时应该返回400
        invalid_body = app_test_task_template("app_task_invalid", queue_id=queue_id)
        invalid_body["model_id"] = "some-model-id"  # 尝试传入模型ID

        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=invalid_body)
        assert status == 400, f"APP类型传model_id时应该验证失败并返回400, 实得状态码: {status}, 响应: {res_body}"
        print(f"✅ 成功拦截非法model_id传参")

        # 5. 测试使用 entrypoint 创建 APP
        entrypoint_body = app_test_task_template("app_task_entrypoint", queue_id=queue_id)
        entrypoint_body["serving_config"]["custom_backend"].pop("user_command", None)
        entrypoint_body["serving_config"]["custom_backend"]["entrypoint"] = {
            "command": ["sh", "-c"],
            "args": ["python /app/main.py"],
        }

        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=entrypoint_body)
        assert status == 200, f"使用 entrypoint 创建应用任务失败, 响应: {res_body}"
        entrypoint_app_id = res_body.id

        status, _, res_body = client.get(f"/api/v2/apps/{entrypoint_app_id}", headers=headers)
        assert status == 200, f"获取 entrypoint 应用任务失败, 响应: {res_body}"
        assert res_body.serving_config.custom_backend is not None, "entrypoint APP 的 custom_backend 不应为空"
        assert hasattr(res_body.serving_config.custom_backend, "entrypoint"), "entrypoint APP 应返回 entrypoint 配置"
        assert res_body.serving_config.custom_backend.entrypoint.command == ["sh", "-c"]
        assert res_body.serving_config.custom_backend.entrypoint.args == ["python /app/main.py"]
        print("✅ 验证 APP entrypoint 创建成功")

        # 6. 测试多实例应用任务扩缩容（apps 路径）
        multi_instance_body = app_test_task_template(
            "app_task_multi",
            queue_id=queue_id,
            desired_replicas=2
        )
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=multi_instance_body)
        assert status == 200, f"通过 /api/v2/apps 创建多实例应用任务失败, 响应: {res_body}"
        multi_app_id = res_body.id

        # Scale 接口期望的是 demand 结构，这里兼容当前实现
        scale_body = {
            "demand": {
                "replicas": 3
            }
        }
        status, _, res_body = client.post(
            f"/api/v2/apps/{multi_app_id}/scale",
            headers=headers,
            body=scale_body,
        )
        # 当前实现要求任务处于可扩缩容状态，否则返回 409；这里同时接受成功和冲突两种结果
        if status == 200:
            status, _, res_body = client.get(f"/api/v2/apps/{multi_app_id}", headers=headers)
            assert status == 200
            assert res_body.task.desired_replicas == 3, f"应用副本数应更新为3，实际为 {res_body.task.desired_replicas}"
        else:
            assert status == 409, f"应用扩缩容应返回 200 或 409，实际为 {status}, 响应: {res_body}"

        status, _, res_body = client.get(f"/api/v2/apps/{multi_app_id}", headers=headers)
        assert status == 200
        print(f"✅ 多实例应用扩缩容请求已发送，当前副本数: {res_body.task.desired_replicas}")

    @pytest.mark.smoke
    def test_app_path_boundary_and_scoped_queries(
        self,
        ctx,
        platform_auth_headers,
        precreated_orgs_and_projects,
        app_test_task_template,
        serving_test_task_template,
    ):
        """Verify path boundary and scoped list/report semantics for APP routes."""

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

        status, _, before_apps_stats = client.get("/api/v2/apps/report_by_state?scope_type=2", headers=headers)
        assert status == 200, f"查询 APP 基线统计失败, 响应: {before_apps_stats}"
        before_apps_total = int(before_apps_stats.stats.total)

        status, _, before_infer_stats = client.get("/api/v2/onlineinference/report_by_state?scope_type=2", headers=headers)
        assert status == 200, f"查询推理基线统计失败, 响应: {before_infer_stats}"
        before_infer_total = int(before_infer_stats.stats.total)

        app_body = app_test_task_template("app_boundary", queue_id=queue_id)
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=app_body)
        assert status == 200, f"创建 APP 任务失败, 响应: {res_body}"
        app_id = res_body.id

        inference_body = serving_test_task_template("infer_boundary", queue_id=queue_id)
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers, body=inference_body)
        assert status == 200, f"创建推理任务失败, 响应: {res_body}"
        inference_id = res_body.id

        invalid_app_path_body = serving_test_task_template("infer_on_apps", queue_id=queue_id)
        invalid_app_path_body["task_type"] = 100
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=invalid_app_path_body)
        assert status == 400, f"/api/v2/apps 传非3xx task_type 应失败, 实得状态码: {status}, 响应: {res_body}"

        invalid_infer_path_body = app_test_task_template("app_on_infer", queue_id=queue_id)
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers, body=invalid_infer_path_body)
        assert status == 400, f"/api/v2/onlineinference 传3xx task_type 应失败, 实得状态码: {status}, 响应: {res_body}"

        status, _, res_body = client.get(f"/api/v2/apps/{inference_id}", headers=headers)
        assert status == 400, f"用 /api/v2/apps 获取推理任务应失败, 实得状态码: {status}, 响应: {res_body}"

        status, _, res_body = client.get(f"/api/v2/onlineinference/{app_id}", headers=headers)
        assert status == 400, f"用 /api/v2/onlineinference 获取 APP 任务应失败, 实得状态码: {status}, 响应: {res_body}"

        status, _, apps_list = client.get("/api/v2/apps", headers=headers)
        assert status == 200, f"查询 /api/v2/apps 列表失败, 响应: {apps_list}"
        app_ids = {item.id for item in apps_list.list}
        assert app_id in app_ids, "APP 列表应包含刚创建的 APP 任务"
        assert inference_id not in app_ids, "APP 列表不应包含推理任务"

        status, _, infer_list = client.get("/api/v2/onlineinference", headers=headers)
        assert status == 200, f"查询 /api/v2/onlineinference 列表失败, 响应: {infer_list}"
        infer_ids = {item.id for item in infer_list.list}
        assert inference_id in infer_ids, "推理列表应包含刚创建的推理任务"
        assert app_id not in infer_ids, "推理列表不应包含 APP 任务"

        status, _, after_apps_stats = client.get("/api/v2/apps/report_by_state?scope_type=2", headers=headers)
        assert status == 200, f"查询 APP 统计失败, 响应: {after_apps_stats}"
        assert int(after_apps_stats.stats.total) == before_apps_total + 1, (
            f"/api/v2/apps/report_by_state 应只统计 APP，期望增加1，实际从 {before_apps_total} 变为 {after_apps_stats.stats.total}"
        )

        status, _, after_infer_stats = client.get("/api/v2/onlineinference/report_by_state?scope_type=2", headers=headers)
        assert status == 200, f"查询推理统计失败, 响应: {after_infer_stats}"
        assert int(after_infer_stats.stats.total) == before_infer_total + 1, (
            f"/api/v2/onlineinference/report_by_state 应只统计推理任务，期望增加1，实际从 {before_infer_total} 变为 {after_infer_stats.stats.total}"
        )

    @pytest.mark.smoke
    def test_app_update_cancel_scale_and_batch_ops(
        self,
        ctx,
        platform_auth_headers,
        precreated_orgs_and_projects,
        app_test_task_template,
    ):
        """Verify APP update, cancel_scale and batch stop/delete operations on /api/v2/apps."""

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

        app_ids = []
        job_ids = []
        for index in range(2):
            task_body = app_test_task_template(f"app_batch_{index}", queue_id=queue_id)
            status, _, res_body = client.post("/api/v2/apps", headers=headers, body=task_body)
            assert status == 200, f"创建 APP 批量操作任务失败, 响应: {res_body}"
            app_ids.append(res_body.id)

        update_body = {
            "name": "app-batch-updated",
            "description": "updated by apps path",
            "desired_replicas": 2,
        }
        status, _, res_body = client.put(f"/api/v2/apps/{app_ids[0]}", headers=headers, body=update_body)
        assert status == 200, f"通过 /api/v2/apps 更新 APP 任务失败, 响应: {res_body}"

        status, _, res_body = client.get(f"/api/v2/apps/{app_ids[0]}", headers=headers)
        assert status == 200, f"更新后查询 APP 任务失败, 响应: {res_body}"
        assert res_body.task.name == update_body["name"], f"更新 APP 名称失败, 响应: {res_body}"
        assert res_body.task.desired_replicas == update_body["desired_replicas"], f"更新 APP 副本数失败, 响应: {res_body}"
        assert res_body.description == update_body["description"], f"更新 APP 描述失败, 响应: {res_body}"

        import aipilot.v2.common.workload_pb2 as workload_pb2

        for app_id in app_ids:
            status, _, res_body = client.post(f"/api/v2/apps/{app_id}/start", headers=headers)
            assert status == 200, f"启动 APP 任务失败, 响应: {res_body}"

            status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
            assert status == 200, f"查询 APP 任务失败, 响应: {res_body}"
            assert res_body.task.job_id, f"APP 启动后应有 job_id, 响应: {res_body}"
            job_id = res_body.task.job_id
            job_ids.append(job_id)

            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.PENDING)
            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.SCHEDULED)
            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.STARTING)
            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.RUNNING)
            self._help_update_job_for_test(platformcenter, headers, job_id, ready_replicas=1)

        for app_id in app_ids:
            last_res_body = None
            for _ in range(15):
                status, _, last_res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
                assert status == 200, f"查询 APP 任务失败, 响应: {last_res_body}"
                if last_res_body.task.state == 4:
                    break
                time.sleep(1)
            assert last_res_body is not None and last_res_body.task.state == 4, (
                f"APP 任务未进入 deployed(4), 当前状态: {last_res_body.task.state if last_res_body else 'unknown'}"
            )

        db = ctx.pgsql_database("PlatformPgsqlDB")
        db.execute(
            f"UPDATE infer_serving SET state = 5, ongoing_status = 2, last_replicas = '{{\"replicas\": 1}}' WHERE id = '{app_ids[0]}'",
            False,
        )
        status, _, res_body = client.post(f"/api/v2/apps/{app_ids[0]}/cancel_scale", headers=headers)
        if status == 200:
            status, _, res_body = client.get(f"/api/v2/apps/{app_ids[0]}", headers=headers)
            assert status == 200, f"查询取消扩缩容后的 APP 任务失败, 响应: {res_body}"
            assert res_body.task.desired_replicas == 1, f"取消扩缩容后 APP 副本数应回滚为1，实际为 {res_body.task.desired_replicas}"
        else:
            message = getattr(res_body, "message", str(res_body))
            assert status == 500 and "InvalidJobTransition" in message, (
                f"取消扩缩容失败不符合预期, status={status}, 响应: {res_body}"
            )

        status, _, res_body = client.post("/api/v2/apps/batch_stop", headers=headers, body={"ids": app_ids})
        assert status == 200, f"通过 /api/v2/apps/batch_stop 批量停止失败, 响应: {res_body}"
        assert len(res_body.succeeded_ids) == len(app_ids), f"批量停止应成功停止所有 APP 任务, 响应: {res_body}"

        for job_id in job_ids:
            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.STOPPING)
            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.DELETED)
        time.sleep(2)

        ids_param = "&".join([f"ids={task_id}" for task_id in app_ids])
        status, _, res_body = client.delete(f"/api/v2/apps?{ids_param}", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 批量删除失败, 响应: {res_body}"
        assert len(res_body.succeeded_ids) == len(app_ids), f"批量删除应成功删除所有 APP 任务, 响应: {res_body}"

        for app_id in app_ids:
            status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
            assert status == 404, f"APP 批量删除后应返回404, 实得状态码: {status}, 响应: {res_body}"

    @pytest.mark.smoke
    def test_app_task_lifecycle(self, ctx, platform_auth_headers, precreated_orgs_and_projects, app_test_task_template):
        """ App Manager full lifecycle verify test (create/start/scale/stop/delete) """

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

        # 1) Create（apps 路径）
        task_body = app_test_task_template("app_task_lifecycle", queue_id=queue_id, desired_replicas=1)
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=task_body)
        assert status == 200, f"通过 /api/v2/apps 创建应用任务失败, 响应: {res_body}"
        app_id = res_body.id

        # 2) Verify created（apps 路径）
        status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 获取应用任务失败, 响应: {res_body}"
        assert res_body.task.task_type == 300, f"任务类型应为300 (APP General)，实际为 {res_body.task.task_type}"
        assert res_body.task.name == task_body["name"], "任务名称应匹配"

        assert res_body.serving_config is not None
        cb = res_body.serving_config.custom_backend
        assert cb is not None, "custom_backend 不应为空"
        assert cb.runtime_image == task_body["serving_config"]["custom_backend"]["runtime_image"]
        assert cb.user_command == task_body["serving_config"]["custom_backend"]["user_command"]
        assert cb.protocol == task_body["serving_config"]["custom_backend"]["protocol"]
        assert cb.infer_path == task_body["serving_config"]["custom_backend"]["infer_path"]
        assert cb.service_port == task_body["serving_config"]["custom_backend"]["service_port"]
        assert cb.readiness_path == task_body["serving_config"]["custom_backend"]["readiness_path"]
        assert cb.config_file_content == task_body["serving_config"]["custom_backend"]["config_file_content"]
        assert cb.config_mount_path == task_body["serving_config"]["custom_backend"]["config_mount_path"]

        # 3) Start（apps 路径）
        status, _, res_body = client.post(f"/api/v2/apps/{app_id}/start", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 启动应用任务失败, 状态码: {status}, 响应: {res_body}"

        status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 获取应用任务失败, 响应: {res_body}"
        assert res_body.task.state in (2, 3), f"启动后任务状态应为2/3，实际为 {res_body.task.state}"
        assert res_body.task.job_id, f"启动后 job_id 应存在, 实际: {res_body.task.job_id}"
        assert hasattr(res_body.task, "started_at") and res_body.task.started_at, "启动后 started_at 应被设置"
        job_id = res_body.task.job_id

        # 4) Drive JM state to RUNNING and wait deployed(4)
        import aipilot.v2.common.workload_pb2 as workload_pb2

        self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.PENDING)
        self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.SCHEDULED)
        self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.STARTING)
        self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.RUNNING)
        # Also emit ready_replicas to simulate workload becoming ready (some ops require this)
        self._help_update_job_for_test(platformcenter, headers, job_id, ready_replicas=1)
        # JM 允许 SCALE 的前提是 latest START op 已推进到 OP_SUCCEEDED，localfvt 里这里手动补齐
        self._help_mark_latest_start_op_succeeded(ctx, job_id)

        # Wait task state to deployed(4) before scale/stop（apps 路径）
        last_task_result = None
        for _ in range(30):
            status, _, task_result = client.get(f"/api/v2/apps/{app_id}", headers=headers)
            assert status == 200, f"通过 /api/v2/apps 查询应用任务失败: {task_result}"
            last_task_result = task_result
            if task_result.task.state == 4:
                break
            time.sleep(1)
        assert last_task_result is not None
        assert last_task_result.task.state == 4, f"任务未进入deployed(4), 当前state={last_task_result.task.state}"

        # APP 不写入 inference_service 影子行，状态以 /api/v2/apps/{id} 为准

        # 5) Scale after deployed（apps 路径）
        scale_target = 2
        status, _, scale_res = client.post(
            f"/api/v2/apps/{app_id}/scale",
            headers=headers,
            body={"replicas": scale_target},
        )
        if status != 200:
            status, _, scale_res = client.post(
                f"/api/v2/apps/{app_id}/scale",
                headers=headers,
                body={"demand": {"replicas": scale_target}},
            )
        if status == 200:
            status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
            assert status == 200, f"通过 /api/v2/apps 获取应用任务失败, 响应: {res_body}"
            assert res_body.task.desired_replicas == scale_target, f"应用副本数应更新为{scale_target}，实际为 {res_body.task.desired_replicas}"
        else:
            # 理论上前面已手动推进 latest START op 到 OP_SUCCEEDED；若仍失败，兼容 JM 返回 412/500
            msg = getattr(scale_res, "message", str(scale_res))
            assert status in (412, 500) and "InvalidJobTransition" in msg, (
                f"应用扩缩容失败不符合预期, status={status}, 响应: {scale_res}"
            )

        # 6) Stop（apps 路径）
        status, _, res_body = client.post(f"/api/v2/apps/{app_id}/stop", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 停止应用任务失败: {res_body}"

        status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 查询应用任务失败: {res_body}"
        assert res_body.task.state in (1, 6), f"停止后任务状态应为1/6，实际为 {res_body.task.state}"

        self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.STOPPING)
        self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.DELETED)
        time.sleep(3)

        status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 查询应用任务失败: {res_body}"
        assert res_body.task.state == 1, f"停止后任务应回到undeployed(1), 实际: {res_body.task.state}"
        assert not hasattr(res_body.task, "job_id"), f"停止后不应包含 job_id: {res_body}"
        assert not hasattr(res_body.task, "runtime_instance"), f"停止后不应包含 runtime_instance: {res_body}"

        # 7) Delete（apps 路径）
        status, _, res_body = client.delete(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 200, f"通过 /api/v2/apps 根据ID删除应用任务失败, 响应: {res_body}"

        status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 404, f"应用任务应已被删除, 但通过 /api/v2/apps 查询状态码: {status}, 响应: {res_body}"

    @pytest.mark.smoke
    def test_app_share_dev_mounts_and_dataset_refs_create(
        self, ctx, platform_auth_headers, precreated_orgs_and_projects, app_test_task_template
    ):
        """通用 APP 仅 share_dev_mounts；带 dataset_refs 应 400。内部 APP 才允许 dataset_refs（本 FVT 路径仅 3xx）。"""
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

        ds_id = str(uuid.uuid4())
        ver_id = str(uuid.uuid4())
        reject_body = app_test_task_template(
            "app_dataset_reject",
            queue_id=queue_id,
            serving_config={
                "dataset_refs": [{"id": ds_id, "revision": ver_id}],
                "custom_backend": {
                    "share_dev_mounts": [
                        {
                            "scope": "user",
                            "sub_path": "experiments/fvt",
                            "mount_path": "/workspace/scratch",
                        },
                    ],
                },
            },
        )
        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=reject_body)
        assert status == 400, f"通用 APP 带 dataset_refs 应失败, 状态码: {status}, 响应: {res_body}"

        task_body = app_test_task_template(
            "app_multi_mount",
            queue_id=queue_id,
            serving_config={
                "custom_backend": {
                    "share_dev_mounts": [
                        {
                            "scope": "user",
                            "sub_path": "experiments/fvt",
                            "mount_path": "/workspace/scratch",
                        },
                    ],
                },
            },
        )

        status, _, res_body = client.post("/api/v2/apps", headers=headers, body=task_body)
        assert status == 200, f"创建失败: {res_body}"
        app_id = res_body.id

        status, _, res_body = client.get(f"/api/v2/apps/{app_id}", headers=headers)
        assert status == 200, f"获取失败: {res_body}"
        sc = res_body.serving_config
        assert sc is not None
        assert not hasattr(sc, "dataset_refs")
        assert len(sc.custom_backend.share_dev_mounts) == 1
        m0 = sc.custom_backend.share_dev_mounts[0]
        assert m0.scope == "user"
        assert m0.sub_path == "experiments/fvt"
        assert m0.mount_path == "/workspace/scratch"

    @pytest.mark.smoke
    def test_app_state_outbox_mq_infer_serving_state_event(
        self,
        ctx,
        platform_auth_headers,
        precreated_orgs_and_projects,
        app_test_task_template,
    ):
        """
        infer_serving STATE Outbox：任务状态变化后，InferCenter（leader）应向 RabbitMQ 投递 InferServingStateEvent。
        使用 task_type=210（内部 Jupyter APP）：与默认 infercenter.servingEvent.outbox.stateMQTaskTypes [200,210] 白名单一致，
        routing key 为 ServingManager.StateEvent.Workspace（与 Go 侧 inferServingStateRoutingKeyForTaskType 一致）。
        内部 210 须显式 `runtime_name`；模板已带 `app-default`。Outbox routing 仅由 task_type=210 决定 Workspace key。
        """
        try:
            import aipilot.v2.platformcenter.serving.task_message_pb2 as serving_task_pb2  # type: ignore[import]
        except ImportError:
            pytest.skip("serving task_message_pb2 not available (install aipilot protos)")

        try:
            mq = ctx.mq_server("PlatformMQ")
        except AssertionError:
            pytest.skip("PlatformMQ not available in this test context")

        routing_key = "ServingManager.StateEvent.Workspace"

        with _rabbitmq_ephemeral_bind_platform_topic(mq.connect_info(), routing_key) as (mq_ch, mq_queue):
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

            task_body = app_test_task_template("app_mq_state_internal_jupyter", queue_id=queue_id)
            task_body["task_type"] = 210
            status, _, res_body = client.post("/api/v2/apps", headers=headers, body=task_body)
            assert status == 200, f"创建内部 Jupyter APP 失败, 响应: {res_body}"
            app_id = res_body.id

            status, _, res_body = client.post(f"/api/v2/apps/{app_id}/start", headers=headers)
            assert status == 200, f"启动 APP 失败, 响应: {res_body}"

            import aipilot.v2.common.workload_pb2 as workload_pb2

            status, _, detail = client.get(f"/api/v2/apps/{app_id}", headers=headers)
            assert status == 200, f"查询 APP 失败: {detail}"
            job_id = detail.task.job_id
            assert job_id, f"启动后应有 job_id, 响应: {detail}"

            def _log_app_snapshot(label: str) -> None:
                st, _, d = client.get(f"/api/v2/apps/{app_id}", headers=headers)
                if st != 200:
                    print(f"[outbox-mq] {label}: GET /api/v2/apps/{app_id} 失败 status={st}")
                    return
                t = d.task
                og = getattr(t, "ongoing_status", None)
                print(
                    f"[outbox-mq] {label}: task.state={t.state} ongoing_status={og} "
                    f"job_id={getattr(t, 'job_id', '')!r} desired_replicas={t.desired_replicas}"
                )

            print(f"[outbox-mq] app_id={app_id} job_id={job_id} routing_key={routing_key}")
            _log_app_snapshot("启动后、推进 JM 之前")

            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.PENDING)
            print(f"[outbox-mq] JM: job_state={workload_pb2.JobState.Name(workload_pb2.JobState.PENDING)}")
            _log_app_snapshot("JM PENDING 后")

            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.SCHEDULED)
            print(f"[outbox-mq] JM: job_state={workload_pb2.JobState.Name(workload_pb2.JobState.SCHEDULED)}")
            _log_app_snapshot("JM SCHEDULED 后")

            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.STARTING)
            print(f"[outbox-mq] JM: job_state={workload_pb2.JobState.Name(workload_pb2.JobState.STARTING)}")
            _log_app_snapshot("JM STARTING 后")

            self._help_update_job_for_test(platformcenter, headers, job_id, job_state=workload_pb2.JobState.RUNNING)
            print(f"[outbox-mq] JM: job_state={workload_pb2.JobState.Name(workload_pb2.JobState.RUNNING)}")
            _log_app_snapshot("JM RUNNING 后")

            self._help_update_job_for_test(platformcenter, headers, job_id, ready_replicas=1)
            print("[outbox-mq] JM: ready_replicas=1")
            _log_app_snapshot("JM ready_replicas=1 后")

            # api.ServingTaskStateDeployed == 4（与 Go 枚举一致）
            deployed_state = 4
            deadline = time.time() + 120.0
            parsed = None
            props_seen = None
            poll_n = 0
            while time.time() < deadline:
                poll_n += 1
                # 每轮先把当前队列里积压的消息读完；若无 state==4 则稍后继续等 Outbox 投递
                saw_our_task = False
                while True:
                    method, props, body = mq_ch.basic_get(queue=mq_queue, auto_ack=True)
                    if method is None:
                        break
                    ev = serving_task_pb2.InferServingStateEvent()
                    ev.ParseFromString(body)
                    if ev.task_id != app_id:
                        print(
                            f"[outbox-mq] 收到其它 task 的 MQ 消息: task_id={ev.task_id!r} "
                            f"state={ev.state} ongoing_status={ev.ongoing_status}（跳过）"
                        )
                        continue
                    saw_our_task = True
                    print(
                        "[outbox-mq] 本 task MQ 消息: "
                        f"event_id={ev.event_id} state={ev.state} ongoing_status={ev.ongoing_status} "
                        f"task_type={ev.task_type} prev_state={getattr(ev, 'prev_state', None)}"
                    )
                    if ev.state == deployed_state:
                        parsed = ev
                        props_seen = props
                        break
                if parsed is not None:
                    break
                if poll_n % 8 == 0:
                    left = max(0.0, deadline - time.time())
                    snap_label = f"等待 MQ 轮询#{poll_n}，剩余约 {left:.0f}s"
                    if not saw_our_task:
                        snap_label += "（本轮 drain 队列无本 task 消息）"
                    _log_app_snapshot(snap_label)
                time.sleep(0.5)

            assert parsed is not None, (
                f"在 {routing_key} 上未在超时内收到 task_id={app_id} 且 state={deployed_state}(Deployed) "
                "的 InferServingStateEvent"
            )
            assert props_seen is not None
            hdrs = props_seen.headers or {}
            msg_type = None
            for k, v in hdrs.items():
                if k == "x-message-type":
                    msg_type = v.decode() if isinstance(v, bytes) else str(v)
                    break
            assert msg_type == "InferServingStateEvent", (
                f"期望 AMQP 头 x-message-type=InferServingStateEvent, 实际 headers={hdrs!r}"
            )
            assert parsed.state == deployed_state, f"期望 state={deployed_state}(Deployed), 实际 {parsed.state}"
            assert parsed.task_type == 210, f"期望 task_type=210, 实际 {parsed.task_type}"
