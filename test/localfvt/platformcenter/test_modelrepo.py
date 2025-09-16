import pytest
import json
from typing import Dict, Any
from test.localfvt.utils import header


class TestModelRepo:
    """ModelRepo 服务测试类"""

    @pytest.mark.smoke
    @pytest.mark.regression
    def test_model_repo_comprehensive(self, ctx, platform_auth_headers):
        """综合测试ModelRepo服务的所有功能"""
        try:
            print("Starting comprehensive ModelRepo test...")
            
            # 获取PlatformCenter服务器的HTTP客户端并启动服务
            print("Getting PlatformCenter server...")
            platform_server = ctx.grpc_server("PlatformCenter")
            print(f"Platform server: {platform_server}")
            
            # 启动 PlatformCenter 服务
            print("Starting PlatformCenter service...")
            platform_server.start()
            print("PlatformCenter service started successfully")
            
            print("Getting HTTP client...")
            client = platform_server.client(endpoint="restful")
            print(f"HTTP client: {client}")
            
            # 测试1: 查询模型列表
            print("\n=== Test 1: List Models ===")
            status, headers, body = client.get(
                "/api/v2/models?page=1&page_size=10&owner_id=1",
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                assert body is not None
                if hasattr(body, 'models'):
                    assert isinstance(body.models, list)
                    # Check for paging structure
                    if hasattr(body, 'paging') and hasattr(body.paging, 'total'):
                        assert isinstance(body.paging.total, (int, str))
                        total = int(body.paging.total) if isinstance(body.paging.total, str) else body.paging.total
                        print(f"Found {total} models")
                    elif hasattr(body, 'total'):
                        assert isinstance(body.total, int)
                        print(f"Found {body.total} models")
                    else:
                        print("No total count found in response")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ List models test passed")
            
            # 测试2: 创建模型
            print("\n=== Test 2: Create Model ===")
            request_body = {
                "model_info": {
                    "name": "test-model-001",
                    "type": "LLM",
                    "usage": "text-generation",
                    "language": "CN_EN",
                    "cluster_id": "00000000-0000-0000-0000-000000000000",
                    "frameworks": ["pytorch", "transformers"],
                    "description": "测试用大语言模型",
                    "readme": "# 测试模型\n这是一个用于测试的模型",
                    "source_website": "HUGGINGFACE"
                },
                "revision_info": {
                    "name": "v1.0.0",
                    "import_method": "DOWNLOAD",
                    "readme": "# 测试模型版本\n这是一个用于测试的模型版本",
                    "source_version": "main"
                }
            }
            
            status, headers, body = client.post(
                "/api/v2/models",
                body=request_body,
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'model') and hasattr(body, 'revision'):
                    assert body.model.name == "test-model-001"
                    assert body.model.type == "LLM"
                    print("Model created successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Create model test passed")
            
            # 测试3: 获取模型详情
            print("\n=== Test 3: Get Model ===")
            model_id = "550e8400-e29b-41d4-a716-446655440001"
            
            status, headers, body = client.get(
                f"/api/v2/models/{model_id}?include_revisions=true",
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'model'):
                    assert body.model.id == model_id
                    if hasattr(body.model, 'revisions'):
                        print("Model with revisions retrieved successfully")
                    else:
                        print("Model retrieved successfully (no revisions)")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Get model test passed")
            
            # 测试4: 更新模型信息
            print("\n=== Test 4: Update Model ===")
            request_body = {
                "model_info": {
                    "name": "updated-test-model",
                    "description": "更新后的测试模型描述",
                    "usage": "updated-usage",
                    "frameworks": ["pytorch", "transformers", "onnx"]
                }
            }
            
            status, headers, body = client.put(
                f"/api/v2/models/{model_id}",
                body=request_body,
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'success'):
                    assert body.success is True
                    print("Model updated successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Update model test passed")
            
            # 测试5: 获取模型统计信息
            print("\n=== Test 5: Get Model Statistics ===")
            status, headers, body = client.get(
                "/api/v2/models/statistic?scope=platform",
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'counts') and hasattr(body, 'total'):
                    assert isinstance(body.counts, dict)
                    assert isinstance(body.total, int)
                    print("Model statistics retrieved successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Get model statistics test passed")
            
            # 测试6: 获取模型版本列表
            print("\n=== Test 6: List Model Revisions ===")
            status, headers, body = client.get(
                f"/api/v2/models/{model_id}/revisions?page=1&page_size=10",
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'revisions'):
                    assert isinstance(body.revisions, list)
                    # Check for paging structure
                    if hasattr(body, 'paging') and hasattr(body.paging, 'total'):
                        total = int(body.paging.total) if isinstance(body.paging.total, str) else body.paging.total
                        print(f"Model revisions retrieved successfully, total: {total}")
                    elif hasattr(body, 'total'):
                        assert isinstance(body.total, int)
                        print(f"Model revisions retrieved successfully, total: {body.total}")
                    else:
                        print("Model revisions retrieved successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ List model revisions test passed")
            
            # 测试7: 创建模型版本
            print("\n=== Test 7: Create Model Revision ===")
            request_body = {
                "revision_info": {
                    "name": "v1.1.0",
                    "import_method": "DOWNLOAD",
                    "readme": "# 测试模型版本v1.1.0\n这是一个用于测试的模型版本",
                    "source_version": "main"
                }
            }
            
            status, headers, body = client.post(
                f"/api/v2/models/{model_id}/revisions",
                body=request_body,
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'revision'):
                    assert body.revision.version == "v1.1.0"
                    assert body.revision.import_method == "DOWNLOAD"
                    print("Model revision created successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Create model revision test passed")
            
            # 测试8: 获取模型版本详情
            print("\n=== Test 8: Get Model Revision ===")
            revision_id = "550e8400-e29b-41d4-a716-446655440002"
            
            status, headers, body = client.get(
                f"/api/v2/models/{model_id}/revisions/{revision_id}",
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'revision'):
                    assert body.revision.id == revision_id
                    assert body.revision.model_id == model_id
                    print("Model revision retrieved successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Get model revision test passed")
            
            # 测试9: 批量删除模型
            print("\n=== Test 9: Batch Delete Models ===")
            request_body = {
                "model_ids": [
                    "550e8400-e29b-41d4-a716-446655440003",
                    "550e8400-e29b-41d4-a716-446655440004"
                ]
            }
            
            status, headers, body = client.post(
                "/api/v2/models:batchDelete",
                body=request_body,
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'results'):
                    assert isinstance(body.results, list)
                    print("Batch delete operation completed successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Batch delete models test passed")
            
            # 测试10: 设置模型推荐状态
            print("\n=== Test 10: Set Model Recommend ===")
            request_body = {
                "recommend": True
            }
            
            status, headers, body = client.put(
                f"/api/v2/models/{model_id}/recommend",
                body=request_body,
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'success'):
                    assert body.success is True
                    print("Model recommend status set successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Set model recommend test passed")
            
            # 测试11: 重新下载版本
            print("\n=== Test 11: Redownload Revision ===")
            status, headers, body = client.post(
                f"/api/v2/models/{model_id}/revisions/{revision_id}",
                headers=platform_auth_headers["admin"]
            )
            
            print(f"Status: {status}")
            print(f"Body: {body}")
            
            assert status in [200, 201, 204], f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            
            if status == 200:
                if hasattr(body, 'success'):
                    assert body.success is True
                    print("Model revision redownload initiated successfully")
                else:
                    print(f"Response body attributes: {dir(body)}")
            print("✓ Redownload revision test passed")
            
            print("\n=== All ModelRepo tests completed successfully! ===")
                
        except Exception as e:
            print(f"Test failed with exception: {e}")
            import traceback
            traceback.print_exc()
            raise
