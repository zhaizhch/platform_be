import uuid

import pytest

from test.localfvt.utils import header

class TestAuthManager:

    @pytest.mark.smoke
    def test_list_role(self, ctx):
        """ auth Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get("/api/v2/iam/permissions?permission_name=View", headers=basic_auth_header)
        assert status == 200
        assert len(res_body.permission_info_list) == 19

        basic_auth_header["Project-ID"] = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        status, _, res_body = client.get("/api/v2/iam/roles?role_name=ProjectAdmin&list_permissions=True&role_type=project&page.page=0&page.page_size=10", headers=basic_auth_header)
        assert status == 200
        assert len(res_body.role_info_list) == 1
        assert len(res_body.role_info_list[0].permission_info_list) == 40

        # get project type roles without specify project id but with user that has permission
        basic_auth_header["Project-ID"] =""
        status, _, res_body = client.get("/api/v2/iam/roles?role_name=ProjectAdmin&list_permissions=True&role_type=project&page.page=0&page.page_size=10", headers=basic_auth_header)
        assert status == 200
        assert len(res_body.role_info_list) == 1
        assert len(res_body.role_info_list[0].permission_info_list) == 40

        # get queue type roles without specify project id but with user that has permission
        basic_auth_header["Project-ID"] =""
        status, _, res_body = client.get("/api/v2/iam/roles?role_type=queue&page.page=0&page.page_size=10",
        headers=basic_auth_header)
        assert status == 200
        assert len(res_body.role_info_list) == 2

        # query role with not existing name
        status, _, res_body = client.get("/api/v2/iam/roles?role_name=Fake&role_type=project&page.page=0&page.page_size=10", headers=basic_auth_header)
        assert status == 200
        not hasattr(res_body,'role_info_list')

        status, _, res_body = client.get("/api/v2/iam/roles/1/permissions", headers=basic_auth_header)
        assert status == 200
        assert len(res_body.permission_info_list) == 53

        # get organization type roles as global normal user
        header_guest = header.get_basic_auth_header("guest","Letmein123")
        status, _, res_body = client.get("/api/v2/iam/roles?role_type=organization", headers=header_guest)
        assert status == 403
        # get organization type roles as global admin
        update_roles_body = {"role_id_list": [1]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/100/roles",
            body=update_roles_body,
            headers=basic_auth_header,
        )
        assert status == 200
        status, _, res_body = client.get("/api/v2/iam/roles?role_type=organization", headers=header_guest)
        assert status == 200
        assert len(res_body.role_info_list) == 3

    @pytest.mark.smoke
    def test_api_key(self, ctx):
        """ auth Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        req_body = {
            "response_type": "APIKey",
            "valid_period": "3d",
            "description": "api key for test"
        }
        status, _, res_body = client.post("/api/v2/iam/auth/token", body=req_body, headers=basic_auth_header)
        assert status == 200

        # 测试bearer的方式通过拦截器解析出userName和userID
        key = res_body.api_key
        bearer_auth_header = {'In-Management-Mode': 'true', 'Authorization': f'Bearer {key}'}

        status, _, res_body = client.post("/api/v2/iam/auth/token", body=req_body, headers=bearer_auth_header)
        assert status == 200

        # 测试APIKey的方式通过拦截器解析出userName和userID
        apikey_auth_header = {'In-Management-Mode': 'true', 'Authorization': f'APIKey {key}'}

        status, _, res_body = client.post("/api/v2/iam/auth/token", body=req_body, headers=apikey_auth_header)
        assert status == 200

        # 测试login
        status, _, res_body = client.post("/api/v2/iam/auth/token/login", body=req_body, headers=bearer_auth_header)
        assert status == 200
        status, _, res_body = client.post("/api/v2/iam/auth/token/login", body=req_body, headers=basic_auth_header)
        assert status == 200
        status, _, res_body = client.post("/api/v2/iam/auth/token/login", body=req_body, headers=apikey_auth_header)
        assert status == 200

        # 测试refresh
        status, _, res_body = client.post("/api/v2/iam/auth/token/refresh", body=req_body, headers=bearer_auth_header)
        assert status == 200
        apikey_auth_header['Authorization']= f'APIKey {res_body.api_key}'
        status, _, res_body = client.post("/api/v2/iam/auth/token/refresh", body=req_body, headers=apikey_auth_header)
        assert status == 200

        # 测试api-key列表
        apikey_auth_header['Authorization']= f'APIKey {res_body.api_key}'
        status, _, res_body2 = client.get("/api/v2/iam/api_key?paging.page=1&paging.page_size=10",
                                         headers=apikey_auth_header)
        assert status == 200
        assert len(res_body2.items) ==3
        assert res_body2.items[0].key != ""
        print(res_body2)

        # 删除apikey
        status, _, res_body = client.delete(f"/api/v2/iam/auth/{res_body.key_id}", headers=apikey_auth_header)
        assert status == 200
        # 删除apikey后，则认证失败，无法登陆
        status, _, res_body = client.post("/api/v2/iam/auth/token/login", body=req_body, headers=apikey_auth_header)
        assert status == 401


    @pytest.mark.smoke
    def test_task_api_key(self, ctx):
        """ auth Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        grpc_client = platformcenter.client(endpoint="grpc", service="AuthManagerService")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True

        import aipilot.v2.platformcenter.authmanager.auth_message_pb2 as auth_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        request = auth_pb2.CreateTaskAPIKeyRequest(
            header=header_pb2.Header(
                token="Basic YWRtaW46YWRtaW4=",
            ),
            task_id=str(uuid.uuid4()),
            valid_period="3d",
        )
        response = grpc_client.CreateTaskAPIKey(request)
        assert len(response.id) > 0, str(response)
        assert len(response.task_api_key) > 0, str(response)
        assert response.expired_time > 0, str(response)
        print(response)

        # 获取api key
        get_request = auth_pb2.GetTaskAPIKeyRequest(
            header=header_pb2.Header(
                token="Basic YWRtaW46YWRtaW4=",
            ),
            task_id =request.task_id
        )
        get_response = grpc_client.GetTaskAPIKey(get_request)
        assert get_response.task_api_key == response.task_api_key, str(get_response)
        assert get_response.expired_time == response.expired_time, str(get_response)
        assert get_response.id == response.id, str(get_response)
        print(get_response)

        # 删除api key
        delete_request = auth_pb2.DeleteTaskAPIKeyRequest(
            header=header_pb2.Header(
                token="Basic YWRtaW46YWRtaW4=",
            ),
            task_id =request.task_id
        )
        delete_response = grpc_client.DeleteTaskAPIKey(delete_request)
        assert delete_response.id == request.task_id, str(delete_response)
