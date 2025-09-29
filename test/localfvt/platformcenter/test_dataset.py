import pytest
import json

ORG_ID = "0198cc42-c677-7928-a767-5b6839c261fc"
PROJECT_ID = "1198cc42-c677-7928-a767-5b6839c261fc"

class TestDatasetManager:
    """数据集管理测试用例"""

    @pytest.mark.smoke
    def test_dataset_basic_operations(self, ctx, platform_auth_headers):
        """基础数据集操作测试"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 创建数据集请求
        create_dataset_request = {
            "dataset": {
                "name": "TestDataset",
                "source_name": "test_source",
                "description": "This is a test dataset",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {
                    "environment": "test",
                    "project": "dataset_test"
                }
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000
            }
        }

         # 准备请求头
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 禁止打印敏感信息
        print_headers = {**headers, "Authorization": "Basic *********"}

        # 打印格式化请求头
        print("\nRequest Headers:")
        print(json.dumps(print_headers, indent=4, ensure_ascii=False, sort_keys=True))

        # 创建数据集
        status, _, res_body = client.post("/api/v2/datasets", 
                                        body=create_dataset_request, 
                                        headers=headers)
        
        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建数据集成功: {res_body}")


        # 尝试创建同名数据集，应该失败
        status2, _, res_body2 = client.post("/api/v2/datasets",
                                          body=create_dataset_request,
                                          headers=headers)

        # 验证第二个数据集创建失败（应该返回409冲突错误）
        assert status2 == 409
        assert "already exists" in str(res_body2).lower()
        print(f"创建重复数据集失败（预期）: {res_body2}")


       
        # 获取数据集
        get_headers = {
            **auth_headers,
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }
        
        get_status, _, get_res_body = client.get(f"/api/v2/datasets/{dataset_id}", 
                                               headers=get_headers)
        
        # 验证获取成功
        assert get_status == 200
        assert get_res_body.dataset_item.id == dataset_id
        assert get_res_body.dataset_item.name == "TestDataset"
        print(f"获取数据集成功: {get_res_body}")

        # 测试获取不存在的数据集
        invalid_dataset_id = "00000000-0000-0000-0000-000000000001"
        invalid_status, _, invalid_res_body = client.get(f"/api/v2/datasets/{invalid_dataset_id}", 
                                                       headers=get_headers)
        
        # 验证获取不存在的数据集失败
        assert invalid_status == 404
        print(f"获取不存在的数据集失败（预期）: {invalid_res_body}")

        

        # 验证获取数据集版本 
        get_status, _, get_res_body = client.get(f"/api/v2/datasets/{dataset_id}/versions/{version_id}", 
                                               headers=get_headers)
        
        # 验证获取成功
        assert get_status == 200
        assert get_res_body.version_item.id == version_id
        assert get_res_body.version_item.name == "v1.0"
        print(f"获取数据集版本成功: {get_res_body}")

        # 测试获取不存在的版本
        invalid_version_id = "00000000-0000-0000-0000-000000000001"
        invalid_status, _, invalid_res_body = client.get(f"/api/v2/datasets/{dataset_id}/versions/{invalid_version_id}", 
                                                       headers=get_headers)
        
        # 验证获取不存在的数据集失败
        ########
        assert invalid_status == 404
        print(f"获取不存在的数据集版本失败（预期）: {invalid_res_body}")


        # 准备上传文件请求
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/octet-stream",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
            # 上传文件相关头信息
            "X-Original-File-Name": "test_dataset.csv",
            "X-File-Name": "/tmp/nginx_uploads/test_dataset.csv",
            "X-File-Size-Bytes": 102400,  # 100KB
        }

        # 上传版本文件
        status, _, res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/upload",
            headers=headers
        )
        
        # 验证上传成功
        assert status == 200
        assert res_body.id == version_id
        print(f"上传版本文件成功: {res_body}")



    @pytest.mark.smoke
    def test_update_delete_add_dataset(self, ctx, platform_auth_headers):
        """测试更新、删除、添加数据集功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 首先创建一个数据集用于测试
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForUpdate",
                "source_name": "test_source_update",
                "description": "This is a test dataset for update",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "BATCH_INFER",
                "tags": {
                    "environment": "test",
                    "project": "update_test"
                }
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000
            }
        }

        # 创建数据集
        status, _, res_body = client.post("/api/v2/datasets", 
                                        body=create_dataset_request, 
                                        headers=headers)
        
        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        print(f"创建用于更新测试的数据集成功: {res_body}")

        # 准备更新数据集的请求
        update_dataset_request = {
            "dataset_id": dataset_id,
            "name": "UpdatedTestDataset",
            "description": "This is an updated test dataset",
            "tags": {
                "environment": "test",
                "project": "update_test",
                "updated": "true"
            }
        }

        # 更新数据集
        update_status, _, update_res_body = client.put(f"/api/v2/datasets/{dataset_id}",
                                                     body=update_dataset_request,
                                                     headers=headers)
        
        # 验证更新成功
        assert update_status == 200
        assert update_res_body.id == dataset_id
        print(f"更新数据集成功: {update_res_body}")

        # 验证更新后的数据集信息
        get_status, _, get_res_body = client.get(f"/api/v2/datasets/{dataset_id}", 
                                               headers=headers)
        
        # 验证获取成功并且信息已更新
        assert get_status == 200
        assert get_res_body.dataset_item.name == "UpdatedTestDataset"
        assert get_res_body.description == "This is an updated test dataset"
        assert get_res_body.tags.environment == "test"
        print(f"验证更新后的数据集信息成功: {get_res_body}")

        # 测试更新不存在的数据集
        invalid_dataset_id = "00000000-0000-0000-0000-000000000001"
        invalid_update_status, _, invalid_update_res_body = client.put(f"/api/v2/datasets/{invalid_dataset_id}",
                                                                    body=update_dataset_request,
                                                                    headers=headers)
        
        # 验证更新不存在的数据集失败
        assert invalid_update_status == 404
        print(f"更新不存在的数据集失败（预期）: {invalid_update_res_body}")


         # 准备添加新版本的请求
        add_version_request = {
            "dataset_id": dataset_id,
            "version": {
                "name": "v2.0",
                "description": "Second version",
                "import_method": "UPLOAD",
                "size": 2048000
            }
        }


        # 添加新版本
        add_status, _, add_res_body = client.post(f"/api/v2/datasets/{dataset_id}/versions",
                                                body=add_version_request,
                                                headers=headers)
        
        # 验证添加成功
        assert add_status == 200
        new_version_id = add_res_body.id
        assert new_version_id is not None
        print(f"添加新版本成功: {add_res_body}")

        # 验证新版本存在
        get_status, _, get_res_body = client.get(f"/api/v2/datasets/{dataset_id}/versions/{new_version_id}", 
                                               headers=headers)
        
        # 验证获取成功
        assert get_status == 200
        assert get_res_body.version_item.id == new_version_id
        assert get_res_body.version_item.name == "v2.0"
        print(f"验证新版本信息成功: {get_res_body}")


         # 删除数据集
        delete_status, _, delete_res_body = client.delete(f"/api/v2/datasets/{dataset_id}",
                                                        headers=headers)
        
        # 验证删除成功
        assert delete_status == 200
        assert delete_res_body.id == dataset_id
        print(f"删除数据集成功: {delete_res_body}")

        # 验证数据集已被删除
        get_status, _, get_res_body = client.get(f"/api/v2/datasets/{dataset_id}/versions/{new_version_id}", 
                                               headers=headers)
        assert get_res_body.version_item.status == "DELETING"
        print(f"验证数据集已被删除（预期）: {get_res_body}")


    @pytest.mark.smoke
    def test_delete_temp_files(self, ctx, platform_auth_headers):
        """测试删除临时文件功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 首先创建一个数据集用于测试删除临时文件
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForDeleteTempFiles",
                "source_name": "test_source_delete_temp_files",
                "description": "This is a test dataset for delete temp files",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {
                    "environment": "test",
                    "project": "delete_temp_files_test"
                }
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000
            }
        }

        # 创建数据集
        status, _, res_body = client.post("/api/v2/datasets", 
                                        body=create_dataset_request, 
                                        headers=headers)
        
        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建用于删除临时文件测试的数据集成功: {res_body}")

        # 准备删除指定文件的请求
        delete_specific_files_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "file_names": ["temp_file1.txt", "temp_file2.csv", "temp_file3.json"],
            "delete_all_files": False
        }

        # 删除指定的临时文件
        delete_specific_status, _, delete_specific_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/filesBatchDelete",
            body=delete_specific_files_request,
            headers=headers
        )
        
        # 验证删除成功（即使文件不存在也应该成功）
        assert delete_specific_status == 200
        assert delete_specific_res_body.all_success == True
        print(f"删除指定临时文件成功: {delete_specific_res_body}")

        # 准备删除所有文件的请求
        delete_all_files_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "file_names": [],  # 当delete_all_files为True时，此字段被忽略
            "delete_all_files": True
        }

        # 删除所有临时文件
        delete_all_status, _, delete_all_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/filesBatchDelete",
            body=delete_all_files_request,
            headers=headers
        )
        
        # 验证删除成功
        assert delete_all_status == 200
        assert delete_all_res_body.all_success == True
        print(f"删除所有临时文件成功: {delete_all_res_body}")
        

    @pytest.mark.smoke
    def test_share_listfiles_version(self, ctx, platform_auth_headers):
        """测试分享版本功能"""
        # 获取平台中心服务
        platformcenter = ctx.grpc_server("PlatformCenter")
        platformcenter.start()

        client = platformcenter.client(endpoint="restful")

        # 准备请求头
        auth_headers = platform_auth_headers["admin"]
        headers = {
            **auth_headers,
            "Content-Type": "application/json",
            "Organization-ID": ORG_ID,
            "Project-ID": PROJECT_ID,
        }

        # 首先创建一个数据集用于测试分享版本
        create_dataset_request = {
            "dataset": {
                "name": "TestDatasetForShareVersion",
                "source_name": "test_source_share_version",
                "description": "This is a test dataset for share version",
                "category": "LLM_FT",
                "format": "ALPACA_FT",
                "purpose": "TRAINING",
                "tags": {
                    "environment": "test",
                    "project": "share_version_test"
                }
            },
            "version": {
                "name": "v1.0",
                "description": "Initial version",
                "import_method": "UPLOAD",
                "size": 1024000
            }
        }

        # 创建数据集
        status, _, res_body = client.post("/api/v2/datasets", 
                                        body=create_dataset_request, 
                                        headers=headers)
        
        # 验证创建成功
        assert status == 200
        dataset_id = res_body.id
        version_id = res_body.version_id
        print(f"创建用于分享版本测试的数据集成功: {res_body}")

        # 测试分享版本到项目范围
        share_project_request = {
            "dataset_id": dataset_id,
            "version_id": version_id,
            "scope_type": "PROJECT",  # 2 in proto enum
            "scope_id": PROJECT_ID,
            "name": "SharedDatasetToProject",
            "description": "Dataset shared to project",
            "version_name": "sharedv1.0",
            "version_description": "Shared version description"
        }

        share_project_status, _, share_project_res_body = client.post(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/share",
            body=share_project_request,
            headers=headers
        )
        
        # 验证分享到项目成功
        assert share_project_status == 200
        assert share_project_res_body.dataset_id is not None
        assert share_project_res_body.version_id is not None
        print(f"分享版本到项目成功: {share_project_res_body}")


        # 测试列出版本文件
        list_files_status, _, list_files_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/files",
            headers=headers
        )
        
        # 验证列出文件成功
        assert list_files_status == 200
        print(f"列出版本文件成功: {list_files_res_body}")


         # 测试检查上传前提条件
        check_upload_status, _, check_upload_res_body = client.get(
            f"/api/v2/datasets/{dataset_id}/versions/{version_id}/checkUploadPrerequisites",
            headers=headers
        )
        
        # 验证检查上传前提条件成功
        assert check_upload_status == 200
        print(f"检查上传前提条件成功: {check_upload_res_body}")