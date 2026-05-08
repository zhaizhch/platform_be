-- ========================================
-- Migration: Model recommendation score + recommendations table (v2.6)
-- Replaces models.recommended (boolean) with models.recommend_score (int).
-- Adds recommendations table for operational fields (slogan, image_id, ...).
-- Date: 2026
-- ========================================

BEGIN;

CREATE TABLE IF NOT EXISTS recommendations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    recommend_type VARCHAR(32) NOT NULL,
    entity_id UUID NOT NULL,
    slogan VARCHAR(60),
    image_id UUID,
    operator BIGINT NOT NULL,
    recommended_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_recommendations_type_entity UNIQUE (recommend_type, entity_id)
);

ALTER TABLE models ADD COLUMN IF NOT EXISTS recommend_score INTEGER NOT NULL DEFAULT 0;

UPDATE models SET recommend_score = 100 WHERE recommended IS TRUE;

-- OOB 首推 Top3（得分高于其余内置推荐模型）
UPDATE models SET recommend_score = 320 WHERE id = '550e8400-e29b-41d4-a716-446655440001'::uuid;
UPDATE models SET recommend_score = 310 WHERE id = '550e8400-e29b-41d4-a716-446655440002'::uuid;
UPDATE models SET recommend_score = 300 WHERE id = '550e8400-e29b-41d4-a716-446655440006'::uuid;

INSERT INTO recommendations (id, recommend_type, entity_id, slogan, image_id, operator, recommended_at)
SELECT gen_random_uuid(),
       'model',
       m.id,
       NULL,
       NULL,
       COALESCE(m.creator_id, 1),
       NOW()
FROM models m
WHERE m.deleted_at IS NULL
  AND m.recommend_score <> 0
  AND m.owner_type = 4
  AND m.organization_id IS NULL
  AND m.project_id IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM recommendations r
      WHERE r.recommend_type = 'model' AND r.entity_id = m.id
  );

DROP INDEX IF EXISTS idx_models_recommended;

ALTER TABLE models DROP COLUMN IF EXISTS recommended;

CREATE INDEX IF NOT EXISTS idx_models_recommend_score
    ON models (recommend_score DESC)
    WHERE deleted_at IS NULL AND recommend_score <> 0;

COMMIT;
