# 排序顺序常量，与 Go 代码中的 types.SortOrderAsc 和 types.SortOrderDesc 保持一致
# 用于通用的 PagingRequest（如 JobManager、ModelRepo、ImageManager 等）
SORT_ORDER_ASC = "ASC"
SORT_ORDER_DESC = "DESC"

# 排序字段常量，与 Go 代码中的 types.APISortKeyCreatedAt 和 types.APISortKeyUpdatedAt 保持一致
# 用于通用的 PagingRequest（如 JobManager、ModelRepo、ImageManager 等）
SORT_FIELD_CREATED_AT = "created_at"
SORT_FIELD_UPDATED_AT = "updated_at"

# 常量定义 - 与 Go 代码中的常量保持一致
SHARE_SCOPE_PLATFORM = "platform"
SHARE_SCOPE_ORGANIZATION = "organization"
SHARE_SCOPE_PROJECT = "project"
SHARE_SCOPE_USER = "user"
SHARE_SCOPE_UNKNOWN = "unknown"

OWNER_TYPE_USER = "user"
OWNER_TYPE_PROJECT = "project"
OWNER_TYPE_ORGANIZATION = "organization"
OWNER_TYPE_PLATFORM = "platform"

ORG_UNIT_TYPE_PLATFORM = "platform"
ORG_UNIT_TYPE_ORGANIZATION = "organization"
ORG_UNIT_TYPE_PROJECT = "project"