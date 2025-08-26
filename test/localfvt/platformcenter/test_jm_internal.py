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
        import aipilot.v2.common.paging_pb2 as paging_pb2
        import aipilot.v2.quotamanager.quota_pb2 as quota_pb2

        #  先创建任务
        job_meta=job_pb2.JobMeta(
            workload_type = 1,
            workload_id = str(uuid.uuid4()),
            priority = "low",
            organization_id = str(uuid.uuid4()),
            project_id = str(uuid.uuid4()),
            queue_id = str(uuid.uuid4()),
            quota_id = str(uuid.uuid4()),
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
        job_spec=job_pb2.JobSpec(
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
                    type="POD",
                    is_crucial=True,
                    k8s_object=b'{"hello":"world"}',
                )
            ]
        )
        request = jobmanager_pb2.CreateJobRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001),
                token="Basic YWRtaW46YWRtaW4=",
            ),
            metadata=job_meta,
            spec=job_spec
        )
        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)
        print(f"创建任务成功, jobID: {response.id}")

        # 获取任务
        job_id = response.id
        request = jobmanager_pb2.GetJobRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001),
                token="Basic YWRtaW46YWRtaW4=",
            ),
            id=job_id
        )
        response = client.GetJob(request)
        assert response.job.metadata.id == job_id
        assert len(response.job.status.latest_op_id) > 0, str(response)
        assert response.job.metadata.resource_refs == job_meta.resource_refs
        assert response.job.spec.job_quota_request_detail.quota_items[0].replica == 2
        print(f"查询任务成功, jobID: {job_id}, k8sObjects: {response.job.spec.k8s_objects}")

        # 检索任务
        request = jobmanager_pb2.ListJobsRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001),
                token="Basic YWRtaW46YWRtaW4=",
            ),
            paging=paging_pb2.PagingRequest(
                page_size=1,
                page=1,
                sort="created_at",
                order="desc",
            ),
            filters=jobmanager_pb2.JobFilters(
                owner_id=job_meta.owner_id,
                job_states=["CREATED"],
                active_only=False,
                workload_type=job_meta.workload_type,
                workload_id=job_meta.workload_id,
                organization_id=job_meta.organization_id,
                project_id=job_meta.project_id,
                queue_id=job_meta.queue_id,
                quota_id=job_meta.quota_id,
                priority=job_meta.priority,
                ref_resource_id = job_meta.resource_refs[0].resource_id,
                ref_resource_version_id = job_meta.resource_refs[0].version_id,
            ),
            return_total=True
        )
        response = client.ListJobs(request)
        assert len(response.jobs) == 1
        resp_job = response.jobs[0]
        print(f"检索任务成功, jobID: {resp_job.metadata.id}")
