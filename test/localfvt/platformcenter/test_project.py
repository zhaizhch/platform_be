import pytest
from test.localfvt.utils import header


class TestProjectManager:

    @pytest.mark.smoke
    def test_pm_management_apis(self, ctx, platform_auth_headers):
        """ Project Manager management portal related RESTful test """
        pmc = ctx.grpc_server("QuotaManagerServer")
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        pmc.start()

        client = platformcenter.client(endpoint="restful")

        print(f"=================组织项目队列管理生命周期测试 Start =================")

        print(f"✅ [1] 创建组织 test-org1：")
        # 创建组织 - 该case将到达controller端处理
        create_org_body = {
            "name": "test-org1",
            "ownerId": 1,
            "description": "fvt test organization-1",
            "computingQuotaItemList": [
                {
                    "resourceSpec":{
                        "machineModel":"A100",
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


        print(f"✅ [2] 在组织test-org1中创建项目test-org1-project1：")
        create_project_body = {
            "name": "test-org1-project1",
            "ownerId": 1,
            "description": "test-org1-project1 in organization test-org1",
            "parentId": organizationID,
            "computingQuotaItemList": [
                {
                    "resourceSpec":
                    {
                        "machineModel":"A100",
                        "acceleratorCount":1,
                        "cpuCores":1,
                        "hostMemMib": 2000
                    },
                    "priority": "guaranteed"
                }
            ],
            "storageQuota":
            {
                "developmentQuota":
                {
                    "totalQuota": 10,
                    "shareQuota": 3
                },
                "assetQuota":
                {
                    "totalQuota": 5,
                    "shareQuota": 1
                }
            }
        }

        status, _, res_body = client.post("/api/v2/org-units/projects", body=create_project_body, headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"创建项目成功: {res_body}")
        projectID = res_body.id
        print(f"项目ID: {projectID}")

        # 在项目中创建队列
        print(f"✅ [3] 在项目test-org1-project1中创建队列test-org1-project1-queue1：")
        create_queue_body = {
            "name": "test-org1-project1-queue1",
            "description": "test-org1-project1-queue1 in test-org1-project1",
            "computingQuota": {
                "resourceSpec":{
                    "machineModel":"fake-model",
                    "acceleratorCount":1,
                    "cpuCores":1,
                    "hostMemMib": 2000
                },
                "priority": "guaranteed"
            }
        }

        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queue", body=create_queue_body, headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"创建队列成功: {res_body}")
        queueID = res_body.id
        print(f"队列ID: {queueID}")

        print(f"✅ [4] 查询已创建的项目和队列")
        # 查询组织中的项目列表
        status, _, res_body = client.get(f"/api/v2/org-units/projects?parentId={organizationID}", headers=platform_auth_headers["admin"])
        assert status == 200
        assert res_body.org_unit_list[0].id == projectID
        print("验证根据组织ID查询项目成功")


        # 查询项目中的队列列表
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues", headers=platform_auth_headers["admin"])
        assert status == 200
        assert res_body.queue_info_list[0].id == queueID
        print("验证队列查询成功")

        # 根据ID查询项目详情
        status, _, res_body = client.get(f"/api/v2/org-units/projects?org_unit_id={projectID}", headers=platform_auth_headers["admin"])
        assert status == 200
        assert res_body.org_unit_list[0].id == projectID
        assert res_body.org_unit_list[0].name == "test-org1-project1"
        assert res_body.org_unit_list[0].status == "active"
        print("查询项目详情成功")

        # 根据ID查询队列详情
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues?queue_id={queueID}", headers=platform_auth_headers["admin"])
        assert status == 200
        assert res_body.queue_info_list[0].id == queueID
        assert res_body.queue_info_list[0].name == "test-org1-project1-queue1"
        assert res_body.queue_info_list[0].status == "active"
        print("查询队列详情成功")

        print(f"✅ [5] 查询、创建和修改组织成员")
        # 查询组织成员
        status, _, res_body = client.get(f"/api/v2/org-units/organizations/{organizationID}/members", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询组织成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 1
        assert res_body.member_roles_list[0].user_info.user_id == '1'
        assert res_body.member_roles_list[0].is_owner == True
        assert len(res_body.member_roles_list[0].role_list) == 1
        assert res_body.member_roles_list[0].role_list[0].name == "OrganizationAdmin"

        # 新增组织成员
        add_member_body = {
            "operation": "add",
            "member_roles_list": [
               {
                  "user_id": 2,
                  "role_id_list": [4,5]
               }
            ]
        }

        status, _, res_body = client.post(f"/api/v2/org-units/organizations/{organizationID}/members", body=add_member_body, headers=platform_auth_headers["admin"])
        assert status == 200

        status, _, res_body = client.get(f"/api/v2/org-units/organizations/{organizationID}/members", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询新增后的组织成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 2
        assert res_body.member_roles_list[0].user_info.user_id == '2'
        assert len(res_body.member_roles_list[0].role_list) == 2
        assert res_body.member_roles_list[0].role_list[0].name in ["OrganizationNormalUser","OrganizationReportingAnalyst"]
        assert res_body.member_roles_list[0].role_list[1].name in ["OrganizationNormalUser","OrganizationReportingAnalyst"]

        # 修改组织成员
        modify_member_body = {
           "operation": "modify",
           "member_roles_list": [
                {
                   "user_id": 1,
                   "role_id_list": [2]
                }
           ]
        }
        status, _, res_body = client.post(f"/api/v2/org-units/organizations/{organizationID}/members", body=modify_member_body, headers=platform_auth_headers["admin"])
        assert status == 400
        print(f"修改组织负责人角色不允许: {res_body}")

        # 修改组织负责人
        print("修改组织负责人")
        modify_organization_body = {
            "description":"这是一个长度为500的描述-中aB3._-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
            "owner_id":2
        }
        status, _, res_body = client.post(f"/api/v2/org-units/organizations/{organizationID}", body=modify_organization_body, headers=platform_auth_headers["admin"])
        assert status == 200
        status, _, res_body = client.get(f"/api/v2/org-units/organizations/{organizationID}/members?name=guest", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询新的组织负责人具有组织管理员角色: {res_body}")
        assert len(res_body.member_roles_list) == 1
        assert res_body.member_roles_list[0].user_info.user_id == '2'
        assert len(res_body.member_roles_list[0].role_list) == 2
        assert res_body.member_roles_list[0].role_list[0].name in ["OrganizationAdmin","OrganizationReportingAnalyst"]
        assert res_body.member_roles_list[0].role_list[1].name in ["OrganizationAdmin","OrganizationReportingAnalyst"]

        status, _, res_body = client.post(f"/api/v2/org-units/organizations/{organizationID}/members", body=modify_member_body, headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"修改原组织负责人成功: {res_body}")

        print(f"✅ [6] 查询和创建项目成员")
        # 查询项目成员
        status, _, res_body = client.get(f"/api/v2/org-units/projects/{projectID}/members", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询项目成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 1
        assert res_body.member_roles_list[0].user_info.user_id == '1'
        assert res_body.member_roles_list[0].is_owner == True
        assert len(res_body.member_roles_list[0].role_list) == 1
        assert res_body.member_roles_list[0].role_list[0].name == "ProjectAdmin"

        # 新增项目成员
        add_member_body = {
           "operation": "add",
           "member_roles_list": [
                {
                   "user_id": 2,
                   "role_id_list": [6]
                }
           ]
        }
        status, _, res_body = client.post(f"/api/v2/org-units/projects/{projectID}/members", body=add_member_body, headers=platform_auth_headers["admin"])
        assert status == 200

        status, _, res_body = client.get(f"/api/v2/org-units/projects/{projectID}/members", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询新增后的项目成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 2
        assert res_body.member_roles_list[0].user_info.user_id == '2'
        assert len(res_body.member_roles_list[0].role_list) == 1
        assert res_body.member_roles_list[0].role_list[0].name == "ProjectAdmin"

        # 修改项目成员
        modify_member_body = {
           "operation": "modify",
           "member_roles_list": [
                {
                   "user_id": 2,
                   "role_id_list": [7,8]
                }
           ]
        }
        status, _, res_body = client.post(f"/api/v2/org-units/projects/{projectID}/members", body=modify_member_body, headers=platform_auth_headers["admin"])
        assert status == 200
        status, _, res_body = client.get(f"/api/v2/org-units/projects/{projectID}/members", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询修改后的项目成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 2
        assert res_body.member_roles_list[0].user_info.user_id == '2'
        assert len(res_body.member_roles_list[0].role_list) == 2
        assert res_body.member_roles_list[0].role_list[0].name in ["ProjectNormalUser","ProjectReportingAnalyst"]
        assert res_body.member_roles_list[0].role_list[1].name in ["ProjectNormalUser","ProjectReportingAnalyst"]


        print(f"✅ [7] 查询,创建,修改队列成员")
        # 查询队列成员, 新创建的队列无成员
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues/{queueID}/members", headers=platform_auth_headers["admin"])
        assert status == 200

        # 新增队列成员
        add_member_body = {
            "operation":"add",
            "member_list":[
                {
                    "user_id":1
                },
                {
                    "user_id":2,
                    "is_privileged_user": True
                }
             ]
        }
        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queues/{queueID}/members", body=add_member_body, headers=platform_auth_headers["admin"])
        assert status == 200

        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues/{queueID}/members", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询新增后的队列成员成功: {res_body}")
        assert len(res_body.member_list) == 2
        assert res_body.member_list[0].user_info.user_id == '2'
        assert res_body.member_list[0].is_privileged_user == True
        assert res_body.member_list[1].user_info.user_id == '1'

        # 修改队列成员
        modify_member_body = {
            "operation":"modify",
            "member_list":[
                {
                    "user_id":2,
                    "is_privileged_user": False
                }
             ]
        }
        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queues/{queueID}/members", body=modify_member_body, headers=platform_auth_headers["admin"])
        assert status == 200

        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues/{queueID}/members", headers=platform_auth_headers["admin"])
        assert status == 200
        print(f"查询修改后的队列成员成功: {res_body}")
        assert len(res_body.member_list) == 2
        assert res_body.member_list[0].user_info.user_id == '2'
        assert not hasattr(res_body.member_list[0], 'is_privileged_user')


        print(f"✅ [8] 删除队列")
        # 删除队列
        status, _, res_body = client.delete(f"/api/v2/projects/{projectID}/queues/{queueID}", headers=platform_auth_headers["admin"])
        assert status == 200
        print("删除队列成功")

        # 验证队列删除
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues", headers=platform_auth_headers["admin"])
        assert status == 200
        # todo - 当前到frozen状态，后续需要更新该case
        assert res_body.queue_info_list[0].status in ["frozen", "deleting"]
        print("验证队列删除后状态已更新为frozen")

        print(f"✅ [9] 删除项目")
        # 删除项目
        status, _, res_body = client.delete(f"/api/v2/org-units/projects/{projectID}", headers=platform_auth_headers["admin"])
        assert status == 200
        print("删除项目成功")

        # 验证项目删除
        status, _, res_body = client.get(f"/api/v2/org-units/projects?org_unit_id={projectID}", headers=platform_auth_headers["admin"])
        assert status == 200
        # todo - 当前到deleting状态，后续需要更新该case
        assert res_body.org_unit_list[0].status in ["frozen", "deleting"]
        print("验证项目删除后状态已更新为deleting")

        print(f"✅ [10] 删除组织")
        # 删除组织
        status, _, res_body = client.delete(f"/api/v2/org-units/organizations/{organizationID}", headers=platform_auth_headers["admin"])
        assert status == 400
        print("验证在组织不为空时不能成功删除")

        # 验证组织删除
        status, _, res_body = client.get(f"/api/v2/org-units/organizations?org_unit_id={organizationID}", headers=platform_auth_headers["admin"])
        assert status == 200
        assert res_body.org_unit_list[0].status=="frozen"
        print("验证组织状态已更新为frozen")

        print(f"=================组织项目队列管理生命周期测试 End =================")

