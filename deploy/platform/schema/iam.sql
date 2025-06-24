CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMP,
    updated_at TIMESTAMP,
    deleted_at TIMESTAMP,
    username VARCHAR(63) NOT NULL,
    display_name VARCHAR(127),
    password VARCHAR(127),
    phone VARCHAR(31),
    email VARCHAR(127)
);
