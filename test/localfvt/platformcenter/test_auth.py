import pytest

from test.localfvt.utils import header

class TestAuthManager:

    @pytest.mark.smoke
    def test_list_role(self, ctx):
        """ auth Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get("/api/v2/iam/permissions?permission_name=View", headers=basic_auth_header)
        assert status == 200
        assert len(res_body.permission_info_list) == 19


        status, _, res_body = client.get("/api/v2/iam/roles?role_name=ProjectAdmin&list_permissions=True&role_type=project&page.page=0&page.page_size=10", headers=basic_auth_header)
        assert status == 200
        assert len(res_body.role_info_list) == 1
        assert len(res_body.role_info_list[0].permission_info_list) == 41

        status, _, res_body = client.get("/api/v2/iam/roles/1/permissions", headers=basic_auth_header)
        assert status == 200
        assert len(res_body.permission_info_list) == 34
