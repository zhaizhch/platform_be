import pytest
import uuid
import json
from test.localfvt.utils import header
from test.localfvt.utils.service_utils import wait_for_services

ORG_ID = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
PROJECT_ID = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
FAILOVER_TIMEOUT_MINUTES = 10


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

        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager, jobmanager)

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
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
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
        assert res_body.category == "SFT"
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

        wait_for_services(platformcenter, quotamanager, jobmanager)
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
                "category": "SFT",
                "format": "ALPACA_FT",
                "purpose": "ANNOTATED",
                "supports_fine_tuning": True,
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
                "purpose": "ANNOTATED",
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

    def test_preprocess_job_failover(self, ctx, platform_auth_headers):
        """Test preprocess job failover logic"""
        # Start PlatformCenter, QuotaManagerServer, JobManagerServer
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        # Wait for services to be ready
        wait_for_services(platformcenter, quotamanager, jobmanager)

        # Stop PlatformCenter
        platformcenter.stop()

        # Remove redis global variable
        redis_server = ctx.redis_server("AirsRedis")
        redis_client = redis_server.client()
        redis_client._redis.delete("dataset_service_failover_lock")

        auth_headers = platform_auth_headers["testuser-7"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 2. Create Preprocess Job (Init status) via DB
        queue_id = "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3"
        dataset_id = "11111111-1111-1111-1111-111111111111"
        version_id = "22222222-2222-2222-2222-222222222222"
        job_id = "33333333-3333-3333-3333-333333333333"
        target_version_id = "44444444-4444-4444-4444-444444444444"
        source_id = "55555555-5555-5555-5555-555555555555"
        
        db = ctx.pgsql_database("PlatformPgsqlDB")
        
        # Insert dataset
        db.execute(f"""
            INSERT INTO dataset (id, name, owner_id, creator_id, organization_id, project_id, owner_type, created_at, updated_at,
                                 source_name, description, category, format, purpose, tags)
            VALUES (
                '{dataset_id}',
                'TestDatasetFailoverInit',
                9,
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                1,  -- owner_type: user
                NOW(),
                NOW(),
                'test_source_failover_init',
                'Test dataset for preprocess failover init',
                'SFT',
                'ALPACA_FT',
                'ANNOTATED',
                '{{"environment": "test", "project": "failover_test"}}'::jsonb
            )
        """, False)

        # Insert source version
        db.execute(f"""
            INSERT INTO dataset_version (id, dataset_id, name, description, import_method, input_size_bytes,
                                          created_at, updated_at, status)
            VALUES (
                '{version_id}',
                '{dataset_id}',
                'v1.0-init',
                'Initial version for failover test init',
                'UPLOAD',
                1024000,
                NOW(),
                NOW(),
                'AVAILABLE'
            )
        """, False)

        # Insert version source
        db.execute(f"""
            INSERT INTO dataset_version_source (id, file_storage_path, created_at, updated_at)
            VALUES (
                '{source_id}',
                'pvc://batch:/test/data/preprocess_output',
                NOW(),
                NOW()
            )
        """, False)

        # Insert target version (EMPTY status)
        db.execute(f"""
            INSERT INTO dataset_version (id, dataset_id, name, description, import_method, input_size_bytes,
                                          created_at, updated_at, status, source_id)
            VALUES (
                '{target_version_id}',
                '{dataset_id}',
                'failoverVer',
                'Version for failover test',
                'PREPROCESS',
                4096,
                NOW(),
                NOW(),
                'EMPTY',
                '{source_id}'
            )
        """, False)

        # Insert preprocess job (Init status)
        db.execute(f"""
            INSERT INTO preprocess_job (
                id, name, description, job_description, creator_id, organization_id, project_id, cluster_id,
                dataset_id, version_id, target_version_id,
                category, format, purpose,
                status, job_status, preprocess_msg,
                started_at, completed_at,
                computing_quota_item, queue_id,
                input_size_bytes, total_size_bytes,
                created_at, updated_at
            )
            VALUES (
                '{job_id}',
                'failoverJob',
                'Preprocess job for failover test',
                'This is a preprocess job for failover testing',
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                '00000000-0000-0000-0000-000000000000',
                '{dataset_id}',
                '{version_id}',
                '{target_version_id}',
                'SFT',
                'ALPACA_FT',
                'ANNOTATED',
                0,  -- Init
                0,  -- job_status Init
                '',
                NULL,
                NULL,
                '{{
                    "computing_resource_spec": {{
                        "machine_model": "A100-2",
                        "accelerator_count": 1,
                        "cpu_cores": 1,
                        "host_mem_mib": 4096
                    }},
                    "replica": 1,
                    "priority": "high"
                }}'::jsonb,
                '{queue_id}',
                4096,
                0,
                NOW() - INTERVAL '{FAILOVER_TIMEOUT_MINUTES + 5} minutes',
                NOW() - INTERVAL '{FAILOVER_TIMEOUT_MINUTES + 5} minutes'
            )
        """, False)


        import time
        current_status = "Pending" # Expected status after failover
        
        # Create other status version
        # 创建数据集和版本，用于预处理任务
        dataset_id = "66666666-6666-6666-6666-666666666666"
        version_id = "77777777-7777-7777-7777-777777777777"
        target_version_id_running = "88888888-8888-8888-8888-888888888888"
        target_version_id_succeeded = "99999999-9999-9999-9999-999999999999"
        target_version_id_preprocess_complete = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
        # 插入数据集
        db.execute(f"""
            INSERT INTO dataset (id, name, owner_id, creator_id, organization_id, project_id, owner_type, created_at, updated_at,
                                 source_name, description, category, format, purpose, tags)
            VALUES (
                '{dataset_id}',
                'TestDatasetFailover',
                9,
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                1,  -- owner_type: user
                NOW(),
                NOW(),
                'test_source_failover',
                'Test dataset for preprocess failover',
                'SFT',
                'ALPACA_FT',
                'ANNOTATED',
                '{{"environment": "test", "project": "failover_test"}}'::jsonb
            )
        """, False)

        # 插入源版本
        db.execute(f"""
            INSERT INTO dataset_version (id, dataset_id, name, description, import_method, input_size_bytes,
                                          created_at, updated_at, status)
            VALUES (
                '{version_id}',
                '{dataset_id}',
                'v1.0',
                'Initial version for failover test',
                'UPLOAD',
                1024000,
                NOW(),
                NOW(),
                'AVAILABLE'
            )
        """, False)

        # 插入目标版本1 (对应RUNNING状态的预处理任务)
        db.execute(f"""
            INSERT INTO dataset_version (id, dataset_id, name, description, import_method, input_size_bytes,
                                          created_at, updated_at, status)
            VALUES (
                '{target_version_id_running}',
                '{dataset_id}',
                'v1.1-running',
                'Preprocessed version for running job',
                'PREPROCESS',
                4096,
                NOW(),
                NOW(),
                'PREPROCESSING'
            )
        """, False)

        # 插入目标版本2 (对应SUCCEEDED状态的预处理任务)
        db.execute(f"""
            INSERT INTO dataset_version (id, dataset_id, name, description, import_method, input_size_bytes,
                                          created_at, updated_at, status)
            VALUES (
                '{target_version_id_succeeded}',
                '{dataset_id}',
                'v1.2-succeeded',
                'Preprocessed version for succeeded job',
                'PREPROCESS',
                8192,
                NOW(),
                NOW(),
                'EMPTY'
            )
        """, False)

        # 插入目标版本3 (对应PREPROCESS_COMPLETE状态，模拟超时未处理完成的情况)
        db.execute(f"""
            INSERT INTO dataset_version (id, dataset_id, name, description, import_method, input_size_bytes,
                                          created_at, updated_at, status)
            VALUES (
                '{target_version_id_preprocess_complete}',
                '{dataset_id}',
                'v1.3-preprocess-complete',
                'Preprocessed version stuck in complete state',
                'PREPROCESS',
                16384,
                NOW() - INTERVAL '{FAILOVER_TIMEOUT_MINUTES + 5} minutes',
                NOW() - INTERVAL '{FAILOVER_TIMEOUT_MINUTES + 5} minutes',
                'PREPROCESS_COMPLETE'
            )
        """, False)

        # 创建预处理任务1 - 初始状态为PENDING(1)，对应的JobManager任务为RUNNING
        preprocess_job_id_1 = "019a5d88-2a83-786c-bca8-e5ad25296bb9"
        db.execute(f"""
            INSERT INTO preprocess_job (
                id, name, description, job_description, creator_id, organization_id, project_id, cluster_id,
                dataset_id, version_id, target_version_id,
                category, format, purpose,
                status, job_status, preprocess_msg,
                started_at, completed_at,
                computing_quota_item, queue_id,
                input_size_bytes, total_size_bytes,
                created_at, updated_at
            )
            VALUES (
                '{preprocess_job_id_1}',
                'preprocess-job-failover-1',
                'Preprocess job for failover test 1',
                'This is a preprocess job for failover testing',
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                '00000000-0000-0000-0000-000000000000',
                '{dataset_id}',
                '{version_id}',
                '{target_version_id_running}',
                'SFT',
                'ALPACA_FT',
                'ANNOTATED',
                1,  -- Pending (待同步为Running)
                1,  -- job_status also Pending
                '',
                NULL,
                NULL,
                '{{
                    "computing_resource_spec": {{
                        "machine_model": "A100-2",
                        "accelerator_count": 1,
                        "cpu_cores": 1,
                        "host_mem_mib": 4096
                    }},
                    "replica": 1,
                    "priority": "high"
                }}'::jsonb,
                '7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3',
                1024000,
                2048000,
                NOW(),
                NOW()
            )
        """, False)

        # 创建预处理任务2 - 初始状态为PENDING(1)，对应的JobManager任务为SUCCEEDED
        preprocess_job_id_2 = "019b3a3d-4355-7ad4-9f8e-dd29c848d75f"
        db.execute(f"""
            INSERT INTO preprocess_job (
                id, name, description, job_description, creator_id, organization_id, project_id, cluster_id,
                dataset_id, version_id, target_version_id,
                category, format, purpose,
                status, job_status, preprocess_msg,
                started_at, completed_at,
                computing_quota_item, queue_id,
                input_size_bytes, total_size_bytes,
                created_at, updated_at
            )
            VALUES (
                '{preprocess_job_id_2}',
                'preprocess-job-failover-2',
                'Preprocess job for failover test 2',
                'This is a preprocess job for failover testing',
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                '00000000-0000-0000-0000-000000000000',
                '{dataset_id}',
                '{version_id}',
                '{target_version_id_succeeded}',
                'SFT',
                'ALPACA_FT',
                'ANNOTATED',
                1,  -- Pending (待同步为Succeed)
                1,  -- job_status also Pending
                '',
                NULL,
                NULL,
                '{{
                    "computing_resource_spec": {{
                        "machine_model": "A100-2",
                        "accelerator_count": 1,
                        "cpu_cores": 1,
                        "host_mem_mib": 4096
                    }},
                    "replica": 1,
                    "priority": "high"
                }}'::jsonb,
                '7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3',
                1024000,
                8192000,
                NOW(),
                NOW()
            )
        """, False)

        print(f"创建预处理任务1 ID: {preprocess_job_id_1}, 初始状态: Pending")
        print(f"创建预处理任务2 ID: {preprocess_job_id_2}, 初始状态: Pending")

        # 创建预处理任务3 - 对应PREPROCESS_COMPLETE状态的版本
        preprocess_job_id_3 = "019b3a3d-4355-7ad4-9f8e-dd29c848d760"
        db.execute(f"""
            INSERT INTO preprocess_job (
                id, name, description, job_description, creator_id, organization_id, project_id, cluster_id,
                dataset_id, version_id, target_version_id,
                category, format, purpose,
                status, job_status, preprocess_msg,
                started_at, completed_at,
                computing_quota_item, queue_id,
                input_size_bytes, total_size_bytes,
                created_at, updated_at
            )
            VALUES (
                '{preprocess_job_id_3}',
                'preprocess-job-failover-3',
                'Preprocess job for failover test 3',
                'This is a preprocess job for failover testing',
                9,
                '{ORG_ID}',
                '{PROJECT_ID}',
                '00000000-0000-0000-0000-000000000000',
                '{dataset_id}',
                '{version_id}',
                '{target_version_id_preprocess_complete}',
                'SFT',
                'ALPACA_FT',
                'ANNOTATED',
                2,  -- Succeed
                2,  -- job_status Succeed
                '',
                NOW() - INTERVAL '{FAILOVER_TIMEOUT_MINUTES + 10} minutes',
                NOW() - INTERVAL '{FAILOVER_TIMEOUT_MINUTES + 5} minutes',
                '{{
                    "computing_resource_spec": {{
                        "machine_model": "A100-2",
                        "accelerator_count": 1,
                        "cpu_cores": 1,
                        "host_mem_mib": 4096
                    }},
                    "replica": 1,
                    "priority": "high"
                }}'::jsonb,
                '7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3',
                1024000,
                16384000,
                NOW() - INTERVAL '{FAILOVER_TIMEOUT_MINUTES + 15} minutes',
                NOW() - INTERVAL '{FAILOVER_TIMEOUT_MINUTES + 5} minutes'
            )
        """, False)
        print(f"创建预处理任务3 ID: {preprocess_job_id_3}, 对应版本状态: PREPROCESS_COMPLETE")


        # 5. Restart PlatformCenter to trigger SyncStartupJobs
        print("Restarting PlatformCenter to trigger failover...")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Wait for services to be ready
        wait_for_services(platformcenter)

        client = platformcenter.client(endpoint="restful")

        # Wait for failover to complete by polling job status
        # Failover will sync job status from Init(0) to expected status (Pending/Running)
        print("Waiting for failover to update job status...")
        max_wait = 60  # Maximum wait time: 60 seconds
        poll_interval = 2  # Check every 2 seconds
        waited = 0
        new_status = "Init"

        while waited < max_wait:
            status, _, res_body = client.get(f"/api/v2/datasets/preprocessing/{job_id}", headers=headers)
            new_status = res_body.preprocess_job_list_item.status
            print(f"Job {job_id} status after {waited}s: {new_status}")

            if new_status != "Init":
                print(f"✓ Failover completed! Status changed from Init to {new_status} after {waited}s")
                break

            time.sleep(poll_interval)
            waited += poll_interval

        # 6. Verify status is updated back to Pending/Running
        print(f"Job {job_id} final status after failover: {new_status}")
        assert new_status != "Init"
        assert new_status == current_status

        # 验证预处理任务1的状态已更新为Running
        status, _, res_body = client.get(
            f"/api/v2/datasets/preprocessing/{preprocess_job_id_1}", headers=headers
        )
        print(f"获取预处理任务1详情结果: {res_body}")
        assert status == 200
        assert res_body.preprocess_job_list_item.preprocess_id == preprocess_job_id_1
        assert res_body.preprocess_job_list_item.status == 'Running', f"任务1状态应该是Running，实际为: {res_body.preprocess_job_list_item.status}"
        print(f"✓ 预处理任务1状态已成功更新为Running")

        # 验证预处理任务2的状态已更新为Succeed
        status, _, res_body = client.get(
            f"/api/v2/datasets/preprocessing/{preprocess_job_id_2}", headers=headers
        )
        print(f"获取预处理任务2详情结果: {res_body}")
        assert status == 200
        assert res_body.preprocess_job_list_item.preprocess_id == preprocess_job_id_2
        assert res_body.preprocess_job_list_item.status == 'Succeed', f"任务2状态应该是Succeed，实际为: {res_body.preprocess_job_list_item.status}"
        assert res_body.preprocess_job_list_item.completed_at is not None, "任务2应该有完成时间"
        print(f"✓ 预处理任务2状态已成功更新为Succeed")

        # 验证目标版本2的状态已更新为AVAILABLE（因为Job已Succeeded）
        db_result = db.execute(f"SELECT status FROM dataset_version WHERE id = '{target_version_id_succeeded}'")
        assert len(db_result) > 0, "目标版本2应该存在"
        version2_state = db_result[0][0]
        assert version2_state == 'AVAILABLE', f"目标版本2状态应为AVAILABLE，实际为: {version2_state}"
        print(f"✓ 目标版本2状态已正确更新为AVAILABLE")

        # 验证目标版本3的状态已更新为AVAILABLE（通过resumeTimeoutPreprocessCompleteVersions恢复）
        db_result = db.execute(f"SELECT status FROM dataset_version WHERE id = '{target_version_id_preprocess_complete}'")
        assert len(db_result) > 0, "目标版本3应该存在"
        version3_state = db_result[0][0]
        assert version3_state == 'AVAILABLE', f"目标版本3状态应为AVAILABLE，实际为: {version3_state}"
        print(f"✓ 目标版本3状态已正确更新为AVAILABLE")

        print("\n✓✓✓ 预处理任务故障转移测试通过！状态同步正确！")
