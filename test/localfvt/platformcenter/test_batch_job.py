import pytest
import uuid
from datetime import datetime

from test.localfvt.utils import header


class TestBatchJobService:
    """Batch Job Service external RESTful API tests"""

    @pytest.mark.smoke
    def test_get_batch_job_detail_success(self, ctx, platform_auth_headers):
        """Test getting batch job detail successfully when deleted_at is NULL"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        job_id = str(uuid.uuid4())
        organization = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        user_id = 1

        # Insert test batch job data with deleted_at as NULL
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id, current_time, current_time, current_time, current_time,
            user_id, project_id, organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            1,
            '{"result": "success"}',
            1,
            'Job completed successfully'
        )

        db.execute(insert_sql, False)

        client = platformcenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)

        # Get batch job detail
        status, _, res_body = client.get("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        print("Get batch job detail result: {}".format(res_body))
        assert status == 200
        assert res_body.job_id == job_id
        assert res_body.job_name == "test_batch_job"
        assert res_body.description == "Test batch job description"
        assert res_body.status == "Pending"

    @pytest.mark.smoke
    def test_get_batch_job_detail_not_found_when_deleted(self, ctx, platform_auth_headers):
        """Test getting batch job detail returns 404 when deleted_at is NOT NULL"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        job_id = str(uuid.uuid4())
        organization = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        user_id = 1

        # Insert test batch job data with deleted_at NOT NULL
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', '{}', '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id, current_time, current_time, current_time, current_time, current_time,
            user_id, project_id, organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            1,
            '{"result": "success"}',
            1,
            'Job completed successfully'
        )

        db.execute(insert_sql, False)

        client = platformcenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)

        # Try to get deleted batch job detail - should return 404
        status, _, res_body = client.get("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        print("Get deleted batch job detail result: status={}, body={}".format(status, res_body))
        assert status == 404

    @pytest.mark.smoke
    def test_cancel_batch_job(self, ctx, platform_auth_headers):
        """Test canceling batch job in non-final state is successful"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        job_id = str(uuid.uuid4())
        organization = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        user_id = 1

        # Insert test batch job data with non-final state (running state = 1)
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', NULL,
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id, current_time, current_time, current_time,
            user_id, project_id, organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            1,  # Running state
            '{"result": "running"}',
            1,
            'Job is running'
        )

        db.execute(insert_sql, False)

        client = platformcenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)

        # Cancel the batch job
        cancel_payload = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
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
        assert res_body_check.status == "Canceling"  # Canceling state

        # Try to cancel the same job again - should fail due to invalid state
        status_second, _, res_body_second = client.post("/api/v2/batch-jobs/cancel", body=cancel_payload, headers=headers)
        print("Cancel batch job second time result: status={}, body={}".format(status_second, res_body_second))
        assert status_second == 200
        assert res_body_second.success is True
        assert job_id in res_body_second.failed_job_ids

    @pytest.mark.smoke
    def test_delete_batch_job_non_final_state_should_fail(self, ctx, platform_auth_headers):
        """Test deleting batch job in non-final state should fail"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        job_id = str(uuid.uuid4())
        organization = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        user_id = 1

        # Insert test batch job data with non-final state (running state = 1)
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', NULL,
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id, current_time, current_time, current_time,
            user_id, project_id, organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            1,  # Running state (non-final state)
            '{"result": "running"}',
            1,
            'Job is running'
        )

        db.execute(insert_sql, False)

        client = platformcenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)

        # Try to delete the batch job - should fail due to non-final state
        delete_payload = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
            },
            "job_ids": [job_id]
        }
        
        status, _, res_body = client.post("/api/v2/batch-jobs/delete", body=delete_payload, headers=headers)
        print("Delete batch job result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert res_body.success is True
        assert job_id in res_body.failed_job_ids

    @pytest.mark.smoke
    def test_delete_batch_job_final_state_should_success(self, ctx, platform_auth_headers):
        """Test deleting batch job in final state should success and job should not be found after deletion"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        job_id = str(uuid.uuid4())
        organization = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        user_id = 1

        # Insert test batch job data with final state (completed state = 3)
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id, current_time, current_time, current_time, current_time,
            user_id, project_id, organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            3,  # Completed state (final state)
            '{"result": "completed"}',
            1,
            'Job completed successfully'
        )

        db.execute(insert_sql, False)

        client = platformcenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)

        # Delete the batch job - should success due to final state
        delete_payload = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
            },
            "job_ids": [job_id]
        }
        
        status, _, res_body = client.post("/api/v2/batch-jobs/delete", body=delete_payload, headers=headers)
        print("Delete batch job result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert res_body.success is True

        # Try to get the deleted batch job detail - should return 404
        status_check, _, res_body_check = client.get("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        assert status_check == 404

    @pytest.mark.smoke
    def test_list_batch_jobs(self, ctx, platform_auth_headers):
        """Test listing batch jobs with various conditions"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        organization = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        user_id = 1

        # Insert test batch job data - all with user_id=1
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        
        # Job 1 - should match all queries
        job_id_1 = str(uuid.uuid4())
        insert_sql_1 = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id_1, current_time, current_time, current_time, current_time,
            user_id, project_id, organization, 'test_batch_job_1', 'Test batch job 1 description', 'infer_offline',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            1,
            '{"result": "success"}',
            1,
            'Job completed successfully'
        )

        # Job 2 - for testing fuzzy search
        job_id_2 = str(uuid.uuid4())
        insert_sql_2 = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id_2, current_time, current_time, current_time, current_time,
            user_id, project_id, organization, 'another_test_job', 'Another test job description', 'training',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            2,
            '{"result": "running"}',
            1,
            'Job is running'
        )

        # Job 3 - for testing non-matching query
        job_id_3 = str(uuid.uuid4())
        insert_sql_3 = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id_3, current_time, current_time, current_time, current_time,
            user_id, project_id, organization, 'unique_job_name', 'Unique job description', 'evaluation',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            3,
            '{"result": "failed"}',
            1,
            'Job failed'
        )

        db.execute(insert_sql_1, False)
        db.execute(insert_sql_2, False)
        db.execute(insert_sql_3, False)

        client = platformcenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)

        # Test 1: Normal query that should return all jobs (no filters)
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10", headers=headers)
        print("List all batch jobs result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.job_list) == 3
        job_ids = [job.job_id for job in res_body.job_list]
        assert job_id_1 in job_ids
        assert job_id_2 in job_ids
        assert job_id_3 in job_ids
        # Check that all jobs have user_id=1
        for job in res_body.job_list:
            assert job.user_id == '1'

        # Test 2: Query with non-matching field
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&job_name=nonexistent_job", headers=headers)
        print("List batch jobs with non-matching name result: status={}, body={}".format(status, res_body))
        assert status == 200

        # Test 3: Query with partial project name matching (fuzzy search)
        status, _, res_body = client.get("/api/v2/batch-jobs?paging.page=1&paging.page_size=10&job_name=test", headers=headers)
        print("List batch jobs with partial name match result: status={}, body={}".format(status, res_body))
        assert status == 200
        assert len(res_body.job_list) == 2
        job_names = [job.job_name for job in res_body.job_list]
        assert "test_batch_job_1" in job_names
        assert "another_test_job" in job_names
        assert "unique_job_name" not in job_names
        # Check that all jobs have user_id=1
        for job in res_body.job_list:
            assert job.user_id == '1'

    @pytest.mark.smoke
    def test_cancel_single_batch_job_success_and_fail(self, ctx, platform_auth_headers):
        """Test canceling single batch job - first cancel success, second cancel fail"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        job_id = str(uuid.uuid4())
        organization = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        user_id = 1

        # Insert test batch job data with non-final state (running state = 1)
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', NULL,
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id, current_time, current_time, current_time,
            user_id, project_id, organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            1,  # Running state
            '{"result": "running"}',
            1,
            'Job is running'
        )

        db.execute(insert_sql, False)

        client = platformcenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)

        # Cancel the batch job using single cancel API
        cancel_payload = {
            "header": {
                "user": {"id": 1, "username": "admin"},
                "context": {"project_id": project_id, "organization_id": organization}
            }
        }
        
        status, _, res_body = client.post("/api/v2/batch-jobs/{}/cancel".format(job_id), body=cancel_payload, headers=headers)
        print("Cancel single batch job result: status={}, body={}".format(status, res_body))
        assert status == 200

        # Verify the job status has been updated to canceling (6)
        status_check, _, res_body_check = client.get("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        assert status_check == 200
        assert res_body_check.status == "Canceling"  # Canceling state

        # Try to cancel the same job again - should fail due to invalid state
        status_second, _, res_body_second = client.post("/api/v2/batch-jobs/{}/cancel".format(job_id), body=cancel_payload, headers=headers)
        print("Cancel single batch job second time result: status={}, body={}".format(status_second, res_body_second))
        assert status_second == 409  # Conflict status for invalid state

    @pytest.mark.smoke
    def test_delete_single_batch_job_success_and_fail(self, ctx, platform_auth_headers):
        """Test deleting single batch job - first delete success, second delete fail"""
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        # Prepare test data
        db = ctx.pgsql_database("PlatformPgsqlDB")
        project_id="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        job_id = str(uuid.uuid4())
        organization = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        user_id = 1

        # Insert test batch job data with final state (completed state = 3)
        current_time = datetime.now().strftime('%Y-%m-%d %H:%M:%S')
        insert_sql = """
        INSERT INTO batch_jobs (
            job_id, created_at, updated_at, deleted_at, start_time, end_time,
            user_id, project_id, organization_id, job_name, description, job_type,
            path_config, datasets_config, model_config, image_config, runtime_config,
            resource_config, extra_config, status, run_result, version, msg
        ) VALUES (
            '{}', '{}', '{}', NULL, '{}', '{}',
            {}, '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', '{}', '{}', '{}',
            '{}', '{}', {}, '{}', {}, '{}'
        )
        """.format(
            job_id, current_time, current_time, current_time, current_time,
            user_id, project_id, organization, 'test_batch_job', 'Test batch job description', 'infer_offline',
            '{"input_path": "/input", "output_path": "/output"}',
            '{"datasets": []}',
            '[]',
            '{"id": "test_image_id"}',
            '{"envs": {"key": "value"}, "queue_id": "queue_123"}',
            '{"worker": {"resource_type": "CPU", "count": 1}}',
            '{}',
            3,  # Completed state (final state)
            '{"result": "completed"}',
            1,
            'Job completed successfully'
        )

        db.execute(insert_sql, False)

        client = platformcenter.client(endpoint="restful")

        # Prepare request header
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)

        # Delete the batch job using single delete API
        basic_auth_header = header.get_basic_auth_header("admin", "admin")
        headers = header.get_request_header(project=project_id, organization=organization)
        headers.update(basic_auth_header)
        headers["User-ID"] = str(user_id)
        
        status, _, res_body = client.delete("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        print("Delete single batch job result: status={}, body={}".format(status, res_body))
        assert status == 200

        # Try to get the deleted batch job detail - should return 404
        status_check, _, res_body_check = client.get("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        assert status_check == 404

        # Try to delete the same job again - should fail due to not found
        status_second, _, res_body_second = client.delete("/api/v2/batch-jobs/{}".format(job_id), headers=headers)
        print("Delete single batch job second time result: status={}, body={}".format(status_second, res_body_second))
        assert status_second == 404  # Not found status for already deleted job