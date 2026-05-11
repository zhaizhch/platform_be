import pytest
from test.localfvt.utils import header
import time
from urllib.parse import quote


class TestProjectManager:

    @pytest.mark.smoke
    def test_pm_management_apis(self, ctx, platform_auth_headers):
        """ Project Manager management portal related RESTful test """
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        header_user1_global=platform_auth_headers["testuser-1"]
        header_user1 = header.get_request_header(in_management_mode=True)
        header_user1.update(header_user1_global)

        print(f"=================组织项目队列管理生命周期测试 Start =================")

        print(f"✅ [1] 创建组织 test-org1：")
        # 创建组织 - 该case将到达controller端处理
        create_org_body = {
            "name": "test-org1",
            "owner_id": 3,
            "description": "fvt test organization-1",
            "computing_quota_item_list": [
                {
                    "resource_spec":{
                        "machine_model":"A100-1",
                        "accelerator_count":1,
                        "cpu_cores":4,
                        "host_mem_mib": 2000
                    },
                    "priority": "guaranteed"
                },
                {
                    "resource_spec":{
                        "machine_model":"A100-1",
                        "accelerator_count":1,
                        "cpu_cores":2,
                        "host_mem_mib": 1000
                    },
                    "priority": "high"
                }
            ],
            "storage_quota":{
                "development_quota":{
                    "total_quota": 20,
                    "share_quota": 5
                },
                "asset_quota":{
                    "total_quota": 10,
                    "share_quota": 2
                }
            }
        }

        status, _, res_body = client.post("/api/v2/org-units/organizations", body=create_org_body, headers=header_admin)
        assert status == 200
        print(f"创建组织成功: {res_body}")

        organizationID = res_body.id
        print(f"组织ID: {organizationID}")


        # 查询组织 - 该case仅在platform-center端处理
        status, _, res_body = client.get("/api/v2/org-units/organizations",  headers=header_admin)
        assert status == 200
        print(f"查询组织成功: {res_body}")

        # 根据ID查询组织 - 该case仅在platform-center端处理
        status, _, res_body = client.get(f"/api/v2/org-units/organizations?org_unit_id={organizationID}",  headers=header_admin )
        assert status == 200
        print(f"根据组织ID查询组织成功: {res_body}")
        assert res_body.org_unit_type == "organization"
        assert res_body.org_unit_list[0].id == organizationID
        assert res_body.org_unit_list[0].name == create_org_body['name']
        assert res_body.org_unit_list[0].creator.user_id == '1'
        assert res_body.org_unit_list[0].creator.display_name == 'admin'
        assert res_body.org_unit_list[0].owner.user_id == str(create_org_body['owner_id'])
        assert res_body.org_unit_list[0].owner.display_name == '测试用户1'
        assert res_body.org_unit_list[0].owner.email == 'testuser-1@test.com'
        assert res_body.org_unit_list[0].status == 'active'


        # 根据状态查询组织 - 该case仅在platform-center端处理
        status, _, res_body = client.get(f"/api/v2/org-units/organizations?status=active",  headers=header_admin)
        assert status == 200
        print(f"根据组织状态查询组织成功: {res_body}")
        assert res_body.org_unit_type == "organization"
        assert res_body.org_unit_list[0].id == organizationID


        print(f"✅ [2] 在组织test-org1中创建项目test-org1-project1：")
        create_project_body = {
            "name": "test-org1-project1",
            "owner_id": 3,
            "description": "test-org1-project1 in organization test-org1",
            "parent_id": organizationID,
            "computing_quota_item_list": [
                {
                    "resource_spec":
                    {
                        "machine_model":"A100-1",
                        "accelerator_count":1,
                        "cpu_cores":1,
                        "host_mem_mib": 1000
                    },
                    "priority": "guaranteed"
                },
                {
                    "resource_spec":{
                        "machine_model":"A100-1",
                        "accelerator_count":1,
                        "cpu_cores":1,
                        "host_mem_mib": 500
                    },
                    "priority": "high"
                }
            ],
            "storage_quota":
            {
                "development_quota":
                {
                    "total_quota": 10,
                    "share_quota": 3
                },
                "asset_quota":
                {
                    "total_quota": 5,
                    "share_quota": 1
                }
            }
        }

        status, _, res_body = client.post("/api/v2/org-units/projects", body=create_project_body, headers=header_user1)
        assert status == 200
        print(f"创建项目成功: {res_body}")
        projectID = res_body.id
        print(f"项目ID: {projectID}")
        validate_user_storage_quota(ctx.grpc_server("QuotaManagerServer"),projectID,3,1)

        # 在项目中创建队列
        print(f"✅ [3] 在项目test-org1-project1中创建队列test-org1-project1-queue1：")
        create_queue_body = {
            "name": "test-org1-project1-queue1",
            "description": "test-org1-project1-queue1 in test-org1-project1",
            "computing_quota": [
                {
                    "resource_spec":{
                        "machine_model":"A100-1",
                        "accelerator_count":1,
                        "cpu_cores":1,
                        "host_mem_mib": 1000
                    },
                    "priority": "guaranteed"
                },
                {
                    "resource_spec":{
                        "machine_model":"A100-1",
                        "accelerator_count":1,
                        "cpu_cores":0,
                        "host_mem_mib": 500
                    },
                    "priority": "high"
                }
            ]
        }

        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queue", body=create_queue_body, headers=header_user1)
        assert status == 200
        print(f"创建队列成功: {res_body}")
        queueID = res_body.id
        print(f"队列ID: {queueID}")

        print(f"✅ [4] 查询已创建的项目和队列")
        # 查询组织中的项目列表
        status, _, res_body = client.get(f"/api/v2/org-units/projects?parent_id={organizationID}", headers=header_admin)
        assert status == 200
        assert res_body.org_unit_list[0].id == projectID
        print("验证根据组织ID查询项目成功")


        # 查询项目中的队列列表
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues", headers=header_admin)
        assert status == 200
        assert res_body.queue_info_list[0].id == queueID
        print("验证队列查询成功")

        # 根据ID查询项目详情
        status, _, res_body = client.get(f"/api/v2/org-units/projects?org_unit_id={projectID}", headers=header_admin)
        assert status == 200
        assert res_body.org_unit_list[0].id == projectID
        assert res_body.org_unit_list[0].name == "test-org1-project1"
        assert res_body.org_unit_list[0].status == "active"
        print("查询项目详情成功")

        # 根据ID查询队列详情
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues?queue_id={queueID}", headers=header_admin)
        assert status == 200
        assert res_body.queue_info_list[0].id == queueID
        assert res_body.queue_info_list[0].name == "test-org1-project1-queue1"
        assert res_body.queue_info_list[0].status == "active"
        print("查询队列详情成功")

        print(f"✅ [5] 查询、创建和修改组织成员")
        # 查询组织成员
        status, _, res_body = client.get(f"/api/v2/org-units/organizations/{organizationID}/members", headers=header_admin)
        assert status == 200
        print(f"查询组织成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 1
        assert res_body.member_roles_list[0].user_info.user_id == '3'
        assert res_body.member_roles_list[0].is_owner == True
        assert len(res_body.member_roles_list[0].role_list) == 1
        assert res_body.member_roles_list[0].role_list[0].name == "OrganizationAdmin"

        # 新增组织成员
        status, res_body = add_member_in_orgunit(ctx,header_user1,"organization",organizationID,100,[4,5],0,0)
        assert status == 200
        print(f"新增组织成员成功: {res_body}")

        status, _, res_body = client.get(f"/api/v2/org-units/organizations/{organizationID}/members", headers=header_admin)
        assert status == 200
        print(f"查询新增后的组织成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 2
        assert res_body.member_roles_list[0].user_info.user_id == '100'
        assert len(res_body.member_roles_list[0].role_list) == 2
        assert res_body.member_roles_list[0].role_list[0].name in ["OrganizationNormalUser","OrganizationReportingAnalyst"]
        assert res_body.member_roles_list[0].role_list[1].name in ["OrganizationNormalUser","OrganizationReportingAnalyst"]

        # 修改组织成员
        status, res_body = modify_member_in_orgunit(ctx,header_admin,"organization",organizationID,3,[4],False,0,0)
        assert status == 400
        print(f"修改组织负责人角色不允许: {res_body}")

        # 修改组织负责人
        print("修改组织负责人")
        modify_organization_body = {
            "description":"这是一个长度为500的描述-中aB3._-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
            "owner_id":100,
        }
        status, _, res_body = client.post(f"/api/v2/org-units/organizations/{organizationID}", body=modify_organization_body, headers=header_admin)
        print(f"res_body {res_body}")
        assert status == 200
        status, _, res_body = client.get(f"/api/v2/org-units/organizations/{organizationID}/members?name=guest", headers=header_admin)
        assert status == 200
        print(f"查询新的组织负责人具有组织管理员角色: {res_body}")
        assert len(res_body.member_roles_list) == 1
        assert res_body.member_roles_list[0].user_info.user_id == '100'
        assert len(res_body.member_roles_list[0].role_list) == 2
        assert res_body.member_roles_list[0].role_list[0].name in ["OrganizationAdmin","OrganizationReportingAnalyst"]
        assert res_body.member_roles_list[0].role_list[1].name in ["OrganizationAdmin","OrganizationReportingAnalyst"]

        status, res_body = modify_member_in_orgunit(ctx,header_admin,"organization",organizationID,3,[4],False,0,0)
        print(f"修改原组织负责人: {res_body}")
        assert status == 200
        print(f"修改原组织负责人成功: {res_body}")

        print(f"✅ [6] 查询和创建项目成员")
        # 查询项目成员
        status, _, res_body = client.get(f"/api/v2/org-units/projects/{projectID}/members", headers=header_admin)
        assert status == 200
        print(f"查询项目成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 1
        assert res_body.member_roles_list[0].user_info.user_id == '3'
        assert res_body.member_roles_list[0].is_owner == True
        assert len(res_body.member_roles_list[0].role_list) == 1
        assert res_body.member_roles_list[0].role_list[0].name == "ProjectAdmin"

        # 新增项目成员
        status, res_body = add_member_in_orgunit(ctx,header_user1,"project",projectID,100,[6],5,2)
        assert status == 200
        print(f"新增组织成员成功: {res_body}")

        status, _, res_body = client.get(f"/api/v2/org-units/projects/{projectID}/members", headers=header_admin)
        assert status == 200
        print(f"查询新增后的项目成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 2
        assert res_body.member_roles_list[0].user_info.user_id == '100'
        assert len(res_body.member_roles_list[0].role_list) == 1
        assert res_body.member_roles_list[0].role_list[0].name == "ProjectAdmin"

        # 修改项目成员
        status, res_body = modify_member_in_orgunit(ctx,header_admin,"project",projectID,100,[7,8],True,6,4)
        assert status == 200
        status, _, res_body = client.get(f"/api/v2/org-units/projects/{projectID}/members", headers=header_admin)
        assert status == 200
        print(f"查询修改后的项目成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 2
        assert res_body.member_roles_list[0].user_info.user_id == '100'
        assert len(res_body.member_roles_list[0].role_list) == 2
        assert res_body.member_roles_list[0].role_list[0].name in ["ProjectNormalUser","ProjectReportingAnalyst"]
        assert res_body.member_roles_list[0].role_list[1].name in ["ProjectNormalUser","ProjectReportingAnalyst"]
        assert res_body.member_roles_list[0].development_quota == '6'
        assert res_body.member_roles_list[0].asset_quota == '4'


        print(f"✅ [7] 查询,创建,修改队列成员")
        # 查询队列成员, 新创建的队列无成员
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues/{queueID}/members", headers=header_user1)
        assert status == 200

        # 新增队列成员
        add_member_body = {
            "operation":"add",
            "member_list":[
                {
                    "user_id":3
                },
                {
                    "user_id":100,
                    "is_privileged_user": True
                }
             ]
        }

        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queues/{queueID}/members", body=add_member_body, headers=header_guest)
        assert status == 200

        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues/{queueID}/members", headers=header_admin)
        assert status == 200
        print(f"查询新增后的队列成员成功: {res_body}")
        assert len(res_body.member_list) == 2
        assert res_body.member_list[0].user_info.user_id == '100'
        assert res_body.member_list[0].is_privileged_user == True
        assert res_body.member_list[1].user_info.user_id == '3'

        # 修改队列成员
        modify_member_body = {
            "operation":"modify",
            "member_list":[
                {
                    "user_id":100,
                    "is_privileged_user": False
                }
             ]
        }

        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queues/{queueID}/members", body=modify_member_body, headers=header_user1)
        assert status == 200

        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues/{queueID}/members", headers=header_admin)
        assert status == 200
        print(f"查询修改后的队列成员成功: {res_body}")
        assert len(res_body.member_list) == 2
        assert res_body.member_list[0].user_info.user_id == '100'
        assert not hasattr(res_body.member_list[0], 'is_privileged_user')


        print(f"✅ [8] 删除队列")
        # 删除队列
        status, _, res_body = client.delete(f"/api/v2/projects/{projectID}/queues/{queueID}", headers=header_guest)
        assert status == 200
        print("删除队列成功")

        # 验证队列删除
        start_time = time.time()
        while time.time() - start_time < 60:
            status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues?queue_id={queueID}", headers=header_admin)
            assert status in [200, 404]
            if status == 200:
                assert res_body.queue_info_list[0].status =="deleting"
                time.sleep(1)
            else:
                print(f"队列已成功删除")
                break

        # 验证当项目下没有队列时，可以修改成员的角色为报表分析员
        status, res_body = modify_member_in_orgunit(ctx,header_admin,"project",projectID,100,[8],False,0,0)
        assert status == 200
        print(f"验证当项目中没有队列时，可修改项目成员为报表分析员")

        print(f"✅ [9] 删除项目")
        # 删除项目
        status, _, res_body = client.delete(f"/api/v2/org-units/projects/{projectID}", headers=header_guest)
        assert status == 200
        print("删除项目成功")

        # 验证项目删除
        start_time = time.time()
        while time.time() - start_time < 60:
            status, _, res_body = client.get(f"/api/v2/org-units/projects?org_unit_id={projectID}", headers=header_admin)
            assert status in [200, 404]
            if status == 200:
                #  删除后进入deleting状态
                assert res_body.org_unit_list[0].status =="deleting"
                time.sleep(1)
            else:
                print(f"项目已成功删除")
                break

        # 验证项目存储空间
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=project", headers=header_admin)
        assert status == 200
        print(f"验证已删除项目的存储配额 {res_body}")
        assert not hasattr(res_body,'storage_kept_item_list')

        print(f"✅ [10] 删除组织")
        # 组织为空时删除组织
        status, _, res_body = client.delete(f"/api/v2/org-units/organizations/{organizationID}", headers=header_admin)
        assert status == 200
        print("删除组织成功")

        start_time = time.time()
        while time.time() - start_time < 60:
            status, _, res_body = client.get(f"/api/v2/org-units/organizations?org_unit_id={organizationID}", headers=header_admin)
            assert status in [200, 404]
            if status == 200:
                assert res_body.org_unit_list[0].status =="deleting"
                time.sleep(1)
            else:
                print(f"验证组织已成功删除 {res_body}")
                break

        print(f"=================组织项目队列管理生命周期测试 End =================")


    @pytest.mark.smoke
    def test_pm_delete_negative(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        print(f"✅[1] 删除非空组织")
        # 删除组织
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status, _, res_body = client.delete(f"/api/v2/org-units/organizations/{organizationID}", headers=header_admin)
        assert status == 400
        print("验证在组织不为空时不能成功删除")

        print(f"✅ [2] 删除空组织中的成员并查询用户保留存储")
        # 创建组织
        status, res_body = create_simple_orgunit(ctx, header_admin,"test-empty-org1",1,1,0,1,0)
        assert status == 200
        organizationID = res_body.id

        # 新增组织成员
        status, res_body = add_member_in_orgunit(ctx,header_admin,"organization",organizationID,100,[4],0,0)
        assert status == 200
        print(f"新增组织成员成功: {res_body}")

        # 删除组织成员
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,100,True)
        assert status == 200
        print(f"删除组织成员成功: {res_body}")

        # 验证成员已成功删除
        validate_member_deleted(ctx,header_admin,"organization",organizationID,"guest",True)

        # 查询成员类型保留存储
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member&name=guest", headers=header_admin)
        assert status == 200
        print(f"验证空组织中成员删除后查询成员类型的保留存储成功 {res_body}")

        status, res_body = add_member_in_orgunit(ctx,header_admin,"organization",organizationID,100,[4],0,0)
        assert status == 400
        print(f"验证存储未被删除时，再次添加成员失败: {res_body}")
        status, _, res_body = client.delete(f"/api/v2/storage-kept/member?id=100&organization_id={organizationID}",
        headers=header_admin)
        print(res_body)
        assert status == 200
        status, res_body = add_member_in_orgunit(ctx,header_admin,"organization",organizationID,100,[4],0,0)
        assert status == 200
        print(f"存储被删除后，再次添加成员成功： {res_body}")

        print(f"✅ [3] 删除组织后再次创建重名组织")
        # 创建组织
        status, res_body = create_simple_orgunit(ctx,header_admin,"test-duplicated-org",1,0,0,0,0)
        assert status == 200
        organizationID = res_body.id
        # 删除组织
        delete_empty_organization(ctx,header_admin,organizationID)
        # 创建组织
        status, res_body = create_simple_orgunit(ctx,header_admin,"test-duplicated-org",1,0,0,0,0)
        assert status == 200

    @pytest.mark.smoke
    def test_pm_member(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        print("✅验证反复修改同一个用户在同一队列中的角色")
        # 更新包含软删除记录的用户角色
        modify_member_body = {
            "operation":"modify",
            "member_list":[
                {
                    "user_id":7,
                    "is_privileged_user": False
                }
             ]
        }
        projectID="f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        queueID="5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"
        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queues/{queueID}/members", body=modify_member_body, headers=header_admin)
        assert status == 200
        modify_member_body['member_list'][0]['is_privileged_user']=True
        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queues/{queueID}/members", body=modify_member_body, headers=header_admin)
        assert status == 200
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues/{queueID}/members?name=testuser-5", headers=header_admin)
        assert status == 200
        assert res_body.member_list[0].is_privileged_user == True

        print("✅验证从上级组织结构删除成员后，成员成功从下级组织删除")
        # 删除组织1成员testuser-5
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,7,False)
        assert status == 200
        print(f"删除组织成员成功: {res_body}")

        # 验证成员已成功删除
        validate_member_deleted(ctx,header_admin,"organization",organizationID,"testuser-5",True)
        projectID_A="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        projectID_B="f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        validate_member_deleted(ctx,header_admin,"project",projectID_A,"testuser-5",False)
        validate_member_deleted(ctx,header_admin,"project",projectID_B,"testuser-5",False)
        queueID="5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1"
        validate_member_deleted_in_queue(ctx,header_admin,projectID_A,queueID,"testuser-5")

        print("✅验证仅修改项目负责人的quota")
        projectID="f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        status, res_body = modify_member_in_orgunit(ctx,header_admin,"project",projectID,6,[6],True,99,199)
        assert status == 200
        print(f"仅修改项目负责人quota成功: {res_body}")

        print("✅验证从平台删除用户，用户成功从所有组织结构删除")
        # 删除用户testuser-9
        status,_, res_body = client.delete(f"/api/v2/iam/users/11", headers=header_admin)
        assert status == 200
        print(f"删除用户成功: {res_body}")

        # 验证用户已成功删除
        validate_user_deleted(ctx,header_admin,11,True)
        organizationID="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        validate_member_deleted(ctx,header_admin,"organization",organizationID,"testuser-9",False)
        projectID_A="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        projectID_B="a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7"
        validate_member_deleted(ctx,header_admin,"project",projectID_A,"testuser-9",False)
        validate_member_deleted(ctx,header_admin,"project",projectID_B,"testuser-9",False)
        queueID="9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5"
        validate_member_deleted_in_queue(ctx,header_admin,projectID_B,queueID,"testuser-9")

        print("✅验证用户删除后，可再次添加同名用户")
        create_user_body = {
            "user_name": "testuser-9",
            "display_name": "测试用户9",
            "password": "dGVzdHVzZXItMjE=",
            "email": "testuser-9@test.com",
            "role_ids": [11],
        }
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 200

        print("✅验证当用户在组织中有多个角色时，查询用户所在组织列表")
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status, res_body = add_member_in_orgunit(ctx,header_admin,"organization",organizationID,10,[3,4],0,0)
        assert status == 200
        header_user8=platform_auth_headers["testuser-8"]
        status, _, res_body = client.get(f"/api/v2/projects/me", headers=header_user8)
        assert status == 200
        assert res_body.page.total=='2'

        print(f"✅验证组织下无项目时，可以将非owner用户删除出组织")
        status, res_body = create_simple_orgunit(ctx, header_admin,"test-empty-organization",4,0,0,0,0,False)
        assert status == 200
        organizationID = res_body.id
        status, res_body = add_member_in_orgunit(ctx,header_admin,"organization",organizationID,6,[4,5],0,0)
        assert status == 200
        status,res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,6,False)
        assert status == 200


    @pytest.mark.smoke
    def test_pm_member_negative(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        # 验证不可将service user添加到组织中
        organizationID = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status, res_body = add_member_in_orgunit(ctx,header_admin,"organization",organizationID,2,[4],0,0)
        assert status == 400
        print("✅验证不可将service user添加到组织中成功")

        print("✅验证当用户在上层组织中仅有报表分析员角色时，不能够添加到项目中")
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status, res_body = add_member_in_orgunit(ctx,header_admin,"organization",organizationID,11,[5],0,0)
        assert status == 200
        projectID="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        status, res_body = add_member_in_orgunit(ctx,header_admin,"project",projectID,11,[7],0,0)
        assert status==400

        print("✅验证当用户在下层项目时，不能够修改为组织报表分析员")
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status, res_body = modify_member_in_orgunit(ctx,header_admin,"organization",organizationID,8,[5],False,0,0)
        assert status == 400

        print("✅验证当用户在下层队列时，不能够修改为项目报表分析员")
        projectID="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        status, res_body = modify_member_in_orgunit(ctx,header_admin,"project",projectID,6,[8],False,0,0)
        assert status == 400

        print("✅验证成员为下级项目负责人时，成员不能够从组织中删除")
        # 删除用户testuser-4
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status,res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,6,True)
        assert status == 400

        print("✅验证队列成员无法修改时，返回正确的错误码")
        queueID="c3d4e5f6-a7b8-4901-cdef-345678901234"
        status, _, res_body = client.put(f"/api/v2/org-units/projects/{projectID}/freeze", headers=header_admin)
        assert status == 200
        # 修改队列成员
        modify_member_body = {
            "operation":"modify",
            "member_list":[
                {
                    "user_id":5,
                }
             ]
        }
        status, _, res_body = client.post(f"/api/v2/projects/{projectID}/queues/{queueID}/members", body=modify_member_body, headers=header_admin)
        assert status == 400
        assert res_body.reason == 'FailModifyMemberOnStatusFailure'

    @pytest.mark.smoke
    def test_pm_failover(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)
        print(f"✅[1] 验证failover")

        # 删除项目
        projectID="a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7"
        status, _, res_body = client.delete(f"/api/v2/org-units/projects/{projectID}?keepStorage=True", headers=header_admin)
        assert status == 200
        print("删除项目请求成功")

        # 删除组织成员
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status,res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,7,True)
        assert status == 200
        print("删除组织成员请求成功：{res_body}")

        # 触发failover
        stop_servers(ctx, platform_auth_headers)
        time.sleep(1)
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        # 验证重启后项目状态
        status, _, res_body = client.get(f"/api/v2/org-units/projects?org_unit_id={projectID}", headers=header_admin)
        assert status in [200, 404]
        if status == 200:
            start_time = time.time()
            while time.time() - start_time < 60:
                status, _, res_body = client.get(f"/api/v2/org-units/projects?org_unit_id={projectID}", headers=header_admin)
                assert status in [200, 404]
                if status == 200:
                    #  如果还在deleting状态，等待后再次查询
                    assert res_body.org_unit_list[0].status =="deleting"
                    time.sleep(1)
                else:
                    print(f"项目已成功删除")
                    break


        # 验证重启后成员删除状态
        validate_member_deleted(ctx,header_admin,"organization",organizationID,"testuser-5",True)

        print(f"✅[2] 验证failover后已删除成员和项目的存储配额状态")
        # 验证成员的存储配额状态
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member", headers=header_admin)
        assert status == 200
        print(f"验证已删除成员的存储配额 {res_body}")
        assert res_body.storage_kept_item_list[0].id=='7'
        assert res_body.storage_kept_item_list[0].member_info.user_id == '7'
        assert res_body.storage_kept_item_list[0].member_info.user_name == "testuser-5"
        assert res_body.storage_kept_item_list[0].organization_id == organizationID
        assert res_body.storage_kept_item_list[0].development_quota == '200'
        assert res_body.storage_kept_item_list[0].asset_quota == '400'

        # 验证项目的存储配额状态
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=project", headers=header_admin)
        assert status == 200
        print(f"验证已删除项目的存储配额 {res_body}")
        assert res_body.storage_kept_item_list[0].id=="a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7"
        assert res_body.storage_kept_item_list[0].organization_id == "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        assert res_body.storage_kept_item_list[0].organization_name=="组织2"
        assert res_body.storage_kept_item_list[0].project_id == "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7"
        assert res_body.storage_kept_item_list[0].project_name == "项目B"
        assert res_body.storage_kept_item_list[0].development_quota == '500'
        assert res_body.storage_kept_item_list[0].asset_quota == '1800'

        print(f"✅[3] 验证存储配额删除")
        # 删除成员的存储配额
        status, _, res_body = client.delete(f"/api/v2/storage-kept/member?id=6&organization_id={organizationID}", headers=header_admin)
        assert status == 200
        print(res_body)
        print("组织成员存储配额已删除")
        # 删除项目的存储配额
        status, _, res_body = client.delete(f"/api/v2/storage-kept/project?id={projectID}", headers=header_admin)
        assert status == 200
        print("项目存储配额已删除")


        # 查询成员的存储配额
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member", headers=header_admin)
        assert status == 200
        assert not hasattr(res_body, 'total')
        print(f"查询组织成员已删除存储配额成功 {res_body}")
        # 查询项目的存储配额
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=project", headers=header_admin)
        assert status == 200
        assert not hasattr(res_body, 'total')
        print(f"查询项目已删除存储配额成功 {res_body}")

    @pytest.mark.smoke
    def test_storage_kept_complex(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        # 项目中删除成员并保留存储->上级组织中删除成员并保留存储-> 查询用户的保留存储
        print(f"✅ 验证成员分别从项目和组织删除并选择保留存储后，查询用户的保留存储")
        organizationID="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        projectID="a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7"
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"project",projectID,12,True)
        assert status == 200
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,12,True)
        assert status == 200
        validate_member_deleted(ctx,header_admin,"organization",organizationID,"testuser-10",True)
        # 查询该用户的保留存储
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member&name=testuser-10", headers=header_admin)
        assert status == 200
        print(f"res_body {res_body}")
        assert res_body.storage_kept_item_list[0].development_quota=='100'
        assert res_body.storage_kept_item_list[0].asset_quota=='200'

        # 项目中删除成员并保留存储->上级组织中删除成员并保留存储-> 查询用户的保留存储
        print(f"✅ 验证成员从项目删除并选择保留存储后，再次从组织删除并不保留存储，查询用户的保留存储")
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"project",projectID,11,True)
        assert status == 200
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,11,False)
        assert status == 200
        validate_member_deleted(ctx,header_admin,"organization",organizationID,"testuser-9",True)
        # 查询该用户的保留存储
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member&name=testuser-9", headers=header_admin)
        assert status == 200
        print(f"res_body {res_body}")
        assert not hasattr(res_body.page, 'total')


        # 项目中删除成员并不保留存储->上级组织中删除成员并保留存储-> 查询用户的保留存储
        print(f"✅ 验证成员从项目删除并不保留存储，再次从组织删除并保留存储，查询用户的保留存储")
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        projectID="f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"project",projectID,7,False)
        assert status == 200
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,7,True)
        assert status == 200
        validate_member_deleted(ctx,header_admin,"organization",organizationID,"testuser-5",True)
        # 查询该用户的保留存储
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member&name=testuser-5", headers=header_admin)
        assert status == 200
        print(f"res_body {res_body}")
        assert res_body.storage_kept_item_list[0].development_quota=='100'
        assert res_body.storage_kept_item_list[0].asset_quota=='200'

        # 组织中删除成员并保留存储->平台删除用户-> 查询用户的保留存储
        print(f"✅ 验证成员从组织删除并选择保留存储后，再次从平台删除用户，查询用户的保留存储")
        status, res_body = rm_member_in_orgunit(ctx,header_admin,"organization",organizationID,8,True)
        assert status == 200
        validate_member_deleted(ctx,header_admin,"organization",organizationID,"testuser-6",True)
        status,_, res_body = client.delete(f"/api/v2/iam/users/8", headers=header_admin)
        assert status == 200
        validate_user_deleted(ctx,header_admin,8,True)
        # 查询该用户的保留存储
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member&name=testuser-6", headers=header_admin)
        assert status == 200
        assert not hasattr(res_body.page, 'total')

    @pytest.mark.smoke
    def test_storage_kept_RBAC(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        headers = header.get_request_header(in_management_mode=True)

        # 从项目中删除成员并保留存储->以组织管理员查看保留存储
        print(f"✅ 验证以组织管理员查询底层项目删除用户的保留存储")
        # 从项目删除成员
        projectID="1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        status,res_body = rm_member_in_orgunit(ctx,header_admin,"project",projectID,10,True)
        assert status == 200
        validate_member_deleted(ctx,header_admin,"project",projectID,"testuser-8",True)
        # 以上层组织管理员查询
        headers.update(header.get_basic_auth_header("testuser-7", "testuser-7"))
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member", headers=headers)
        assert status == 200
        assert res_body.page.total == '1'

        print(f"✅ 验证以项目管理员查询项目删除用户的保留存储")
        headers.update(header.get_basic_auth_header("testuser-8", "testuser-8"))
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member", headers=headers)
        assert status == 200
        assert res_body.page.total == '1'

        print(f"✅ 验证以组织管理员查询非底层项目删除用户的保留存储")
        # 以其他组织管理员查询
        headers.update(header.get_basic_auth_header("testuser-3", "testuser-3"))
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=member", headers=headers)
        assert status == 200
        assert not hasattr(res_body.page, 'total')

        # 删除项目并保留存储->以组织管理员查看项目保留存储
        print(f"✅ 验证以组织管理员查询底层已删除项目的保留存储")
        # 删除项目
        projectID="a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7"
        headers.update(header.get_basic_auth_header("testuser-7", "testuser-7"))
        status, _, res_body = client.delete(f"/api/v2/org-units/projects/{projectID}?keepStorage=True",
        headers=headers)
        assert status == 200
        validate_orgunit_deleted(ctx,header_admin,"project",projectID)
        # 以上层组织管理员查询
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=project", headers=headers)
        assert status == 200
        assert res_body.page.total == '1'

        print(f"✅ 验证以项目管理员查询项目的保留存储")
        # 以本项目管理员查询
        headers.update(header.get_basic_auth_header("testuser-9", "testuser-9"))
        status, _, res_body = client.get(f"/api/v2/storage-kept?type=project", headers=headers)
        assert status == 200
        print(f"res_body {res_body}")
        assert not hasattr(res_body.page, 'total')

    @pytest.mark.smoke
    def test_pm_normal_user_angle(self, ctx, platform_auth_headers):
        """ Project Manager normal user angle related RESTful test """
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        pmc = ctx.grpc_server("QuotaManagerServer")
        pmc.start()

        client = platformcenter.client(endpoint="restful")

        header_user4=platform_auth_headers["testuser-4"]
        header_user5=platform_auth_headers["testuser-5"]


        print(f"=================组织项目队列模块普通用户视角测试 Start =================")

        print(f"✅ [1 - 1] 获取用户testuser-4所在项目")
        expected_data_simple = {
            "total": "1",
            "organization_info": {
                "id": "a1b2c3d4-e5f6-4890-abcd-ef1234567890",
                "name": "组织1",
                "creator_user_id": "1",
                "creator_user_name":"admin",
                "owner_user_id": "3",
                "owner_user_name": "测试用户1",
            },
            "user_role_in_organization_list":[
                 "组织普通用户"
            ],
            "user_project_list": [
                {
                    "id": "b2c3d4e5-f6a7-4891-bcde-f23456789012",
                    "name": "项目A",
                    "creator_user_id": "3",
                    "creator_user_name":"测试用户1",
                    "owner_user_id": "5",
                    "owner_user_name":"测试用户3",
                    "user_role_in_project_list": [
                        "项目普通用户"
                    ]
                },
                {
                    "id": "f6a7b8c9-d0e1-4f23-abcd-ef1234567890",
                    "name": "项目B",
                    "creator_user_id": "3",
                    "creator_user_name":"测试用户1",
                    "owner_user_id": "6",
                    "owner_user_name":"测试用户4",
                    "user_role_in_project_list": [
                        "项目管理员"
                    ]
                }
            ]
        }
        status, _, res_body = client.get(f"/api/v2/projects/me?return_user_roles=true&return_details=true", headers=header_user4)
        assert status == 200
        print(f"获取testuser-4所在项目成功: {res_body}")
        assert res_body.page.total == expected_data_simple["total"]
        validate_my_projects(res_body.organization_project_list[0], expected_data_simple)


        print(f"✅ [1 - 2] 根据filter获取用户testuser-4所在项目")
        request_header_user4 = header.get_request_header(project="f6a7b8c9-d0e1-4f23-abcd-ef1234567890",in_management_mode=True)
        request_header_user4.update(header_user4)
        status, _, res_body = client.get(f"/api/v2/projects/me?return_user_roles=true&return_details=true", headers=request_header_user4)
        assert status == 200
        print(f"获取testuser-4所在项目成功: {res_body}")
        assert res_body.page.total == expected_data_simple["total"]
        assert len(res_body.organization_project_list[0].user_project_list) == 1


        request_header_user4 = header.get_request_header(organization="a1b2c3d4-e5f6-4890-abcd-ef1234567890",in_management_mode=True)
        request_header_user4.update(header_user4)
        status, _, res_body = client.get(f"/api/v2/projects/me?return_user_roles=true&return_details=true", headers=request_header_user4)
        assert status == 200
        print(f"获取testuser-4所在项目成功: {res_body}")
        assert res_body.page.total == expected_data_simple["total"]
        assert len(res_body.organization_project_list[0].user_project_list) == 2

        print(f"✅ [2] 获取用户testuser-5所在队列")
        expected_data = {
            "total": "2",
            "queue_info_list": [
                {
                    "id": "5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1",
                    "name": "queue121",
                    "status": "active",
                    "is_privileged_user": True,
                    "available_computing_quota": [
                        {
                            "machine_model": "A100-2",
                            "accelerator_count": 4,
                            "cpu_cores": 240,
                            "host_mem_mib": "65536"
                        },
                        {
                            "machine_model": "A100-2",
                            "accelerator_count": 8,
                            "cpu_cores": 480,
                            "host_mem_mib": "131072"
                        },
                        {
                            "machine_model": "A100-2",
                            "accelerator_count": 12,
                            "cpu_cores": 720,
                            "host_mem_mib": "196608"
                        }
                    ],
                    "total_computing_quota": [
                        {
                            "machine_model": "A100-2",
                            "accelerator_count": 4,
                            "cpu_cores": 240,
                            "host_mem_mib": "65536"
                        },
                        {
                            "machine_model": "A100-2",
                            "accelerator_count": 8,
                            "cpu_cores": 480,
                            "host_mem_mib": "131072"
                        },
                        {
                            "machine_model": "A100-2",
                            "accelerator_count": 4,
                            "cpu_cores": 240,
                            "host_mem_mib": "65536"
                        }
                    ]
                },
                {
                    "id": "6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2",
                    "name": "queue122",
                    "status": "active"
                }
            ]
        }
        status, _, res_body = client.get(f"/api/v2/queues/me?return_user_roles=true", headers=header_user5)
        assert status == 200
        print(f"获取testuser-5所在队列成功: {res_body}")
        assert res_body.page.total == expected_data["total"]
        validate_my_queues(res_body.queue_info_list, expected_data)


        print(f"✅ [3] 当用户仅在组织中时，测试用户所在组织项目树")
        # 以testuser-1查询所在的组织项目树
        header_user1=platform_auth_headers["testuser-1"]
        status, _, res_body = client.get(f"/api/v2/projects/me?returnUserRoles=true&returnDetails=true&page.page_size=-1&page.page=-1", headers=header_user1)
        assert status == 200
        print(f"获取testuser-1所在项目成功: {res_body}")
        assert res_body.page.total == '1'

        print(f"=================组织项目队列模块普通用户视角测试 End =================")


    @pytest.mark.smoke
    def test_query(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)
        header_user5_global=platform_auth_headers["testuser-5"]
        header_user5 = header.get_request_header(in_management_mode=True)
        header_user5.update(header_user5_global)

        header_user1_global=platform_auth_headers["testuser-1"]
        header_user1=header.get_request_header(in_management_mode=True)
        header_user1.update(header_user1_global)

        header_user3_global=platform_auth_headers["testuser-3"]
        header_user3=header.get_request_header(in_management_mode=True)
        header_user3.update(header_user3_global)

        header_user4_global=platform_auth_headers["testuser-4"]
        header_user4=header.get_request_header(in_management_mode=True)
        header_user4.update(header_user4_global)

        projectID = "b2c3d4e5-f6a7-4891-bcde-f23456789012"
        status, _, res_body = client.get(f"/api/v2/org-units/projects/{projectID}/members?name=testuser-3", headers=header_admin)
        assert status == 200
        print(f"✅ 查询组织1的项目A成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 1
        assert res_body.member_roles_list[0].user_info.user_id == '5'
        assert len(res_body.member_roles_list[0].role_list) == 1
        assert res_body.member_roles_list[0].role_list[0].name == "ProjectAdmin"
        assert res_body.member_roles_list[0].development_quota == '100'
        assert res_body.member_roles_list[0].asset_quota == '200'

        encoded_name = quote("用户3")
        status, _, res_body = client.get(f"/api/v2/org-units/projects/{projectID}/members?name={encoded_name}",
        headers=header_admin)
        assert status == 200
        assert len(res_body.member_roles_list) == 1
        print(f"✅ 通过display_name查询成员成功: {res_body}")


        # 查询资产可管理树
        status, _, res_body = client.get(f"/api/v2/projects/manageable", headers=header_user5)
        assert status == 200
        print(f"✅ 查询testuser-5的可管理完整树成功: {res_body}")
        assert len(res_body.organization_project_list) == 2
        assert res_body.organization_project_list[1].organization_info.id=="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        assert res_body.organization_project_list[1].organization_info.name=="组织1"
        assert not hasattr(res_body.organization_project_list[1],'is_manageable')
        assert len(res_body.organization_project_list[1].user_project_list) == 1
        assert res_body.organization_project_list[1].user_project_list[0].project_info.id=="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        assert res_body.organization_project_list[1].user_project_list[0].project_info.name=="项目A"

        status, _, res_body = client.get(f"/api/v2/projects/manageable", headers=header_user1)
        assert status == 200
        print(f"✅ 查询testuser-1的可管理完整树成功: {res_body}")
        assert len(res_body.organization_project_list) == 1
        assert res_body.organization_project_list[0].organization_info.id=="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        assert res_body.organization_project_list[0].organization_info.name=="组织1"
        assert res_body.organization_project_list[0].is_manageable==True
        assert not hasattr(res_body.organization_project_list[0],'user_project_list')

        # 查询组织结构可管理树
        status, _, res_body = client.get(f"/api/v2/projects/manageable?is_orgunit_manageable_tree=true",
        headers=header_user5)
        assert status == 200
        print(f"✅ 查询testuser-5的组织结构可管理完整树成功: {res_body}")
        assert len(res_body.organization_project_list) == 2
        assert res_body.organization_project_list[1].organization_info.id=="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        assert res_body.organization_project_list[1].organization_info.name=="组织1"
        assert not hasattr(res_body.organization_project_list[1],'is_manageable')
        assert len(res_body.organization_project_list[1].user_project_list) == 1
        assert res_body.organization_project_list[1].user_project_list[0].project_info.id=="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        assert res_body.organization_project_list[1].user_project_list[0].project_info.name=="项目A"

        status, _, res_body = client.get(f"/api/v2/projects/manageable?is_orgunit_manageable_tree=true",
        headers=header_user1)
        assert status == 200
        print(f"✅ 查询testuser-1的组织结构可管理完整树成功: {res_body}")
        assert len(res_body.organization_project_list) == 1
        assert res_body.organization_project_list[0].organization_info.id=="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        assert res_body.organization_project_list[0].organization_info.name=="组织1"
        assert res_body.organization_project_list[0].is_manageable==True
        assert len(res_body.organization_project_list[0].user_project_list) == 2

        status, _, res_body = client.get(f"/api/v2/projects/manageable?is_orgunit_manageable_tree=true",
        headers=header_admin)
        assert status == 200
        print(f"✅ 查询admin的组织结构可管理完整树成功: {res_body}")
        assert len(res_body.organization_project_list) == 3
        assert res_body.organization_project_list[0].is_manageable==True
        assert len(res_body.organization_project_list[0].user_project_list) == 2
        assert res_body.organization_project_list[1].is_manageable==True
        assert len(res_body.organization_project_list[1].user_project_list) == 2
        assert res_body.organization_project_list[2].is_manageable==True
        assert not hasattr(res_body.organization_project_list[2], 'user_project_list')

        # 以平台管理员查询>20个可管理组织-项目树
        for i in range(1, 21):  # 从1到20
            org_name = f"test-multiple-org{i}"
            status, res_body = create_simple_orgunit(ctx,header_admin,org_name,1,0,0,0,0)
            assert status == 200, f"创建组织单元 {org_name} 失败，状态码: {status}"
        status, _, res_body = client.get(f"/api/v2/projects/manageable?is_orgunit_manageable_tree=true",
        headers=header_admin)
        assert status == 200
        assert len(res_body.organization_project_list) == 23
        for i in range(1, 23):
            assert res_body.organization_project_list[i].is_manageable==True
        print(f"✅ 查询admin的组织结构可管理完整树(>20节点)成功")

        status, _, res_body = client.get(f"/api/v2/users/scoped?scope_type=platform", headers=header_admin)
        assert status == 200
        print(f"✅ 查询平台以角色划分的用户列表成功: {res_body}")
        assert len(res_body.role_user_list)==2
        role_user_counts = {}
        for item in res_body.role_user_list:
            assert item.role_name in ['平台管理员','平台用户']
            role_user_counts[item.role_name] = len(item.user_display_names)
        assert role_user_counts.get("平台管理员") == 2
        assert role_user_counts.get("平台用户") == 11

        status, _, res_body = client.get(f"/api/v2/users/scoped?scope_type=organization&scope_id=a1b2c3d4-e5f6-4890-abcd-ef1234567890", headers=header_admin)
        assert status == 200
        print(f"✅ 查询组织1以角色划分的用户列表成功: {res_body}")
        assert len(res_body.role_user_list)==2
        assert res_body.owner_user=='测试用户1'
        role_user_counts = {}
        for item in res_body.role_user_list:
            assert item.role_name in ['组织管理员','组织普通用户']
            role_user_counts[item.role_name] = len(item.user_display_names)
        assert role_user_counts.get("组织管理员") == 3
        assert role_user_counts.get("组织普通用户") == 2

        # 查询项目列表
        status, _, res_body = client.get(f"/api/v2/org-units/projects",headers=header_admin)
        assert status == 200
        print(f"✅ 以admin查询项目列表成功: {res_body}")
        assert res_body.page.total=='4'

        status, _, res_body = client.get(f"/api/v2/org-units/projects",headers=header_user1)
        assert status == 200
        print(f"✅ 以testuser-1查询项目列表成功: {res_body}")
        assert res_body.page.total=='2'

        status, _, res_body = client.get(f"/api/v2/org-units/projects",headers=header_user3)
        assert status == 200
        print(f"✅ 以testuser-3查询项目列表成功: {res_body}")
        assert res_body.page.total=='2'

        # 查询队列列表
        projectID="b2c3d4e5-f6a7-4891-bcde-f23456789012"
        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues",headers=header_admin)
        assert status == 200
        print(f"✅ 以admin查询组织1项目A中队列列表成功: {res_body}")
        assert res_body.page.total=='2'

        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues",headers=header_user3)
        assert status == 200
        print(f"✅ 以testuser-3查询组织1项目A中队列列表成功: {res_body}")
        assert res_body.page.total=='2'

        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues",headers=header_user5)
        assert status == 200
        print(f"✅ 以testuser-5查询组织1项目A中队列列表成功: {res_body}")
        assert res_body.page.total=='2'

        status, _, res_body = client.get(f"/api/v2/projects/{projectID}/queues",headers=header_user4)
        assert status == 200
        print(f"✅ 以testuser-4查询组织1项目A中队列列表成功: {res_body}")
        not hasattr(res_body.page, 'total')

        # 项目管理员查询所在组织成员列表
        organizationID = "a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        projectID = "f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        header_user4_with_id=header.get_request_header(in_management_mode=True,project=projectID,organization=organizationID)
        header_user4_with_id.update(header_user4_global)
        status, _, res_body = client.get(f"/api/v2/org-units/organizations/{organizationID}/members",
        headers=header_user4_with_id)
        assert status == 200
        assert res_body.page.total == '5'
        print(f"✅ 项目管理员testuser-4查询所在组织成员列表成功: {res_body}")

        header_user4_with_id=header.get_request_header(in_management_mode=True,project=projectID)
        header_user4_with_id.update(header_user4_global)
        status, _, res_body = client.get(f"/api/v2/org-units/organizations/{organizationID}/members?name=test",
        headers=header_user4_with_id)
        assert status == 200
        assert res_body.page.total == '4'
        print(f"✅ 项目管理员testuser-4查询所在组织筛选成员列表成功: {res_body}")

    @pytest.mark.smoke
    def test_query_statistics(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        status, _, res_body = client.get(f"/api/v2/org-units/statistics?org_unit_type=platform", headers=header_admin)
        assert status == 200
        print(f"✅查询平台的组织状态统计成功: {res_body}")
        assert res_body.statusNumCount.active=='3'

        organizationID="f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6"
        status, _, res_body = client.get(f"/api/v2/org-units/statistics?org_unit_type=organization&org_unit_id={organizationID}", headers=header_admin)
        assert status == 200
        print(f"✅查询组织1的项目状态统计成功: {res_body}")
        assert res_body.statusNumCount.active=='2'

        status, _, res_body = client.put(f"/api/v2/org-units/organizations/{organizationID}/freeze",
        headers=header_admin)
        assert status == 200
        status, _, res_body = client.get(f"/api/v2/org-units/statistics?org_unit_type=platform", headers=header_admin)
        assert status == 200
        print(f"✅查询冻结组织1后组织状态统计成功: {res_body}")
        assert res_body.statusNumCount.active=='2'
        assert res_body.statusNumCount.frozen=='1'

        projectID_A = "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"
        projectID_B = "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7"
        status, _, res_body = client.put(f"/api/v2/org-units/projects/{projectID_A}/freeze",
        headers=header_admin)
        assert status == 200
        status, _, res_body = client.put(f"/api/v2/org-units/projects/{projectID_B}/freeze",
        headers=header_admin)
        assert status == 200
        status, _, res_body = client.get(f"/api/v2/org-units/statistics?org_unit_type=organization&org_unit_id={organizationID}", headers=header_admin)
        assert status == 200
        print(f"✅冻结项目后查询组织1的项目状态统计成功: {res_body}")
        assert res_body.statusNumCount.frozen=='2'

    @pytest.mark.smoke
    def test_pm_update(self, ctx, platform_auth_headers):
        client,header_admin_global,header_guest_global= start_and_init(ctx,platform_auth_headers)

        header_admin = header.get_request_header(in_management_mode=True)
        header_admin.update(header_admin_global)
        header_user3_global=platform_auth_headers["testuser-3"]
        header_user3 = header.get_request_header(in_management_mode=True)
        header_user3.update(header_user3_global)

        # 将项目负责人更新为上级组织中用户，但不是项目中用户
        print(f"✅将项目负责人更新为上级组织中用户")
        projectID="f6a7b8c9-d0e1-4f23-abcd-ef1234567890"
        upd_project_body = {
            "description": "update project description",
            "owner_id": 5
        }
        status, _, res_body = client.post(f"/api/v2/org-units/projects/{projectID}",body=upd_project_body,
        headers=header_admin)
        assert status == 200

        status, _, res_body = client.get(f"/api/v2/storage_quota/{projectID}/user/5",
        headers=header_user3)
        assert status == 200
        print(f"成功获取项目新负责人的存储配额信息{res_body}")

    @pytest.mark.smoke
    def test_pm_negative(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        # 创建项目时指定一个非组织成员作为负责人
        print(f"✅创建项目负时将责人指定为非组织用户")
        organizationID="a1b2c3d4-e5f6-4890-abcd-ef1234567890"
        status, res_body = create_simple_orgunit(ctx, header_admin,"test-project-with-bad-owner",4,0,0,0,0,True,
        organizationID)
        assert status == 400

    @pytest.mark.smoke
    def test_pm_recent_joined_projects(self, ctx, platform_auth_headers):
        """Recent-joined projects API: user from token/header only; ordered list with joined_at; supports paging query params."""
        client, _, _ = start_and_init(ctx, platform_auth_headers)
        header_user8 = platform_auth_headers["testuser-8"]
        # testuser-8 is user id 10 in deploy/platform/testdata/00-base.sql
        # Nested PagingRequest field is "page" — use page.page / page.page_size (same as /api/v2/projects/me in this file).
        status, _, res_body = client.get(
            "/api/v2/projects/me/recent?page.page=1&page.page_size=10",
            headers=header_user8,
        )
        assert status == 200
        assert str(res_body.page.total) == "2"
        items = getattr(res_body, "recent_project_list", None) or getattr(
            res_body, "recentProjectList", None
        )
        assert items is not None
        assert len(items) == 2
        assert getattr(items[0], "joined_at", None) or getattr(items[0], "joinedAt", None)

    @pytest.mark.smoke
    def test_i18n(self, ctx, platform_auth_headers):
        client,header_admin,header_guest = start_and_init(ctx,platform_auth_headers)

        print(f"✅ [1] 无权限用户创建组织并检查返回message")
        status, res_body = create_simple_orgunit(ctx, header_guest,"test-org",1,1,0,1,0)
        assert status == 403
        expected_msg = "lacks permissions [CreateOrganization]"
        assert expected_msg in res_body.message, \
            f"期望消息包含 '{expected_msg}', 实际得到: '{res_body.message}'"

        header_guest["Accept-Language"] = "zh"
        status, res_body = create_simple_orgunit(ctx, header_guest,"test-org",1,1,0,1,0)
        assert status == 403
        expected_msg = "缺少执行此操作所需的权限：[CreateOrganization]"
        assert expected_msg in res_body.message, \
            f"期望消息包含 '{expected_msg}', 实际得到: '{res_body.message}'"

def validate_my_projects(got_org_projs, expected_data):
    # 验证组织信息
    organization_info = got_org_projs.organization_info
    expected_org = expected_data["organization_info"]
    assert organization_info.id == expected_org["id"]
    assert organization_info.name== expected_org["name"]
    assert organization_info.creator.user_id == expected_org["creator_user_id"]
    assert organization_info.creator.display_name == expected_org["creator_user_name"]
    assert organization_info.owner.user_id == expected_org["owner_user_id"]
    assert organization_info.owner.display_name == expected_org["owner_user_name"]

    # 验证在组织中的角色
    got_org_projs.user_role_in_organization_list[0] == expected_data["user_role_in_organization_list"][0]

    # 验证项目顺序
    project_list = got_org_projs.user_project_list
    expected_projects = expected_data["user_project_list"]

    assert len(project_list) == len(expected_projects)

    actual_projects_by_id = {}
    for actual_project in project_list:
        actual_info = actual_project.project_info
        actual_projects_by_id[actual_info.id] = actual_project

    for expected_project in expected_projects:
        expected_id = expected_project["id"]

        assert expected_id in actual_projects_by_id, f"项目 {expected_id} 在响应中未找到"

        actual_project = actual_projects_by_id[expected_id]
        actual_info = actual_project.project_info

        # 验证项目基本信息
        assert actual_info.id == expected_project["id"]
        assert actual_info.name == expected_project["name"]
        assert actual_info.creator.user_id == expected_project["creator_user_id"]
        assert actual_info.creator.display_name == expected_project["creator_user_name"]
        assert actual_info.owner.user_id == expected_project["owner_user_id"]
        assert actual_info.owner.display_name == expected_project["owner_user_name"]

        # 验证项目角色（如果存在）
        if "user_role_in_project_list" in expected_project:
            assert actual_project.user_role_in_project_list[0] == expected_project["user_role_in_project_list"][0]

def validate_my_queues(got_queues, expected_data):
    assert len(got_queues) == len(expected_data["queue_info_list"])

    actual_queues_by_id = {}
    for actual_queue in got_queues:
        actual_queues_by_id[actual_queue.queue_info.id] = actual_queue

    for expected_queue in expected_data["queue_info_list"]:
        expected_id = expected_queue["id"]

        assert expected_id in actual_queues_by_id, f"队列 {expected_id} 在响应中未找到"

        actual_queue = actual_queues_by_id[expected_id]
        actual_info = actual_queue.queue_info

        # 验证队列
        assert actual_info.id == expected_queue["id"]
        assert actual_info.name == expected_queue["name"]
        assert actual_info.status == expected_queue["status"]

        # 验证队列角色（如果存在）
        if "is_privileged_user" in expected_queue:
            assert actual_queue.is_privileged_user == expected_queue["is_privileged_user"]

        # 验证配额信息
        validate_computing_quota(actual_queue, expected_queue, expected_id)

def validate_computing_quota(actual_queue, expected_queue, queue_id):
    """验证计算配额信息"""

    # 验证可用计算配额
    if "available_computing_quota" in expected_queue:
        expected_available = expected_queue["available_computing_quota"]
        actual_available = actual_queue.available_computing_quota

        assert actual_available is not None, f"队列 {queue_id} 的 available_computing_quota 为 None"
        assert len(actual_available) == len(expected_available), \
            f"队列 {queue_id} 的可用计算配额数量不匹配: 期望 {len(expected_available)}, 实际 {len(actual_available)}"

        for i, (expected, actual) in enumerate(zip(expected_available, actual_available)):
            validate_quota_item(actual, expected, queue_id, "available", i)

    # 验证总计算配额
    if "total_computing_quota" in expected_queue:
        expected_total = expected_queue["total_computing_quota"]
        actual_total = actual_queue.total_computing_quota

        assert actual_total is not None, f"队列 {queue_id} 的 total_computing_quota 为 None"
        assert len(actual_total) == len(expected_total), \
            f"队列 {queue_id} 的总计算配额数量不匹配: 期望 {len(expected_total)}, 实际 {len(actual_total)}"

        for i, (expected, actual) in enumerate(zip(expected_total, actual_total)):
            validate_quota_item(actual, expected, queue_id, "total", i)



def validate_quota_item(actual_quota, expected_quota, queue_id, quota_type, index):
    """验证单个配额项"""
    assert actual_quota.machine_model == expected_quota["machine_model"], \
        f"队列 {queue_id} 的{quota_type}配额[{index}] machine_model 不匹配: 期望 {expected_quota['machine_model']}, 实际 {actual_quota.machine_model}"

    assert actual_quota.accelerator_count == expected_quota["accelerator_count"], \
        f"队列 {queue_id} 的{quota_type}配额[{index}] accelerator_count 不匹配: 期望 {expected_quota['accelerator_count']}, 实际 {actual_quota.accelerator_count}"

    assert actual_quota.cpu_cores == expected_quota["cpu_cores"], \
        f"队列 {queue_id} 的{quota_type}配额[{index}] cpu_cores 不匹配: 期望 {expected_quota['cpu_cores']}, 实际 {actual_quota.cpu_cores}"

    assert actual_quota.host_mem_mib == expected_quota["host_mem_mib"], \
        f"队列 {queue_id} 的{quota_type}配额[{index}] host_mem_mib 不匹配: 期望 {expected_quota['host_mem_mib']}, 实际 {actual_quota.host_mem_mib}"

def start_and_init(ctx,platform_auth_headers):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        jm = ctx.grpc_server("JobManagerServer")
        jm.start()

        pmc = ctx.grpc_server("QuotaManagerServer")
        pmc.start()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.start()


        client = platformcenter.client(endpoint="restful")

        header_admin_global=platform_auth_headers["admin"]
        header_admin = header.get_request_header(in_management_mode=True)
        header_admin.update(header_admin_global)

        header_guest_global=platform_auth_headers["guest"]
        header_guest = header.get_request_header(in_management_mode=True)
        header_guest.update(header_guest_global)


        return client,header_admin,header_guest

def stop_servers(ctx,platform_auth_headers):
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.stop()

        jm = ctx.grpc_server("JobManagerServer")
        jm.stop()

        pmc = ctx.grpc_server("QuotaManagerServer")
        pmc.stop()

        infercenter = ctx.grpc_server("InferCenter")
        infercenter.stop()

def validate_user_storage_quota(quotamanager, project_id, user_id, expect_user_quota_num):
    qm_grpc_client = quotamanager.client(endpoint="grpc", service="QuotaManagerService")

    import aipilot.v2.common.quota_meta_pb2 as quota_meta_pb2
    import aipilot.v2.quotamanager.quota_pb2 as quota_manager_pb2

    request = quota_manager_pb2.ListStorageQuotaRequest(
        user_storage_info_list=[
            quota_meta_pb2.UserStorageInfo(
                user_id=user_id,
                project_id=project_id,
            ),
        ]
    )
    print(f"{qm_grpc_client}")
    res_body = qm_grpc_client.ListUserStorageQuota(request)
    assert len(res_body.storage_quota_map[project_id].user_storage_quota_map) == expect_user_quota_num

def create_simple_orgunit(ctx, header, org_name, owner_id, dev_total_quota, dev_share_quota,
asset_total_quota, asset_share_quota, is_project=False, parent_id=""):
        rest_client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")
        create_org_body = {
            "name": org_name,
            "owner_id": owner_id,
            "computing_quota_item_list": [
                {
                    "resource_spec":{
                        "machine_model":"A100-1",
                    },
                    "priority": "guaranteed"
                },
            ],
            "storage_quota":{
                "development_quota":{
                    "total_quota": dev_total_quota,
                    "share_quota": dev_share_quota
                },
                "asset_quota":{
                    "total_quota": asset_total_quota,
                    "share_quota": asset_share_quota
                }
            }
        }
        if is_project:
            endpoint="/api/v2/org-units/projects"
        else:
            endpoint="/api/v2/org-units/organizations"
        status, _, res_body = rest_client.post(endpoint, body=create_org_body, headers=header)
        return status, res_body

def delete_empty_organization(ctx,header,organizationID):
        rest_client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")

        status, _, res_body = rest_client.delete(f"/api/v2/org-units/organizations/{organizationID}", headers=header)
        assert status == 200

        validate_orgunit_deleted(ctx, header, "organization",organizationID)

def add_member_in_orgunit(ctx, header, org_type, org_id, user_id, role_id_list, dev_quota, asset_quota):
    client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")

    member_data = {
        "user_id": user_id,
        "role_id_list": role_id_list
    }
    if org_type == "project":
        member_data["development_quota"] = dev_quota
        member_data["asset_quota"] = asset_quota

    add_member_body = {
        "operation": "add",
        "member_roles_list": [member_data]
    }

    if org_type == "organization":
        endpoint = f"/api/v2/org-units/organizations/{org_id}/members"
    elif org_type == "project":
        endpoint = f"/api/v2/org-units/projects/{org_id}/members"
    status, _, res_body = client.post(endpoint, body=add_member_body, headers=header)
    return status,res_body

def modify_member_in_orgunit(ctx, header, org_type, org_id, user_id, role_id_list, update_quota,dev_quota, asset_quota):
    client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")

    member_data = {
        "user_id": user_id,
        "role_id_list": role_id_list
    }
    if org_type == "project" and update_quota == True:
        member_data["development_quota"] = dev_quota
        member_data["asset_quota"] = asset_quota

    modify_member_body = {
        "operation": "modify",
        "member_roles_list": [member_data]
    }

    if org_type == "organization":
        endpoint = f"/api/v2/org-units/organizations/{org_id}/members"
    elif org_type == "project":
        endpoint = f"/api/v2/org-units/projects/{org_id}/members"
    status, _, res_body = client.post(endpoint, body=modify_member_body, headers=header)
    return status,res_body

def rm_member_in_orgunit(ctx, header, org_type, org_id, user_id, keep_storage):
        client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")

        remove_member_body = {
           "operation": "remove",
           "member_roles_list": [
                {
                   "user_id": user_id
                }
           ],
           "keep_storage":keep_storage
        }
        if org_type == "organization":
            endpoint = f"/api/v2/org-units/organizations/{org_id}/members"
        elif org_type == "project":
            endpoint = f"/api/v2/org-units/projects/{org_id}/members"
        status, _, res_body = client.post(endpoint,body=remove_member_body, headers=header)
        return status,res_body

def validate_member_deleted(ctx, header, org_type, org_id, user_name, with_retry):
        client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")

        if org_type == "organization":
            endpoint = f"/api/v2/org-units/organizations/{org_id}/members?name={user_name}"
        elif org_type == "project":
            endpoint = f"/api/v2/org-units/projects/{org_id}/members?name={user_name}"
        status, _, res_body = client.get(endpoint, headers=header)
        assert status == 200
        print(f"查询成员成功: {res_body}")
        if with_retry == True:
            start_time = time.time()
            while hasattr(res_body.page, 'total') and time.time() - start_time < 60:
                time.sleep(1)
                status, _, res_body = client.get(endpoint, headers=header)
                assert status == 200
        else:
            assert not hasattr(res_body.page, 'total')

def validate_member_deleted_in_queue(ctx, header, project_id, queue_id, user_name):
        client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")

        endpoint = f"/api/v2/projects/{project_id}/queues/{queue_id}/members?name={user_name}"
        status, _, res_body = client.get(endpoint, headers=header)
        assert status == 200
        assert not hasattr(res_body.page, 'total')

def validate_user_deleted(ctx, header, user_id, with_retry):
        client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")

        endpoint = f"/api/v2/iam/users/{user_id}"
        status, _, res_body = client.get(endpoint, headers=header)
        if with_retry == True:
            assert status in [200, 404]
            start_time = time.time()
            while status == 200 and time.time() - start_time < 60:
                time.sleep(1)
                status, _, res_body = client.get(endpoint, headers=header)
                assert status in [200, 404]
        else:
            assert status == 404

def validate_orgunit_deleted(ctx, header, org_type, org_id):
        client = ctx.grpc_server("PlatformCenter").client(endpoint="restful")

        if org_type == "organization":
            endpoint = f"/api/v2/org-units/organizations?org_unit_id={org_id}"
        elif org_type == "project":
            endpoint = f"/api/v2/org-units/projects?org_unit_id={org_id}"

        start_time = time.time()
        while time.time() - start_time < 60:
            status, _, res_body = client.get(endpoint, headers=header)
            assert status in [200, 404]
            if status == 200:
                #  删除后进入deleting状态
                assert res_body.org_unit_list[0].status =="deleting"
                time.sleep(1)
            else:
                print(f"{org_type} {org_id} 已成功删除")
                break