import pytest
import uuid
import json
from test.localfvt.utils import header

ORG_ID = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
PROJECT_ID = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"


class TestPreprocessManager:
    """Preprocess Manager external RESTful API tests"""

    @pytest.mark.smoke
    def test_basic_preprocess_job_success(self, ctx, platform_auth_headers):
        """Test getting a specific preprocess job successfully"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 创建数据集请求
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {"environment": "test", "project": "dataset_test"},
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000,
            },
        }

        # 禁止打印敏感信息
        print_headers = {**headers, "Authorization": "Basic *********"}

        # 打印格式化请求头
        print("\nRequest Headers:")
        print(json.dumps(print_headers, indent=4, ensure_ascii=False, sort_keys=True))

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建数据集成功: {res_body}")

        queue_id = "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3"
        # 创建预处理任务
        create_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "computing_quota": {
                "computing_resource_spec": {
                    "machine_model": "A100-2",
                    "accelerator_count": 1,
                    "cpu_cores": 1,
                    "host_mem_mib": 4096,
                },
                "replica": 1,
                "priority": "high",
            },
            "queue_id": queue_id,
            "size_bytes": 4096,
            "version_name": "newversion",
            "job_name": "preprocess",
        }

        # 创建预处理任务
        status, _, res_body = client.post(
            "/api/v2/datasets/preprocessing",
            headers=headers,
            body=json.dumps(create_request),
        )
        # print(res_body)
        print(f"创建预处理任务详情结果：{res_body}")
        assert status == 200
        job_id = res_body.id
        target_version_id = res_body.version_id

        # 删除数据集，测试引用情况
        delete_status, _, delete_res_body = client.delete(
            f"/api/v2/datasets/{dataset_id}", headers=headers
        )

        # 删除无法成功，数据集被引用
        assert delete_status == 409
        assert delete_res_body.reason == "DatasetInUse"
        print(f"删除数据集详情结果: {delete_res_body}")

        # 批量删除版本接口，dataset_id+version_id删除报错
        # 删除版本，测试引用情况
        delete_status, _, delete_res_body = client.delete(
            f"/api/v2/datasets/{dataset_id}/versions?version_id={target_version_id}",
            headers=headers,
        )

        # 删除无法成功，数据集被引用
        assert delete_status == 409
        assert delete_res_body.reason == "VersionInUse"
        print(f"删除数据集版本详情结果: {delete_res_body}")

        # 获取特定预处理任务详情
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing/{}".format(job_id), headers=headers
        )
        print("获取预处理任务详情结果: {}".format(res_body))
        assert status == 200
        assert res_body.preprocess_job_list_item.preprocess_id == job_id
        assert res_body.preprocess_job_list_item.name == "preprocess"
        assert res_body.preprocess_job_list_item.status == "Pending"
        assert res_body.category == "LLM_FT"
        assert res_body.format == "ALPACA_FT"
        assert res_body.preprocess_job_list_item.creator_id == "9"
        assert res_body.preprocess_job_list_item.estimated_size_bytes == "4096"
        # 验证计算资源配额项
        assert res_body.computing_quota is not None
        assert res_body.queue_id == queue_id
        assert res_body.queue_name is not None

        # 使用一个不存在的 job_id
        non_existent_job_id = str(uuid.uuid4())
        # 尝试获取不存在的预处理任务详情
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing/{}".format(non_existent_job_id),
            headers=headers,
        )
        print(
            "获取不存在的预处理任务详情结果: 状态码={}, 响应体={}".format(
                status, res_body
            )
        )
        # 验证返回404状态码
        assert status == 404

        # 使用无效的ID格式
        invalid_job_id = "invalid-uuid-format"
        # 尝试获取格式错误的预处理任务详情
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing/{}".format(invalid_job_id), headers=headers
        )
        print(
            "获取格式错误的预处理任务详情结果: 状态码={}, 响应体={}".format(
                status, res_body
            )
        )
        # 验证返回400状态码（错误的请求）
        assert status == 400

        # 获取预处理任务列表
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing", headers=headers
        )
        print("获取预处理任务列表结果: {}".format(res_body))
        assert status == 200
        assert len(res_body.jobs) >= 1
        assert int(res_body.paging.total) >= 1

        # 平台管理员但非项目管理员，获取预处理任务列表为空
        # 添加一个平台管理员用户
        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True

        create_user_body = {
            "user_name": "test",
            "display_name": "test",
            "password": "dGVzdDEyMzQ=",
            "email": "test@abc.com",
            "role_ids": [1],
            "phone": "",
        }
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=basic_auth_header,
        )
        assert status == 200
        # 使用该用户查询预处理任务列表
        request_header = header.get_basic_auth_header("test","test1234")
        request_header["In-Management-Mode"] = True
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing", headers=request_header
        )
        print("获取预处理任务列表结果: {}".format(res_body))
        assert status == 200
        assert not hasattr(res_body, "jobs"), "res_body should not have jobs field"
        assert not hasattr(res_body.paging, "total")

        # 获取预处理任务列表，添加priority的过滤
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing?priority=low", headers=headers
        )
        print("获取预处理任务列表结果: {}".format(res_body))
        assert status == 200
        # 修改判断，应该是res_body没有jobs这个字段
        assert not hasattr(res_body, "jobs"), "res_body should not have jobs field"

        # 使用testuser-2以管理员模式查看预处理任务列表，应该为空
        testuser2_auth_header = platform_auth_headers["testuser-2"]
        testuser2_admin_header = {
            **testuser2_auth_header,
            "In-Management-Mode": "true",
        }
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing", headers=testuser2_admin_header
        )
        print("testuser-2管理员模式获取预处理任务列表结果: {}".format(res_body))
        assert status == 200
        assert not hasattr(res_body, "jobs"), "res_body should not have jobs field for testuser-2 admin"
        assert not hasattr(res_body.paging, "total")

        # 使用testuser-2以管理员模式并添加组织ID后查看预处理任务列表，应该也为空
        testuser2_admin_with_org_header = {
            **testuser2_auth_header,
            "In-Management-Mode": "true",
            "Organization-ID": ORG_ID,
        }
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing", headers=testuser2_admin_with_org_header
        )
        print("testuser-2管理员模式(带组织ID)获取预处理任务列表结果: {}".format(res_body))
        assert status == 200
        assert not hasattr(res_body, "jobs"), "res_body should not have jobs field for testuser-2 admin with org ID"
        assert not hasattr(res_body.paging, "total")

        # 统计预处理任务
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing/statistic", headers=headers
        )
        print("统计预处理任务结果: {}".format(res_body))
        assert status == 200
        assert int(res_body.stats.total) >= 1

        # 批量取消预处理任务
        cancel_request = {"preprocess_id": [job_id]}

        status, _, res_body = client.post(
            "/api/v2/datasets/preprocessing/cancel",
            headers=headers,
            body=json.dumps(cancel_request),
        )
        print("批量取消预处理任务结果: {}".format(res_body))
        assert status == 200
        assert res_body.all_success is True

        # 批量删除预处理任务
        # 将job_id作为查询参数直接放在URL中
        delete_url = "/api/v2/datasets/preprocessing?preprocess_id={}".format(job_id)

        status, _, res_body = client.delete(delete_url, headers=headers)
        print("批量删除预处理任务结果: {}".format(res_body))
        print("状态码: {}".format(status))
        assert status == 200
        # 状态不满足，不支持删除
        assert len(res_body.failures) >= 1

        # 批量删除版本接口，dataset_id+version_id删除报错
        delete_version_request = {
            "dataset_id": dataset_id,
            "version_id": [version_id],
            "force": False
        }
        status, _, res_body = client.delete(
            "/api/v2/datasets/versions",
            headers=headers,
            body=json.dumps(delete_version_request),
        )
        print(f"批量删除版本结果(version_id): {res_body}")
        assert status == 400

        # 再额外调用删除dataset_id+target_version_id删除也应该报错
        delete_target_version_request = {
            "dataset_id": dataset_id,
            "version_id": [target_version_id],
            "force": False
        }
        status, _, res_body = client.delete(
            "/api/v2/datasets/versions",
            headers=headers,
            body=json.dumps(delete_target_version_request),
        )
        print(f"批量删除版本结果(target_version_id): {res_body}")
        assert status == 400

    @pytest.mark.smoke
    def test_bug_fixed(self, ctx, platform_auth_headers):
        """Test getting a specific preprocess job successfully"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 创建数据集请求
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {"environment": "test", "project": "dataset_test"},
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000,
            },
        }

        # 禁止打印敏感信息
        print_headers = {**headers, "Authorization": "Basic *********"}

        # 打印格式化请求头
        print("\nRequest Headers:")
        print(json.dumps(print_headers, indent=4, ensure_ascii=False, sort_keys=True))

        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request, headers=headers
        )

        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建数据集成功: {res_body}")

        queue_id = "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3"
        # 创建预处理任务
        create_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "computing_quota": {
                "computing_resource_spec": {
                    "machine_model": "A100-2",
                    "accelerator_count": 1,
                    "cpu_cores": 1,
                    "host_mem_mib": 4096,
                },
                "replica": 1,
                "priority": "high",
            },
            "queue_id": queue_id,
            "size_bytes": 4096,
            "version_name": "newversion",
            "job_name": "preprocess—dw_预处理",
            "description": "This is a preprocess job",
        }

        # 创建预处理任务
        status, _, res_body = client.post(
            "/api/v2/datasets/preprocessing",
            headers=headers,
            body=json.dumps(create_request),
        )
        # print(res_body)
        print(f"创建预处理任务详情结果：{res_body}")
        assert status == 200
        job_id = res_body.id
        target_version_id = res_body.version_id

        # 获取特定预处理任务详情
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing/{}".format(job_id), headers=headers
        )
        print("获取预处理任务详情结果: {}".format(res_body))
        assert status == 200


        get_status, _, get_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{target_version_id}",
            headers=headers,
        )
        print(f"获取数据集版本详情结果: {get_res_body}")
        assert get_status == 200
        assert get_res_body.version_item.id == target_version_id
        assert get_res_body.version_item.name == "newversion"
        assert get_res_body.version_item.import_method == "PREPROCESS"
        assert get_res_body.version_item.input_size_bytes == "4096"
        assert get_res_body.description == "This is a preprocess job"

        create_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "computing_quota": {
                "computing_resource_spec": {
                    "machine_model": "A100-2",
                    "accelerator_count": 1,
                    "cpu_cores": 1,
                    "host_mem_mib": 4096,
                },
                "replica": 1,
                "priority": "high",
            },
            "queue_id": queue_id,
            "size_bytes": 4096000000000000,
            "version_name": "newversion",
            "job_name": "preprocess—dw_预处理",
            "description": "This is a preprocess job",
        }

        status, _, res_body = client.post(
            "/api/v2/datasets/preprocessing",
            headers=headers,
            body=json.dumps(create_request),
        )
        print(f"创建预处理任务详情结果：{res_body}")
        assert status == 400


        #创建一个"其他”类型和“其他”格式的数据集，不支持预处理任务创建
        create_dataset_request_invalid = {
            "dataset": {
                "name": "TestDatasetInvalid",
                "source_name": "test_source_invalid",
                "description": "This is a test dataset with invalid purpose",
                "category": "CAT_OTHERS",
                "format": "FMT_OTHERS",
                "purpose": "TRAINING",
                "tags": {"environment": "test", "project": "dataset_test"},
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000,    
            },
        }
        # 创建数据集
        status, _, res_body = client.post(
            "/api/v2/datasets", body=create_dataset_request_invalid, headers=headers
        )
        # 验证创建成功
        assert status == 200
        dataset_id_invalid = res_body.id
        version_id_invalid = res_body.version_id
        print(f"创建数据集成功: {res_body}")
        # 创建预处理任务
        create_request_invalid = {
            "dataset_id": dataset_id_invalid,
            "version_id": version_id_invalid,
            "computing_quota": {
                "computing_resource_spec": {
                    "machine_model": "A100-2",
                    "accelerator_count": 1,
                    "cpu_cores": 1,
                    "host_mem_mib": 4096,
                },
                "replica": 1,
                "priority": "high",
            },
            "queue_id": queue_id,
            "size_bytes": 4096,
            "version_name": "newversionInvalid",
            "job_name": "preprocess_invalid",
        }
        status, _, res_body = client.post(
            "/api/v2/datasets/preprocessing",
            headers=headers,
            body=json.dumps(create_request_invalid),
        )
        print(f"创建预处理任务详情结果（无效数据集）: {res_body}")
        assert status == 400

        #创建一个数据集预处理任务时，job_description字段传递测试
        create_request_desc = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "computing_quota": {
                "computing_resource_spec": {
                    "machine_model": "A100-2",
                    "accelerator_count": 1,
                    "cpu_cores": 1, 
                    "host_mem_mib": 4096,
                },
                "replica": 1,
                "priority": "high",
            },
            "queue_id": queue_id,
            "size_bytes": 8192,
            "version_name": "newversiondesc11",
            "job_name": "preprocess_desc",
            "description": "This is a version description",
            "job_description": "This is a preprocess job description",
        }
        status, _, res_body = client.post(
            "/api/v2/datasets/preprocessing",
            headers=headers,
            body=json.dumps(create_request_desc),
        )
        print(f"创建预处理任务详情结果（带描述字段）: {res_body}")
        assert status == 200
        job_id_desc = res_body.id
        # 获取特定预处理任务详情
        status, _, res_body = client.get(
            "/api/v2/datasets/preprocessing/{}".format(job_id_desc), headers=headers
        )
        print("获取预处理任务详情结果(带描述字段): {}".format(res_body))
        assert status == 200
        assert res_body.preprocess_job_list_item.preprocess_id == job_id_desc
        assert res_body.preprocess_job_list_item.name == "preprocess_desc"
        assert res_body.preprocess_job_list_item.creator_id == "9"
        assert res_body.preprocess_job_list_item.estimated_size_bytes == "8192"
        assert res_body.job_description == "This is a preprocess job description"