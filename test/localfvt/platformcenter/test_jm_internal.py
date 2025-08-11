import uuid

import pytest
import time
from test.localfvt.utils import header

class TestJobGrpcManager:

    @pytest.mark.smoke
    def test_job_service(self, ctx):
        """ job manager grpc service verify test """

        quotamanager = ctx.grpc_server("PlatformCenter")
        quotamanager.start()

        client = quotamanager.client(endpoint="grpc", service="JobManagerService")

        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_pb2

        request = jobmanager_pb2.CreateJobRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001),
                token="Basic YWRtaW46YWRtaW4=",
            ),
            metadata=job_pb2.JobMeta(
                workload_type = 1,
                workload_id = str(uuid.uuid4()),
                priority = "low",
                queue_id = str(uuid.uuid4()),
                owner_id = 1,
            ),
            spec=job_pb2.JobSpec(
                job_quota_request_detail=quota_pb2.JobQuotaRequestDetail(
                    priority = "low",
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
                        is_crucial=True,
                        k8s_object=b'{"hello":"world"}',
                    )
                ]
            )
        )


        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)
        print(f"创建任务成功, jobID: {response.id}")