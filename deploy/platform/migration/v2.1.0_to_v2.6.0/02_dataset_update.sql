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

