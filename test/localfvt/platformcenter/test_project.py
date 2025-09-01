import pytest
from test.localfvt.utils import header


class TestProjectManager:

    @pytest.mark.smoke
    def test_pm_management_apis(self, ctx, platform_auth_headers):
        """ Project Manager management portal related RESTful test """
        pmc = ctx.grpc_server("QuotaManagerServer")
        platformcenter = ctx.grpc_server("PlatformCenter")
        ctx.start_all()

        client = platformcenter.client(endpoint="restful")


        # 创建组织 - 该case将到达controller端处理
        create_org_body = {
            "name": "test-org1",
            "ownerId": 1,
            "description": "fvt test organization-1",
            "computingQuotaItemList": [
                {
                    "computingResourceSpec":{
                        "machineModel":"fake-model",
                        "acceleratorCount":1,
                        "cpuCores":4,
                        "hostMemMib": 8000
                    },
                    "priority": "guaranteed"
                }
            ],
            "storageQuota":{
                "developmentQuota":{
                    "totalQuota": 20,
                    "shareQuota": 5
                },
                "assetQuota":{
                    "totalQuota": 10,
                    "shareQuota": 2
                }
            }
        }

        status, _, res_body = client.post("/api/v2/org-units/organizations", body=create_org_body, headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"创建组织成功: {res_body}")

        organizationID = res_body.id
        print(f"组织ID: {organizationID}")


        # 查询组织 - 该case仅在platform-center端处理
        status, _, res_body = client.get("/api/v2/org-units/organizations",  headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询组织成功: {res_body}")

        # 根据ID查询组织 - 该case仅在platform-center端处理
        status, _, res_body = client.get(f"/api/v2/org-units/organizations?org_unit_id={organizationID}",  headers=platform_auth_headers["admin"] )
        assert status == 200
        print(f"根据组织ID查询组织成功: {res_body}")
        assert res_body.org_unit_type == "organization"
        assert res_body.org_unit_list[0].id == organizationID
        assert res_body.org_unit_list[0].name == create_org_body['name']
        assert res_body.org_unit_list[0].creator.user_id == '1'
        assert res_body.org_unit_list[0].creator.display_name == 'admin'
        assert res_body.org_unit_list[0].owner.user_id == str(create_org_body['ownerId'])
        assert res_body.org_unit_list[0].owner.display_name == 'admin'
        assert res_body.org_unit_list[0].owner.email == 'admin@test.com'
        assert res_body.org_unit_list[0].status == 'active'


        # 根据状态查询组织 - 该case仅在platform-center端处理
        status, _, res_body = client.get(f"/api/v2/org-units/organizations?status=active",  headers=platform_auth_headers["admin"] )
        assert status == 200
        print(f"根据组织状态查询组织成功: {res_body}")
        assert res_body.org_unit_type == "organization"
        assert res_body.org_unit_list[0].id == organizationID


