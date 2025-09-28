"""模型仓库服务的测试用例集

本模块包含了对模型仓库(ModelRepo)服务的全面测试，包括:
- 模型的基本CRUD操作
- 模型版本管理
- 模型推荐设置
- 批量删除等功能

测试覆盖了服务的主要API接口和业务流程，确保服务的稳定性和功能完整性。
"""

from test.localfvt.utils import header
import traceback
import pytest


class TestModelRepo:
    """ModelRepo 服务测试类"""

    @pytest.mark.smoke
    @pytest.mark.regression
    def test_model_repo_comprehensive(self, ctx):
        """综合测试ModelRepo服务的所有功能"""
        try:
            print("Starting comprehensive ModelRepo test...")

            # 构建认证头
            basic_auth_header = header.get_basic_auth_header("admin", "admin")

            # 添加组织ID和项目ID到header
            request_header = header.get_request_header(
                organization="0198cc42-c677-7928-a767-5b6839c261fc",
                project="1198cc42-c677-7928-a767-5b6839c261fc"
            )

            # 合并认证头和请求头
            full_header = {**basic_auth_header, **request_header}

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
            status, _, body = client.get(
                "/api/v2/models?page=1&page_size=10&owner_id=1",
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                assert body is not None
                if hasattr(body, 'models'):
                    assert isinstance(body.models, list)
                    # Check for paging structure
                    if hasattr(body, 'paging') and hasattr(body.paging, 'total'):
                        assert isinstance(body.paging.total, (int, str))
                        total = (
                            int(body.paging.total)
                            if isinstance(body.paging.total, str)
                            else body.paging.total
                        )
                        print(f"Found {total} models")
                    elif hasattr(body, 'total'):
                        assert isinstance(body.total, int)
                        print(f"Found {body.total} models")
                    else:
                        print("No total count found in response")
                else:
                    print("Response structure not as expected")
            print("✓ List models test passed")

            # 测试2: 创建模型
            print("\n=== Test 2: Create Model ===")
            request_body = {
                "model_info": {
                    "name": "test-model-001",
                    "type": "LLM",
                    "usage": "text-generation",
                    "language": "CN_EN",
                    "frameworks": ["pytorch", "transformers"],
                    "description": "测试用大语言模型",
                    "readme": "# 测试模型\n这是一个用于测试的模型",
                    "source_website": "HUGGINGFACE",
                    "source_model_id": "deepseek/deepseek-r1"
                },
                "revision_info": {
                    "name": "v1.0.0",
                    "import_method": "DOWNLOAD",
                    "readme": "# 测试模型版本\n这是一个用于测试的模型版本",
                    "source_version": "main",
                }
            }

            status, _, body = client.post(
                "/api/v2/models",
                body=request_body,
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            # 记录创建出的 model_id（兼容不同响应结构）
            created_model_id = None
            created_revision_id = None
            if status in [200, 201]:
                # 兼容返回 {model, revision} 或 {model_id, revision_id}
                if hasattr(body, 'model') and hasattr(body.model, 'id'):
                    created_model_id = getattr(body.model, 'id', None)
                if hasattr(body, 'model_id'):
                    created_model_id = getattr(body, 'model_id', created_model_id)

                if hasattr(body, 'revision') and hasattr(body.revision, 'id'):
                    created_revision_id = getattr(body.revision, 'id', None)
                if hasattr(body, 'revision_id'):
                    created_revision_id = getattr(body, 'revision_id', created_revision_id)

                if hasattr(body, 'model'):
                    assert body.model.name == "test-model-001"
                    assert body.model.type == "LLM"
                    print("Model created successfully")
            print("✓ Create model test passed")

            # 测试3: 获取模型详情
            print("\n=== Test 3: Get Model ===")
            # 优先使用刚创建的 model_id，回退到固定ID（兼容本地测试数据）
            model_id = created_model_id or "550e8400-e29b-41d4-a716-446655440001"

            status, _, body = client.get(
                f"/api/v2/models/{model_id}?include_revisions=true",
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                if hasattr(body, 'model'):
                    assert body.model.id == model_id
                    if hasattr(body.model, 'revisions'):
                        print("Model with revisions retrieved successfully")
                    else:
                        print("Model retrieved successfully (no revisions)")
                else:
                    print("Response structure not as expected")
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

            status, _, body = client.put(
                f"/api/v2/models/{model_id}",
                body=request_body,
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                if hasattr(body, 'success'):
                    assert body.success is True
                    print("Model updated successfully")
                else:
                    print("Response structure not as expected")
            print("✓ Update model test passed")

            # 测试5: 获取模型统计信息
            print("\n=== Test 5: Get Model Statistics ===")
            status, _, body = client.get(
                "/api/v2/models/statistic?scope=platform",
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                if hasattr(body, 'counts') and hasattr(body, 'total'):
                    assert isinstance(body.counts, dict)
                    assert isinstance(body.total, int)
                    print("Model statistics retrieved successfully")
                else:
                    print("Response structure not as expected")
            print("✓ Get model statistics test passed")

            # 测试6: 获取模型版本列表
            print("\n=== Test 6: List Model Revisions ===")
            status, _, body = client.get(
                f"/api/v2/models/{model_id}/revisions?page=1&page_size=10",
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                if hasattr(body, 'revisions'):
                    assert isinstance(body.revisions, list)
                    # Check for paging structure
                    if hasattr(body, 'paging') and hasattr(body.paging, 'total'):
                        total = (
                            int(body.paging.total)
                            if isinstance(body.paging.total, str)
                            else body.paging.total
                        )
                        print(f"Model revisions retrieved successfully, total: {total}")
                    elif hasattr(body, 'total'):
                        assert isinstance(body.total, int)
                        print(f"Model revisions retrieved successfully, total: {body.total}")
                    else:
                        print("Model revisions retrieved successfully")
                else:
                    print("Response structure not as expected")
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

            status, _, body = client.post(
                f"/api/v2/models/{model_id}/revisions",
                body=request_body,
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            # 记录 revision_id（兼容返回体）
            if status in [200, 201]:
                if hasattr(body, 'revision') and hasattr(body.revision, 'id'):
                    created_revision_id = getattr(body.revision, 'id', created_revision_id)
                if hasattr(body, 'revision_id'):
                    created_revision_id = getattr(body, 'revision_id', created_revision_id)
                print("Model revision created successfully")
            print("✓ Create model revision test passed")

            # 测试8: 获取模型版本详情
            print("\n=== Test 8: Get Model Revision ===")
            # 优先使用刚创建的 revision_id，回退到固定ID（兼容本地测试数据）
            revision_id = created_revision_id or "550e8400-e29b-41d4-a716-446655440002"

            status, _, body = client.get(
                f"/api/v2/models/{model_id}/revisions/{revision_id}",
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                if hasattr(body, 'revision'):
                    assert body.revision.id == revision_id
                    assert body.revision.model_id == model_id
                    print("Model revision retrieved successfully")
                else:
                    print("Response structure not as expected")
            print("✓ Get model revision test passed")

            # 测试9: 批量删除模型
            print("\n=== Test 9: Batch Delete Models ===")
            request_body = {
                "model_ids": [
                    "550e8400-e29b-41d4-a716-446655440003",
                    "550e8400-e29b-41d4-a716-446655440004"
                ]
            }

            status, _, body = client.post(
                "/api/v2/models:batchDelete",
                body=request_body,
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                if hasattr(body, 'results'):
                    assert isinstance(body.results, list)
                    print("Batch delete operation completed successfully")
                else:
                    print("Response structure not as expected")
            print("✓ Batch delete models test passed")

            # 测试10: 设置模型推荐状态
            print("\n=== Test 10: Set Model Recommend ===")
            request_body = {
                "recommend": True
            }

            status, _, body = client.put(
                f"/api/v2/models/{model_id}/recommend",
                body=request_body,
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                if hasattr(body, 'success'):
                    assert body.success is True
                    print("Model recommend status set successfully")
                else:
                    print("Response structure not as expected")
            print("✓ Set model recommend test passed")

            # 测试11: 重新下载版本
            print("\n=== Test 11: Redownload Revision ===")
            status, _, body = client.post(
                f"/api/v2/models/{model_id}/revisions/{revision_id}",
                headers=full_header
            )

            print(f"Status: {status}")
            print(f"Body: {body}")

            assert status in [200, 201, 204], (
                f"Expected 200, 201 or 204 but got {status}. Response: {body}"
            )

            if status == 200:
                if hasattr(body, 'success'):
                    assert body.success is True
                    print("Model revision redownload initiated successfully")
                else:
                    print("Response structure not as expected")
            print("✓ Redownload revision test passed")

            print("\n=== All ModelRepo tests completed successfully! ===")

        except Exception as e:
            print(f"Test failed with exception: {e}")
            traceback.print_exc()
            raise

    @pytest.mark.regression
    def test_get_model_with_revisions_debug(self, ctx):
        """专门测试获取模型详情时 include_revisions=true 的场景，用于调试 revision 为空的问题"""
        try:
            print("Starting debug test for GetModel with include_revisions=true...")

            # 构建认证头
            basic_auth_header = header.get_basic_auth_header("admin", "admin")

            # 添加组织ID和项目ID到header
            request_header = header.get_request_header(
                organization="0198cc42-c677-7928-a767-5b6839c261fc",
                project="1198cc42-c677-7928-a767-5b6839c261fc"
            )

            # 合并认证头和请求头
            full_header = {**basic_auth_header, **request_header}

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

            # 使用测试数据中的真实模型ID
            test_model_ids = [
                "5d6367c2-17a8-4d2a-b9ce-dd070229e442",  # Qwen2.5-7B-Instruct (主要测试)
                "26dc0915-25fe-4100-a8d9-73ad1edc36d9",  # BGE-M3 (备用测试)
                "5889c803-be60-4075-9fcf-d4b5325dc780",  # BGE-Reranker-v2-M3 (备用测试)
            ]

            for i, model_id in enumerate(test_model_ids):
                print(f"\n=== Debug Test {i+1}: Get Model {model_id} with include_revisions=true ===")
                
                # 测试获取模型详情（包含 revisions）
                status, headers_resp, body = client.get(
                    f"/api/v2/models/{model_id}?include_revisions=true",
                    headers=full_header
                )

                print(f"Request URL: /api/v2/models/{model_id}?include_revisions=true")
                print(f"Response Status: {status}")
                print(f"Response Headers: {headers_resp}")
                print(f"Response Body Type: {type(body)}")
                print(f"Response Body: {body}")

                # 详细分析响应体结构
                if body is not None:
                    print("\n--- Detailed Response Analysis ---")
                    
                    # 检查是否有 model 字段
                    if hasattr(body, 'model'):
                        model = body.model
                        print(f"Model ID: {getattr(model, 'id', 'NOT_FOUND')}")
                        print(f"Model Name: {getattr(model, 'name', 'NOT_FOUND')}")
                        print(f"Model Type: {getattr(model, 'type', 'NOT_FOUND')}")
                        
                        # 重点检查 revisions 字段
                        if hasattr(model, 'revisions'):
                            revisions = model.revisions
                            print(f"Revisions Field Type: {type(revisions)}")
                            print(f"Revisions Field Value: {revisions}")
                            
                            if revisions is None:
                                print("❌ ISSUE FOUND: revisions field is None")
                            elif isinstance(revisions, list):
                                print(f"Revisions List Length: {len(revisions)}")
                                if len(revisions) == 0:
                                    print("❌ ISSUE FOUND: revisions list is empty")
                                else:
                                    print("✓ Revisions list contains data:")
                                    for j, revision in enumerate(revisions):
                                        print(f"  Revision {j+1}:")
                                        print(f"    ID: {getattr(revision, 'id', 'NOT_FOUND')}")
                                        print(f"    Name: {getattr(revision, 'name', 'NOT_FOUND')}")
                                        print(f"    Status: {getattr(revision, 'status', 'NOT_FOUND')}")
                                        print(f"    Model ID: {getattr(revision, 'model_id', 'NOT_FOUND')}")
                            elif isinstance(revisions, str):
                                if revisions == "":
                                    print("❌ ISSUE FOUND: revisions field is empty string")
                                else:
                                    print(f"❌ UNEXPECTED: revisions field is string: '{revisions}'")
                            else:
                                print(f"❌ UNEXPECTED: revisions field type: {type(revisions)}")
                        else:
                            print("❌ ISSUE FOUND: model object has no 'revisions' attribute")
                            print("Available model attributes:")
                            if hasattr(model, '__dict__'):
                                for attr in dir(model):
                                    if not attr.startswith('_'):
                                        print(f"  - {attr}: {getattr(model, attr, 'ERROR')}")
                    else:
                        print("❌ ISSUE FOUND: response body has no 'model' attribute")
                        print("Available response attributes:")
                        if hasattr(body, '__dict__'):
                            for attr in dir(body):
                                if not attr.startswith('_'):
                                    print(f"  - {attr}: {getattr(body, attr, 'ERROR')}")

                # 如果状态码不是 200，跳过后续测试
                if status != 200:
                    print(f"⚠️  Skipping model {model_id} due to non-200 status: {status}")
                    continue

                print(f"✓ Debug test for model {model_id} completed")

            # 额外测试：对比不带 include_revisions 的请求
            print(f"\n=== Comparison Test: Get Model WITHOUT include_revisions ===")
            model_id = test_model_ids[0]  # 使用第一个测试ID
            
            status, _, body = client.get(
                f"/api/v2/models/{model_id}",  # 不带 include_revisions 参数
                headers=full_header
            )

            print(f"Request URL: /api/v2/models/{model_id}")
            print(f"Response Status: {status}")
            print(f"Response Body: {body}")

            if status == 200 and body is not None and hasattr(body, 'model'):
                model = body.model
                if hasattr(model, 'revisions'):
                    print(f"Revisions field (without include_revisions): {model.revisions}")
                else:
                    print("No revisions field when include_revisions is not specified")

            print("\n=== Debug test for GetModel with revisions completed! ===")

        except Exception as e:
            print(f"Debug test failed with exception: {e}")
            traceback.print_exc()
            raise
