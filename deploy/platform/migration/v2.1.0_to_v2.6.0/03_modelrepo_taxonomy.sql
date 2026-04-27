-- =============================================================================
-- ModelRepo: taxonomy + usages schema (merged 03/05)
--
-- Execution order:
--   1) Schema upgrades (taxonomy + usages jsonb)
--
-- Idempotency:
--   Safe to run multiple times.
-- =============================================================================

-- =============================================================================
-- 1) Schema changes on models (taxonomy)
-- =============================================================================
ALTER TABLE models
    ADD COLUMN IF NOT EXISTS category VARCHAR(50),
    ADD COLUMN IF NOT EXISTS system_tags JSONB NOT NULL DEFAULT '[]';

-- backfill category for existing rows before adding NOT NULL
UPDATE models
SET category = CASE
    WHEN type IN ('LLM', 'EMBEDDING', 'RERANK', 'NLP_OTHER') THEN 'NLP'
    WHEN type IN ('MLLM') THEN 'MULTIMODAL'
    WHEN type IN ('IMAGE_GENERATION', 'IMAGE_DETECTION', 'IMAGE_CLASSIFICATION', 'VIDEO_GENERATION', 'VIDEO_DETECTION', 'VIDEO_CLASSIFICATION') THEN 'CV'
    WHEN type IN ('TTS', 'TEXT_TO_AUDIO', 'ASR', 'AUDIO_TO_AUDIO', 'AUDIO_CLASSIFICATION', 'VAD') THEN 'AUDIO'
    WHEN type IN ('MACHINE_LEARNING', 'OTHER_OTHER') THEN 'OTHER'
    ELSE 'NLP'
END
WHERE category IS NULL OR category = '';

ALTER TABLE models
    ALTER COLUMN category SET NOT NULL;

-- normalize generic OTHER into category-specific type (single pass)
UPDATE models
SET type = CASE category
    WHEN 'NLP' THEN 'NLP_OTHER'
    WHEN 'OTHER' THEN 'OTHER_OTHER'
    ELSE type
END
WHERE type = 'OTHER'
  AND category IN ('NLP', 'OTHER');

-- refresh type/category check constraints
ALTER TABLE models
    DROP CONSTRAINT IF EXISTS models_type_check,
    DROP CONSTRAINT IF EXISTS ck_models_type,
    DROP CONSTRAINT IF EXISTS ck_models_category;

ALTER TABLE models
    ADD CONSTRAINT ck_models_category
        CHECK (category IN ('NLP', 'MULTIMODAL', 'CV', 'AUDIO', 'OTHER')) NOT VALID;

ALTER TABLE models
    ADD CONSTRAINT ck_models_type
        CHECK (
            type IN (
                'LLM', 'EMBEDDING', 'RERANK', 'MLLM',
                'NLP_OTHER', 'MULTIMODAL_OTHER', 'CV_OTHER', 'AUDIO_OTHER',
                'IMAGE_GENERATION', 'IMAGE_DETECTION', 'IMAGE_CLASSIFICATION',
                'VIDEO_GENERATION', 'VIDEO_DETECTION', 'VIDEO_CLASSIFICATION',
                'TTS', 'TEXT_TO_AUDIO', 'ASR', 'AUDIO_TO_AUDIO',
                'AUDIO_CLASSIFICATION', 'VAD',
                'MACHINE_LEARNING', 'OTHER_OTHER'
            )
        ) NOT VALID;

-- validate constraints separately to reduce lock duration
ALTER TABLE models VALIDATE CONSTRAINT ck_models_category;
ALTER TABLE models VALIDATE CONSTRAINT ck_models_type;

-- =============================================================================
-- 2) Schema changes on model_revisions (taxonomy)
-- =============================================================================
ALTER TABLE model_revisions
    ADD COLUMN IF NOT EXISTS conf JSONB DEFAULT '{}';

-- =============================================================================
-- 3) Schema changes on models (usage -> usages jsonb array)
-- =============================================================================

-- Drop old BTree index on scalar usage (may fail after type change, hence IF EXISTS)
DROP INDEX IF EXISTS idx_models_category_type_usage;

-- Rename column usage -> usages if needed
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = 'models'
          AND column_name = 'usage'
    ) AND NOT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = 'models'
          AND column_name = 'usages'
    ) THEN
        ALTER TABLE public.models RENAME COLUMN usage TO usages;
    END IF;
END
$$;

-- Ensure column is jsonb array; wrap existing scalar values into a single-element array.
-- Empty/blank values become [] (unset).
DO $$
DECLARE
    col_type text;
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = 'models'
          AND column_name = 'usages'
    ) THEN
        SELECT data_type
        INTO col_type
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = 'models'
          AND column_name = 'usages';

        -- Only convert if not already jsonb (avoid re-wrapping and full table rewrite)
        IF col_type IS DISTINCT FROM 'jsonb' THEN
            ALTER TABLE public.models
                ALTER COLUMN usages TYPE jsonb
                USING (
                    CASE
                        WHEN usages IS NULL THEN '[]'::jsonb
                        WHEN trim(both from usages::text) = '' THEN '[]'::jsonb
                        ELSE jsonb_build_array(usages::text)
                    END
                );
        END IF;
    END IF;
END
$$;

-- =============================================================================
-- 4) Indexes (taxonomy + usages)
-- =============================================================================
CREATE INDEX IF NOT EXISTS idx_models_category_type ON models(category, type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_system_tags ON models USING GIN(system_tags) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_models_usages
    ON public.models USING gin (usages)
    WHERE deleted_at IS NULL;
