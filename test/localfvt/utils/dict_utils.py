"""
字典操作相关的工具函数
"""
from types import SimpleNamespace
import json


def deep_merge_dict(base_dict, update_dict):
    """
    深度合并字典，而不是简单替换

    参数:
        base_dict: 基础字典
        update_dict: 要合并的字典

    返回:
        dict: 深度合并后的字典

    说明:
        对于嵌套字典, 会递归合并, 保留base_dict中的原有字段.
        只更新update_dict中存在的字段, 避免重要字段丢失
    """
    if not isinstance(base_dict, dict) or not isinstance(update_dict, dict):
        raise TypeError("both parameters must be dictionaries")

    result = base_dict.copy()
    for key, value in update_dict.items():
        if key in result and isinstance(result[key], dict) and isinstance(value, dict):
            result[key] = deep_merge_dict(result[key], value)
        else:
            result[key] = value
    return result


def get_queue_info(queue_name, precreated_orgs_and_projects):
    """根据队列名称从预创建的组织和项目结构中获取组织ID、项目ID和队列ID
    返回 (org_id, project_id, queue_id) 的tuple
    """
    for _, org_data in precreated_orgs_and_projects.items():
        for _, project_data in org_data["projects"].items():
            for queue_key, queue_data in project_data["queues"].items():
                if queue_key == queue_name:
                    return (org_data["id"], project_data["id"], queue_data["id"])

    raise ValueError(f"Queue '{queue_name}' not found in precreated orgs and projects")


def serialize_simplenamespace(obj):
    """Convert SimpleNamespace objects to JSON-serializable dictionaries

    参数:
        obj: 要序列化的对象，可能是SimpleNamespace、dict、list或其他类型

    返回:
        可JSON序列化的对象

    说明:
        递归地将SimpleNamespace对象转换为字典，处理嵌套的字典和列表
    """
    if isinstance(obj, SimpleNamespace):
        return {key: serialize_simplenamespace(value) for key, value in obj.__dict__.items()}
    elif isinstance(obj, dict):
        return {key: serialize_simplenamespace(value) for key, value in obj.items()}
    elif isinstance(obj, list):
        return [serialize_simplenamespace(item) for item in obj]
    else:
        return obj


def pretty_print_json(obj, indent=2, ensure_ascii=False):
    """Pretty print object as JSON

    参数:
        obj: 要打印的对象
        indent: JSON缩进空格数
        ensure_ascii: 是否确保ASCII编码

    返回:
        格式化的JSON字符串
    """
    return json.dumps(serialize_simplenamespace(obj), indent=indent, ensure_ascii=ensure_ascii)