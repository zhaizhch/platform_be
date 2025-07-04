CREATE TABLE IF NOT EXISTS runtime_definitions
(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at  TIMESTAMP WITH TIME ZONE,
    updated_at  TIMESTAMP WITH TIME ZONE,
    deleted_at  TIMESTAMP WITH TIME ZONE,
    name VARCHAR(255) NOT NULL,
    display_name VARCHAR(255) NOT NULL,
    description TEXT,
    runtime_type VARCHAR(100) NOT NULL,
    author VARCHAR(100),
    builtin BOOLEAN DEFAULT false,
    deprecated BOOLEAN DEFAULT false,
    project_id VARCHAR(36),
    tags JSONB,
    definition JSONB,
    CONSTRAINT unique_runtime_name UNIQUE (name),
    CONSTRAINT unique_display_name_per_project UNIQUE (display_name, project_id)
);