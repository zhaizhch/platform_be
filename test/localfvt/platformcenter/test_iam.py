import pytest


class TestIam:
    @pytest.mark.smoke
    def test_iam(self, ctx, platform_auth_headers):
        client, header_admin = start_and_init(ctx, platform_auth_headers)

        header_user1 = platform_auth_headers["testuser-1"]
        header_user1["In-Management-Mode"] = True
        print(f"=================IAM用户生命周期测试 Start =================")
        print(f"✅ [1] 创建用户testuser-11：")

        create_user_body = {
            "user_name": "testuser-11",
            "display_name": "TestUser11",
            "password": "Test11!",
            "email": "testuser-11@test.com",
            "role_names": ["PlatformReportingAnalyst"],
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
            "password": "Test12!",
            "email": "testuser-12@test.com",
            "role_names": ["Admin"],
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
        assert res_body.global_role_name_list == ["Admin"]
        assert res_body.global_role_display_name_list == ["平台管理员"]
        user_id_12 = res_body.user_id
        print(f"创建用户成功，用户ID：{user_id_12}")

        print(f"✅ 创建用户 testuser-13，email重复：")
        create_user_body = {
            "user_name": "testuser-13",
            "display_name": "TestUser13",
            "password": "Test13!",
            "email": "testuser-12@test.com",
            "role_names": ["Admin"],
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
            "password": "Test13!",
            "email": "testuser-13@test.com",
            "role_names": ["Admin"],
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
            "password": "password12",
        }
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_12}",
            body=update_user_body,
            headers=header_admin,
        )
        assert status == 200
        print(f"更新用户成功!")

        print(f"✅ 更新用户 testuser11的全局角色：")
        update_roles_body = {"role_name_list": ["Admin", "PlatformReportingAnalyst"]}
        status, _, res_body = client.put(
            f"/api/v2/iam/users/{user_id_11}/roles",
            body=update_roles_body,
            headers=header_admin,
        )
        assert status == 200
        print(f"更新用户成功!")

        print(f"✅ 更新不存在的用户 testuser18的全局角色：")
        user_id_18 = 9999
        update_roles_body = {"role_name_list": ["OrganizationAdmin"]}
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
            "password": "Test13!",
            "email": "testuser-13@test.com",
            "role_names": [""],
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
        assert res_body.global_role_name_list == [""]
        assert res_body.global_role_display_name_list == [""]
        print(f"创建用户成功！")

        print(
            f"✅ 更新普通用户 testuser-13的全局角色为Admin和PlatformReportingAnalyst："
        )
        user_id_13 = res_body.user_id
        update_roles_body = {"role_name_list": ["Admin", "PlatformReportingAnalyst"]}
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
        assert res_body.user_info_list[0].global_role_name_list == [
            "Admin",
            "PlatformReportingAnalyst",
        ]
        print(f"更新用户成功!")

        print(f"✅ 更新普通用户 testuser-13的全局角色为空：")
        update_roles_body = {"role_name_list": [""]}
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
        assert res_body.user_info_list[0].global_role_name_list == [""]
        print(f"更新用户成功!")


def start_and_init(ctx, platform_auth_headers):
    platformcenter = ctx.grpc_server("PlatformCenter")
    platformcenter.start()

    iam = ctx.grpc_server("QuotaManagerServer")
    iam.start()

    client = platformcenter.client(endpoint="restful")

    header_admin = platform_auth_headers["admin"]
    header_admin["In-Management-Mode"] = True

    return client, header_admin
