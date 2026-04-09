import os
import time
import uuid

import pytest

from test.localfvt.utils import header

class TestServiceToken:

    @pytest.mark.smoke
    def test_service_token(self, ctx):
        """ service token verify test """
        platformctl = ctx.platformctl("PlatformctlTool")
        # 临时文件路径
        current_dir = os.getcwd()
        unique_id = uuid.uuid4().hex[:8]
        tmp_file = os.path.join(current_dir, f"platformctl_{unique_id}.stdout")
        platformctl.set_stdout(tmp_file)
        platformctl.start()

        stdout_content = wait_for_content(tmp_file)
        key_part = stdout_content.split("APIKey:")[1]
        api_key = key_part.split('\n', 1)[0].strip()
        assert len(api_key) > 0
        os.remove(tmp_file)

        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()
        client = platformcenter.client(endpoint="restful")

        # 验证生成的service token
        apikey_auth_header = {'In-Management-Mode': 'true', 'Authorization': f'APIKey {api_key}'}
        status, _, res_body = client.post("/api/v2/iam/auth/token/login", headers=apikey_auth_header)
        assert status == 200
        assert res_body.user_name=='service-user'
        expire_time=res_body.expired_time
        # 测试token的有效期为1D
        assert (float(expire_time)-time.time()) <= 24 * 60 * 60
        print(f"✅ 成功验证service token")

        # 验证更新后的admin密码
        header_admin = header.get_basic_auth_header("admin","Letmein123")
        status, _, res_body = client.post("/api/v2/iam/auth/token/login", headers=header_admin)
        assert status == 200
        assert res_body.user_name=='admin'
        print(f"✅ 成功验证修改后的admin密码")

        # 验证QM可以使用生成的service token启动
        pmc = ctx.grpc_server("QuotaManagerServer")
        new_env_vars = {
            'SERVICE_TOKEN': api_key
        }
        pmc.update_env(new_env_vars)
        pmc.start()
        assert pmc.health() == True

        # 验证不可使用service user的密码登录
        header_service_user = header.get_basic_auth_header("service-user","cY8pZR2qKx9NfB3mD7tV")
        status, _, res_body = client.post("/api/v2/iam/auth/token/login", headers=header_service_user)
        assert status == 401
        print(f"✅ 成功验证不可使用service-user密码登录")

        # 验证不可删除service user
        status,_, res_body = client.delete(f"/api/v2/iam/users/2", headers=apikey_auth_header)
        assert status == 403
        print(f"✅ 成功验证不可删除service user")

        # 验证不可修改service user
        update_user_body = {
            "user_name": "service-user",
            "display_name": "service-user",
            "email": "service-user@test.com",
        }
        status, _, res_body = client.put(
            f"/api/v2/iam/users/2",
            body=update_user_body,
            headers=apikey_auth_header,
        )
        assert status == 403
        print(f"✅ 成功验证不可修改service user")

def wait_for_content(tmp_file):
    start_time = time.time()
    while time.time() - start_time < 30:
        if os.path.exists(tmp_file):
            file_size = os.path.getsize(tmp_file)
            if file_size > 0:
                with open(tmp_file, 'r', encoding='utf-8') as f:
                    content = f.read()
                if content.strip() and "APIKey:" in content:
                    return content
        time.sleep(0.5)
    raise Exception(f"Failed to find 'APIKey:' in {tmp_file} after 30 seconds.")