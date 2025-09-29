import time

import pytest

from test.localfvt.utils import header

class TestQuotaManager:

    @pytest.mark.skip(reason="create quota is not supported yet")
    def test_quota_service(self, ctx):
        """ quota Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")

        project_id = 1  # Assuming a project ID is required for the request
        req_body = {"entity_type": "project",
                    "entity_id": project_id}

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        status, _, res_body = client.post("/api/v2/quota", body=req_body, headers=basic_auth_header)
        print(res_body)
        assert status == 200

    @pytest.mark.smoke
    def test_list_physical_machines(self, ctx):
        """ quota Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        db = ctx.pgsql_database("PlatformPgsqlDB")
        db.execute("insert into physical_machine ( cluster_id, creator_id, machine_model, cpu_cores_limit, host_mem_mib_limit, accelerator_count, machine_count)"
                   " values ('e0f58273-ff1f-48a8-afce-682f08037c7d',1001,'A100', 220, 1900, 8, 10)", False)

        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        status, _, res_body = client.get("/api/v2/physical_machine_model",  headers=basic_auth_header)
        print(res_body)
        assert status == 200

        req_body= {
            "physical_machine_model_list":[
                {
                    "machine_model": "A100",
                    "machine_count": 11
                },
            ],
        }
        status, _, res_body = client.put("/api/v2/physical_machine_model", body=req_body,  headers=basic_auth_header)
        print(res_body)
        assert status == 200

        status, _, res_body = client.get("/api/v2/physical_machine_model",  headers=basic_auth_header)
        print(res_body)
        assert status == 200
        assert res_body.items[0].machine_count==11
