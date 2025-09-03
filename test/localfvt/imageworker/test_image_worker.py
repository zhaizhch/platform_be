import pytest
import json
from test.localfvt.utils import header
from types import SimpleNamespace
from json import JSONEncoder

class TestImageWorker:
    """Image Worker tests"""

    @pytest.mark.smoke
    def test_image_worker_health_check(self, ctx, platform_auth_headers):
        """Image Worker health check test"""
        # 初始化服务并打印启动信息
        image_worker = ctx.grpc_server("ImageWorker")
        image_worker.start()
        print("✓ ImageWorker started successfully")

        client = image_worker.client(endpoint="grpc", service="ImageWorkerService")
        
        # 测试健康检查接口
        from grpc_health.v1 import health_pb2, health_pb2_grpc
        import grpc
        
        # 创建健康检查客户端
        from test.framework.grpc_server import GRpcEndpoint
        channel = grpc.insecure_channel(f"localhost:{image_worker.expose('grpc', GRpcEndpoint).port}")
        health_stub = health_pb2_grpc.HealthStub(channel)
        
        # 测试特定服务的健康检查
        service_response = health_stub.Check(health_pb2.HealthCheckRequest(service="ImageWorkerService"), timeout=2)
        assert service_response.status == health_pb2.HealthCheckResponse.SERVING, \
            f"Expected SERVING status for ImageWorkerService, but got {service_response.status}"
        
        print("✓ ImageWorkerService specific health check passed")
