import uuid

import pytest
import time
from test.localfvt.utils import header

class TestQuotaGrpcManager:

    @pytest.mark.smoke
    def test_quota_service(self, ctx):
        """ quota Manager grpc service verify test """

        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

        import aipilot.v2.platformcenter.quotamanager.quota_pb2 as quota_pb2
        import aipilot.v2.common.header_pb2 as header_pb2
        import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2

        request = quota_pb2.CreateQuotaRequest(
            header=header_pb2.Header(
                user=header_pb2.User(id=1001)
            ),
            entity_quota=quota_pb2.EntityQuota(
                quota_info=quota_meta_pb2.QuotaInfo(
                    computing_quota_item_list=[
                        quota_meta_pb2.ComputingQuotaRequestItem(
                            machine_model="A100",
                            accelerator_count=1000,
                            cpu_cores=2000,
                            host_mem_mib=2048,
                            priority="high"
                        ),
                        quota_meta_pb2.ComputingQuotaRequestItem(
                            machine_model="A100",
                            accelerator_count=2000,
                            cpu_cores=2000,
                            host_mem_mib=4096,
                            priority="medium"
                        )
                    ],
                    storage_quota=quota_meta_pb2.StorageQuota(
                        development_quota=quota_meta_pb2.StorageQuotaMeta(
                            total_quota=100,
                            share_quota=50
                        ),
                        asset_quota=quota_meta_pb2.StorageQuotaMeta(
                            total_quota=100,
                            share_quota=50
                        )
                    )
                ),
                entity_type="platform",
                entity_id= str(uuid.uuid4()),
            )
        )


        response = client.CreateQuota(request)
        assert len(response.id) > 0, str(response)