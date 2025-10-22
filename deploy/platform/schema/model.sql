-- ========================================
-- Models Table (models)
-- Description: Stores basic information and metadata of AI models, the core table of the entire model management system
-- ========================================

CREATE TABLE IF NOT EXISTS models (
    id UUID PRIMARY KEY, -- Unique identifier for the model, primary key
    name VARCHAR(255) NOT NULL, -- Model name, user-visible model identifier
    type VARCHAR(50) NOT NULL CHECK (type IN ('LLM', 'EMBEDDING', 'RERANK', 'MLLM')), -- Model type: LLM(Large Language Model), EMBEDDING(Embedding Model), RERANK(Rerank Model), MLLM(Multimodal Large Language Model)
    usage VARCHAR(50) NOT NULL, -- Model usage
    language VARCHAR(50) NOT NULL CHECK (language IN ('EN', 'CN', 'CN_EN', 'OTHERS')), -- Supported languages
    creator_id BIGINT NOT NULL, -- Model creator user ID
    builtin BOOLEAN DEFAULT FALSE, -- Whether it is a built-in model
    recommended BOOLEAN DEFAULT FALSE, -- Whether it is recommended
    cluster_id UUID NOT NULL, -- Cluster ID
    organization_id UUID, -- Organization ID for multi-tenant isolation
    project_id UUID, -- Project ID for project-level resource isolation
    owner_id BIGINT, -- Model owner user ID, ownership can be transferred
    owner_type INTEGER NOT NULL DEFAULT 1 CHECK (owner_type IN (1, 2, 3, 4)), -- Owner type: 1=USER, 2=PROJECT, 3=ORGANIZATION, 4=PLATFORM
    frameworks JSONB NOT NULL DEFAULT '[]', -- List of supported frameworks
    description TEXT, -- Model description
    readme TEXT NOT NULL, -- Model documentation
    state VARCHAR(50) NOT NULL DEFAULT 'UNAVAILABLE' CHECK (state IN ('IMPORTING', 'AVAILABLE', 'UNAVAILABLE', 'DELETING')), -- Model state: IMPORTING(importing), AVAILABLE(available), UNAVAILABLE(unavailable), DELETING(deleting)
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- Record creation time
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- Record last update time
    deleted_at TIMESTAMP WITH TIME ZONE, -- Soft delete timestamp, NULL means not deleted
    source_website VARCHAR(50) CHECK (source_website IS NULL OR source_website = '' OR source_website IN ('HUGGINGFACE_MIRROR', 'MODELSCOPE')), -- Model source: HUGGINGFACE_MIRROR(HuggingFace mirror platform), MODELSCOPE(ModelScope platform)
    source_model_id VARCHAR(255), -- External platform model ID for importing models from external platforms
    specs JSONB DEFAULT '{}', -- Model specification information
    extra_info JSONB DEFAULT '{}' -- Model extended metadata, stores additional information in JSON format
);

-- ========================================
-- Model Revision Sources Table (model_revision_sources)
-- Description: Manages source information of model revisions, tracks the origin and download status of model files
-- ========================================

CREATE TABLE IF NOT EXISTS model_revision_sources (
    id UUID PRIMARY KEY, -- Unique identifier for revision source, primary key
    source_website VARCHAR(255), -- Source website
    source_model_id VARCHAR(255), -- Source model ID
    source_version VARCHAR(255), -- Version identifier, such as git commit hash or version number
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP, -- Record creation time
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- Record last update time
    deleted_at TIMESTAMP WITH TIME ZONE, -- Soft delete timestamp, NULL means not deleted
    status VARCHAR(255) NOT NULL CHECK (status IN ('Downloading', 'Available', 'Deleting')), -- Download status: Downloading(downloading), Available(available), Deleting(deleting)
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
    state VARCHAR(50) NOT NULL CHECK (state IN ('IMPORTING', 'AVAILABLE', 'UNAVAILABLE', 'DELETING')), -- Revision state: IMPORTING(importing), AVAILABLE(available), UNAVAILABLE(unavailable), DELETING(deleting)
    import_method VARCHAR(50) NOT NULL CHECK (import_method IN ('DOWNLOAD', 'MANUAL_UPLOAD', 'SAVE_AS')), -- Import method: DOWNLOAD(download from external), MANUAL_UPLOAD(manual upload), SAVE_AS(save as)
    source_id UUID NOT NULL, -- Associated revision source ID
    file_mount_path VARCHAR(255), -- Mount path, access path in container
    saveas_storage_path VARCHAR(255), -- Save as storage path
    readme TEXT NOT NULL, -- Model documentation
    files JSONB DEFAULT '{}', -- File list information
    total_size BIGINT DEFAULT 0, -- Total size of all files in bytes
    upload_estimated_size BIGINT, -- Estimated upload size in bytes, used for manual upload
    upload_model_id VARCHAR(255), -- Manual upload model ID (format: xx/xx), used only for Manual Upload
    extra_info JSONB DEFAULT '{}', -- Revision extended metadata, stores additional information in JSON format
    PRIMARY KEY (id),
    FOREIGN KEY (model_id) REFERENCES models(id) ON DELETE CASCADE, -- Foreign key constraint: cascade delete related revisions when model is deleted
    FOREIGN KEY (source_id) REFERENCES model_revision_sources(id) ON DELETE CASCADE -- Foreign key constraint: cascade delete related revisions when revision source is deleted
);

-- ========================================
-- Model Revision Jobs Table (model_revision_jobs)
-- Description: Manages execution status of model import tasks, provides monitoring and management capabilities for asynchronous tasks
-- ========================================

CREATE TABLE IF NOT EXISTS model_revision_jobs (
    id UUID PRIMARY KEY, -- Unique identifier for job, primary key
    pid INTEGER NOT NULL, -- Process ID for task execution, used for process management
    status VARCHAR(50) NOT NULL CHECK (status IN ('PENDING', 'RUNNING', 'COMPLETED', 'CANCELED', 'FAILED')), -- Job status: PENDING(pending), RUNNING(running), COMPLETED(completed), CANCELED(canceled), FAILED(failed)
    source_id UUID, -- Associated revision source ID
    file_storage_path VARCHAR(255) NOT NULL, -- File storage path
    job_type VARCHAR(50) NOT NULL CHECK (job_type IN ('COPY', 'DOWNLOAD')), -- Job type: COPY(copy job), DOWNLOAD(download job)
    source_website VARCHAR(255), -- Source website
    source_model_id VARCHAR(255), -- Source model ID
    saveas_storage_path VARCHAR(255), -- Save as storage path
    created_at TIMESTAMP WITH TIME ZONE NOT NULL, -- Record creation time
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL, -- Record last update time
    deleted_at TIMESTAMP WITH TIME ZONE, -- Soft delete timestamp
    FOREIGN KEY (source_id) REFERENCES model_revision_sources(id) ON DELETE SET NULL -- Foreign key constraint: set to NULL when revision source is deleted
);

-- ========================================
-- Database Indexes for Performance Optimization
-- ========================================

-- Indexes for models table
-- Optimize model discovery, filtering, and multi-tenant access patterns
CREATE INDEX IF NOT EXISTS idx_models_deleted_at ON models(deleted_at); -- Essential for soft delete filtering
CREATE INDEX IF NOT EXISTS idx_models_builtin ON models(builtin) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_recommended ON models(recommended) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_cluster_id ON models(cluster_id) WHERE deleted_at IS NULL; -- Critical for cluster-based isolation
CREATE INDEX IF NOT EXISTS idx_models_organization_id ON models(organization_id) WHERE deleted_at IS NULL; -- Essential for multi-tenant queries
CREATE INDEX IF NOT EXISTS idx_models_project_id ON models(project_id) WHERE deleted_at IS NULL; -- Key for project-level access control
CREATE INDEX IF NOT EXISTS idx_models_owner_id ON models(owner_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_models_owner_type ON models(owner_type) WHERE deleted_at IS NULL; -- Index for owner type filtering
CREATE INDEX IF NOT EXISTS idx_models_frameworks ON models USING GIN(frameworks) WHERE deleted_at IS NULL; -- GIN index for efficient array containment queries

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

-- Unique constraint for revision name within each model
-- Ensures that revision names are unique within each model (excluding soft-deleted records)
CREATE UNIQUE INDEX IF NOT EXISTS idx_revisions_model_name_unique 
ON model_revisions (model_id, name) 
WHERE deleted_at IS NULL;

-- Indexes for model_revision_sources table
-- Optimize source tracking and external integration queries
CREATE INDEX IF NOT EXISTS idx_sources_status ON model_revision_sources(status) WHERE deleted_at IS NULL; -- Essential for download status monitoring
CREATE INDEX IF NOT EXISTS idx_sources_website_model ON model_revision_sources(source_website, source_model_id) WHERE deleted_at IS NULL; -- Composite index for external model lookups
CREATE INDEX IF NOT EXISTS idx_sources_created_at ON model_revision_sources(created_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sources_deleted_at ON model_revision_sources(deleted_at);

-- Indexes for model_revision_jobs table
-- Support job monitoring and task management operations
CREATE INDEX IF NOT EXISTS idx_revision_jobs_deleted_at ON model_revision_jobs(deleted_at); -- Essential for soft delete filtering
CREATE INDEX IF NOT EXISTS idx_revision_jobs_model_revision ON model_revision_jobs(source_id) WHERE deleted_at IS NULL; -- Foreign key optimization with soft delete filter
CREATE INDEX IF NOT EXISTS idx_revision_jobs_status ON model_revision_jobs(status) WHERE deleted_at IS NULL; -- Critical for job status monitoring and cleanup
CREATE INDEX IF NOT EXISTS idx_revision_jobs_job_type ON model_revision_jobs(job_type) WHERE deleted_at IS NULL; -- Job type filtering with soft delete
CREATE INDEX IF NOT EXISTS idx_revision_jobs_created_at ON model_revision_jobs(created_at) WHERE deleted_at IS NULL; -- Important for job history and cleanup operations
