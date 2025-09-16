CREATE TABLE IF NOT EXISTS train_metrics_detail(
    id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamp with time zone,
    project_id UUID NOT NULL,
    user_id BIGINT NOT NULL,
    train_id UUID NOT NULL,
    step integer DEFAULT 0,
    record_time time with time zone DEFAULT CURRENT_TIMESTAMP,
    metrics_detail JSONB
);

CREATE INDEX IF NOT EXISTS idx_train_metrics_detail_train_id ON train_metrics_detail (train_id);
CREATE INDEX IF NOT EXISTS idx_train_metrics_detail_project_id ON train_metrics_detail (project_id);