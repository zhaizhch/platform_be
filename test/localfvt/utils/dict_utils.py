"""
字典操作相关的工具函数
"""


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