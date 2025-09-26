""" pytest configuration functions """

import pytest
import uuid
import logging

from test.framework import context
from test.localfvt.utils import header
from test.localfvt.utils.dict_utils import deep_merge_dict

# 配置日志
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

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

