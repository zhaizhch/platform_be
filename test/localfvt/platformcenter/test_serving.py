import time
import sys

import pytest

from test.localfvt.utils import header

class TestServingManager:

    @pytest.mark.smoke
    def test_serving_service(self, ctx):
        """ Serving Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")

        import uuid
        # Just a fake test
        req_body = {
                    "name": "localfvt-serving-task",
                    "description": "test serving task"
                    }

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        headers = header.get_request_header(project=str(uuid.uuid4()))
        headers.update(basic_auth_header)
        status, _, res_body = client.post("/api/v2/onlineinference", body=req_body, headers=headers)
        assert status == 200
        print(f"创建在线推理成功: {res_body}")

        # 查询推理任务(无条件)
        headers = header.get_request_header(project=str(uuid.uuid4()))
        headers.update(basic_auth_header)
        status, _, res_body = client.get("/api/v2/onlineinference", headers=headers)
        assert status == 200
        print(f"获取在线推理列表成功: {res_body}")

        # 查询推理任务详情(过滤条件)
        headers = header.get_request_header(project=str(uuid.uuid4()))
        headers.update(basic_auth_header)
        test_uuid = "12345678-abcd-7890-abcd-1234567890ab"
        status, _, res_body = client.get(f"/api/v2/onlineinference/{test_uuid}", headers=headers)
        assert status == 200
        print(f"根据ID获取在线推理成功: {res_body}")

        # 删除不存在推理任务 (生成一个假的uuid)
        headers = header.get_request_header(project=str(uuid.uuid4()))
        headers.update(basic_auth_header)
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{uuid.uuid4()}", headers=headers)
        assert status == 404, "删除不存在在线推理失败"

        headers = header.get_request_header(project=str(uuid.uuid4()))
        headers.update(basic_auth_header)
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{test_uuid}", headers=headers)
        assert status == 200
        print(f"根据ID删除在线推理成功: {res_body}")
