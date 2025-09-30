import time
import sys
import uuid

import pytest

from test.localfvt.utils import header
import grpc
from grpc import StatusCode

class TestJobManager:

    @pytest.fixture(scope="module")
    def module_data(self):
        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2

        job_meta = job_pb2.JobMeta(
            workload_type = "INFER",
            workload_id = str(uuid.uuid4()),
            priority = "low",
            organization_id = str(uuid.uuid4()),
            project_id = str(uuid.uuid4()),
            queue_id = str(uuid.uuid4()),
            cluster_id = str(uuid.uuid4()),
            owner_id = 1,
            resource_refs = [
                job_pb2.VersionedResource(
                    resource_id=str(uuid.uuid4()),
                    version_id=str(uuid.uuid4()),
                    resource_type="MODEL"
                ),
                job_pb2.VersionedResource(
                    resource_id=str(uuid.uuid4()),
                    version_id=str(uuid.uuid4()),
                    resource_type="MODEL"
                ),
                job_pb2.VersionedResource(
                    resource_id=str(uuid.uuid4()),
                    version_id=str(uuid.uuid4()),
                    resource_type="DATASET"
                )
            ]
        )

        return {
            "header": header_pb2.Header(
                user=header_pb2.User(id=1001),
                token="Basic YWRtaW46YWRtaW4=",
            ),
            "job_meta": job_meta,
            "job_spec": job_pb2.JobSpec(
                job_quota_request_detail=quota_meta_pb2.JobQuotaRequestDetail(
                    priority = "low",
                    queue_id=job_meta.queue_id,
                    quota_items=[
                        quota_meta_pb2.ComputingQuotaItem(
                            replica=2,
                            computing_resource_spec=quota_meta_pb2.ComputingResourceSpec(
                                machine_model="model1",
                                accelerator_count=2,
                                cpu_cores=1,
                                host_mem_mib=10
                            ),
                            priority = "low",
                        ),
                    ]
                ),
                k8s_objects=[
                    job_pb2.WrappedK8sObject(
                        type="DEPLOYMENT",
                        is_crucial=True,
                        k8s_object=b'{"hello":"world"}',
                    )
                ]
            )
        }

    @pytest.mark.smoke
    def test_list_hot_models(self, ctx, module_data, platform_auth_headers):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        client = platformcenter.client(endpoint="grpc", service="JobManagerService")
        client_restful = platformcenter.client(endpoint="restful")

        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2

        header = module_data["header"]
        job_meta = module_data["job_meta"]
        job_spec = module_data["job_spec"]

        #  先创建任务1，引用了两个模型
        request = jobmanager_pb2.CreateJobRequest(
            header=header,
            metadata=job_meta,
            spec=job_spec
        )
        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)

        # 创建任务2，引用了1个模型
        job_meta2 = job_pb2.JobMeta(
            workload_type = "INFER",
            workload_id = str(uuid.uuid4()),
            priority = "low",
            organization_id = str(uuid.uuid4()),
            project_id = str(uuid.uuid4()),
            queue_id = str(uuid.uuid4()),
            cluster_id = str(uuid.uuid4()),
            owner_id = 1,
            resource_refs = [
                job_pb2.VersionedResource(
                    resource_id=job_meta.resource_refs[0].resource_id, # 引用模型的ID为任务1中的模型ID
                    version_id=str(uuid.uuid4()),
                    resource_type="MODEL"
                )
            ]
        )
        request = jobmanager_pb2.CreateJobRequest(
            header=header,
            metadata=job_meta2,
            spec=job_spec
        )
        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)

        # 请求热门模型
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
        }
        status, _, res_body = client_restful.get("/api/v2/hotmodels?latest_days=15&limit_total=10", headers=headers)
        print(res_body)
        assert status == 200
        assert len(res_body.model_and_counts) == 2