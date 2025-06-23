CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    username VARCHAR(63) NOT NULL,
    display_name VARCHAR(127),
    password VARCHAR(127),
    phone VARCHAR(31),
    email VARCHAR(127)
);
