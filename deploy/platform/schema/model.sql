-- ========================================
-- Models Table (models)
-- Description: Stores basic information and metadata of AI models, the core table of the entire model management system
-- ========================================

CREATE TABLE IF NOT EXISTS models (
    id UUID PRIMARY KEY, -- Unique identifier for the model, primary key
    name VARCHAR(255) NOT NULL, -- Model name, user-visible model identifier
    category VARCHAR(50) NOT NULL CHECK (category IN ('NLP', 'MULTIMODAL', 'CV', 'AUDIO', 'OTHER')), -- Model category: NLP, MULTIMODAL, CV, AUDIO, OTHER
    type VARCHAR(50) NOT NULL CHECK (type IN ('LLM', 'EMBEDDING', 'RERANK', 'MLLM', 'NLP_OTHER', 'MULTIMODAL_OTHER', 'CV_OTHER', 'AUDIO_OTHER', 'IMAGE_GENERATION', 'IMAGE_DETECTION', 'IMAGE_CLASSIFICATION', 'VIDEO_GENERATION', 'VIDEO_DETECTION', 'VIDEO_CLASSIFICATION', 'TTS', 'TEXT_TO_AUDIO', 'ASR', 'AUDIO_TO_AUDIO', 'AUDIO_CLASSIFICATION', 'VAD', 'MACHINE_LEARNING', 'OTHER_OTHER')), -- Model type across all categories
    usages JSONB DEFAULT '[]', -- Model usages, optional (json array of strings)
    language VARCHAR(50) NOT NULL CHECK (language IN ('EN', 'CN', 'CN_EN', 'OTHERS')), -- Supported languages
    creator_id BIGINT NOT NULL, -- Model creator user ID
    builtin BOOLEAN DEFAULT FALSE, -- Whether it is a built-in model
    recommend_score INTEGER NOT NULL DEFAULT 0, -- 0 = not in pool; non-zero = recommended, higher sorts first
    cluster_id UUID NOT NULL, -- Cluster ID
    organization_id UUID, -- Organization ID for multi-tenant isolation
    project_id UUID, -- Project ID for project-level resource isolation
    owner_id BIGINT, -- Model owner user ID, ownership can be transferred
    owner_type INTEGER NOT NULL DEFAULT 1 CHECK (owner_type IN (1, 2, 3, 4)), -- Owner type: 1=USER, 2=PROJECT, 3=ORGANIZATION, 4=PLATFORM
    frameworks JSONB NOT NULL DEFAULT '[]', -- List of supported frameworks
    description TEXT, -- Model description
    readme TEXT NOT NULL, -- Model documentation
    tags JSONB DEFAULT '[]', -- Model tags list, stored as JSON array
    system_tags JSONB NOT NULL DEFAULT '[]', -- System tags list, stored as JSON array
    state VARCHAR(50) NOT NULL DEFAULT 'UNAVAILABLE' CHECK (state IN ('CREATED', 'IMPORTING', 'IMPORTED', 'AVAILABLE', 'ALLOCATED', 'ALLOCATING', 'UNAVAILABLE', 'DELETING')), -- Model state: CREATED(created), IMPORTING(importing), IMPORTED(imported), AVAILABLE(available), ALLOCATED(allocated), ALLOCATING(allocating), UNAVAILABLE(unavailable), DELETING(deleting). Note: IMPORT_COMMITTING is a revision state that maps to IMPORTING model state
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- Record creation time
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- Record last update time
    deleted_at TIMESTAMP WITH TIME ZONE, -- Soft delete timestamp, NULL means not deleted
    source_website VARCHAR(50) CHECK (source_website IS NULL OR source_website = '' OR source_website IN ('HUGGINGFACE_MIRROR', 'MODELSCOPE')), -- Model source: HUGGINGFACE_MIRROR(HuggingFace mirror platform), MODELSCOPE(ModelScope platform)
    source_model_id VARCHAR(255), -- External platform model ID for importing models from external platforms
    specs JSONB DEFAULT '{}', -- Model specification information
    extra_info JSONB DEFAULT '{}' -- Model extended metadata, stores additional information in JSON format
);

-- ========================================
-- Recommendations Table (recommendations)
-- Operational metadata for promoted entities (models in this release); score lives on entity table.
-- ========================================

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

-- ========================================
-- Model Revision Sources Table (model_revision_sources)
-- Description: Manages source information of model revisions, tracks the origin and download status of model files
-- ========================================

CREATE TABLE IF NOT EXISTS model_revision_sources (
    id UUID PRIMARY KEY, -- Unique identifier for revision source, primary key
    source_type VARCHAR(50) CHECK (source_type IN ('DOWNLOAD', 'MANUAL_UPLOAD', 'SAVE_AS')), -- Source type: DOWNLOAD(download), MANUAL_UPLOAD(manual upload), SAVE_AS(save as)
    source_website VARCHAR(255), -- Source website, for type Download
    source_model_id VARCHAR(255), -- Source model ID, for type Download
    source_version VARCHAR(255), -- Source version, for type Download, such as git commit hash or version number
    pid INTEGER, -- Process ID for job execution, for type Download and SaveAs
    state VARCHAR(255) NOT NULL CHECK (state IN ('CREATED', 'PENDING', 'RUNNING', 'COMPLETED', 'CANCELED', 'FAILED', 'DELETING')), -- Source state: CREATED(created), PENDING(pending), RUNNING(running), COMPLETED(completed), CANCELED(canceled), FAILED(failed), DELETING(deleting)
    saveas_storage_path VARCHAR(255), -- Save as storage path, for type SaveAs
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP, -- Record creation time
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- Record last update time
    deleted_at TIMESTAMP WITH TIME ZONE, -- Soft delete timestamp, NULL means not deleted
    file_storage_path VARCHAR(255) NOT NULL, -- Local storage path, file location after download completion
    files JSONB DEFAULT '{}', -- File list information
    total_size BIGINT DEFAULT 0 -- Total size of all files in bytes
);

-- ========================================
-- Model Revisions Table (model_revisions)
-- Description: Implements model version management, each model can have multiple versions, supports version rollback and switching
-- ========================================

CREATE TABLE IF NOT EXISTS model_revisions (
    id UUID NOT NULL, -- Unique identifier for revision
    name VARCHAR(255) NOT NULL, -- Revision name
    model_id UUID NOT NULL, -- Associated model ID, foreign key referencing models table
    description TEXT, -- Revision description
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- Record creation time
    available_at TIMESTAMP WITH TIME ZONE, -- Revision available time
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- Record last update time
    deleted_at TIMESTAMP WITH TIME ZONE, -- Soft delete timestamp, NULL means not deleted
    state VARCHAR(50) NOT NULL CHECK (state IN ('CREATED', 'IMPORTING', 'IMPORT_COMMITTING', 'IMPORTED', 'AVAILABLE', 'ALLOCATED', 'ALLOCATING', 'UNAVAILABLE', 'DELETING')), -- Revision state: CREATED(created), IMPORTING(importing), IMPORT_COMMITTING(import_committing), IMPORTED(imported), AVAILABLE(available), ALLOCATED(allocated), ALLOCATING(allocating), UNAVAILABLE(unavailable), DELETING(deleting)
    import_method VARCHAR(50) NOT NULL CHECK (import_method IN ('DOWNLOAD', 'MANUAL_UPLOAD', 'SAVE_AS', 'SHARE')), -- Import method: DOWNLOAD(download from external), MANUAL_UPLOAD(manual upload), SAVE_AS(save as), SHARE(share from another region)
    source_id UUID, -- Associated revision source ID
    file_mount_path VARCHAR(255), -- Mount path, access path in container
    saveas_storage_path VARCHAR(255), -- Save as storage path
    readme TEXT NOT NULL, -- Model documentation
    files JSONB DEFAULT '{}', -- File list information
    total_size BIGINT DEFAULT 0, -- Total size of all files in bytes
    upload_estimated_size BIGINT, -- Estimated upload size in bytes, used for manual upload
    upload_model_id VARCHAR(255), -- Manual upload model ID (format: xx/xx), used only for Manual Upload
    extra_info JSONB DEFAULT '{}', -- Revision extended metadata, stores additional information in JSON format
    conf JSONB DEFAULT '{}', -- Raw model configuration captured from config files
    PRIMARY KEY (id),
    FOREIGN KEY (model_id) REFERENCES models(id) ON DELETE CASCADE, -- Foreign key constraint: cascade delete related revisions when model is deleted
    FOREIGN KEY (source_id) REFERENCES model_revision_sources(id) ON DELETE CASCADE -- Foreign key constraint: cascade delete related revisions when revision source is deleted
);


-- ========================================
-- Database Indexes for Performance Optimization
-- ========================================

-- Indexes for models table
-- Optimize model discovery, filtering, and multi-tenant access patterns
CREATE INDEX IF NOT EXISTS idx_models_deleted_at ON models(deleted_at); -- Essential for soft delete filtering
CREATE INDEX IF NOT EXISTS idx_models_builtin ON models(builtin) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_recommend_score ON models(recommend_score DESC) WHERE deleted_at IS NULL AND recommend_score <> 0;
CREATE INDEX IF NOT EXISTS idx_models_cluster_id ON models(cluster_id) WHERE deleted_at IS NULL; -- Critical for cluster-based isolation
CREATE INDEX IF NOT EXISTS idx_models_organization_id ON models(organization_id) WHERE deleted_at IS NULL; -- Essential for multi-tenant queries
CREATE INDEX IF NOT EXISTS idx_models_project_id ON models(project_id) WHERE deleted_at IS NULL; -- Key for project-level access control
CREATE INDEX IF NOT EXISTS idx_models_owner_id ON models(owner_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_owner_type ON models(owner_type) WHERE deleted_at IS NULL; -- Index for owner type filtering
-- Composite index for list-models filter: ownertypes + states (e.g. ?ownertypes=user&states=AVAILABLE)
CREATE INDEX IF NOT EXISTS idx_models_owner_type_state ON models(owner_type, state) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_frameworks ON models USING GIN(frameworks) WHERE deleted_at IS NULL; -- GIN index for efficient array containment queries
CREATE INDEX IF NOT EXISTS idx_models_tags ON models USING GIN(tags) WHERE deleted_at IS NULL; -- GIN index for efficient tags array containment queries
CREATE INDEX IF NOT EXISTS idx_models_state ON models(state) WHERE deleted_at IS NULL; -- Index for filtering by model state
CREATE INDEX IF NOT EXISTS idx_models_category_type ON models(category, type) WHERE deleted_at IS NULL; -- Index for taxonomy filtering
CREATE INDEX IF NOT EXISTS idx_models_usages ON models USING GIN(usages) WHERE deleted_at IS NULL; -- GIN index for usages containment queries
CREATE INDEX IF NOT EXISTS idx_models_system_tags ON models USING GIN(system_tags) WHERE deleted_at IS NULL; -- GIN index for system tags containment queries
CREATE INDEX IF NOT EXISTS idx_models_created_at ON models(created_at) WHERE deleted_at IS NULL; -- Index for sorting/filtering by creation time
CREATE INDEX IF NOT EXISTS idx_models_updated_at ON models(updated_at) WHERE deleted_at IS NULL; -- Index for sorting/filtering by update time

-- 添加唯一索引确保模型名字的唯一性
-- 平台级模型：cluster_id + name 唯一
CREATE UNIQUE INDEX IF NOT EXISTS idx_models_platform_unique ON models (cluster_id, name) 
WHERE deleted_at IS NULL AND owner_type = 4;

-- 组织级模型：cluster_id + organization_id + name 唯一
CREATE UNIQUE INDEX IF NOT EXISTS idx_models_organization_unique ON models (cluster_id, organization_id, name) 
WHERE deleted_at IS NULL AND owner_type = 3;

-- 项目级模型：cluster_id + organization_id + project_id + name 唯一
CREATE UNIQUE INDEX IF NOT EXISTS idx_models_project_unique ON models (cluster_id, organization_id, project_id, name) 
WHERE deleted_at IS NULL AND owner_type = 2;

-- 用户级模型：cluster_id + organization_id + project_id + owner_id + name 唯一
CREATE UNIQUE INDEX IF NOT EXISTS idx_models_user_unique ON models (cluster_id, organization_id, project_id, owner_id, name) 
WHERE deleted_at IS NULL AND owner_type = 1;

-- Indexes for model_revisions table
-- Support version management and state-based queries
CREATE INDEX IF NOT EXISTS idx_revisions_deleted_at ON model_revisions(deleted_at);
CREATE INDEX IF NOT EXISTS idx_revisions_name ON model_revisions(name) WHERE deleted_at IS NULL; -- Critical for filtering by revision name 
CREATE INDEX IF NOT EXISTS idx_revisions_state ON model_revisions(state) WHERE deleted_at IS NULL; -- Critical for filtering by revision status
CREATE INDEX IF NOT EXISTS idx_revisions_source_id ON model_revisions(source_id) WHERE deleted_at IS NULL; -- Foreign key optimization
CREATE INDEX IF NOT EXISTS idx_revisions_model_state ON model_revisions(model_id, state, deleted_at); -- Composite index for complex queries combining model ID, state, and soft delete
-- Composite index for batch list revisions: model_id IN (...) ORDER BY created_at DESC (include_revisions=true)
CREATE INDEX IF NOT EXISTS idx_revisions_model_created_at ON model_revisions(model_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_revisions_created_at ON model_revisions(created_at) WHERE deleted_at IS NULL; -- Index for sorting/filtering by creation time
CREATE INDEX IF NOT EXISTS idx_revisions_updated_at ON model_revisions(updated_at) WHERE deleted_at IS NULL; -- Index for sorting/filtering by update time

-- Unique constraint for revision name within each model
-- Ensures that revision names are unique within each model (excluding soft-deleted records)
CREATE UNIQUE INDEX IF NOT EXISTS idx_revisions_model_name_unique 
ON model_revisions (model_id, name) 
WHERE deleted_at IS NULL;

-- Indexes for model_revision_sources table
-- Optimize source tracking and external integration queries
CREATE INDEX IF NOT EXISTS idx_sources_state ON model_revision_sources(state) WHERE deleted_at IS NULL; -- Essential for source state monitoring
CREATE INDEX IF NOT EXISTS idx_sources_website_model ON model_revision_sources(source_website, source_model_id) WHERE deleted_at IS NULL; -- Composite index for external model lookups
CREATE INDEX IF NOT EXISTS idx_sources_created_at ON model_revision_sources(created_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sources_deleted_at ON model_revision_sources(deleted_at);
CREATE INDEX IF NOT EXISTS idx_sources_source_type ON model_revision_sources(source_type) WHERE deleted_at IS NULL; -- Index for filtering by source type
CREATE INDEX IF NOT EXISTS idx_sources_pid ON model_revision_sources(pid) WHERE deleted_at IS NULL; -- Index for process ID queries
CREATE INDEX IF NOT EXISTS idx_sources_updated_at ON model_revision_sources(updated_at) WHERE deleted_at IS NULL; -- Index for sorting/filtering by update time

-- Unique constraint for source_website, source_model_id, source_version combination
-- Ensures that the combination of source_website, source_model_id, and source_version is unique (excluding soft-deleted records)
CREATE UNIQUE INDEX IF NOT EXISTS idx_sources_website_model_version_unique 
ON model_revision_sources (source_website, source_model_id, source_version) 
WHERE deleted_at IS NULL;

