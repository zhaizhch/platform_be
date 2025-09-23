"""
通用长期运行测试用例
用于启动所有服务并进行长期运行测试，支持手动测试和自动化健康检查
"""

import pytest
import time
import json
from typing import Dict, Any, Optional
from test.localfvt.utils import header


class TestLongRunningServices:
    """通用长期运行服务测试类"""

    @pytest.mark.manual
    @pytest.mark.timeout(0)  # 禁用timeout，允许长期运行
    def test_all_services_long_running(self, ctx, platform_auth_headers):
        """启动所有服务并进行长期运行测试，支持手动测试"""
        try:
            print("=== 启动所有服务进行长期运行测试 ===")
            
            # 使用 ctx.start_all() 启动所有服务
            print("正在启动所有服务...")
            ctx.start_all(checkHealth=True)
            print("✓ 所有服务启动成功并已通过健康检查")
            
            # 获取 PlatformCenter 的 HTTP 客户端用于测试
            platform_server = ctx.grpc_server("PlatformCenter")
            client = platform_server.client(endpoint="restful")
            print(f"✓ HTTP 客户端已就绪: {client}")
            
            # 显示服务状态信息
            self._display_services_info(ctx, client, platform_auth_headers)
            
            # 执行初始健康检查
            self._perform_health_checks(client, platform_auth_headers)
            
            # 显示可用的测试端点
            self._display_test_endpoints(platform_auth_headers)
            
            # 长期运行模式
            self._run_long_running_mode(client, platform_auth_headers)
                
        except KeyboardInterrupt:
            print("\n=== 测试被用户中断 ===")
            print("长期运行测试完成")
        except Exception as e:
            print(f"长期运行测试失败: {e}")
            import traceback
            traceback.print_exc()
            raise

    def _display_services_info(self, ctx, client, platform_auth_headers):
        """显示服务状态信息"""
        print("\n=== 服务状态信息 ===")
        
        # 显示所有实例信息
        print("已启动的服务实例:")
        for name, inst in ctx._instances.items():
            print(f"  - {name}: {inst.__class__.__name__}")
            if hasattr(inst, 'expose'):
                try:
                    exposes = inst.all_exposes()
                    for exp_name, exp in exposes.items():
                        if hasattr(exp, 'port'):
                            print(f"    └─ {exp_name}: port {exp.port}")
                except Exception as e:
                    print(f"    └─ 无法获取暴露端点: {e}")
        
        print(f"\nHTTP 客户端基础信息:")
        print(f"  - 客户端类型: {type(client).__name__}")
        
    def _perform_health_checks(self, client, platform_auth_headers):
        """执行健康检查"""
        print("\n=== 执行健康检查 ===")
        
        health_checks = [
            {
                "name": "模型列表API",
                "endpoint": "/api/v2/models?page=1&page_size=1",
                "method": "GET"
            },
            {
                "name": "项目列表API", 
                "endpoint": "/api/v2/projects?page=1&page_size=1",
                "method": "GET"
            },
            {
                "name": "组织列表API",
                "endpoint": "/api/v2/org-units/organizations?page=1&page_size=1", 
                "method": "GET"
            }
        ]
        
        for check in health_checks:
            try:
                if check["method"] == "GET":
                    status, headers, body = client.get(
                        check["endpoint"],
                        headers=platform_auth_headers["admin"]
                    )
                else:
                    status, headers, body = client.post(
                        check["endpoint"],
                        headers=platform_auth_headers["admin"]
                    )
                
                if status in [200, 201, 204]:
                    print(f"✓ {check['name']}: 健康 (状态码: {status})")
                else:
                    print(f"⚠ {check['name']}: 异常 (状态码: {status})")
                    
            except Exception as e:
                print(f"✗ {check['name']}: 失败 ({e})")

    def _display_test_endpoints(self, platform_auth_headers):
        """显示可用的测试端点"""
        print("\n=== 可用的测试端点 ===")
        print("基础URL: http://localhost:8080 (具体端口请查看服务日志)")
        print("\n主要API端点:")
        
        endpoints = {
            "模型管理": [
                "GET    /api/v2/models                    - 获取模型列表",
                "POST   /api/v2/models                    - 创建模型", 
                "GET    /api/v2/models/{id}               - 获取模型详情",
                "PUT    /api/v2/models/{id}               - 更新模型",
                "DELETE /api/v2/models/{id}               - 删除模型",
                "GET    /api/v2/models/statistic          - 获取模型统计",
                "GET    /api/v2/models/{id}/revisions     - 获取模型版本列表",
                "POST   /api/v2/models/{id}/revisions     - 创建模型版本",
                "POST   /api/v2/models:batchDelete        - 批量删除模型"
            ],
            "项目管理": [
                "GET    /api/v2/projects                  - 获取项目列表",
                "POST   /api/v2/projects                  - 创建项目",
                "GET    /api/v2/projects/{id}             - 获取项目详情",
                "PUT    /api/v2/projects/{id}             - 更新项目"
            ],
            "组织管理": [
                "GET    /api/v2/org-units/organizations   - 获取组织列表",
                "POST   /api/v2/org-units/organizations   - 创建组织",
                "GET    /api/v2/org-units/organizations/{id} - 获取组织详情"
            ],
            "任务管理": [
                "GET    /api/v2/jobs                      - 获取任务列表",
                "POST   /api/v2/jobs                      - 创建任务",
                "GET    /api/v2/jobs/{id}                 - 获取任务详情"
            ],
            "推理服务": [
                "GET    /api/v2/inferenceservices         - 获取推理服务列表",
                "POST   /api/v2/onlineinference           - 创建在线推理服务",
                "GET    /api/v2/inferenceservices/{id}    - 获取推理服务详情"
            ],
            "配额管理": [
                "GET    /api/v2/physical_machine_model    - 获取物理机型号",
                "GET    /api/v2/quota                     - 获取配额信息"
            ]
        }
        
        for category, endpoint_list in endpoints.items():
            print(f"\n{category}:")
            for endpoint in endpoint_list:
                print(f"  {endpoint}")
        
        print(f"\n认证头信息:")
        print(f"  Admin: {platform_auth_headers['admin']}")
        print(f"  Guest: {platform_auth_headers['guest']}")
        print(f"  User1: {platform_auth_headers['user1']}")

    def _run_long_running_mode(self, client, platform_auth_headers):
        """运行长期模式"""
        print("\n=== 长期运行模式 ===")
        print("服务将持续运行以便进行手动测试...")
        print("按 Ctrl+C 停止测试")
        print("每5分钟将自动执行健康检查")
        
        duration = 0
        check_interval = 300  # 5分钟
        
        while True:
            time.sleep(check_interval)
            duration += check_interval
            print(f"\n--- 运行时间: {duration} 秒 ({duration//60} 分钟) ---")
            
            # 执行定期健康检查
            try:
                status, _, _ = client.get(
                    "/api/v2/models?page=1&page_size=1",
                    headers=platform_auth_headers["admin"]
                )
                if status in [200, 201, 204]:
                    print("✓ 定期健康检查通过")
                else:
                    print(f"⚠ 定期健康检查异常 (状态码: {status})")
            except Exception as e:
                print(f"✗ 定期健康检查失败: {e}")
