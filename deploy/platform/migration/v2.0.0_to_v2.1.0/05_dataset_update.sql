-- 修改 dataset_version 表 total_size_bytes 字段默认值为 NULL
ALTER TABLE dataset_version ALTER COLUMN total_size_bytes SET DEFAULT NULL;

-- 将现有记录中 total_size_bytes = 0 的值更新为 NULL
-- 排除以下状态（这些状态保留 0 值）：
--   QUOTA_PENDING - 配额处理中
--   AVAILABLE - 可用
--   COMPLETE_FAILED - 不可用
--   CALCULATED - 统计完成
--   PREPROCESS_COMPLETE - 预处理完成
UPDATE dataset_version
SET total_size_bytes = NULL
WHERE total_size_bytes = 0
  AND status NOT IN ('QUOTA_PENDING', 'AVAILABLE', 'COMPLETE_FAILED', 'CALCULATED', 'PREPROCESS_COMPLETE');

-- 对于预处理版本（import_method='PREPROCESS'），如果关联的预处理任务状态 >= Scheduling (2)，
-- 则在 extra_info 中添加 quota_allocated=true 标记
-- 注意：查询包括已删除的预处理任务（deleted_at 不为 NULL 的记录）
UPDATE dataset_version
SET extra_info = COALESCE(extra_info, '{}'::jsonb) || '{"quota_allocated": true}'::jsonb
WHERE import_method = 'PREPROCESS'
  AND id IN (
    SELECT DISTINCT target_version_id
    FROM preprocess_job
    WHERE status >= 2  -- Scheduling (2) 及以上状态，包括已删除的记录
  );

