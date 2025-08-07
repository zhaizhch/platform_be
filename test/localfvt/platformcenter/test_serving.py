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

        # Just a fake test
        req_body = {
                    "name": "localfvt-serving-task",
                    "description": "test serving task"
                    }

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        status, _, res_body = client.post("/api/v2/onlineinference", body=req_body, headers=basic_auth_header)
        print(res_body)
        assert status == 200