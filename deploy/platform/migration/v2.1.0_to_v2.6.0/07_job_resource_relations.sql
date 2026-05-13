-- ========================================
-- Migration: job_resource_relations.model_type column width (v2.6)
-- Widens model_type from VARCHAR(15) to VARCHAR(50) so longer model type
-- strings can be stored without truncation. Schema baseline: deploy/platform/schema/job_resource_relations.sql
-- 将 model_type 列从 15 扩到 50 字符，避免较长模型类型标识写入失败。
-- Date: 2026
-- ========================================

ALTER TABLE job_resource_relations ALTER COLUMN model_type TYPE VARCHAR(50);
