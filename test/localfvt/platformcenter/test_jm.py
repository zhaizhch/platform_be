import uuid
import sys
import pytest
import grpc
from grpc import StatusCode
import time
from test.localfvt.utils import get_queue_info, get_request_header, SORT_ORDER_ASC, SORT_ORDER_DESC, SORT_FIELD_CREATED_AT

class TestJobGrpcManager:

    @pytest.fixture(scope="module")
    def module_data(self):
        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2

        job_meta = job_pb2.JobMeta(
            name = "job1",
            workload_type = "INFER",
            workload_id = str(uuid.uuid4()),
            priority = "low",
            organization_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
            project_id = "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7",
            queue_id = "9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5",
            cluster_id = str(uuid.uuid4()),
            owner_id = 1,
            resource_refs = [
                job_pb2.VersionedResource(
                    resource_id=str("5d6367c2-17a8-4d2a-b9ce-dd070229e442"),
                    version_id=str(uuid.uuid4()),
                    resource_type="MODEL"
                ),
                job_pb2.VersionedResource(
                    resource_id=str("26dc0915-25fe-4100-a8d9-73ad1edc36d9"),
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
                user=header_pb2.User(id=1),
                token="Basic YWRtaW46YWRtaW4=",
                context=header_pb2.Context(organization_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",project_id = "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7")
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
    def test_create_get_list_job(self, ctx, module_data, platform_auth_headers):
        """ job manager grpc service verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        client = platformcenter.client(endpoint="grpc", service="JobManagerService")

        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2

        header = module_data["header"]
        job_meta = module_data["job_meta"]
        job_spec = module_data["job_spec"]

        #  先创建任务
        request = jobmanager_pb2.CreateJobRequest(
            header=header,
            metadata=job_meta,
            spec=job_spec
        )
        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)
        print(f"创建任务成功, jobID: {response.id}")

        # 获取任务
        job_id = response.id
        request = jobmanager_pb2.GetJobRequest(
            header=header,
            id=job_id
        )
        response = client.GetJob(request)
        assert response.job.metadata.id == job_id
        assert response.job.status.state == 1  ## 1 == "PENDING"
        assert response.job.spec.job_quota_request_detail.quota_items[0].replica == 2
        print(f"查询任务成功, jobID: {job_id}, k8sObjects: {response.job.spec.k8s_objects}")

        # 检索任务
        request = jobmanager_pb2.ListJobsRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1),
                token="Basic YWRtaW46YWRtaW4=",
            ),
            paging=paging_pb2.PagingRequest(
                page_size=1,
                page=1,
                sort=SORT_FIELD_CREATED_AT,
                order=SORT_ORDER_DESC,
            ),
            filters=jobmanager_pb2.JobFilters(
                owner_id=job_meta.owner_id,
                job_states=["PENDING"],
                active_only=False,
                workload_type=job_meta.workload_type,
                workload_ids=[job_meta.workload_id],
                organization_id=job_meta.organization_id,
                project_id=job_meta.project_id,
                queue_id=job_meta.queue_id,
                cluster_id=job_meta.cluster_id,
                priority=job_meta.priority,
                ref_resource_id = job_meta.resource_refs[0].resource_id,
                ref_resource_version_id = job_meta.resource_refs[0].version_id,
                ids=[job_id],
            ),
            return_total=True
        )
        response = client.ListJobs(request)
        assert len(response.jobs) == 1
        resp_job = response.jobs[0]
        assert resp_job.metadata.name == "job1"
        assert resp_job.metadata.queue_name == "queue221"
        print(f"检索任务成功, jobID: {resp_job.metadata.id}")

    @pytest.mark.smoke
    def test_scale_job(self, ctx, module_data):
        """ job manager grpc service verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        client = platformcenter.client(endpoint="grpc", service="JobManagerService")

        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2

        header = module_data["header"]
        job_meta = module_data["job_meta"]
        job_spec = module_data["job_spec"]

        #  先创建任务
        request = jobmanager_pb2.CreateJobRequest(
            header=header,
            metadata=job_meta,
            spec=job_spec
        )
        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)
        print(f"创建任务成功, jobID: {response.id}")

        job_id = response.id
        #  扩缩容任务
        request = jobmanager_pb2.ScaleJobRequest(
            header=header,
            id=job_id,
            spec=job_spec
        )
        # 注释掉状态迁移校验的情况已测试通过
        try:
            response = client.ScaleJob(request)
        except grpc.RpcError as err:
            print(f"扩缩容任务报错符合预期：{err}")
            assert err.code() == StatusCode.FAILED_PRECONDITION
        
        db = ctx.pgsql_database("PlatformPgsqlDB")
        rows = db.execute(
                f"select job_quota_request_detail->'job_id' as job_id,job_quota_request_detail->'queue_id' as queue_id from job_operations where job_id = '{job_id}'"
            )
        assert rows[0][0] == job_id
        assert rows[0][1] == job_meta.queue_id

    @pytest.mark.smoke
    def test_stop_jobs(self, ctx, module_data):
        """ job manager grpc service verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        client = platformcenter.client(endpoint="grpc", service="JobManagerService")

        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2

        header = module_data["header"]
        job_meta = module_data["job_meta"]
        job_spec = module_data["job_spec"]

        #  先创建任务
        request = jobmanager_pb2.CreateJobRequest(
            header=header,
            metadata=job_meta,
            spec=job_spec
        )
        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)
        print(f"创建任务成功, jobID: {response.id}")

        job_id = response.id
        #  停止任务
        request = jobmanager_pb2.StopJobsRequest(
            header=header,
            ids=[job_id],
        )
        response = client.StopJobs(request)
        assert len(response.succeeded_ids) == 1
        assert len(response.error.code) == 0

    @pytest.mark.smoke
    def test_delete_with_scope_jobs(self, ctx, module_data):
        """ job manager grpc service verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        client = platformcenter.client(endpoint="grpc", service="JobManagerService")

        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2
        import aipilot.v2.common.scope_pb2 as scope_pb2
        import aipilot.v2.common.pm_delete_pb2 as pm_delete_pb2 

        header = module_data["header"]
        job_meta = module_data["job_meta"]
        job_spec = module_data["job_spec"]

        #  先创建任务
        request = jobmanager_pb2.CreateJobRequest(
            header=header,
            metadata=job_meta,
            spec=job_spec
        )
        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)
        print(f"创建任务成功, jobID: {response.id}")

        #  删除用户时是强制删除
        request = pm_delete_pb2.DeleteWithScopeRequest(
            header=header,
            scope_type=scope_pb2.project,
            user_id=1,
            is_remove_member=True,
            scope_id=job_meta.project_id
        )
        response = client.DeleteWithScope(request)
        assert type(response).__name__ == 'Empty', str(response)

    @pytest.mark.smoke
    def test_delete_jobs(self, ctx, module_data):
        """ job manager grpc service verify test """

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        client = platformcenter.client(endpoint="grpc", service="JobManagerService")

        import aipilot.v2.platformcenter.jobmanager.job_pb2 as job_pb2
        import aipilot.v2.platformcenter.jobmanager.jobmanager_pb2 as jobmanager_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2

        header = module_data["header"]
        job_meta = module_data["job_meta"]
        job_spec = module_data["job_spec"]

        #  先创建任务
        request = jobmanager_pb2.CreateJobRequest(
            header=header,
            metadata=job_meta,
            spec=job_spec
        )
        response = client.CreateJob(request)
        assert len(response.id) > 0, str(response)
        print(f"创建任务成功, jobID: {response.id}")

        #  删除任务
        request = jobmanager_pb2.DeleteJobsRequest(
            header=header,
            workload_ids=[job_meta.workload_id],
            forced=True
        )
        response = client.DeleteJobs(request)
        assert len(response.succeeded_ids) == 1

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
            organization_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
            project_id = "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7",
            queue_id = "9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5",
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

        # 创建模型3，引用一个组织共享级别的模型
        job_meta3 = job_pb2.JobMeta(
            workload_type = "INFER",
            workload_id = str(uuid.uuid4()),
            priority = "low",
            organization_id = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
            project_id = "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7",
            queue_id = "9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5",
            cluster_id = str(uuid.uuid4()),
            owner_id = 1,
            resource_refs = [
                job_pb2.VersionedResource(
                    resource_id="57eabe3c-df7f-4cc1-ba49-18eb75357dca", # 引用模型的ID为组织共享级别的模型ID
                    version_id=str(uuid.uuid4()),
                    resource_type="MODEL"
                )
            ]
        )
        request = jobmanager_pb2.CreateJobRequest(
            header=header,
            metadata=job_meta3,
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
        assert len(res_body.model_and_counts) == 3
        assert res_body.model_and_counts[0].model.name == "Qwen2.5-7B-Instruct"

        status, _, res_body = client_restful.get("/api/v2/hotmodels?latest_days=15&limit_total=10&model_type=EMBEDDING", headers=headers)
        print(res_body)
        assert status == 200
        assert len(res_body.model_and_counts) == 1
        assert res_body.model_and_counts[0].model.name == "BGE-M3"

        status, _, res_body = client_restful.get("/api/v2/hotmodels?latest_days=15&limit_total=10&owner_type=3", headers=headers)
        print(res_body)
        assert status == 200
        assert len(res_body.model_and_counts) == 1
        assert res_body.model_and_counts[0].model.name == "GPT-4o-Mini-Org1"

    @pytest.mark.smoke
    def test_count_jobs(self, ctx, module_data, platform_auth_headers):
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
        import aipilot.v2.common.workload_pb2 as workload_pb2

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

        job_id = response.id
        request = jobmanager_pb2.UpdateJobForTestRequest(
            header=header,
            id=job_id,
            job_state=workload_pb2.JobState.RUNNING
        )
        # 更新状态
        client.UpdateJobForTest(request)

        # 获取任务
        job_id = response.id
        request = jobmanager_pb2.GetJobRequest(
            header=header,
            id=job_id
        )
        response = client.GetJob(request)
        assert response.job.metadata.id == job_id
        assert response.job.status.state == 4    ## RUNNING

        # grpc 
        request = jobmanager_pb2.CountActiveJobsRequest(
            header=header
        )
        response = client.CountActiveJobs(request)
        assert len(response.job_counts) == 1

        # restful
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": job_meta.organization_id,
            "Project-ID": job_meta.project_id
        }
        status, _, res_body = client_restful.get("/api/v2/jobcounts", headers=headers)
        print(res_body)
        assert status == 200
        assert len(res_body.job_counts) == 1

    @pytest.mark.smoke
    def test_list_pods(self, ctx, module_data, platform_auth_headers, precreated_orgs_and_projects):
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

        # 请求
        organization, project, queue_id = get_queue_info("queue112", precreated_orgs_and_projects)
        headers = get_request_header(project=project, organization=organization)
        headers.update(platform_auth_headers["testuser-3"])
        status, _, res_body = client_restful.get("/api/v2/pods?filters.workload_type=INFER", headers=headers)
        print(res_body)
        assert status == 200
        assert len(res_body.pods) == 1
        assert res_body.pods[0].state == "POD_PENDING"
        assert len(res_body.pods[0].container_statuses) == 1
        assert res_body.pods[0].container_statuses[0].id == "containerd://968030b99bc69f4c2dd5ef215c4273f0c1acbb394bcc3a9ef398b76098e8ea76"
        assert res_body.pods[0].container_statuses[0].name == "agent"
    
    @pytest.mark.smoke
    def test_list_jobs_restful(self, ctx, module_data, platform_auth_headers):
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
        import aipilot.v2.common.workload_pb2 as workload_pb2

        header = module_data["header"]
        job_meta = module_data["job_meta"]
        job_spec = module_data["job_spec"]

        # restful
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Project-ID": "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        }
        status, _, res_body = client_restful.get("/api/v2/jobs?filters.active_only=true&paging.sort=created_at", headers=headers)
        print(res_body)
        assert status == 200
        assert len(res_body.jobs) == 2
        assert res_body.jobs[0].metadata.queue_name == "queue112"
        assert res_body.jobs[0].metadata.name == "job1" 
        assert res_body.jobs[1].metadata.queue_name == "queue112"
        assert res_body.jobs[1].metadata.name == "job3"
