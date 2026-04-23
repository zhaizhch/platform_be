-- =============================================================================
-- ModelRepo taxonomy migration (Task 1-3)
-- Rollout order:
--   1) Apply this migration
--   2) Deploy application with new taxonomy/domain support
-- Rollback:
--   - Safe to roll back application first; new columns are backward-compatible.
-- =============================================================================

-- 1) Schema changes on models
ALTER TABLE models
    ADD COLUMN IF NOT EXISTS category VARCHAR(50),
    ADD COLUMN IF NOT EXISTS system_tags JSONB NOT NULL DEFAULT '[]';

-- usage becomes optional
ALTER TABLE models
    ALTER COLUMN usage DROP NOT NULL;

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

-- normalize historical usage value
UPDATE models
SET usage = 'text-generation'
WHERE usage = 'CHAT';

UPDATE models
SET usage = 'feature-extraction'
WHERE usage = 'EMBEDDING';

UPDATE models
SET usage = 'text-ranking'
WHERE usage = 'RERANK';

-- rename generic OTHER into category-specific type for compatibility
UPDATE models
SET type = 'NLP_OTHER'
WHERE type = 'OTHER' AND category = 'NLP';

-- normalize legacy OTHER under category=OTHER to new OTHER_OTHER
UPDATE models
SET type = 'OTHER_OTHER'
WHERE type = 'OTHER' AND category = 'OTHER';

-- refresh type/category check constraints
ALTER TABLE models
    DROP CONSTRAINT IF EXISTS models_type_check,
    DROP CONSTRAINT IF EXISTS ck_models_type,
    DROP CONSTRAINT IF EXISTS ck_models_category;

ALTER TABLE models
    ADD CONSTRAINT ck_models_category
        CHECK (category IN ('NLP', 'MULTIMODAL', 'CV', 'AUDIO', 'OTHER'));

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
        );

-- 2) Schema changes on model_revisions
ALTER TABLE model_revisions
    ADD COLUMN IF NOT EXISTS conf JSONB DEFAULT '{}';

-- 3) Indexes for taxonomy filters
CREATE INDEX IF NOT EXISTS idx_models_category_type ON models(category, type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_category_type_usage ON models(category, type, usage) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_system_tags ON models USING GIN(system_tags) WHERE deleted_at IS NULL;
