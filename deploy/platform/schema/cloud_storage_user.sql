-- 云盘用户信息
CREATE TABLE IF NOT EXISTS cloudstorage_user (
    id SERIAL PRIMARY KEY, -- 用户表唯一标识符
    uid BIGINT NOT NULL, -- 用户ID
    s3username VARCHAR(255) NOT NULL, -- 云盘用户名
    bucketname VARCHAR(255) NOT NULL, -- 平台用户默认数据桶
    status  VARCHAR(50) default 'unactivated', -- 云盘用户状态，activated/unactivated/activating：已激活/未激活/激活中
    version BIGINT default 0, -- 版本ID
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 创建时间
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP, -- 更新时间
    deleted_at TIMESTAMP WITH TIME ZONE DEFAULT NULL, -- 删除时间，软删除标记
    bucket_info JSONB, -- 桶信息，配额/限速等，JSON格式存储
    user_info JSONB -- 用户信息，用户的网盘密码等
);

-- Index for cloudstorage_user table
CREATE UNIQUE INDEX IF NOT EXISTS idx_cloudstorageuser_s3username ON cloudstorage_user (s3username) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cloudstorageuser_uid ON cloudstorage_user (uid) WHERE deleted_at IS NULL;
