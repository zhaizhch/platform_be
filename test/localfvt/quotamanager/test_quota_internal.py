import uuid

import pytest
import time
from test.localfvt.utils import header

class TestQuotaGrpcManager:

    @pytest.mark.smoke
    def test_quota_create(self, ctx):
        """ quota Manager grpc service verify test """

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
                                machine_model="A100",
                                accelerator_count=1000,
                                cpu_cores=2000,
                                host_mem_mib=2048,
                            ),
                            priority="high"
                        ),
                        quota_meta_pb2.ComputingQuotaRequestItem(
                            resource_spec=quota_meta_pb2.ComputingResourceSpec(
                                machine_model="A100",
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


        response = client.CreateQuota(request)
        assert len(response.id) > 0, str(response)

    @pytest.mark.skip(reason="failover is not completed, there is no data in cache")
    def test_quota_precheck(self, ctx):
        #todo:待failover相关逻辑完成后，将skip修改为smoke，同时添加创建队列的逻辑
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        db = ctx.pgsql_database("PlatformPgsqlDB")
        db.execute("insert into physical_machine ( cluster_id, creator_id, machine_model, cpu_cores_limit, host_mem_mib_limit, accelerator_count)"
                   " values ('e0f58273-ff1f-48a8-afce-682f08037c7d',1001,'A100', 220, 1900, 8)", False)



        client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        request = quota_manager_pb2.PreCheckQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001)
            ),
            job_quota_detail= quota_meta_pb2.JobQuotaRequestDetail(
                sub_job_count=1,
                job_id= str(uuid.uuid4()),
                quota_id=str(uuid.uuid4()),
                priority="high",
                quota_items=[
                    quota_meta_pb2.ComputingQuotaItem(
                        computing_resource_spec=quota_meta_pb2.ComputingResourceSpec(
                            machine_model="A100",
                            accelerator_count=8,
                            cpu_cores=200,
                            host_mem_mib=1500,
                        ),
                        replica=1,
                        # priority="high",
                    )
                ],

            ),
        )
        response = client.PreCheckJobQuota(request)
        assert len(response.id) > 0, str(response)

    @pytest.mark.skip(reason="failover is not completed, there is no data in cache")
    def test_put_job_quota(self, ctx):
        #todo:待failover相关逻辑完成后，将skip修改为smoke，同时添加创建队列的逻辑
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

        request = quota_manager_pb2.JobQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001)
            ),
            job_quota_detail_list=[
                quota_meta_pb2.JobQuotaRequestDetail(
                    sub_job_count=1,
                    job_id= str(uuid.uuid4()),
                    quota_id=str(uuid.uuid4()),
                    priority="high",
                    quota_items=[
                        quota_meta_pb2.ComputingQuotaItem(
                            computing_resource_spec=quota_meta_pb2.ComputingResourceSpec(
                                machine_model="A100",
                                accelerator_count=8,
                                cpu_cores=200,
                                host_mem_mib=1500,
                            ),
                            replica=1,
                        )
                    ],
                )
            ]
        )
        response = client.PutJobQuota(request)
        assert len(response.id) > 0, str(response)
        # todo: 检查数值是否正确

    @pytest.mark.smoke
    def test_update_physical_machine(self, ctx):
        # 创建一个grpc的客户端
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
        response = client.UpdatePhysicalMachineModel(request)
        # 如何成功执行，返回*emptypb.Empty，所以这里判断返回的类型是否为Empty
        assert type(response).__name__ == 'Empty', str(response)
