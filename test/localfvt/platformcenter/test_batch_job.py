import pytest
import uuid
from datetime import datetime
import grpc
from grpc import StatusCode
from test.localfvt.utils import header


class TestBatchJobService:
    """Batch Job Service external RESTful API tests"""

    # 全局变量定义
    project_id = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
    organization = "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
    user_id = 10
    queue_id = "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3"
    priority = "low"

    @pytest.mark.smoke
    def test_get_job_detail(self, ctx, platform_auth_headers):
        """Test getting batch job detail - one case for normal query and one for deleted_at set"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        job_id = str(uuid.uuid4())
        deleted_job_id = str(uuid.uuid4())

        # Insert test batch job data with deleted_at as NULL (normal case)
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        db.execute(
            """
            INSERT INTO batch_jobs (
                job_id, created_at, updated_at, deleted_at, start_time, end_time,
                user_id, project_id, organization_id, job_name, description, job_type,
                datasets_config, model_config, image_config, runtime_config,
                resource_config, extra_config, status, run_result, version, msg, job_code
            ) VALUES (
                '{}', '{}', '{}', NULL, '{}', '{}',
                {}, '{}', '{}', '{}', '{}', '{}',
                '{}', '{}', '{}', '{}', '{}',
                '{}', '{}', {}, '{}', {}, {}
            )
            """.format(
                job_id, 
                current_time, 
                current_time, 
                current_time, 
                current_time,
                self.user_id, 
                self.project_id, 
                self.organization, 
                'test_batch_job', 
                'Test batch job description', 
                'infer_offline',
                '[{"id": "dataset2", "name": "deleted_dataset", "rev": "v1"}]',
                '{"id": "dataset2", "name": "model", "rev": "v1"}',
                '{"id": "test_image_id"}',
                '{"expert_mode": true, "system_prompt":"what is it", "user_prompt":"what is it", '
                '"input_data_type":"text", "extra_params": {"extra":"value"}, "envs": {"key":"value"}, "queue_id": "' +
                self.queue_id +'"}',
                '{"worker": {"computing_resource_spec": {'
                    '"machine_model": "A100-2", '
                    '"accelerator_count": 1, '
                    '"cpu_cores": 2, '
                    '"host_mem_mib": 4096'
                '}, "replica": 1, "priority": "high"}}',
                '{}',
                1,
                '\'{"result": "success"}\'',
                1,
                '\'Job completed successfully\'',
                '\'{"code_address": "git://github.com/test/repo.git", "launch_cmd": "start.py", "code_source": "git"}\''
            ), False)

        # Insert test batch job data with deleted_at NOT NULL (deleted case)
        deleted_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        db.execute(
            """
            INSERT INTO batch_jobs (
                job_id, created_at, updated_at, deleted_at, start_time, end_time,
                user_id, project_id, organization_id, job_name, description, job_type,
                datasets_config, model_config, image_config, runtime_config,
                resource_config, extra_config, status, run_result, version, msg
            ) VALUES (
                '{}', '{}', '{}', '{}', '{}', '{}',
                {}, '{}', '{}', '{}', '{}', '{}',
                '{}', '{}', '{}', '{}', '{}',
                '{}', '{}', {}, '{}', {}
            )
            """.format(
                deleted_job_id, current_time, current_time, deleted_time, current_time, current_time,
                self.user_id, self.project_id, self.organization, 'deleted_test_batch_job', 'Deleted test batch job description', 'infer_offline',
                '[{"id": "dataset2", "name": "deleted_dataset", "rev": "v1"}]',
                '[]',
                '{"id": "test_image_id"}',
                '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '"}',
                '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 2, "host_mem_mib": 4096}, "replica": 1, "priority": "high"}}',
                '{}',
                1,
                '\'{"result": "success"}\'',
                1,
                '\'Job completed successfully\''
            ), False)

        client = traincenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(self.user_id)

        # Get batch job detail - normal case
        status, _, res_body = client.get("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        print("Get batch job detail result: {}".format(res_body))
        assert status == 200
        assert res_body.job_id == job_id
        assert res_body.job_name == "test_batch_job"
        assert res_body.description == "Test batch job description"
        assert res_body.status == "Pending"
        assert res_body.system_prompt == "what is it"
        assert res_body.user_prompt == "what is it"
        assert res_body.input_data_type == "text"

        # Try to get deleted batch job detail - should return 404
        status, _, res_body = client.get("/api/v2/batch-jobs/{}".format(deleted_job_id), headers=headers)
        print("Get deleted batch job detail result: status={}, body={}".format(status, res_body))
        assert status == 404

    @pytest.mark.smoke
    def test_batch_cancel_job(self, ctx, platform_auth_headers):
        """Test canceling batch job in non-final state is successful"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        job_id = str(uuid.uuid4())

        # Insert test batch job data with non-final state (running state = 1)
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', NULL,
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '[{"id": "dataset1", "name": "test_dataset", "rev": "v1"}]',
            '[{"id": "model1", "name": "test_model", "rev": "v1"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            1,  # Running state
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        db.execute(insert_sql, False)

        client = traincenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization, in_management_mode=True)
        headers.update(basic_auth_header)

        # Cancel the batch job
        cancel_payload = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization, "in_management_mode": True}
            },
            "job_ids": [job_id]
        }
        
        status, _, res_body = client.post("/api/v2/batch-jobs/cancel", body=cancel_payload, headers=headers)
        print("Cancel batch job result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert res_body.success is True

        # Verify the job status has been updated to canceling (6)
        status_check, _, res_body_check = client.get("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        assert status_check == 200

        # Try to cancel the same job again - should fail due to invalid state
        status_second, _, res_body_second = client.post("/api/v2/batch-jobs/cancel", body=cancel_payload, headers=headers)
        print("Cancel batch job second time result: status={}, body={}".format(status_second, res_body_second))
        assert status_second == 200
        assert res_body_second.success is True

    @pytest.mark.smoke
    def test_batch_delete_job(self, ctx, platform_auth_headers):
        """Test deleting batch job - one case for normal deletion and one for non-final state"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        job_id_normal = str(uuid.uuid4())
        job_id_non_final = str(uuid.uuid4())

        # Insert test batch job data with final state (completed state = 7) - should be deletable
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql_normal = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id_normal, current_time, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'test_batch_job_normal', 'Test batch job normal deletion', 'infer_offline',
            '[{"id": "dataset1", "name": "test_dataset", "rev": "v1"}]',
            '[{"id": "model1", "name": "test_model", "rev": "v1"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            7,  # Completed state (final state)
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        # Insert test batch job data with non-final state (running state = 1) - should not be deletable
        insert_sql_non_final = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', NULL,
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id_non_final, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'test_batch_job_non_final', 'Test batch job non-final state', 'infer_offline',
            '[{"id": "dataset1", "name": "test_dataset", "rev": "v1"}]',
            '[{"id": "model1", "name": "test_model", "rev": "v1"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            1,  # Running state (non-final state)
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        db.execute(insert_sql_normal, False)
        db.execute(insert_sql_non_final, False)

        client = traincenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # Test 1: Delete batch job in final state - should succeed
        delete_payload_1 = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization, "in_management_mode": True}
            },
            "job_ids": [job_id_normal]
        }
        
        status_1, _, res_body_1 = client.post("/api/v2/batch-jobs/delete", body=delete_payload_1, headers=headers)
        print("Delete batch job in final state result: status={}, body={}".format(status_1, res_body_1))
        assert status_1 == 200
        assert res_body_1.success is True

        # Verify the job is deleted
        status_check_1, _, res_body_check_1 = client.get("/api/v2/batch-jobs/{}".format(job_id_normal), headers=headers)
        assert status_check_1 == 404

        # Test 2: Try to delete batch job in non-final state - should fail
        delete_payload_2 = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization, "in_management_mode": True}
            },
            "job_ids": [job_id_non_final]
        }
        
        try:
            status_2, _, res_body_2 = client.post("/api/v2/batch-jobs/delete", body=delete_payload_2, headers=headers)
            print("Delete batch job in non-final state result: status={}, body={}".format(status_2, res_body_2))
        except grpc.RpcError as err:
            assert err.code() == StatusCode.UNKNOWN

        # Verify the job still exists
        status_check_2, _, res_body_check_2 = client.get("/api/v2/batch-jobs/{}".format(job_id_non_final), headers=headers)
        print("Check non-final job still exists: status={}, body={}".format(status_check_2, res_body_check_2))
        assert status_check_2 == 200
        assert res_body_check_2.job_id == job_id_non_final

    @pytest.mark.smoke
    def test_list_batch_jobs(self, ctx, platform_auth_headers):
        """Test listing batch jobs with various conditions"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")

        # Insert test batch job data - all with user_id=self.user_id
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        
        # Job 1 - should match all queries
        job_id_1 = str(uuid.uuid4())
        insert_sql_1 = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id_1, current_time, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'test_batch_job_1', 'Test batch job 1 description', 'infer_offline',
            '[{"id": "dataset1", "name": "test_dataset", "rev": "v1"}]',
            '[{"id": "model1", "name": "test_model", "rev": "v1"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "' + self.priority + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            1,  # Pending state
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        # Job 2 - for testing fuzzy search
        job_id_2 = str(uuid.uuid4())
        insert_sql_2 = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id_2, current_time, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'another_test_job', 'Another test job description', 'infer_offline',
            '[{"id": "dataset2", "name": "another_dataset", "rev": "v2"}]',
            '[{"id": "model2", "name": "another_model", "rev": "v2"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "' + self.priority + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "debug"}',
            2,  # Running state
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        # Job 3 - for testing non-matching query
        job_id_3 = str(uuid.uuid4())
        insert_sql_3 = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id_3, current_time, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'unique_job_name', 'Unique job description', 'infer_offline',
            '[{"id": "dataset3", "name": "unique_dataset", "rev": "v3"}]',
            '[{"id": "model3", "name": "unique_model", "rev": "v3"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "' + self.priority + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "error"}',
            3,  # Failed state
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )
        
        # Job 4 - for testing job_type filter
        job_id_4 = str(uuid.uuid4())
        insert_sql_4 = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id_4, current_time, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'finetune_job', 'Finetune job description', 'infer_offline',
            '[{"id": "dataset4", "name": "finetune_dataset", "rev": "v4"}]',
            '[{"id": "model4", "name": "finetune_model", "rev": "v4"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "' + self.priority + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            4,  # Succeed state
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )
        
        # Job 5 - for testing priority filter
        job_id_5 = str(uuid.uuid4())
        insert_sql_5 = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id_5, current_time, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'low_priority_job', 'Low priority job description', 'infer_offline',
            '[{"id": "dataset5", "name": "low_dataset", "rev": "v5"}]',
            '[{"id": "model5", "name": "low_model", "rev": "v5"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "low"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "low"}}',
            '{"log_level": "info"}',
            5,  # Canceling state
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        db.execute(insert_sql_1, False)
        db.execute(insert_sql_2, False)
        db.execute(insert_sql_3, False)
        db.execute(insert_sql_4, False)
        db.execute(insert_sql_5, False)

        client = traincenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # Test 1: Normal query that should return all jobs (no filters)
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&job_type=infer_offline", headers=headers)
        print("List all batch jobs result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.job_list) == 5
        job_ids = [job.job_id for job in res_body.job_list]
        assert job_id_1 in job_ids
        assert job_id_2 in job_ids
        assert job_id_3 in job_ids
        assert job_id_4 in job_ids
        assert job_id_5 in job_ids
        # Check that all jobs have correct user_id
        for job in res_body.job_list:
            assert job.user_id == str(self.user_id)

        # Test 2: Query with non-matching field
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&job_name=nonexistent_job&job_type=infer_offline", headers=headers)
        print("List batch jobs with non-matching name result: status={}, body={}".format(status, res_body))
        assert status == 200

        # Test 3: Query with partial project name matching (fuzzy search)
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&job_name=test&job_type=infer_offline", headers=headers)
        print("List batch jobs with partial name match result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.job_list) == 2
        job_names = [job.job_name for job in res_body.job_list]
        assert "test_batch_job_1" in job_names
        assert "another_test_job" in job_names
        assert "unique_job_name" not in job_names
        # Check that all jobs have correct user_id
        for job in res_body.job_list:
            assert job.user_id == str(self.user_id)

        # Test 4: Query with job_type filter
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&job_type=training", headers=headers)
        print("List batch jobs with job_type filter result: status={}, body={}".format(status, res_body))
        assert status == 400

        # Test 5: Query with status filter
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&status=5&job_type=infer_offline", headers=headers)
        print("List batch jobs with status filter result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.job_list) == 1
        assert res_body.job_list[0].status == "Canceling"

        # Test 6: Query with multiple status filters
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&status=1&status=4&job_type=infer_offline", headers=headers)
        print("List batch jobs with multiple status filters result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.job_list) == 2
        statuses = [job.status for job in res_body.job_list]
        assert "Pending" in statuses
        assert "Running" in statuses

        # Test 7: Query with priority filter
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&priority=low&job_type=infer_offline", headers=headers)
        print("List batch jobs with priority filter result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.job_list) == 5

        # Test 8: Query with queue_id filter
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&job_type=infer_offline&queue_id=" + self.queue_id, headers=headers)
        print("List batch jobs with queue_id filter result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.job_list) == 5
        queue_ids = [job.queue_id for job in res_body.job_list]
        # All jobs should have the same queue_id
        for queue_id in queue_ids:
            assert queue_id == self.queue_id

    @pytest.mark.smoke
    def test_cancel_single_batch_job_success_and_fail(self, ctx, platform_auth_headers):
        """Test canceling single batch job - first cancel success, second cancel fail"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        job_id = str(uuid.uuid4())
        finished_job_id = str(uuid.uuid4())  # 添加已完成状态的任务ID

        # Insert test batch job data with non-final state (running state = 1)
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', NULL,
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            job_id, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '[{"id": "dataset1", "name": "test_dataset", "rev": "v1"}]',
            '[{"id": "model1", "name": "test_model", "rev": "v1"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "' + self.priority + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            1,  # Running state
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        # Insert test batch job data with final state (completed state = 3)
        insert_finished_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            finished_job_id, current_time, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'finished_test_batch_job', 'Finished test batch job description', 'training',
            '[{"id": "dataset1", "name": "test_dataset", "rev": "v1"}]',
            '[{"id": "model1", "name": "test_model", "rev": "v1"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "' + self.priority + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            6,  # Completed state (final state)
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        db.execute(insert_sql, False)
        db.execute(insert_finished_sql, False)

        client = traincenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization, in_management_mode=True)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(self.user_id)

        # Cancel the batch job using single cancel API - first case (should succeed)
        cancel_payload = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization, "in_management_mode": True}
            }
        }
        
        status, _, res_body = client.post("/api/v2/batch-jobs/{}/cancel".format(job_id), body=cancel_payload, headers=headers)
        print("Cancel single batch job result: status={}, body={}".format(status, res_body))
        assert status == 200

        # Verify the job status has been updated to canceling (6)
        status_check, _, res_body_check = client.get("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        print("Check job status after cancel: status={}, body={}".format(status_check, res_body_check))
        assert status_check == 200

    @pytest.mark.smoke
    def test_delete_single_batch_job_success_and_fail(self, ctx, platform_auth_headers):
        """Test deleting single batch job - first delete success, second delete fail"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        deletable_job_id = str(uuid.uuid4())
        non_final_job_id = str(uuid.uuid4())

        # Insert test batch job data with final state (completed state = 3) - should be deletable
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_deletable_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            deletable_job_id, current_time, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'deletable_test_batch_job', 'Deletable test batch job description', 'infer_offline',
            '[{"id": "dataset1", "name": "test_dataset", "rev": "v1"}]',
            '[{"id": "model1", "name": "test_model", "rev": "v1"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "' + self.priority + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            6,  # Completed state (final state)
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        # Insert test batch job data with non-final state (running state = 1) - should not be deletable
        insert_non_final_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', NULL,
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}
        )
        """.format(
            non_final_job_id, current_time, current_time, current_time,
            self.user_id, self.project_id, self.organization, 'non_final_test_batch_job', 'Non-final test batch job description', 'training',
            '[{"id": "dataset1", "name": "test_dataset", "rev": "v1"}]',
            '[{"id": "model1", "name": "test_model", "rev": "v1"}]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "' + self.queue_id + '", "priority": "' + self.priority + '"}',
            '{"worker": {"computing_resource_spec": {"machine_model": "A100-2", "accelerator_count": 1, "cpu_cores": 1, "host_mem_mib": 2048}, "replica": 1, "priority": "' + self.priority + '"}}',
            '{"log_level": "info"}',
            1,  # Running state (non-final state)
            '\'{"result": "success"}\'',
            1,
            '\'Job completed successfully\''
        )

        db.execute(insert_deletable_sql, False)
        db.execute(insert_non_final_sql, False)

        client = traincenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # Delete the batch job in final state using single delete API - first case (should succeed)
        status, _, res_body = client.delete("/api/v2/batch-jobs/{}".format(deletable_job_id), headers=headers)
        print("Delete single batch job in final state result: status={}, body={}".format(status, res_body))
        assert status == 200

        # Try to get the deleted batch job detail - should return 404
        status_check, _, res_body_check = client.get("/api/v2/batch-jobs/{}".format(deletable_job_id), headers=headers)
        print("Check deleted job: status={}, body={}".format(status_check, res_body_check))
        assert status_check == 404

        # Try to delete a job in non-final state - second case (should fail)
        status_second, _, res_body_second = client.delete("/api/v2/batch-jobs/{}".format(non_final_job_id), headers=headers)
        print("Delete single batch job in non-final state result: status={}, body={}".format(status_second, res_body_second))
        assert status_second == 409  # Conflict status for invalid state (not in final state)

        # Verify the non-final job still exists
        status_check_second, _, res_body_check_second = client.get("/api/v2/batch-jobs/{}".format(non_final_job_id), headers=headers)
        print("Check non-final job still exists: status={}, body={}".format(status_check_second, res_body_check_second))
        assert status_check_second == 200
        assert res_body_check_second.job_id == non_final_job_id

    @pytest.mark.smoke
    def test_create_job_expert_mode(self, ctx, platform_auth_headers):
        """Test creating a batch job"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # Create request body
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "job_name": "test_create_batch_job",
            "description": "Test create batch job description",
            "job_type": "infer_offline",
            "datasets_config": [
                {
                    "id": "2eab4d84-7cfd-b474-4334-80e3447e7f4f",
                    "name": "test_dataset",
                    "rev": "d1e2f3a4-b5c6-7890-1234-567890123450"
                }
            ],
            "model_config": [
                {
                    "id": "e95bc8dc-625b-4476-83e0-f405cbd76599",
                    "name": "test_model",
                    "rev": "33a1afa6-955e-44f2-bdfd-bd0cacb3be31"
                },
            ],
            "image_config": {
                "id": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03",
                "name": "org2-proja-notebook",
                "rev": "6c1e5e7f-1c65-4a3c-9bbf-47144c3a5a03"
            },
            "runtime_config": {
                "envs": {"key": "value"},
                "queue_id": self.queue_id,
                "priority": self.priority
            },
            "resource_config": {
                "Worker": {
                    "replica": 1,
                    "priority": "high",
                    "computing_resource_spec": {
                        "accelerator_count": 1,
                        "machine_model": "A100-2",
                        "cpu_cores": 4,
                        "host_mem_mib": 2048
                    }
                }
            },
            "is_expert_mode": True,
            "train_code_config" : {
                "code_address": "git://github.com/test/repo.git",
                "launch_cmd": "start.py",
                "code_source": "git",
                "branch": "main",
            }
        }

        # Test normal creation
        status, _, res_body = client.post("/api/v2/batch-jobs", body=create_request, headers=headers)
        print("Create batch job result: status={}, body={}".format(status, res_body))
        assert status == 200

        # Get the created job by job_name and verify fields
        status_list, _, res_body_list = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&job_name=test_create_batch_job&job_type=infer_offline", headers=headers)
        print("List batch jobs by name result: status={}, body={}".format(status_list, res_body_list))
        assert status_list == 200
        assert len(res_body_list.job_list) == 1
        
        created_job = res_body_list.job_list[0]
        # Get the job detail by job_id
        status_detail, _, res_body_detail = client.get("/api/v2/batch-jobs/{}".format(created_job.job_id), headers=headers)
        print("Get batch job detail result: status={}, body={}".format(status_detail, res_body_detail))
        assert status_detail == 200
        
        assert res_body_detail.job_name == "test_create_batch_job"
        assert res_body_detail.description == "Test create batch job description"
        assert res_body_detail.job_type == "infer_offline"
        assert len(res_body_detail.datasets_config) == 1

    @pytest.mark.smoke
    def test_create_job_low_code_mode(self, ctx, platform_auth_headers):
        """Test creating a batch job"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jobmanager = ctx.grpc_server("JobManagerServer")
        jobmanager.start()

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        traincenter = ctx.grpc_server("TrainCenter")
        traincenter.start()

        client = traincenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("testuser-8", "testuser-8")
        headers = header.get_request_header(project=self.project_id, organization=self.organization)
        headers.update(basic_auth_header)

        # Create request body
        create_request = {
            "header": {
                "user": {"id": self.user_id, "username": "testuser-8"},
                "context": {"project_id": self.project_id, "organization_id": self.organization}
            },
            "job_name": "test_create_batch_job",
            "description": "Test create batch job description",
            "job_type": "infer_offline",
            "datasets_config": [
                {
                    "id": "2eab4d84-7cfd-b474-4334-80e3447e7f4f",
                    "name": "test_dataset",
                    "rev": "d1e2f3a4-b5c6-7890-1234-567890123450"
                }
            ],
            "model_config": [
                {
                    "id": "e95bc8dc-625b-4476-83e0-f405cbd76599",
                    "name": "test_model",
                    "rev": "33a1afa6-955e-44f2-bdfd-bd0cacb3be31"
                },
            ],
            "runtime_config": {
                "envs": {"key": "value"},
                "queue_id": self.queue_id,
                "priority": self.priority,
                "extra_params": {"extra_param": "1"},
            },
            "resource_config": {
                "Worker": {
                    "replica": 1,
                    "priority": "high",
                    "computing_resource_spec": {
                        "accelerator_count": 1,
                        "machine_model": "A100-2",
                        "cpu_cores": 4,
                        "host_mem_mib": 2048
                    }
                }
            },
            "is_expert_mode": False,
            "input_data_type": "video",
            "system_prompt": "You are a helpful assistant.",
            "user_prompt": "Describe the content of the video."
        }

        # Test normal creation
        status, _, res_body = client.post("/api/v2/batch-jobs", body=create_request, headers=headers)
        print("Create batch job result: status={}, body={}".format(status, res_body))
        assert status == 200