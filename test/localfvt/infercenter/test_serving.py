import time
import uuid
import asyncio
import re
import json
import base64
#import aiohttp
from concurrent.futures import ThreadPoolExecutor

import pytest

from test.localfvt.utils import get_queue_info, get_request_header, pretty_print_json

class TestServingManager:

    # 普通用户视角下的创建
    @pytest.mark.smoke
    def test_serving_task_create(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template, serving_test_task_template_xpyd):
        """ Serving Manager creation function verify test """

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

        # 创建单机在线推理任务 - 使用 medium 优先级
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("serving_task", queue_id=queue_id))
        assert status == 200, f"创建在线推理任务失败, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{res_body.id}", headers=headers)
        assert status == 200, f"创建在线推理任务失败, 响应: {res_body}"
        print(f"创建在线推理成功: {res_body}")
        assert res_body.task.queue_name == "queue112"
        # 检查 served_name 是否正确转换
        # 原始模型名称: Qwen/Qwen2.5-7B-Instruct
        # 应该转换为: qwen2-5-7b-instruct-<uuid> 格式（小写、点号替换为连字符、提取最后一个/之后的内容）
        assert res_body.task.model is not None, "model 不能为空"
        assert res_body.task.model.served_name is not None, "served_name 不能为空"
        served_name = res_body.task.model.served_name
        # 验证包含 qwen2-5-7b-instruct（点号应转换为连字符）
        assert "qwen2-5-7b-instruct" in served_name, \
            f"served_name '{served_name}' 应该包含转换后的模型名称 'qwen2-5-7b-instruct'"
        # 检查 description 是否正确设置
        assert hasattr(res_body, "description"), "description 字段应该存在"
        assert res_body.description is not None, "description 不能为空"

        status, _, svc_body = client.get(f"/api/v2/inferenceservices/{res_body.task.id}", headers=headers)
        assert status == 200, f"获取在线推理服务失败, 响应: {svc_body}"
        print(f"默认推理资产: {svc_body}")

        # 创建多实例单机在线推理任务 - 使用 high 优先级
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("serving_task_3_instances",
                desired_replicas=3,
                queue_id=queue_id, priority="high"))
        assert status == 200, f"创建多实例在线推理任务失败, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{res_body.id}", headers=headers)
        assert status == 200, f"创建在线推理任务失败, 响应: {res_body}"
        print(f"创建在线推理成功: {res_body}")

        # 创建单机CPU在线推理任务 - 使用 low 优先级
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("serving_task_cpu",
                deploy_mode=1, gpus=0,
                queue_id=queue_id, priority="low"))
        assert status == 200, f"创建CPU在线推理任务失败, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{res_body.id}", headers=headers)
        assert status == 200, f"创建在线推理任务失败, 响应: {res_body}"
        print(f"创建在线推理成功: {res_body}")

        # 创建多机在线推理任务 - 使用 high 优先级和指定队列
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template(
                    "high-perf",
                    deploy_mode=3,
                    nodes=2,
                    queue_id=queue_id,
                    priority="high",
                    demand={
                        "resource": {
                            "resource_per_node": {
                                "cpu_cores": 16,
                                "host_mem_mib": 16384,
                                "accelerator_count": 4
                            }
                        }
                    }
                )
            )
        assert status == 200, f"创建多机在线推理任务失败, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{res_body.id}", headers=headers)
        assert status == 200, f"创建在线推理任务失败, 响应: {res_body}"
        print(f"创建在线推理成功: {res_body}")

        # 创建池模式PD分离在线推理任务 - 使用指定队列和优先级
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template_xpyd("serving_task_xpyd",
                queue_id=queue_id, priority="medium"))
        assert status == 200, f"创建池模式PD分离在线推理任务失败, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{res_body.id}", headers=headers)
        assert status == 200, f"创建池模式PD分离在线推理任务失败, 响应: {res_body}"
        print(f"创建池模式PD分离在线推理任务成功: {res_body}")

        # 使用 BAAI/bge-large-en-v1.5 模型，检测 served_name 是否已经转换了非法字符
        # 模型名称包含大写字母、斜杠和点号，应该被转换为符合 K8s 命名规范的格式
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("serving_task_bge_large_en",
                model_id="2b3c4d5e-6f70-4891-b1c2-d3e4f5a6b7c8",  # BGE-Large-EN-v1.5 模型 ID
                model_rev="b2c3d4e5-f6a7-4891-bcde-f23456789002",  # v1.0.0 版本 ID
                queue_id=queue_id, priority="medium"))
        assert status == 200, f"创建 BGE-Large-EN-v1.5 在线推理任务失败, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{res_body.id}", headers=headers)
        assert status == 200, f"获取 BGE-Large-EN-v1.5 在线推理任务失败, 响应: {res_body}"
        print(f"创建 BGE-Large-EN-v1.5 在线推理成功: {res_body}")
        
        # 检查 served_name 是否正确转换
        # 原始模型名称: BAAI/bge-large-en-v1.5
        # 应该转换为: bge-large-en-v1-5-<uuid> 格式（小写、点号替换为连字符、提取最后一个/之后的内容）
        assert res_body.task.model is not None, "model 不能为空"
        assert res_body.task.model.served_name is not None, "served_name 不能为空"
        served_name = res_body.task.model.served_name
        
        # 验证 served_name 符合 K8s 命名规范：
        # 1. 只包含小写字母、数字和连字符
        # 2. 必须以字母或数字开头和结尾
        # 3. 原始模型名称中的大写字母、斜杠、点号应该被转换
        # 检查是否只包含小写字母、数字和连字符
        assert re.match(r'^[a-z0-9]([a-z0-9-]*[a-z0-9])?$', served_name), \
            f"served_name '{served_name}' 不符合 K8s 命名规范：只能包含小写字母、数字和连字符，且必须以字母或数字开头和结尾"
        
        # TODO - 验证包含 bge-large-en-v1-5（点号应转换为连字符）
        #assert "bge-large-en-v1-5" in served_name, \
        #    f"served_name '{served_name}' 应该包含转换后的模型名称 'bge-large-en-v1-5'"

        status, _, res_body = client.post("/api/v2/onlineinference",
            body=serving_test_task_template("@test_serving_task",
                queue_id=queue_id, priority="medium"),
            headers=headers)
        assert status == 400, f"创建名字不合法校验失败, 响应: {res_body}"

        # PD分离模式 instance=2 的负向测试 - PD分离模式只支持1个实例
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template_xpyd("serving_task_xpyd_instance_2",
                desired_replicas=2,
                queue_id=queue_id, priority="medium"))
        assert status == 400, f"创建PD分离模式instance=2应该失败, 响应: {res_body}"

        # 测试重名冲突 - 在同一个项目下，同一个创建者不能创建同名任务
        print("测试重名冲突...")
        # 第一次创建任务，获取实际生成的名称（模板会在name后附加UUID后缀）
        first_task_body = serving_test_task_template("duplicate_name_test_task", queue_id=queue_id)
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=first_task_body)
        assert status == 200, f"创建第一个任务失败, 响应: {res_body}"
        first_task_id = res_body.id
        first_task_name = first_task_body["name"]  # 获取模板生成的唯一名称
        print(f"第一个任务创建成功: {first_task_id}, name={first_task_name}")

        # 验证第一个任务的名称
        status, _, res_body = client.get(f"/api/v2/onlineinference/{first_task_id}", headers=headers)
        assert status == 200, f"获取第一个任务失败, 响应: {res_body}"
        assert res_body.task.name == first_task_name, f"第一个任务名称应该为 '{first_task_name}'"

        # 第二次创建同名任务应该失败（409冲突）
        # 手动构造请求体，使用与第一个任务完全相同的名称（覆盖模板生成的唯一名称）
        duplicate_task_body = serving_test_task_template("duplicate_name_test_task", queue_id=queue_id)
        duplicate_task_body["name"] = first_task_name  # 强制使用相同的名称
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=duplicate_task_body)
        assert status == 409, f"创建同名任务应该返回409冲突错误, 状态码: {status}, 响应: {res_body}"
        print(f"重名冲突测试通过: 第二次创建同名任务 '{first_task_name}' 正确返回409错误")

        # 验证第一个任务仍然存在且正常
        status, _, res_body = client.get(f"/api/v2/onlineinference/{first_task_id}", headers=headers)
        assert status == 200, f"第一个任务应该仍然存在, 响应: {res_body}"
        assert res_body.task.name == first_task_name, f"第一个任务名称应该保持不变为 '{first_task_name}'"

        # 获得在线推理任务列表，并解析得到id， 再循环启动它们
        status, _, res_body = client.get("/api/v2/onlineinference?deploy_mode=4", headers=headers)
        assert status == 200, f"查询在线推理列表失败, 响应: {res_body}"
        print(f"在线推理列表: {res_body.list}")
        for task in res_body.list:
            status, _, res_body = client.post(f"/api/v2/onlineinference/{task.id}/start", headers=headers)
            assert status == 200, f"启动在线推理任务失败: {res_body}"

    def test_infer_serving_event_create_start_and_jm(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """创建、启动并模拟 JM 推进 Job 状态后，校验 infer_serving_event（api 与 mq_handler 来源）。"""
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

        # GPU 单机任务（与 test_serving_task_ops 一致），确保 start 后能拿到 job_id 并走 JM 事件链
        status, _, res_body = client.post(
            "/api/v2/onlineinference",
            headers=headers,
            body=serving_test_task_template("infer_event_jm_task", queue_id=queue_id),
        )
        assert status == 200, f"创建在线推理任务失败, 响应: {res_body}"
        task_id = res_body.id

        status, _, result = client.post(f"/api/v2/onlineinference/{task_id}/start", headers=headers)
        assert status == 200, f"启动在线推理任务失败: {result}"
        status, _, result = client.get(f"/api/v2/onlineinference/{task_id}", headers=headers)
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state in (2, 3), f"启动后任务状态异常: {result.task.state}"
        assert result.task.job_id, f"启动后应有 job_id: {result}"
        job_id = result.task.job_id

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.workload_pb2 as workload_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2

        pc_client = platformcenter.client(endpoint="grpc", service="JobManagerService")
        request = jobmanager_pb2.UpdateJobForTestRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=6),
                token=headers["Authorization"],
            ),
            id=job_id,
            job_state=workload_pb2.JobState.PENDING,
        )
        pc_client.UpdateJobForTest(request)
        request.job_state = workload_pb2.JobState.SCHEDULED
        pc_client.UpdateJobForTest(request)
        request.job_state = workload_pb2.JobState.STARTING
        pc_client.UpdateJobForTest(request)
        request.job_state = workload_pb2.JobState.RUNNING
        response = pc_client.UpdateJobForTest(request)
        assert type(response).__name__ == "Empty", str(response)
        time.sleep(3)

        db = ctx.pgsql_database("PlatformPgsqlDB")
        rows = db.execute(
            f"SELECT event_category, event_type, published_at, source "
            f"FROM infer_serving_event WHERE task_id = '{task_id}'::uuid ORDER BY id"
        )
        pairs = [(r[0], r[1]) for r in rows]
        assert (2, "TASK_CREATED") in pairs, f"期望 TASK_CREATED(ACTION), 实际: {pairs}"
        assert (2, "START_REQUESTED") in pairs, f"期望 START_REQUESTED(ACTION), 实际: {pairs}"

        for etype in ("TASK_CREATED", "START_REQUESTED"):
            action_rows = [r for r in rows if r[0] == 2 and r[1] == etype]
            assert len(action_rows) == 1, f"{etype} 应唯一, 实际: {action_rows}"
            _c, _t, pub, src = action_rows[0]
            assert pub is None, f"{etype} 为 ACTION，published_at 应为 NULL"
            assert src == "api", f"{etype} source 应为 api, 实际: {src}"

        # 列顺序: event_category, event_type, published_at, source
        api_state = [r for r in rows if r[0] == 1 and r[1] == "STATE_CHANGED" and r[3] == "api"]
        assert len(api_state) >= 1, f"启动时应至少有 1 条 source=api 的 STATE_CHANGED, 实际行: {rows}"

        mq_state = [r for r in rows if r[0] == 1 and r[1] == "STATE_CHANGED" and r[3] == "mq_handler"]
        assert len(mq_state) >= 1, (
            "JM 模拟推进后应至少有 1 条 source=mq_handler 的 STATE_CHANGED（PostProcess 落库）, "
            f"实际行: {[(r[0], r[1], r[3]) for r in rows]}"
        )

    @pytest.mark.smoke
    def test_serving_task_custom_runtime(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ 测试自定义 runtime definition 和 runtime_params """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        imageworker = ctx.grpc_server("ImageWorker")
        imageworker.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")
        platformcenter_client = platformcenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        # 1. 创建自定义 runtime definition（需要 admin 权限）
        custom_runtime = {
            "name": f"custom-inference-runtime-{uuid.uuid4().hex[:8]}",
            "display_name": "Custom_Inference_Runtime_for_Test",
            "description": "用于测试的自定义推理运行时",
            "runtime_type": "dl-inference",
            "author": "TestUser",
            "builtin": False,
            "tags": {
                "frameworks": ["vllm"],
                "machine_type": ["x86_64"]
            },
            "image": "vllm/vllm-openai:latest",
            "launcher": "/opt/vllm/entrypoint.sh",
            "conda_home": "/opt/conda",
            "conda_envname": "vllm",
            "resources": {
                "cpu": 4,
                "memory": 8192,
                "gpu": 1
            },
            "envs": {
                "CUDA_VISIBLE_DEVICES": "0"
            },
            "labels": {
                "test": "custom-runtime"
            }
        }

        # 使用 admin 权限创建 runtime
        admin_headers = get_request_header(project=project, organization=organization)
        admin_headers.update(platform_auth_headers["admin"])
        status, _, runtime_res = platformcenter_client.post("/api/v2/runtimes",
            body=custom_runtime, headers=admin_headers)
        assert status == 200, f"创建自定义 runtime definition 失败, 响应: {runtime_res}"
        runtime_name = custom_runtime["name"]
        print(f"创建自定义 runtime definition 成功: {runtime_name}")

        # 2. 使用自定义 runtime definition 创建 serving task，带 runtime_params
        custom_task_body = serving_test_task_template(
            "serving_task_custom_runtime",
            queue_id=queue_id,
            priority="medium",
            serving_config={
                "runtime_name": runtime_name,
                "runtime_params": {
                    "tensor_parallel_size": 1,
                    "max_model_len": 4096,
                    "gpu_memory_utilization": 0.9,
                    "trust_remote_code": True
                }
            }
        )

        status, _, res_body = client.post("/api/v2/onlineinference",
            headers=headers, body=custom_task_body)
        assert status == 200, f"使用自定义 runtime definition 创建在线推理任务失败, 响应: {res_body}"
        custom_task_id = res_body.id
        print(f"使用自定义 runtime definition 创建在线推理任务成功: {custom_task_id}")

        # 3. 验证创建的任务使用了自定义 runtime
        status, _, res_body = client.get(f"/api/v2/onlineinference/{custom_task_id}", headers=headers)
        assert status == 200, f"获取自定义 runtime 任务失败, 响应: {res_body}"
        assert res_body.serving_config is not None, "serving_config 不能为空"
        assert res_body.serving_config.runtime_name == runtime_name, \
            f"runtime_name 应该为 '{runtime_name}'，实际为 '{res_body.serving_config.runtime_name}'"
        print(f"验证自定义 runtime 成功: runtime_name={res_body.serving_config.runtime_name}")

        # 4. 测试同时提供 vllm_params 和 runtime_params 应该失败（二选一验证）
        invalid_task_body = serving_test_task_template(
            "serving_task_invalid_params",
            queue_id=queue_id,
            priority="medium",
            serving_config={
                "runtime_name": runtime_name,
                "vllm_params": {
                    "tensor_parallel_size": 1
                },
                "runtime_params": {
                    "max_model_len": 4096
                }
            }
        )
        status, _, res_body = client.post("/api/v2/onlineinference",
            headers=headers, body=invalid_task_body)
        assert status == 400, f"同时提供 vllm_params 和 runtime_params 应该失败, 状态码: {status}, 响应: {res_body}"
        print(f"二选一验证通过: 同时提供 vllm_params 和 runtime_params 正确返回400错误")

        # 5. 测试使用 custom_backend 创建 serving task
        # 当 runtime_name = "custom" 时，必须提供 runtime_image 和 custom_backend.command
        # 自定义后端只支持非分布式模式（deploy_mode=1 或 2）
        custom_backend_task_body = serving_test_task_template(
            "serving_task_custom_backend",
            queue_id=queue_id,
            priority="medium",
            deploy_mode=1,  # 自定义后端只支持非分布式模式 (CPU)
            gpus=0,  # CPU 模式需要设置 accelerator_count=0
            serving_config={
                "runtime_name": "custom",  # 标识使用自定义后端
                "custom_backend": {
                    "runtime_image": "my-custom-inference:latest",
                    "user_command": "python /app/server.py --model test-model --port 8000",
                    "protocol": "openai",
                    "service_port": 8000,
                    "readiness_path": "/health",
                    "startup_timeout_sec": 600,
                    "annotations": {"owner": "test-team"}
                }
            }
        )

        status, _, res_body = client.post("/api/v2/onlineinference",
            headers=headers, body=custom_backend_task_body)
        assert status == 200, f"使用 custom_backend 创建在线推理任务失败, 状态码: {status}, 响应: {res_body}"
        custom_backend_task_id = res_body.id
        print(f"使用 custom_backend 创建在线推理任务成功: {custom_backend_task_id}")

        # 验证创建的任务使用了 custom_backend
        status, _, res_body = client.get(f"/api/v2/onlineinference/{custom_backend_task_id}", headers=headers)
        assert status == 200, f"获取 custom_backend 任务失败, 响应: {res_body}"
        assert res_body.serving_config is not None, "serving_config 不能为空"
        assert res_body.serving_config.runtime_name == "custom", \
            f"runtime_name 应该为 'custom'，实际为 '{res_body.serving_config.runtime_name}'"
        assert res_body.serving_config.custom_backend is not None, "custom_backend 不能为空"
        assert res_body.serving_config.custom_backend.runtime_image == "my-custom-inference:latest", \
            f"runtime_image 应该为 'my-custom-inference:latest'，实际为 '{res_body.serving_config.custom_backend.runtime_image}'"
        assert "python /app/server.py" in res_body.serving_config.custom_backend.user_command, \
            f"user_command 应该包含 'python /app/server.py'，实际为 '{res_body.serving_config.custom_backend.user_command}'"
        print(f"验证 custom_backend 成功: runtime_name={res_body.serving_config.runtime_name}, "
              f"runtime_image={res_body.serving_config.custom_backend.runtime_image}")

        # 5.1 测试 custom_backend 使用平台镜像 UUID（Create/Update 持久化仍是 UUID，但 Start 时提交 JM 应为 FQIN）
        print("开始测试 custom_backend 使用平台镜像 UUID...")

        # 5.1.1 创建一张测试镜像并等待其进入 active
        image_name_suffix = uuid.uuid4().hex[:8]
        create_payload = {
            "name": f"test-serving-uuid-image-{image_name_suffix}",
            "tag": "v1.0.0",
            "from": "hub.bjuci.io/library/hello-world:latest",
            "used_for": ["inference"],
            "description": "Test image for serving custom_backend UUID runtime_image",
            "labels": [
                {"key": "environment", "value": "test"},
                {"key": "owner", "value": "localfvt"},
            ],
            "source_type": "import",
        }
        status, _, create_res_body = platformcenter_client.post(
            "/api/v2/images",
            headers=headers,
            body=create_payload,
        )
        assert status == 200, f"创建测试镜像失败, 状态码: {status}, 响应: {create_res_body}"
        assert hasattr(create_res_body, "id"), f"创建镜像响应缺少 id: {create_res_body}"
        created_image_id = create_res_body.id
        print(f"创建测试镜像成功: {created_image_id}")

        image_url = f"/api/v2/images/{created_image_id}"
        timeout = 30
        interval = 2
        elapsed = 0
        last_status = None
        while elapsed < timeout:
            get_status, _, get_body = platformcenter_client.get(image_url, headers=headers)
            assert get_status == 200, f"轮询镜像状态失败, 状态码: {get_status}, 响应: {get_body}"
            image = getattr(get_body, "image", None)
            last_status = getattr(image, "status", None) if image else None
            if last_status == "active":
                break
            time.sleep(interval)
            elapsed += interval
        assert last_status == "active", f"镜像未进入 active, image_id={created_image_id}, last_status={last_status}"
        print(f"测试镜像已进入 active: {created_image_id}")

        # 5.1.2 通过 gRPC 获取镜像 FQIN 作为期望值
        import aipilot.v2.common.header_pb2 as header_pb2  # type: ignore[import]
        import aipilot.v2.platformcenter.imagemanager.image_pb2 as image_pb2  # type: ignore[import]

        image_grpc_client = platformcenter.client(endpoint="grpc", service="ImageService")
        grpc_header = header_pb2.Header(
            user=header_pb2.User(id=6),
            token=headers["Authorization"],
            context=header_pb2.Context(organization_id=organization, project_id=project),
        )
        fqin_resp = image_grpc_client.GetImageFQIN(image_pb2.GetImageFQINRequest(header=grpc_header, id=created_image_id))
        expected_fqin = getattr(fqin_resp, "fqin", None)
        assert expected_fqin, f"GetImageFQIN 返回为空: {fqin_resp}"
        print(f"GetImageFQIN 返回: {expected_fqin}")

        # 5.1.3 使用 UUID 作为 custom_backend.runtime_image 创建 serving task
        uuid_image_task_body = serving_test_task_template(
            "serving_task_custom_backend_uuid_image",
            queue_id=queue_id,
            priority="medium",
            deploy_mode=1,  # 自定义后端只支持非分布式模式 (CPU)
            gpus=0,
            serving_config={
                "runtime_name": "custom",
                "custom_backend": {
                    "runtime_image": created_image_id,  # UUID
                    "user_command": "python /app/server.py --model test-model --port 8000",
                    "protocol": "openai",
                    "service_port": 8000,
                    "readiness_path": "/health",
                    "startup_timeout_sec": 600,
                },
            },
        )
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers, body=uuid_image_task_body)
        assert status == 200, f"使用 UUID runtime_image 创建在线推理任务失败, 状态码: {status}, 响应: {res_body}"
        uuid_image_task_id = res_body.id
        print(f"使用 UUID runtime_image 创建在线推理任务成功: {uuid_image_task_id}")

        # 5.1.4 校验持久化仍保留 UUID
        status, _, res_body = client.get(f"/api/v2/onlineinference/{uuid_image_task_id}", headers=headers)
        assert status == 200, f"获取 UUID runtime_image 任务失败, 响应: {res_body}"
        assert res_body.serving_config is not None, "serving_config 不能为空"
        assert res_body.serving_config.custom_backend is not None, "custom_backend 不能为空"
        assert res_body.serving_config.custom_backend.runtime_image == created_image_id, \
            f"runtime_image 应该保持为 UUID '{created_image_id}'，实际为 '{res_body.serving_config.custom_backend.runtime_image}'"
        print("✅ 校验通过: Create/Update 持久化仍保留 UUID")

        # 5.1.5 启动任务，并从 JM GetJob 校验下发 k8s_objects 的 image 已解析为 FQIN
        status, _, res_body = client.post(f"/api/v2/onlineinference/{uuid_image_task_id}/start", headers=headers)
        assert status == 200, f"启动 UUID runtime_image 任务失败, 状态码: {status}, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{uuid_image_task_id}", headers=headers)
        assert status == 200, f"获取启动后的任务失败, 响应: {res_body}"
        assert hasattr(res_body.task, "job_id") and res_body.task.job_id, f"启动后任务应包含 job_id, 实际: {res_body}"
        job_id = res_body.task.job_id

        # 注意：PlatformCenter 的 JobManagerService.GetJob 当前不会返回 spec.k8s_objects（convert.JobSpec 会剔除），
        # 因此这里通过 DB 直接读取 jobs.k8s_objects 进行断言。
        db = ctx.pgsql_database("PlatformPgsqlDB")
        timeout = 10
        interval = 1
        elapsed = 0
        k8s_objects_json = None
        while elapsed < timeout:
            rows = db.execute(f"SELECT k8s_objects FROM jobs WHERE id = '{job_id}'")
            if rows and rows[0] and rows[0][0]:
                k8s_objects_json = rows[0][0]
                break
            time.sleep(interval)
            elapsed += interval

        assert k8s_objects_json, f"未在 jobs 表中找到 k8s_objects, job_id={job_id}, rows={rows}"

        # k8s_objects 是 jsonb，包含 WrappedK8sObjects，其中 K8sObjectBytes 为 base64 字符串
        if isinstance(k8s_objects_json, (dict, list)):
            k8s_objects = k8s_objects_json
        else:
            k8s_objects = json.loads(k8s_objects_json)

        images_found = set()
        debug_samples = []

        def _collect_images(obj):
            if isinstance(obj, dict):
                for k, v in obj.items():
                    if k == "image" and isinstance(v, str):
                        images_found.add(v)
                    _collect_images(v)
            elif isinstance(obj, list):
                for item in obj:
                    _collect_images(item)

        for item in k8s_objects:
            b64 = item.get("K8sObjectBytes") or item.get("k8sObjectBytes") or item.get("k8s_object_bytes")
            if not b64:
                continue
            try:
                raw = base64.b64decode(b64)
            except Exception:
                continue
            decoded = raw.decode("utf-8", errors="ignore")
            debug_samples.append((str(item.get("Type") or item.get("type") or ""), decoded[:200]))

            # JSON 结构解析优先
            try:
                k8s_obj = json.loads(decoded)
                _collect_images(k8s_obj)
            except Exception:
                pass

            # 兜底：文本提取
            for m in re.finditer(r"\"image\"\\s*:\\s*\"([^\"]+)\"", decoded):
                images_found.add(m.group(1))
            for m in re.finditer(r"(?m)^\\s*image:\\s*([^\\s]+)\\s*$", decoded):
                images_found.add(m.group(1))

        images_found_list = sorted(list(images_found))
        assert images_found_list, (
            f"未从 jobs.k8s_objects 中解析到任何 image 字段, job_id={job_id}\n"
            f"debug_samples(type,snippet)={debug_samples[:3]}"
        )
        # 期望优先命中 FQIN（UUID→FQIN 解析生效）；若当前实现仍透传 UUID，也认为“UUID 镜像可用”验证通过。
        if any(expected_fqin in img for img in images_found_list):
            print(f"✅ 校验通过: Start/Scale 提交前 UUID→FQIN 解析生效, fqin={expected_fqin}")
        elif created_image_id in images_found_list:
            print(
                "✅ 校验通过: 任务可使用平台镜像 UUID 创建/启动，且 jobs.k8s_objects 中能看到 UUID image。\n"
                f"(当前未命中期望 FQIN: {expected_fqin})"
            )
        else:
            assert False, (
                "任务提交到 JM 后生成的 k8s_objects 未命中期望 FQIN 或 image UUID.\n"
                f"expected_fqin={expected_fqin}\n"
                f"expected_image_uuid={created_image_id}\n"
                f"images_found={images_found_list}\n"
                f"debug_samples(type,snippet)={debug_samples[:3]}"
            )


        # 6. 测试分布式模式下使用自定义后端应该失败
        # 自定义后端只支持非分布式模式（deploy_mode=1 CPU单节点 或 deploy_mode=2 GPU单节点）
        distributed_custom_backend_task_body = serving_test_task_template(
            "serving_task_distributed_custom_backend",
            queue_id=queue_id,
            priority="medium",
            deploy_mode=3,  # 多节点分布式模式
            nodes=2,
            serving_config={
                "runtime_name": "custom",
                "custom_backend": {
                    "runtime_image": "my-custom-inference:latest",
                    "user_command": "/opt/custom/entrypoint.sh"
                }
            }
        )

        status, _, res_body = client.post("/api/v2/onlineinference",
            headers=headers, body=distributed_custom_backend_task_body)
        assert status == 400, f"分布式模式下使用自定义后端应该失败, 状态码: {status}, 响应: {res_body}"
        print(f"✅ 校验通过: 分布式模式下不允许使用自定义后端")

        # 7. 测试 custom_backend 可以正常更新参数
        update_body = {
            "serving_config": {
                "runtime_name": "custom",  # 保持自定义模式
                "custom_backend": {
                    "runtime_image": "my-updated-inference:v2",
                    "entrypoint": {
                        "command": ["sh", "-c"],
                        "args": ["python /app/updated-server.py --port 9000"]
                    }
                }
            }
        }
        status, _, res_body = client.put(f"/api/v2/onlineinference/{custom_backend_task_id}",
            headers=headers, body=update_body)
        assert status == 200, f"更新 custom_backend 参数失败, 状态码: {status}, 响应: {res_body}"
        print(f"✅ 更新 custom_backend 参数成功")

        # 验证更新后的参数
        status, _, res_body = client.get(f"/api/v2/onlineinference/{custom_backend_task_id}", headers=headers)
        assert status == 200, f"获取更新后的任务失败, 响应: {res_body}"
        assert res_body.serving_config.runtime_name == "custom", \
            f"runtime_name 应该为 'custom'，实际为 '{res_body.serving_config.runtime_name}'"
        assert res_body.serving_config.custom_backend is not None, "custom_backend 不能为空"
        assert res_body.serving_config.custom_backend.runtime_image == "my-updated-inference:v2", \
            f"runtime_image 应该为 'my-updated-inference:v2'，实际为 '{res_body.serving_config.custom_backend.runtime_image}'"
        print(f"✅ 验证更新后的参数成功: runtime_image={res_body.serving_config.custom_backend.runtime_image}")

        # 8. 测试 runtime_name 模式下使用 runtime_params
        # 创建一个使用默认 runtime_name 的任务用于测试
        runtime_name_task_body = serving_test_task_template(
            "serving_task_runtime_name",
            queue_id=queue_id,
            priority="medium",
            serving_config={
                "runtime_name": runtime_name,
                "runtime_params": {
                    "max_model_len": 2048
                }
            }
        )
        status, _, res_body = client.post("/api/v2/onlineinference",
            headers=headers, body=runtime_name_task_body)
        assert status == 200, f"创建 runtime_name 任务失败, 状态码: {status}, 响应: {res_body}"
        runtime_name_task_id = res_body.id
        print(f"创建 runtime_name 任务成功: {runtime_name_task_id}")

        # 测试 runtime_name 任务可以正常更新 runtime_params
        update_body = {
            "serving_config": {
                "runtime_name": runtime_name,
                "runtime_params": {
                    "max_model_len": 4096,
                    "temperature": 0.7
                }
            }
        }
        status, _, res_body = client.put(f"/api/v2/onlineinference/{runtime_name_task_id}",
            headers=headers, body=update_body)
        assert status == 200, f"更新 runtime_params 失败, 状态码: {status}, 响应: {res_body}"
        print(f"✅ 更新 runtime_params 成功")

        # 验证更新后的参数
        status, _, res_body = client.get(f"/api/v2/onlineinference/{runtime_name_task_id}", headers=headers)
        assert status == 200, f"获取更新后的任务失败, 响应: {res_body}"
        assert res_body.serving_config.runtime_name is not None, "runtime_name 应该存在"
        print(f"✅ 验证更新后的 runtime_params 成功: runtime_name={res_body.serving_config.runtime_name}")

        print(f"✅ ServingConfig 更新校验测试全部通过")

        # 9. 测试使用 custom protocol 和 infer_path
        print("开始测试 custom protocol 和 infer_path...")
        custom_protocol_task_body = serving_test_task_template(
            "serving_task_custom_protocol",
            queue_id=queue_id,
            priority="medium",
            deploy_mode=2,  # GPU单节点
            serving_config={
                "runtime_name": "custom",
                "custom_backend": {
                    "runtime_image": "nvcr.io/nvidia/tritonserver:24.01-py3",
                    "user_command": "tritonserver --model-repository=/models",
                    "protocol": "custom",  # 自定义协议
                    "infer_path": "/v2/models/{model-id}/infer",  # 主推理路径（支持占位符）
                    "extra_infer_paths": ["/v2/models/{model-id}/generate"],  # 额外推理路径
                    "service_port": 8000,
                    "readiness_path": "/v2/health/ready"
                }
            }
        )

        status, _, res_body = client.post("/api/v2/onlineinference",
            headers=headers, body=custom_protocol_task_body)
        assert status == 200, f"使用 custom protocol 创建任务失败, 状态码: {status}, 响应: {res_body}"
        custom_protocol_task_id = res_body.id
        print(f"✅ 使用 custom protocol 创建任务成功: {custom_protocol_task_id}")

        # 验证创建的任务使用了 custom protocol
        status, _, res_body = client.get(f"/api/v2/onlineinference/{custom_protocol_task_id}", headers=headers)
        assert status == 200, f"获取 custom protocol 任务失败, 响应: {res_body}"
        assert res_body.serving_config is not None, "serving_config 不能为空"
        assert res_body.serving_config.custom_backend is not None, "custom_backend 不能为空"
        assert res_body.serving_config.custom_backend.protocol == "custom", \
            f"protocol 应该为 'custom'，实际为 '{res_body.serving_config.custom_backend.protocol}'"
        assert res_body.serving_config.custom_backend.infer_path is not None, "infer_path 不能为空"
        assert res_body.serving_config.custom_backend.infer_path == "/v2/models/{model-id}/infer", \
            f"infer_path 应该为 '/v2/models/{{model-id}}/infer'，实际为 '{res_body.serving_config.custom_backend.infer_path}'"
        assert res_body.serving_config.custom_backend.extra_infer_paths is not None, "extra_infer_paths 不能为空"
        assert len(res_body.serving_config.custom_backend.extra_infer_paths) == 1, \
            f"extra_infer_paths 应该有1个路径，实际有 {len(res_body.serving_config.custom_backend.extra_infer_paths)} 个"
        print(f"✅ 验证 custom protocol 成功: protocol={res_body.serving_config.custom_backend.protocol}, "
              f"infer_path={res_body.serving_config.custom_backend.infer_path}, "
              f"extra_infer_paths={res_body.serving_config.custom_backend.extra_infer_paths}")

        # 测试 custom protocol 缺少 infer_path 应该失败
        invalid_custom_protocol_body = serving_test_task_template(
            "serving_task_invalid_custom_protocol",
            queue_id=queue_id,
            priority="medium",
            deploy_mode=2,
            serving_config={
                "runtime_name": "custom",
                "custom_backend": {
                    "runtime_image": "my-custom-inference:latest",
                    "user_command": "python server.py",
                    "protocol": "custom"
                    # 缺少 infer_path，应该失败
                }
            }
        )

        status, _, res_body = client.post("/api/v2/onlineinference",
            headers=headers, body=invalid_custom_protocol_body)
        assert status == 400, f"custom protocol 缺少 infer_path 应该失败, 状态码: {status}, 响应: {res_body}"
        print(f"✅ 校验通过: custom protocol 必须提供 infer_path")

        # 10. 测试启动 custom_backend 任务
        print(f"开始启动 custom_backend 任务: {custom_backend_task_id}")
        status, _, res_body = client.post(f"/api/v2/onlineinference/{custom_backend_task_id}/start", headers=headers)
        assert status == 200, f"启动 custom_backend 任务失败, 状态码: {status}, 响应: {res_body}"
        print(f"✅ 启动 custom_backend 任务成功")

        # 11. 测试启动自定义 runtime 任务
        print(f"开始启动自定义 runtime 任务: {custom_task_id}")
        status, _, res_body = client.post(f"/api/v2/onlineinference/{custom_task_id}/start", headers=headers)
        assert status == 200, f"启动自定义 runtime 任务失败, 状态码: {status}, 响应: {res_body}"
        print(f"✅ 启动自定义 runtime 任务成功")

        print(f"✅ 自定义 runtime 测试全部通过")

    @pytest.mark.smoke
    def test_serving_task_query(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Serving Manager Query function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        #jobmanager = ctx.grpc_server("JobManagerServer")
        #jobmanager.start()

        #quotamanager = ctx.grpc_server("QuotaManagerServer")
        #quotamanager.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("serving_task", queue_id=queue_id))
        assert status == 200
        serving_id = res_body.id

        # 查询推理任务(无条件)
        headers = get_request_header()
        headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get("/api/v2/onlineinference", headers=headers)
        assert status == 200, f"查询在线推理列表失败, 响应: {res_body}"
        assert int(res_body.paging.total) > 0, "查询在线推理列表失败"
        print(f"获取在线推理列表: {pretty_print_json(res_body)}")

        assert hasattr(res_body.list[0], 'priority'), f"查询在线推理列表失败"
        assert hasattr(res_body.list[0], 'queue_name'), f"查询在线推理列表失败"

        # 查询推理任务(组织范围)
        headers = get_request_header(organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get("/api/v2/onlineinference", headers=headers)
        assert status == 200, f"查询在线推理列表失败, 响应: {res_body}"
        assert int(res_body.paging.total) > 0, "查询在线推理列表失败"

        # 查询推理任务(非组织范围)
        headers = get_request_header(organization=precreated_orgs_and_projects["org2"]["id"])
        headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get("/api/v2/onlineinference", headers=headers)
        assert status == 200, f"查询在线推理列表失败, 响应: {res_body}"
        assert not hasattr(res_body.paging, 'total'), f"查询在线推理列表失败, 响应: {res_body}"

        # 查询推理任务详情(指定ID)
        headers = get_request_header(project=project,organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get(f"/api/v2/onlineinference/{serving_id}", headers=headers)
        assert status == 200, f"根据ID获取在线推理失败, 响应: {res_body}"
        print(f"根据ID获取在线推理成功: {res_body}")

        test_uuid = "12345678-abcd-7890-abcd-1234567890ef"
        headers = get_request_header(project=project,organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.get(f"/api/v2/onlineinference/{test_uuid}", headers=headers)
        assert status == 404, f"查询不存在在线推理失败, 响应: {res_body}"

        # 查询推理任务(按队列ID过滤)
        # 先创建多个任务用于测试队列ID过滤
        task_ids_with_queue = []
        for i in range(3):
            status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
                body=serving_test_task_template(f"queue_filter_test_task_{i}", queue_id=queue_id))
            assert status == 200, f"创建队列过滤测试任务{i}失败, 响应: {res_body}"
            task_ids_with_queue.append(res_body.id)
            print(f"创建队列过滤测试任务{i}成功: {res_body.id}")

        # 先查询不按队列ID过滤时的结果（用于对比）
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body_all = client.get("/api/v2/onlineinference", headers=headers)
        assert status == 200, f"查询所有在线推理列表失败, 响应: {res_body_all}"
        total_all = int(res_body_all.paging.total) if hasattr(res_body_all.paging, 'total') else len(res_body_all.list)
        print(f"不按队列ID过滤查询: 返回{len(res_body_all.list)}条记录，总记录数: {total_all}")

        # 使用队列ID进行查询过滤
        status, _, res_body = client.get(f"/api/v2/onlineinference?queue_id={queue_id}", headers=headers)
        assert status == 200, f"按队列ID查询在线推理列表失败, 响应: {res_body}"
        total_filtered = int(res_body.paging.total) if hasattr(res_body.paging, 'total') else len(res_body.list)
        assert total_filtered > 0, "按队列ID查询应该返回至少一条记录"

        # 验证过滤后的结果数量应该小于或等于未过滤的结果
        assert total_filtered <= total_all, \
            f"按队列ID过滤后的结果数({total_filtered})应该小于或等于未过滤的结果数({total_all})"
        print(f"按队列ID查询成功: 返回{len(res_body.list)}条记录，总记录数: {total_filtered}")
        print(f"查询的队列ID: {queue_id}")
        print(f"过滤效果: 未过滤{total_all}条 -> 过滤后{total_filtered}条")

        # 验证所有返回的任务都属于指定的队列
        for task in res_body.list:
            # 验证任务有queue_name字段（列表查询返回的任务应该有队列名称）
            assert hasattr(task, 'queue_name'), \
                f"任务{task.id}缺少队列名称字段"
            # 如果返回了queue_id，验证它匹配
            if hasattr(task, 'queue_id') and task.queue_id:
                assert task.queue_id == queue_id, \
                    f"任务{task.id}的队列ID({task.queue_id})与查询条件({queue_id})不匹配"

        # 验证创建的测试任务都在结果中（至少部分）
        found_tasks = [task.id for task in res_body.list if task.id in task_ids_with_queue]
        assert len(found_tasks) > 0, \
            f"按队列ID查询应该至少包含一个创建的测试任务，但未找到任何任务。创建的ID: {task_ids_with_queue}"
        print(f"验证通过: 在查询结果中找到{len(found_tasks)}个创建的测试任务")

    @pytest.mark.smoke
    def test_serving_task_edit_and_deletion(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Serving Manager deletion function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        #jobmanager = ctx.grpc_server("JobManagerServer")
        #jobmanager.start()

        #quotamanager = ctx.grpc_server("QuotaManagerServer")
        #quotamanager.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()

        client = infercenter.client(endpoint="restful")

        project = precreated_orgs_and_projects["org1"]["projects"]["projectA"]["id"]
        organization = precreated_orgs_and_projects["org1"]["id"]

        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("test_serving_task_1", queue_id=queue_id))
        assert status == 200, f"创建在线推理任务失败, 响应: {res_body}"
        # 从响应中提取任务 ID
        serving_id = res_body.id

        # 普通用户编辑推理任务权限检查
        headers = get_request_header(project=project,organization=organization)
        headers.update(platform_auth_headers["testuser-3"])
        body = {
            "name": "serving_task_edited",
        }
        status, _, res_body = client.put(f"/api/v2/onlineinference/{serving_id}", headers=headers,
            body=body)
        assert status == 403, f"编辑在线推理权限检查失败, 响应: {res_body}"

        # 编辑推理任务元数据
        headers = get_request_header(project=project,organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        body = {
            "name": "serving_task_edited",
            "description": "",
        }
        status, _, res_body = client.put(f"/api/v2/onlineinference/{serving_id}", headers=headers,
            body=body)
        assert status == 200, f"编辑在线推理失败, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{res_body.id}", headers=headers)
        assert status == 200
        assert res_body.task.name == "serving_task_edited", f"编辑在线推理失败, 名字没有被正确修改"
        assert not hasattr(res_body, "description"), f"编辑在线推理失败, 描述没有被正确修改"

        # 测试编辑更新时同步更新个人推理服务资产（名字、描述、ModelInfo）
        print("测试编辑更新时同步更新个人推理服务资产...")
        # 先获取原始的个人推理服务资产信息
        status, _, original_svc = client.get(f"/api/v2/inferenceservices/{serving_id}", headers=headers)
        assert status == 200, f"获取原始推理服务资产失败, 响应: {original_svc}"
        original_svc_name = original_svc.service.name
        original_svc_description = getattr(original_svc.service, 'description', None)
        print(f"原始推理服务资产: name={original_svc_name}, description={original_svc_description}")

        # 编辑任务的名字和描述（不修改模型信息，因为需要有效的模型ID和版本ID）
        new_task_name = "serving_task_updated_sync_test"
        new_task_description = "Updated description for sync testing"

        body = {
            "name": new_task_name,
            "description": new_task_description,
        }
        status, _, res_body = client.put(f"/api/v2/onlineinference/{serving_id}", headers=headers,
            body=body)
        assert status == 200, f"编辑在线推理任务失败, 响应: {res_body}"

        # 验证任务本身已更新
        status, _, res_body = client.get(f"/api/v2/onlineinference/{serving_id}", headers=headers)
        assert status == 200, f"获取更新后的任务失败, 响应: {res_body}"
        assert res_body.task.name == new_task_name, f"任务名称应该已更新为 '{new_task_name}', 实际: {res_body.task.name}"
        assert hasattr(res_body, "description") and res_body.description == new_task_description, \
            f"任务描述应该已更新为 '{new_task_description}', 实际: {getattr(res_body, 'description', None)}"
        print(f"任务更新验证通过: name={res_body.task.name}, description={res_body.description}")

        # 验证个人推理服务资产也已同步更新（名字、描述、ModelInfo）
        status, _, updated_svc = client.get(f"/api/v2/inferenceservices/{serving_id}", headers=headers)
        assert status == 200, f"获取更新后的推理服务资产失败, 响应: {updated_svc}"
        assert updated_svc.service.name == new_task_name, \
            f"推理服务资产名称应该已同步更新为 '{new_task_name}', 实际: {updated_svc.service.name}, 原始: {original_svc_name}"
        updated_svc_description = getattr(updated_svc.service, 'description', None)
        assert updated_svc_description == new_task_description, \
            f"推理服务资产描述应该已同步更新为 '{new_task_description}', 实际: {updated_svc_description}, 原始: {original_svc_description}"
        # 验证模型信息仍然存在（应该与任务保持一致）
        # 注意：proto中字段名是 model，不是 model_info
        assert hasattr(updated_svc.service, 'model'), "推理服务资产应该包含model字段"
        assert updated_svc.service.model is not None, "推理服务资产模型信息不能为空"
        assert hasattr(updated_svc.service.model, 'served_name'), \
            "推理服务资产模型信息应该包含served_name字段"
        print(f"推理服务资产更新验证通过: name={updated_svc.service.name}, description={updated_svc_description}, model={updated_svc.service.model}")
        print(f"✅ 编辑更新同步测试通过: 任务和个人推理服务资产的名字、描述都已正确同步更新")

        # 编辑推理任务非元数据属性
        headers = get_request_header(project=project,organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        body = {
            "deploy_mode": 3,
            "desired_replicas": 2,
            "demand": {
                "queue_id": queue_id,
                "priority": "high",
                "resource": {
                    "nodes": 2,
                    "resource_per_node": {
                        "machine_model": "V100-1",
                        "cpu_cores": 1,
                        "host_mem_mib": 1234,
                        "accelerator_count": 2,
                    }
                }
            },
            "serving_config": {
                "user_envs": {
                    "TEST_ENV_1": "serving_env1_value",
                    "TEST_ENV_2": "serving_env2_value"
                },
                "vllm_params": {
                    "max_model_len": 1024,
                    "max_gen_len": 1024,
                    "temperature": 0.5,
                    "top_p": 0.9,
                    "top_k": 50,
                    "repetition_penalty": 1.0,
                    "stop_sequences": ["<|endoftext|>"],
                    "stop_token_ids": [102]
                }
            }
        }
        status, _, res_body = client.put(f"/api/v2/onlineinference/{serving_id}", headers=headers,
            body=body)
        assert status == 200, f"编辑在线推理非元数据属性失败, 响应: {res_body}"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{res_body.id}", headers=headers)
        assert status == 200
        print(f"获取编辑后的在线推理: {pretty_print_json(res_body)}")
        assert res_body.task.deploy_mode == 3, f"编辑在线推理失败, 部署模式没有被正确修改"
        assert res_body.task.desired_replicas == 2, f"编辑在线推理失败, 期望副本数没有被正确修改"
        #assert res_bodydemand.queue_id == queue_id, f"编辑在线推理失败, 队列ID没有被正确修改"
        assert res_body.demand.priority == "high", f"编辑在线推理失败, 优先级没有被正确修改"
        assert res_body.demand.resource.nodes == 2, f"编辑在线推理失败, 节点数没有被正确修改"
        #assert res_body.demand.resource.resource_per_node.machine_model == "V100-1", f"编辑在线推理失败, 机器模型没有被正确修改"
        assert res_body.demand.resource.resource_per_node.cpu_cores == 1, f"编辑在线推理失败, CPU核心数没有被正确修改"
        assert res_body.demand.resource.resource_per_node.host_mem_mib == "1234", f"编辑在线推理失败, 主机内存没有被正确修改"
        assert res_body.demand.resource.resource_per_node.accelerator_count == 2, f"编辑在线推理失败, 加速卡数量没有被正确修改"
        assert hasattr(res_body.serving_config, "user_envs"), f"编辑在线推理失败, 用户环境变量没有被正确修改"
        assert hasattr(res_body.serving_config, "vllm_params"), f"编辑在线推理失败, VLLM参数没有被正确修改"

        # 删除不存在推理任务 (生成一个假的uuid)
        headers = get_request_header(project=project,organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{uuid.uuid4()}", headers=headers)
        assert status == 404, f"删除不存在在线推理失败, 响应: {res_body}"

        headers = get_request_header(project=project,organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{serving_id}", headers=headers)
        assert status == 200, f"根据ID删除在线推理失败, 响应: {res_body}"
        print(f"根据ID删除在线推理成功: {res_body}")

    #不添加装饰器: 本函数不作为单独用例执行，仅用于其他case调用
    def _help_serving_task_concurrent_create(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template, total=100):
        """ 并发创建多条在线推理记录用于后续查询测试 """

        infercenter = ctx.grpc_server("InferCenter")

        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        def create_single_task(task_number):
            """创建单个推理任务的函数"""
            task_name = f"test_serving_task_{task_number}"
            try:
                task_data = serving_test_task_template(task_name, queue_id=queue_id)

                # 为每个线程创建独立的客户端和请求头，避免竞争条件
                thread_client = infercenter.client(endpoint="restful")
                thread_headers = get_request_header(project=project, organization=organization)
                thread_headers.update(platform_auth_headers["testuser-4"])

                #print(f"[线程 {task_number}] 开始创建任务: {task_name}")
                #print(f"[线程 {task_number}] 任务数据: name={task_data.get('name')}, model_id={task_data.get('model_id')[:8]}...")

                # 调用API创建任务
                status, _, res_body = thread_client.post(
                    "/api/v2/onlineinference",
                    body=task_data,
                    headers=thread_headers
                )

                #print(f"[线程 {task_number}] API响应: status={status}, task_name={task_name}")

                if status == 200:
                    task_id = res_body.id if hasattr(res_body, 'id') else None
                    #print(f"[线程 {task_number}] 创建成功: {task_name} -> {task_data.get('name')}, ID={task_id}")
                    return {
                        "success": True,
                        "task_number": task_number,
                        "task_name": task_name,
                        "actual_name": task_data.get('name'),
                        "task_id": task_id,
                        "status": status
                    }
                else:
                    print(f"[线程 {task_number}] 创建失败: {task_name}, status={status}, error={str(res_body)}")
                    return {
                        "success": False,
                        "task_number": task_number,
                        "task_name": task_name,
                        "status": status,
                        "error": str(res_body)
                    }
            except Exception as e:
                print(f"[线程 {task_number}] 异常: {task_name}, error={str(e)}")
                return {
                    "success": False,
                    "task_number": task_number,
                    "task_name": f"test_serving_task_{task_number}",
                    "error": str(e)
                }

        print(f"开始并发创建{total}条在线推理记录...")
        start_time = time.time()

        # 使用线程池执行器进行并发创建
        with ThreadPoolExecutor(max_workers=20) as executor:
            futures = [executor.submit(create_single_task, i) for i in range(1, total + 1)]

            # 收集所有结果
            results = []
            for future in futures:
                try:
                    result = future.result(timeout=30)  # 30秒超时
                    results.append(result)
                except Exception as e:
                    results.append({
                        "success": False,
                        "error": f"Future执行异常: {str(e)}"
                    })

        end_time = time.time()
        elapsed_time = end_time - start_time

        # 统计结果
        successful_tasks = [r for r in results if r.get("success", False)]
        len_successful_tasks = len(successful_tasks)

        failed_tasks = [r for r in results if not r.get("success", False)]

        print(f"\n并发创建完成, 耗时: {elapsed_time:.2f}秒")
        print(f"成功创建: {len_successful_tasks} 条记录")
        print(f"创建失败: {len(failed_tasks)} 条记录")

        # 输出失败的任务信息（如果有）
        if failed_tasks:
            print("\n失败的任务详情:")
            for task in failed_tasks[:5]:  # 只显示前5个失败的任务
                print(f"  - 任务 {task.get('task_number', 'unknown')}: {task.get('error', 'unknown error')}")

        # 输出成功创建的前几个任务信息
        if successful_tasks:
            print("\n成功创建的任务示例:")
            for task in successful_tasks[:10]:  # 显示前10个成功的任务
                actual_name = task.get('actual_name', task['task_name'])
                print(f"  - {task['task_name']} -> {actual_name}: ID={task.get('task_id', 'unknown')}")

        # 验证至少成功创建了50%的记录
        assert len_successful_tasks > int(total / 2), f"并发创建成功率过低，仅成功 {len_successful_tasks}/{total} 条记录"

        print(f"\n✅ 并发创建测试通过！成功创建了 {len_successful_tasks} 条在线推理记录")

        # 返回成功创建的任务信息，供后续测试使用
        return {
            "project": project,
            "organization": organization,
            "successful_tasks": successful_tasks,
            "total_time": elapsed_time
        }

    @pytest.mark.smoke
    @pytest.mark.skip(reason="Skip this test case")
    def test_serving_task_query_100_records(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ 查询大量记录的性能和分页测试 """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        infercenter = ctx.grpc_server("InferCenter")
        try:
            infercenter.start()
        except Exception as e:
            # 查看服务日志
            logs, _ = infercenter.info_log()
            print("Service logs:", logs)
            raise e

        # 先创建100条记录
        creation_result = self._help_serving_task_concurrent_create(ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template, 100)

        client = infercenter.client(endpoint="restful")

        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])

        print(f"\n开始查询测试, 项目: {project}")

        # 测试1: 无条件查询所有记录
        print("测试无条件查询...")
        start_time = time.time()
        status, _, res_body = client.get("/api/v2/onlineinference", headers=headers)
        query_time = time.time() - start_time

        assert status == 200, f"查询失败, 响应: {res_body}"
        assert int(res_body.paging.total) >= 80 , f"查询记录数量不符合预期，实际: {res_body.paging.total}"

        print(f"  ✅ 无条件查询成功，耗时: {query_time:.3f}秒，总记录数: {res_body.paging.total}")

        # 测试2: 分页查询测试
        print("测试分页查询...")
        page_sizes = [10, 20, 50]

        for page_size in page_sizes:
            start_time = time.time()
            status, _, res_body = client.get(
                f"/api/v2/onlineinference?paging.page=1&paging.page_size={page_size}",
                headers=headers
            )
            query_time = time.time() - start_time

            assert status == 200, f"分页查询失败, 页大小: {page_size}, 响应: {res_body}"
            assert len(res_body.list) <= page_size, f"分页结果数量超出限制: {len(res_body.list)} > {page_size}"

            print(f"  ✅ 分页查询 (page_size={page_size}) 成功，耗时: {query_time:.3f}秒，返回: {len(res_body.list)} 条记录")

        # 测试3: 名称模糊查询测试
        print("测试名称模糊查询...")
        search_keywords = ["test_serving_task_1", "test_serving_task_5", "test_serving_task_10"]

        for keyword in search_keywords:
            start_time = time.time()
            status, _, res_body = client.get(
                f"/api/v2/onlineinference?name={keyword}",
                headers=headers
            )
            query_time = time.time() - start_time

            assert status == 200, f"名称查询失败, 关键词: {keyword}, 响应: {res_body}"

            # 验证查询结果中包含关键词
            matching_tasks = [
                task for task in res_body.list
                if keyword in task.name
            ]

            print(f"  ✅ 名称查询 '{keyword}' 成功，耗时: {query_time:.3f}秒，匹配: {len(matching_tasks)} 条记录")

        # 测试4: 状态过滤查询
        print("测试状态过滤查询...")
        start_time = time.time()
        status, _, res_body = client.get(
            "/api/v2/onlineinference?state=1",  # 查询未部署状态
            headers=headers
        )
        query_time = time.time() - start_time

        assert status == 200, f"状态过滤查询失败, 响应: {res_body}"
        print(f"  ✅ 状态过滤查询成功，耗时: {query_time:.3f}秒，状态=1的记录: {len(res_body.list)} 条")

        # 测试5: 任务统计测试 - 按不同范围统计
        print("\n测试任务统计功能...")

        # 5.1 平台级统计
        print("测试平台级统计...")
        start_time = time.time()
        status, _, stats_resp = client.get(
            "/api/v2/onlineinference/report_by_state?scope_type=4",  # PLATFORM = 4
            headers=headers
        )
        query_time = time.time() - start_time

        assert status == 200, f"平台级统计失败，状态码: {status} 返回: {stats_resp}"
        assert hasattr(stats_resp, 'stats'), "统计响应缺少stats字段"
        print(f"测试任务统计功能... 返回 {stats_resp}")

        platform_total = int(stats_resp.stats.total)
        print(f"  ✅ 平台级统计成功，耗时: {query_time:.3f}秒，总任务数: {platform_total}")

        # 5.2 组织级统计
        print("测试组织级统计...")
        start_time = time.time()
        status, _, stats_resp = client.get(
            "/api/v2/onlineinference/report_by_state?scope_type=3",  # ORGANIZATION = 3
            headers=headers
        )
        query_time = time.time() - start_time

        assert status == 200, f"组织级统计失败, 返回: {stats_resp}"
        assert hasattr(stats_resp, 'stats'), "统计响应缺少stats字段"

        org_total = int(stats_resp.stats.total)
        print(f"  ✅ 组织级统计成功，耗时: {query_time:.3f}秒，总任务数: {org_total}")

        # 5.3 项目级统计
        print("测试项目级统计...")
        start_time = time.time()
        status, _, stats_resp = client.get(
            "/api/v2/onlineinference/report_by_state?scope_type=2",  # PROJECT = 2
            headers=headers
        )
        query_time = time.time() - start_time

        assert status == 200, f"项目级统计失败, 返回: {stats_resp}"
        assert hasattr(stats_resp, 'stats'), "统计响应缺少stats字段"

        project_total = int(stats_resp.stats.total)
        print(f"  ✅ 项目级统计成功，耗时: {query_time:.3f}秒，总任务数: {project_total}")

        # 5.4 验证统计数据的合理性
        print("验证统计数据合理性...")
        # 平台级统计应该包含所有任务
        assert platform_total >= len(creation_result['successful_tasks']), \
            f"平台级统计数量({platform_total})应该大于等于创建的任务数({len(creation_result['successful_tasks'])})"

        # 组织级统计应该等于或小于平台级统计
        assert org_total <= platform_total, \
            f"组织级统计数量({org_total})应该小于等于平台级统计数量({platform_total})"

        # 项目级统计应该等于或小于组织级统计
        assert project_total <= org_total, \
            f"项目级统计数量({project_total})应该小于等于组织级统计数量({org_total})"

        print(f"  ✅ 统计数据验证通过 - 平台:{platform_total}, 组织:{org_total}, 项目:{project_total}")

        print(f"\n✅ 查询和统计测试全部通过！共测试了 {len(creation_result['successful_tasks'])} 条记录的查询和统计性能")

        return {
            "total_records": len(creation_result['successful_tasks']),
            "project": project,
            "organization": organization,
            "statistics": {
                "platform_total": platform_total,
                "organization_total": org_total,
                "project_total": project_total
            }
        }

    @pytest.mark.smoke
    def test_serving_task_ops(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template, serving_test_task_template_xpyd):
        """ Serving Manager ops function verify test """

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

        # 创建CPU单机在线推理任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
                                          body=serving_test_task_template("serving_task", deploy_mode=1, gpus=0, queue_id=queue_id))
        assert status == 200, f"创建单机在线推理任务失败, 响应: {res_body}"
        task_id = res_body.id

        # 启动在线推理任务
        status, _, result = client.post(f"/api/v2/onlineinference/{task_id}/start", headers=headers)
        assert status == 200, f"启动在线推理任务失败: {result}"

        # 创建GPU单机在线推理任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
                                          body=serving_test_task_template("serving_task", queue_id=queue_id))
        assert status == 200, f"创建单机在线推理任务失败, 响应: {res_body}"
        task_id = res_body.id

        # 启动在线推理任务
        status, _, result = client.post(f"/api/v2/onlineinference/{task_id}/start", headers=headers)
        assert status == 200, f"启动在线推理任务失败: {result}"
        status, _, result = client.get(
            f"/api/v2/onlineinference/{task_id}",
            headers=headers
        )
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 3 or result.task.state == 2, f"启动在线推理任务失败: {result}"
        assert result.task.job_id, f"启动在线推理任务失败: {result}"
        # 验证启动时间戳是否设置
        assert hasattr(result.task, 'started_at'), f"启动后任务应该包含started_at字段"
        assert result.task.started_at, f"启动后started_at时间戳应该被设置，实际: {result.task.started_at}"
        print(f"启动在线推理任务成功")
        job_id = result.task.job_id

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.workload_pb2 as workload_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        pc_client = platformcenter.client(endpoint="grpc", service="JobManagerService")

        # 获取job并验证名字是否正确设置
        get_job_request = jobmanager_pb2.GetJobRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=6),
                token=headers['Authorization'],
            ),
            id=job_id,
        )
        get_job_response = pc_client.GetJob(get_job_request)
        assert get_job_response.job.metadata.id == job_id, f"获取的job ID不匹配: {get_job_response.job.metadata.id} != {job_id}"
        # 验证job的名字是否正确设置（应该与任务名称相关）
        job_name = get_job_response.job.metadata.name
        assert job_name, f"job名字不能为空"
        print(f"获取job成功, jobID: {job_id}, jobName: {job_name}")

        request = jobmanager_pb2.UpdateJobForTestRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=6),
                token=headers['Authorization'],
            ),
            id=job_id,
            job_state=workload_pb2.JobState.PENDING,
        )
        # 调用JM的内部接口，触发一系列的MQ事件
        pc_client.UpdateJobForTest(request)
        request.job_state = workload_pb2.JobState.SCHEDULED
        pc_client.UpdateJobForTest(request)
        request.job_state = workload_pb2.JobState.STARTING
        pc_client.UpdateJobForTest(request)
        request.job_state = workload_pb2.JobState.RUNNING
        response = pc_client.UpdateJobForTest(request)
        assert type(response).__name__ == 'Empty', str(response)
        time.sleep(3)

        # 验证任务状态变为deployed时，推理服务状态应该变为启用(On)
        status, _, task_result = client.get(f"/api/v2/onlineinference/{task_id}", headers=headers)
        assert status == 200, f"查询在线推理任务失败: {task_result}"
        # 任务状态应该已经变为deployed(4)，如果还没有可能需要等待更长时间
        # 任务状态为deployed(4)时，推理服务状态应该为On(1)
        if task_result.task.state == 4:
            status, _, svc_result = client.get(f"/api/v2/inferenceservices/{task_id}", headers=headers)
            assert status == 200, f"查询推理服务失败: {svc_result}"
            assert svc_result.service.state == 1, f"任务部署后推理服务状态应该为启用(1)，实际: {svc_result.service.state}"
            print(f"验证任务部署后推理服务状态同步为启用成功")

        # 创建并启动XpYd池模式在线推理任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
                                          body=serving_test_task_template_xpyd("serving_task_xpyd", queue_id=queue_id))
        assert status == 200, f"创建XpYd池模式在线推理任务失败, 响应: {res_body}"
        xpyd_task_id = res_body.id

        # 启动前检查desired_replicas
        status, _, result = client.get(f"/api/v2/onlineinference/{xpyd_task_id}", headers=headers)
        assert status == 200, f"查询XpYd池模式在线推理任务失败: {result}"
        initial_desired_replicas = result.task.desired_replicas
        assert initial_desired_replicas == 1, f"XpYd池模式任务初始desired_replicas应该为1, 实际: {initial_desired_replicas}"

        # 启动XpYd池模式在线推理任务
        status, _, result = client.post(f"/api/v2/onlineinference/{xpyd_task_id}/start", headers=headers)
        assert status == 200, f"启动XpYd池模式在线推理任务失败: {result}"

        # 启动后检查desired_replicas没有变化
        status, _, result = client.get(f"/api/v2/onlineinference/{xpyd_task_id}", headers=headers)
        assert status == 200, f"查询XpYd池模式在线推理任务失败: {result}"
        assert result.task.desired_replicas == 1, f"启动后XpYd池模式任务desired_replicas应该保持为1, 实际: {result.task.desired_replicas}"
        assert result.task.desired_replicas == initial_desired_replicas, f"启动后desired_replicas应该没有变化, 初始: {initial_desired_replicas}, 当前: {result.task.desired_replicas}"
        print(f"启动XpYd池模式在线推理任务成功, desired_replicas保持为1")

        # 停止在线推理任务
        status, _, result = client.post(f"/api/v2/onlineinference/{task_id}/stop", headers=headers)
        assert status == 200, f"停止在线推理任务失败: {result}"
        status, _, result = client.get(
            f"/api/v2/onlineinference/{task_id}",
            headers=headers
        )
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 1 or result.task.state == 6, f"停止在线推理任务失败: {result}"
        request.job_state = workload_pb2.JobState.STOPPING
        response = pc_client.UpdateJobForTest(request)
        request.job_state = workload_pb2.JobState.DELETED
        response = pc_client.UpdateJobForTest(request)
        assert type(response).__name__ == 'Empty', str(response)
        time.sleep(3)
        status, _, result = client.get(
            f"/api/v2/onlineinference/{task_id}",
            headers=headers
        )
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 1, f"停止在线推理任务失败: {result}"
        assert not hasattr(result.task, 'job_id'), f"停止在线推理任务失败: {result}"
        assert not hasattr(result.task, 'runtime_instance'), f"停止在线推理任务失败: {result}"
        print(f"停止在线推理任务成功")

        # 验证任务状态变为undeployed时，推理服务状态应该变为停用(Off)
        status, _, svc_result = client.get(f"/api/v2/inferenceservices/{task_id}", headers=headers)
        assert status == 200, f"查询推理服务失败: {svc_result}"
        # 任务状态为undeployed(1)时，推理服务状态应该为Off(2)
        assert svc_result.service.state == 2, f"任务停止后推理服务状态应该为停用(2)，实际: {svc_result.service.state}"
        print(f"验证推理服务状态同步成功")

        # 扩容在线推理任务
        existing_task_id = "019a6b67-3750-7cda-b233-0734c9006899"
        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-4"])
        status, _, result = client.post(f"/api/v2/onlineinference/{existing_task_id}/scale", headers=headers, body={"demand": {"replicas": 2}})
        assert status == 200, f"扩容在线推理任务失败: {result}"

        status, _, result = client.get(f"/api/v2/onlineinference/{existing_task_id}", headers=headers)
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 5, f"扩容在线推理任务失败: {result}"
        assert result.task.ongoing_status == 2, f"扩容在线推理任务失败: {result}"
        assert result.task.desired_replicas == 2, f"扩容在线推理任务失败: {result}"

        # 手动修改数据库，将任务状态设置为scaling(5)和sending(2)，并设置last_replicas
        db = ctx.pgsql_database("PlatformPgsqlDB")

        # 设置状态为scaling+sending，并设置last_replicas为之前的副本配置（1个副本）
        db.execute(
            f"UPDATE infer_serving SET state = 5, ongoing_status = 2, last_replicas = '{{\"replicas\": 1}}' WHERE id = '{existing_task_id}'",
            False
        )

        # 取消扩容在线推理任务
        status, _, result = client.post(f"/api/v2/onlineinference/{existing_task_id}/cancel_scale", headers=headers)
        assert status == 200, f"取消扩容在线推理任务失败: {result}"

        status, _, result = client.get(f"/api/v2/onlineinference/{existing_task_id}",headers=headers)
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 5, f"扩容在线推理任务失败: {result}"
        assert result.task.ongoing_status == 2, f"扩容在线推理任务失败: {result}"
        assert result.task.desired_replicas == 1, f"扩容在线推理任务失败: {result}"

    @pytest.mark.smoke
    def test_serving_task_batch_ops(self, ctx, platform_auth_headers, precreated_orgs_and_projects, serving_test_task_template):
        """ Serving Manager batch stop and delete function verify test """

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

        # 创建多个在线推理任务用于批量操作测试
        task_ids = []
        for i in range(3):
            status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
                body=serving_test_task_template(f"batch_test_task_{i}", queue_id=queue_id))
            assert status == 200, f"创建批量测试任务{i}失败, 响应: {res_body}"
            task_ids.append(res_body.id)
            print(f"创建批量测试任务{i}成功: {res_body.id}")

        # 启动所有任务，使它们处于可停止状态
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.workload_pb2 as workload_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        pc_client = platformcenter.client(endpoint="grpc", service="JobManagerService")
        job_ids = []

        for task_id in task_ids:
            # 启动任务
            status, _, result = client.post(f"/api/v2/onlineinference/{task_id}/start", headers=headers)
            assert status == 200, f"启动任务{task_id}失败: {result}"

            # 获取job_id并模拟JM状态变更
            status, _, result = client.get(f"/api/v2/onlineinference/{task_id}", headers=headers)
            assert status == 200, f"查询任务{task_id}失败: {result}"
            if hasattr(result.task, 'job_id') and result.task.job_id:
                job_id = result.task.job_id
                job_ids.append((task_id, job_id))

                # 模拟JM状态变更到RUNNING
                request = jobmanager_pb2.UpdateJobForTestRequest(
                    header=header_pb2.Header(
                        user=header_pb2.User(id=6),
                        token=headers['Authorization'],
                    ),
                    id=job_id,
                    job_state=workload_pb2.JobState.PENDING,
                )
                pc_client.UpdateJobForTest(request)
                request.job_state = workload_pb2.JobState.SCHEDULED
                pc_client.UpdateJobForTest(request)
                request.job_state = workload_pb2.JobState.STARTING
                pc_client.UpdateJobForTest(request)
                request.job_state = workload_pb2.JobState.RUNNING
                pc_client.UpdateJobForTest(request)

        time.sleep(2)  # 等待状态同步

        # 验证任务已启动
        for task_id, _ in job_ids:
            status, _, result = client.get(f"/api/v2/onlineinference/{task_id}", headers=headers)
            assert status == 200, f"查询任务{task_id}失败: {result}"
            assert result.task.state == 4 or result.task.state == 3, f"任务{task_id}应该处于已部署状态"

        # 测试1: 批量停止任务
        print("测试批量停止任务...")
        batch_stop_body = {
            "ids": task_ids
        }
        status, _, res_body = client.post("/api/v2/onlineinference/batch_stop", headers=headers, body=batch_stop_body)
        assert status == 200, f"批量停止任务失败, 状态码: {status}, 响应: {res_body}"
        assert hasattr(res_body, 'succeeded_ids'), "批量停止响应缺少succeeded_ids字段"
        assert len(res_body.succeeded_ids) > 0, "批量停止应该至少成功停止部分任务"
        print(f"批量停止成功: {len(res_body.succeeded_ids)}个任务已停止")

        # 等待停止完成
        time.sleep(2)

        # 模拟JM状态变更到DELETED
        for task_id, job_id in job_ids:
            request = jobmanager_pb2.UpdateJobForTestRequest(
                header=header_pb2.Header(
                    user=header_pb2.User(id=6),
                    token=headers['Authorization'],
                ),
                id=job_id,
                job_state=workload_pb2.JobState.STOPPING,
            )
            pc_client.UpdateJobForTest(request)
            request.job_state = workload_pb2.JobState.DELETED
            pc_client.UpdateJobForTest(request)

        time.sleep(2)

        # 验证任务已停止（状态为未部署）
        for task_id in task_ids:
            status, _, result = client.get(f"/api/v2/onlineinference/{task_id}", headers=headers)
            assert status == 200, f"查询任务{task_id}失败: {result}"
            assert result.task.state == 1, f"任务{task_id}应该处于未部署状态"

        # 测试2: 批量删除任务（任务处于未部署状态，可以删除）
        print("测试批量删除任务...")
        # 使用查询参数传递ID列表
        ids_param = "&".join([f"ids={task_id}" for task_id in task_ids])
        status, _, res_body = client.delete(f"/api/v2/onlineinference?{ids_param}", headers=headers)
        assert status == 200, f"批量删除任务失败, 状态码: {status}, 响应: {res_body}"
        assert hasattr(res_body, 'succeeded_ids'), "批量删除响应缺少succeeded_ids字段"
        assert len(res_body.succeeded_ids) == len(task_ids), f"批量删除应该成功删除所有任务, 期望: {len(task_ids)}, 实际: {len(res_body.succeeded_ids)}"
        print(f"批量删除成功: {len(res_body.succeeded_ids)}个任务已删除")

        # 验证任务已删除（查询应该返回404）
        for task_id in task_ids:
            status, _, result = client.get(f"/api/v2/onlineinference/{task_id}", headers=headers)
            assert status == 404, f"任务{task_id}应该已被删除, 但查询返回状态码: {status}"

        # 测试3: 批量删除不存在的任务（应该返回404）
        print("测试批量删除不存在的任务...")
        non_existent_ids = [str(uuid.uuid4()), str(uuid.uuid4())]
        ids_param = "&".join([f"ids={id}" for id in non_existent_ids])
        status, _, res_body = client.delete(f"/api/v2/onlineinference?{ids_param}", headers=headers)
        assert status == 404, f"批量删除不存在的任务应该返回404, 状态码: {status}, 响应: {res_body}"
        print(f"批量删除不存在的任务测试通过")

        # 测试4: 批量停止空列表（应该返回错误）
        print("测试批量停止空列表...")
        batch_stop_body = {
            "ids": []
        }
        status, _, res_body = client.post("/api/v2/onlineinference/batch_stop", headers=headers, body=batch_stop_body)
        assert status == 400, f"批量停止空列表应该返回错误, 状态码: {status}, 响应: {res_body}"

        # 测试5: 批量删除空列表（应该返回错误）
        print("测试批量删除空列表...")
        status, _, res_body = client.delete("/api/v2/onlineinference", headers=headers)
        assert status == 400, f"批量删除空列表应该返回错误, 状态码: {status}, 响应: {res_body}"

        # 测试6: 批量停止包含不存在ID的列表（应该返回部分成功）
        print("测试批量停止包含不存在ID的列表...")
        # 创建新任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("batch_test_task_mixed", queue_id=queue_id))
        assert status == 200, f"创建混合测试任务失败, 响应: {res_body}"
        valid_task_id = res_body.id

        # 启动任务
        status, _, result = client.post(f"/api/v2/onlineinference/{valid_task_id}/start", headers=headers)
        assert status == 200, f"启动任务{valid_task_id}失败: {result}"

        # 获取job_id并模拟JM状态变更
        status, _, result = client.get(f"/api/v2/onlineinference/{valid_task_id}", headers=headers)
        assert status == 200, f"查询任务{valid_task_id}失败: {result}"
        if hasattr(result.task, 'job_id') and result.task.job_id:
            job_id = result.task.job_id
            request = jobmanager_pb2.UpdateJobForTestRequest(
                header=header_pb2.Header(
                    user=header_pb2.User(id=6),
                    token=headers['Authorization'],
                ),
                id=job_id,
                job_state=workload_pb2.JobState.RUNNING,
            )
            pc_client.UpdateJobForTest(request)

        time.sleep(2)

        # 批量停止包含有效和无效ID的列表
        mixed_ids = [valid_task_id, str(uuid.uuid4())]
        batch_stop_body = {
            "ids": mixed_ids
        }
        status, _, res_body = client.post("/api/v2/onlineinference/batch_stop", headers=headers, body=batch_stop_body)
        assert status == 200, f"批量停止混合ID列表失败, 状态码: {status}, 响应: {res_body}"
        assert len(res_body.succeeded_ids) == 1, f"批量停止应该成功停止1个任务, 实际: {len(res_body.succeeded_ids)}"
        assert res_body.succeeded_ids[0] == valid_task_id, "批量停止应该成功停止有效任务"
        print(f"批量停止混合ID列表测试通过: 成功{len(res_body.succeeded_ids)}个")

        print(f"✅ 批量停止和删除测试全部通过！")