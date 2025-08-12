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