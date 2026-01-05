import uuid

import pytest
import time
from test.localfvt.utils import header

class TestQuotaGrpcManager:

    @pytest.mark.smoke
    def test_quota_create(self, ctx):
        """ quota Manager grpc service verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        db = ctx.pgsql_database("PlatformPgsqlDB")
        db.execute("INSERT INTO images (id, name, tag, description,type, size, used_for, source_type, status,"
                   "creator_id, owner_id, owner_type, project_id, organization_id, cluster_id, source_from, fqin, "
                   "created_at, updated_at) VALUES( '8f0e783d-d23f-4ee6-93fc-7425a47210c7','user8-experiment-nlp',"
                   "'r0.1','用户testuser-8的实验性NLP训练镜像，包含Gaudi2加速库', 2, 7345621890, B'0000000000010100', 2, 1, "
                   "10, '5', 1, 'a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7', 'f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6', "
                   "'00000000-0000-0000-0000-000000000001', "
                   "'workspace://users/10/builds/finetune-runtime', "
                   "'registry.org2.local/users/testuser-8/experiment-nlp:r0.2',"
                   "'2025-09-12T12:00:00+00:00'::TIMESTAMPTZ,"
                   "'2025-09-18T08:30:00+00:00'::TIMESTAMPTZ);", fetch=False)# user_id =5 的用户并不在该项目(组织2下的项目B)下

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2

        request = quota_pb2.CreateQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001)
            ),
            entity_quota=quota_pb2.EntityQuota(
                quota_info=quota_meta_pb2.QuotaInfo(
                    computing_quota_item_list=[
                        quota_meta_pb2.ComputingQuotaRequestItem(
                            resource_spec=quota_meta_pb2.ComputingResourceSpec(
                                machine_model="A100-1",
                                accelerator_count=1000,
                                cpu_cores=2000,
                                host_mem_mib=2048,
                            ),
                            priority="high"
                        ),
                        quota_meta_pb2.ComputingQuotaRequestItem(
                            resource_spec=quota_meta_pb2.ComputingResourceSpec(
                                machine_model="A100-1",
                                accelerator_count=3000,
                                cpu_cores=4000,
                                host_mem_mib=6144,
                            ),
                            priority="guaranteed"
                        )
                    ],
                    storage_quota=quota_meta_pb2.StorageQuota(
                        development_quota=quota_meta_pb2.StorageQuotaMeta(
                            total_quota=100,
                            share_quota=50
                        ),
                        asset_quota=quota_meta_pb2.StorageQuotaMeta(
                            total_quota=100,
                            share_quota=50
                        )
                    )
                ),
                entity_type="platform",
                entity_id= str(uuid.uuid4()),
            )
        )
        request.header.token = header.get_token("admin", "admin")
        response = client.CreateQuota(request)
        assert len(response.id) > 0, str(response)

    @pytest.mark.smoke
    def test_quota_precheck(self, ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        request = quota_manager_pb2.PreCheckQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001)
            ),
            job_quota_detail= quota_meta_pb2.JobQuotaRequestDetail(
                queue_id="c3d4e5f6-a7b8-4901-cdef-345678901234", #queue111
                priority="high",
                quota_items=[
                    quota_meta_pb2.ComputingQuotaItem(
                        computing_resource_spec=quota_meta_pb2.ComputingResourceSpec(
                            machine_model="A100-1",
                            accelerator_count=8,
                            cpu_cores=200,
                            host_mem_mib=1500,
                        ),
                        replica=1,
                    )
                ],
            ),
        )
        request.header.token = header.get_token("admin", "admin")
        response = client.PreCheckJobQuota(request)
        assert getattr(response, "pass") is True, str(response)

        request = quota_manager_pb2.PreCheckQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001)
            ),
            job_quota_detail= quota_meta_pb2.JobQuotaRequestDetail(
                queue_id="c3d4e5f6-a7b8-4901-cdef-345678901234", #queue111
                quota_items=[
                    quota_meta_pb2.ComputingQuotaItem(
                        computing_resource_spec=quota_meta_pb2.ComputingResourceSpec(
                            machine_model="A100-1",
                            accelerator_count=8,
                            cpu_cores=200,
                            host_mem_mib=1500,
                        ),
                        replica=1,
                        priority="high",
                    )
                ],
            ),
        )
        request.header.token = header.get_token("admin", "admin")
        response = client.PreCheckJobQuota(request)
        assert getattr(response, "pass") is True, str(response)

        request = quota_manager_pb2.PreCheckQuotaRequest(
            header=header_pb2.Header(
                token=header.get_token("admin", "admin")
            ),
            job_quota_detail= quota_meta_pb2.JobQuotaRequestDetail(
                queue_id="c3d4e5f6-a7b8-4901-cdef-345678901234", #queue111
                quota_items=[
                    quota_meta_pb2.ComputingQuotaItem(
                        computing_resource_spec=quota_meta_pb2.ComputingResourceSpec(
                            machine_model="A100-1",
                            accelerator_count=8,
                            cpu_cores=200,
                            host_mem_mib=1500,
                        ),
                        replica=1,
                        priority="high",
                    ),
                    quota_meta_pb2.ComputingQuotaItem(
                        computing_resource_spec=quota_meta_pb2.ComputingResourceSpec(
                            machine_model="A100-1",
                            accelerator_count=8,
                            cpu_cores=200,
                            host_mem_mib=1500,
                        ),
                        replica=1,
                        priority="high",
                    )
                ],
            ),
        )
        response = client.PreCheckJobQuota(request)
        assert getattr(response, "pass") is False, str(response)


    @pytest.mark.smoke
    def test_put_job_quota(self, ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        request = quota_manager_pb2.JobQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001)
            ),
            job_quota_detail_list=[
                quota_meta_pb2.JobQuotaRequestDetail(
                    job_id= str(uuid.uuid4()),
                    queue_id="c3d4e5f6-a7b8-4901-cdef-345678901234", #queue111,
                    priority="high",
                    quota_items=[
                        quota_meta_pb2.ComputingQuotaItem(
                            computing_resource_spec=quota_meta_pb2.ComputingResourceSpec(
                                machine_model="A100-1",
                                accelerator_count=8,
                                cpu_cores=200,
                                host_mem_mib=1500,
                            ),
                            replica=1,
                        )
                    ],
                    storage_quota_usages=quota_meta_pb2.StorageQuotaUsage(
                        user_info=quota_meta_pb2.UserStorageInfo(
                            user_id=5,
                            project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012",
                        ),
                        asset_type="data",
                        asset_id=str(uuid.uuid4()),
                        usage_bytes=200,
                    )
                )
            ]
        )
        request.header.token = header.get_token("admin", "admin")
        response = client.PutJobQuota(request)
        assert len(response.items) == 1, str(response)
        assert response.items[0].result == quota_manager_pb2.Result.SUCCESS, str(response)

        request.job_quota_detail_list[0].priority = "medium"
        response = client.PutJobQuota(request)
        assert len(response.items) == 1, str(response)
        assert response.items[0].result == quota_manager_pb2.Result.SUCCESS, str(response)

        request.job_quota_detail_list[0].priority = "low"
        request.job_quota_detail_list[0].quota_items[0].replica = 5
        response = client.PutJobQuota(request)
        assert len(response.items) == 1, str(response)
        assert response.items[0].result == quota_manager_pb2.Result.PRECHECK_FAILED, str(response)

        request.job_quota_detail_list[0].job_id = str(uuid.uuid4())
        request.job_quota_detail_list[0].quota_items[0].replica = 3
        response = client.PutJobQuota(request)
        assert len(response.items) == 1, str(response)
        assert response.items[0].result == quota_manager_pb2.Result.FAILED, str(response)

        request.job_quota_detail_list[0].quota_items[0].replica = 2
        response = client.PutJobQuota(request)
        assert len(response.items) == 1, str(response)
        assert response.items[0].result == quota_manager_pb2.Result.SUCCESS, str(response)

    @pytest.mark.smoke
    def test_update_physical_machine(self, ctx):
        # 创建一个grpc的客户端
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_pb2
        import aipilot.v2.common.header_pb2 as header_pb2

        # 数据库中插入一条pysical_machine的数据
        db = ctx.pgsql_database("PlatformPgsqlDB")
        db.execute("insert into physical_machine ( cluster_id, creator_id, machine_model, cpu_cores_limit, host_mem_mib_limit, accelerator_count)"
                   " values ('e0f58273-ff1f-48a8-afce-682f08037c7d',1001,'A100', 220, 1900, 8)", False)

        request = quota_pb2.UpdatePhysicalMachineModelRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001)
            ),
            physical_machine_model_list=[
                quota_pb2.UpdatePhysicalMachineDetail(
                    machine_model="A100",
                    machine_count=3,
                )
            ]
        )
        request.header.token = header.get_token("admin", "admin")
        response = client.UpdatePhysicalMachineModel(request)
        # 如何成功执行，返回*emptypb.Empty，所以这里判断返回的类型是否为Empty
        assert type(response).__name__ == 'Empty', str(response)

    @pytest.mark.smoke
    def test_update_quota(self, ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        grpc_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        # get entity quota
        client = platformcenter.client(endpoint="restful")

        queue_id = "c3d4e5f6-a7b8-4901-cdef-345678901234"

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get(f"/api/v2/quota?entity_type=queue&entity_id={queue_id}", headers=basic_auth_header)
        assert status == 200
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["high"].accelerator_count == 8
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["guaranteed"].accelerator_count == 16
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["nonguaranteed"].accelerator_count == 8


        # update project quota
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_center_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        request = quota_center_pb2.UpdateComputingQuotaRequest(
            entity_type="queue",
            entity_id=queue_id,
            computing_quota_items=[
                quota_meta_pb2.ComputingQuotaRequestItem(
                    resource_spec=quota_meta_pb2.ComputingResourceSpec(
                        machine_model="A100-1",
                        accelerator_count=8,
                        cpu_cores=240,
                        host_mem_mib=64000,
                    ),
                    priority="high"
                ),
                quota_meta_pb2.ComputingQuotaRequestItem(
                    resource_spec=quota_meta_pb2.ComputingResourceSpec(
                        machine_model="A100-1",
                        accelerator_count=8,
                        cpu_cores=240,
                        host_mem_mib=64000,
                    ),
                    priority="guaranteed"
                ),
                quota_meta_pb2.ComputingQuotaRequestItem(
                    resource_spec=quota_meta_pb2.ComputingResourceSpec(
                        machine_model="A100-1",
                        accelerator_count=8,
                        cpu_cores=240,
                        host_mem_mib=64000,
                    ),
                    priority="nonguaranteed"
                ),
            ]
        )
        request.header.token = header.get_token("admin", "admin")
        response = grpc_client.UpdateComputingQuota(request)
        assert response.id == queue_id, str(response)

        status, _, res_body = client.get(f"/api/v2/quota?entity_type=queue&entity_id={queue_id}", headers=basic_auth_header)
        assert status == 200
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["high"].accelerator_count == 8
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["guaranteed"].accelerator_count == 8
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["nonguaranteed"].accelerator_count == 8

    @pytest.mark.smoke
    def test_get_available_quota(self, ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        grpc_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_center_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        request =quota_center_pb2.GetQuotaRequest(
            entity_type="platform",
        )
        request.header.token = header.get_token("admin", "admin")
        response = grpc_client.GetAvailableQuota(request)
        assert response.computing_quota_map["V100-1"].priority_quota_map["high"].accelerator_count ==0
        assert response.computing_quota_map["V100-1"].priority_quota_map["guaranteed"].accelerator_count ==0
        assert response.computing_quota_map["V100-1"].priority_quota_map["nonguaranteed"].accelerator_count ==0
        assert response.computing_quota_map["V100-1"].accelerator_package.machine_model =="V100-1"
        assert response.computing_quota_map["V100-1"].accelerator_package.accelerator_count ==1
        assert response.computing_quota_map["V100-1"].accelerator_package.cpu_cores ==15
        assert response.computing_quota_map["V100-1"].accelerator_package.host_mem_mib ==4096

        assert response.computing_quota_map["A100-1"].priority_quota_map["high"].accelerator_count ==8
        assert response.computing_quota_map["A100-1"].priority_quota_map["guaranteed"].accelerator_count ==8
        assert response.computing_quota_map["A100-1"].priority_quota_map["nonguaranteed"].accelerator_count ==0
        assert response.computing_quota_map["A100-1"].accelerator_package.machine_model =="A100-1"
        assert response.computing_quota_map["A100-1"].accelerator_package.accelerator_count ==1
        assert response.computing_quota_map["A100-1"].accelerator_package.cpu_cores ==30
        assert response.computing_quota_map["A100-1"].accelerator_package.host_mem_mib ==8192

        assert response.computing_quota_map["A100-2"].priority_quota_map["high"].accelerator_count ==0
        assert response.computing_quota_map["A100-2"].priority_quota_map["guaranteed"].accelerator_count ==0
        assert response.computing_quota_map["A100-2"].priority_quota_map["nonguaranteed"].accelerator_count ==0
        assert response.computing_quota_map["A100-2"].accelerator_package.machine_model =="A100-2"
        assert response.computing_quota_map["A100-2"].accelerator_package.accelerator_count ==1
        assert response.computing_quota_map["A100-2"].accelerator_package.cpu_cores ==60
        assert response.computing_quota_map["A100-2"].accelerator_package.host_mem_mib ==16384

        assert response.storage_quota.development_quota.total_quota ==1000
        assert response.storage_quota.asset_quota.total_quota ==1000

        # update platform storage quota
        update_storage_request = quota_center_pb2.UpdateStorageQuotaRequest(
            entity_type="platform",
            storage_quota=quota_meta_pb2.StorageQuota(
                development_quota=quota_meta_pb2.StorageQuotaMeta(
                    total_quota=6000,
                    share_quota=1200,
                ),
                asset_quota=quota_meta_pb2.StorageQuotaMeta(
                    total_quota=11000,
                    share_quota=2200,
                )
            )
        )
        update_storage_request.header.token = header.get_token("admin", "admin")
        update_storage_response =grpc_client.UpdateStorageQuota(update_storage_request)
        assert update_storage_response.id is not None, str(update_storage_response)

        # 验证是否调整成功
        request.header.token = header.get_token("admin", "admin")
        response = grpc_client.GetAvailableQuota(request)
        assert response.storage_quota.development_quota.total_quota == 800
        assert response.storage_quota.asset_quota.total_quota == 800


    @pytest.mark.smoke
    def test_user_storage_quota(self, ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        grpc_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        client = platformcenter.client(endpoint="restful")

        project_id = "b2c3d4e5-f6a7-4891-bcde-f23456789012"

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_center_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        # 查询用户的存储配额
        project_id2 = "f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        request = quota_manager_pb2.ListStorageQuotaRequest(
            user_storage_info_list=[
                quota_meta_pb2.UserStorageInfo(
                    user_id=5,
                    project_id=project_id,
                ),
                quota_meta_pb2.UserStorageInfo(
                    user_id=6,
                    project_id=project_id,
                ),
                quota_meta_pb2.UserStorageInfo(
                    user_id=7,
                    project_id=project_id,
                ),
                quota_meta_pb2.UserStorageInfo(
                    user_id=6,
                    project_id=project_id2,
                ),
            ]
        )
        request.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListUserStorageQuota(request)
        assert len(response.storage_quota_map[project_id].user_storage_quota_map) == 3
        assert len(response.storage_quota_map[project_id2].user_storage_quota_map) == 1
        assert response.storage_quota_map[project_id].user_storage_quota_map[5].development_storage_quota_gib== 100
        assert response.storage_quota_map[project_id].user_storage_quota_map[5].asset_storage_quota_gib== 200
        assert response.storage_quota_map[project_id].user_storage_quota_map[6].development_storage_quota_gib== 100
        assert response.storage_quota_map[project_id].user_storage_quota_map[6].asset_storage_quota_gib== 200
        assert response.storage_quota_map[project_id].user_storage_quota_map[7].development_storage_quota_gib== 100
        assert response.storage_quota_map[project_id].user_storage_quota_map[7].asset_storage_quota_gib== 200
        assert response.storage_quota_map[project_id2].user_storage_quota_map[6].development_storage_quota_gib== 100
        assert response.storage_quota_map[project_id2].user_storage_quota_map[6].asset_storage_quota_gib== 200
        #支持同一个用户在不同项目下不同的存储配额的查询

        # modify the user storage quota
        update_request = {
            "user_storage_quota":{
                "user_id": 5,
                "project_id": project_id,
                "development_storage_quota_gib": 50,
                "asset_storage_quota_gib": 100,
            }
        }

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body =client.post("/api/v2/storage_quota", update_request, headers=basic_auth_header)
        assert status == 200, str(res_body)

        # 验证是否修改成功
        request = quota_manager_pb2.ListStorageQuotaRequest(
            user_storage_info_list=[
                quota_meta_pb2.UserStorageInfo(
                    user_id=5,
                    project_id=project_id,
                ),
            ]
        )
        request.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListUserStorageQuota(request)
        assert len(response.storage_quota_map[project_id].user_storage_quota_map) == 1
        assert response.storage_quota_map[project_id].user_storage_quota_map[5].development_storage_quota_gib== 50
        assert response.storage_quota_map[project_id].user_storage_quota_map[5].asset_storage_quota_gib== 100


        # modify the user 6 storage quota in project1
        update_request = {
            "user_storage_quota":{
                "user_id": 6,
                "project_id": project_id,
                "development_storage_quota_gib": 50,
                "asset_storage_quota_gib": 100,
            }
        }

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body =client.post("/api/v2/storage_quota", update_request, headers=basic_auth_header)
        assert status == 200, str(res_body)

        # 验证是否修改成功
        list_request = quota_manager_pb2.ListStorageQuotaRequest(
            header=header_pb2.Header(
                token=header.get_token("admin", "admin")
            ),
            user_storage_info_list=[
                quota_meta_pb2.UserStorageInfo(
                    user_id=6,
                    project_id=project_id,
                ),
                quota_meta_pb2.UserStorageInfo(
                    user_id=6,
                    project_id=project_id2,
                ),
            ]
        )
        response = grpc_client.ListUserStorageQuota(list_request)
        assert len(response.storage_quota_map[project_id].user_storage_quota_map) == 1
        assert response.storage_quota_map[project_id].user_storage_quota_map[6].development_storage_quota_gib== 50
        assert response.storage_quota_map[project_id].user_storage_quota_map[6].asset_storage_quota_gib== 100
        assert response.storage_quota_map[project_id2].user_storage_quota_map[6].development_storage_quota_gib== 100
        assert response.storage_quota_map[project_id2].user_storage_quota_map[6].asset_storage_quota_gib== 200

        # put storage quota usage
        put_request = quota_manager_pb2.StorageQuotaUsageRequest(
            storage_quota_usage_list =[
                quota_meta_pb2.StorageQuotaUsage(
                    user_info=quota_meta_pb2.UserStorageInfo(
                        user_id=5,
                        project_id=project_id,
                    ),
                    asset_type="data",
                    asset_id=str(uuid.uuid4()),
                    usage_bytes=50 * 1024 *1024 * 1024,
                ),
                quota_meta_pb2.StorageQuotaUsage(
                    user_info=quota_meta_pb2.UserStorageInfo(
                        user_id=5,
                        project_id=project_id,
                    ),
                    asset_type="image",
                    asset_id=str(uuid.uuid4()),
                    usage_bytes=50* 1024 *1024 * 1024,
                ),
                quota_meta_pb2.StorageQuotaUsage(
                    user_info=quota_meta_pb2.UserStorageInfo(
                        user_id=5,
                        project_id=project_id,
                    ),
                    asset_type="model",
                    asset_id=str(uuid.uuid4()),
                    usage_bytes=50* 1024 *1024 * 1024,
                ),
            ]
        )
        put_request.header.token = header.get_token("admin", "admin")
        response = grpc_client.PutStorageQuotaUsage(put_request)
        assert len(response.items) == 3, str(response)
        assert getattr(response.items[0], "pass") is True
        assert getattr(response.items[1], "pass") is False # image init data used 14336000
        assert getattr(response.items[2], "pass") is False

        # delete quota
        delete_request = quota_manager_pb2.DeleteQuotaRequest(
            user_info=quota_manager_pb2.DeleteUserStorageInfo(
                user_id=5,
                project_id=project_id,
            ),
            entity_type = "user",
            organization_id="a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            delete_computing_quota = True,
            delete_storage_quota = True,
        )
        delete_request.header.token = header.get_token("admin", "admin")
        response = grpc_client.DeleteQuota(delete_request)
        assert type(response).__name__ == 'Empty', str(response)

        delete_request = quota_manager_pb2.DeleteQuotaRequest(
            header=header_pb2.Header(
                token=header.get_token("admin", "admin")
            ),
            user_info=quota_manager_pb2.DeleteUserStorageInfo(
                user_id=1,
                project_id=project_id,
            ),
            entity_type = "user",
            organization_id="a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            delete_computing_quota = True,
            delete_storage_quota = True,
        )
        response = grpc_client.DeleteQuota(delete_request)
        assert type(response).__name__ == 'Empty', str(response)

        # 查询该用户的存储配额
        time.sleep(2)
        request.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListUserStorageQuota(request)
        assert len(response.storage_quota_map) == 0

        # 删除组织下的用户
        request1 = quota_manager_pb2.ListStorageQuotaRequest(
            user_storage_info_list=[
                quota_meta_pb2.UserStorageInfo(
                    user_id=10,
                    project_id="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
                ),
            ]
        )
        request1.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListUserStorageQuota(request1)
        assert len(response.storage_quota_map) == 1
        request2 = quota_manager_pb2.ListStorageQuotaRequest(
            user_storage_info_list=[
                quota_meta_pb2.UserStorageInfo(
                    user_id=10,
                    project_id="a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7",
                ),
            ]
        )
        request2.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListUserStorageQuota(request2)
        assert len(response.storage_quota_map) == 1


        delete_request = quota_manager_pb2.DeleteQuotaRequest(
            user_info=quota_manager_pb2.DeleteUserStorageInfo(
                user_id=10,
                organization_id="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
            ),
            entity_type = "user",
            delete_computing_quota = True,
            delete_storage_quota = True,
        )
        delete_request.header.token = header.get_token("admin", "admin")
        response = grpc_client.DeleteQuota(delete_request)
        assert type(response).__name__ == 'Empty', str(response)
        time.sleep(2)
        request1.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListUserStorageQuota(request1)
        assert len(response.storage_quota_map) == 0
        request2.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListUserStorageQuota(request2)
        assert len(response.storage_quota_map) == 0


        # list quota tree
        list_request = quota_center_pb2.GetQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(
                    id=1
                )
            )
        )
        list_request.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListQuotaTree(list_request)
        assert response.entity_type == "platform"
        assert len(response.children) == 2
        assert response.quota.computing_quota_map["V100-1"].accelerator_package.machine_model == "V100-1"
        assert response.quota.computing_quota_map["V100-1"].priority_quota_map["high"].accelerator_count == 12
        assert response.quota.computing_quota_map["V100-1"].priority_quota_map["guaranteed"].accelerator_count == 24
        assert response.quota.computing_quota_map["V100-1"].priority_quota_map["nonguaranteed"].accelerator_count == 12
        assert response.quota.computing_quota_map["A100-1"].accelerator_package.machine_model == "A100-1"
        assert response.quota.computing_quota_map["A100-1"].priority_quota_map["high"].accelerator_count == 16
        assert response.quota.computing_quota_map["A100-1"].priority_quota_map["guaranteed"].accelerator_count == 24
        assert response.quota.computing_quota_map["A100-1"].priority_quota_map["nonguaranteed"].accelerator_count == 8
        assert response.quota.computing_quota_map["A100-2"].accelerator_package.machine_model == "A100-2"
        assert response.quota.computing_quota_map["A100-2"].priority_quota_map["high"].accelerator_count == 8
        assert response.quota.computing_quota_map["A100-2"].priority_quota_map["guaranteed"].accelerator_count == 16
        assert response.quota.computing_quota_map["A100-2"].priority_quota_map["nonguaranteed"].accelerator_count == 8
        assert response.quota.storage_quota.development_quota.total_quota == 6000
        assert response.quota.storage_quota.asset_quota.total_quota == 11000
        assert response.quota.storage_quota.development_quota.share_quota == 1000
        assert response.quota.storage_quota.asset_quota.share_quota == 2000
        org1 = response.children[0]
        assert org1.entity_type == "organization"
        assert len(org1.children) == 2
        assert org1.entity_name == "组织1" or org1.entity_name == "组织2" # 顺序不确定
        assert org1.entity_status == "active"
        org2 = response.children[1]
        assert org2.entity_type == "organization"
        assert org2.entity_name == "组织1" or org2.entity_name == "组织2" # 顺序不确定
        assert org2.entity_status == "active"
        assert len(org2.children) == 2
        proj1 = org1.children[0]
        assert proj1.entity_type == "project"
        assert proj1.entity_name == "项目A" or proj1.entity_name == "项目B" # 顺序不确定
        assert proj1.entity_status == "active"
        assert len(proj1.children) == 0
        # 如果参数不为空，则返回两层的数据
        list_request2 = quota_center_pb2.GetQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(
                    id=1
                )
            ),
            entity_type="platform",
        )
        list_request2.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListQuotaTree(list_request2)
        assert response.entity_type == "platform"
        assert len(response.children) == 2
        assert len(response.children[0].children) == 0
        assert len(response.children[1].children) == 0

        list_request3 = quota_center_pb2.GetQuotaRequest(
            entity_type="organization",
            entity_id="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        )
        list_request3.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListQuotaTree(list_request3)
        assert response.entity_type == "organization"
        assert len(response.children) == 2

        # 组织管理员
        list_request3 = quota_center_pb2.GetQuotaRequest()
        list_request3.header.token = header.get_token("testuser-1", "testuser-1")
        response = grpc_client.ListQuotaTree(list_request3)
        assert response.entity_type == "platform"
        assert len(response.children) == 1
        assert str(response.quota) == ""
        assert response.children[0].entity_type == "organization"
        assert response.children[0].entity_id == "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        assert str(response.children[0].quota) != ""
        assert len(response.children[0].children) == 2
        # 项目管理员
        list_request3 = quota_center_pb2.GetQuotaRequest()
        list_request3.header.token = header.get_token("testuser-6", "testuser-6")
        response = grpc_client.ListQuotaTree(list_request3)
        assert response.entity_type == "platform"
        assert len(response.children) == 1
        assert str(response.quota) == ""
        assert response.children[0].entity_type == "organization"
        assert response.children[0].entity_id == "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        assert str(response.children[0].quota) == ""
        assert len(response.children[0].children) == 1
        assert response.children[0].children[0].entity_type == "project"
        assert response.children[0].children[0].entity_id == "f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        assert str(response.children[0].children[0].quota) != ""


        # delete quota 只删除计算配额，保留存储配额
        delete_request = quota_manager_pb2.DeleteQuotaRequest(
            entity_id=project_id,
            entity_type = "project",
            organization_id="a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            delete_computing_quota = True,
            delete_storage_quota = False,
        )
        delete_request.header.token = header.get_token("admin", "admin")
        response = grpc_client.DeleteQuota(delete_request)
        assert type(response).__name__ == 'Empty', str(response)
        # 查询获取已删除项目的存储配额
        list_request3 = quota_center_pb2.GetQuotaRequest(
            entity_type="organization",
            entity_id="a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            include_deleting=True
        )
        list_request3.header.token = header.get_token("admin", "admin")
        while True:
            response = grpc_client.ListQuotaTree(list_request3)
            if response.entity_type == "organization" and len(response.children) == 2:
                break
            time.sleep(1)
        for proj in response.children[0].children:
            if proj.entity_id == project_id:
                assert proj.quota.storage_quota.development_quota.total_quota == 300
                assert proj.quota.storage_quota.asset_quota.total_quota == 600
                assert str(proj.quota.computing_quota_map) == ""

        list_request3 = quota_center_pb2.GetQuotaRequest(
            entity_type="organization",
            entity_id="a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            include_deleting=False #不包含哪些被删除的存储数据
        )
        list_request3.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListQuotaTree(list_request3)
        assert response.entity_type == "organization"
        assert len(response.children) == 1 # 被删除的项目不会返回

        # delete quota 计算配额已删除，只删除存储配额
        delete_request = quota_manager_pb2.DeleteQuotaRequest(
            entity_id=project_id,
            entity_type = "project",
            organization_id="a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            delete_computing_quota = False,
            delete_storage_quota = True,
        )
        delete_request.header.token = header.get_token("admin", "admin")
        response = grpc_client.DeleteQuota(delete_request)
        assert type(response).__name__ == 'Empty', str(response)
        list_request3 = quota_center_pb2.GetQuotaRequest(
            entity_type="organization",
            entity_id="a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            include_deleting=True
        )
        list_request3.header.token = header.get_token("admin", "admin")
        while True:
            response = grpc_client.ListQuotaTree(list_request3)
            if response.entity_type == "organization" and len(response.children) == 1:
                break
            time.sleep(1)

    @pytest.mark.smoke
    def test_list_computing_quota(self,ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        grpc_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_center_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        request = quota_manager_pb2.ListComputingQuotaRequest(
            entity_ids=["c3d4e5f6-a7b8-4901-cdef-345678901234",
                        "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0",
                        "5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1",
                        "6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"]
        )
        request.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListComputingQuota(request)
        assert response is not None, str(response)
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"] is not None, str(response)
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map["A100-1"].priority_quota_map["high"].accelerator_count == 8
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map["A100-1"].priority_quota_map["high"].cpu_cores == 240
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map[
                   "A100-1"].priority_quota_map["high"].host_mem_mib == 65536
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map["A100-1"].priority_quota_map["guaranteed"].accelerator_count == 16
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map["A100-1"].priority_quota_map["guaranteed"].cpu_cores == 480
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map[
                   "A100-1"].priority_quota_map["guaranteed"].host_mem_mib == 131072
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map["A100-1"].priority_quota_map["nonguaranteed"].accelerator_count == 8
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map["A100-1"].priority_quota_map["nonguaranteed"].cpu_cores == 240
        assert response.entity_quota_map["c3d4e5f6-a7b8-4901-cdef-345678901234"].quota.computing_quota_map[
                   "A100-1"].priority_quota_map["nonguaranteed"].host_mem_mib == 65536

        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map["V100-1"].priority_quota_map["high"].accelerator_count == 8
        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map["V100-1"].priority_quota_map["high"].cpu_cores == 120
        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map[
                   "V100-1"].priority_quota_map["high"].host_mem_mib == 32768
        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map["V100-1"].priority_quota_map["guaranteed"].accelerator_count == 16
        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map["V100-1"].priority_quota_map["guaranteed"].cpu_cores == 240
        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map[
                   "V100-1"].priority_quota_map["guaranteed"].host_mem_mib == 65536
        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map["V100-1"].priority_quota_map["nonguaranteed"].accelerator_count == 8
        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map["V100-1"].priority_quota_map["nonguaranteed"].cpu_cores == 120
        assert response.entity_quota_map["4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0"].quota.computing_quota_map[
                   "V100-1"].priority_quota_map["nonguaranteed"].host_mem_mib == 32768

        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map["A100-2"].priority_quota_map["high"].accelerator_count == 4
        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map["A100-2"].priority_quota_map["high"].cpu_cores == 240
        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map[
                   "A100-2"].priority_quota_map["high"].host_mem_mib == 65536
        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map["A100-2"].priority_quota_map["guaranteed"].accelerator_count == 8
        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map["A100-2"].priority_quota_map["guaranteed"].cpu_cores == 480
        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map[
                   "A100-2"].priority_quota_map["guaranteed"].host_mem_mib == 131072
        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map["A100-2"].priority_quota_map["nonguaranteed"].accelerator_count == 4
        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map["A100-2"].priority_quota_map["nonguaranteed"].cpu_cores == 240
        assert response.entity_quota_map["5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"].quota.computing_quota_map[
                   "A100-2"].priority_quota_map["nonguaranteed"].host_mem_mib == 65536

        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["high"].accelerator_count == 0
        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["high"].cpu_cores == 0
        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["high"].host_mem_mib == 0
        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["guaranteed"].accelerator_count == 0
        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["guaranteed"].cpu_cores == 0
        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["guaranteed"].host_mem_mib == 0
        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["nonguaranteed"].accelerator_count == 0
        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["nonguaranteed"].cpu_cores == 0
        assert response.entity_quota_map["6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2"].quota.computing_quota_map["A100-2"].priority_quota_map["nonguaranteed"].host_mem_mib == 0

    @pytest.mark.smoke
    def test_list_queue_computing_quota(self,ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        grpc_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_center_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        project_id = "b2c3d4e5-f6a7-4891-bcde-f23456789012"

        request = quota_center_pb2.ListQueueComputingQuotaRequest(
            project_id=project_id,
        )
        request.header.token = header.get_token("admin", "admin")
        response = grpc_client.ListQueueComputingQuota(request)
        assert len(response.items) == 2, str(response)
        assert response.items[0].queue_name != ""
        assert response.items[0].queue_id != ""
        assert response.items[0].queue_status == "active"
        if response.items[0].queue_id == "c3d4e5f6-a7b8-4901-cdef-345678901234":
            assert response.items[0].computing_quota_map["A100-1"].priority_quota_map["high"].accelerator_count == 8
        else:
            assert response.items[0].computing_quota_map["V100-1"].priority_quota_map["high"].accelerator_count == 8

    @pytest.mark.smoke
    def test_get_user_storage_quota(self,ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        grpc_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_center_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        project_id = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        request = quota_center_pb2.GetUserStorageQuotaRequest(
            user_id=5,
            project_id=project_id,
        )
        request.header.token = header.get_token("testuser-3", "testuser-3")
        response = grpc_client.GetUserStorageUsage(request)
        assert response.quota.development_storage_quota_gib == 100
        assert response.quota.asset_storage_quota_gib == 200
        assert response.used.asset_storage_used_bytes == 17852341248

    @pytest.mark.smoke
    def test_delete_organization_quota(self,ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        grpc_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")
        client = platformcenter.client(endpoint="restful")

        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_center_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        organization_id = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        projet_id = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        # delete quota 只删除计算配额，保留存储配额
        delete_request = quota_manager_pb2.DeleteQuotaRequest(
            header=header_pb2.Header(
                token=header.get_token("admin", "admin")
            ),
            entity_id=organization_id,
            entity_type = "organization",
            delete_computing_quota = True,
            delete_storage_quota = True,
        )
        response = grpc_client.DeleteQuota(delete_request)
        assert type(response).__name__ == 'Empty', str(response)
        # 查询获取组织的存储配额
        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get(f"/api/v2/quota?entity_type=organization&entity_id={organization_id}",
                                         headers=basic_auth_header)
        assert status == 200, str(res_body)
        assert hasattr(res_body.quota, "computing_quota_map") == False
        assert hasattr(res_body.quota.storage_quota.development_quota, "total_quota") == False
        assert hasattr(res_body.quota.storage_quota.development_quota, "share_quota") == False
        assert hasattr(res_body.quota.storage_quota.asset_quota, "total_quota") == False
        assert hasattr(res_body.quota.storage_quota.asset_quota, "share_quota") == False

        status, _, res_body = client.get(f"/api/v2/quota?entity_type=project&entity_id={projet_id}",
                                         headers=basic_auth_header)
        assert status == 200, str(res_body)
        assert hasattr(res_body.quota, "computing_quota_map") == False
        assert hasattr(res_body.quota.storage_quota.development_quota, "total_quota") == False
        assert hasattr(res_body.quota.storage_quota.development_quota, "share_quota") == False
        assert hasattr(res_body.quota.storage_quota.asset_quota, "total_quota") == False
        assert hasattr(res_body.quota.storage_quota.asset_quota, "share_quota") == False

        status, _, res_body = client.get(f"/api/v2/quota?entity_type=project&entity_id=f6a7b8c9-d0e1-4f23-abcd-ef1234567890",
                                         headers=basic_auth_header)
        assert status == 200, str(res_body)
        assert hasattr(res_body.quota, "computing_quota_map") == False
        assert hasattr(res_body.quota.storage_quota.development_quota, "total_quota") == False
        assert hasattr(res_body.quota.storage_quota.development_quota, "share_quota") == False
        assert hasattr(res_body.quota.storage_quota.asset_quota, "total_quota") == False
        assert hasattr(res_body.quota.storage_quota.asset_quota, "share_quota") == False


