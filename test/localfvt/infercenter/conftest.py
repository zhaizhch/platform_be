""" pytest configuration functions """

import pytest
import uuid
import logging

from test.localfvt.utils import deep_merge_dict

# 配置日志
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

@pytest.fixture(scope="session")
def serving_test_task_template():
    """提供在线推理任务模板, 用于快速创建测试推理任务"""
    def create_serving_task_template(name, **kwargs):
        # 为每个任务生成唯一的标识符
        unique_suffix = str(uuid.uuid4())[:8]

        # 默认配置
        defaults = {
            "name": f"{name}-{unique_suffix}",
            "description": f"用于测试的推理任务: {name}",
            "desired_replicas": 1,
            "deploy_mode": 2,
            "model_id": "5d6367c2-17a8-4d2a-b9ce-dd070229e442", # Qwen2.5-7B-Instruct
            "model_rev": "8b9e3ce1-68ac-4a85-80f7-1df6285d2cc2", # v1.0.0
            "demand": {
                "queue_id": str(uuid.uuid4()),
                "priority": "medium",
                "resource": {
                    "nodes": 1,
                    "resource_per_node": {
                        "machine_model": "V100-1",
                        "cpu_cores": 4,
                        "host_mem_mib": 2048,
                        "accelerator_count": 1
                    }
                }
            },
            "serving_config": {}
        }

        # 处理特殊参数映射
        if "queue_id" in kwargs:
            defaults["demand"]["queue_id"] = kwargs.pop("queue_id")
        if "priority" in kwargs:
            defaults["demand"]["priority"] = kwargs.pop("priority")
        if "nodes" in kwargs:
            defaults["demand"]["resource"]["nodes"] = kwargs.pop("nodes")
        if "gpus" in kwargs:
            defaults["demand"]["resource"]["resource_per_node"]["accelerator_count"] = kwargs.pop("gpus")

        # 使用深度合并更新模板中的字段
        template = deep_merge_dict(defaults, kwargs)
        return template

    return create_serving_task_template

@pytest.fixture(scope="session")
def serving_test_task_template_xpyd():
    """提供池模式PD分离在线推理任务模板"""
    def create_serving_task_template(name, **kwargs):
        unique_suffix = str(uuid.uuid4())[:8]

        # 默认配置
        defaults = {
            "name": f"{name}-{unique_suffix}",
            "description": f"用于测试的推理任务: {name}",
            "desired_replicas": 1,  # 推理实例个数
            "deploy_mode": 4,
            "model_id": "5d6367c2-17a8-4d2a-b9ce-dd070229e442", # Qwen2.5-7B-Instruct
            "model_rev": "8b9e3ce1-68ac-4a85-80f7-1df6285d2cc2", # v1.0.0
            "demand": {
                "queue_id": str(uuid.uuid4()),
                "priority": "medium",
                "roleset": {
                    "p_replicas": 2,  # 每个实例Prefill角色的副本数
                    "prefill": {
                        "nodes": 1,  # 每个P角色副本需要的节点（即POD）数量
                        "resource_per_node": {
                            "machine_model": "V100-1",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048,
                            "accelerator_count": 1
                        }
                    },
                    "d_replicas": 1,
                    "decoder": {
                        "nodes": 1,
                        "resource_per_node": {
                            "machine_model": "V100-1",
                            "cpu_cores": 4,
                            "host_mem_mib": 2048,
                            "accelerator_count": 1
                        }
                    }
                }
            },
            "serving_config": {}
        }

        # 处理特殊参数映射
        if "queue_id" in kwargs:
            defaults["demand"]["queue_id"] = kwargs.pop("queue_id")
        if "priority" in kwargs:
            defaults["demand"]["priority"] = kwargs.pop("priority")
        if "nodes" in kwargs:
            # 同时更新prefill和decoder的nodes
            defaults["demand"]["roleset"]["prefill"]["nodes"] = kwargs.pop("nodes")
            defaults["demand"]["roleset"]["decoder"]["nodes"] = kwargs.pop("nodes")
        if "gpus" in kwargs:
            # 同时更新prefill和decoder的accelerator_count
            defaults["demand"]["roleset"]["prefill"]["resource_per_node"]["accelerator_count"] = kwargs.pop("gpus")
            defaults["demand"]["roleset"]["decoder"]["resource_per_node"]["accelerator_count"] = kwargs.pop("gpus")
        if "p_replicas" in kwargs:
            defaults["demand"]["roleset"]["p_replicas"] = kwargs.pop("p_replicas")
        if "d_replicas" in kwargs:
            defaults["demand"]["roleset"]["d_replicas"] = kwargs.pop("d_replicas")

        # 使用深度合并更新模板中的字段
        template = deep_merge_dict(defaults, kwargs)
        return template

    return create_serving_task_template

