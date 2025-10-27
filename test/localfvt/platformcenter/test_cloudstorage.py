import pytest
import json
import sys
import requests

from urllib.parse import urlparse
from test.framework import utils
from test.localfvt.utils import header

class TestCloudStorageManager:

    @pytest.mark.smoke
    def test_get_create_user_token(self, ctx):
        """ cloud-storage Manager external RESTful verify test """
        if sys.platform == 'darwin':
            print("当前系统是 macOS[darwin]，由于Minio在macOS某些新版本中创建用户时，存在参数解析异常的问题，因此忽略个人网盘的pytest")
            return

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
        self.get_user_after_create(client, headers)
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

    def get_user_after_create(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """
        status, _, res_body = client.get("/api/v2/cloudstorage/user", headers=headers)

        # 打印格式化请求头
        print("\nget_user request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\nget_user response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200, f"status {status}, res_body {res_body}, headers {header}"
        assert res_body.cookie != None, f"empty cookie, res_body {res_body}, headers {header}"
        assert res_body.status == "activated", f"status {status}, res_body {res_body}, headers {header}"
        assert res_body.redirect_url != None, f"empty redirect_url, res_body {res_body}, headers {header}"

        # 解析console browser连接，获取host，port，拼接出console查询桶列表的接口链接
        parsed = urlparse(res_body.redirect_url)
        bucketsUrl = f"http://{parsed.hostname}:{parsed.port}/api/v1/buckets"
        if parsed.port == None:
            bucketsUrl = f"http://{parsed.hostname}/api/v1/buckets"
        headers = {'cookie': res_body.cookie}
        # minio console桶列表查询接口验证
        response = requests.get(bucketsUrl, headers=headers)
        res_body = utils.json_to_object(response.text)
        print("\nGet Buckets Status:", response.status_code)
        print("\nGet Buckets Response:")
        print(json.dumps(vars(res_body), default=lambda o: o.__dict__, indent=4, ensure_ascii=False, sort_keys=True))

        assert response.status_code == 200, f"status {status}, res_body {res_body}, headers {header}"
        assert res_body.total == 1, f"total != 1, res_body {res_body}, headers {header}"

    def create_user(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """

        status, _, res_body = client.post("/api/v2/cloudstorage/user", body={}, headers=headers)

        # 打印格式化请求头
        print("\ncreate_user request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\ncreate_user response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200 , f"status {status}, res_body {res_body}, headers {header}"
        assert res_body.cookie != None, f"empty cookie, res_body {res_body}, headers {header}"
        assert res_body.status == "activated", f"status {status}, res_body {res_body}, headers {header}"
        assert res_body.redirect_url != None, f"empty redirect_url, res_body {res_body}, headers {header}"

    def get_token(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """

        status, _, res_body = client.get("/api/v2/cloudstorage/token", headers=headers)

        # 打印格式化请求头
        print("\nget_token request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\nget_token response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200 , f"status {status}, res_body {res_body}, headers {header}"
        assert res_body.expiration != None, f"empty expiration, res_body {res_body}, headers {header}"
        assert res_body.access_key_id != None, f"empty access_key_id, res_body {res_body}, headers {header}"
        assert res_body.secret_access_key != None, f"empty secret_access_key, res_body {res_body}, headers {header}"
