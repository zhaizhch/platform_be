-- Schema changes:
--   1. dataset table: Add is_for_annotation column
--
-- Data migrations:
--   2. Update category enum values: LLM_FT -> SFT, PRE_TRAINING -> CONTINUE_PRETRAINING
--   3. Update purpose enum values: TRAINING -> ANNOTATED, BATCH_INFER -> INFERENCE
--   4. Update format enum values: PRE_TRAINING -> ALPACA_PT

BEGIN;

-- ========================================
-- Step 1: Add is_for_annotation column to dataset table
-- ========================================
ALTER TABLE dataset 
ADD COLUMN IF NOT EXISTS is_for_annotation BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN dataset.is_for_annotation IS '是否用于标注';

-- ========================================
-- Step 2: Update category enum values
-- ========================================
-- Rename LLM_FT to SFT
UPDATE dataset 
SET category = 'SFT',
    updated_at = CURRENT_TIMESTAMP
WHERE category = 'LLM_FT' 
  AND deleted_at IS NULL;

-- Rename PRE_TRAINING to CONTINUE_PRETRAINING
UPDATE dataset 
SET category = 'CONTINUE_PRETRAINING',
    updated_at = CURRENT_TIMESTAMP
WHERE category = 'PRE_TRAINING' 
  AND deleted_at IS NULL;


-- Rename LLM_FT to SFT
UPDATE preprocess_job 
SET category = 'SFT',
    updated_at = CURRENT_TIMESTAMP
WHERE category = 'LLM_FT' 
  AND deleted_at IS NULL;

-- Rename PRE_TRAINING to CONTINUE_PRETRAINING
UPDATE preprocess_job 
SET category = 'CONTINUE_PRETRAINING',
    updated_at = CURRENT_TIMESTAMP
WHERE category = 'PRE_TRAINING' 
  AND deleted_at IS NULL;

-- ========================================
-- Step 3: Update purpose enum values
-- ========================================
-- Rename TRAINING to ANNOTATED
UPDATE dataset 
SET purpose = 'ANNOTATED',
    updated_at = CURRENT_TIMESTAMP
WHERE purpose = 'TRAINING' 
  AND deleted_at IS NULL;

-- Rename BATCH_INFER to INFERENCE
UPDATE dataset 
SET purpose = 'INFERENCE',
    updated_at = CURRENT_TIMESTAMP
WHERE purpose = 'BATCH_INFER' 
  AND deleted_at IS NULL;


-- Rename TRAINING to ANNOTATED
UPDATE preprocess_job 
SET purpose = 'ANNOTATED',
    updated_at = CURRENT_TIMESTAMP
WHERE purpose = 'TRAINING' 
  AND deleted_at IS NULL;

-- Rename BATCH_INFER to INFERENCE
UPDATE preprocess_job 
SET purpose = 'INFERENCE',
    updated_at = CURRENT_TIMESTAMP
WHERE purpose = 'BATCH_INFER' 
  AND deleted_at IS NULL;

-- ========================================
-- Step 4: Update format enum values
-- ========================================
-- Rename PRE_TRAINING to ALPACA_PT
UPDATE dataset 
SET format = 'ALPACA_PT',
    updated_at = CURRENT_TIMESTAMP
WHERE format = 'PRE_TRAINING' 
  AND deleted_at IS NULL;

UPDATE preprocess_job 
SET format = 'ALPACA_PT',
    updated_at = CURRENT_TIMESTAMP
WHERE format = 'PRE_TRAINING' 
  AND deleted_at IS NULL;

COMMIT;

-- ========================================
-- Dataset Tags Migration: map<string, string> -> repeated string
-- Description: Convert tags from JSONB object to JSONB string array
-- Format: {"key1": "value1", "key2": "value2"} -> ["value1", "value2"]
-- ========================================

BEGIN;

-- ========================================
-- Step 1: Migrate existing tags data
-- ========================================
-- Convert JSONB object to string array format
-- Example: {"env": "prod", "domain": "nlp"} -> ["prod", "nlp"]

UPDATE dataset 
SET tags = (
  SELECT COALESCE(
    -- If tags is a valid object, convert it to array
    CASE 
      WHEN jsonb_typeof(tags) = 'object' AND tags != '{}'::jsonb THEN
        (SELECT jsonb_agg(value ORDER BY key)
         FROM jsonb_each_text(tags))
      ELSE tags
    END,
    -- Default to empty array if null or invalid
    '[]'::jsonb
  )
),
updated_at = CURRENT_TIMESTAMP
WHERE tags IS NOT NULL 
  AND deleted_at IS NULL;

-- Set NULL tags to empty array
UPDATE dataset 
SET tags = '[]'::jsonb,
    updated_at = CURRENT_TIMESTAMP
WHERE tags IS NULL 
  AND deleted_at IS NULL;

-- ========================================
-- Step 2: Add GIN index for tags array queries
-- ========================================
-- Create GIN index for efficient array containment queries
CREATE INDEX IF NOT EXISTS idx_dataset_tags_gin ON dataset USING GIN (tags);

COMMENT ON INDEX idx_dataset_tags_gin IS 'GIN index for dataset tags array containment queries';

-- ========================================
-- Step 3: Update comment for tags column
-- ========================================
COMMENT ON COLUMN dataset.tags IS '数据集标签列表，JSONB数组格式存储';

COMMIT;
