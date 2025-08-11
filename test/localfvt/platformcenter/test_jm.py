import time
import sys

import pytest

from test.localfvt.utils import header

class TestJobManager:

    @pytest.mark.skip(reason="create queue is obsolete already")
    def test_jm_service(self, ctx):
        """ Job Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")

        req_body = {"nativeCluster": "cluster001",
                    "name": "queue001",
                    "description": "test",
                    "creatorId": 1,
                    "users": [1, 2]}

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        status, _, res_body = client.post("/api/v2/queue", body=req_body, headers=basic_auth_header)
        print(res_body)
        assert status == 200