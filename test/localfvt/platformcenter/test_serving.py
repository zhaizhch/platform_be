import time
import sys

import pytest

from test.localfvt.utils import header

class TestServingManager:

    # 普通用户视角
    @pytest.mark.smoke
    def test_serving_service(self, ctx, serving_test_task_template):
        """ Serving Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")
        import uuid
        project = str(uuid.uuid4())
        orgnization=str(uuid.uuid4())

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.post("/api/v2/onlineinference", body=serving_test_task_template("test_serving_task_1"), headers=headers)
        assert status == 200
        print(f"创建在线推理成功: {res_body}")
        # 从响应中提取任务 ID
        serving_id = res_body.id

        # 查询推理任务(无条件)
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.get("/api/v2/onlineinference", headers=headers)
        assert status == 200
        assert res_body.paging.total > 0, "查询在线推理列表失败"
        print(f"获取在线推理列表成功: {res_body}")

        # 查询推理任务详情(过滤条件)
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.get(f"/api/v2/onlineinference/{serving_id}", headers=headers)
        assert status == 200
        print(f"根据ID获取在线推理成功: {res_body}")

        test_uuid = "12345678-abcd-7890-abcd-1234567890ef"
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.get(f"/api/v2/onlineinference/{test_uuid}", headers=headers)
        assert status == 404, "查询不存在在线推理失败"

        # 删除不存在推理任务 (生成一个假的uuid)
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{uuid.uuid4()}", headers=headers)
        assert status == 404, "删除不存在在线推理失败"

        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{serving_id}", headers=headers)
        assert status == 200
        print(f"根据ID删除在线推理成功: {res_body}")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        headers = header.get_request_header(project=project,orgnization=orgnization)
        headers.update(basic_auth_header)
        status, _, res_body = client.post("/api/v2/onlineinference", body=serving_test_task_template("@test_serving_task_1"), headers=headers)
        assert status == 400, "创建名字不合法校验失败"