""" pytest configuration functions """

import pathlib
import shutil
import pytest
import time
import logging

from test.framework import context
from test.localfvt.utils import header

# 配置日志
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)


@pytest.fixture(scope="session")
def rtm_test_data():
    """为RTM测试提供共享的测试数据"""
    return {
        "test_runtimes": [
            {
                "name": "shared-test-runtime-1",
                "display_name": "Shared-Test-Runtime 1",
                "description": "会话级共享的测试运行时1",
                "runtime_type": "dl-training",
                "author": "TestUser",
                "builtin": False,
                "tags": {"frameworks": ["pytorch"], "machine_type": ["x86_64"]},
                "labels": {"test_type": "shared"},
                "annotations": {},
                "envs": {},
                "image": "shared-test-image-1:latest",
                "launcher": "/opt/launcher.sh",
                "conda_home": "/opt/conda",
                "conda_envname": "sharedenv1",
                "resources": {
                    "cpu": 1,
                    "memory": 4096
                }
            },
            {
                "name": "shared-test-runtime-2",
                "display_name": "Shared-Test-Runtime 2",
                "description": "会话级共享的测试运行时2",
                "runtime_type": "dl-inference",
                "author": "TestUser",
                "builtin": False,
                "tags": {"frameworks": ["tensorflow"], "machine_type": ["arm64"]},
                "labels": {"test_type": "shared"},
                "annotations": {},
                "envs": {},
                "image": "shared-test-image-2:latest",
                "launcher": "/opt/launcher.sh",
                "conda_home": "/opt/conda",
                "conda_envname": "sharedenv2",
                "resources": {
                    "cpu": 1,
                    "memory": 8192,
                    "gpu": 1
                }
            }
        ]
    }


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

