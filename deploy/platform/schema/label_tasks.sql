-- 标注任务表（支持人工标注、OCR预标注、AI交互标注等多种标注模式）
CREATE TABLE IF NOT EXISTS label_tasks (
    -- 主键与标识
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    dataset_id          UUID NOT NULL,
    version_id          UUID NOT NULL,
    serving_task_id     UUID,                 -- 关联的Serving任务ID
    name                VARCHAR(255) NOT NULL,
    description         TEXT,
    label_type          VARCHAR(50) NOT NULL,  -- manual(人工), ocr(OCR预标注), interactive(AI交互标注)

    -- 生命周期状态
    status              INT NOT NULL DEFAULT 0,  -- 0:INIT, 1:PENDING, 2:DEPLOYING, 3:IMPORTING, 4:AVAILABLE, 5:UNAVAILABLE, 6:STOPPING, 7:STOPPED, 8:FAILED
    last_heartbeat      TIMESTAMPTZ,           -- Agent最后心跳时间
    
    -- 标注服务配置（JSONB）
    -- 结构示例：
    -- {
    --   "ls_internal_id": 12345,                    -- LabelStudio 项目ID
    --   "endpoint_url": "https://labelstudio.example.com",  -- LabelStudio 服务地址
    --   "ls_password": "base64_encoded_password",    -- LabelStudio 密码（加密存储）
    --   "ls_api_key": "base64_encoded_key",        -- LabelStudio API Key（加密存储）
    --   "offline_inference": {"url": "http://...", "api_key": "..."},  -- 离线推理配置
    --   "online_inference": {"url": "http://...", "api_key": "..."}     -- 在线推理配置
    -- }
    label_config   JSONB,

    -- 标注任务统计
    total_tasks         INT DEFAULT 0,        -- 总任务数
    annotated_count     INT DEFAULT 0,        -- 已标注数量

    -- 处理进度（PDF转换、OCR推理、导入LabelStudio等）
    -- 结构示例：
    -- {
    --   "current_step": "ocr_inference",  -- 当前正在执行的步骤
    --   "steps": {
    --     "pdf_convert": {
    --       "status": "completed",  -- pending, running, completed, failed
    --       "progress": 100,        -- 百分比 0-100
    --       "started_at": "...",
    --       "completed_at": "...",
    --       "batch_info": {          -- 该步骤的批次信息
    --         "current_batch": 5,
    --         "total_batch": 5,
    --         "batch_size": 100,
    --         "total": 500
    --       }
    --     },
    --     "ocr_inference": {
    --       "status": "running",
    --       "progress": 30,
    --       "started_at": "...",
    --       "batch_info": {
    --         "current_batch": 3,
    --         "total_batch": 10,
    --         "batch_size": 50,
    --         "total": 500
    --       }
    --     },
    --     "import_to_ls": {
    --       "status": "pending"
    --     }
    --   },
    --   "started_at": "timestamp",     -- 整个流程开始时间
    --   "completed_at": "timestamp"    -- 整个流程结束时间
    -- }
    process_context     JSONB,

    -- 错误信息（方便debug）
    error_message       TEXT,
    error_step          VARCHAR(50),           -- 失败的步骤标识

    -- 资源与权限
    user_id             BIGINT NOT NULL,       -- 创建者用户ID
    project_id          UUID NOT NULL,         -- 所属项目
    organization_id     UUID NOT NULL,         -- 所属组织
    queue_id            UUID NOT NULL,         -- 计算队列
    computing_quota_item JSONB,                -- 计算配额配置
    temp_storage_size_gb INT DEFAULT 1,        -- 临时存储大小（EmptyDir限制），单位GB

    -- 乐观锁
    revision            INT DEFAULT 1,         -- 版本号，用于乐观锁控制并发更新

    -- 时间戳
    start_time TIMESTAMPTZ,                    -- 启动时间
    end_time TIMESTAMPTZ,                      -- 结束时间
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at          TIMESTAMPTZ             -- 软删除标记
);

-- ==================== 索引设计（优化查询性能） ====================

-- 单字段索引
CREATE INDEX IF NOT EXISTS idx_label_tasks_dataset_id ON label_tasks(dataset_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_version_id ON label_tasks(version_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_serving_task_id ON label_tasks(serving_task_id) WHERE deleted_at IS NULL AND serving_task_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_status ON label_tasks(status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_label_type ON label_tasks(label_type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_project_id ON label_tasks(project_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_organization_id ON label_tasks(organization_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_user_id ON label_tasks(user_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_queue_id ON label_tasks(queue_id) WHERE deleted_at IS NULL;

-- 组合索引（优化常见查询场景）
CREATE INDEX IF NOT EXISTS idx_label_tasks_project_user ON label_tasks(project_id, user_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_org_project_user ON label_tasks(organization_id, project_id, user_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_org_project_status ON label_tasks(organization_id, project_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_label_tasks_project_dataset ON label_tasks(project_id, dataset_id) WHERE deleted_at IS NULL;

-- 唯一约束：确保同一项目下的标注任务名称唯一
CREATE UNIQUE INDEX IF NOT EXISTS idx_label_task_project_dataset_version_name_unique
    ON label_task (project_id, name)
    WHERE deleted_at IS NULL;

