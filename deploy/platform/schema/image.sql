-- 创建镜像表
CREATE TABLE IF NOT EXISTS images (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),  -- 平台内唯一标识（与API中的id一致）
    name VARCHAR(255) NOT NULL,  -- 镜像名称（小写字母/数字/分隔符.-_，长度<=255）
    tag VARCHAR(128) NOT NULL,  -- 镜像标签（大小写字母/数字/分隔符.-_:，长度<=128）
    description TEXT,  -- 功能描述
    type SMALLINT NOT NULL,  -- 镜像类型：1=stock(平台内置) 2=custom(自定义)
    size BIGINT,  -- 镜像大小（单位：B）
    used_for BIT(16) NOT NULL,  -- 用途：第1位=common 第2位=inference 第3位=training 第4位=data_preprocess 第5位=development
    source_type SMALLINT NOT NULL,  -- 来源类型：1=import 2=build 3=save 4=copy
    status SMALLINT NOT NULL,  -- 状态：1=active 2=importing 3=building 4=saving 5=copying 6=deleting 7=deleted 8=failed 9=deprecated 10=obsolete
    creator_id BIGINT NOT NULL,  -- 创建者ID（关联用户表）
    owner_id VARCHAR(36) NOT NULL,  -- 所有者ID，可以是用户ID、项目ID和组织ID，用户ID为BIGINT的字符串表示，其他为UUID
    owner_type SMALLINT NOT NULL,  -- 所有者类型：1=user 2=project 3=organization 4=platform
    project_id UUID,  -- 所属项目ID（关联项目表）
    organization_id UUID,  -- 所属组织ID（关联组织表）
    cluster_id UUID,  -- 集群ID
    source_from VARCHAR(512),  -- 来源路径（导入源/工作区UUID/base镜像等）
    fqin VARCHAR(512) UNIQUE,  -- 镜像内部FQIN（全限定镜像名）
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,  -- 创建时间
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,  -- 更新时间
    deleted_at TIMESTAMPTZ  -- 删除时间（软删除标记）
);

-- 创建镜像标签表
CREATE TABLE IF NOT EXISTS image_labels (
    id SERIAL PRIMARY KEY,  -- 自增主键ID（自动创建主键索引）
    image_id UUID NOT NULL REFERENCES images(id) ON DELETE CASCADE, -- 镜像ID，关联images表的主键
    key VARCHAR(128) NOT NULL,  -- 标签键（如"system.framework.PyTorch"）
    value VARCHAR(128) NOT NULL,  -- 标签值（如"2.5.1"）
    CONSTRAINT unique_image_key UNIQUE (image_id, key)  -- 创建唯一约束：确保同一个镜像的标签键不重复
);

-- 创建镜像操作表
CREATE TABLE IF NOT EXISTS image_operations (
    id UUID PRIMARY KEY,  -- 操作ID (主键)
    target_id UUID NOT NULL,  -- 目标ID (镜像/项目/组织/平台ID)
    target_type SMALLINT NOT NULL,  -- 目标类型：1=镜像 2=项目 3=组织 4=平台
    operation_type SMALLINT NOT NULL,  -- 操作类型：1=导入 2=构建 3=保存 4=复制 5=删除 6=清理
    status SMALLINT NOT NULL,  -- 操作状态：0=初始化 1=等待中 2=运行中 3=成功 4=失败
    message TEXT,  -- 错误消息 (可为空)
    progress SMALLINT,  -- 进度百分比 (预留字段) 0-100
    creator_id BIGINT NOT NULL,  -- 操作发起用户ID
    created_at TIMESTAMPTZ NOT NULL,  -- 操作开始时间 (带时区)
    started_at TIMESTAMPTZ,  -- 操作启动时间 (带时区，可为空)
    updated_at TIMESTAMPTZ,  -- 操作更新时间 (带时区，可为空)
    deleted_at TIMESTAMPTZ,  -- 操作删除时间 (带时区，可为空)
    completed_at TIMESTAMPTZ  -- 操作完成时间 (带时区，可为空)
);

-- 创建images表索引
CREATE INDEX IF NOT EXISTS idx_image_type ON images (type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_image_used_for ON images (used_for) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_image_status ON images (status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_image_owner ON images (owner_type, owner_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_image_project ON images (project_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_image_org ON images (organization_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_image_source_type ON images (source_type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_image_name_tag ON images (name, tag) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_image_fqin ON images (fqin) WHERE deleted_at IS NULL;

-- 创建image_labels表索引
CREATE INDEX IF NOT EXISTS idx_image_labels_key ON image_labels (key);
CREATE INDEX IF NOT EXISTS idx_image_labels_image_id ON image_labels (image_id);

-- 创建image_operations表索引
CREATE INDEX IF NOT EXISTS idx_target_type ON image_operations (target_type);
CREATE INDEX IF NOT EXISTS idx_target_id ON image_operations (target_id);
CREATE INDEX IF NOT EXISTS idx_operation_type ON image_operations (operation_type);
CREATE INDEX IF NOT EXISTS idx_status ON image_operations (status);
CREATE INDEX IF NOT EXISTS idx_creator_id ON image_operations (creator_id);
