""" pytest configuration functions """

import os
import pytest
import uuid
import logging

from test.framework import context
from test.localfvt.utils import header
from test.localfvt.utils.dict_utils import deep_merge_dict

# 配置日志
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

# Default SERVICE_TOKEN value (matches build/package/platform/platform_center_grpc.yaml)
_DEFAULT_SERVICE_TOKEN = "Bearer 019b448a-2e02-7c11-8895-50d1885b5267#NTw1k+ZoY1RP8vMiJ/6yJBCLzYarkTNr9K2Dwnpj4nw="


def _load_service_token_from_yaml():
    """Load SERVICE_TOKEN from platform_center_grpc.yaml, fallback to default."""
    try:
        import yaml
        yaml_path = os.path.join(
            os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))),
            "build", "package", "platform", "platform_center_grpc.yaml",
        )

        if os.path.exists(yaml_path):
            with open(yaml_path, 'r') as f:
                yaml_content = yaml.safe_load(f)
            return yaml_content.get('meta', {}).get('env', {}).get('SERVICE_TOKEN', _DEFAULT_SERVICE_TOKEN)
    except Exception:
        pass
    return _DEFAULT_SERVICE_TOKEN


@pytest.fixture(scope="session")
def internal_service_token():
    """提供内部 SERVICE_TOKEN，优先从 YAML 配置文件读取，不存在则使用默认值。"""
    return _load_service_token_from_yaml()


@pytest.fixture(scope="session")
def rtm_test_runtime_template():
    """提供运行时模板，用于快速创建测试运行时"""
    def create_runtime_template(name, runtime_type="dl-training", **kwargs):
        template = {
            "name": name,
            "display_name": f"Test-{name}",
            "description": f"用于测试的运行时: {name}",
            "runtime_type": runtime_type,
            "author": "TestUser",
            "builtin": False,
            "tags": {"frameworks": ["pytorch"], "machine_type": ["x86_64"]},
            "labels": {"test_type": "template"},
            "annotations": {},
            "envs": {},
            "image": f"test-image-{name}:latest",
            "launcher": "/opt/launcher.sh",
            "conda_home": "/opt/conda",
            "conda_envname": f"testenv-{name}",
            "resources": {
                "cpu": 1,
                "memory": 4096,
                "gpu": 0
            }
        }

        # 更新模板中的字段
        template.update(kwargs)
        return template

    return create_runtime_template

