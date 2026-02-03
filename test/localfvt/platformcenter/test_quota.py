import time

import pytest

from test.localfvt.utils import header

class TestQuotaManager:

    @pytest.mark.smoke
    def test_quota(self, ctx):
        """ quota Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()
        client = platformcenter.client(endpoint="restful")

        # get project quota
        project_id = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get(f"/api/v2/quota?entity_type=project&entity_id={project_id}", headers=basic_auth_header)
        assert status == 200
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["high"].accelerator_count == 8
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["guaranteed"].accelerator_count == 16
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["nonguaranteed"].accelerator_count == 8
        assert res_body.available.storage_quota.development_quota.total_quota == "100"
        assert vars(res_body.quota.computing_quota_map)["A100-1"].accelerator_package.machine_model == "A100-1"
        assert vars(res_body.quota.computing_quota_map)["A100-1"].accelerator_package.accelerator_count == 1
        assert vars(res_body.quota.computing_quota_map)["A100-1"].accelerator_package.cpu_cores == 30
        assert vars(res_body.quota.computing_quota_map)["A100-1"].accelerator_package.host_mem_mib == "8192"
        # get platform quota, don;t need entity_id
        status, _, res_body = client.get(f"/api/v2/quota?entity_type=platform", headers=basic_auth_header)
        assert status == 200
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["high"].accelerator_count == 16
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["guaranteed"].accelerator_count == 24
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["nonguaranteed"].accelerator_count == 8
        assert res_body.quota.storage_quota.development_quota.total_quota == "6000"
        assert res_body.quota.storage_quota.asset_quota.total_quota == "11000"
        # get queue's quota
        queue_id = "c3d4e5f6-a7b8-4901-cdef-345678901234"
        status, _, res_body = client.get(f"/api/v2/quota?entity_type=queue&entity_id={queue_id}", headers=basic_auth_header)
        assert status == 200
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["high"].accelerator_count == 8
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["guaranteed"].accelerator_count == 16
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["nonguaranteed"].accelerator_count == 8
        # update queue's computing quota
        req_body= {
            "entity_type": "queue",
            "entity_id": "c3d4e5f6-a7b8-4901-cdef-345678901234",
            "computing_quota_items": [
                {
                    "priority": "high",
                    "resource_spec": {
                        "machine_model": "A100-1",
                        "cpu_cores": 240,
                        "host_mem_mib": 64000,
                        "accelerator_count": 8
                    }
                },
                {
                    "priority": "guaranteed",
                    "resource_spec": {
                        "machine_model": "A100-1",
                        "cpu_cores": 240,
                        "host_mem_mib": 64000,
                        "accelerator_count": 8
                    }
                },
                {
                    "priority": "nonguaranteed",
                    "resource_spec": {
                        "machine_model": "A100-1",
                        "cpu_cores": 240,
                        "host_mem_mib": 64000,
                        "accelerator_count": 8
                    }
                },
            ]
        }
        status, _, res_body = client.put("/api/v2/computing_quota", body=req_body, headers=basic_auth_header)
        assert status == 200

        # 验证是否修改成功
        status, _, res_body = client.get(f"/api/v2/quota?entity_type=queue&entity_id={queue_id}", headers=basic_auth_header)
        assert status == 200
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["high"].accelerator_count == 8
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["guaranteed"].accelerator_count == 8 # 这里被修改为了8
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["nonguaranteed"].accelerator_count == 8

        # update platform storage quota
        req_body= {
            "entity_type": "platform",
            "storage_quota": {
                "development_quota": {
                    "total_quota": 6000,
                    "share_quota": 2000
                },
                "asset_quota": {
                    "total_quota": 12000,
                    "share_quota": 3000
                }
            }
        }
        status, _, res_body = client.put("/api/v2/storage_quota", body=req_body, headers=basic_auth_header)
        assert status == 200
        # verify
        status, _, res_body = client.get(f"/api/v2/quota?entity_type=platform", headers=basic_auth_header)
        assert status == 200
        assert res_body.quota.storage_quota.development_quota.total_quota == "6000" # 修改之前是5000
        assert res_body.quota.storage_quota.asset_quota.total_quota == "12000" # 修改之前是10000

        # get available quota
        status, _, res_body = client.get("/api/v2/available_quota?entity_type=platform", headers=basic_auth_header)
        assert status == 200
        assert vars(res_body.computing_quota_map)["A100-1"].accelerator_package.machine_model == "A100-1"
        assert vars(res_body.computing_quota_map)["A100-1"].accelerator_package.accelerator_count == 1
        assert vars(res_body.computing_quota_map)["A100-1"].accelerator_package.cpu_cores == 30
        assert vars(res_body.computing_quota_map)["A100-1"].accelerator_package.host_mem_mib == "8192"
        assert res_body.storage_quota.asset_quota.total_quota == "1000"

        # list quota tree
        status, _, res_body = client.get("/api/v2/quota/tree", headers=basic_auth_header)
        assert status == 200
        assert res_body.entity_type == "platform"
        assert vars(vars(res_body.quota.computing_quota_map)["A100-1"].priority_quota_map)["high"].accelerator_count == 16
        assert len(res_body.children) == 2
        assert res_body.children[0].entity_type == "organization"
        assert len(res_body.children[0].children) == 2
        assert res_body.children[0].children[0].entity_type == "project"

        basic_auth_header_2 = header.get_basic_auth_header("testuser-3","testuser-3")
        basic_auth_header_2["In-Management-Mode"] = True
        status, _, res_body = client.get("/api/v2/quota/tree", headers=basic_auth_header_2)
        assert status == 200
        assert hasattr(res_body, "quota") == False
        assert len(res_body.children) == 1
        assert len(res_body.children[0].children) ==2

        basic_auth_header_3 = header.get_basic_auth_header("testuser-10","testuser-10")
        basic_auth_header_3["In-Management-Mode"] = True
        basic_auth_header_3["Accept-Language"] = "zh"
        status, _, res_body = client.get("/api/v2/quota/tree", headers=basic_auth_header_3)
        assert res_body.message == "用户没有查看配额的权限"
        assert status == 403

        #  查询套餐
        status, _, res_body = client.get("/api/v2/accelerator_package",  headers=basic_auth_header)
        assert status == 200
        assert len(res_body.items) == 3
        assert vars(res_body.items[0].resource_spec)["machine_model"] == "A100-1"
        assert vars(res_body.items[0].resource_spec)["accelerator_count"] == 1
        assert vars(res_body.items[0].resource_spec)["cpu_cores"] == 30
        assert vars(res_body.items[0].resource_spec)["host_mem_mib"] == "8192"
        assert res_body.items[0].max_accelerator_count == 8

    @pytest.mark.smoke
    def test_list_physical_machines(self, ctx):
        """ quota Manager external RESTful verify test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get("/api/v2/physical_machine_model",  headers=basic_auth_header)
        assert status == 200

        req_body= {
            "physical_machine_model_list":[
                {
                    "machine_model": "A100-1",
                    "machine_count": 11
                },
            ],
        }
        status, _, res_body = client.put("/api/v2/physical_machine_model", body=req_body,  headers=basic_auth_header)
        assert status == 200

        status, _, res_body = client.get("/api/v2/physical_machine_model",  headers=basic_auth_header)
        assert status == 200
        assert len(res_body.items)==3
        for item in res_body.items:
            if item.resource_detail.resource_spec.machine_model=="A100-1":
                assert item.machine_count==11
            assert item.resource_detail.vendor =="nvidia"
            assert item.resource_detail.rdma_shared_count == 1000
            assert item.resource_detail.arch == "x86_64"

    @pytest.mark.smoke
    def test_list_queue_computing_quota(self, ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get("/api/v2/queues/computing_quota?"
                                         "project_id=b2c3d4e5-f6a7-4891-bcde-f23456789012",  headers=basic_auth_header)
        assert status == 200
        assert len(res_body.items) == 2

    #     普通用户也可以查看自己所在项目的所有队列的计算配额（包括自己不在的队列）
        basic_auth_header = header.get_basic_auth_header("testuser-4","testuser-4")
        basic_auth_header["In-Management-Mode"] = False
        status, _, res_body = client.get("/api/v2/queues/computing_quota?"
                                         "project_id=b2c3d4e5-f6a7-4891-bcde-f23456789012",  headers=basic_auth_header)
        assert status == 200
        assert len(res_body.items) == 2

    @pytest.mark.smoke
    def test_get_physical_storage_size(self, ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("admin","admin")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get("/api/v2/physical_storage_size",  headers=basic_auth_header)
        assert status == 200
        assert res_body.physical_storage_size_gib == '1000'

    @pytest.mark.smoke
    def test_get_user_storage_quota(self, ctx):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        quotamanager = ctx.grpc_server("QuotaManagerServer")
        quotamanager.start()

        client = platformcenter.client(endpoint="restful")

        basic_auth_header = header.get_basic_auth_header("testuser-3","testuser-3")
        basic_auth_header["In-Management-Mode"] = True
        status, _, res_body = client.get("/api/v2/storage_quota/b2c3d4e5-f6a7-4891-bcde-f23456789012/user/5",
                                         headers=basic_auth_header)
        assert status == 200
        assert res_body.quota.development_storage_quota_gib == '100'
        assert res_body.quota.asset_storage_quota_gib == '200'
        assert res_body.used.asset_storage_used_bytes == '17862655076'