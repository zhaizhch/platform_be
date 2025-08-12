CREATE TABLE IF NOT EXISTS train_metrics_detail(
                                                   id INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
                                                   created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
                                                   updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
                                                   project_id character varying COLLATE pg_catalog."default",
                                                   user_id character varying COLLATE pg_catalog."default",
                                                   train_id character varying COLLATE pg_catalog."default" NOT NULL,
                                                   step integer DEFAULT 0,
                                                   record_time time with time zone DEFAULT CURRENT_TIMESTAMP,
                                                   metrics_detail jsonb
                                                   deleted_at timestamp with time zone,
);

CREATE INDEX IF NOT EXISTS idx_metrics_train_id
    ON train_metrics_detail USING btree
    (train_id COLLATE pg_catalog."default" ASC NULLS LAST)
    TABLESPACE pg_default;