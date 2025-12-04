import tempfile
from time import time

import pytest
import json
import sys
import requests

from urllib.parse import urlparse
from test.framework import utils
from test.localfvt.utils import header, pretty_print_json

class TestCloudStorageManager:

    @pytest.mark.smoke
    def test_cloudstroage_basic(self, ctx, platform_auth_headers):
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
        self.user_list(client, ctx, platform_auth_headers)

    def get_user(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """
        status, _, res_body = client.get("/api/v2/cloudstorage/user", headers=headers)

        # 打印格式化请求头
        print("\nget_user request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\nget_user response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200, f"status {status}, res_body {res_body}, headers {headers}"
        assert res_body.status == "unactivated", f"status {status}, res_body {res_body}, headers {headers}"

    def get_user_after_create(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """
        status, _, res_body = client.get("/api/v2/cloudstorage/user", headers=headers)

        # 打印格式化请求头
        print("\nget_user request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\nget_user response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200, f"status {status}, res_body {res_body}, headers {headers}"
        assert res_body.cookie != None, f"empty cookie, res_body {res_body}, headers {headers}"
        assert res_body.status == "activated", f"status {status}, res_body {res_body}, headers {headers}"
        assert res_body.redirect_url != None, f"empty redirect_url, res_body {res_body}, headers {headers}"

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

        assert response.status_code == 200, f"status {status}, res_body {res_body}, headers {headers}"
        assert res_body.total == 1, f"total != 1, res_body {res_body}, headers {headers}"

    def create_user(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """

        status, _, res_body = client.post("/api/v2/cloudstorage/user", body={}, headers=headers)

        # 打印格式化请求头
        print("\ncreate_user request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\ncreate_user response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200 , f"status {status}, res_body {res_body}, headers {headers}"
        assert res_body.cookie != None, f"empty cookie, res_body {res_body}, headers {headers}"
        assert res_body.status == "activated", f"status {status}, res_body {res_body}, headers {headers}"
        assert res_body.redirect_url != None, f"empty redirect_url, res_body {res_body}, headers {headers}"

    def get_token(self, client, headers):
        """ cloud-storage Manager external RESTful verify test """

        status, _, res_body = client.get("/api/v2/cloudstorage/token", headers=headers)

        # 打印格式化请求头
        print("\nget_token request Headers:")
        print(json.dumps(headers, indent=4, ensure_ascii=False, sort_keys=True))
        print("\nget_token response:")
        print(json.dumps(vars(res_body), indent=4, ensure_ascii=False, sort_keys=True))

        assert status == 200 , f"status {status}, res_body {res_body}, headers {headers}"
        assert res_body.expiration != None, f"empty expiration, res_body {res_body}, headers {headers}"
        assert res_body.access_key_id != None, f"empty access_key_id, res_body {res_body}, headers {headers}"
        assert res_body.secret_access_key != None, f"empty secret_access_key, res_body {res_body}, headers {headers}"

    def user_list(self, client, ctx, platform_auth_headers):
        """ cloud-storage Manager external RESTful verify test """
        basic_auth_header = platform_auth_headers["admin"]
        basic_auth_header['In-Management-Mode'] = True
        status, _, res_body = client.get("/api/v2/cloudstorage/users", headers=basic_auth_header)

        # 未上传文件时应该只有配额
        assert status == 200 , f"status {status}, res_body {res_body}, headers {basic_auth_header}"
        assert len(res_body.list) == 1, f"len(res_body.list) expect 1, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"
        assert res_body.list[0].quota == '5368709120', f"quota should be 5368709120, got {pretty_print_json(res_body)}"
        assert getattr(res_body.list[0], 'quota_used', 0) == 0, f'quota_used should be 0, got {pretty_print_json(res_body)}'
        assert getattr(res_body.list[0], 'objects_count', 0) == 0, f'objects_count should be 0, got {pretty_print_json(res_body)}'
        print("\nuser_list response:")
        print(pretty_print_json(res_body))

        test_bucket = 'user-1' #对应admin用户，因为admin的ID是1
        test_data = b"Hello MinIO, this is bytes upload."
        test_file = f'test-file-{time()}'
        print("\nTest file name:", test_file)
        self.create_test_data(ctx, test_bucket, test_file, test_data)

        status, _, res_body = client.get("/api/v2/cloudstorage/users", headers=basic_auth_header)

        # 上传1个文件后已用空间应该与test_data对应，对象数应该是1
        assert status == 200 , f"status {status}, res_body {res_body}, headers {basic_auth_header}"
        assert len(res_body.list) == 1, f"len(res_body.list) expect 1, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"
        assert res_body.list[0].quota == '5368709120', f"quota should be 5368709120, got {pretty_print_json(res_body)}"
        assert getattr(res_body.list[0], 'quota_used', 0) == str(len(test_data)), f'quota_used should be 0, got {pretty_print_json(res_body)}'
        assert getattr(res_body.list[0], 'objects_count', 1) == '1', f'objects_count should be 1, got {pretty_print_json(res_body)}'
        print("\nuser_list response:")
        print(pretty_print_json(res_body))

        test_file = f'test-file-{time()}'
        print("\nTest file name:", test_file)
        self.create_test_data(ctx, test_bucket, test_file, test_data)

        status, _, res_body = client.get("/api/v2/cloudstorage/users", headers=basic_auth_header)

        # 上传2个文件后已用空间应该与2倍的test_data字节数对应，对象数应该是2
        assert status == 200 , f"status {status}, res_body {res_body}, headers {basic_auth_header}"
        assert len(res_body.list) == 1, f"len(res_body.list) expect 1, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"
        assert res_body.list[0].quota == '5368709120', f"quota should be 5368709120, got {pretty_print_json(res_body)}"
        assert getattr(res_body.list[0], 'quota_used', 0) == str(len(test_data)*2), f'quota_used should be 0, got {pretty_print_json(res_body)}'
        assert getattr(res_body.list[0], 'objects_count', 1) == '2', f'objects_count should be 2, got {pretty_print_json(res_body)}'
        print("\nuser_list response:")
        print(pretty_print_json(res_body))

        # 用户名模糊匹配到数据
        status, _, res_body = client.get("/api/v2/cloudstorage/users?user_name=ad", headers=basic_auth_header)
        assert status == 200 , f"status {status}, res_body {res_body}, headers {basic_auth_header}"
        assert len(res_body.list) == 1, f"len(res_body.list) expect 1, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"

        # 用户名模糊匹配未匹配到数据
        status, _, res_body = client.get("/api/v2/cloudstorage/users?user_name=han", headers=basic_auth_header)
        assert status == 200 , f"status {status}, res_body {res_body}, headers {basic_auth_header}"
        assert len(getattr(res_body, 'list', [])) == 0, f"len(res_body.list) expect 0, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"

        print(platform_auth_headers)
        self.create_user(client, platform_auth_headers['testuser-1'])
        self.create_user(client, platform_auth_headers['testuser-2'])
        self.create_user(client, platform_auth_headers['testuser-3'])
        self.create_user(client, platform_auth_headers['testuser-4'])

        # 用户名模糊匹配到数据
        status, _, res_body = client.get("/api/v2/cloudstorage/users?user_name=user", headers=basic_auth_header)
        assert status == 200 , f"status {status}, res_body {res_body}, headers {basic_auth_header}"
        assert len(res_body.list) == 4, f"len(res_body.list) expect 4, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"

        # 数据分页
        status, _, res_body = client.get("/api/v2/cloudstorage/users?paging.page=1&paging.page_size=3", headers=basic_auth_header)
        assert status == 200 , f"status {status}, res_body {res_body}, headers {basic_auth_header}"
        assert len(res_body.list) == 3, f"len(res_body.list) expect 3, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"
        assert int(res_body.paging.total) == 5, f"res_body.paging.total expect 5, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"

        # 模糊匹配数据分页
        status, _, res_body = client.get("/api/v2/cloudstorage/users?user_name=user&paging.page=1&paging.page_size=2", headers=basic_auth_header)
        assert status == 200 , f"status {status}, res_body {res_body}, headers {basic_auth_header}"
        assert len(res_body.list) == 2, f"len(res_body.list) expect 2, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"
        assert int(res_body.paging.total) == 4, f"res_body.paging.total expect 4, res_body {pretty_print_json(res_body)}, headers {basic_auth_header}"

    def create_test_data(self, ctx, test_bucket, test_file, test_data):
        """ cloud-storage Manager external RESTful verify test """

        client = ctx.minio_server("PlatformMinio")
        client.create_test_data(test_bucket,test_file, test_data)

