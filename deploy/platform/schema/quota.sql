CREATE TABLE IF NOT EXISTS quota (
                       id UUID NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
                       created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
                       updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
                       deleted_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
                       creator_id BIGINT NOT NULL
);