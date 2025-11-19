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
        assert res_body.global_role_list[0].id == '1'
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
        assert int(res_body.page.total) == 14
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
        assert res_body.global_role_list[0].id == '11'
        assert res_body.global_role_list[0].name == "User"
        assert res_body.global_role_list[0].display_name == "平台用户"
        print(f"创建用户成功！")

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
        assert res_body.user_info_list[0].global_role_list[0].id in['1','2']
        assert res_body.user_info_list[0].global_role_list[0].name in ["Admin","PlatformReportingAnalyst"]
        assert res_body.user_info_list[0].global_role_list[1].id in['1','2']
        assert res_body.user_info_list[0].global_role_list[1].name in ["Admin","PlatformReportingAnalyst"]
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
        user_id_guest = "2"
        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_guest}",
            headers=header_guest,
        )
        assert status == 200
        print(f"查询成功！")

        print(f"✅ guest用户更新自身详细信息display_name,phone和password：")
        user_id_guest = "2"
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
        status, _, res_body = client.get(
            f"/api/v2/iam/users/5", headers=header_admin
        )
        assert set(res_body.role_name_list) == set(["User", "OrganizationAdmin", "ProjectAdmin","QueueUser"])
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
            "role_ids": [11],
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

        updateUserStatusRequest = {}

        print(f"✅ 禁用用户 testuser-14：")
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_14}/block",
            body=updateUserStatusRequest,
            headers=header_admin,
        )
        assert status == 200
        print(f"禁用用户成功！")

        print(f"✅ 查询禁用后的testuser-14的status：")
        user_id_guest = 105
        status, _, res_body = client.get(
            f"/api/v2/iam/users?user_name=testuser-14",
            headers=header_admin,
        )
        print("res_body:", res_body)
        assert status == 200
        assert res_body.user_info_list[0].status == "disabled"
        print(f"查询成功！")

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

        print(f"✅ 查询解禁后的testuser-14的status：")
        user_id_guest = 105
        status, _, res_body = client.get(
            f"/api/v2/iam/users?user_name=testuser-14",
            headers=header_admin,
        )
        assert status == 200
        assert res_body.user_info_list[0].status == "active"
        print(f"查询成功！")

        print(f"✅ 解禁后的用户 testuser-14登录：")
        header_user14 = header.get_basic_auth_header("testuser-14", "Test14!")
        status, _, res_body = client.get(
            f"/api/v2/iam/users/{user_id_14}",
            headers=header_user14,
        )
        assert status == 200
        print(f"解禁后的用户可以正常使用系统！")
        print("=================测试用户禁用/解禁功能 End =================")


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
