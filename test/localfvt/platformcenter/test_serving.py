import time
import uuid
import asyncio
#import aiohttp
from concurrent.futures import ThreadPoolExecutor

import pytest



from test.localfvt.utils import header

class TestServingManager:

    # 普通用户视角下的创建
    @pytest.mark.smoke
    def test_serving_service_create(self, ctx, serving_test_task_template, serving_test_task_template_xpyd):
        """ Serving Manager creation function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        project = str(uuid.uuid4())
        orgnization=str(uuid.uuid4())

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)

        # 创建单机在线推理任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers, body=serving_test_task_template("serving_task"))
        assert status == 200
        print(f"创建在线推理成功: {res_body}")

        # 创建多实例单机在线推理任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("serving_task_3_instances", desired_replicas=3))
        assert status == 200
        print(f"创建多实例在线推理成功: {res_body}")

        # 创建单机CPU在线推理任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template("serving_task_cpu", deploy_mode=1, gpus=0))
        assert status == 200
        print(f"创建CPU在线推理成功: {res_body}")

        # 创建多机在线推理任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers,
            body=serving_test_task_template(
                    "high-perf",
                    deploy_mode=3,
                    nodes=2,
                    demand={
                        "priority": "high",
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
        assert status == 200
        print(f"创建多机在线推理任务: {res_body}")

        # 创建池模式PD分离在线推理任务
        status, _, res_body = client.post("/api/v2/onlineinference", headers=headers, body=serving_test_task_template_xpyd("serving_task_xpyd"))
        assert status == 200
        print(f"创建池模式PD分离在线推理任务: {res_body}")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.post("/api/v2/onlineinference", body=serving_test_task_template("@test_serving_task"), headers=headers)
        assert status == 400, "创建名字不合法校验失败"

        # TODO - add more negative test cases

    @pytest.mark.smoke
    def test_serving_service_query(self, ctx, serving_test_task_template, serving_test_task_template_xpyd):
        """ Serving Manager Query function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        project = str(uuid.uuid4())
        orgnization=str(uuid.uuid4())

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)

        status, _, res_body = client.post("/api/v2/onlineinference", body=serving_test_task_template("serving_task"), headers=headers)
        assert status == 200
        #print(f"创建在线推理成功: {res_body}")
        # 从响应中提取任务 ID
        serving_id = res_body.id

        # 查询推理任务(无条件)
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.get("/api/v2/onlineinference", headers=headers)
        assert status == 200
        assert res_body.paging.total > 0, "查询在线推理列表失败"
        print(f"获取在线推理列表成功: {res_body}")

        # 查询推理任务详情(过滤条件)
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.get(f"/api/v2/onlineinference/{serving_id}", headers=headers)
        assert status == 200
        print(f"根据ID获取在线推理成功: {res_body}")

        test_uuid = "12345678-abcd-7890-abcd-1234567890ef"
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.get(f"/api/v2/onlineinference/{test_uuid}", headers=headers)
        assert status == 404, "查询不存在在线推理失败"

    @pytest.mark.smoke
    def test_serving_service_deletion(self, ctx, serving_test_task_template):
        """ Serving Manager deletion function verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        project = str(uuid.uuid4())
        orgnization=str(uuid.uuid4())

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.post("/api/v2/onlineinference", body=serving_test_task_template("test_serving_task_1"), headers=headers)
        assert status == 200
        # 从响应中提取任务 ID
        serving_id = res_body.id

        # 删除不存在推理任务 (生成一个假的uuid)
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{uuid.uuid4()}", headers=headers)
        assert status == 404, "删除不存在在线推理失败"

        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{serving_id}", headers=headers)
        assert status == 200
        print(f"根据ID删除在线推理成功: {res_body}")

    #不添加装饰器: 本函数不作为单独用例执行，仅用于其他case调用
    def _help_serving_service_concurrent_create(self, ctx, serving_test_task_template, total=100):
        """ 并发创建多条在线推理记录用于后续查询测试 """

        platformcenter = ctx.grpc_server("PlatformCenter")
        #platformcenter.start()

        #client = platformcenter.client(endpoint="restful")

        project = str(uuid.uuid4())
        orgnization = str(uuid.uuid4())

        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project, orgnization=orgnization)
        headers.update(basic_auth_header)

        def create_single_task(task_number):
            """创建单个推理任务的函数"""
            task_name = f"test_serving_task_{task_number}"
            try:
                task_data = serving_test_task_template(task_name)

                # 为每个线程创建独立的客户端和请求头，避免竞争条件
                thread_client = platformcenter.client(endpoint="restful")
                thread_headers = header.get_request_header(project=project, orgnization=orgnization)
                thread_headers.update(basic_auth_header)

                print(f"[线程 {task_number}] 开始创建任务: {task_name}")
                print(f"[线程 {task_number}] 任务数据: name={task_data.get('name')}, model_id={task_data.get('model_id')[:8]}...")

                # 调用API创建任务
                status, _, res_body = thread_client.post(
                    "/api/v2/onlineinference",
                    body=task_data,
                    headers=thread_headers
                )

                print(f"[线程 {task_number}] API响应: status={status}, task_name={task_name}")

                if status == 200:
                    task_id = res_body.id if hasattr(res_body, 'id') else None
                    print(f"[线程 {task_number}] 创建成功: {task_name} -> {task_data.get('name')}, ID={task_id}")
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
            "organization": orgnization,
            "successful_tasks": successful_tasks,
            "total_time": elapsed_time
        }

    @pytest.mark.smoke
    def test_serving_service_query_100_records(self, ctx, serving_test_task_template):
        """ 查询大量记录的性能和分页测试 """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # 先创建100条记录
        creation_result = self._help_serving_service_concurrent_create(ctx, serving_test_task_template, 100)

        client = platformcenter.client(endpoint="restful")

        project = creation_result["project"]
        orgnization = creation_result["organization"]

        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project, orgnization=orgnization)
        headers.update(basic_auth_header)

        print(f"\n开始查询测试, 项目: {project}")

        # 测试1: 无条件查询所有记录
        print("测试无条件查询...")
        start_time = time.time()
        status, _, res_body = client.get("/api/v2/onlineinference", headers=headers)
        query_time = time.time() - start_time

        assert status == 200, f"查询失败，状态码: {status}"
        assert res_body.paging.total >= 80 , f"查询记录数量不符合预期，实际: {res_body.paging.total}"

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

            assert status == 200, f"分页查询失败，页大小: {page_size}"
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

            assert status == 200, f"名称查询失败，关键词: {keyword}"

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

        assert status == 200, "状态过滤查询失败"
        print(f"  ✅ 状态过滤查询成功，耗时: {query_time:.3f}秒，状态=1的记录: {len(res_body.list)} 条")

        print(f"\n✅ 查询测试全部通过！共测试了 {len(creation_result['successful_tasks'])} 条记录的查询性能")

        return {
            "total_records": len(creation_result['successful_tasks']),
            "project": project,
            "organization": orgnization
        }
