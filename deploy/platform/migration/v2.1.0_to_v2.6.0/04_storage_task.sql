-- 新增存储（目录）异步任务表 storage_task
-- 由 storagemanager 模块使用：调用方通过 grpc 入队创建/删除目录任务，
-- 由 worker pool 异步执行；failover 时会扫描非终态行重入队列继续处理。
-- 对应模型：internal/storagemanager/dbmodel.DirectoryTask
CREATE TABLE IF NOT EXISTS storage_task (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at      TIMESTAMP WITH TIME ZONE,
    -- 目标目录路径，相对于文件系统挂载根
    path            VARCHAR(1024) NOT NULL,
    -- 操作类型：create | delete
    op              VARCHAR(16)   NOT NULL,
    -- 状态机：pending | processing | succeeded | failed | cancelled
    status          VARCHAR(16)   NOT NULL DEFAULT 'pending',
    -- 重试簿记
    retry_count     INTEGER       NOT NULL DEFAULT 0,
    max_retries     INTEGER       NOT NULL DEFAULT 10,
    -- 最近一次失败错误信息（可为空字符串）
    last_error      TEXT          NOT NULL DEFAULT '',
    -- 任务进入终态时写入
    completed_at    TIMESTAMP WITH TIME ZONE,
    -- 请求方元数据，仅用于排查
    requester       VARCHAR(255)  NOT NULL DEFAULT ''
);

-- failover 扫描、inflight 计数等都走 status
CREATE INDEX IF NOT EXISTS idx_storage_task_status ON storage_task (status);
-- 便于按路径排查与去重
CREATE INDEX IF NOT EXISTS idx_storage_task_path ON storage_task (path);
