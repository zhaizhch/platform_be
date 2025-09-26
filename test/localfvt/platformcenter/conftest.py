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
def serving_test_task_template():
    """提供在线推理任务模板, 用于快速创建测试推理任务"""
    def create_serving_task_template(name, deploy_mode=2, nodes=1, gpus=1, **kwargs):
        # 为每个任务生成唯一的标识符
        unique_suffix = str(uuid.uuid4())[:8]
        template = {
            "name": f"{name}-{unique_suffix}",
            "description": f"用于测试的推理任务: {name}",
            "desired_replicas": 1,
            "deploy_mode": deploy_mode,
            "model_id": str(uuid.uuid4()),
            "model_rev": str(uuid.uuid4()),
            "demand": {
                "queue_id": str(uuid.uuid4()),
                "priority": "medium",
                "resource": {
                    "nodes": nodes,
                    "resource_per_node": {
                        "machine_model": "H100-80G-8X-XXX",
                        "cpu_cores": 4,
                        "host_mem_mib": 2048,
                        "accelerator_count": gpus
                    }
                }
            },
            "serving_config": {}
        }

        # 使用深度合并更新模板中的字段
        template = deep_merge_dict(template, kwargs)
        return template

    return create_serving_task_template

@pytest.fixture(scope="session")
def serving_test_task_template_xpyd():
    """提供PD分离在线推理任务模板, 用于快速创建测试推理任务"""
    def create_serving_task_template(name, deploy_mode=4, nodes=1, gpus=1, **kwargs):
        unique_suffix = str(uuid.uuid4())[:8]
        template = {
            "name": f"{name}-{unique_suffix}",
            "description": f"用于测试的推理任务: {name}",
            "desired_replicas": 1, #推理实例个数
            "deploy_mode": deploy_mode,
            "model_id": str(uuid.uuid4()),
            "model_rev": str(uuid.uuid4()),
            "demand": {
                "queue_id": str(uuid.uuid4()),
                "priority": "medium",
                "roleset": {
                    "p_replicas": 2,  #每个实例Prefill角色的副本数
                    "prefill": {
                        "nodes": nodes, #每个P角色副本需要的节点（即POD）数量
                        "resource_per_node": {
                            "machine_model": "H100-80G-8X-XXX",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048,
                            "accelerator_count": gpus
                        }
                    },
                    "d_replicas": 1,
                    "decoder": {
                        "nodes": nodes,
                        "resource_per_node": {
                            "machine_model": "H100-80G-8X-XXX",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048,
                            "accelerator_count": gpus
                        }
                    }
                }
            },
            "serving_config": {}
        }

        # 使用深度合并更新模板中的字段
        template = deep_merge_dict(template, kwargs)
        return template

    return create_serving_task_template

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

