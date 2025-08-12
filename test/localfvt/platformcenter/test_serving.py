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
        print(res_body)
        assert status == 200

        # 删除不存在推理任务 (生成一个假的uuid)
        status, _, res_body = client.delete(f"/api/v2/onlineinference/{uuid.uuid4()}", headers=headers)
        print(res_body)
        assert status == 404