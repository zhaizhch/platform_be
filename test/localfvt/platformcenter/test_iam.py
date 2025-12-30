import pytest
from test.localfvt.utils import header


class TestIam:
    @pytest.mark.smoke
    def test_iam(self, ctx, platform_auth_headers):
        client, header_admin, header_guest = start_and_init(ctx, platform_auth_headers)

        header_user1 = platform_auth_headers["testuser-1"]
        header_user1["In-Management-Mode"] = True
        print(f"=================IAM用户生命周期测试 Start =================")
        print(f"✅ [1] 创建用户testuser-11：")

        create_user_body = {
            "user_name": "testuser-11",
            "display_name": "TestUser11",
            "password": "VGVzdDExIQ==",
            "email": "testuser-11@test.com",
            "role_ids": [2],
            "phone": "",
        }

        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 200
        user_id_11 = res_body.user_id
        print(f"创建用户成功，用户ID：{user_id_11}")

        print(f"✅ 创建用户 testuser-12：")
        create_user_body = {
            "user_name": "testuser-12",
            "display_name": "TestUser12",
            "password": "VGVzdDEyIQ==",
            "email": "testuser-12@test.com",
            "role_ids": [1],
        }
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 200
        assert res_body.status == "active"
        assert res_body.user_name == "testuser-12"
        assert res_body.display_name == "TestUser12"
        assert res_body.email == "testuser-12@test.com"
        assert res_body.global_role_list[0].id == "1"
        assert res_body.global_role_list[0].name == "Admin"
        assert res_body.global_role_list[0].display_name == "平台管理员"
        user_id_12 = res_body.user_id
        print(f"创建用户成功，用户ID：{user_id_12}")

        print(f"✅ 创建用户 testuser-13，email重复：")
        create_user_body = {
            "user_name": "testuser-13",
            "display_name": "TestUser13",
            "password": "VGVzdDEzIQ==",
            "email": "testuser-12@test.com",
            "role_ids": [1],
        }
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        print("res_body:", res_body)
        assert status == 409
        print(f"创建用户失败！")

        print(f"✅ 创建用户 testuser-13，username重复：")
        create_user_body = {
            "user_name": "testuser-12",
            "display_name": "TestUser13",
            "password": "VGVzdDEzIQ==",
            "email": "testuser-13@test.com",
            "role_ids": [1],
        }
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 409
        print(f"创建用户失败！")

        print(f"✅ 查询全部用户列表：")
        status, _, res_body = client.get("/api/v2/iam/users", headers=header_admin)
        assert status == 200
        assert int(res_body.page.total) == 15
        print(f"查询成功!")

        print(f"✅ 查询用户名包含testuser的用户：")
        status, _, res_body = client.get(
            "/api/v2/iam/users?user_name=testuser",
            headers=header_admin,
        )
        assert status == 200
        print(f"查询成功!")

        print(f"✅ 分页查询用户名包含testuser的用户(page=3,page_size=5)：")
        status, _, res_body = client.get(
            "/api/v2/iam/users?user_name=testuser&page.page=3&page.pageSize=5",
            headers=header_admin,
        )
        assert status == 200
        assert int(res_body.page.total) == 12
        assert len(res_body.user_info_list) == 2
        print(f"查询成功!")

        print(f"✅ 更新用户 testuser-11的display_name和phone：")
        update_user_body = {
            "user_name": "testuser-11",
            "display_name": "UpdatedTestUser11",
            "phone": "12345678901",
            "email": "testuser-11@test.com",
        }
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_11}",
            body=update_user_body,
            headers=header_admin,
        )
        assert status == 200

        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_11}", headers=header_admin
        )
        assert res_body.display_name == "UpdatedTestUser11"
        assert res_body.phone == "12345678901"
        print(f"更新用户成功!")

        print(f"✅ 清空用户 testuser-11的phone：")
        update_user_body["phone"]=""
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_11}",
            body=update_user_body,
            headers=header_admin,
        )
        assert status == 200
        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_11}", headers=header_admin
        )
        assert not hasattr(res_body, 'phone')
        print(f"清空用户phone成功!")

        print(f"✅ 更新用户 testuser-12的password和phone：")
        update_user_body = {
            "user_name": "testuser-12",
            "display_name": "TestUser12",
            "email": "testuser-12@test.com",
            "phone": "12345678902",
            "password": "cGFzc3dvcmQxMg==",
        }
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_12}",
            body=update_user_body,
            headers=header_admin,
        )
        print("res_body:", res_body)
        assert status == 200
        print(f"更新用户成功!")

        print(f"✅ 更新用户 testuser11的全局角色：")
        update_roles_body = {"role_id_list": [1, 2]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_11}/roles",
            body=update_roles_body,
            headers=header_admin,
        )
        assert status == 200
        print(f"更新用户成功!")

        print(f"✅ 更新不存在的用户 testuser18的全局角色：")
        user_id_18 = 9999
        update_roles_body = {"role_id_list": [3]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_18}/roles",
            body=update_roles_body,
            headers=header_admin,
        )
        assert status == 404
        print(f"更新失败!")

        print(f"✅ 创建普通用户 testuser-13，rolename为空")
        create_user_body = {
            "user_name": "testuser-13",
            "display_name": "TestUser13",
            "password": "VGVzdDEzIQ==",
            "email": "testuser-13@test.com",
            "role_ids": [11],
        }
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 200
        assert res_body.status == "active"
        assert res_body.user_name == "testuser-13"
        assert res_body.display_name == "TestUser13"
        assert res_body.email == "testuser-13@test.com"
        assert res_body.global_role_list[0].id == "11"
        assert res_body.global_role_list[0].name == "User"
        assert res_body.global_role_list[0].display_name == "平台用户"
        print(f"创建用户成功！用户ID为：", res_body.user_id)

        print(
            f"✅ 更新普通用户 testuser-13的全局角色为Admin和PlatformReportingAnalyst："
        )
        user_id_13 = res_body.user_id
        update_roles_body = {"role_id_list": [1, 2]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_13}/roles",
            body=update_roles_body,
            headers=header_admin,
        )
        assert status == 200

        status, _, res_body = client.get(
            "/api/v2/iam/users?user_name=testuser-13",
            headers=header_admin,
        )
        assert status == 200
        assert len(res_body.user_info_list[0].global_role_list) == 2
        assert res_body.user_info_list[0].global_role_list[0].id in ["1", "2"]
        assert res_body.user_info_list[0].global_role_list[0].name in [
            "Admin",
            "PlatformReportingAnalyst",
        ]
        assert res_body.user_info_list[0].global_role_list[1].id in ["1", "2"]
        assert res_body.user_info_list[0].global_role_list[1].name in [
            "Admin",
            "PlatformReportingAnalyst",
        ]
        print(f"更新用户成功!")

        print(f"✅ 更新普通用户 testuser-13的全局角色为空：")
        update_roles_body = {"role_id_list": [11]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_13}/roles",
            body=update_roles_body,
            headers=header_admin,
        )
        assert status == 200

        status, _, res_body = client.get(
            "/api/v2/iam/users?user_name=testuser-13",
            headers=header_admin,
        )
        assert status == 200
        assert res_body.user_info_list[0].global_role_list[0].name == "User"
        print(f"更新用户成功!")

        print(f"✅ guest用户创建用户：")
        create_user_body = {
            "user_name": "testuser-14",
            "display_name": "TestUser14",
            "password": "VGVzdDE0IQ==",
            "email": "testuser-14@test.com",
            "role_ids": [2],
        }

        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_guest,
        )
        assert status == 403
        print(f"guest用户无权限创建用户！")

        print(f"✅ guest用户查询全部用户列表：")
        status, _, res_body = client.get("/api/v2/iam/users", headers=header_guest)
        assert status == 403
        print(f"guest用户无权限查询全部用户列表！")

        print(f"✅ guest用户查询包含testuser的用户：")
        status, _, res_body = client.get(
            "/api/v2/iam/users?user_name=testuser",
            headers=header_guest,
        )
        assert status == 403
        print(f"guest用户无权限查询包含testuser用户列表！")

        print(f"✅ guest用户查询自身详细信息：")
        user_id_guest = "100"
        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_guest}",
            headers=header_guest,
        )
        assert status == 200
        print(f"查询成功！")

        print(f"✅ guest用户更新自身详细信息display_name,phone和password：")
        user_id_guest = "100"
        update_user_body = {
            "user_name": "guest",
            "display_name": "guest-updated",
            "email": "guest@test.com",
            "phone": "12345678902",
            "password": "TGV0bWVpbjEyMzQ=",
        }
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_guest}",
            body=update_user_body,
            headers=header_guest,
        )
        assert status == 200

        header_guest = header.get_basic_auth_header("guest", "Letmein1234")
        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_guest}",
            headers=header_guest,
        )
        assert status == 200
        assert res_body.display_name == "guest-updated"
        assert res_body.phone == "12345678902"
        print(f"✅ guest用户更新自身信息后重新登录成功！")

        print(f"✅ guest用户更新testuser-1的display_name和phone：")
        user_id_1 = "3"
        update_user_body = {
            "user_name": "testuser-1",
            "display_name": "testuser-1-updated",
            "email": "testuser-1@test.com",
            "phone": "12345678903",
        }
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_1}",
            body=update_user_body,
            headers=header_guest,
        )
        assert status == 403
        print(f"guest用户无权限更新其他用户信息！")

        print(f"✅ guest用户更新自身的全局角色为Admin：")
        update_roles_body = {"role_id_list": [1]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_guest}/roles",
            body=update_roles_body,
            headers=header_guest,
        )
        assert status == 403
        print(f"guest用户无权限更新自身的全局角色！")

        print(f"✅ guest用户更新testuser-1的全局角色为Admin：")
        update_roles_body = {"role_id_list": [1]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_1}/roles",
            body=update_roles_body,
            headers=header_guest,
        )
        assert status == 403
        print(f"guest用户无权限更新其他用户的全局角色！")

        # 查询指定用户，返回所有级别角色
        status, _, res_body = client.get(f"/api/v2/iam/users/5", headers=header_admin)
        assert set(res_body.role_name_list) == set(
            ["User", "OrganizationAdmin", "ProjectAdmin", "QueueUser"]
        )
        print(f"查询指定用户成功!")

        print(f"=================IAM用户生命周期测试 End =================")

        print(f"=================修复密码bug测试 =================")
        print(f"✅ 创建用户 testuser-21：")
        create_user_body = {
            "user_name": "testuser-21",
            "display_name": "TestUser21",
            "password": "dGVzdHVzZXItMjE=",
            "email": "testuser-21@test.com",
            "role_ids": [11],
        }
        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 200
        user_id_21 = res_body.user_id
        print(f"创建用户成功，用户ID：{user_id_21}")

        print(f"✅ 更新用户 testuser-21的password：")
        update_user_body = {
            "user_name": "testuser-21",
            "display_name": "TestUser21",
            "email": "testuser-21@test.com",
            "password": "Q2hhbmRsZXJDaGFuZGxlckNoYW5kbGVyQ2hhbmRsZXJDaGFuZGxlckNoYW5kbGVyQ2hhbmRsZXJDaGFuZGxl",
        }
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_21}",
            body=update_user_body,
            headers=header_admin,
        )
        assert status == 200
        print(f"更新用户成功!")

        print(f"✅ 使用新密码登录用户 testuser-21：")
        header_user21 = header.get_basic_auth_header(
            "testuser-21",
            "ChandlerChandlerChandlerChandlerChandlerChandlerChandlerChandle",
        )
        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_21}",
            headers=header_user21,
        )
        assert status == 200
        print(f"使用新密码登录成功！")

        print("=================测试用户禁用/解禁功能 Start =================")
        create_user_body = {
            "user_name": "testuser-14",
            "display_name": "TestUser14",
            "password": "VGVzdDE0IQ==",
            "email": "testuser-14@test.com",
            "role_ids": [2],
            "phone": "",
        }

        status, _, res_body = client.post(
            "/api/v2/iam/users",
            body=create_user_body,
            headers=header_admin,
        )
        assert status == 200
        user_id_14 = res_body.user_id
        print("创建普通用户testuser-14成功，用户ID：", user_id_14)
        print("res_body:", res_body)

        updateUserStatusRequest = {}

        print(f"✅ 禁用用户 testuser-14：")
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_14}/block",
            body=updateUserStatusRequest,
            headers=header_admin,
        )
        assert status == 200
        print(f"禁用用户成功！")
        print("res_body:", res_body)


        print(f"✅ 查询禁用后的testuser-14的status：")
        user_id_guest = 105
        status, _, res_body = client.get(
            f"/api/v2/iam/users?user_name=testuser-14",
            headers=header_admin,
        )
        assert status == 200
        assert res_body.user_info_list[0].status == "disabled"
        print(f"查询成功！")
        print("res_body:", res_body)


        print(f"✅ 更改禁用用户 testuser-14的phone：")
        update_user_body = {
            "user_name": "testuser-14",
            "display_name": "TestUser14",
            "email": "testuser-14@test.com",
            "phone": "12345678914",
        }
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_14}",
            body=update_user_body,
            headers=header_admin,
        )
        assert status == 200
        print(f"更新用户成功!")
        print("res_body:", res_body)

        print(f"✅ 被禁用的用户 testuser-14登录：")
        header_user14 = header.get_basic_auth_header("testuser-14", "Test14!")
        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_14}",
            headers=header_user14,
        )
        assert status == 412
        print(f"被禁用的用户无法使用系统！")

        print(f"✅ 解禁用户 testuser-14：")
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_14}/unblock",
            body=updateUserStatusRequest,
            headers=header_admin,
        )
        assert status == 200
        print(f"解禁用户成功！")
        print("res_body:", res_body)

        print(f"✅ 查询解禁后的testuser-14的status：")
        user_id_guest = 105
        status, _, res_body = client.get(
            f"/api/v2/iam/users?user_name=testuser-14",
            headers=header_admin,
        )
        assert status == 200
        assert res_body.user_info_list[0].status == "active"
        print(f"查询成功！")
        print("res_body:", res_body)

        print(f"✅ 解禁后的用户 testuser-14登录：")
        header_user14 = header.get_basic_auth_header("testuser-14", "Test14!")
        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_14}",
            headers=header_user14,
        )
        assert status == 200
        print(f"解禁后的用户可以正常使用系统！")

        print(f"✅ 禁用用户admin：")
        status, _, res_body = client.put(
            f"/api/v2/iam/users/1/block",
            body=updateUserStatusRequest,
            headers=header_admin,
        )
        assert status == 403
        print(f"不能禁用admin用户！")

        print(f"✅ 禁用用户admin：")
        status, _, res_body = client.put(
            f"/api/v2/iam/users/1/unblock",
            body=updateUserStatusRequest,
            headers=header_admin,
        )
        assert status == 403
        print(f"不能解禁admin用户！")

        print(f"✅ 删除用户admin：")
        status, _, res_body = client.delete(
            f"/api/v2/iam/users/1",
            headers=header_admin,
        )
        assert status == 403
        print(f"不能删除admin用户！")

        print(f"✅ 修改用户admin的全局角色：")
        update_roles_body = {"role_id_list": [2]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/1/roles",
            body=update_roles_body,
            headers=header_admin,
        )
        assert status == 403
        print(f"不能修改admin用户的全局角色！")

        print("=================测试用户禁用/解禁功能 End =================")

        print(f"=================组织管理员ViewUser权限测试 Start =================")
        print(f"✅ [1] 创建组织 test-org1：")
        # 创建组织
        create_org_body = {
            "name": "test-org1",
            "owner_id": 3,
            "description": "fvt test organization-1",
            "computing_quota_item_list": [
                {
                    "resource_spec": {
                        "machine_model": "A100-1",
                        "accelerator_count": 1,
                        "cpu_cores": 4,
                        "host_mem_mib": 2000,
                    },
                    "priority": "guaranteed",
                },
                {
                    "resource_spec": {
                        "machine_model": "A100-1",
                        "accelerator_count": 1,
                        "cpu_cores": 2,
                        "host_mem_mib": 1000,
                    },
                    "priority": "high",
                },
            ],
            "storage_quota": {
                "development_quota": {"total_quota": 20, "share_quota": 5},
                "asset_quota": {"total_quota": 10, "share_quota": 2},
            },
        }

        status, _, res_body = client.post(
            "/api/v2/org-units/organizations",
            body=create_org_body,
            headers=header_admin,
        )
        assert status == 200
        print(f"创建组织成功: {res_body}")

        organizationID = res_body.id
        print(f"组织ID: {organizationID}")

        print(f"✅ [2] 组织管理员 testuser-1 查询用户列表：")
        request_header_user1 = header.get_request_header(organization=organizationID,in_management_mode=True)
        request_header_user1.update(header_user1)
        status, _, res_body = client.get(
            f"/api/v2/iam/users",
            headers=request_header_user1,
        )
        assert status == 200
        print(f"查询成功!")

        # 添加平台普通用户user_id_13到组织内，角色为普通用户和组织报表分析员
        print(f"✅ [3] 组织管理员 testuser-1 添加组织内普通用户 testuser-15：")

        add_member_data = {
            "operation": "add",
            "member_roles_list": [{"user_id": user_id_13, "role_id_list": [4, 5]}],
        }

        status, _, res_body = client.post(
            f"/api/v2/org-units/organizations/{organizationID}/members",
            body=add_member_data,
            headers=header_user1,
        )
        assert status == 200
        print(f"添加组织成员成功: {res_body}")

        status, _, res_body = client.get(
            f"/api/v2/org-units/organizations/{organizationID}/members",
            headers=header_admin,
        )
        assert status == 200
        print(f"查询新增后的组织成员成功: {res_body}")
        assert len(res_body.member_roles_list) == 2
        assert res_body.member_roles_list[0].user_info.user_id == user_id_13
        assert len(res_body.member_roles_list[0].role_list) == 2
        assert res_body.member_roles_list[0].role_list[0].name in [
            "OrganizationNormalUser",
            "OrganizationReportingAnalyst",
        ]
        assert res_body.member_roles_list[0].role_list[1].name in [
            "OrganizationNormalUser",
            "OrganizationReportingAnalyst",
        ]

        # testuser-13查询用户列表
        print(f"✅ [4] 组织内普通用户 testuser-13 查询用户列表：")
        header_user13 = header.get_basic_auth_header("testuser-13", "Test13!")
        header_user13['Organization-ID'] = organizationID
        status, _, res_body = client.get(
            f"/api/v2/iam/users",
            headers=header_user13,
        )
        print(res_body)
        assert status == 403
        print(f"查询失败!")
        print(f"=================组织管理员ViewUser权限测试 End =================")


def start_and_init(ctx, platform_auth_headers):
    platformcenter = ctx.grpc_server("PlatformCenter")
    platformcenter.start()

    iam = ctx.grpc_server("QuotaManagerServer")
    iam.start()

    client = platformcenter.client(endpoint="restful")

    header_admin = platform_auth_headers["admin"]
    header_admin["In-Management-Mode"] = True

    header_guest = platform_auth_headers["guest"]
    header_guest["In-Management-Mode"] = True

    return client, header_admin, header_guest
