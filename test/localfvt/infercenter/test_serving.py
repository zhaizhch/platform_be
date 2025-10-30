import time
import uuid
import asyncio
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

        status, _, res_body = client.post("/api/v2/onlineinference",
            body=serving_test_task_template("@test_serving_task",
                queue_id=queue_id, priority="medium"),
            headers=headers)
        assert status == 400, f"创建名字不合法校验失败, 响应: {res_body}"

        # 获得在线推理任务列表，并解析得到id， 再循环启动它们
        status, _, res_body = client.get("/api/v2/onlineinference?deploy_mode=4", headers=headers)
        assert status == 200, f"查询在线推理列表失败, 响应: {res_body}"
        print(f"在线推理列表: {res_body.list}")
        for task in res_body.list:
            status, _, res_body = client.post(f"/api/v2/onlineinference/{task.id}/start", headers=headers)
            assert status == 200, f"启动在线推理任务失败: {res_body}"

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
        print(f"启动在线推理任务成功")
        job_id = result.task.job_id

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.workload_pb2 as workload_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        pc_client = platformcenter.client(endpoint="grpc", service="JobManagerService")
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

        # 因为JM不能真正处理ops，需要改数据库表的状态
        db = ctx.pgsql_database("PlatformPgsqlDB")
        #db.execute(f"UPDATE job_operations SET phase = 'OP_SUCCEEDED'", False)


        # 扩容在线推理任务
        status, _, result = client.post(f"/api/v2/onlineinference/{task_id}/scale", headers=headers, body={"demand": {"replicas": 2}})
        # JM 目前无法启动job， 所以这里会返回500
        assert status == 500, f"扩容在线推理任务失败: {result}"

        status, _, result = client.get(
            f"/api/v2/onlineinference/{task_id}",
            headers=headers
        )
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 4 or result.task.state == 5, f"扩容在线推理任务失败: {result}"

        # 先手动设置成scaling状态
        db.execute(f"UPDATE infer_serving SET state = 5, ongoing_status = 2 WHERE id = '{task_id}'", False)
        # 取消扩容在线推理任务
        status, _, result = client.post(f"/api/v2/onlineinference/{task_id}/cancel_scale", headers=headers)
        # JM 目前无法启动job， 所以这里会返回500
        assert status == 500, f"取消扩容在线推理任务失败: {result}"

        status, _, result = client.get(
            f"/api/v2/onlineinference/{task_id}",
            headers=headers
        )
        assert status == 200, f"查询在线推理任务失败: {result}"
        assert result.task.state == 4 or result.task.state == 5, f"扩容在线推理任务失败: {result}"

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
        serving_id = self._help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)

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
        serving_id_org = self._help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)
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

        print("\n✅ 发布服务测试全部通过！")

    # 不添加装饰器: 本函数不作为单独用例执行，仅用于其他case调用
    def _help_creating_task_with_instance(self, ctx, client, headers, queue_id, serving_test_task_template):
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
        task_id2 = self._help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)

        # 模拟一个推理任务中job id不存在， 但JM中存在
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
                                          body=serving_test_task_template("serving_task", queue_id=queue_id))
        assert status == 200, f"创建单机在线推理任务失败, 响应: {res_body}"
        task_id3 = res_body.id
        status, _, result = client.post(f"/api/v2/onlineinference/{task_id3}/start", headers=headers)
        assert status == 200, f"启动在线推理任务失败: {result}"

        db = ctx.pgsql_database("PlatformPgsqlDB")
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
        serving_id = self._help_creating_task_with_instance(ctx, client, headers, queue_id, serving_test_task_template)

        # 测试发布服务（项目范围）
        publish_data = {
            "name": "test-publish-service",
            "description": "测试发布到项目的推理服务",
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
        assert hasattr(res_body.service, 'organization_name'), f"项目共享推理服务详情中应该包含organization_name: {res_body.service.organization_name}"
        assert hasattr(res_body.service, 'project_name'), f"项目共享推理服务详情中应该包含project_name: {res_body.service.project_name}"
        assert hasattr(res_body.service, 'creator_name'), f"项目共享推理服务详情中应该包含creator_name: {res_body.service.creator_name}"
        assert not hasattr(res_body.service, 'owner_id'), f"项目共享推理服务详情中不应该包含owner_name: {res_body.service.owner_id}"
        assert not hasattr(res_body.service, 'owner_name'), f"项目共享推理服务详情中不应该包含owner_name: {res_body.service.owner_name}"

        # 测试发布服务（组织范围）
        publish_data = {
            "name": "test-publish-service-org",
            "description": "测试发布到组织的推理服务",
            "scope_type": 3,  # ORGANIZATION scope
            "scope_id": organization
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"

        # 测试发布服务（平台范围）
        publish_data = {
            "name": "test-publish-service-platform",
            "description": "测试发布到平台的推理服务",
            "scope_type": 4,  # PLATFORM scope
        }

        status, _, res_body = client.post(f"/api/v2/onlineinference/{serving_id}/publish", body=publish_data, headers=headers)
        assert status == 200, f"发布服务失败, 响应: {res_body}"

        # 普通用户默认只查看自己的
        status, _, res_body = client.get("/api/v2/inferenceservices", headers=headers)
        assert status == 200
        assert int(res_body.paging.total) == 1, "普通用户查询推理服务列表失败"

        status, _, res_body = client.get("/api/v2/inferenceservices?include_ancestor_shared=true", headers=headers)
        assert status == 200
        print(f"获取推理服务列表: {pretty_print_json(res_body)}")
        assert int(res_body.paging.total) == 3, "查询共享推理服务列表失败"

        status, _, res_body = client.get("/api/v2/inferenceservices/report_by_scope?scope_type=2", headers=headers)
        assert status == 200, f"统计推理服务列表失败, 响应: {res_body}"
        print(f"推理服务项目统计数据: {res_body}")
        assert int(res_body.stats.total) == 2, f"统计推理服务列表失败"
        assert int(res_body.stats.owner) == 1, f"统计推理服务列表失败"
        assert int(res_body.stats.share) == 1, f"统计推理服务列表失败"

        status, _, res_body = client.get(f"/api/v2/inferenceservices/{uuid.uuid4()}", headers=headers)
        assert status == 404, f"查询不存在推服务失败, 响应: {res_body}"

        update_data = {
            "name": "test-publish-service-updated",
            "description": ""
        }

        status, _, res_body = client.get("/api/v2/inferenceservices?name=test&state=3&health_status=1", headers=headers)
        assert status == 200, f"给定过滤条件获取推理服务列表失败, 响应: {res_body}"
        print(f"给定过滤条件获取推理服务列表: {pretty_print_json(res_body)}")
        #assert int(res_body.paging.total) == 3, "查询共享推理服务列表失败"

        status, _, res_body = client.post(f"/api/v2/inferenceservices/{infer_id}", body=update_data, headers=headers)
        assert status == 403, f"普通用户修改发布服务应该返回403, 响应: {res_body}"

        headers["In-Management-Mode"] = True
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
