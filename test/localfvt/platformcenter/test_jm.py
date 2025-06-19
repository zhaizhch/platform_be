import time
import sys

import pytest

class TestJobManager:

    @pytest.mark.smoke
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

        status, _, res_body = client.post("/api/v1/queue", body=req_body)
        print(res_body)
        assert status == 200