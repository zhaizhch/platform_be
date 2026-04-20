-- 用于存储数据集的基本信息和元数据
CREATE TABLE IF NOT EXISTS dataset (
    id UUID PRIMARY KEY, -- 数据集唯一标识符
    name VARCHAR (255) NOT NULL, -- 数据集名称
    creator_id BIGINT NOT NULL, -- 创建者用户ID
    cluster_id UUID, -- 集群ID，标识平台
    organization_id UUID, -- 组织ID
    project_id UUID, -- 项目ID
    owner_id BIGINT, -- 数据集所有者用户ID，所有权可以转移
    owner_type SMALLINT NOT NULL,  -- 所有者类型：1=user 2=project 3=organization 4=platform
    description TEXT, -- 数据集描述信息
    category VARCHAR (255) NOT NULL, -- 数据集分类 LLM_FT/OTHERS
    format VARCHAR (255) NOT NULL, -- 数据集格式 当category为LLM_FT时，format支持ALPACA_FT/SHAREGPT_FT/OPENAI_FT;当category为OTHERS时,format为OTHERS
    purpose VARCHAR (50) NOT NULL, -- 数据集用途 RAW/CLEANED/ANNOTATED/FEATURE/AUGMENTED/INFERENCE
    tags JSONB, -- 数据集标签，JSON格式存储
    status VARCHAR (50) NOT NULL DEFAULT 'UNAVAILABLE', -- 数据集状态 Available/Unavailable/Deleting
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 创建时间
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 更新时间
    deleted_at TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 删除时间，软删除标记
    available_at TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 数据集最新可用时间(无可用版本为空)
    source_name VARCHAR (255) NOT NULL, -- 数据源名称
    extra_info JSONB, -- 额外信息，JSON格式存储
    is_for_annotation BOOLEAN NOT NULL DEFAULT FALSE -- 是否用于标注
);

-- 用于管理数据集的不同版本，支持版本控制和生命周期管理
CREATE TABLE IF NOT EXISTS dataset_version (
    id UUID PRIMARY KEY, -- 数据集版本唯一标识符
    dataset_id UUID NOT NULL, -- 关联的数据集ID
    name VARCHAR (255) NOT NULL, -- 数据集版本名称
    description TEXT, -- 版本描述信息
    input_size_bytes BIGINT DEFAULT 0, -- 输入文件大小（字节）
    total_size_bytes BIGINT DEFAULT NULL, -- 实际文件大小（字节）
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 版本创建时间
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 版本更新时间
    available_at TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 版本可用时间
    deleted_at TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 版本删除时间，软删除标记
    status VARCHAR (50) NOT NULL, -- 版本状态 Empty、Uploading、Available、CompleteFailed、Calculating、Copied、CalculateFailed、PreprocessComplete、PreprocessFailed、PreprocessEmpty
    import_method VARCHAR (50) NOT NULL, -- 导入方法 ManualUpload/Upload/Preprocess
    source_id UUID, -- 数据集版本来源ID,为dataset_version_source的id，表示文件物理存储路径
    storage_path VARCHAR (500), -- 存储路径(软链接路径)
    saveas_storage_path VARCHAR(255), -- Save as storage path
    extra_info JSONB -- 额外信息，JSON格式存储
);


CREATE TABLE IF NOT EXISTS dataset_version_source (
    id UUID PRIMARY KEY, -- 数据源唯一标识符
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP, -- 创建时间
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 更新时间
    deleted_at TIMESTAMP WITH TIME ZONE, -- 删除时间
    file_storage_path VARCHAR (500) NOT NULL -- 文件存储路径 ManualUpload/Upload/Preprocess
);

CREATE TABLE IF NOT EXISTS preprocess_job (
    id UUID PRIMARY KEY, -- 预处理任务唯一标识符
    name VARCHAR (100) NOT NULL, -- 预处理任务名称
    description TEXT, -- 预处理版本描述信息
    job_description TEXT, -- 预处理任务描述信息
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 任务创建时间
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 任务更新时间
    deleted_at TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 任务删除时间，软删除标记
    started_at TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 任务开始时间
    completed_at TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 任务完成时间
    creator_id BIGINT NOT NULL, -- 创建者用户ID
    cluster_id UUID, -- 集群ID，标识平台
    organization_id UUID, -- 组织ID
    project_id UUID, -- 项目ID
    dataset_id UUID NOT NULL, -- 数据集id
    version_id UUID NOT NULL, -- 预处理版本id
    target_version_id UUID NOT NULL, -- 生成版本id
    status SMALLINT NOT NULL DEFAULT 0, -- 预处理任务状态 0 Init, 1 Pending, 4 Running, 5 Canceling, 6 Cancelled, 7 Success, 8 Failed
    category VARCHAR (255) NOT NULL, -- 数据集分类 LLM_FT/OTHERS
    format VARCHAR (255) NOT NULL, -- 数据集格式 当category为LLM_FT时，format支持ALPACA_FT, SHAREGPT_FT, OPENAI_FT;当category为OTHERS时,format为OTHERS
    purpose VARCHAR (50) NOT NULL, -- 数据集用途 TRAINING/BATCH_INFER
    computing_quota_item JSONB NOT NULL, -- 计算资源配额项详情(cpu、memory、优先级等)
    queue_id UUID NOT NULL, -- 队列ID，标识任务执行的队列
    input_size_bytes BIGINT DEFAULT 0, -- 输入文件大小（字节），冗余字段，方便list
    total_size_bytes BIGINT DEFAULT 0, -- 实际文件大小（字节），冗余字段，方便list
    job_status SMALLINT NOT NULL DEFAULT 0, -- 从jobmanager获取的任务状态
    preprocess_msg VARCHAR (255) -- 预处理结果(成功或者失败的信息)
);


-- Indexes for dataset table
-- 添加唯一索引确保同一cluster_id, organization_id, project_id和name组合的唯一性
CREATE UNIQUE INDEX IF NOT EXISTS idx_dataset_unique_constraint ON dataset (cluster_id, organization_id, project_id, name) WHERE deleted_at IS NULL;
-- 添加索引以加速查询
CREATE INDEX IF NOT EXISTS idx_dataset_name ON dataset(name) WHERE deleted_at IS NULL; 
CREATE INDEX IF NOT EXISTS idx_dataset_organization_id ON dataset(organization_id) WHERE deleted_at IS NULL; 
CREATE INDEX IF NOT EXISTS idx_dataset_project_id ON dataset(project_id) WHERE deleted_at IS NULL; 
CREATE INDEX IF NOT EXISTS idx_dataset_creator_id ON dataset(creator_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_dataset_owner_id ON dataset(owner_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_dataset_available ON dataset_version(dataset_id, available_at) WHERE deleted_at IS NULL;

-- Indexes for dataset_version table
-- 添加唯一索引确保同一数据集下的版本名称唯一
CREATE UNIQUE INDEX IF NOT EXISTS idx_dataset_version_dataset_id_name ON dataset_version (dataset_id, name) WHERE deleted_at IS NULL;
-- 添加索引以加速查询
CREATE INDEX IF NOT EXISTS idx_version_name ON dataset_version(name) WHERE deleted_at IS NULL; 
CREATE INDEX IF NOT EXISTS idx_version_source_id ON dataset_version(source_id) WHERE deleted_at IS NULL; 
CREATE INDEX IF NOT EXISTS idx_version_dataset ON dataset_version(dataset_id) WHERE deleted_at IS NULL; 
CREATE INDEX IF NOT EXISTS idx_version_dataset_version ON dataset_version(id, dataset_id) WHERE deleted_at IS NULL; 
CREATE INDEX IF NOT EXISTS idx_version_state ON dataset_version(id, status) WHERE deleted_at IS NULL;  
CREATE INDEX IF NOT EXISTS idx_version_version_source ON dataset_version(id, source_id) WHERE deleted_at IS NULL; 

-- Indexes for preprocess_job table
CREATE INDEX IF NOT EXISTS idx_preprocess_job_name ON preprocess_job(name) WHERE deleted_at IS NULL; 
CREATE INDEX IF NOT EXISTS idx_preprocess_job_created_at ON preprocess_job(created_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_preprocess_org_project_status ON preprocess_job (organization_id, project_id, status) WHERE deleted_at IS NULL;