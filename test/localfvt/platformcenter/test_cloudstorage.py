import pytest
import json
from test.localfvt.utils import header

class TestCloudStorageManager:

    @pytest.mark.smoke
    @pytest.mark.skip
    def test_get_create_user_token(self, ctx):
        """ cloud-storage Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        client = platformcenter.client(endpoint="restful")

        body = {'response_type': 'JWTToken'}
        basic_auth_header = header.get_basic_auth_header("admin","admin")
        status, _, res_body = client.post("/api/v2/iam/auth/token", body=body, headers=basic_auth_header)
        print(res_body)
        assert status == 200, f"status {status}, res_body {res_body}, headers {header}"

        # 打印格式化请求头
        print("\nget iam token request Headers:")
        print(json.dumps(basic_auth_header, indent=4, ensure_ascii=False, sort_keys=True))
        print("\nget iam token response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        headers = {'authorization': f'Bearer {res_body.jwt_token}'}

        self.get_user(client, headers)
        self.create_user(client, headers)
        self.get_token(client, headers)

    def get_user(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """
        status, _, res_body = client.get("/api/v2/cloudstorage/user", headers=headers)

        # 打印格式化请求头
        print("\nget_user request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\nget_user response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200, f"status {status}, res_body {res_body}, headers {header}"
        assert res_body.status == "unactivated", f"status {status}, res_body {res_body}, headers {header}"

    def create_user(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """

        status, _, res_body = client.post("/api/v2/cloudstorage/user", body={}, headers=headers)

        # 打印格式化请求头
        print("\ncreate_user request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\ncreate_user response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200 , f"status {status}, res_body {res_body}, headers {header}"
        assert res_body.status == "activated", f"status {status}, res_body {res_body}, headers {header}"

    def get_token(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """

        status, _, res_body = client.get("/api/v2/cloudstorage/token", headers=headers)

        # 打印格式化请求头
        print("\nget_token request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\nget_token response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200 , f"status {status}, res_body {res_body}, headers {header}"
