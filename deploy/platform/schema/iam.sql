CREATE TABLE tb_users (
    id BIGINT PRIMARY KEY,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    username VARCHAR(63) NOT NULL,
    display_name VARCHAR(127),
    password VARCHAR(127),
    phone VARCHAR(31),
    email VARCHAR(127)
);

INSERT INTO tb_users (username, password) VALUES ('admin','21232f297a57a5a743894a0e4a801fc3');
