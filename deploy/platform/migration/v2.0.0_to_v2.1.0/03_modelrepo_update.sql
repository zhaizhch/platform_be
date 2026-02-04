-- ========================================
-- Migration: Model repo state updates (v2.0.0 -> v2.1.0)
-- ========================================
--
-- Schema change (v2.0 无 ALLOCATING、IMPORT_COMMITTING，v2.1 新增):
--   - models.state CHECK: 允许值增加 ALLOCATING（v2.0 仅 CREATED, IMPORTING, IMPORTED, AVAILABLE, ALLOCATED, UNAVAILABLE, DELETING）
--   - model_revisions.state CHECK: 允许值增加 ALLOCATING、IMPORT_COMMITTING（v2.0 仅 CREATED, IMPORTING, IMPORTED, AVAILABLE, ALLOCATED, UNAVAILABLE, DELETING）
--
-- 实现方式: 删除两表 state 列上的旧 CHECK 约束，再添加包含新状态的 CHECK 约束（无数据迁移）。
--
-- 业务含义:
--   1. ALLOCATING: 配额分配中，支持将网络调用与 DB 事务解耦的分配流程。
--   2. IMPORT_COMMITTING: 仅 model_revisions，表示导入提交中，支持在 CompleteUpload 而非 AcceptRevision 中扣减配额的流程。
--
-- 终态约束（与 deploy/platform/schema/model.sql 一致）:
--   - models: CREATED, IMPORTING, IMPORTED, AVAILABLE, ALLOCATED, ALLOCATING, UNAVAILABLE, DELETING
--   - model_revisions: CREATED, IMPORTING, IMPORT_COMMITTING, IMPORTED, AVAILABLE, ALLOCATED, ALLOCATING, UNAVAILABLE, DELETING
--
-- 性能索引（幂等）:
--   - models: (owner_type, state) WHERE deleted_at IS NULL，加速 ListModels + ownertypes/states 过滤
--   - model_revisions: (model_id, created_at DESC) WHERE deleted_at IS NULL，加速按 model_id 批量查版本并按创建时间倒序
--
-- Date: 2026
-- ========================================

BEGIN;

-- ========================================
-- Step 0: Drop existing CHECK constraints on state columns
-- ========================================
-- Constraint names may be auto-generated; find by table and column.

-- Step 0.1: Drop CHECK constraint on models.state
DO $$
DECLARE
    constraint_rec RECORD;
    constraint_count INTEGER := 0;
BEGIN
    FOR constraint_rec IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey)
        WHERE c.conrelid = 'models'::regclass
        AND c.contype = 'c'
        AND a.attname = 'state'
    LOOP
        EXECUTE format('ALTER TABLE models DROP CONSTRAINT %I', constraint_rec.conname);
        RAISE NOTICE 'Dropped existing CHECK constraint % on models.state', constraint_rec.conname;
        constraint_count := constraint_count + 1;
    END LOOP;
    IF constraint_count = 0 THEN
        RAISE NOTICE 'No existing CHECK constraint found on models.state';
    END IF;
END $$;

-- Step 0.2: Drop CHECK constraint on model_revisions.state
DO $$
DECLARE
    constraint_rec RECORD;
    constraint_count INTEGER := 0;
BEGIN
    FOR constraint_rec IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey)
        WHERE c.conrelid = 'model_revisions'::regclass
        AND c.contype = 'c'
        AND a.attname = 'state'
    LOOP
        EXECUTE format('ALTER TABLE model_revisions DROP CONSTRAINT %I', constraint_rec.conname);
        RAISE NOTICE 'Dropped existing CHECK constraint % on model_revisions.state', constraint_rec.conname;
        constraint_count := constraint_count + 1;
    END LOOP;
    IF constraint_count = 0 THEN
        RAISE NOTICE 'No existing CHECK constraint found on model_revisions.state';
    END IF;
END $$;

-- ========================================
-- Step 1: Add CHECK constraint on models.state
-- ========================================
-- States: CREATED, IMPORTING, IMPORTED, AVAILABLE, ALLOCATED, ALLOCATING, UNAVAILABLE, DELETING (no IMPORT_COMMITTING)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'models'::regclass
        AND conname = 'models_state_check'
        AND contype = 'c'
    ) THEN
        ALTER TABLE models
        ADD CONSTRAINT models_state_check
        CHECK (state IN ('CREATED', 'IMPORTING', 'IMPORTED', 'AVAILABLE', 'ALLOCATED', 'ALLOCATING', 'UNAVAILABLE', 'DELETING'));
        RAISE NOTICE 'Added CHECK constraint models_state_check on models.state';
    ELSE
        RAISE NOTICE 'CHECK constraint models_state_check already exists on models.state, skipping';
    END IF;
END $$;

-- ========================================
-- Step 2: Add CHECK constraint on model_revisions.state
-- ========================================
-- States: CREATED, IMPORTING, IMPORT_COMMITTING, IMPORTED, AVAILABLE, ALLOCATED, ALLOCATING, UNAVAILABLE, DELETING
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'model_revisions'::regclass
        AND conname = 'model_revisions_state_check'
        AND contype = 'c'
    ) THEN
        ALTER TABLE model_revisions
        ADD CONSTRAINT model_revisions_state_check
        CHECK (state IN ('CREATED', 'IMPORTING', 'IMPORT_COMMITTING', 'IMPORTED', 'AVAILABLE', 'ALLOCATED', 'ALLOCATING', 'UNAVAILABLE', 'DELETING'));
        RAISE NOTICE 'Added CHECK constraint model_revisions_state_check on model_revisions.state';
    ELSE
        RAISE NOTICE 'CHECK constraint model_revisions_state_check already exists on model_revisions.state, skipping';
    END IF;
END $$;

-- ========================================
-- Step 3: Verification
-- ========================================
DO $$
DECLARE
    models_constraint_exists BOOLEAN;
    revisions_constraint_exists BOOLEAN;
    models_check_clause TEXT;
    revisions_check_clause TEXT;
BEGIN
    SELECT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'models'::regclass
        AND conname = 'models_state_check'
        AND contype = 'c'
    ),
    (SELECT pg_get_constraintdef(oid)
     FROM pg_constraint
     WHERE conrelid = 'models'::regclass
     AND conname = 'models_state_check'
     AND contype = 'c'
     LIMIT 1)
    INTO models_constraint_exists, models_check_clause;

    SELECT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'model_revisions'::regclass
        AND conname = 'model_revisions_state_check'
        AND contype = 'c'
    ),
    (SELECT pg_get_constraintdef(oid)
     FROM pg_constraint
     WHERE conrelid = 'model_revisions'::regclass
     AND conname = 'model_revisions_state_check'
     AND contype = 'c'
     LIMIT 1)
    INTO revisions_constraint_exists, revisions_check_clause;

    RAISE NOTICE '=== Migration Verification Results ===';
    RAISE NOTICE 'models.state constraint exists: %', models_constraint_exists;
    IF models_check_clause IS NOT NULL THEN
        RAISE NOTICE 'models.state constraint: %', models_check_clause;
        IF models_check_clause LIKE '%ALLOCATING%' AND (models_check_clause IS NULL OR models_check_clause NOT LIKE '%IMPORT_COMMITTING%') THEN
            RAISE NOTICE '  ✓ models: ALLOCATING present, IMPORT_COMMITTING absent (correct)';
        ELSE
            RAISE WARNING '  ✗ models constraint unexpected';
        END IF;
    END IF;

    RAISE NOTICE 'model_revisions.state constraint exists: %', revisions_constraint_exists;
    IF revisions_check_clause IS NOT NULL THEN
        RAISE NOTICE 'model_revisions.state constraint: %', revisions_check_clause;
        IF revisions_check_clause LIKE '%ALLOCATING%' AND revisions_check_clause LIKE '%IMPORT_COMMITTING%' THEN
            RAISE NOTICE '  ✓ model_revisions: ALLOCATING and IMPORT_COMMITTING present (correct)';
        ELSE
            RAISE WARNING '  ✗ model_revisions constraint missing ALLOCATING or IMPORT_COMMITTING';
        END IF;
    END IF;

    IF models_constraint_exists
       AND revisions_constraint_exists
       AND (models_check_clause IS NULL OR (models_check_clause LIKE '%ALLOCATING%' AND models_check_clause NOT LIKE '%IMPORT_COMMITTING%'))
       AND revisions_check_clause IS NOT NULL
       AND revisions_check_clause LIKE '%IMPORT_COMMITTING%'
       AND revisions_check_clause LIKE '%ALLOCATING%' THEN
        RAISE NOTICE '=== ✓ Migration completed successfully ===';
    ELSE
        RAISE WARNING '=== ⚠ Migration verification found issues - please review above ===';
    END IF;
END $$;

-- ========================================
-- Step 4: Performance indexes (idempotent: CREATE INDEX IF NOT EXISTS)
-- ========================================
-- models: 复合索引，加速 ownertypes + states 过滤（未删除）
CREATE INDEX IF NOT EXISTS idx_models_owner_type_state
ON models (owner_type, state)
WHERE deleted_at IS NULL;

-- model_revisions: 复合索引，加速按 model_id 批量查询并按创建时间倒序（未删除）
CREATE INDEX IF NOT EXISTS idx_revisions_model_created_at
ON model_revisions (model_id, created_at DESC)
WHERE deleted_at IS NULL;

COMMIT;
